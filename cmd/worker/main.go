package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/redis/go-redis/v9"
	"pulsepay/internal/config"
	"pulsepay/internal/ingest"
	"pulsepay/internal/outbox"
	"pulsepay/internal/repo"
	"pulsepay/internal/service"
	"pulsepay/internal/settle"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := repo.NewPool(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		slog.Error("db pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	r := repo.New(pool)
	if err := r.Migrate(ctx); err != nil {
		slog.Error("migrate", "err", err)
		os.Exit(1)
	}
	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		slog.Error("redis ping", "err", err)
		os.Exit(1)
	}
	svc := service.New(r, rdb, cfg)
	ing := ingest.New(r, cfg)
	set := settle.New(r, svc, rdb)
	disp := outbox.New(r, svc)

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		ing.Run(ctx)
	}()
	go func() {
		defer wg.Done()
		set.Run(ctx)
	}()
	go func() {
		defer wg.Done()
		disp.Run(ctx)
	}()
	<-ctx.Done()
	wg.Wait()
}
