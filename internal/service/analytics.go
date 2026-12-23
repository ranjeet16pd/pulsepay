package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

const analyticsSoftTTL = 60 * time.Second

type analyticsEntry struct {
	FetchedAt time.Time       `json:"fetched_at"`
	Data      model.Analytics `json:"data"`
}

func (s *Service) Analytics(ctx context.Context, tenantID string) (model.Analytics, string, error) {
	if tenantID == "" {
		return model.Analytics{}, "", apperr.BadRequest("tenant_id required")
	}
	key := "analytics:" + tenantID
	if raw, err := s.cache.Get(ctx, key).Bytes(); err == nil {
		var entry analyticsEntry
		if json.Unmarshal(raw, &entry) == nil {
			if time.Since(entry.FetchedAt) < analyticsSoftTTL {
				return entry.Data, "hit", nil
			}
			s.refreshAnalytics(key, tenantID)
			return entry.Data, "stale", nil
		}
	} else if !errors.Is(err, redis.Nil) {
		slog.Warn("analytics cache get failed", "err", err)
	}
	v, err, _ := s.sf.Do(key, func() (any, error) {
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return s.loadAnalytics(lctx, key, tenantID)
	})
	if err != nil {
		return model.Analytics{}, "miss", err
	}
	return v.(model.Analytics), "miss", nil
}

func (s *Service) refreshAnalytics(key, tenantID string) {
	go func() {
		s.sf.Do(key, func() (any, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return s.loadAnalytics(ctx, key, tenantID)
		})
	}()
}

func (s *Service) loadAnalytics(ctx context.Context, key, tenantID string) (model.Analytics, error) {
	a, err := s.repo.Analytics(ctx, tenantID)
	if err != nil {
		return a, err
	}
	if a.PayoutCount > 0 {
		a.FailureRate = float64(a.FailedCount) / float64(a.PayoutCount)
	}
	raw, err := json.Marshal(analyticsEntry{FetchedAt: time.Now(), Data: a})
	if err != nil {
		return a, err
	}
	if serr := s.cache.Set(ctx, key, raw, 10*time.Minute).Err(); serr != nil {
		slog.Warn("analytics cache set failed", "err", serr)
	}
	return a, nil
}

func (s *Service) SystemBalance(ctx context.Context) (int64, error) {
	key := "system:balance"
	if raw, err := s.cache.Get(ctx, key).Result(); err == nil {
		if n, perr := strconv.ParseInt(raw, 10, 64); perr == nil {
			return n, nil
		}
	} else if !errors.Is(err, redis.Nil) {
		slog.Warn("system balance cache get failed", "err", err)
	}
	v, err, _ := s.sf.Do(key, func() (any, error) {
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		total, err := s.repo.SumBalances(lctx)
		if err != nil {
			return int64(0), err
		}
		if serr := s.cache.Set(lctx, key, strconv.FormatInt(total, 10), 5*time.Second).Err(); serr != nil {
			slog.Warn("system balance cache set failed", "err", serr)
		}
		return total, nil
	})
	if err != nil {
		return 0, err
	}
	return v.(int64), nil
}
