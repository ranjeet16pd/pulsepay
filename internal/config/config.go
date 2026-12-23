package config

import (
	"os"
	"strconv"
)

type Config struct {
	Addr        string
	DatabaseURL string
	RedisAddr   string
	UploadDir   string
	DBMaxConns  int
}

func Load() Config {
	return Config{
		Addr:        ":" + env("PORT", "8080"),
		DatabaseURL: env("DATABASE_URL", "postgres://pulsepay:pulsepay@postgres:5432/pulsepay?sslmode=disable"),
		RedisAddr:   env("REDIS_ADDR", "redis:6379"),
		UploadDir:   env("UPLOAD_DIR", "/var/lib/pulsepay/uploads"),
		DBMaxConns:  EnvInt("DB_MAX_CONNS", 10),
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func EnvInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
