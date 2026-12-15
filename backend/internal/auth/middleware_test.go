package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMiddleware_SessionCheckDecides(t *testing.T) {
	token, err := GenerateToken("7", "customer", testSecret)
	if err != nil {
		t.Fatal(err)
	}
	run := func(check SessionCheck) *UserContext {
		var got *UserContext
		h := Middleware(testSecret, check)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = GetUserFromContext(r.Context())
		}))
		req := httptest.NewRequest(http.MethodPost, "/query", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		h.ServeHTTP(httptest.NewRecorder(), req)
		return got
	}

	if u := run(nil); u == nil || u.UserID != "7" {
		t.Fatalf("without a check a valid token must authenticate, got %+v", u)
	}
	var seen string
	ok := func(_ context.Context, id, role string, iat time.Time) bool {
		seen = id + "/" + role
		return time.Since(iat) < time.Minute
	}
	if u := run(ok); u == nil {
		t.Error("an accepted session must authenticate")
	}
	if seen != "7/customer" {
		t.Errorf("check got %q", seen)
	}
	if u := run(func(context.Context, string, string, time.Time) bool { return false }); u != nil {
		t.Error("a refused session must run as a visitor")
	}
}
