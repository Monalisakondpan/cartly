package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"testing"
)

func TestMiddleware_AllowsRequestsWithinBurst(t *testing.T) {
	limiter := New(60, 5)

	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "192.168.1.1:12345"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("request %d: expected 200, got %d", i+1, rec.Code)
		}
	}
}

func TestMiddleware_BlocksRequestsOverBurst(t *testing.T) {
	limiter := New(60, 3)

	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "192.168.1.2:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.2:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 after exceeding burst, got %d", rec.Code)
	}
}

func TestMiddleware_DifferentIPsHaveSeparateLimits(t *testing.T) {
	limiter := New(60, 2)

	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.1:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.2:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("a different IP should not be affected by another IP's rate limit, got %d", rec.Code)
	}
}
func keyFor(t *testing.T, l *Limiter, remote string, xff ...string) string {
	t.Helper()
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = remote
	for _, h := range xff {
		req.Header.Add("X-Forwarded-For", h)
	}
	return l.ClientKey(req)
}

func TestClientKey_IgnoresForwardedForFromUntrustedPeers(t *testing.T) {
	l := New(60, 5)
	// Without a trusted proxy, a client cannot pick its own bucket.
	if got := keyFor(t, l, "203.0.113.9:5000", "1.2.3.4"); got != "203.0.113.9" {
		t.Errorf("spoofed X-Forwarded-For was trusted: got %q", got)
	}
}

func TestClientKey_UsesRightmostUntrustedHopBehindProxy(t *testing.T) {
	l := New(60, 5, WithTrustedProxies([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}))
	// The client wrote "6.6.6.6"; the load balancer appended the real IP.
	got := keyFor(t, l, "10.0.0.5:443", "6.6.6.6, 198.51.100.7")
	if got != "198.51.100.7" {
		t.Errorf("want the address the proxy saw, got %q", got)
	}
	// Two proxies in a chain: skip both.
	got = keyFor(t, l, "10.0.0.5:443", "6.6.6.6, 198.51.100.7, 10.1.1.1")
	if got != "198.51.100.7" {
		t.Errorf("want first untrusted hop from the right, got %q", got)
	}
	// Garbage in the header: fall back to the last good hop, not the garbage.
	got = keyFor(t, l, "10.0.0.5:443", "not-an-ip")
	if got != "10.0.0.5" {
		t.Errorf("invalid header must not become the key, got %q", got)
	}
}

func TestClientKey_GroupsIPv6By64(t *testing.T) {
	l := New(60, 5)
	a := keyFor(t, l, "[2001:db8:1:2::1]:5000")
	b := keyFor(t, l, "[2001:db8:1:2:ffff::9]:5000")
	if a != b || a != "2001:db8:1:2::/64" {
		t.Errorf("addresses in one /64 must share a bucket: %q vs %q", a, b)
	}
}

func TestLimiter_MemoryIsCapped(t *testing.T) {
	l := New(60, 1)
	for i := 0; i < maxVisitors+500; i++ {
		l.getVisitor("k" + strconv.Itoa(i))
	}
	if n := len(l.visitors); n != maxVisitors {
		t.Errorf("visitor map grew to %d entries; cap is %d", n, maxVisitors)
	}
}

func TestMiddleware_TellsClientWhenToRetry(t *testing.T) {
	l := New(60, 1)
	h := l.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "192.0.2.1:1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i == 1 && (rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "") {
			t.Errorf("want 429 with Retry-After, got %d %q", rec.Code, rec.Header().Get("Retry-After"))
		}
	}
}
