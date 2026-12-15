package ratelimit

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

// Shared counts requests in Redis, so every API server behind a load
// balancer enforces one common limit per client instead of one each.
//
// It uses a fixed one-minute window per client: the first request of a
// window creates the counter with a one-minute expiry, later ones increment
// it, in one atomic script. If Redis can't be reached, the server falls back
// to its own in-memory limiter rather than refusing or waving through every
// request.
type Shared struct {
	rdb      *redis.Client
	perMin   int
	fallback *Limiter
	now      func() time.Time

	mu       sync.Mutex
	warnedAt time.Time
}

// incrScript increments the window counter and sets its expiry on first use.
var incrScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return n`)

// NewShared limits each client to requestsPerMinute using Redis at url
// (e.g. redis://redis:6379/0). fallback is used while Redis is unreachable.
func NewShared(url string, requestsPerMinute int, fallback *Limiter) (*Shared, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	opts.DialTimeout = 500 * time.Millisecond
	opts.ReadTimeout = 300 * time.Millisecond
	opts.WriteTimeout = 300 * time.Millisecond
	return &Shared{rdb: redis.NewClient(opts), perMin: requestsPerMinute, fallback: fallback, now: time.Now}, nil
}

// Close releases the Redis connections.
func (s *Shared) Close() error { return s.rdb.Close() }

// allow reports whether key may make another request, and if not, how many
// seconds until its window resets.
func (s *Shared) allow(ctx context.Context, key string) (bool, int) {
	now := s.now()
	window := now.Unix() / 60
	redisKey := "ratelimit:" + key + ":" + strconv.FormatInt(window, 10)
	n, err := incrScript.Run(ctx, s.rdb, []string{redisKey}, 61_000).Int()
	if err != nil {
		s.warn(err)
		return s.fallback.allow(key)
	}
	if n <= s.perMin {
		return true, 0
	}
	return false, int(60 - now.Unix()%60)
}

// warn logs Redis trouble at most once a minute, not on every request.
func (s *Shared) warn(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now().Sub(s.warnedAt) > time.Minute {
		s.warnedAt = s.now()
		log.Warn().Err(err).Msg("rate limit: Redis unavailable, using this server's own limit")
	}
}
