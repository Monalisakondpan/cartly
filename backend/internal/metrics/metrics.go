// Package metrics exposes Prometheus metrics: request counts, error rates
// and latency per route, database pool use, and Go runtime stats. They are
// served on a separate, internal-only address (METRICS_ADDR), never on the
// public API port.
package metrics

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry holds every Cartly metric. A registry of its own (not the global
// default) keeps tests independent.
type Registry struct {
	reg      *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight prometheus.Gauge
}

func New() *Registry {
	r := &Registry{
		reg: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "cartly_http_requests_total",
			Help: "HTTP requests handled, by route and status code.",
		}, []string{"route", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "cartly_http_request_duration_seconds",
			Help:    "Time to handle an HTTP request, by route.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		}, []string{"route"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "cartly_http_requests_in_flight",
			Help: "HTTP requests being handled right now.",
		}),
	}
	r.reg.MustRegister(r.requests, r.duration, r.inFlight,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return r
}

// WatchPool adds gauges for the database connection pool, read when
// Prometheus scrapes.
func (r *Registry) WatchPool(pool *pgxpool.Pool) {
	gauge := func(name, help string, read func(*pgxpool.Stat) float64) prometheus.Collector {
		return prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help},
			func() float64 { return read(pool.Stat()) })
	}
	r.reg.MustRegister(
		gauge("cartly_db_connections_in_use", "Database connections busy with a query.",
			func(s *pgxpool.Stat) float64 { return float64(s.AcquiredConns()) }),
		gauge("cartly_db_connections_idle", "Open database connections waiting for work.",
			func(s *pgxpool.Stat) float64 { return float64(s.IdleConns()) }),
		gauge("cartly_db_connections_max", "Most connections the pool may open.",
			func(s *pgxpool.Stat) float64 { return float64(s.MaxConns()) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "cartly_db_connection_waits_total",
			Help: "Times a request had to wait for a free database connection.",
		}, func() float64 { return float64(pool.Stat().EmptyAcquireCount()) }),
	)
}

// Handler serves the metrics in Prometheus text format.
func (r *Registry) Handler() http.Handler {
	return promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{})
}

// Middleware counts and times every request. Routes are reduced to a
// fixed set of names so URLs (image names, typos, scans) can't create an
// unbounded number of metric series.
func (r *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		start := time.Now()
		r.inFlight.Inc()
		defer r.inFlight.Dec()
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, req)
		route := Route(req.URL.Path)
		r.requests.WithLabelValues(route, strconv.Itoa(rec.code)).Inc()
		r.duration.WithLabelValues(route).Observe(time.Since(start).Seconds())
	})
}

// Route names the API route a path belongs to.
func Route(path string) string {
	switch {
	case path == "/query", path == "/upload", path == "/healthz", path == "/readyz", path == "/":
		return path
	case strings.HasPrefix(path, "/uploads/"):
		return "/uploads/"
	}
	return "other"
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the real writer (flushing,
// deadlines).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
