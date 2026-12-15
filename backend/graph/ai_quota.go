package graph

import (
	"context"
	"time"

	"cartly/backend/internal/apperr"
)

// AI calls each seller may make per hour. Every call costs money, so one
// account (or a stolen session) can't run up the bill.
var aiHourlyLimits = map[string]int{
	"description": 30,
	"audit":       10,
}

// useAIQuota records one AI call for the seller, or refuses it when the
// hourly limit is reached. Calls older than a day are deleted on the way.
func (r *Resolver) useAIQuota(ctx context.Context, ownerID, kind string) error {
	limit := aiHourlyLimits[kind]
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// One seller's calls are counted one at a time, so parallel requests
	// can't all slip under the limit.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('ai_calls'), $1::int)`, ownerID); err != nil {
		return err
	}
	var used int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM ai_calls WHERE owner_id = $1 AND kind = $2 AND created_at > NOW() - INTERVAL '1 hour'`,
		ownerID, kind).Scan(&used); err != nil {
		return err
	}
	if used >= limit {
		return apperr.New(apperr.TooManyRequests,
			"you have used this AI feature %d times in the last hour; please try again later", limit)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ai_calls (owner_id, kind) VALUES ($1, $2)`, ownerID, kind); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM ai_calls WHERE owner_id = $1 AND created_at < $2`, ownerID, time.Now().Add(-24*time.Hour)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
