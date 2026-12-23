package repo

import (
	"context"

	"github.com/jackc/pgx/v5"
	"pulsepay/internal/model"
)

func scanAccount(row pgx.Row) (model.Account, error) {
	var a model.Account
	err := row.Scan(&a.ID, &a.TenantID, &a.Kind, &a.BalanceCents, &a.UpdatedAt)
	return a, err
}

func (r *Repo) GetAccount(ctx context.Context, id string) (model.Account, error) {
	return scanAccount(r.conn(ctx).QueryRow(ctx,
		`select id, tenant_id, kind, balance_cents, updated_at from accounts where id=$1`, id))
}

func (r *Repo) LockAccount(ctx context.Context, id string) (model.Account, error) {
	return scanAccount(r.conn(ctx).QueryRow(ctx,
		`select id, tenant_id, kind, balance_cents, updated_at from accounts where id=$1 for update`, id))
}

func (r *Repo) InsertAccount(ctx context.Context, id, tenantID, kind string) (model.Account, error) {
	return scanAccount(r.conn(ctx).QueryRow(ctx,
		`insert into accounts (id, tenant_id, kind, balance_cents) values ($1, $2, $3, 0)
		 returning id, tenant_id, kind, balance_cents, updated_at`, id, tenantID, kind))
}

func (r *Repo) DebitAccount(ctx context.Context, id string, amount int64) (bool, error) {
	tag, err := r.conn(ctx).Exec(ctx,
		`update accounts set balance_cents = balance_cents - $2, updated_at = now() where id=$1 and balance_cents >= $2`,
		id, amount)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repo) CreditAccount(ctx context.Context, id string, amount int64) error {
	tag, err := r.conn(ctx).Exec(ctx,
		`update accounts set balance_cents = balance_cents + $2, updated_at = now() where id=$1`, id, amount)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *Repo) MerchantAccountID(ctx context.Context, tenantID string) (string, error) {
	var id string
	err := r.conn(ctx).QueryRow(ctx,
		`select id from accounts where tenant_id=$1 and kind='merchant' order by id limit 1`, tenantID).Scan(&id)
	return id, err
}

func (r *Repo) RecipientAccountIDs(ctx context.Context, tenantID string) (map[string]bool, error) {
	rows, err := r.conn(ctx).Query(ctx, `select id from accounts where tenant_id=$1 and kind='recipient'`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (r *Repo) SumBalances(ctx context.Context) (int64, error) {
	var total int64
	err := r.conn(ctx).QueryRow(ctx, `select coalesce(sum(balance_cents), 0) from accounts`).Scan(&total)
	return total, err
}

func (r *Repo) TenantExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := r.conn(ctx).QueryRow(ctx, `select exists(select 1 from tenants where id=$1)`, id).Scan(&ok)
	return ok, err
}
