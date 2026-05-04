# RMM — Remote Monitoring & Management

Sistema ligero de gestión y monitoreo remoto para equipos Windows. Permite administrar una flota de computadores desde un panel web centralizado: ver su rendimiento en tiempo real, ejecutar acciones de energía (reiniciar, apagar, suspender, hibernar, cerrar sesión) y observar la pantalla del equipo en vivo.

Inspirado en herramientas como NinjaOne, Tactical RMM y MeshCentral, pero construido desde cero con un stack moderno y mínimo.

## Características

- **Monitoreo en tiempo real** de CPU, RAM, disco y red, con histórico graficado
- **Acciones de energía remotas**: reiniciar, apagar, suspender, hibernar, cerrar sesión
- **Streaming de pantalla en vivo** vía JPEG sobre WebSocket
- **Multi-equipo**: panel central que muestra todos los agentes conectados
- **Reconexión automática**: el agente se reconecta solo si pierde el servidor
- **Servicio Windows nativo**: el agente arranca con el sistema, sin intervención del usuario
- **Binario único sin dependencias**: el agente es un solo `.exe` desplegable

## Arquitectura

El sistema tiene tres componentes que se comunican entre sí:

```
┌──────────────────┐         ┌──────────────────┐         ┌──────────────────┐
│  Agente Windows  │ ──WS──> │   Backend Go     │ <──WS── │  Frontend React  │
│  (Go + servicio) │ <──WS── │  (Gin + Hub WS)  │ ──WS──> │  (Panel web)     │
└──────────────────┘         └──────────────────┘         └──────────────────┘
```

- **Agente**: corre como servicio Windows en cada equipo gestionado. Recolecta métricas, ejecuta comandos del sistema y captura la pantalla cuando se le pide.
- **Backend**: servidor central que recibe conexiones de agentes y dashboards, mantiene el estado en memoria y rutea mensajes entre ambos.
- **Frontend**: panel de administración web donde se visualiza todo y se disparan acciones.

La comunicación es por **WebSockets** sobre TCP — los agentes mantienen una conexión persistente con el servidor y reciben órdenes en tiempo real.

## Stack tecnológico

### Backend
- **Go 1.22+** — lenguaje principal
- **Gin** — framework HTTP
- **Gorilla WebSocket** — manejo de conexiones WS
- **UUID** — identificadores únicos de agentes y comandos

### Agente
- **Go 1.22+** — compilado a binario nativo para Windows
- **gopsutil** — recolección de métricas multiplataforma (CPU, RAM, disco, red)
- **kbinani/screenshot** — captura de pantalla
- **kardianos/service** — abstracción para correr como servicio Windows
- **golang.org/x/sys/windows** — APIs nativas de Windows para suspender/hibernar

### Frontend
- **React 18** — framework UI
- **Vite** — bundler y servidor de desarrollo
- **TailwindCSS** — estilos utilitarios
- **Recharts** — gráficas de métricas en tiempo real

## Estructura del repositorio

```
rmm/
├── backend/        # Servidor Go (API REST + Hub de WebSockets)
├── agent/          # Cliente Go para Windows (servicio)
├── frontend/       # Panel web React
└── README.md       # Este archivo
```

Cada subcarpeta tiene su propio README con instrucciones detalladas de instalación y desarrollo.

## Inicio rápido

### Requisitos previos
- [Go 1.22+](https://go.dev/dl/)
- [Node.js 18+](https://nodejs.org/)
- Windows 10/11 (para el agente)

### Levantar el sistema en local

Necesitas tres terminales abiertas, una por componente:

**Terminal 1 — Backend:**
```bash
cd backend
go mod tidy
go run .
```

**Terminal 2 — Agente:**
```bash
cd agent
go mod tidy
go run .
```

**Terminal 3 — Frontend:**
```bash
cd frontend
npm install
npm run dev
```

Abrir el navegador en `http://localhost:5173`.

## Flujo de uso

1. El admin abre el panel web y ve la lista de equipos conectados.
2. Hace clic en un equipo para ver su detalle: métricas en vivo, gráficas, botones de acción y visor de pantalla.
3. Para acciones de energía: clic en el botón → confirmación → el comando viaja al agente que lo ejecuta en el equipo destino.
4. Para ver la pantalla: clic en "Iniciar" — el agente comienza a enviar frames JPEG que se renderizan en un canvas.

## Limitaciones conocidas

- **Captura desde Sesión 0**: cuando el agente corre como servicio Windows, lo hace en la Sesión 0 del sistema, separada de la sesión interactiva del usuario. Como consecuencia, la captura de pantalla muestra una pantalla negra. Para ver la pantalla del usuario hay que ejecutar el agente en modo `run` desde la sesión del usuario, o implementar arquitectura de servicio + helper en sesión de usuario (similar a TeamViewer).
- **Solo monitor principal**: la captura solo cubre el primer monitor.
- **Sin persistencia**: las métricas se mantienen en memoria. Al reiniciar el backend se pierde el histórico.
- **Sin autenticación**: cualquiera con acceso a la red puede usar el panel y enviar comandos. Apto solo para LAN/VPN privadas.
- **Sin TLS**: la comunicación es sin encriptar (`ws://`). No exponer fuera de redes confiables sin agregar HTTPS/WSS antes.

## Roadmap

Mejoras planeadas para futuras versiones:

- Autenticación con JWT y roles de usuario
- HTTPS/WSS con certificados (Let's Encrypt)
- Persistencia con PostgreSQL + TimescaleDB para métricas históricas
- Captura de pantalla desde sesión de usuario (helper en sesión interactiva)
- Soporte multi-monitor
- Streaming WebRTC con codec H.264 para reducir ancho de banda
- Soporte Linux y macOS en el agente
- Transferencia de archivos
- Ejecución remota de scripts
- Notificaciones (email/webhook) cuando un equipo se desconecta o satura recursos

## Licencia

Por definir.