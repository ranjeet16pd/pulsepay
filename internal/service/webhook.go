package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

func (s *Service) GetWebhookConfig(ctx context.Context, tenantID string) (model.Tenant, error) {
	t, err := s.repo.GetTenant(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, apperr.NotFound("tenant not found")
	}
	return t, err
}

func (s *Service) UpdateWebhookConfig(ctx context.Context, tenantID, webhookURL, mockMode string) (model.Tenant, error) {
	if mockMode != "ok" && mockMode != "fail" && mockMode != "slow" {
		return model.Tenant{}, apperr.BadRequest("mock_mode must be ok, fail or slow")
	}
	if webhookURL == "" {
		return model.Tenant{}, apperr.BadRequest("webhook_url is required")
	}
	t, err := s.repo.UpdateTenantWebhook(ctx, tenantID, webhookURL, mockMode)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, apperr.NotFound("tenant not found")
	}
	return t, err
}

func (s *Service) ListWebhookEvents(ctx context.Context, tenantID, status string, limit int) ([]model.WebhookEvent, error) {
	if status != "" && status != "pending" && status != "delivered" && status != "dead" && status != "superseded" {
		return nil, apperr.BadRequest("invalid status")
	}
	return s.repo.ListWebhookEvents(ctx, tenantID, status, limit)
}

func (s *Service) ReplayWebhookEvent(ctx context.Context, id int64) (model.WebhookEvent, error) {
	ev, ok, err := s.repo.ReplayEvent(ctx, id)
	if err != nil {
		return ev, err
	}
	if ok {
		return ev, nil
	}
	if _, err := s.repo.GetWebhookEvent(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return ev, apperr.NotFound("webhook event not found")
	} else if err != nil {
		return ev, err
	}
	return ev, apperr.Conflict("only dead or superseded events can be replayed")
}

func (s *Service) MockWebhookMode(ctx context.Context, tenantID string) (string, error) {
	t, err := s.repo.GetTenant(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("tenant not found")
	}
	return t.MockMode, err
}

func (s *Service) SupersedeIfNewer(ctx context.Context, id int64, payoutID string) (bool, error) {
	return s.repo.SupersedeIfNewer(ctx, id, payoutID)
}
