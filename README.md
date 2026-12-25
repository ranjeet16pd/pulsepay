# PulsePay

Bulk payout and webhook service. Go 1.22, Postgres 16, Redis 7, and a Vite/React frontend embedded in the API binary. It covers idempotent P2P transfers, 500k-row CSV ingestion with worker crash recovery, settled payouts with fees, signed webhook delivery and replay, keyset payout listing, and cached tenant analytics.

## Run

```
git clone https://github.com/ranjeet16pd/pulsepay.git
cd pulsepay
docker compose up --build
```

Everything starts in one command: Postgres, Redis, API, worker, and the frontend. Seed data (two demo tenants, treasury, platform fee escrow) is created by the initial migration; no external setup is needed. The UI is served at `http://localhost:8080` by the `api` service. `worker` runs ingestion, settlement, and webhook delivery from the same image.

Docker was disabled on the machine I wrote this on, so I did not run compose there. Local checks were `go build ./...`, `go vet ./...`, `go test ./...`, and `npm ci && npm run build` in `web/`.

## Demo data

Migrations seed two tenants, `t_demo_a` and `t_demo_b`, with distinct webhook secrets. Both point their webhook URL at the built-in mock receiver `POST /mock-webhook/{tenantId}`; `t_demo_a` starts in `ok` mode and `t_demo_b` in `slow` mode (10 second delay).

Seeded accounts:

- `treasury` (escrow, funds dev account creation)
- `platform_fee_escrow` (escrow, receives the 1 percent fee)
- `acct_demo_a_merchant`, `acct_demo_a_recipient`
- `acct_demo_b_merchant`, `acct_demo_b_recipient`

## CSV batches

Header and rows:

```
external_ref,recipient_account_id,amount_cents,updated_at
ref_0000001,acct_demo_a_recipient,1250,2026-01-01T00:00:01Z
```

Upload to `POST /tenants/{id}/payout-batches` with multipart field `file`. Invalid rows are written to `payout_batch_errors` and available at `GET /payout-batches/{id}/errors`.

## Generator

With the stack running:

```
docker compose exec api ./gencsv -rows 500000 -out /tmp/test.csv
docker compose cp api:/tmp/test.csv ./test.csv
```

Or locally:

```
go run ./cmd/gencsv -rows 500000 -out payouts.csv -recipient acct_demo_a_recipient
```

The generated file contains duplicate `external_ref` rows with stale and newer `updated_at` values, zero and negative amounts, a malformed timestamp, a missing recipient, and an invalid ref. Use `-out -` to write to stdout. For `t_demo_b`, pass `-recipient acct_demo_b_recipient`.

## API

Auth is out of scope. Tenant comes from the path or the `X-Tenant-Id` header.

- `POST /accounts`, `GET /accounts/{id}`
- `POST /transfers` (supports `Idempotency-Key`)
- `POST /tenants/{id}/payout-batches`, `GET /payout-batches/{id}`, `GET /payout-batches/{id}/errors`
- `GET /tenants/{id}/payouts?cursor=&limit=`
- `GET /tenants/{id}/analytics`
- `GET`/`PUT /tenants/{id}/webhooks/config`
- `GET /webhooks/events?tenant_id=&status=`, `POST /webhooks/events/{id}/replay`
- `POST /mock-webhook/{tenantId}`
- `GET /system/balance`
