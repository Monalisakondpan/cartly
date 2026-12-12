package config

import (
	"strings"
	"testing"
)

const goodSecret = "0123456789abcdef0123456789abcdef" // 32 characters

func validConfig() *Config {
	return &Config{
		DBHost: "localhost", DBPort: "5432", DBUser: "postgres", DBName: "cartly",
		DBSSLMode: "disable", JWTSecret: goodSecret,
	}
}

func TestValidate_AcceptsGoodConfig(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestValidate_JWTSecret(t *testing.T) {
	tests := map[string]string{
		"":                "JWT_SECRET is not set",
		"short-secret":    "must be at least 32",
		goodSecret[:31]:   "must be at least 32",
		"secret":          "must be at least 32",
		"CHANGEME":        "must be at least 32",
	}
	for secret, want := range tests {
		c := validConfig()
		c.JWTSecret = secret
		err := c.Validate()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("JWT_SECRET %q: want error containing %q, got %v", secret, want, err)
		}
	}
}

func TestValidate_ListsEveryProblemAtOnce(t *testing.T) {
	c := &Config{DBSSLMode: "sometimes"}
	err := c.Validate()
	if err == nil {
		t.Fatal("empty config must be rejected")
	}
	for _, want := range []string{"JWT_SECRET", "DB_HOST", "DB_USER", "DB_NAME", "DB_SSLMODE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %s, got:\n%v", want, err)
		}
	}
}

func TestLoad_FailsWithoutSecretAndTrimsValues(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env file here
	t.Setenv("DB_HOST", " db.internal ")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_NAME", "cartly")
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load must fail when JWT_SECRET is missing")
	}

	t.Setenv("JWT_SECRET", goodSecret)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.DBHost != "db.internal" || cfg.DBPort != "5432" || cfg.DBSSLMode != "disable" {
		t.Errorf("unexpected defaults or trimming: %+v", cfg)
	}
}
