package main

import (
	"cartly/backend/internal/storage"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"cartly/backend/internal/config"
	"cartly/backend/internal/email"
	"cartly/backend/internal/health"
)

// router builds the real router with a pool that points at nothing; pgx
// connects lazily, so only the health check ever tries to reach it.
func router(t *testing.T, env string) http.Handler {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@127.0.0.1:1/x?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	cfg := &config.Config{JWTSecret: "0123456789abcdef0123456789abcdef", AppEnv: env}
	return newRouter(cfg, &storage.PGLedger{DB: pool, Blobs: storage.DiskBlobs{Dir: t.TempDir()}}, health.New(pool), email.NewSender(email.Config{}))
}

func get(h http.Handler, path string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

func TestRouter_HealthChecks(t *testing.T) {
	h := router(t, "production")
	if code := get(h, "/healthz"); code != http.StatusOK {
		t.Errorf("/healthz: want 200, got %d", code)
	}
	if code := get(h, "/readyz"); code != http.StatusServiceUnavailable {
		t.Errorf("/readyz with no database: want 503, got %d", code)
	}
}

func TestRouter_PlaygroundOnlyInDevelopment(t *testing.T) {
	if code := get(router(t, "production"), "/"); code != http.StatusNotFound {
		t.Errorf("production playground: want 404, got %d", code)
	}
	if code := get(router(t, "development"), "/"); code != http.StatusOK {
		t.Errorf("development playground: want 200, got %d", code)
	}
}

func TestAllowOrigins(t *testing.T) {
	allow := allowOrigins("http://a.test, http://b.test")
	if !allow("http://b.test") || allow("http://evil.test") {
		t.Error("CORS origin list not applied")
	}
	if !allowOrigins("")("http://localhost:5173") {
		t.Error("default origin missing")
	}
}
