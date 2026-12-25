package service

import (
	"context"
	"encoding/base64"
	"errors"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"pulsepay/internal/apperr"
	"pulsepay/internal/cache"
	"pulsepay/internal/model"
)

var errInsufficientFunds = errors.New("insufficient funds")

func (s *Service) ListPayouts(ctx context.Context, tenantID, cursor string, limit int) ([]model.Payout, string, error) {
	if tenantID == "" {
		return nil, "", apperr.BadRequest("tenant_id required")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var before *string
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return nil, "", apperr.BadRequest("invalid cursor")
		}
		id := string(raw)
		if _, err := uuid.Parse(id); err != nil {
			return nil, "", apperr.BadRequest("invalid cursor")
		}
		before = &id
	}
	items, err := s.repo.ListPayouts(ctx, tenantID, before, limit+1)
	if err != nil {
		return nil, "", err
	}
	var next string
	if len(items) > limit {
		items = items[:limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(items[limit-1].ID))
	}
	return items, next, nil
}

func (s *Service) SettlePayout(ctx context.Context, id string) (bool, error) {
	var settled bool
	var tenantID string
	err := s.repo.WithTx(ctx, func(ctx context.Context) error {
		p, err := s.repo.LockPayout(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if p.State != "CREATED" {
			return nil
		}
		tenantID = p.TenantID
		fee := p.AmountCents / 100
		marked, ok, err := s.repo.MarkPayoutSettled(ctx, id, fee)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		merchantID, err := s.repo.MerchantAccountID(ctx, p.TenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInsufficientFunds
		}
		if err != nil {
			return err
		}
		escrowID := "platform_fee_escrow"
		ids := []string{merchantID, p.RecipientAccountID}
		if fee > 0 {
			ids = append(ids, escrowID)
		}
		sort.Strings(ids)
		balances := make(map[string]int64, len(ids))
		for _, aid := range ids {
			a, err := s.repo.LockAccount(ctx, aid)
			if errors.Is(err, pgx.ErrNoRows) {
				return errInsufficientFunds
			}
			if err != nil {
				return err
			}
			balances[aid] = a.BalanceCents
		}
		debited, err := s.repo.DebitAccount(ctx, merchantID, p.AmountCents)
		if err != nil {
			return err
		}
		if !debited {
			return errInsufficientFunds
		}
		net := p.AmountCents - fee
		if err := s.repo.CreditAccount(ctx, p.RecipientAccountID, net); err != nil {
			return err
		}
		entries := []model.LedgerEntry{
			{AccountID: merchantID, RefType: "payout", RefID: id, Delta: -p.AmountCents, BalanceAfter: balances[merchantID] - p.AmountCents},
			{AccountID: p.RecipientAccountID, RefType: "payout", RefID: id, Delta: net, BalanceAfter: balances[p.RecipientAccountID] + net},
		}
		if fee > 0 {
			if err := s.repo.CreditAccount(ctx, escrowID, fee); err != nil {
				return err
			}
			entries = append(entries, model.LedgerEntry{AccountID: escrowID, RefType: "payout", RefID: id, Delta: fee, BalanceAfter: balances[escrowID] + fee})
		}
		if err := s.repo.InsertLedger(ctx, entries); err != nil {
			return err
		}
		if _, err := s.repo.EnqueueEvent(ctx, p.TenantID, p.ID, "payout.settled", marked.Version, "SETTLED", p.AmountCents, p.ExternalRef); err != nil {
			return err
		}
		settled = true
		return nil
	})
	if errors.Is(err, errInsufficientFunds) {
		if _, ferr := s.failPayout(ctx, id, "insufficient_funds"); ferr != nil {
			return false, ferr
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if settled {
		cache.InvalidateAnalytics(ctx, s.cache, tenantID)
	}
	return settled, nil
}

func (s *Service) failPayout(ctx context.Context, id, code string) (bool, error) {
	var failed bool
	var tenantID string
	err := s.repo.WithTx(ctx, func(ctx context.Context) error {
		p, ok, err := s.repo.MarkPayoutFailed(ctx, id, code)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		tenantID = p.TenantID
		if _, err := s.repo.EnqueueEvent(ctx, p.TenantID, p.ID, "payout.failed", p.Version, "FAILED", p.AmountCents, p.ExternalRef); err != nil {
			return err
		}
		failed = true
		return nil
	})
	if failed {
		cache.InvalidateAnalytics(ctx, s.cache, tenantID)
	}
	return failed, err
}
