# Frontend RMM

Panel web de administración del sistema RMM. Muestra todos los equipos conectados, sus métricas en vivo, permite ejecutar acciones de energía y visualizar la pantalla del equipo en tiempo real.

## Stack

- **React 18** — librería UI
- **Vite** — bundler y servidor de desarrollo
- **TailwindCSS 3** — estilos utilitarios
- **Recharts** — gráficas de métricas
- **WebSocket nativo** — comunicación con el backend en tiempo real

## Capturas funcionales

El panel tiene dos vistas principales:

**Vista lista (App)**
- Header con indicador de conexión al servidor
- Grid de tarjetas, una por equipo conectado
- Cada tarjeta muestra hostname, OS y barras animadas de CPU/RAM/Disco
- Las tarjetas se actualizan en tiempo real cuando llegan nuevas métricas

**Vista detalle (modal AgentDetail)**
- Botones de acción: Reiniciar, Apagar, Suspender, Hibernar, Cerrar sesión
- Cada acción pide confirmación antes de enviarse
- Visor de pantalla en vivo con botones Iniciar/Detener
- Tarjetas de métricas actuales (CPU, RAM, Disco, Red)
- Gráfica de líneas con histórico del último minuto (CPU, RAM, Disco)
- Feedback en tiempo real del estado de los comandos

## Estructura de archivos

```
frontend/
├── public/                # Assets estáticos
├── src/
│   ├── App.jsx            # Componente raíz: lista de agentes y estado global
│   ├── AgentDetail.jsx    # Modal de detalle: acciones, streaming, gráficas
│   ├── main.jsx           # Entry point de React
│   └── index.css          # Directivas de Tailwind
├── index.html             # HTML base
├── package.json           # Dependencias y scripts
├── tailwind.config.js     # Configuración de Tailwind
├── postcss.config.js      # Configuración de PostCSS
├── vite.config.js         # Configuración de Vite
└── README.md              # Este archivo
```

## Cómo funciona

### Estado global (en App.jsx)

```javascript
agents          // Lista de agentes conectados
metricsMap      // Mapa agentId -> últimas métricas
commandFeedback // Mapa agentId -> resultado del último comando
selectedAgentId // ID del agente cuyo modal está abierto (o null)
```

### Conexión WebSocket

Al montarse, `App.jsx`:

1. Hace un `fetch('/api/agents')` para obtener el snapshot inicial
2. Abre una conexión a `ws://localhost:8080/ws/dashboard`
3. Escucha mensajes y actualiza el estado según el `type`

```javascript
ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);
  if (msg.type === 'metrics') { /* actualizar metricsMap */ }
  if (msg.type === 'agent_connected') { /* push a agents */ }
  // ...
}
```

El mismo WebSocket se usa para enviar mensajes al backend (start_stream, stop_stream) y para recibir frames binarios de la pantalla.

### Streaming de pantalla

Cuando el usuario hace clic en "Iniciar" en el modal:

1. El frontend envía `{ type: 'start_stream', agentId }` por WebSocket
2. El backend reenvía la orden al agente correspondiente
3. El agente empieza a capturar la pantalla y enviar frames JPEG (~7 fps, calidad 60)
4. El backend reenvía cada frame al frontend que lo solicitó
5. El frontend recibe el `Blob` binario y lo dibuja en un `<canvas>` con `drawImage()`

Cada frame revoca su `objectURL` para evitar memory leaks.

### Acciones de energía

Las acciones usan REST (no WebSocket) porque son peticiones one-shot:

```javascript
fetch(`/api/agents/${agent.id}/command`, {
  method: 'POST',
  body: JSON.stringify({ command: 'reboot' })
})
```

El feedback (`command_ack`, `command_result`) llega después por WebSocket.

## Instalación para desarrollo

### Requisitos previos

- [Node.js 18+](https://nodejs.org/) (incluye npm)
- El backend debe estar corriendo en `http://localhost:8080`

### Pasos

1. Entrar a la carpeta del frontend:

```bash
cd frontend
```

2. Instalar dependencias:

```bash
npm install
```

3. Levantar servidor de desarrollo:

```bash
npm run dev
```

Vite imprime la URL local, normalmente `http://localhost:5173`. Abrir en el navegador.

El servidor de Vite tiene **hot reload**: cualquier cambio en los archivos `.jsx` se refleja al instante sin recargar la página.

## Scripts disponibles

```bash
npm run dev       # Servidor de desarrollo con hot reload
npm run build     # Compilar para producción (genera dist/)
npm run preview   # Servir la versión compilada localmente para probar
npm run lint      # Linter (si está configurado)
```

## Compilar para producción

```bash
npm run build
```

Esto genera la carpeta `dist/` con HTML, CSS y JS minificados y optimizados. La estructura típica:

```
dist/
├── index.html
└── assets/
    ├── index-[hash].js
    └── index-[hash].css
```

Esos archivos pueden servirse desde cualquier servidor estático (nginx, Apache) o desde el propio backend Go (ver el README del backend).

## Configuración

Las URLs del backend están hardcodeadas en dos lugares:

**`src/App.jsx`:**
```javascript
const API_URL = 'http://localhost:8080';
const WS_URL = 'ws://localhost:8080/ws/dashboard';
```

**`src/AgentDetail.jsx`:**
```javascript
const API_URL = 'http://localhost:8080';
```

Si el backend no está en `localhost:8080`, ajustar estos valores antes de compilar. Para una solución más robusta, mover a variables de entorno con el prefijo `VITE_`:

```javascript
const API_URL = import.meta.env.VITE_API_URL || 'http://localhost:8080';
```

Y crear un `.env` en la raíz del proyecto:

```
VITE_API_URL=http://192.168.1.50:8080
VITE_WS_URL=ws://192.168.1.50:8080/ws/dashboard
```

## Despliegue

### Opción 1: Servir desde el backend Go

La forma más simple. Compilar el frontend, copiar `dist/` junto al `backend.exe` y configurar Go para servir los estáticos. Ver el README del backend para los detalles.

### Opción 2: Servidor estático separado

Cualquier servidor web sirve la carpeta `dist/`. Configurar el servidor para que las rutas que no son archivos devuelvan `index.html` (SPA fallback). Ejemplo con nginx:

```nginx
server {
    listen 80;
    root /var/www/rmm-frontend/dist;
    index index.html;
    location / {
        try_files $uri $uri/ /index.html;
    }
}
```

### Opción 3: Hosting estático (Netlify, Vercel)

Subir directamente la carpeta `dist/` o conectar el repositorio. Configurar las variables de entorno (`VITE_API_URL`, `VITE_WS_URL`) apuntando al backend público.

## Personalización visual

Los colores y estilos están definidos con clases de Tailwind. Puntos comunes para personalizar:

- **Color de fondo**: `bg-slate-900` en el `App.jsx`
- **Color de tarjetas**: `bg-slate-800`
- **Colores de acciones**: cada acción en `ACTIONS` (en `AgentDetail.jsx`) tiene su propio color
- **Colores de métricas**: definidos en cada `MetricCard` y en las líneas de Recharts

Para cambiar la paleta global, editar `tailwind.config.js`.

## Limitaciones

- **Sin autenticación**: cualquier persona que abra la URL puede usar el panel completo. No exponer fuera de redes confiables.
- **Histórico volátil**: la gráfica del último minuto se reinicia cada vez que se abre el modal. No hay almacenamiento persistente.
- **Streaming uno a uno**: cada admin solo puede ver un equipo a la vez. Si dos admins ven el mismo equipo simultáneamente, ambos reciben los frames (esto sí funciona).
- **Sin internacionalización**: textos en español hardcodeados.

## Troubleshooting

**El indicador dice "Desconectado del servidor" en rojo**
El backend no está corriendo o no es accesible. Verificar que esté en `http://localhost:8080`.

**Los estilos de Tailwind no se aplican**
Verificar que `src/index.css` tenga las directivas `@tailwind base/components/utilities` y que `main.jsx` lo importe.

**El visor de pantalla está en negro pero dice "X fps"**
El agente está en Sesión 0 de Windows (corre como servicio sin sesión interactiva). La captura solo funciona si el agente corre dentro de la sesión del usuario. Ejecutar `agent-dev.exe run` desde la sesión del usuario en lugar de instalarlo como servicio.

**Frames muy lentos o se acumulan**
Reducir calidad/fps en el agente (`screen.go`) o cerrar otros dashboards que estén viendo el mismo equipo.

## Próximos pasos

- Migrar URLs a variables de entorno (`VITE_*`)
- Agregar pantalla de login con JWT
- Persistir el histórico de métricas (consumir endpoint `/api/agents/:id/history`)
- Soporte multi-monitor en el visor
- Vista de logs del agente
- Agrupación de equipos en categorías/tags