import { useEffect, useState } from 'react';
import { formatCents, getJSON } from '../api';
import type { Payout, PayoutsResponse } from '../api';

type BalanceResp = { balance_cents: number };

export default function Payouts({ tenant }: { tenant: string }) {
  const [items, setItems] = useState<Payout[]>([]);
  const [next, setNext] = useState('');
  const [cursor, setCursor] = useState('');
  const [stack, setStack] = useState<string[]>([]);
  const [balance, setBalance] = useState<number | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    setCursor('');
    setStack([]);
  }, [tenant]);

  useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const q = cursor ? `&cursor=${encodeURIComponent(cursor)}` : '';
        const r = await getJSON<PayoutsResponse>(`/tenants/${tenant}/payouts?limit=20${q}`);
        if (alive) {
          setItems(r.items);
          setNext(r.next_cursor);
          setError('');
        }
      } catch (e) {
        if (alive) setError(String(e));
      }
    };
    load();
    return () => {
      alive = false;
    };
  }, [tenant, cursor]);

  useEffect(() => {
    let alive = true;
    const poll = async () => {
      try {
        const r = await getJSON<BalanceResp>('/system/balance');
        if (alive) setBalance(r.balance_cents);
      } catch {
        // keep previous balance
      }
    };
    poll();
    const id = setInterval(poll, 2000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, []);

  const goPrev = () => {
    if (stack.length === 0) return;
    const copy = stack.slice();
    const prev = copy.pop() ?? '';
    setStack(copy);
    setCursor(prev);
  };
  const goNext = () => {
    if (!next) return;
    setStack([...stack, cursor]);
    setCursor(next);
  };

  return (
    <div>
      <div className="row">
        <strong>Total system balance:</strong>
        <span className="mono">{balance === null ? '...' : formatCents(balance)}</span>
        {error && <span className="err">{error}</span>}
      </div>
      <table>
        <thead>
          <tr>
            <th>id</th>
            <th>external_ref</th>
            <th>recipient</th>
            <th>amount</th>
            <th>fee</th>
            <th>state</th>
            <th>version</th>
            <th>created</th>
            <th>settled</th>
          </tr>
        </thead>
        <tbody>
          {items.map((p) => (
            <tr key={p.id}>
              <td className="mono">{p.id}</td>
              <td>{p.external_ref}</td>
              <td>{p.recipient_account_id}</td>
              <td>{formatCents(p.amount_cents)}</td>
              <td>{formatCents(p.fee_cents)}</td>
              <td>
                {p.state}
                {p.error_code ? ` (${p.error_code})` : ''}
              </td>
              <td>{p.version}</td>
              <td>{p.created_at}</td>
              <td>{p.settled_at ?? '-'}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <div className="row">
        <button onClick={goPrev} disabled={stack.length === 0}>
          Previous
        </button>
        <button onClick={goNext} disabled={!next}>
          Next
        </button>
      </div>
    </div>
  );
}
