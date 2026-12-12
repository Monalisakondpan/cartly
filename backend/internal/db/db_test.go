package db

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"cartly/backend/internal/config"
)

func TestConnString_EscapesSpecialCharacters(t *testing.T) {
	cfg := &config.Config{
		DBHost: "localhost", DBPort: "5432", DBUser: "app user", DBName: "cartly",
		DBPassword: `p@ss word'="sslmode=disable`, DBSSLMode: "require",
	}
	pc, err := pgxpool.ParseConfig(ConnString(cfg))
	if err != nil {
		t.Fatalf("connection string does not parse: %v", err)
	}
	if pc.ConnConfig.Password != cfg.DBPassword || pc.ConnConfig.User != "app user" {
		t.Errorf("credentials were altered: user=%q password=%q", pc.ConnConfig.User, pc.ConnConfig.Password)
	}
	if !strings.Contains(ConnString(cfg), "sslmode=require") || pc.ConnConfig.TLSConfig == nil {
		t.Error("a password must not be able to change sslmode")
	}
}
