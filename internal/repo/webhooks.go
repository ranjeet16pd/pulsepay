package repo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"pulsepay/internal/model"
)

const tenantCols = `id, name, webhook_url, webhook_secret, mock_mode, created_at`

func scanTenant(row pgx.Row) (model.Tenant, error) {
	var t model.Tenant
	err := row.Scan(&t.ID, &t.Name, &t.WebhookURL, &t.WebhookSecret, &t.MockMode, &t.CreatedAt)
	return t, err
}

func (r *Repo) GetTenant(ctx context.Context, id string) (model.Tenant, error) {
	return scanTenant(r.conn(ctx).QueryRow(ctx, `select `+tenantCols+` from tenants where id=$1`, id))
}

func (r *Repo) UpdateTenantWebhook(ctx context.Context, id, webhookURL, mockMode string) (model.Tenant, error) {
	return scanTenant(r.conn(ctx).QueryRow(ctx,
		`update tenants set webhook_url=$2, mock_mode=$3 where id=$1 returning `+tenantCols,
		id, webhookURL, mockMode))
}

const webhookCols = `id, tenant_id, payout_id::text, event, state_version, payload, status, attempts, next_attempt_at, locked_until, last_status, last_error, created_at, delivered_at`

func scanWebhook(row pgx.Row) (model.WebhookEvent, error) {
	var e model.WebhookEvent
	err := row.Scan(&e.ID, &e.TenantID, &e.PayoutID, &e.Event, &e.StateVersion, &e.Payload, &e.Status, &e.Attempts, &e.NextAttemptAt, &e.LockedUntil, &e.LastStatus, &e.LastError, &e.CreatedAt, &e.DeliveredAt)
	return e, err
}

func (r *Repo) EnqueueEvent(ctx context.Context, tenantID, payoutID, eventName string, version int, state string, amountCents int64, externalRef string) (model.WebhookEvent, error) {
	return scanWebhook(r.conn(ctx).QueryRow(ctx, `
		with n as (select nextval(pg_get_serial_sequence('webhook_events', 'id')) as id)
		insert into webhook_events (id, tenant_id, payout_id, event, state_version, payload, status, next_attempt_at)
		select n.id, $1::text, $2::text::uuid, $3::text, $4::int,
			jsonb_build_object(
				'event_id', n.id,
				'payout_id', $2::text,
				'state', $5::text,
				'state_version', $4::int,
				'tenant_id', $1::text,
				'occurred_at', now(),
				'amount_cents', $6::bigint,
				'external_ref', $7::text
			),
			'pending', now()
		from n
		returning `+webhookCols,
		tenantID, payoutID, eventName, version, state, amountCents, externalRef))
}

func (r *Repo) ListWebhookEvents(ctx context.Context, tenantID, status string, limit int) ([]model.WebhookEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := r.conn(ctx).Query(ctx, `
		select `+webhookCols+` from webhook_events
		where ($1 = '' or tenant_id=$1) and ($2 = '' or status=$2)
		order by id desc limit $3`, tenantID, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]model.WebhookEvent, 0, limit)
	for rows.Next() {
		e, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (r *Repo) GetWebhookEvent(ctx context.Context, id int64) (model.WebhookEvent, error) {
	return scanWebhook(r.conn(ctx).QueryRow(ctx, `select `+webhookCols+` from webhook_events where id=$1`, id))
}

func (r *Repo) ReplayEvent(ctx context.Context, id int64) (model.WebhookEvent, bool, error) {
	e, err := scanWebhook(r.conn(ctx).QueryRow(ctx, `
		update webhook_events
		set status='pending', attempts=0, next_attempt_at=now(), locked_until=null, last_error=null, delivered_at=null
		where id=$1 and status in ('dead', 'superseded')
		returning `+webhookCols, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.WebhookEvent{}, false, nil
	}
	if err != nil {
		return model.WebhookEvent{}, false, err
	}
	return e, true, nil
}

const eventLeaseSeconds = 60

func (r *Repo) ClaimEvent(ctx context.Context, excludeTenants []string) (*model.WebhookEvent, *model.Tenant, error) {
	if excludeTenants == nil {
		excludeTenants = []string{}
	}
	var ev model.WebhookEvent
	var t model.Tenant
	var ok bool
	err := r.WithTx(ctx, func(ctx context.Context) error {
		var err error
		ok, err = claimLease(ctx, txFrom(ctx), `
			with nxt as (
				select id from webhook_events
				where status='pending'
				  and next_attempt_at <= now()
				  and (locked_until is null or locked_until < now())
				  and tenant_id <> all($2::text[])
				order by next_attempt_at, id
				limit 1
				for update skip locked
			)
			update webhook_events e
			set locked_until = now() + ($1 * interval '1 second')
			from nxt, tenants t
			where e.id = nxt.id and t.id = e.tenant_id
			returning e.id, e.tenant_id, e.payout_id::text, e.event, e.state_version, e.payload, e.status, e.attempts, e.next_attempt_at, e.locked_until, e.last_status, e.last_error, e.created_at, e.delivered_at,
				t.id, t.name, t.webhook_url, t.webhook_secret, t.mock_mode, t.created_at`,
			[]any{&ev.ID, &ev.TenantID, &ev.PayoutID, &ev.Event, &ev.StateVersion, &ev.Payload, &ev.Status, &ev.Attempts, &ev.NextAttemptAt, &ev.LockedUntil, &ev.LastStatus, &ev.LastError, &ev.CreatedAt, &ev.DeliveredAt,
				&t.ID, &t.Name, &t.WebhookURL, &t.WebhookSecret, &t.MockMode, &t.CreatedAt},
			eventLeaseSeconds, excludeTenants)
		return err
	})
	if err != nil || !ok {
		return nil, nil, err
	}
	return &ev, &t, nil
}

func (r *Repo) ReleaseEventLock(ctx context.Context, id int64) error {
	_, err := r.conn(ctx).Exec(ctx, `update webhook_events set locked_until=null where id=$1 and status='pending'`, id)
	return err
}

// Updates only when a newer live event exists for the same payout; an older
// CREATED event must not arrive after the payout has moved on.
func (r *Repo) SupersedeIfNewer(ctx context.Context, id int64, payoutID string) (bool, error) {
	tag, err := r.conn(ctx).Exec(ctx, `
		update webhook_events e
		set status='superseded', locked_until=null
		where e.id=$1 and e.status='pending'
		  and exists (
			select 1 from webhook_events n
			where n.payout_id=$2::text::uuid and n.id > $1 and n.status in ('pending', 'delivered')
		  )`, id, payoutID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repo) MarkEventDelivered(ctx context.Context, id int64, status int) error {
	_, err := r.conn(ctx).Exec(ctx, `
		update webhook_events
		set status='delivered', attempts=attempts+1, last_status=$2, last_error=null,
		    locked_until=null, delivered_at=now(), next_attempt_at=now()
		where id=$1`, id, status)
	return err
}

func (r *Repo) RescheduleEvent(ctx context.Context, id int64, status int, errMsg string, nextAt time.Time) error {
	_, err := r.conn(ctx).Exec(ctx, `
		update webhook_events
		set status='pending', attempts=attempts+1, last_status=$2, last_error=$3,
		    next_attempt_at=$4, locked_until=null
		where id=$1`, id, status, errMsg, nextAt)
	return err
}

func (r *Repo) MarkEventDead(ctx context.Context, id int64, status int, errMsg string) error {
	_, err := r.conn(ctx).Exec(ctx, `
		update webhook_events
		set status='dead', attempts=attempts+1, last_status=$2, last_error=$3, locked_until=null
		where id=$1`, id, status, errMsg)
	return err
}
