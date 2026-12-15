package metrics

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func scrape(t *testing.T, r *Registry) string {
	t.Helper()
	rec := httptest.NewRecorder()
	r.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	b, _ := io.ReadAll(rec.Body)
	return string(b)
}

func TestMiddleware_CountsRequestsByRouteAndCode(t *testing.T) {
	r := New()
	h := r.Middleware(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/upload" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		w.Write([]byte("ok"))
	}))
	for _, p := range []string{"/query", "/query", "/upload", "/uploads/abc.png", "/wp-admin.php"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, p, nil))
	}
	out := scrape(t, r)
	for _, want := range []string{
		`cartly_http_requests_total{code="200",route="/query"} 2`,
		`cartly_http_requests_total{code="415",route="/upload"} 1`,
		`cartly_http_requests_total{code="200",route="/uploads/"} 1`,
		`cartly_http_requests_total{code="200",route="other"} 1`,
		`cartly_http_request_duration_seconds_count{route="/query"} 2`,
		`go_goroutines`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics missing %q", want)
		}
	}
	if strings.Contains(out, "abc.png") || strings.Contains(out, "wp-admin") {
		t.Error("raw paths must not become metric labels")
	}
}
