package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kardianos/service"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
)

// program implementa la interfaz service.Interface
type program struct {
	stopCh chan struct{}
	cfg    *Config
}

func (p *program) Start(s service.Service) error {
	p.stopCh = make(chan struct{})
	go p.run()
	return nil
}

func (p *program) Stop(s service.Service) error {
	log.Println("Servicio deteniéndose...")
	close(p.stopCh)
	// Le damos un segundo para limpiar
	time.Sleep(1 * time.Second)
	return nil
}

func (p *program) run() {
	hostname, _ := os.Hostname()
	log.Printf("Agente iniciado. Hostname=%s, Server=%s", hostname, p.cfg.ServerURL)

	for {
		select {
		case <-p.stopCh:
			return
		default:
		}

		log.Println("Conectando al servidor...")
		err := connectAndRun(p.cfg.ServerURL, hostname, p.stopCh)
		if err != nil {
			log.Printf("Conexión perdida: %v. Reintentando en 5s...", err)
		}

		// Esperar 5s o salir si se detiene el servicio
		select {
		case <-p.stopCh:
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func main() {
	// Cargar config primero
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error cargando config: %v\n", err)
		os.Exit(1)
	}

	// Setup de logs a archivo
	logFile, err := setupLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error setup log: %v\n", err)
	} else {
		defer logFile.Close()
	}

	svcConfig := &service.Config{
		Name:        "RMMAgent",
		DisplayName: "RMM Agent",
		Description: "Agente de monitoreo y gestión remota",
	}

	prg := &program{cfg: cfg}
	s, err := service.New(prg, svcConfig)
	if err != nil {
		log.Fatal(err)
	}

	// Manejo de comandos: install, uninstall, start, stop, run
	if len(os.Args) > 1 {
		action := os.Args[1]
		switch action {
		case "install":
			if err := s.Install(); err != nil {
				log.Fatalf("Error instalando servicio: %v", err)
			}
			fmt.Println("Servicio instalado correctamente.")
			fmt.Println("Iniciar con: agent.exe start")
			return
		case "uninstall":
			s.Stop()
			if err := s.Uninstall(); err != nil {
				log.Fatalf("Error desinstalando: %v", err)
			}
			fmt.Println("Servicio desinstalado.")
			return
		case "start":
			if err := s.Start(); err != nil {
				log.Fatalf("Error iniciando: %v", err)
			}
			fmt.Println("Servicio iniciado.")
			return
		case "stop":
			if err := s.Stop(); err != nil {
				log.Fatalf("Error deteniendo: %v", err)
			}
			fmt.Println("Servicio detenido.")
			return
		case "config":
			handleConfigCommand()
			return
		case "run":
			// run = ejecutar en primer plano (modo desarrollo)
			break
		default:
			fmt.Printf("Comando desconocido: %s\n", action)
			printUsage()
			return
		}
	}

	// Ejecutar como servicio (o en primer plano si se llamó con "run")
	if err := s.Run(); err != nil {
		log.Fatal(err)
	}
}

func printUsage() {
	fmt.Println("Uso:")
	fmt.Println("  agent.exe install         Instalar como servicio Windows")
	fmt.Println("  agent.exe uninstall       Desinstalar servicio")
	fmt.Println("  agent.exe start           Iniciar servicio")
	fmt.Println("  agent.exe stop            Detener servicio")
	fmt.Println("  agent.exe run             Ejecutar en primer plano")
	fmt.Println("  agent.exe config -server <url>   Configurar URL del servidor")
}

// handleConfigCommand permite cambiar la URL del servidor desde CLI
func handleConfigCommand() {
	fs := flag.NewFlagSet("config", flag.ExitOnError)
	serverURL := fs.String("server", "", "URL del servidor WebSocket (ej: ws://192.168.1.10:8080/ws/agent)")
	fs.Parse(os.Args[2:])

	if *serverURL == "" {
		fs.Usage()
		return
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	cfg.ServerURL = *serverURL
	if err := saveConfig(cfg); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Configuración actualizada. Server: %s\n", *serverURL)
	fmt.Println("Reinicia el servicio para aplicar: agent.exe stop && agent.exe start")
}

// --- Lógica de conexión (igual que antes pero recibe stopCh) ---

func connectAndRun(serverURL, hostname string, stopCh <-chan struct{}) error {
	conn, _, err := websocket.DefaultDialer.Dial(serverURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	writeMu := &sync.Mutex{}
	sendJSON := func(v interface{}) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(v)
	}

	if err := sendJSON(map[string]interface{}{
		"type":     "register",
		"hostname": hostname,
		"os":       runtime.GOOS + " " + runtime.GOARCH,
	}); err != nil {
		return err
	}

	var response map[string]interface{}
	if err := conn.ReadJSON(&response); err != nil {
		return err
	}
	log.Printf("Registrado con ID: %v", response["id"])

	streamer := NewScreenStreamer(conn, writeMu)
	defer streamer.Stop()

	readDone := make(chan error, 1)
	go func() {
		for {
			var msg map[string]interface{}
			if err := conn.ReadJSON(&msg); err != nil {
				readDone <- err
				return
			}
			handleServerMessage(msg, sendJSON, streamer)
		}
	}()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	var prevNet net.IOCountersStat
	prevNetTime := time.Now()
	if counters, err := net.IOCounters(false); err == nil && len(counters) > 0 {
		prevNet = counters[0]
	}

	for {
		select {
		case <-stopCh:
			log.Println("Recibida señal de stop, cerrando conexión...")
			return nil
		case <-ticker.C:
			metrics := collectMetrics(&prevNet, &prevNetTime)
			if err := sendJSON(map[string]interface{}{
				"type":      "metrics",
				"timestamp": time.Now().Unix(),
				"data":      metrics,
			}); err != nil {
				return err
			}
		case err := <-readDone:
			return err
		}
	}
}

func handleServerMessage(msg map[string]interface{}, sendJSON func(interface{}) error, streamer *ScreenStreamer) {
	msgType, _ := msg["type"].(string)
	switch msgType {
	case "command":
		cmd, _ := msg["command"].(string)
		commandID, _ := msg["commandId"].(string)
		log.Printf("Ejecutando comando: %s", cmd)

		sendJSON(map[string]interface{}{
			"type":      "command_ack",
			"commandId": commandID,
			"command":   cmd,
			"status":    "executing",
		})

		go func() {
			time.Sleep(500 * time.Millisecond)
			if err := executeCommand(cmd); err != nil {
				log.Printf("Error ejecutando %s: %v", cmd, err)
				sendJSON(map[string]interface{}{
					"type":      "command_result",
					"commandId": commandID,
					"command":   cmd,
					"status":    "error",
					"error":     err.Error(),
				})
			}
		}()

	case "start_stream":
		streamer.Start()
		sendJSON(map[string]interface{}{"type": "stream_started"})

	case "stop_stream":
		streamer.Stop()
		sendJSON(map[string]interface{}{"type": "stream_stopped"})
	}
}

func collectMetrics(prevNet *net.IOCountersStat, prevNetTime *time.Time) map[string]interface{} {
	m := make(map[string]interface{})

	if cpuPercent, err := cpu.Percent(0, false); err == nil && len(cpuPercent) > 0 {
		m["cpu"] = cpuPercent[0]
	} else {
		m["cpu"] = 0.0
	}

	if cores, err := cpu.Counts(true); err == nil {
		m["cpuCores"] = cores
	}

	if vmem, err := mem.VirtualMemory(); err == nil {
		m["memTotal"] = vmem.Total
		m["memUsed"] = vmem.Used
		m["memPercent"] = vmem.UsedPercent
	}

	diskPath := "/"
	if runtime.GOOS == "windows" {
		diskPath = "C:\\"
	}
	if du, err := disk.Usage(diskPath); err == nil {
		m["diskTotal"] = du.Total
		m["diskUsed"] = du.Used
		m["diskPercent"] = du.UsedPercent
	}

	if counters, err := net.IOCounters(false); err == nil && len(counters) > 0 {
		now := time.Now()
		elapsed := now.Sub(*prevNetTime).Seconds()
		if elapsed > 0 {
			m["netRxPerSec"] = float64(counters[0].BytesRecv-prevNet.BytesRecv) / elapsed
			m["netTxPerSec"] = float64(counters[0].BytesSent-prevNet.BytesSent) / elapsed
		}
		*prevNet = counters[0]
		*prevNetTime = now
	}

	return m
}
