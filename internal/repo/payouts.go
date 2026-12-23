package repo

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"pulsepay/internal/model"
)

const payoutCols = `id::text, tenant_id, batch_id, external_ref, recipient_account_id, amount_cents, updated_at_src, state, version, fee_cents, error_code, created_at, settled_at`

func scanPayout(row pgx.Row) (model.Payout, error) {
	var p model.Payout
	err := row.Scan(&p.ID, &p.TenantID, &p.BatchID, &p.ExternalRef, &p.RecipientAccountID, &p.AmountCents, &p.UpdatedAtSrc, &p.State, &p.Version, &p.FeeCents, &p.ErrorCode, &p.CreatedAt, &p.SettledAt)
	return p, err
}

func (r *Repo) GetPayout(ctx context.Context, id string) (model.Payout, error) {
	return scanPayout(r.conn(ctx).QueryRow(ctx, `select `+payoutCols+` from payouts where id=$1::text::uuid`, id))
}

func (r *Repo) LockPayout(ctx context.Context, id string) (model.Payout, error) {
	return scanPayout(r.conn(ctx).QueryRow(ctx, `select `+payoutCols+` from payouts where id=$1::text::uuid for update`, id))
}

func (r *Repo) ListCreatedPayoutIDs(ctx context.Context, limit int) ([]string, error) {
	rows, err := r.conn(ctx).Query(ctx, `select id::text from payouts where state='CREATED' order by created_at, id limit $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repo) ListPayouts(ctx context.Context, tenantID string, before *string, limit int) ([]model.Payout, error) {
	rows, err := r.conn(ctx).Query(ctx,
		`select `+payoutCols+` from payouts
		 where tenant_id=$1 and ($2::text is null or id < ($2::text)::uuid)
		 order by id desc limit $3`, tenantID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Payout, 0, limit)
	for rows.Next() {
		p, err := scanPayout(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *Repo) MarkPayoutSettled(ctx context.Context, id string, fee int64) (model.Payout, bool, error) {
	p, err := scanPayout(r.conn(ctx).QueryRow(ctx, `
		update payouts
		set state='SETTLED', version=version+1, settled_at=now(), fee_cents=$2
		where id=$1::text::uuid and state='CREATED'
		returning `+payoutCols, id, fee))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Payout{}, false, nil
	}
	if err != nil {
		return model.Payout{}, false, err
	}
	return p, true, nil
}

func (r *Repo) MarkPayoutFailed(ctx context.Context, id, code string) (model.Payout, bool, error) {
	p, err := scanPayout(r.conn(ctx).QueryRow(ctx, `
		update payouts
		set state='FAILED', version=version+1, error_code=$2
		where id=$1::text::uuid and state='CREATED'
		returning `+payoutCols, id, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Payout{}, false, nil
	}
	if err != nil {
		return model.Payout{}, false, err
	}
	return p, true, nil
}

func (r *Repo) UpsertPayouts(ctx context.Context, tenantID, batchID string, rows []model.Payout) error {
	if len(rows) == 0 {
		return nil
	}
	idx := make(map[string]int, len(rows))
	uniq := make([]model.Payout, 0, len(rows))
	for _, p := range rows {
		if i, ok := idx[p.ExternalRef]; ok {
			if p.UpdatedAtSrc.After(uniq[i].UpdatedAtSrc) {
				uniq[i] = p
			}
			continue
		}
		idx[p.ExternalRef] = len(uniq)
		uniq = append(uniq, p)
	}
	ids := make([]string, len(uniq))
	refs := make([]string, len(uniq))
	recipients := make([]string, len(uniq))
	amounts := make([]int64, len(uniq))
	updated := make([]time.Time, len(uniq))
	for i, p := range uniq {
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
	_, err := r.conn(ctx).Exec(ctx, `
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
