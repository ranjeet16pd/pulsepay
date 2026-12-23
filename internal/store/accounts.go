package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"pulsepay/internal/apperr"
)

type Account struct {
	ID           string    `json:"id"`
	TenantID     *string   `json:"tenant_id"`
	Kind         string    `json:"kind"`
	BalanceCents int64     `json:"balance_cents"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type CreateAccountInput struct {
	ID           string
	TenantID     string
	Kind         string
	BalanceCents int64
}

func (s *Store) GetAccount(ctx context.Context, id string) (Account, error) {
	var a Account
	err := s.Pool.QueryRow(ctx, `select id, tenant_id, kind, balance_cents, updated_at from accounts where id=$1`, id).
		Scan(&a.ID, &a.TenantID, &a.Kind, &a.BalanceCents, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, apperr.NotFound("account not found")
	}
	return a, err
}

func (s *Store) CreateAccount(ctx context.Context, in CreateAccountInput) (Account, error) {
	if in.Kind != "merchant" && in.Kind != "recipient" {
		return Account{}, apperr.BadRequest("kind must be merchant or recipient")
	}
	if in.TenantID == "" {
		return Account{}, apperr.BadRequest("tenant_id required")
	}
	if in.BalanceCents < 0 {
		return Account{}, apperr.BadRequest("balance_cents must be >= 0")
	}
	if in.ID == "" {
		in.ID = "acct_" + uuid.NewString()
	}
	var out Account
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from tenants where id=$1)`, in.TenantID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound("tenant not found")
		}
		if _, err := tx.Exec(ctx, `insert into accounts (id, tenant_id, kind, balance_cents) values ($1, $2, $3, 0)`, in.ID, in.TenantID, in.Kind); err != nil {
			if isUniqueViolation(err) {
				return apperr.Conflict("account already exists")
			}
			return err
		}
		if in.BalanceCents > 0 {
			if _, err := s.transferTx(ctx, tx, TransferInput{
				TenantID:     in.TenantID,
				FromAccount:  "treasury",
				ToAccount:    in.ID,
				AmountCents:  in.BalanceCents,
			}); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `select id, tenant_id, kind, balance_cents, updated_at from accounts where id=$1`, in.ID).
			Scan(&out.ID, &out.TenantID, &out.Kind, &out.BalanceCents, &out.UpdatedAt)
	})
	return out, err
}

func (s *Store) RecipientAccountIDs(ctx context.Context, tenantID string) (map[string]bool, error) {
	rows, err := s.Pool.Query(ctx, `select id from accounts where tenant_id=$1 and kind='recipient'`, tenantID)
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

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
