package db

import (
	"context"
	"net/url"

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

func Connect(cfg *config.Config) *pgxpool.Pool {
	pool, err := pgxpool.New(context.Background(), ConnString(cfg))
	if err != nil {
		log.Fatal().Err(err).Msg("Unable to create connection pool")
	}
	if err := pool.Ping(context.Background()); err != nil {
		log.Fatal().Err(err).Msg("Unable to ping database")
	}
	log.Info().Str("host", cfg.DBHost).Str("database", cfg.DBName).Str("sslmode", cfg.DBSSLMode).Msg("Connected to database successfully")
	return pool
}
