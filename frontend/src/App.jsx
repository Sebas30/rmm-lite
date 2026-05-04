import { useEffect, useState, useRef } from 'react';
import AgentDetail from './AgentDetail';

const API_URL = 'http://localhost:8080';
const WS_URL = 'ws://localhost:8080/ws/dashboard';

function App() {
  const [agents, setAgents] = useState([]);
  const [metricsMap, setMetricsMap] = useState({});
  const [commandFeedback, setCommandFeedback] = useState({}); // agentId -> último feedback
  const [connected, setConnected] = useState(false);
  const [selectedAgentId, setSelectedAgentId] = useState(null);
  const wsRef = useRef(null);

  useEffect(() => {
    fetch(`${API_URL}/api/agents`)
      .then(r => r.json())
      .then(data => {
        setAgents(data || []);
        const initial = {};
        (data || []).forEach(a => {
          if (a.lastMetrics) initial[a.id] = a.lastMetrics;
        });
        setMetricsMap(initial);
      })
      .catch(err => console.error('fetch error:', err));

    const ws = new WebSocket(WS_URL);
    wsRef.current = ws;

    ws.onopen = () => setConnected(true);
    ws.onclose = () => setConnected(false);

    ws.onmessage = (event) => {
      const msg = JSON.parse(event.data);

      if (msg.type === 'agents_list') {
        setAgents(msg.agents || []);
      } else if (msg.type === 'agent_connected') {
        setAgents(prev => [...prev, msg.agent]);
      } else if (msg.type === 'agent_disconnected') {
        setAgents(prev => prev.filter(a => a.id !== msg.agentId));
        setMetricsMap(prev => {
          const next = { ...prev };
          delete next[msg.agentId];
          return next;
        });
      } else if (msg.type === 'metrics') {
        setMetricsMap(prev => ({ ...prev, [msg.agentId]: msg.data }));
      } else if (msg.type === 'command_ack' || msg.type === 'command_result') {
        setCommandFeedback(prev => ({
          ...prev,
          [msg.agentId]: {
            command: msg.command,
            status: msg.status,
            error: msg.error,
            time: Date.now(),
          },
        }));
      }
    };

    return () => ws.close();
  }, []);

  const selectedAgent = agents.find(a => a.id === selectedAgentId);

  return (
    <div className="min-h-screen bg-slate-900 text-slate-100 p-8">
      <div className="max-w-6xl mx-auto">
        <header className="flex items-center justify-between mb-8">
          <h1 className="text-3xl font-bold">RMM Dashboard</h1>
          <div className="flex items-center gap-2">
            <span className={`w-3 h-3 rounded-full ${connected ? 'bg-green-500' : 'bg-red-500'}`} />
            <span className="text-sm text-slate-400">
              {connected ? 'Conectado al servidor' : 'Desconectado'}
            </span>
          </div>
        </header>

        <div className="mb-4 text-slate-400">
          {agents.length} {agents.length === 1 ? 'equipo conectado' : 'equipos conectados'}
        </div>

        {agents.length === 0 ? (
          <div className="bg-slate-800 rounded-lg p-12 text-center text-slate-400">
            No hay equipos conectados. Ejecuta el agente para verlo aquí.
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            {agents.map(agent => {
              const m = metricsMap[agent.id];
              return (
                <button
                  key={agent.id}
                  onClick={() => setSelectedAgentId(agent.id)}
                  className="bg-slate-800 rounded-lg p-6 border border-slate-700 hover:border-blue-500 transition-colors text-left"
                >
                  <div className="flex items-center justify-between mb-3">
                    <h2 className="text-xl font-semibold">{agent.hostname}</h2>
                    <span className="w-2 h-2 bg-green-500 rounded-full animate-pulse" />
                  </div>
                  <div className="text-sm text-slate-400 mb-4">{agent.os}</div>

                  {m ? (
                    <div className="space-y-2 text-sm">
                      <MiniBar label="CPU" value={m.cpu || 0} color="bg-blue-500" />
                      <MiniBar label="RAM" value={m.memPercent || 0} color="bg-emerald-500" />
                      <MiniBar label="Disco" value={m.diskPercent || 0} color="bg-amber-500" />
                    </div>
                  ) : (
                    <div className="text-xs text-slate-500">Esperando métricas...</div>
                  )}
                </button>
              );
            })}
          </div>
        )}

        {selectedAgent && (
          <AgentDetail
            agent={selectedAgent}
            metrics={metricsMap[selectedAgent.id]}
            commandFeedback={commandFeedback[selectedAgent.id]}
            ws={wsRef.current}
            onClose={() => setSelectedAgentId(null)}
          />
        )}
      </div>
    </div>
  );
}

function MiniBar({ label, value, color }) {
  return (
    <div>
      <div className="flex justify-between text-xs mb-1">
        <span className="text-slate-400">{label}</span>
        <span className="text-slate-300 font-mono">{value.toFixed(1)}%</span>
      </div>
      <div className="h-1.5 bg-slate-700 rounded-full overflow-hidden">
        <div className={`h-full ${color} transition-all duration-500`} style={{ width: `${Math.min(value, 100)}%` }} />
      </div>
    </div>
  );
}

export default App;