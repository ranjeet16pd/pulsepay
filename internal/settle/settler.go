package settle

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"pulsepay/internal/cache"
	"pulsepay/internal/repo"
	"pulsepay/internal/service"
)

type Settler struct {
	repo *repo.Repo
	svc  *service.Service
	rdb  *redis.Client
}

func New(r *repo.Repo, svc *service.Service, rdb *redis.Client) *Settler {
	return &Settler{repo: r, svc: svc, rdb: rdb}
}

func (s *Settler) Run(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		ids, err := s.repo.ListCreatedPayoutIDs(ctx, 100)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("list created payouts", "err", err)
			if !sleep(ctx, 500*time.Millisecond) {
				return
			}
			continue
		}
		if len(ids) == 0 {
			if !sleep(ctx, 200*time.Millisecond) {
				return
			}
			continue
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			tenantID, changed, err := s.svc.SettlePayout(ctx, id)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Error("settle payout", "id", id, "err", err)
				if !sleep(ctx, 100*time.Millisecond) {
					return
				}
				continue
			}
			if changed {
				cache.InvalidateAnalytics(ctx, s.rdb, tenantID)
			}
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
