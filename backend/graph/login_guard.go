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
)

// Per-account login throttling: after MaxLoginFailures wrong passwords
// within LoginFailureWindow, the account is locked for LoginLockout. The
// IP rate limiter alone can't stop guessing from many addresses.
const (
	MaxLoginFailures   = 5
	LoginFailureWindow = 15 * time.Minute
	LoginLockout       = 15 * time.Minute
)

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

// checkLoginLock refuses the attempt while the account is locked, even with
// the right password, so guessing can't continue during the lockout.
func (r *Resolver) checkLoginLock(ctx context.Context, role, email string) error {
	var until time.Time
	err := r.DB.QueryRow(ctx,
		`SELECT locked_until FROM login_attempts
		 WHERE role = $1 AND email_hash = $2 AND locked_until > NOW()`, role, loginKey(email),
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

// recordLoginFailure counts a wrong password (or unknown email) and locks
// the account when the limit is reached.
func (r *Resolver) recordLoginFailure(ctx context.Context, role, email string) {
	var failures int
	window, lockout := LoginFailureWindow.Seconds(), LoginLockout.Seconds()
	err := r.DB.QueryRow(ctx,
		`INSERT INTO login_attempts AS a (role, email_hash, failures, last_failure)
		 VALUES ($1, $2, 1, NOW())
		 ON CONFLICT (role, email_hash) DO UPDATE SET
		   failures = CASE WHEN a.last_failure < NOW() - $3 * INTERVAL '1 second' THEN 1 ELSE a.failures + 1 END,
		   last_failure = NOW()
		 RETURNING failures`, role, loginKey(email), window,
	).Scan(&failures)
	if err != nil {
		zlog.Error().Err(err).Msg("login guard: could not record failure")
		return
	}
	if failures >= MaxLoginFailures {
		if _, err := r.DB.Exec(ctx,
			`UPDATE login_attempts SET failures = 0, locked_until = NOW() + $3 * INTERVAL '1 second'
			 WHERE role = $1 AND email_hash = $2`, role, loginKey(email), lockout); err != nil {
			zlog.Error().Err(err).Msg("login guard: could not lock account")
			return
		}
		zlog.Warn().Str("role", role).Str("email_hash", loginKey(email)[:12]).
			Int("failures", failures).Msg("login locked after repeated failures")
	}
	// Old rows are not needed once their window and lock have passed.
	r.DB.Exec(ctx, `DELETE FROM login_attempts
		WHERE last_failure < NOW() - INTERVAL '1 day' AND (locked_until IS NULL OR locked_until < NOW())`)
}

// clearLoginFailures forgets earlier failures after a successful login.
func (r *Resolver) clearLoginFailures(ctx context.Context, role, email string) {
	if _, err := r.DB.Exec(ctx,
		`DELETE FROM login_attempts WHERE role = $1 AND email_hash = $2`, role, loginKey(email)); err != nil {
		zlog.Error().Err(err).Msg("login guard: could not clear failures")
	}
}
