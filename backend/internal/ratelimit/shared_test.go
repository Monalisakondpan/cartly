package ratelimit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// redisURL is the Redis the tests use (REDIS_TEST_URL); without one they skip.
func redisURL(t *testing.T) string {
	t.Helper()
	u := os.Getenv("REDIS_TEST_URL")
	if u == "" {
		t.Skip("REDIS_TEST_URL not set")
	}
	return u
}

func hit(h http.Handler, ip string) int {
	req := httptest.NewRequest(http.MethodGet, "/query", nil)
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

// Two servers sharing Redis enforce one limit together, not one each.
func TestShared_OneLimitAcrossServers(t *testing.T) {
	url := redisURL(t)
	a, err := NewShared(url, 5, New(1000, 1000))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewShared(url, 5, New(1000, 1000))
	t.Cleanup(func() { a.Close(); b.Close() })
	// The test Redis database starts empty, so earlier runs don't count.
	a.rdb.FlushDB(context.Background())
	const ip = "10.9.0.1"

	serverA, serverB := a.Middleware(ok), b.Middleware(ok)
	allowed := 0
	for i := 0; i < 10; i++ {
		srv := serverA
		if i%2 == 1 {
			srv = serverB
		}
		if hit(srv, ip) == http.StatusOK {
			allowed++
		}
	}
	if allowed != 5 {
		t.Errorf("want 5 requests allowed across both servers, got %d", allowed)
	}
	if hit(serverA, "10.8.0.1") != http.StatusOK {
		t.Error("another client must have its own limit")
	}
}

// When Redis is down, each server still limits on its own.
func TestShared_FallsBackWhenRedisIsDown(t *testing.T) {
	s, err := NewShared("redis://127.0.0.1:1/0", 1000, New(60, 2))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := s.Middleware(ok)
	codes := []int{hit(h, "10.7.0.1"), hit(h, "10.7.0.1"), hit(h, "10.7.0.1")}
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK || codes[2] != http.StatusTooManyRequests {
		t.Errorf("want the in-memory limit (2 then 429), got %v", codes)
	}
}

func TestNewShared_RejectsBadURL(t *testing.T) {
	if _, err := NewShared("not a url", 10, New(10, 1)); err == nil {
		t.Error("a bad URL must be refused")
	}
}
