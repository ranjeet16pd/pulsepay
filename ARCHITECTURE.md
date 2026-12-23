# Architecture

I run one Postgres primary, one Redis, an API process, and a worker with ingestion, settlement, and webhook loops. Both processes run embedded migrations at startup under a Postgres advisory lock, so there is no separate migration job.

Balances are in `accounts.balance_cents` with a `CHECK (>= 0)` as a backstop. Transfers lock both account rows `SELECT ... FOR UPDATE` in ascending id order, then debit with `balance_cents >= $amount` in the `WHERE` clause and check rows affected. Opposing transfers wait on the same first lock, so they do not deadlock or go negative. Ledger and transfer rows commit in the same tx; Go never reads, subtracts, and writes a balance back. Account creation with an initial balance is a transfer from `treasury`, so total funds stay unchanged.

Settlement handles one payout per tx. I lock the payout row, flip state with `UPDATE payouts ... WHERE id=$1 AND state='CREATED' RETURNING version`, compute `fee = amount_cents / 100`, lock merchant, recipient and escrow accounts in ascending id order, debit, credit, write ledger rows, and insert `webhook_events`, all in that tx. A `kill -9` before commit rolls everything back; a second worker sees zero rows on the conditional update and skips. Insufficient funds rolls back and marks `FAILED` with `error_code='insufficient_funds'` in its own tx. Zero-fee payouts skip the escrow ledger row but still emit an event.

A 500k-row CSV is streamed by the API to a temp file on the shared `uploads` volume, then a queued batch row is inserted. The worker claims a batch with `locked_until = now() + 30s`, parses `encoding/csv` in 2000-row chunks, and commits `last_row_number`, counters, and a renewed lease per chunk. After `kill -9`, re-claiming resumes at `last_row_number`; the `unnest` upsert is idempotent and `WHERE excluded.updated_at_src > payouts.updated_at_src AND payouts.state='CREATED'` makes stale re-uploads a no-op. Progress and finish updates carry the lease value, so an expired owner cannot overwrite the new owner.

Payout listing is keyset only: `WHERE tenant_id=$1 AND id < $cursor ORDER BY id DESC LIMIT $limit`, with a base64 cursor. Payout ids are UUIDv7, so rows inserted during ingestion sort above existing rows and a page walk does not skip or repeat.

Webhooks are a transactional outbox. Before sending, the dispatcher marks the event `superseded` if a newer event for the same payout is `pending` or `delivered`, so a retrying CREATED event is dropped once SETTLED exists. Retries sign the same stored payload bytes with HMAC-SHA256 over `t.body`. Six goroutines claim with `FOR UPDATE SKIP LOCKED`; each tenant has a four-slot semaphore, so a 10s slow tenant delays only itself. Failures back off at 1s, 5s, 30s, 2m, 10m, 30m with jitter, six attempts then `dead`.

Analytics uses the `(tenant_id, coalesce(settled_at, created_at) desc)` index. `analytics:{tenant}` lives in Redis with a 10-minute key TTL and a 60-second soft TTL stored in `fetched_at`. Past soft TTL it returns `X-Cache: stale` and refreshes in a goroutine; a `singleflight.Group` collapses concurrent misses into one query. `/system/balance` is cached 5s.

At 100x the single Postgres primary breaks first: settlement writes, ingestion upserts, and reads compete for 25 connections and disk. `webhook_events` grows without bound because delivered rows are never deleted. I would partition `webhook_events` by `created_at` and drop old partitions, split settler and parser into separate queues and worker pools, and move the outbox to a broker.

Auth is out of scope: tenant comes from the path or `X-Tenant-Id`. Docker was disabled on my machine, so I checked `go build`/`go vet`/`go test` (no test files) and `npm ci`/`npm run build`; I did not run compose there.
