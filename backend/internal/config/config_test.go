package config

import (
	"strings"
	"testing"
)

const goodSecret = "0123456789abcdef0123456789abcdef" // 32 characters

func validConfig() *Config {
	return &Config{
		DBHost: "localhost", DBPort: "5432", DBUser: "postgres", DBName: "cartly",
		DBSSLMode: "disable", JWTSecret: goodSecret, AppEnv: "development",
	}
}

func TestValidate_AcceptsGoodConfig(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestValidate_JWTSecret(t *testing.T) {
	tests := map[string]string{
		"":              "JWT_SECRET is not set",
		"short-secret":  "must be at least 32",
		goodSecret[:31]: "must be at least 32",
		"secret":        "must be at least 32",
		"CHANGEME":      "must be at least 32",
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

func TestValidate_AppEnv(t *testing.T) {
	for env, ok := range map[string]bool{"development": true, "production": true, "": false, "prod": false, "staging": false} {
		c := validConfig()
		c.AppEnv = env
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("APP_ENV %q: valid=%v, got err %v", env, ok, err)
		}
	}
}

func TestTrustedProxyPrefixes(t *testing.T) {
	c := validConfig()
	c.TrustedProxies = "10.0.0.0/8, 192.168.1.5 ,::1"
	got, err := c.TrustedProxyPrefixes()
	if err != nil || len(got) != 3 || got[1].String() != "192.168.1.5/32" || got[2].String() != "::1/128" {
		t.Fatalf("got %v, %v", got, err)
	}
	c.TrustedProxies = "10.0.0.0/8,not-an-ip"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "not-an-ip") {
		t.Errorf("bad proxy entry must be rejected, got %v", err)
	}
}

func TestLoad_RateLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_NAME", "cartly")
	t.Setenv("JWT_SECRET", goodSecret)

	t.Setenv("RATE_LIMIT_PER_MINUTE", "")
	cfg, err := Load()
	if err != nil || cfg.RequestsPerMinute() != 100 {
		t.Fatalf("default must be 100, got %v %v", cfg, err)
	}
	t.Setenv("RATE_LIMIT_PER_MINUTE", "600")
	if cfg, err := Load(); err != nil || cfg.RequestsPerMinute() != 600 {
		t.Errorf("want 600, got %v %v", cfg, err)
	}
	for _, bad := range []string{"0", "-5", "lots", "1000001"} {
		t.Setenv("RATE_LIMIT_PER_MINUTE", bad)
		if _, err := Load(); err == nil {
			t.Errorf("RATE_LIMIT_PER_MINUTE=%q must be refused", bad)
		}
	}
}

func TestLoad_UploadStorageAndRedis(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_NAME", "cartly")
	t.Setenv("JWT_SECRET", goodSecret)

	cfg, err := Load()
	if err != nil || cfg.UploadStorage != "disk" || cfg.RedisURL != "" {
		t.Fatalf("defaults: %+v %v", cfg, err)
	}
	t.Setenv("UPLOAD_STORAGE", "Postgres")
	t.Setenv("REDIS_URL", "redis://redis:6379/0")
	if cfg, err := Load(); err != nil || cfg.UploadStorage != "postgres" || cfg.RedisURL != "redis://redis:6379/0" {
		t.Errorf("got %+v %v", cfg, err)
	}
	t.Setenv("UPLOAD_STORAGE", "s3")
	if _, err := Load(); err == nil {
		t.Error("an unknown UPLOAD_STORAGE must be refused")
	}
	t.Setenv("UPLOAD_STORAGE", "disk")
	for _, bad := range []string{"localhost:6379", "http://redis:6379", "redis://"} {
		t.Setenv("REDIS_URL", bad)
		if _, err := Load(); err == nil {
			t.Errorf("REDIS_URL=%q must be refused", bad)
		}
	}
}

func TestLoad_MetricsAddr(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DB_HOST", "db")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_NAME", "cartly")
	t.Setenv("JWT_SECRET", goodSecret)
	for _, good := range []string{"", ":9090", "127.0.0.1:9090"} {
		t.Setenv("METRICS_ADDR", good)
		if cfg, err := Load(); err != nil || cfg.MetricsAddr != good {
			t.Errorf("METRICS_ADDR=%q: %v", good, err)
		}
	}
	for _, bad := range []string{"9090", "metrics", "http://x:9090"} {
		t.Setenv("METRICS_ADDR", bad)
		if _, err := Load(); err == nil {
			t.Errorf("METRICS_ADDR=%q must be refused", bad)
		}
	}
}
