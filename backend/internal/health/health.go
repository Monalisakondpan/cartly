// Package health serves the liveness and readiness checks used by Docker,
// Kubernetes and load balancers.
//
//	/healthz  the process is up (no dependencies checked)
//	/readyz   the server can do real work: the database answers
//
// A load balancer sends traffic only to ready instances, and stops sending
// it as soon as shutdown begins.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
)

// Pinger is anything that can check a dependency, such as *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Checker answers the health endpoints.
type Checker struct {
	db       Pinger
	timeout  time.Duration
	draining atomic.Bool
}

func New(db Pinger) *Checker {
	return &Checker{db: db, timeout: 2 * time.Second}
}

// StartDraining makes /readyz fail, so the load balancer stops routing new
// requests here while in-flight ones finish.
func (c *Checker) StartDraining() { c.draining.Store(true) }

func write(w http.ResponseWriter, status int, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Live reports that the process is running.
func (c *Checker) Live(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Ready reports whether the server can serve requests. The response says
// which check failed but never includes error details.
func (c *Checker) Ready(w http.ResponseWriter, r *http.Request) {
	if c.draining.Load() {
		write(w, http.StatusServiceUnavailable, map[string]string{"status": "shutting_down"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), c.timeout)
	defer cancel()
	if err := c.db.Ping(ctx); err != nil {
		write(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "database": "down"})
		return
	}
	write(w, http.StatusOK, map[string]string{"status": "ok", "database": "up"})
}
