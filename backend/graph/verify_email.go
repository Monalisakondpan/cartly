package graph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	zlog "github.com/rs/zerolog/log"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/email"
)

// Email verification. A new seller or customer gets a single-use link and
// must confirm the address before opening a store or placing an order, so
// nobody can sign up with someone else's address. A server that can't send
// email (local development, the demo) has nothing to confirm with, so its
// accounts count as confirmed at once.

const (
	verifyLinkTTL      = 24 * time.Hour
	verifyResendWindow = time.Minute
)

var verifiableTables = map[string]string{"owner": "users", "customer": "customers"}

var errEmailNotVerified = apperr.New(apperr.Forbidden,
	"please confirm your email address first: open the link we emailed you, or send a new one from your account page")

var errInvalidVerifyLink = apperr.New(apperr.BadInput, "this confirmation link is invalid or has expired; send a new one from your account page")

func hashVerifyToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// startEmailVerification runs right after an account is created, inside
// the same transaction. It emails a confirmation link, or confirms the
// address at once when this server can't send email.
func (r *Resolver) startEmailVerification(ctx context.Context, db auth.DBTX, role, subjectID, address string) error {
	table := verifiableTables[role]
	if !r.Mailer.Enabled() {
		_, err := db.Exec(ctx, fmt.Sprintf(`UPDATE %s SET email_verified_at = NOW() WHERE id = $1`, table), subjectID)
		return err
	}
	token, err := auth.GenerateResetToken()
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`UPDATE email_verification_tokens SET used = true WHERE subject_id = $1 AND role = $2 AND used = false`,
		subjectID, role); err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO email_verification_tokens (token_hash, subject_id, role, expires_at) VALUES ($1, $2, $3, $4)`,
		hashVerifyToken(token), subjectID, role, time.Now().Add(verifyLinkTTL)); err != nil {
		return err
	}
	link := fmt.Sprintf("%s/verify-email?token=%s", r.Config.FrontendURL, url.QueryEscape(token))
	r.Mailer.SendAsync(address, email.VerifyEmail(link), "verify_email")
	return nil
}

// verifyEmail consumes a confirmation link.
func (r *Resolver) verifyEmail(ctx context.Context, token string) (bool, error) {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var subjectID, role string
	err = tx.QueryRow(ctx,
		`UPDATE email_verification_tokens SET used = true
		 WHERE token_hash = $1 AND used = false AND expires_at > NOW()
		 RETURNING subject_id, role`, hashVerifyToken(token)).Scan(&subjectID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, errInvalidVerifyLink
	}
	if err != nil {
		return false, err
	}
	table, ok := verifiableTables[role]
	if !ok {
		return false, errInvalidVerifyLink
	}
	tag, err := tx.Exec(ctx,
		fmt.Sprintf(`UPDATE %s SET email_verified_at = COALESCE(email_verified_at, NOW()) WHERE id = $1`, table), subjectID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, errInvalidVerifyLink // the account was deleted
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	zlog.Info().Str("subject_id", subjectID).Str("role", role).Msg("email address confirmed")
	return true, nil
}

// resendVerificationEmail sends a fresh link to the logged-in account, at
// most once a minute.
func (r *Resolver) resendVerificationEmail(ctx context.Context) (bool, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil {
		return false, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in")
	}
	table, ok := verifiableTables[user.Role]
	if !ok {
		return false, apperr.New(apperr.BadInput, "this account has no email to confirm")
	}
	var address string
	var verified bool
	if err := r.DB.QueryRow(ctx,
		fmt.Sprintf(`SELECT email, email_verified_at IS NOT NULL FROM %s WHERE id = $1`, table), user.UserID,
	).Scan(&address, &verified); err != nil {
		return false, err
	}
	if verified {
		return true, nil
	}
	var recent bool
	if err := r.DB.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM email_verification_tokens
		 WHERE subject_id = $1 AND role = $2 AND created_at > NOW() - make_interval(secs => $3))`,
		user.UserID, user.Role, verifyResendWindow.Seconds()).Scan(&recent); err != nil {
		return false, err
	}
	if recent {
		return false, apperr.New(apperr.TooManyRequests, "we just sent you a link; please wait a minute before asking for another")
	}
	return true, r.startEmailVerification(ctx, r.DB, user.Role, user.UserID, address)
}

// requireVerifiedEmail refuses an action until the account's address is
// confirmed.
func (r *Resolver) requireVerifiedEmail(ctx context.Context, role, subjectID string) error {
	table, ok := verifiableTables[role]
	if !ok || !r.Mailer.Enabled() {
		return nil // admins, or a server that can't send the link
	}
	var verified bool
	if err := r.DB.QueryRow(ctx,
		fmt.Sprintf(`SELECT email_verified_at IS NOT NULL FROM %s WHERE id = $1`, table), subjectID,
	).Scan(&verified); err != nil {
		return err
	}
	if !verified {
		return errEmailNotVerified
	}
	return nil
}

// emailVerified reports whether the account's address is confirmed (admins
// always count as confirmed).
func (r *Resolver) emailVerified(ctx context.Context, role, subjectID string) (bool, error) {
	if err := r.requireVerifiedEmail(ctx, role, subjectID); err != nil {
		if errors.Is(err, errEmailNotVerified) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
