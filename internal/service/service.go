package service

import (
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"pulsepay/internal/config"
	"pulsepay/internal/repo"
)

type Service struct {
	repo  *repo.Repo
	cache *redis.Client
	cfg   config.Config
	sf    singleflight.Group
}

func New(r *repo.Repo, rdb *redis.Client, cfg config.Config) *Service {
	return &Service{repo: r, cache: rdb, cfg: cfg}
}
