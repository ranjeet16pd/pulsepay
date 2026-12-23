create table tenants (
    id text primary key,
    name text not null,
    webhook_url text not null default '',
    webhook_secret text not null,
    mock_mode text not null default 'ok' check (mock_mode in ('ok', 'fail', 'slow')),
    created_at timestamptz not null default now()
);

create table accounts (
    id text primary key,
    tenant_id text references tenants(id),
    kind text not null check (kind in ('merchant', 'recipient', 'escrow')),
    balance_cents bigint not null default 0 check (balance_cents >= 0),
    updated_at timestamptz not null default now()
);

create table ledger (
    id bigserial primary key,
    account_id text not null references accounts(id),
    ref_type text not null,
    ref_id text not null,
    delta bigint not null,
    balance_after bigint not null,
    created_at timestamptz not null default now()
);
create index ledger_account_id_id_idx on ledger (account_id, id);

create table transfers (
    id text primary key,
    tenant_id text not null references tenants(id),
    from_account text not null references accounts(id),
    to_account text not null references accounts(id),
    amount_cents bigint not null check (amount_cents > 0),
    created_at timestamptz not null default now()
);

create table idempotency (
    tenant_id text not null,
    key text not null,
    request_hash text not null,
    status text not null check (status in ('in_progress', 'done')),
    response_status int,
    response_body jsonb,
    locked_until timestamptz not null default now(),
    created_at timestamptz not null default now(),
    primary key (tenant_id, key)
);

create table payout_batches (
    id text primary key,
    tenant_id text not null references tenants(id),
    filename text not null,
    file_path text not null,
    status text not null check (status in ('queued', 'parsing', 'done', 'failed')),
    rows_total int not null default 0,
    rows_processed int not null default 0,
    rows_ok int not null default 0,
    rows_error int not null default 0,
    last_row_number int not null default 0,
    locked_until timestamptz,
    error text,
    created_at timestamptz not null default now(),
    started_at timestamptz,
    finished_at timestamptz
);
create index payout_batches_claim_idx on payout_batches (status, created_at);

create table payouts (
    id uuid primary key,
    tenant_id text not null references tenants(id),
    batch_id text not null references payout_batches(id),
    external_ref text not null,
    recipient_account_id text not null references accounts(id),
    amount_cents bigint not null check (amount_cents > 0),
    updated_at_src timestamptz not null,
    state text not null check (state in ('CREATED', 'SETTLED', 'FAILED')),
    version int not null default 1,
    fee_cents bigint not null default 0,
    error_code text,
    created_at timestamptz not null default now(),
    settled_at timestamptz,
    unique (tenant_id, external_ref)
);
create index payouts_tenant_id_id_desc_idx on payouts (tenant_id, id desc);
create index payouts_created_idx on payouts (state) where state = 'CREATED';
create index payouts_tenant_settled_idx on payouts (tenant_id, coalesce(settled_at, created_at) desc);

create table payout_batch_errors (
    id bigserial primary key,
    batch_id text not null references payout_batches(id),
    row_number int not null,
    raw_line text not null check (char_length(raw_line) <= 1024),
    reason text not null,
    unique (batch_id, row_number)
);

create table webhook_events (
    id bigserial primary key,
    tenant_id text not null references tenants(id),
    payout_id uuid not null references payouts(id),
    event text not null,
    state_version int not null,
    payload jsonb not null,
    status text not null default 'pending' check (status in ('pending', 'delivered', 'dead', 'superseded')),
    attempts int not null default 0,
    next_attempt_at timestamptz not null default now(),
    locked_until timestamptz,
    last_status int,
    last_error text,
    created_at timestamptz not null default now(),
    delivered_at timestamptz
);
create index webhook_events_claim_idx on webhook_events (status, next_attempt_at);
create index webhook_events_payout_idx on webhook_events (payout_id, id);

insert into tenants (id, name, webhook_url, webhook_secret, mock_mode) values
    ('t_demo_a', 'Demo Merchant A', 'http://api:8080/mock-webhook/t_demo_a', 'whsec_demo_a_7f3c9a', 'ok'),
    ('t_demo_b', 'Demo Merchant B', 'http://api:8080/mock-webhook/t_demo_b', 'whsec_demo_b_2e8d41', 'slow');

insert into accounts (id, tenant_id, kind, balance_cents) values
    ('treasury', null, 'escrow', 100000000000),
    ('platform_fee_escrow', null, 'escrow', 0);

insert into ledger (account_id, ref_type, ref_id, delta, balance_after) values
    ('treasury', 'seed', 'initial', 100000000000, 100000000000);
