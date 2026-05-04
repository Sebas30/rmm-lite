# Backend RMM

Servidor central del sistema RMM. Hace de hub entre los agentes Windows y los dashboards web: recibe métricas de los agentes, rutea comandos del dashboard al agente correcto y reenvía los frames de pantalla al admin que los está viendo.

## Stack

- **Go 1.22+**
- **Gin** — framework HTTP
- **Gorilla WebSocket** — conexiones bidireccionales persistentes
- **gin-contrib/cors** — middleware CORS para permitir el frontend
- **google/uuid** — identificadores únicos para agentes y comandos

## Arquitectura interna

El backend mantiene en memoria un **Hub** central que tiene dos mapas:

- `agents` — todos los agentes conectados, indexados por su ID
- `dashboards` — todas las conexiones del panel web

Cuando un agente envía métricas, el Hub las reenvía a todos los dashboards conectados. Cuando el dashboard solicita streaming de pantalla de un agente, el backend registra qué dashboard lo está viendo y rutea los frames JPEG solo a esos clientes.

```
┌────────────────────────────────────────────────────┐
│                       Hub                          │
│  ┌──────────────────┐    ┌──────────────────────┐  │
│  │ agents           │    │ dashboards           │  │
│  │ ├─ uuid1: Agent  │    │ ├─ ws conn 1         │  │
│  │ ├─ uuid2: Agent  │    │ └─ ws conn 2         │  │
│  │ └─ uuid3: Agent  │    │                      │  │
│  └──────────────────┘    └──────────────────────┘  │
└────────────────────────────────────────────────────┘
```

Cada `Agent` también tiene una lista de `streamViewers` (dashboards que están mirando su pantalla en ese momento). El streaming solo se activa si hay al menos un viewer y se detiene cuando todos se desconectan.

## Endpoints

### REST

| Método | Ruta | Descripción |
|--------|------|-------------|
| `GET` | `/api/agents` | Lista todos los agentes conectados con sus últimas métricas |
| `POST` | `/api/agents/:id/command` | Envía un comando al agente. Body: `{"command": "reboot"}`. Comandos válidos: `reboot`, `shutdown`, `suspend`, `hibernate`, `logout` |

### WebSocket

| Ruta | Cliente | Descripción |
|------|---------|-------------|
| `/ws/agent` | Agente Windows | Conexión persistente del agente. Envía registro inicial, métricas y frames de pantalla |
| `/ws/dashboard` | Panel web | Conexión del frontend. Recibe actualizaciones en tiempo real y solicita streams |

### Mensajes WebSocket

**De agente a backend:**
- `register` — primer mensaje, identifica al agente
- `metrics` — datos de CPU/RAM/disco/red (cada 2s)
- `command_ack`, `command_result` — confirmaciones de ejecución
- `stream_started`, `stream_stopped` — estado del streaming
- Mensajes binarios con prefijo `0x01` — frames JPEG

**De backend a agente:**
- `command` — orden de ejecutar acción de energía
- `start_stream`, `stop_stream` — control del streaming

**De backend a dashboard:**
- `agents_list` — al conectarse, snapshot inicial
- `agent_connected`, `agent_disconnected` — cambios en la flota
- `metrics` — actualización en vivo de un agente específico
- Mensajes binarios — frames JPEG del agente que se está viendo

**De dashboard a backend:**
- `start_stream`, `stop_stream` — solicitar/detener stream de un agente

## Estructura de archivos

```
backend/
├── main.go            # Entry point, configuración del Hub, handlers WS y REST
├── json_helper.go     # Wrapper de encoding/json
├── go.mod             # Dependencias del módulo
├── go.sum             # Checksums
└── README.md          # Este archivo
```

## Instalación para desarrollo

### Requisitos previos
- [Go 1.22+](https://go.dev/dl/)

### Pasos

1. Clonar el repositorio y entrar a la carpeta del backend:

```bash
cd backend
```

2. Descargar dependencias:

```bash
go mod tidy
```

3. Ejecutar:

```bash
go run .
```

El servidor arranca en `http://localhost:8080`. Verás logs en consola cada vez que un agente o dashboard se conecte/desconecte.

### Verificar que funciona

```bash
curl http://localhost:8080/api/agents
```

Debe responder `[]` (lista vacía) o un array con los agentes conectados.

## Compilar a ejecutable

Para producción puedes compilar a un binario único:

```bash
go build -o backend.exe .
```

Esto genera `backend.exe` (Windows) que puedes correr sin necesidad de tener Go instalado en el equipo destino.

Para compilar en otros sistemas:

```bash
# Linux
GOOS=linux GOARCH=amd64 go build -o backend-linux .

# macOS
GOOS=darwin GOARCH=amd64 go build -o backend-mac .
```

## Servir el frontend desde el backend (opcional)

Para tener todo en un solo puerto y ejecutable, después de compilar el frontend con `npm run build` puedes servir los estáticos desde Go. Agregar antes de `r.Run()` en `main.go`:

```go
r.Static("/assets", "./dist/assets")
r.GET("/", func(c *gin.Context) {
    c.File("./dist/index.html")
})
r.NoRoute(func(c *gin.Context) {
    c.File("./dist/index.html")
})
```

Copiar la carpeta `frontend/dist/` junto al `backend.exe` y todo queda en `http://localhost:8080`.

## Configuración

Actualmente el puerto y la configuración están hardcodeados en `main.go`. Para cambiarlos editar:

- Puerto: línea `r.Run(":8080")` al final de `main()`
- CORS: `r.Use(cors.Default())` permite todos los orígenes — restringir en producción

## Limitaciones

- **Sin persistencia**: todo el estado vive en memoria. Si el backend se reinicia, se pierden las conexiones (los agentes reconectan automáticamente, pero el histórico no).
- **Sin autenticación**: cualquiera puede conectarse al panel y enviar comandos. No usar fuera de una red confiable.
- **Single-instance**: no hay clustering ni balanceo. Para muchos agentes (>500) considerar añadir Redis para estado compartido.

## Logs

Por defecto Gin imprime todas las peticiones HTTP a stdout. Las conexiones/desconexiones de WebSockets se loguean con prefijo de timestamp:

```
2024/01/15 10:23:45 Agente conectado: PC-OFICINA-01 (a3f2-...)
2024/01/15 10:24:12 Comando reboot enviado a PC-OFICINA-01
2024/01/15 10:24:13 Dashboard ahora viendo stream de PC-OFICINA-01
```

## Troubleshooting

**Error: "address already in use"**
Otro proceso está usando el puerto 8080. Cambia el puerto en `main.go` o detén el proceso conflictivo:

```bash
# Windows
netstat -ano | findstr :8080
taskkill /PID <pid> /F
```

**Los agentes no se conectan**
Verificar que el agente apunte a la IP correcta del backend. Ver `C:\ProgramData\RMMAgent\config.json` en el equipo del agente.

**CORS errors en el navegador**
El middleware `cors.Default()` permite todo. Si modificas la config de CORS y rompes algo, revertir a `cors.Default()` para diagnosticar.

## Cómo extender

- **Agregar un nuevo comando**: añadirlo al mapa `validCommands` en `main.go` y al `switch` de `executeCommand` en el agente (`commands_windows.go`).
- **Persistir métricas**: agregar capa de PostgreSQL/TimescaleDB en `handleAgentConnection` cuando se reciba un mensaje tipo `metrics`.
- **Autenticación**: añadir middleware JWT a las rutas REST y validar token en el handshake del WebSocket.