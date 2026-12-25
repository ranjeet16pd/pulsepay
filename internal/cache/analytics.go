package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"pulsepay/internal/model"
)

const analyticsSoftTTL = 60 * time.Second

type analyticsEntry struct {
	FetchedAt time.Time       `json:"fetched_at"`
	Data      model.Analytics `json:"data"`
}

func Analytics(ctx context.Context, rdb *redis.Client, sf *singleflight.Group, tenantID string, load func(context.Context) (model.Analytics, error)) (model.Analytics, string, error) {
	key := "analytics:" + tenantID
	if raw, err := rdb.Get(ctx, key).Bytes(); err == nil {
		var entry analyticsEntry
		if json.Unmarshal(raw, &entry) == nil {
			if time.Since(entry.FetchedAt) < analyticsSoftTTL {
				return entry.Data, "hit", nil
			}
			go func() {
				sf.Do(key, func() (any, error) {
					rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					a, err := load(rctx)
					if err != nil {
						return nil, err
					}
					setAnalytics(rctx, rdb, key, a)
					return a, nil
				})
			}()
			return entry.Data, "stale", nil
		}
	} else if !errors.Is(err, redis.Nil) {
		slog.Warn("analytics cache get failed", "err", err)
	}
	v, err, _ := sf.Do(key, func() (any, error) {
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		a, err := load(lctx)
		if err != nil {
			return a, err
		}
		setAnalytics(lctx, rdb, key, a)
		return a, nil
	})
	if err != nil {
		return model.Analytics{}, "miss", err
	}
	return v.(model.Analytics), "miss", nil
}

func setAnalytics(ctx context.Context, rdb *redis.Client, key string, a model.Analytics) {
	raw, err := json.Marshal(analyticsEntry{FetchedAt: time.Now(), Data: a})
	if err != nil {
		return
	}
	if err := rdb.Set(ctx, key, raw, 10*time.Minute).Err(); err != nil {
		slog.Warn("analytics cache set failed", "err", err)
	}
}

func InvalidateAnalytics(ctx context.Context, rdb *redis.Client, tenantID string) {
	if err := rdb.Del(ctx, "analytics:"+tenantID).Err(); err != nil {
		slog.Warn("analytics cache invalidate failed", "err", err)
	}
}

func SystemBalance(ctx context.Context, rdb *redis.Client, sf *singleflight.Group, load func(context.Context) (int64, error)) (int64, error) {
	key := "system:balance"
	if raw, err := rdb.Get(ctx, key).Result(); err == nil {
		if n, perr := strconv.ParseInt(raw, 10, 64); perr == nil {
			return n, nil
		}
	} else if !errors.Is(err, redis.Nil) {
		slog.Warn("system balance cache get failed", "err", err)
	}
	v, err, _ := sf.Do(key, func() (any, error) {
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		total, err := load(lctx)
		if err != nil {
			return int64(0), err
		}
		if serr := rdb.Set(lctx, key, strconv.FormatInt(total, 10), 5*time.Second).Err(); serr != nil {
			slog.Warn("system balance cache set failed", "err", serr)
		}
		return total, nil
	})
	if err != nil {
		return 0, err
	}
	return v.(int64), nil
}
