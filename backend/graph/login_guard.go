package graph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	zlog "github.com/rs/zerolog/log"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/ratelimit"
)

// Login throttling works on two levels so a stranger can't lock someone
// out just by typing their email with wrong passwords:
//
//   - per account and client network: after MaxLoginFailures wrong passwords
//     within LoginFailureWindow, that network is locked out of that account
//     for LoginLockout. The real owner, on another network, can still log in.
//   - per account: after MaxAccountFailures from all networks together, the
//     account is locked for everyone. This stops guessing spread over many
//     addresses, which the IP rate limiter alone can't catch.
const (
	MaxLoginFailures   = 5
	MaxAccountFailures = 20
	LoginFailureWindow = 15 * time.Minute
	LoginLockout       = 15 * time.Minute
)

// accountWide is the source used for the account-wide counter.
const accountWide = "*"

// loginSource identifies the client network of this request, hashed so IP
// addresses are not stored.
func loginSource(ctx context.Context) string {
	key := ratelimit.ClientFromContext(ctx)
	if key == "" {
		key = "unknown"
	}
	sum := sha256.Sum256([]byte("src:" + key))
	return hex.EncodeToString(sum[:])
}

var errInvalidLogin = apperr.New(apperr.Unauthenticated, "invalid email or password")

func loginKey(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

// burnPasswordCheck spends the same time as a real password check, so an
// unknown email answers as slowly as a wrong password and response times
// don't reveal which emails have accounts.
func burnPasswordCheck(password string) {
	dummyHashOnce.Do(func() { dummyHash, _ = auth.HashPassword("cartly-timing-equaliser") })
	auth.CheckPassword(password, dummyHash)
}

// checkLoginLock refuses the attempt while this network, or every network,
// is locked out of the account, even with the right password, so guessing
// can't continue during the lockout.
func (r *Resolver) checkLoginLock(ctx context.Context, role, email string) error {
	var until time.Time
	err := r.DB.QueryRow(ctx,
		`SELECT MAX(locked_until) FROM login_attempts
		 WHERE role = $1 AND email_hash = $2 AND source IN ($3, $4) AND locked_until > NOW()
		 HAVING MAX(locked_until) IS NOT NULL`, role, loginKey(email), loginSource(ctx), accountWide,
	).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		zlog.Error().Err(err).Msg("login guard: could not read lock")
		return apperr.New(apperr.Unavailable, "could not log in right now, please try again")
	}
	minutes := int(math.Ceil(time.Until(until).Minutes()))
	if minutes < 1 {
		minutes = 1
	}
	return apperr.New(apperr.TooManyRequests,
		"too many failed login attempts; try again in %d minute(s) or reset your password", minutes)
}

// recordLoginFailure counts a wrong password (or unknown email) for this
// network and for the account as a whole, and locks whichever reached its
// limit.
func (r *Resolver) recordLoginFailure(ctx context.Context, role, email string) {
	r.countFailure(ctx, role, email, loginSource(ctx), MaxLoginFailures)
	r.countFailure(ctx, role, email, accountWide, MaxAccountFailures)
	// Old rows are not needed once their window and lock have passed.
	r.DB.Exec(ctx, `DELETE FROM login_attempts
		WHERE last_failure < NOW() - INTERVAL '1 day' AND (locked_until IS NULL OR locked_until < NOW())`)
}

func (r *Resolver) countFailure(ctx context.Context, role, email, source string, limit int) {
	var failures int
	window, lockout := LoginFailureWindow.Seconds(), LoginLockout.Seconds()
	err := r.DB.QueryRow(ctx,
		`INSERT INTO login_attempts AS a (role, email_hash, source, failures, last_failure)
		 VALUES ($1, $2, $3, 1, NOW())
		 ON CONFLICT (role, email_hash, source) DO UPDATE SET
		   failures = CASE WHEN a.last_failure < NOW() - $4 * INTERVAL '1 second' THEN 1 ELSE a.failures + 1 END,
		   last_failure = NOW()
		 RETURNING failures`, role, loginKey(email), source, window,
	).Scan(&failures)
	if err != nil {
		zlog.Error().Err(err).Msg("login guard: could not record failure")
		return
	}
	if failures < limit {
		return
	}
	if _, err := r.DB.Exec(ctx,
		`UPDATE login_attempts SET failures = 0, locked_until = NOW() + $4 * INTERVAL '1 second'
		 WHERE role = $1 AND email_hash = $2 AND source = $3`, role, loginKey(email), source, lockout); err != nil {
		zlog.Error().Err(err).Msg("login guard: could not lock account")
		return
	}
	scope := "network"
	if source == accountWide {
		scope = "account"
	}
	zlog.Warn().Str("role", role).Str("email_hash", loginKey(email)[:12]).Str("scope", scope).
		Int("failures", failures).Msg("login locked after repeated failures")
}

// clearLoginFailures forgets this network's earlier failures after a
// successful login. Other networks' counts and locks stay, so a real login
// doesn't hand an attacker a fresh set of guesses.
func (r *Resolver) clearLoginFailures(ctx context.Context, role, email string) {
	if _, err := r.DB.Exec(ctx,
		`DELETE FROM login_attempts WHERE role = $1 AND email_hash = $2 AND source = $3`,
		role, loginKey(email), loginSource(ctx)); err != nil {
		zlog.Error().Err(err).Msg("login guard: could not clear failures")
	}
}
