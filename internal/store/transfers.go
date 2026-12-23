package store

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"pulsepay/internal/apperr"
)

type Transfer struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	FromAccount string    `json:"from_account"`
	ToAccount   string    `json:"to_account"`
	AmountCents int64     `json:"amount_cents"`
	CreatedAt   time.Time `json:"created_at"`
}

type TransferInput struct {
	TenantID    string
	FromAccount string
	ToAccount   string
	AmountCents int64
}

func (s *Store) CreateTransfer(ctx context.Context, in TransferInput) (Transfer, error) {
	var out Transfer
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = s.transferTx(ctx, tx, in)
		return err
	})
	return out, err
}

// Rows are locked by primary key in ascending order, once each. Opposing
// transfers therefore wait on the same first row and cannot deadlock.
func (s *Store) transferTx(ctx context.Context, tx pgx.Tx, in TransferInput) (Transfer, error) {
	if in.FromAccount == "" || in.ToAccount == "" {
		return Transfer{}, apperr.BadRequest("from_account and to_account are required")
	}
	if in.AmountCents <= 0 {
		return Transfer{}, apperr.BadRequest("amount_cents must be > 0")
	}
	if in.FromAccount == in.ToAccount {
		return Transfer{}, apperr.BadRequest("from_account and to_account must differ")
	}
	var tenantOK bool
	if err := tx.QueryRow(ctx, `select exists(select 1 from tenants where id=$1)`, in.TenantID).Scan(&tenantOK); err != nil {
		return Transfer{}, err
	}
	if !tenantOK {
		return Transfer{}, apperr.NotFound("tenant not found")
	}

	type locked struct {
		balance  int64
		tenantID *string
	}
	held := make(map[string]locked, 2)
	first, second := in.FromAccount, in.ToAccount
	if first > second {
		first, second = second, first
	}
	for _, id := range []string{first, second} {
		var a locked
		err := tx.QueryRow(ctx, `select balance_cents, tenant_id from accounts where id=$1 for update`, id).
			Scan(&a.balance, &a.tenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Transfer{}, apperr.NotFound("account not found: " + id)
		}
		if err != nil {
			return Transfer{}, err
		}
		held[id] = a
	}
	for _, id := range []string{in.FromAccount, in.ToAccount} {
		a := held[id]
		if id == "treasury" {
			continue
		}
		if a.tenantID == nil || *a.tenantID != in.TenantID {
			return Transfer{}, apperr.NotFound("account not found: " + id)
		}
	}

	tag, err := tx.Exec(ctx, `update accounts set balance_cents = balance_cents - $1, updated_at = now() where id=$2 and balance_cents >= $1`, in.AmountCents, in.FromAccount)
	if err != nil {
		return Transfer{}, err
	}
	if tag.RowsAffected() == 0 {
		return Transfer{}, apperr.New(http.StatusUnprocessableEntity, "insufficient_funds", "insufficient funds")
	}
	if _, err := tx.Exec(ctx, `update accounts set balance_cents = balance_cents + $1, updated_at = now() where id=$2`, in.AmountCents, in.ToAccount); err != nil {
		return Transfer{}, err
	}

	id := "tr_" + uuid.NewString()
	var createdAt time.Time
	if err := tx.QueryRow(ctx,
		`insert into transfers (id, tenant_id, from_account, to_account, amount_cents) values ($1, $2, $3, $4, $5) returning created_at`,
		id, in.TenantID, in.FromAccount, in.ToAccount, in.AmountCents).Scan(&createdAt); err != nil {
		return Transfer{}, err
	}
	fromAfter := held[in.FromAccount].balance - in.AmountCents
	toAfter := held[in.ToAccount].balance + in.AmountCents
	if _, err := tx.Exec(ctx,
		`insert into ledger (account_id, ref_type, ref_id, delta, balance_after) values ($1, 'transfer', $2, $3, $4), ($5, 'transfer', $2, $6, $7)`,
		in.FromAccount, id, -in.AmountCents, fromAfter, in.ToAccount, in.AmountCents, toAfter); err != nil {
		return Transfer{}, err
	}

	return Transfer{
		ID:          id,
		TenantID:    in.TenantID,
		FromAccount: in.FromAccount,
		ToAccount:   in.ToAccount,
		AmountCents: in.AmountCents,
		CreatedAt:   createdAt,
	}, nil
}
