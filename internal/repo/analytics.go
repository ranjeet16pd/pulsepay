package repo

import (
	"context"

	"pulsepay/internal/model"
)

func (r *Repo) Analytics(ctx context.Context, tenantID string) (model.Analytics, error) {
	var a model.Analytics
	c := r.conn(ctx)
	err := c.QueryRow(ctx, `
		select
			coalesce(sum(amount_cents) filter (where state='SETTLED'), 0)::bigint,
			count(*),
			count(*) filter (where state='FAILED')
		from payouts
		where tenant_id=$1 and coalesce(settled_at, created_at) >= now() - interval '24 hours'`, tenantID).
		Scan(&a.VolumeCents, &a.PayoutCount, &a.FailedCount)
	if err != nil {
		return a, err
	}
	rows, err := c.Query(ctx, `
		select recipient_account_id, count(*), coalesce(sum(amount_cents), 0)::bigint
		from payouts
		where tenant_id=$1 and state='SETTLED'
		  and coalesce(settled_at, created_at) >= now() - interval '24 hours'
		group by recipient_account_id
		order by 3 desc
		limit 10`, tenantID)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	for rows.Next() {
		var t model.RecipientTotal
		if err := rows.Scan(&t.RecipientAccountID, &t.PayoutCount, &t.VolumeCents); err != nil {
			return a, err
		}
		a.TopRecipients = append(a.TopRecipients, t)
	}
	return a, rows.Err()
}
