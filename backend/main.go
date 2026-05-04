package main

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Agent struct {
	ID          string                 `json:"id"`
	Hostname    string                 `json:"hostname"`
	OS          string                 `json:"os"`
	ConnectedAt time.Time              `json:"connectedAt"`
	LastMetrics map[string]interface{} `json:"lastMetrics,omitempty"`
	conn        *websocket.Conn        `json:"-"`
	writeMu     sync.Mutex             `json:"-"`
	// Dashboards que están viendo el stream de este agente
	streamViewers map[*Dashboard]bool `json:"-"`
	streamMu      sync.RWMutex        `json:"-"`
}

func (a *Agent) sendJSON(v interface{}) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	return a.conn.WriteJSON(v)
}

type Dashboard struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

func (d *Dashboard) sendJSON(v interface{}) error {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	return d.conn.WriteJSON(v)
}

func (d *Dashboard) sendBinary(data []byte) error {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	return d.conn.WriteMessage(websocket.BinaryMessage, data)
}

type Hub struct {
	agents     map[string]*Agent
	dashboards map[*Dashboard]bool
	mu         sync.RWMutex
}

func NewHub() *Hub {
	return &Hub{
		agents:     make(map[string]*Agent),
		dashboards: make(map[*Dashboard]bool),
	}
}

func (h *Hub) broadcastToDashboards(message map[string]interface{}) {
	h.mu.RLock()
	dashboards := make([]*Dashboard, 0, len(h.dashboards))
	for d := range h.dashboards {
		dashboards = append(dashboards, d)
	}
	h.mu.RUnlock()
	for _, d := range dashboards {
		d.sendJSON(message)
	}
}

func (h *Hub) listAgents() []*Agent {
	h.mu.RLock()
	defer h.mu.RUnlock()
	list := make([]*Agent, 0, len(h.agents))
	for _, a := range h.agents {
		list = append(list, a)
	}
	return list
}

func (h *Hub) getAgent(id string) (*Agent, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	a, ok := h.agents[id]
	return a, ok
}

var upgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true },
	ReadBufferSize:  1024 * 64,
	WriteBufferSize: 1024 * 64,
}

var validCommands = map[string]bool{
	"reboot":    true,
	"shutdown":  true,
	"suspend":   true,
	"hibernate": true,
	"logout":    true,
}

func main() {
	hub := NewHub()

	r := gin.Default()
	r.Use(cors.Default())

	r.GET("/api/agents", func(c *gin.Context) {
		c.JSON(200, hub.listAgents())
	})

	r.POST("/api/agents/:id/command", func(c *gin.Context) {
		agentID := c.Param("id")
		var body struct {
			Command string `json:"command"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(400, gin.H{"error": "JSON inválido"})
			return
		}
		if !validCommands[body.Command] {
			c.JSON(400, gin.H{"error": fmt.Sprintf("comando inválido: %s", body.Command)})
			return
		}
		agent, ok := hub.getAgent(agentID)
		if !ok {
			c.JSON(404, gin.H{"error": "agente no encontrado"})
			return
		}

		commandID := uuid.New().String()
		err := agent.sendJSON(map[string]interface{}{
			"type":      "command",
			"commandId": commandID,
			"command":   body.Command,
		})
		if err != nil {
			c.JSON(500, gin.H{"error": "no se pudo enviar al agente"})
			return
		}
		log.Printf("Comando %s enviado a %s", body.Command, agent.Hostname)
		c.JSON(200, gin.H{"status": "sent", "commandId": commandID})
	})

	r.GET("/ws/agent", func(c *gin.Context) {
		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			log.Println("upgrade agent:", err)
			return
		}
		handleAgentConnection(hub, conn)
	})

	r.GET("/ws/dashboard", func(c *gin.Context) {
		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			log.Println("upgrade dashboard:", err)
			return
		}
		handleDashboardConnection(hub, conn)
	})

	log.Println("Servidor corriendo en http://localhost:8080")
	r.Run(":8080")
}

func handleAgentConnection(hub *Hub, conn *websocket.Conn) {
	var registration struct {
		Type     string `json:"type"`
		Hostname string `json:"hostname"`
		OS       string `json:"os"`
	}
	if err := conn.ReadJSON(&registration); err != nil {
		log.Println("registro fallido:", err)
		conn.Close()
		return
	}

	agent := &Agent{
		ID:            uuid.New().String(),
		Hostname:      registration.Hostname,
		OS:            registration.OS,
		ConnectedAt:   time.Now(),
		conn:          conn,
		streamViewers: make(map[*Dashboard]bool),
	}

	hub.mu.Lock()
	hub.agents[agent.ID] = agent
	hub.mu.Unlock()

	log.Printf("Agente conectado: %s (%s)", agent.Hostname, agent.ID)

	hub.broadcastToDashboards(map[string]interface{}{
		"type":  "agent_connected",
		"agent": agent,
	})

	agent.sendJSON(map[string]interface{}{
		"type": "registered",
		"id":   agent.ID,
	})

	for {
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			break
		}

		// Mensajes binarios = frames de pantalla
		if messageType == websocket.BinaryMessage {
			if len(data) > 0 && data[0] == 0x01 {
				// Reenviar a los dashboards que están viendo
				agent.streamMu.RLock()
				viewers := make([]*Dashboard, 0, len(agent.streamViewers))
				for d := range agent.streamViewers {
					viewers = append(viewers, d)
				}
				agent.streamMu.RUnlock()

				// Frame: prefijar con info para identificar el agente
				// Estructura: [0x01][16 bytes UUID-like del agentId truncado][JPEG]
				// Para simplificar, mandamos solo el JPEG y avisamos por canal
				// qué agente está streameando.
				// Estrategia simple: cada dashboard solo ve un agente a la vez,
				// así que asumimos que el frame que llega es del agente que pidió.
				jpegData := data[1:]
				for _, d := range viewers {
					d.sendBinary(jpegData)
				}
			}
			continue
		}

		// Mensajes JSON normales
		var msg map[string]interface{}
		if err := json_unmarshal(data, &msg); err != nil {
			log.Printf("JSON inválido del agente: %v", err)
			continue
		}

		msgType, _ := msg["type"].(string)
		switch msgType {
		case "metrics":
			data, _ := msg["data"].(map[string]interface{})
			agent.LastMetrics = data
			hub.broadcastToDashboards(map[string]interface{}{
				"type":      "metrics",
				"agentId":   agent.ID,
				"timestamp": msg["timestamp"],
				"data":      data,
			})
		case "command_ack", "command_result", "stream_started", "stream_stopped":
			msg["agentId"] = agent.ID
			hub.broadcastToDashboards(msg)
		}
	}

	hub.mu.Lock()
	delete(hub.agents, agent.ID)
	hub.mu.Unlock()
	conn.Close()

	log.Printf("Agente desconectado: %s", agent.Hostname)
	hub.broadcastToDashboards(map[string]interface{}{
		"type":    "agent_disconnected",
		"agentId": agent.ID,
	})
}

func handleDashboardConnection(hub *Hub, conn *websocket.Conn) {
	dashboard := &Dashboard{conn: conn}

	hub.mu.Lock()
	hub.dashboards[dashboard] = true
	hub.mu.Unlock()

	log.Println("Dashboard conectado")

	dashboard.sendJSON(map[string]interface{}{
		"type":   "agents_list",
		"agents": hub.listAgents(),
	})

	// Trackear qué agente está mirando este dashboard
	var viewingAgent *Agent

	stopViewing := func() {
		if viewingAgent != nil {
			viewingAgent.streamMu.Lock()
			delete(viewingAgent.streamViewers, dashboard)
			remaining := len(viewingAgent.streamViewers)
			viewingAgent.streamMu.Unlock()

			// Si nadie más mira, decirle al agente que pare
			if remaining == 0 {
				viewingAgent.sendJSON(map[string]interface{}{"type": "stop_stream"})
			}
			viewingAgent = nil
		}
	}

	for {
		var msg map[string]interface{}
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}

		msgType, _ := msg["type"].(string)
		switch msgType {
		case "start_stream":
			agentID, _ := msg["agentId"].(string)
			agent, ok := hub.getAgent(agentID)
			if !ok {
				dashboard.sendJSON(map[string]interface{}{
					"type":  "stream_error",
					"error": "agente no encontrado",
				})
				continue
			}

			// Si ya estaba viendo otro, dejar de verlo
			stopViewing()

			viewingAgent = agent
			agent.streamMu.Lock()
			wasEmpty := len(agent.streamViewers) == 0
			agent.streamViewers[dashboard] = true
			agent.streamMu.Unlock()

			// Si es el primer viewer, pedirle al agente que arranque
			if wasEmpty {
				agent.sendJSON(map[string]interface{}{"type": "start_stream"})
			}
			log.Printf("Dashboard ahora viendo stream de %s", agent.Hostname)

		case "stop_stream":
			stopViewing()
		}
	}

	stopViewing()

	hub.mu.Lock()
	delete(hub.dashboards, dashboard)
	hub.mu.Unlock()
	conn.Close()
	log.Println("Dashboard desconectado")
}

// json_unmarshal es un wrapper para no importar encoding/json en todos lados
func json_unmarshal(data []byte, v interface{}) error {
	return jsonUnmarshalImpl(data, v)
}