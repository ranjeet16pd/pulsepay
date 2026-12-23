import { useEffect, useMemo, useState } from 'react';
import type { ChangeEvent, DragEvent } from 'react';
import { getJSON, type Batch } from '../api';

export default function Upload({ tenant }: { tenant: string }) {
  const [file, setFile] = useState<File | null>(null);
  const [batch, setBatch] = useState<Batch | null>(null);
  const [error, setError] = useState('');
  const [uploading, setUploading] = useState(false);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    const id = setInterval(() => setTick((n) => n + 1), 500);
    return () => clearInterval(id);
  }, []);

  useEffect(() => {
    if (!batch || batch.status === 'done' || batch.status === 'failed') return;
    const id = setInterval(async () => {
      try {
        const next = await getJSON<Batch>(`/payout-batches/${batch.id}`);
        setBatch(next);
      } catch (e) {
        setError(String(e));
      }
    }, 500);
    return () => clearInterval(id);
  }, [batch?.id, batch?.status]);

  const rowsPerSec = useMemo(() => {
    if (!batch) return 0;
    const start = new Date(batch.started_at ?? batch.created_at).getTime();
    const secs = (Date.now() - start) / 1000;
    if (secs <= 0) return 0;
    return Math.round(batch.rows_processed / secs);
  }, [batch, tick]);

  const onPick = (e: ChangeEvent<HTMLInputElement>) => {
    setFile(e.target.files && e.target.files[0] ? e.target.files[0] : null);
  };
  const onDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    if (e.dataTransfer.files && e.dataTransfer.files[0]) setFile(e.dataTransfer.files[0]);
  };

  const submit = async () => {
    if (!file) return;
    setUploading(true);
    setError('');
    try {
      const fd = new FormData();
      fd.append('file', file);
      const res = await fetch(`/tenants/${tenant}/payout-batches`, { method: 'POST', body: fd });
      if (!res.ok) {
        let msg = res.statusText;
        try {
          const body = await res.json();
          if (body.error) msg = body.error;
        } catch {
          // ignore
        }
        throw new Error(msg);
      }
      setBatch(await res.json());
    } catch (e) {
      setError(String(e));
    } finally {
      setUploading(false);
    }
  };

  const pct = batch && batch.rows_total > 0 ? Math.min(100, Math.round((batch.rows_processed / batch.rows_total) * 100)) : 0;

  return (
    <div>
      <div className="hint">CSV columns: external_ref, recipient_account_id, amount_cents, updated_at</div>
      <div className="dropzone" onDrop={onDrop} onDragOver={(e) => e.preventDefault()}>
        <input type="file" accept=".csv,text/csv" onChange={onPick} />
        <span>{file ? file.name : 'or drop a CSV file here'}</span>
      </div>
      <div className="row">
        <button onClick={submit} disabled={!file || uploading}>
          {uploading ? 'Uploading...' : 'Upload batch'}
        </button>
        {error && <span className="err">{error}</span>}
      </div>
      {batch && (
        <div>
          <div className="row">
            <span className="mono">{batch.id}</span>
            <span>{batch.status}</span>
            <span>
              rows {batch.rows_processed}/{batch.rows_total}
            </span>
            <span>ok {batch.rows_ok}</span>
            <span>errors {batch.rows_error}</span>
            <span>{rowsPerSec} rows/sec</span>
            {batch.rows_error > 0 && (
              <a href={`/payout-batches/${batch.id}/errors`} target="_blank" rel="noreferrer">
                error CSV
              </a>
            )}
          </div>
          <div className="progress">
            <div style={{ width: `${pct}%` }} />
          </div>
          {batch.error && <div className="err">{batch.error}</div>}
        </div>
      )}
    </div>
  );
}
