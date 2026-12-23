package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

func (s *Service) GetAccount(ctx context.Context, id string) (model.Account, error) {
	a, err := s.repo.GetAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, apperr.NotFound("account not found")
	}
	return a, err
}

func (s *Service) CreateAccount(ctx context.Context, id, tenantID, kind string, balanceCents int64) (model.Account, error) {
	if kind != "merchant" && kind != "recipient" {
		return model.Account{}, apperr.BadRequest("kind must be merchant or recipient")
	}
	if tenantID == "" {
		return model.Account{}, apperr.BadRequest("tenant_id required")
	}
	if balanceCents < 0 {
		return model.Account{}, apperr.BadRequest("balance_cents must be >= 0")
	}
	if id == "" {
		id = "acct_" + uuid.NewString()
	}
	var out model.Account
	err := s.repo.WithTx(ctx, func(ctx context.Context) error {
		ok, err := s.repo.TenantExists(ctx, tenantID)
		if err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound("tenant not found")
		}
		out, err = s.repo.InsertAccount(ctx, id, tenantID, kind)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return apperr.Conflict("account already exists")
			}
			return err
		}
		if balanceCents > 0 {
			if _, err := s.createTransferTx(ctx, tenantID, "treasury", out.ID, balanceCents); err != nil {
				return err
			}
			out, err = s.repo.GetAccount(ctx, out.ID)
			return err
		}
		return nil
	})
	return out, err
}
