// Package ratelimit limits requests per client IP with a token bucket.
//
// It is in-memory, so each server instance counts separately; running
// several instances needs a shared store (e.g. Redis) instead.
package ratelimit

import (
	"context"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// maxVisitors caps memory use. Beyond it, new clients share one overflow
// bucket rather than growing the map without limit.
const maxVisitors = 100_000

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type Limiter struct {
	visitors map[string]*visitor
	overflow *rate.Limiter
	mu       sync.Mutex
	rps      rate.Limit
	burst    int
	trusted  []netip.Prefix
	now      func() time.Time
}

// Option configures a Limiter.
type Option func(*Limiter)

// WithTrustedProxies sets the proxies (e.g. a load balancer) whose
// X-Forwarded-For header is believed. From anyone else it is ignored,
// because any client can write whatever it likes in that header.
func WithTrustedProxies(p []netip.Prefix) Option {
	return func(l *Limiter) { l.trusted = p }
}

func New(requestsPerMinute int, burst int, opts ...Option) *Limiter {
	l := &Limiter{
		visitors: make(map[string]*visitor),
		rps:      rate.Limit(float64(requestsPerMinute) / 60.0),
		burst:    burst,
		now:      time.Now,
	}
	l.overflow = rate.NewLimiter(l.rps*10, burst*10)
	for _, o := range opts {
		o(l)
	}
	go l.cleanupLoop()
	return l
}

func (l *Limiter) getVisitor(key string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()

	if v, ok := l.visitors[key]; ok {
		v.lastSeen = l.now()
		return v.limiter
	}
	if len(l.visitors) >= maxVisitors {
		return l.overflow
	}
	lim := rate.NewLimiter(l.rps, l.burst)
	l.visitors[key] = &visitor{limiter: lim, lastSeen: l.now()}
	return lim
}

func (l *Limiter) cleanupLoop() {
	for {
		time.Sleep(time.Minute)
		l.mu.Lock()
		for k, v := range l.visitors {
			if l.now().Sub(v.lastSeen) > 3*time.Minute {
				delete(l.visitors, k)
			}
		}
		l.mu.Unlock()
	}
}

func (l *Limiter) isTrusted(a netip.Addr) bool {
	for _, p := range l.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientKey returns the bucket key for a request: the client's IP, or for
// IPv6 its /64 network, since one user usually controls a whole /64.
//
// X-Forwarded-For is read only when the direct peer is a trusted proxy, and
// then from the right: the rightmost address that is not a trusted proxy is
// the real client. Entries further left were written by the client and
// could be anything.
func (l *Limiter) ClientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return r.RemoteAddr
	}
	peer = peer.Unmap()
	client := peer

	if l.isTrusted(peer) {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		for i := len(hops) - 1; i >= 0; i-- {
			a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
			if err != nil {
				break
			}
			a = a.Unmap()
			client = a
			if !l.isTrusted(a) {
				break
			}
		}
	}

	if client.Is6() {
		p, _ := client.Prefix(64)
		return p.String()
	}
	return client.String()
}

func (l *Limiter) Middleware(next http.Handler) http.Handler {
	return middleware(l.ClientKey, func(_ *http.Request, key string) (bool, int) { return l.allow(key) }, next)
}

// allow reports whether key may make another request, and if not, how many
// seconds to wait.
func (l *Limiter) allow(key string) (bool, int) {
	if l.getVisitor(key).Allow() {
		return true, 0
	}
	return false, int(math.Ceil(1 / float64(l.rps)))
}

// Middleware rejects requests over the shared limit with 429. Clients are
// identified as by the in-memory limiter (trusted proxies included).
func (s *Shared) Middleware(next http.Handler) http.Handler {
	return middleware(s.fallback.ClientKey, func(r *http.Request, key string) (bool, int) {
		return s.allow(r.Context(), key)
	}, next)
}

func middleware(clientKey func(*http.Request) string, allow func(*http.Request, string) (bool, int), next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := clientKey(r)
		if ok, retryAfter := allow(r, key); !ok {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(max(1, retryAfter)))
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"errors":[{"message":"Too many requests. Please slow down.","extensions":{"code":"RATE_LIMITED"}}]}`))
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientCtxKey{}, key)))
	})
}

type clientCtxKey struct{}

// ClientFromContext returns the client key (IP, or IPv6 /64) the limiter
// worked out for this request, or "" outside the limiter.
func ClientFromContext(ctx context.Context) string {
	k, _ := ctx.Value(clientCtxKey{}).(string)
	return k
}

// ContextWithClient sets the client key, for tests.
func ContextWithClient(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, clientCtxKey{}, key)
}
