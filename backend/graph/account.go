package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	zlog "github.com/rs/zerolog/log"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/session"
)

// accountTables maps a role to its account table. Fixed values only: the
// table name is put into SQL text, so it must never come from user input.
var accountTables = map[string]string{"owner": "users", "customer": "customers", "admin": "admins"}

// changePassword sets a new password for the logged-in account after
// checking the current one.
//
// Someone holding a stolen access token could use this form to guess the
// password, so wrong current passwords count toward the same lock as wrong
// logins. Afterwards every session ends (the old password may be known to
// someone else), and the user logs in again with the new one.
func (r *Resolver) changePassword(ctx context.Context, currentPassword, newPassword string) (bool, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil {
		return false, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in")
	}
	table, ok := accountTables[user.Role]
	if !ok {
		return false, apperr.New(apperr.Forbidden, "this account cannot change its password here")
	}

	var email, hash string
	err := r.DB.QueryRow(ctx,
		fmt.Sprintf(`SELECT email, password_hash FROM %s WHERE id = $1`, table), user.UserID,
	).Scan(&email, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, apperr.New(apperr.Unauthenticated, "this account no longer exists")
	}
	if err != nil {
		return false, err
	}

	if err := r.checkLoginLock(ctx, user.Role, email); err != nil {
		return false, err
	}
	if !auth.CheckPassword(currentPassword, hash) {
		r.recordLoginFailure(ctx, user.Role, email)
		return false, apperr.New(apperr.BadInput, "current password is incorrect")
	}
	if currentPassword == newPassword {
		return false, apperr.New(apperr.BadInput, "the new password must be different from the current one")
	}
	if err := auth.ValidatePassword(newPassword); err != nil {
		return false, err
	}
	newHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return false, err
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	// Only if the password is still the one that was checked: two changes
	// sent at once can't both succeed from the same current password.
	tag, err := tx.Exec(ctx,
		fmt.Sprintf(`UPDATE %s SET password_hash = $1 WHERE id = $2 AND password_hash = $3`, table),
		newHash, user.UserID, hash)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, apperr.New(apperr.Conflict, "your password was just changed elsewhere; log in again")
	}
	if err := auth.RevokeAllRefreshTokens(ctx, tx, user.UserID, user.Role); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	r.clearLoginFailures(ctx, user.Role, email)
	session.ClearRefreshCookie(ctx, user.Role)
	zlog.Info().Str("subject_id", user.UserID).Str("role", user.Role).Msg("password changed, sessions revoked")
	return true, nil
}
