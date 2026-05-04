import { useEffect, useState, useRef } from 'react';
import { LineChart, Line, XAxis, YAxis, ResponsiveContainer, Tooltip } from 'recharts';

const API_URL = 'http://localhost:8080';
const MAX_POINTS = 30;

const ACTIONS = [
    { id: 'reboot', label: 'Reiniciar', color: 'bg-blue-600 hover:bg-blue-700', warn: '¿Reiniciar este equipo?' },
    { id: 'shutdown', label: 'Apagar', color: 'bg-red-600 hover:bg-red-700', warn: '¿Apagar este equipo?' },
    { id: 'suspend', label: 'Suspender', color: 'bg-purple-600 hover:bg-purple-700', warn: '¿Suspender este equipo?' },
    { id: 'hibernate', label: 'Hibernar', color: 'bg-indigo-600 hover:bg-indigo-700', warn: '¿Hibernar este equipo?' },
    { id: 'logout', label: 'Cerrar sesión', color: 'bg-amber-600 hover:bg-amber-700', warn: '¿Cerrar sesión?' },
];

function formatBytes(bytes) {
    if (!bytes) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    while (bytes >= 1024 && i < units.length - 1) {
        bytes /= 1024;
        i++;
    }
    return `${bytes.toFixed(1)} ${units[i]}`;
}

export default function AgentDetail({ agent, metrics, commandFeedback, ws, onClose }) {
    const [history, setHistory] = useState([]);
    const [confirmAction, setConfirmAction] = useState(null);
    const [sending, setSending] = useState(false);
    const [streaming, setStreaming] = useState(false);
    const [fps, setFps] = useState(0);
    const canvasRef = useRef(null);
    const lastTimestampRef = useRef(0);
    const frameCountRef = useRef(0);
    const fpsTimerRef = useRef(null);

    // Histórico para gráfica
    useEffect(() => {
        if (!metrics) return;
        const ts = Date.now();
        if (ts === lastTimestampRef.current) return;
        lastTimestampRef.current = ts;

        setHistory(prev => {
            const next = [...prev, {
                time: new Date().toLocaleTimeString(),
                cpu: metrics.cpu || 0,
                mem: metrics.memPercent || 0,
                disk: metrics.diskPercent || 0,
            }];
            return next.slice(-MAX_POINTS);
        });
    }, [metrics]);

    // Recibir frames binarios del WS
    useEffect(() => {
        if (!ws) return;

        const handleMessage = (event) => {
            // Frames de pantalla = mensajes binarios (Blob)
            if (event.data instanceof Blob) {
                renderFrame(event.data);
            }
        };

        ws.addEventListener('message', handleMessage);
        return () => ws.removeEventListener('message', handleMessage);
    }, [ws]);

    // Contador de FPS
    useEffect(() => {
        if (!streaming) return;
        fpsTimerRef.current = setInterval(() => {
            setFps(frameCountRef.current);
            frameCountRef.current = 0;
        }, 1000);
        return () => clearInterval(fpsTimerRef.current);
    }, [streaming]);

    function renderFrame(blob) {
        frameCountRef.current++;
        const url = URL.createObjectURL(blob);
        const img = new Image();
        img.onload = () => {
            const canvas = canvasRef.current;
            if (!canvas) {
                URL.revokeObjectURL(url);
                return;
            }
            // Ajustar canvas al tamaño de la imagen la primera vez
            if (canvas.width !== img.width || canvas.height !== img.height) {
                canvas.width = img.width;
                canvas.height = img.height;
            }
            const ctx = canvas.getContext('2d');
            ctx.drawImage(img, 0, 0);
            URL.revokeObjectURL(url);
        };
        img.onerror = () => URL.revokeObjectURL(url);
        img.src = url;
    }

    function startStream() {
        if (!ws || ws.readyState !== WebSocket.OPEN) {
            alert('No hay conexión con el servidor');
            return;
        }
        ws.send(JSON.stringify({ type: 'start_stream', agentId: agent.id }));
        setStreaming(true);
        frameCountRef.current = 0;
    }

    function stopStream() {
        if (ws && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: 'stop_stream' }));
        }
        setStreaming(false);
        setFps(0);
    }

    // Detener stream al cerrar
    useEffect(() => {
        return () => {
            if (ws && ws.readyState === WebSocket.OPEN) {
                ws.send(JSON.stringify({ type: 'stop_stream' }));
            }
        };
    }, [ws]);

    async function executeAction(actionId) {
        setSending(true);
        try {
            const res = await fetch(`${API_URL}/api/agents/${agent.id}/command`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ command: actionId }),
            });
            const data = await res.json();
            if (!res.ok) alert(`Error: ${data.error || 'desconocido'}`);
        } catch (err) {
            alert(`Error de red: ${err.message}`);
        } finally {
            setSending(false);
            setConfirmAction(null);
        }
    }

    return (
        <div className="fixed inset-0 bg-black/70 flex items-center justify-center p-4 z-50">
            <div className="bg-slate-800 rounded-lg max-w-6xl w-full max-h-[95vh] overflow-y-auto border border-slate-700">
                <div className="flex items-center justify-between p-6 border-b border-slate-700 sticky top-0 bg-slate-800 z-10">
                    <div>
                        <h2 className="text-2xl font-bold">{agent.hostname}</h2>
                        <p className="text-sm text-slate-400">{agent.os}</p>
                    </div>
                    <button onClick={onClose} className="text-slate-400 hover:text-white text-2xl px-2">×</button>
                </div>

                <div className="p-6 space-y-6">
                    {/* Acciones */}
                    <div>
                        <h3 className="text-sm font-semibold mb-3 text-slate-300">Acciones</h3>
                        <div className="flex flex-wrap gap-2">
                            {ACTIONS.map(action => (
                                <button
                                    key={action.id}
                                    onClick={() => setConfirmAction(action)}
                                    disabled={sending}
                                    className={`${action.color} disabled:opacity-50 px-4 py-2 rounded-lg text-sm font-medium transition-colors`}
                                >
                                    {action.label}
                                </button>
                            ))}
                        </div>
                        {commandFeedback && (
                            <div className="mt-3 text-xs text-slate-400">
                                Último comando: <span className="text-slate-200">{commandFeedback.command}</span> — {commandFeedback.status}
                                {commandFeedback.error && <span className="text-red-400"> ({commandFeedback.error})</span>}
                            </div>
                        )}
                    </div>

                    {/* Visor de pantalla */}
                    <div className="bg-slate-900 rounded-lg p-4">
                        <div className="flex items-center justify-between mb-3">
                            <h3 className="text-sm font-semibold text-slate-300">Pantalla en vivo</h3>
                            <div className="flex items-center gap-3">
                                {streaming && <span className="text-xs text-slate-400">{fps} fps</span>}
                                {!streaming ? (
                                    <button onClick={startStream} className="bg-green-600 hover:bg-green-700 px-3 py-1.5 rounded text-sm font-medium">
                                        Iniciar
                                    </button>
                                ) : (
                                    <button onClick={stopStream} className="bg-red-600 hover:bg-red-700 px-3 py-1.5 rounded text-sm font-medium">
                                        Detener
                                    </button>
                                )}
                            </div>
                        </div>
                        <div className="bg-black rounded overflow-hidden flex items-center justify-center" style={{ minHeight: 300 }}>
                            {streaming ? (
                                <canvas ref={canvasRef} className="max-w-full h-auto" />
                            ) : (
                                <div className="text-slate-500 text-sm py-12">
                                    Streaming detenido. Haz clic en "Iniciar" para ver la pantalla.
                                </div>
                            )}
                        </div>
                    </div>

                    {/* Métricas */}
                    {metrics && (
                        <>
                            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
                                <MetricCard label="CPU" value={`${metrics.cpu?.toFixed(1) || 0}%`}
                                    sub={`${metrics.cpuCores || 0} núcleos`} color="bg-blue-500" percent={metrics.cpu || 0} />
                                <MetricCard label="RAM" value={`${metrics.memPercent?.toFixed(1) || 0}%`}
                                    sub={`${formatBytes(metrics.memUsed)} / ${formatBytes(metrics.memTotal)}`}
                                    color="bg-emerald-500" percent={metrics.memPercent || 0} />
                                <MetricCard label="Disco C:" value={`${metrics.diskPercent?.toFixed(1) || 0}%`}
                                    sub={`${formatBytes(metrics.diskUsed)} / ${formatBytes(metrics.diskTotal)}`}
                                    color="bg-amber-500" percent={metrics.diskPercent || 0} />
                                <MetricCard label="Red" value={`↓ ${formatBytes(metrics.netRxPerSec)}/s`}
                                    sub={`↑ ${formatBytes(metrics.netTxPerSec)}/s`} color="bg-purple-500" percent={null} />
                            </div>

                            <div className="bg-slate-900 rounded-lg p-4">
                                <h3 className="text-sm font-semibold mb-3 text-slate-300">Historial (último minuto)</h3>
                                <div className="h-64">
                                    <ResponsiveContainer width="100%" height="100%">
                                        <LineChart data={history}>
                                            <XAxis dataKey="time" stroke="#64748b" tick={{ fontSize: 10 }} />
                                            <YAxis stroke="#64748b" domain={[0, 100]} tick={{ fontSize: 10 }} />
                                            <Tooltip contentStyle={{ backgroundColor: '#1e293b', border: '1px solid #334155', borderRadius: '6px' }} />
                                            <Line type="monotone" dataKey="cpu" stroke="#3b82f6" strokeWidth={2} dot={false} name="CPU %" />
                                            <Line type="monotone" dataKey="mem" stroke="#10b981" strokeWidth={2} dot={false} name="RAM %" />
                                            <Line type="monotone" dataKey="disk" stroke="#f59e0b" strokeWidth={2} dot={false} name="Disco %" />
                                        </LineChart>
                                    </ResponsiveContainer>
                                </div>
                            </div>
                        </>
                    )}
                </div>
            </div>

            {confirmAction && (
                <div className="fixed inset-0 bg-black/80 flex items-center justify-center p-4 z-[60]">
                    <div className="bg-slate-800 rounded-lg max-w-md w-full p-6 border border-slate-600">
                        <h3 className="text-lg font-bold mb-2">Confirmar acción</h3>
                        <p className="text-slate-300 mb-1">{confirmAction.warn}</p>
                        <p className="text-sm text-slate-500 mb-6">Equipo: <span className="text-slate-300">{agent.hostname}</span></p>
                        <div className="flex gap-2 justify-end">
                            <button onClick={() => setConfirmAction(null)} disabled={sending}
                                className="px-4 py-2 rounded-lg bg-slate-700 hover:bg-slate-600 text-sm">
                                Cancelar
                            </button>
                            <button onClick={() => executeAction(confirmAction.id)} disabled={sending}
                                className={`${confirmAction.color} disabled:opacity-50 px-4 py-2 rounded-lg text-sm font-medium`}>
                                {sending ? 'Enviando...' : `Sí, ${confirmAction.label.toLowerCase()}`}
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

function MetricCard({ label, value, sub, color, percent }) {
    return (
        <div className="bg-slate-900 rounded-lg p-4 border border-slate-700">
            <div className="text-xs text-slate-400 mb-1">{label}</div>
            <div className="text-2xl font-bold mb-1">{value}</div>
            <div className="text-xs text-slate-500">{sub}</div>
            {percent !== null && (
                <div className="mt-2 h-1.5 bg-slate-700 rounded-full overflow-hidden">
                    <div className={`h-full ${color} transition-all duration-500`} style={{ width: `${Math.min(percent, 100)}%` }} />
                </div>
            )}
        </div>
    );
}