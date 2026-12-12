package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"cartly/backend/internal/apperr"
)

// ResetTokenTTL is how long a password reset link stays valid.
const ResetTokenTTL = time.Hour

// ResetRequestCooldown limits how often a reset email can be sent to one
// account, so the form can't be used to flood someone's inbox.
const ResetRequestCooldown = time.Minute

// ErrInvalidResetToken is deliberately the same for unknown, used and
// expired links, so the response reveals nothing about the token.
var ErrInvalidResetToken error = apperr.New(apperr.BadInput, "this reset link is invalid or has expired, please request a new one")

func GenerateResetToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// RecentResetRequested reports whether a reset link was issued for this
// account within ResetRequestCooldown.
func RecentResetRequested(ctx context.Context, db DBTX, subjectID, role string) (bool, error) {
	var recent bool
	err := db.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM password_reset_tokens
		   WHERE subject_id = $1 AND role = $2 AND created_at > NOW() - make_interval(secs => $3))`,
		subjectID, role, ResetRequestCooldown.Seconds(),
	).Scan(&recent)
	return recent, err
}

// StoreResetToken saves a new reset link and invalidates any older unused
// links for the same account, so only the newest email works.
func StoreResetToken(ctx context.Context, db DBTX, rawToken, subjectID, role string) error {
	if _, err := db.Exec(ctx,
		`UPDATE password_reset_tokens SET used = true
		 WHERE subject_id = $1 AND role = $2 AND used = false`,
		subjectID, role); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO password_reset_tokens (token_hash, subject_id, role, expires_at)
		 VALUES ($1, $2, $3, $4)`,
		hashToken(rawToken), subjectID, role, time.Now().Add(ResetTokenTTL),
	)
	return err
}

// ConsumeResetToken checks a reset link and marks it used in one atomic
// statement. Two requests racing with the same link can't both pass: the
// database lets exactly one UPDATE match "used = false".
func ConsumeResetToken(ctx context.Context, db DBTX, rawToken string) (subjectID, role string, err error) {
	err = db.QueryRow(ctx,
		`UPDATE password_reset_tokens SET used = true
		 WHERE token_hash = $1 AND used = false AND expires_at > NOW()
		 RETURNING subject_id, role`,
		hashToken(rawToken),
	).Scan(&subjectID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrInvalidResetToken
	}
	return subjectID, role, err
}
