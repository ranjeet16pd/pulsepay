package service

import (
	"context"

	"pulsepay/internal/apperr"
	"pulsepay/internal/cache"
	"pulsepay/internal/model"
)

func (s *Service) Analytics(ctx context.Context, tenantID string) (model.Analytics, string, error) {
	if tenantID == "" {
		return model.Analytics{}, "", apperr.BadRequest("tenant_id required")
	}
	return cache.Analytics(ctx, s.cache, &s.sf, tenantID, func(ctx context.Context) (model.Analytics, error) {
		a, err := s.repo.Analytics(ctx, tenantID)
		if err != nil {
			return a, err
		}
		if a.PayoutCount > 0 {
			a.FailureRate = float64(a.FailedCount) / float64(a.PayoutCount)
		}
		return a, nil
	})
}

func (s *Service) SystemBalance(ctx context.Context) (int64, error) {
	return cache.SystemBalance(ctx, s.cache, &s.sf, s.repo.SumBalances)
}
