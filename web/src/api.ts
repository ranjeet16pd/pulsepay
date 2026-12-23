export interface Batch {
  id: string;
  tenant_id: string;
  filename: string;
  status: string;
  rows_total: number;
  rows_processed: number;
  rows_ok: number;
  rows_error: number;
  error: string | null;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
}

export interface Payout {
  id: string;
  tenant_id: string;
  batch_id: string;
  external_ref: string;
  recipient_account_id: string;
  amount_cents: number;
  updated_at_src: string;
  state: string;
  version: number;
  fee_cents: number;
  error_code: string | null;
  created_at: string;
  settled_at: string | null;
}

export interface PayoutsResponse {
  items: Payout[];
  next_cursor: string;
}

export interface WebhookConfig {
  webhook_url: string;
  mock_mode: string;
}

export interface WebhookEvent {
  id: number;
  tenant_id: string;
  payout_id: string;
  event: string;
  state_version: number;
  status: string;
  attempts: number;
  last_status: number | null;
  last_error: string | null;
  next_attempt_at: string;
  created_at: string;
  delivered_at: string | null;
  latency_ms: number | null;
}

export interface WebhookEventsResponse {
  events: WebhookEvent[];
}

export async function getJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  if (!res.ok) {
    let msg = res.statusText;
    try {
      const body = await res.json();
      if (body && body.error) msg = body.error;
    } catch {
      // keep status text
    }
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
}

export async function sendJSON<T>(url: string, method: string, body: unknown): Promise<T> {
  return getJSON<T>(url, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

export function formatCents(cents: number): string {
  return '$' + (cents / 100).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}
