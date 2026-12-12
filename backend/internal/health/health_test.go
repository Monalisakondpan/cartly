package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeDB struct {
	err   error
	delay time.Duration
}

func (f fakeDB) Ping(ctx context.Context) error {
	select {
	case <-time.After(f.delay):
		return f.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func call(h http.HandlerFunc) (int, string) {
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Code, rec.Body.String()
}

func TestReady_DatabaseUp(t *testing.T) {
	if code, body := call(New(fakeDB{}).Ready); code != 200 || !strings.Contains(body, `"database":"up"`) {
		t.Errorf("got %d %s", code, body)
	}
}

func TestReady_DatabaseDownHidesDetails(t *testing.T) {
	code, body := call(New(fakeDB{err: errors.New("dial tcp 10.0.0.5:5432: password authentication failed")}).Ready)
	if code != 503 || strings.Contains(body, "10.0.0.5") || strings.Contains(body, "password") {
		t.Errorf("want 503 without details, got %d %s", code, body)
	}
}

func TestReady_SlowDatabaseTimesOut(t *testing.T) {
	c := New(fakeDB{delay: time.Second})
	c.timeout = 50 * time.Millisecond
	start := time.Now()
	if code, _ := call(c.Ready); code != 503 || time.Since(start) > 500*time.Millisecond {
		t.Errorf("a hung database must fail the check quickly, got %d after %v", code, time.Since(start))
	}
}

func TestReady_FailsWhileDraining(t *testing.T) {
	c := New(fakeDB{})
	c.StartDraining()
	if code, body := call(c.Ready); code != 503 || !strings.Contains(body, "shutting_down") {
		t.Errorf("got %d %s", code, body)
	}
	if code, _ := call(c.Live); code != 200 {
		t.Errorf("liveness must stay up during shutdown, got %d", code)
	}
}
