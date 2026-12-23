package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

type Result struct {
	Status int
	Body   []byte
}

func (s *Service) CreateTransfer(ctx context.Context, tenantID, from, to string, amount int64) (model.Transfer, error) {
	if tenantID == "" {
		return model.Transfer{}, apperr.BadRequest("tenant_id required")
	}
	if from == "" || to == "" {
		return model.Transfer{}, apperr.BadRequest("from_account and to_account are required")
	}
	if amount <= 0 {
		return model.Transfer{}, apperr.BadRequest("amount_cents must be > 0")
	}
	if from == to {
		return model.Transfer{}, apperr.BadRequest("from_account and to_account must differ")
	}
	var out model.Transfer
	err := s.repo.WithTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.createTransferTx(ctx, tenantID, from, to, amount)
		return err
	})
	return out, err
}

func (s *Service) createTransferTx(ctx context.Context, tenantID, from, to string, amount int64) (model.Transfer, error) {
	ok, err := s.repo.TenantExists(ctx, tenantID)
	if err != nil {
		return model.Transfer{}, err
	}
	if !ok {
		return model.Transfer{}, apperr.NotFound("tenant not found")
	}
	order := []string{from, to}
	if order[0] > order[1] {
		order[0], order[1] = order[1], order[0]
	}
	held := make(map[string]model.Account, 2)
	for _, id := range order {
		a, err := s.repo.LockAccount(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Transfer{}, apperr.NotFound("account not found: " + id)
		}
		if err != nil {
			return model.Transfer{}, err
		}
		if id != "treasury" && (a.TenantID == nil || *a.TenantID != tenantID) {
			return model.Transfer{}, apperr.NotFound("account not found: " + id)
		}
		held[id] = a
	}
	debited, err := s.repo.DebitAccount(ctx, from, amount)
	if err != nil {
		return model.Transfer{}, err
	}
	if !debited {
		return model.Transfer{}, apperr.New(http.StatusUnprocessableEntity, "insufficient_funds", "insufficient funds")
	}
	if err := s.repo.CreditAccount(ctx, to, amount); err != nil {
		return model.Transfer{}, err
	}
	t, err := s.repo.InsertTransfer(ctx, model.Transfer{
		ID:          "tr_" + uuid.NewString(),
		TenantID:    tenantID,
		FromAccount: from,
		ToAccount:   to,
		AmountCents: amount,
	})
	if err != nil {
		return model.Transfer{}, err
	}
	if err := s.repo.InsertLedger(ctx, []model.LedgerEntry{
		{AccountID: from, RefType: "transfer", RefID: t.ID, Delta: -amount, BalanceAfter: held[from].BalanceCents - amount},
		{AccountID: to, RefType: "transfer", RefID: t.ID, Delta: amount, BalanceAfter: held[to].BalanceCents + amount},
	}); err != nil {
		return model.Transfer{}, err
	}
	return t, nil
}

func (s *Service) IdempotentTransfer(ctx context.Context, tenantID, key, hash string, fn func(context.Context) (Result, error)) (Result, error) {
	inserted, lease, err := s.repo.InsertIdempotency(ctx, tenantID, key, hash)
	if err != nil {
		return Result{}, err
	}
	if inserted {
		return s.runIdempotent(ctx, tenantID, key, hash, lease, fn)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		rec, err := s.repo.GetIdempotency(ctx, tenantID, key)
		if errors.Is(err, pgx.ErrNoRows) {
			inserted, lease, err = s.repo.InsertIdempotency(ctx, tenantID, key, hash)
			if err != nil {
				return Result{}, err
			}
			if inserted {
				return s.runIdempotent(ctx, tenantID, key, hash, lease, fn)
			}
			continue
		}
		if err != nil {
			return Result{}, err
		}
		if rec.RequestHash != hash {
			return Result{}, apperr.Conflict("idempotency key reused with a different payload")
		}
		if rec.Status == "done" {
			status := http.StatusOK
			if rec.ResponseStatus != nil {
				status = *rec.ResponseStatus
			}
			return Result{Status: status, Body: rec.ResponseBody}, nil
		}
		if !rec.LockedUntil.After(time.Now()) {
			ok, lease, err := s.repo.TakeoverIdempotency(ctx, tenantID, key, hash)
			if err != nil {
				return Result{}, err
			}
			if ok {
				return s.runIdempotent(ctx, tenantID, key, hash, lease, fn)
			}
		}
		if time.Now().After(deadline) {
			return Result{}, apperr.Conflict("request with this idempotency key is in progress")
		}
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (s *Service) runIdempotent(ctx context.Context, tenantID, key, hash string, lease time.Time, fn func(context.Context) (Result, error)) (Result, error) {
	var out Result
	err := s.repo.WithTx(ctx, func(ctx context.Context) error {
		res, err := fn(ctx)
		if err != nil {
			return err
		}
		body, err := s.repo.FinishIdempotency(ctx, tenantID, key, hash, lease, res.Status, res.Body)
		if err != nil {
			return err
		}
		res.Body = body
		out = res
		return nil
	})
	if err != nil {
		if rerr := s.repo.ReleaseIdempotency(context.Background(), tenantID, key, hash, lease); rerr != nil {
			slog.Warn("release idempotency failed", "err", rerr)
		}
		return Result{}, err
	}
	return out, nil
}
