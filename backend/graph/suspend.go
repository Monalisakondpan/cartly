package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	zlog "github.com/rs/zerolog/log"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

// suspendableTables are the account kinds an admin may suspend. Admins
// can't suspend each other here. Fixed values only: the table name goes
// into SQL text, so it never comes from user input.
var suspendableTables = map[string]string{"owner": "users", "customer": "customers"}

// ErrSuspended is the answer to a correct login of a suspended account.
var ErrSuspended = apperr.New(apperr.Forbidden, "this account is suspended; contact Cartly support")

// setAccountSuspended suspends or reactivates a seller or customer. On
// suspension every refresh token is revoked in the same transaction, so the
// account's sessions end when their current access token expires (at most
// 15 minutes) and can't be renewed.
func (r *Resolver) setAccountSuspended(ctx context.Context, role, id string, suspended bool) (bool, error) {
	admin := auth.GetUserFromContext(ctx)
	if admin == nil || admin.Role != "admin" {
		return false, apperr.New(apperr.Forbidden, "unauthorized: admin access required")
	}
	table, ok := suspendableTables[role]
	if !ok {
		return false, apperr.New(apperr.BadInput, "role must be owner or customer")
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	value := "NULL"
	if suspended {
		value = "COALESCE(suspended_at, NOW())" // suspending twice keeps the first time
	}
	where := "id = $1"
	if role == "owner" {
		where += " AND role = 'owner'"
	}
	tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET suspended_at = %s WHERE %s`, table, value, where), id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, apperr.New(apperr.NotFound, "account not found")
	}
	if suspended {
		if err := auth.RevokeAllRefreshTokens(ctx, tx, id, role); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	zlog.Info().Str("admin_id", admin.UserID).Str("role", role).Str("subject_id", id).
		Bool("suspended", suspended).Msg("account suspension changed")
	return true, nil
}

// isSuspended reports whether a seller or customer account is suspended.
func (r *Resolver) isSuspended(ctx context.Context, role, id string) (bool, error) {
	table, ok := suspendableTables[role]
	if !ok {
		return false, nil
	}
	var suspended bool
	err := r.DB.QueryRow(ctx,
		fmt.Sprintf(`SELECT suspended_at IS NOT NULL FROM %s WHERE id = $1`, table), id,
	).Scan(&suspended)
	if errors.Is(err, pgx.ErrNoRows) {
		// No such account. Deleting an account revokes its sessions, so a
		// refresh can't get here for one; nothing to block.
		return false, nil
	}
	return suspended, err
}

// ownerNotSuspended is a condition on the stores table: the store's seller
// isn't suspended. Shoppers don't see, and can't order from, such a store.
const ownerNotSuspended = `NOT EXISTS (SELECT 1 FROM users su WHERE su.id = stores.user_id AND su.suspended_at IS NOT NULL)`
