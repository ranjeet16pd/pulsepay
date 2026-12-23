import { useState } from 'react';
import type { WebhookEventsResponse } from '../api';

type StressResult = { pass: number; fail: number; note: string };

async function postTransfer(from: string, to: string): Promise<number> {
  const res = await fetch('/transfers', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Tenant-Id': 't_demo_a' },
    body: JSON.stringify({ tenant_id: 't_demo_a', from_account: from, to_account: to, amount_cents: 1000 }),
  });
  return res.status;
}

async function uploadBurst(tenant: string, recipient: string): Promise<number> {
  const now = Date.now();
  const lines = ['external_ref,recipient_account_id,amount_cents,updated_at'];
  for (let i = 0; i < 4; i++) {
    lines.push(`burst_${tenant}_${now}_${i},${recipient},1000,${new Date().toISOString()}`);
  }
  const fd = new FormData();
  fd.append('file', new File([lines.join('\n') + '\n'], `${tenant}-burst.csv`, { type: 'text/csv' }));
  const res = await fetch(`/tenants/${tenant}/payout-batches`, { method: 'POST', body: fd });
  return res.status;
}

async function deliveredCount(tenant: string): Promise<number> {
  const res = await fetch(`/webhooks/events?tenant_id=${encodeURIComponent(tenant)}&status=delivered&limit=500`);
  if (!res.ok) return 0;
  const body = (await res.json()) as WebhookEventsResponse;
  return body.events.length;
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export default function Stress() {
  const [transfers, setTransfers] = useState<StressResult | null>(null);
  const [analytics, setAnalytics] = useState<StressResult | null>(null);
  const [webhooks, setWebhooks] = useState<StressResult | null>(null);
  const [busy, setBusy] = useState('');

  const runTransfers = async () => {
    setBusy('transfers');
    setTransfers(null);
    const a = 'acct_demo_a_merchant';
    const b = 'acct_demo_a_recipient';
    const jobs: Promise<number>[] = [];
    for (let i = 0; i < 50; i++) {
      jobs.push(i % 2 === 0 ? postTransfer(a, b) : postTransfer(b, a));
    }
    const statuses = await Promise.all(jobs);
    const pass = statuses.filter((s) => s === 201).length;
    const fail = statuses.length - pass;
    const serverErr = statuses.filter((s) => s >= 500).length;
    setTransfers({ pass, fail, note: serverErr ? `5xx: ${serverErr}` : 'no 5xx' });
    setBusy('');
  };

  const runAnalytics = async () => {
    setBusy('analytics');
    setAnalytics(null);
    const jobs: Promise<Response>[] = [];
    for (let i = 0; i < 100; i++) {
      jobs.push(fetch('/tenants/t_demo_a/analytics'));
    }
    const responses = await Promise.all(jobs);
    let pass = 0;
    const cache: Record<string, number> = {};
    responses.forEach((r) => {
      if (r.ok) pass++;
      const xc = r.headers.get('X-Cache') ?? 'none';
      cache[xc] = (cache[xc] ?? 0) + 1;
    });
    const note = Object.entries(cache)
      .map(([k, v]) => `${k}:${v}`)
      .join(' ');
    setAnalytics({ pass, fail: responses.length - pass, note });
    setBusy('');
  };

  const runWebhooks = async () => {
    setBusy('webhooks');
    setWebhooks(null);
    const healthyBase = await deliveredCount('t_demo_a');
    const slowBase = await deliveredCount('t_demo_b');
    const [s1, s2] = await Promise.all([
      uploadBurst('t_demo_a', 'acct_demo_a_recipient'),
      uploadBurst('t_demo_b', 'acct_demo_b_recipient'),
    ]);
    const pass = [s1, s2].filter((s) => s === 202).length;
    const fail = 2 - pass;
    let hDelta = 0;
    let sDelta = 0;
    for (let i = 0; i < 30; i++) {
      await sleep(500);
      hDelta = (await deliveredCount('t_demo_a')) - healthyBase;
      sDelta = (await deliveredCount('t_demo_b')) - slowBase;
      if (hDelta >= 4 && sDelta >= 4) break;
    }
    setWebhooks({
      pass,
      fail,
      note: `healthy delivered ${hDelta}/4, slow delivered ${sDelta}/4`,
    });
    setBusy('');
  };

  const show = (r: StressResult | null) =>
    r ? (
      <span>
        <span className="ok">pass {r.pass}</span> / <span className="err">fail {r.fail}</span> ({r.note})
      </span>
    ) : null;

  return (
    <div>
      <div className="row">
        <button onClick={runTransfers} disabled={busy !== ''}>
          50 concurrent opposing transfers
        </button>
        {show(transfers)}
      </div>
      <div className="row">
        <button onClick={runAnalytics} disabled={busy !== ''}>
          100 simultaneous analytics refreshes
        </button>
        {show(analytics)}
      </div>
      <div className="row">
        <button onClick={runWebhooks} disabled={busy !== ''}>
          Webhook burst: slow + healthy tenant
        </button>
        {show(webhooks)}
      </div>
    </div>
  );
}
