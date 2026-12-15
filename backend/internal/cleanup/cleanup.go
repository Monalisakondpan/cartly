// Package cleanup deletes rows nothing needs any more: login sessions,
// password-reset links and email-verification links that have expired.
// Without it these tables grow forever.
package cleanup

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog/log"
)

// Execer is the part of a pgx pool this package needs.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Grace keeps expired rows a little longer than strictly needed. A revoked
// refresh token must still be found while it could be replayed (that is how
// token theft is detected), and that is only possible until it expires.
const Grace = 24 * time.Hour

// statements are run in order; each deletes one kind of expired row.
var statements = []struct{ name, sql string }{
	{"refresh_tokens", `DELETE FROM refresh_tokens WHERE expires_at < NOW() - $1 * INTERVAL '1 second'`},
	{"password_reset_tokens", `DELETE FROM password_reset_tokens WHERE expires_at < NOW() - $1 * INTERVAL '1 second'`},
	{"email_verification_tokens", `DELETE FROM email_verification_tokens WHERE expires_at < NOW() - $1 * INTERVAL '1 second'`},
}

// Purge deletes expired rows and returns how many it removed per table.
func Purge(ctx context.Context, db Execer, grace time.Duration) (map[string]int64, error) {
	removed := make(map[string]int64, len(statements))
	for _, s := range statements {
		tag, err := db.Exec(ctx, s.sql, grace.Seconds())
		if err != nil {
			return removed, err
		}
		removed[s.name] = tag.RowsAffected()
	}
	return removed, nil
}

// Run purges once now and then every interval until ctx ends.
func Run(ctx context.Context, db Execer, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		removed, err := Purge(ctx, db, Grace)
		if err != nil {
			log.Error().Err(err).Msg("expired token cleanup failed")
		} else {
			total := int64(0)
			for _, n := range removed {
				total += n
			}
			if total > 0 {
				log.Info().Interface("removed", removed).Msg("expired tokens removed")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
