package graph

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"cartly/backend/internal/requestid"
)

// SessionValid is the per-request check behind auth.Middleware. A signed,
// unexpired token is still refused when its account was deleted, is
// suspended, or had its sessions cut off (logout from all devices, password
// change or reset, suspension, stolen refresh token) after the token was
// issued. The request then runs as a visitor, and the apps refresh or ask
// the user to log in again.
func (r *Resolver) SessionValid(ctx context.Context, userID, role string, issuedAt time.Time) bool {
	table, ok := accountTables[role]
	if !ok {
		return false
	}
	suspended := "false"
	if _, canSuspend := suspendableTables[role]; canSuspend {
		suspended = "suspended_at IS NOT NULL"
	}
	var isSuspended bool
	var cutoff *time.Time
	err := r.DB.QueryRow(ctx,
		fmt.Sprintf(`SELECT %s, tokens_valid_after FROM %s WHERE id = $1`, suspended, table), userID,
	).Scan(&isSuspended, &cutoff)
	if errors.Is(err, pgx.ErrNoRows) {
		return false // account deleted
	}
	if err != nil {
		// Fail closed: without the check we can't tell a cut-off session apart.
		requestid.Logger(ctx).Error().Err(err).Msg("session check failed")
		return false
	}
	if isSuspended {
		return false
	}
	return cutoff == nil || !issuedAt.Before(*cutoff)
}
