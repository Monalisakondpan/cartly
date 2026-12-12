package session

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func run(t *testing.T, secure bool, req *http.Request, fn func(ctx context.Context)) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Middleware(secure)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fn(r.Context()) })).ServeHTTP(rec, req)
	return rec
}

func TestSetRefreshCookieIsHttpOnlyStrict(t *testing.T) {
	req := httptest.NewRequest("POST", "/query", nil)
	rec := run(t, true, req, func(ctx context.Context) { SetRefreshCookie(ctx, "owner", "tok", time.Hour) })
	c := rec.Header().Get("Set-Cookie")
	for _, want := range []string{"cartly_rt_owner=tok", "Path=/query", "Max-Age=3600", "HttpOnly", "Secure", "SameSite=Strict"} {
		if !strings.Contains(c, want) {
			t.Errorf("cookie %q missing %q", c, want)
		}
	}
}

func TestClearAndReadCookie(t *testing.T) {
	req := httptest.NewRequest("POST", "/query", nil)
	req.AddCookie(&http.Cookie{Name: "cartly_rt_customer", Value: "abc"})
	req.Header.Set(ClientHeader, "web")
	var got, other string
	var web bool
	rec := run(t, false, req, func(ctx context.Context) {
		got, other, web = RefreshCookie(ctx, "customer"), RefreshCookie(ctx, "owner"), IsWebClient(ctx)
		ClearRefreshCookie(ctx, "customer")
	})
	if got != "abc" || other != "" || !web {
		t.Errorf("got %q other %q web %v", got, other, web)
	}
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, "Max-Age=0") || strings.Contains(c, "Secure") {
		t.Errorf("clear cookie: %q", c)
	}
}

func TestUnknownRoleAndNoMiddleware(t *testing.T) {
	req := httptest.NewRequest("POST", "/query", nil)
	rec := run(t, false, req, func(ctx context.Context) { SetRefreshCookie(ctx, "superadmin", "x", time.Hour) })
	if rec.Header().Get("Set-Cookie") != "" {
		t.Error("cookie set for an unknown role")
	}
	ctx := context.Background()
	if IsWebClient(ctx) || RefreshCookie(ctx, "owner") != "" {
		t.Error("no middleware must mean no web client and no cookie")
	}
	SetRefreshCookie(ctx, "owner", "x", time.Hour) // must not panic
}
