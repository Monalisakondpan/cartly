package db

import (
	"context"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"cartly/backend/internal/config"
)

// ConnString builds a postgres:// URL with every part escaped, so a password
// containing spaces, quotes or "=" can't break or alter the connection string.
func ConnString(cfg *config.Config) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.DBUser, cfg.DBPassword),
		Host:     cfg.DBHost + ":" + cfg.DBPort,
		Path:     "/" + cfg.DBName,
		RawQuery: url.Values{"sslmode": {cfg.DBSSLMode}}.Encode(),
	}
	return u.String()
}

// Pool limits. Bounded connections protect Postgres from being overwhelmed,
// and statement_timeout stops a runaway query from holding a connection.
const (
	maxConns         = 20
	connectTimeout   = 5 * time.Second
	maxConnLifetime  = time.Hour
	maxConnIdleTime  = 15 * time.Minute
	statementTimeout = "30s"
)

// PoolConfig builds the pool configuration with the limits above.
func PoolConfig(cfg *config.Config) (*pgxpool.Config, error) {
	pc, err := pgxpool.ParseConfig(ConnString(cfg))
	if err != nil {
		return nil, err
	}
	pc.MaxConns = maxConns
	pc.MaxConnLifetime = maxConnLifetime
	pc.MaxConnIdleTime = maxConnIdleTime
	pc.ConnConfig.ConnectTimeout = connectTimeout
	pc.ConnConfig.RuntimeParams["statement_timeout"] = statementTimeout
	return pc, nil
}

func Connect(cfg *config.Config) *pgxpool.Pool {
	pc, err := PoolConfig(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("Invalid database configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		log.Fatal().Err(err).Msg("Unable to create connection pool")
	}
	if err := pool.Ping(ctx); err != nil {
		log.Fatal().Err(err).Msg("Unable to ping database")
	}
	log.Info().Str("host", cfg.DBHost).Str("database", cfg.DBName).Str("sslmode", cfg.DBSSLMode).
		Int32("max_conns", pc.MaxConns).Msg("Connected to database successfully")
	return pool
}
