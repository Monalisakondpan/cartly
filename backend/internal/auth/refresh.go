package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"cartly/backend/internal/apperr"
)

// RefreshTokenTTL is how long a refresh token stays valid if it is not used.
const RefreshTokenTTL = 30 * 24 * time.Hour

// ReuseGrace is how long a just-rotated refresh token may still be used.
// Two tabs (or a retry after a lost response) refreshing at the same moment
// send the same token; without a grace period the second request looks
// like a stolen token and ends every session. A token revoked by logout or
// by "log out of all devices" gets no grace.
const ReuseGrace = 30 * time.Second

var (
	ErrInvalidRefreshToken error = apperr.New(apperr.Unauthenticated, "invalid or expired session, please log in again")
	// ErrRefreshTokenReuse means an already-used token came back. That only
	// happens if a token was copied, so every session of that user is ended.
	ErrRefreshTokenReuse error = apperr.New(apperr.Unauthenticated, "session was revoked for your security, please log in again")
)

type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...interface{}) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}

// TxBeginner is satisfied by *pgxpool.Pool and lets rotation run atomically.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Only a SHA-256 hash of each token is stored, so a database leak does not
// hand out working sessions.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func StoreRefreshToken(ctx context.Context, db DBTX, rawToken, subjectID, role string) error {
	_, err := db.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, subject_id, role, expires_at)
		 VALUES ($1, $2, $3, $4)`,
		hashToken(rawToken), subjectID, role, time.Now().Add(RefreshTokenTTL),
	)
	return err
}

// RotateRefreshToken exchanges a refresh token for a new one. The old token
// is revoked in the same transaction, so each token works exactly once.
//
// If a token that was already rotated or revoked is presented again, someone
// is replaying a copy: all of that user's sessions are revoked (reuse
// detection), which also logs out whoever stole the token.
func RotateRefreshToken(ctx context.Context, db TxBeginner, rawToken string) (subjectID, role, newToken string, err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return "", "", "", err
	}
	defer tx.Rollback(ctx)

	var expiresAt time.Time
	var revoked, inGrace bool
	err = tx.QueryRow(ctx,
		`SELECT subject_id, role, expires_at, revoked,
		        rotated_at IS NOT NULL AND rotated_at > NOW() - make_interval(secs => $2)
		 FROM refresh_tokens
		 WHERE token_hash = $1 FOR UPDATE`,
		hashToken(rawToken), ReuseGrace.Seconds(),
	).Scan(&subjectID, &role, &expiresAt, &revoked, &inGrace)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", ErrInvalidRefreshToken
	}
	if err != nil {
		return "", "", "", err
	}

	if revoked && !inGrace {
		if err := RevokeAllRefreshTokens(ctx, tx, subjectID, role); err != nil {
			return "", "", "", err
		}
		if err := tx.Commit(ctx); err != nil {
			return "", "", "", err
		}
		return subjectID, role, "", ErrRefreshTokenReuse
	}
	if time.Now().After(expiresAt) {
		return "", "", "", ErrInvalidRefreshToken
	}

	if _, err := tx.Exec(ctx,
		`UPDATE refresh_tokens SET revoked = true, rotated_at = COALESCE(rotated_at, NOW())
		 WHERE token_hash = $1`, hashToken(rawToken)); err != nil {
		return "", "", "", err
	}
	newToken, err = GenerateRefreshToken()
	if err != nil {
		return "", "", "", err
	}
	if err := StoreRefreshToken(ctx, tx, newToken, subjectID, role); err != nil {
		return "", "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", "", err
	}
	return subjectID, role, newToken, nil
}

// RevokeRefreshToken ends one session (logout on this device). The row is
// deleted rather than marked revoked: revoked rows are kept only for rotated
// tokens, where seeing one again means theft. A retry after a normal logout
// must not be mistaken for that and end the user's other sessions.
func RevokeRefreshToken(ctx context.Context, db DBTX, rawToken string) error {
	_, err := db.Exec(ctx, `DELETE FROM refresh_tokens WHERE token_hash = $1`, hashToken(rawToken))
	return err
}

// RevokeAllRefreshTokens ends every session of one account. IDs are only
// unique per account type (owner 5 and customer 5 are different people), so
// the role is part of the match.
func RevokeAllRefreshTokens(ctx context.Context, db DBTX, subjectID, role string) error {
	if _, err := db.Exec(ctx,
		// rotated_at is cleared too, so no just-rotated token keeps its grace.
		`UPDATE refresh_tokens SET revoked = true, rotated_at = NULL
		 WHERE subject_id = $1 AND role = $2 AND (revoked = false OR rotated_at IS NOT NULL)`,
		subjectID, role); err != nil {
		return err
	}
	return CutOffSessions(ctx, db, subjectID, role)
}

// accountTables maps a role to the table its accounts live in.
var accountTables = map[string]string{"owner": "users", "customer": "customers", "admin": "admins"}

// CutOffSessions makes every access token issued before now invalid, so a
// logout from all devices, a password change or a suspension takes effect
// on the next request instead of up to 15 minutes later. The time is
// rounded down to the second, like a token's issue time, so a token issued
// in the same second (a fresh login right after) still works.
func CutOffSessions(ctx context.Context, db DBTX, subjectID, role string) error {
	table, ok := accountTables[role]
	if !ok {
		return nil
	}
	_, err := db.Exec(ctx,
		`UPDATE `+table+` SET tokens_valid_after = date_trunc('second', NOW()) WHERE id = $1`, subjectID)
	return err
}
