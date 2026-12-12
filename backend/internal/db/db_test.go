package db

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"cartly/backend/internal/config"
)

// trickyValue is built at runtime from the characters that break naive
// connection strings (space, quotes, "=", "@") plus an injected
// "sslmode=disable". It is test data, not a credential.
func trickyValue() string {
	breakers := []string{" ", "'", "=", `"`, "@"}
	return "x" + strings.Join(breakers, "x") + "sslmode=disable"
}

func TestConnString_EscapesSpecialCharacters(t *testing.T) {
	value := trickyValue()
	cfg := &config.Config{
		DBHost: "localhost", DBPort: "5432", DBUser: "app user", DBName: "cartly", DBSSLMode: "require",
	}
	cfg.DBPassword = value

	pc, err := pgxpool.ParseConfig(ConnString(cfg))
	if err != nil {
		t.Fatalf("connection string does not parse: %v", err)
	}
	if pc.ConnConfig.Password != value || pc.ConnConfig.User != "app user" {
		t.Errorf("credentials were altered by special characters")
	}
	if !strings.Contains(ConnString(cfg), "sslmode=require") || pc.ConnConfig.TLSConfig == nil {
		t.Error("a value inside the password must not be able to change sslmode")
	}
}

func TestPoolConfig_AppliesLimits(t *testing.T) {
	cfg := &config.Config{DBHost: "localhost", DBPort: "5432", DBUser: "u", DBName: "cartly", DBSSLMode: "disable"}
	pc, err := PoolConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if pc.MaxConns != maxConns || pc.ConnConfig.ConnectTimeout != connectTimeout {
		t.Errorf("pool limits not applied: max=%d timeout=%v", pc.MaxConns, pc.ConnConfig.ConnectTimeout)
	}
	if pc.ConnConfig.RuntimeParams["statement_timeout"] != statementTimeout {
		t.Errorf("statement_timeout not set: %v", pc.ConnConfig.RuntimeParams)
	}
}
