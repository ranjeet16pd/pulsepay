package store

import (
	"context"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"pulsepay/internal/apperr"
)

type Payout struct {
	ID                 string     `json:"id"`
	TenantID           string     `json:"tenant_id"`
	BatchID            string     `json:"batch_id"`
	ExternalRef        string     `json:"external_ref"`
	RecipientAccountID string     `json:"recipient_account_id"`
	AmountCents        int64      `json:"amount_cents"`
	UpdatedAtSrc       time.Time  `json:"updated_at_src"`
	State              string     `json:"state"`
	Version            int        `json:"version"`
	FeeCents           int64      `json:"fee_cents"`
	ErrorCode          *string    `json:"error_code"`
	CreatedAt          time.Time  `json:"created_at"`
	SettledAt          *time.Time `json:"settled_at"`
}

type PayoutInput struct {
	ExternalRef        string
	RecipientAccountID string
	AmountCents        int64
	UpdatedAtSrc       time.Time
}

const payoutCols = `id::text, tenant_id, batch_id, external_ref, recipient_account_id, amount_cents, updated_at_src, state, version, fee_cents, error_code, created_at, settled_at`

func scanPayout(row pgx.Row) (Payout, error) {
	var p Payout
	err := row.Scan(&p.ID, &p.TenantID, &p.BatchID, &p.ExternalRef, &p.RecipientAccountID, &p.AmountCents, &p.UpdatedAtSrc, &p.State, &p.Version, &p.FeeCents, &p.ErrorCode, &p.CreatedAt, &p.SettledAt)
	return p, err
}

func EncodeCursor(id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(id))
}

func DecodeCursor(c string) (string, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return "", apperr.BadRequest("invalid cursor")
	}
	id := string(b)
	if _, err := uuid.Parse(id); err != nil {
		return "", apperr.BadRequest("invalid cursor")
	}
	return id, nil
}

func (s *Store) ListPayouts(ctx context.Context, tenantID, cursor string, limit int) ([]Payout, string, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var cur *string
	if cursor != "" {
		id, err := DecodeCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		cur = &id
	}
	rows, err := s.Pool.Query(ctx,
		`select `+payoutCols+` from payouts where tenant_id=$1 and ($2::text is null or id < ($2::text)::uuid) order by id desc limit $3`,
		tenantID, cur, limit+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	items := make([]Payout, 0, limit)
	for rows.Next() {
		p, err := scanPayout(rows)
		if err != nil {
			return nil, "", err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	var next string
	if len(items) > limit {
		items = items[:limit]
		next = EncodeCursor(items[limit-1].ID)
	}
	return items, next, nil
}

// Upsert keeps the newest source row for a payout that has not settled yet.
// Newly inserted payouts get a CREATED outbox event in the same statement.
func (s *Store) UpsertPayouts(ctx context.Context, tx pgx.Tx, tenantID, batchID string, in []PayoutInput) error {
	if len(in) == 0 {
		return nil
	}
	ids := make([]string, len(in))
	refs := make([]string, len(in))
	recipients := make([]string, len(in))
	amounts := make([]int64, len(in))
	updated := make([]time.Time, len(in))
	for i, p := range in {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		ids[i] = id.String()
		refs[i] = p.ExternalRef
		recipients[i] = p.RecipientAccountID
		amounts[i] = p.AmountCents
		updated[i] = p.UpdatedAtSrc
	}
	_, err := tx.Exec(ctx, `
		with upserted as (
			insert into payouts (id, tenant_id, batch_id, external_ref, recipient_account_id, amount_cents, updated_at_src, state)
			select u.id::uuid, $2, $3, u.external_ref, u.recipient_account_id, u.amount_cents, u.updated_at_src, 'CREATED'
			from unnest($1::text[], $4::text[], $5::text[], $6::bigint[], $7::timestamptz[])
				as u(id, external_ref, recipient_account_id, amount_cents, updated_at_src)
			on conflict (tenant_id, external_ref) do update
			set recipient_account_id = excluded.recipient_account_id,
			    amount_cents = excluded.amount_cents,
			    updated_at_src = excluded.updated_at_src,
			    batch_id = excluded.batch_id
			where excluded.updated_at_src > payouts.updated_at_src and payouts.state = 'CREATED'
			returning id, tenant_id, external_ref, amount_cents, version, state, (xmax::text = '0') as inserted
		),
		new_events as (
			select nextval(pg_get_serial_sequence('webhook_events', 'id')) as event_id, u.*
			from upserted u
			where u.inserted
		)
		insert into webhook_events (id, tenant_id, payout_id, event, state_version, payload, status, next_attempt_at)
		select e.event_id, e.tenant_id, e.id, 'payout.created', e.version,
			jsonb_build_object(
				'event_id', e.event_id,
				'payout_id', e.id::text,
				'state', e.state,
				'state_version', e.version,
				'tenant_id', e.tenant_id,
				'occurred_at', now(),
				'amount_cents', e.amount_cents,
				'external_ref', e.external_ref
			),
			'pending', now()
		from new_events e`,
		ids, tenantID, batchID, refs, recipients, amounts, updated)
	return err
}

func (s *Store) TenantExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `select exists(select 1 from tenants where id=$1)`, id).Scan(&ok)
	return ok, err
}
