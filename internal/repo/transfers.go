package repo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"pulsepay/internal/model"
)

func (r *Repo) InsertTransfer(ctx context.Context, t model.Transfer) (model.Transfer, error) {
	err := r.conn(ctx).QueryRow(ctx,
		`insert into transfers (id, tenant_id, from_account, to_account, amount_cents)
		 values ($1, $2, $3, $4, $5) returning created_at`,
		t.ID, t.TenantID, t.FromAccount, t.ToAccount, t.AmountCents).Scan(&t.CreatedAt)
	return t, err
}

func (r *Repo) InsertIdempotency(ctx context.Context, tenantID, key, hash string) (bool, time.Time, error) {
	var lease time.Time
	err := r.conn(ctx).QueryRow(ctx, `
		insert into idempotency (tenant_id, key, request_hash, status, locked_until)
		values ($1, $2, $3, 'in_progress', now() + ($4 * interval '1 second'))
		on conflict (tenant_id, key) do nothing
		returning locked_until`, tenantID, key, hash, LeaseSeconds).Scan(&lease)
	if err == pgx.ErrNoRows {
		return false, time.Time{}, nil
	}
	if err != nil {
		return false, time.Time{}, err
	}
	return true, lease, nil
}

func (r *Repo) GetIdempotency(ctx context.Context, tenantID, key string) (model.IdempotencyRecord, error) {
	var rec model.IdempotencyRecord
	err := r.conn(ctx).QueryRow(ctx, `
		select request_hash, status, response_status, coalesce(response_body::text, ''), locked_until, created_at
		from idempotency where tenant_id=$1 and key=$2`, tenantID, key).
		Scan(&rec.RequestHash, &rec.Status, &rec.ResponseStatus, &rec.ResponseBody, &rec.LockedUntil, &rec.CreatedAt)
	return rec, err
}

func (r *Repo) TakeoverIdempotency(ctx context.Context, tenantID, key, hash string) (bool, time.Time, error) {
	var lease time.Time
	var ok bool
	err := r.WithTx(ctx, func(ctx context.Context) error {
		var err error
		ok, err = claimLease(ctx, txFrom(ctx), `
			update idempotency
			set locked_until = now() + ($4 * interval '1 second')
			where tenant_id=$1 and key=$2 and request_hash=$3 and status='in_progress' and locked_until < now()
			returning locked_until`, []any{&lease}, tenantID, key, hash, LeaseSeconds)
		return err
	})
	return ok, lease, err
}

func (r *Repo) FinishIdempotency(ctx context.Context, tenantID, key, hash string, lease time.Time, status int, body []byte) ([]byte, error) {
	var out []byte
	err := r.conn(ctx).QueryRow(ctx, `
		update idempotency
		set status='done', response_status=$5, response_body=$6::jsonb, locked_until=now()
		where tenant_id=$1 and key=$2 and request_hash=$3 and status='in_progress' and locked_until=$4
		returning coalesce(response_body::text, '')`,
		tenantID, key, hash, lease, status, string(body)).Scan(&out)
	return out, err
}

func (r *Repo) ReleaseIdempotency(ctx context.Context, tenantID, key, hash string, lease time.Time) error {
	_, err := r.conn(ctx).Exec(ctx, `
		delete from idempotency
		where tenant_id=$1 and key=$2 and request_hash=$3 and status='in_progress' and locked_until=$4`,
		tenantID, key, hash, lease)
	return err
}
