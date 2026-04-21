package handlers

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"subscription-server/internal/config"
	"subscription-server/internal/db"
)

type Handlers struct {
	log    *slog.Logger
	pool   *pgxpool.Pool
	q      *db.Queries
	cfg    config.Config
	secret []byte
	lim    *loginLimiter
}

func New(log *slog.Logger, pool *pgxpool.Pool, cfg config.Config) *Handlers {
	return &Handlers{
		log:    log,
		pool:   pool,
		q:      db.New(pool),
		cfg:    cfg,
		secret: []byte(cfg.JWTSecret),
		lim:    newLoginLimiter(),
	}
}
