import { useEffect, useState } from 'react';
import { getJSON, sendJSON } from '../api';
import type { WebhookConfig, WebhookEvent, WebhookEventsResponse } from '../api';

export default function Webhooks({ tenant }: { tenant: string }) {
  const [config, setConfig] = useState<WebhookConfig>({ webhook_url: '', mock_mode: 'ok' });
  const [events, setEvents] = useState<WebhookEvent[]>([]);
  const [statusFilter, setStatusFilter] = useState('');
  const [error, setError] = useState('');
  const [saved, setSaved] = useState('');

  useEffect(() => {
    let alive = true;
    getJSON<WebhookConfig>(`/tenants/${tenant}/webhooks/config`)
      .then((c) => {
        if (alive) setConfig(c);
      })
      .catch((e) => {
        if (alive) setError(String(e));
      });
    return () => {
      alive = false;
    };
  }, [tenant]);

  useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const q = `tenant_id=${encodeURIComponent(tenant)}&limit=100${statusFilter ? `&status=${encodeURIComponent(statusFilter)}` : ''}`;
        const r = await getJSON<WebhookEventsResponse>(`/webhooks/events?${q}`);
        if (alive) setEvents(r.events);
      } catch (e) {
        if (alive) setError(String(e));
      }
    };
    load();
    const id = setInterval(load, 2000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, [tenant, statusFilter]);

  const saveConfig = async () => {
    setError('');
    setSaved('');
    try {
      const updated = await sendJSON<WebhookConfig>(`/tenants/${tenant}/webhooks/config`, 'PUT', config);
      setConfig(updated);
      setSaved('saved');
    } catch (e) {
      setError(String(e));
    }
  };

  const replay = async (id: number) => {
    setError('');
    try {
      await sendJSON<WebhookEvent>(`/webhooks/events/${id}/replay`, 'POST', {});
    } catch (e) {
      setError(String(e));
    }
  };

  return (
    <div>
      <div className="row">
        <label>
          URL <input value={config.webhook_url} onChange={(e) => setConfig({ ...config, webhook_url: e.target.value })} size={46} />
        </label>
        <label>
          Mode{' '}
          <select value={config.mock_mode} onChange={(e) => setConfig({ ...config, mock_mode: e.target.value })}>
            <option value="ok">ok</option>
            <option value="fail">fail</option>
            <option value="slow">slow (10s)</option>
          </select>
        </label>
        <button onClick={saveConfig}>Save</button>
        {saved && <span className="ok">{saved}</span>}
        {error && <span className="err">{error}</span>}
      </div>
      <div className="row">
        <label>
          Status filter{' '}
          <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
            <option value="">all</option>
            <option value="pending">pending</option>
            <option value="delivered">delivered</option>
            <option value="dead">dead</option>
            <option value="superseded">superseded</option>
          </select>
        </label>
      </div>
      <table>
        <thead>
          <tr>
            <th>id</th>
            <th>payout</th>
            <th>event</th>
            <th>state_version</th>
            <th>status</th>
            <th>attempts</th>
            <th>last_status</th>
            <th>latency_ms</th>
            <th>last_error</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {events.map((ev) => (
            <tr key={ev.id}>
              <td>{ev.id}</td>
              <td className="mono">{ev.payout_id}</td>
              <td>{ev.event}</td>
              <td>{ev.state_version}</td>
              <td>{ev.status}</td>
              <td>{ev.attempts}</td>
              <td>{ev.last_status ?? '-'}</td>
              <td>{ev.latency_ms ?? '-'}</td>
              <td>{ev.last_error ?? '-'}</td>
              <td>
                {(ev.status === 'dead' || ev.status === 'superseded') && (
                  <button onClick={() => replay(ev.id)}>Replay</button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
