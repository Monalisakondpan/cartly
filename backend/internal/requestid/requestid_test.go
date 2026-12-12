package requestid

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func run(t *testing.T, incoming string) (seen, header string) {
	t.Helper()
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = FromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if incoming != "" {
		req.Header.Set(Header, incoming)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return seen, rec.Header().Get(Header)
}

func TestMiddleware_AssignsIDToEveryRequest(t *testing.T) {
	a, ha := run(t, "")
	b, _ := run(t, "")
	if a == "" || a != ha {
		t.Fatalf("ID missing or not in header: ctx=%q header=%q", a, ha)
	}
	if a == b {
		t.Error("two requests got the same ID")
	}
}

func TestMiddleware_ReusesValidIncomingID(t *testing.T) {
	if seen, _ := run(t, "frontend-abc123"); seen != "frontend-abc123" {
		t.Errorf("valid incoming ID should be kept, got %q", seen)
	}
}

func TestMiddleware_RejectsLogInjection(t *testing.T) {
	for _, bad := range []string{"x\n{\"level\":\"error\",\"message\":\"fake\"}", "short", "<script>alert(1)</script>"} {
		if seen, _ := run(t, bad); seen == bad {
			t.Errorf("unsafe incoming ID was accepted: %q", bad)
		}
	}
}
