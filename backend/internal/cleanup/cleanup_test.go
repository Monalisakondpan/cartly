package cleanup

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"cartly/backend/internal/config"
	"cartly/backend/internal/db"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("SKIP_DB_TESTS") == "true" {
		t.Skip("skipping DB test")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("no test database: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), db.ConnString(cfg))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Long-expired tokens are deleted; tokens still valid, or expired so
// recently that a replay could still be detected, are kept.
func TestPurge_RemovesOnlyLongExpiredTokens(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	old, recent, live := "old-"+tag, "recent-"+tag, "live-"+tag
	expiry := map[string]string{old: "NOW() - INTERVAL '3 days'", recent: "NOW() - INTERVAL '1 hour'", live: "NOW() + INTERVAL '1 day'"}

	for h, when := range expiry {
		stmts := []string{
			`INSERT INTO refresh_tokens (token_hash, subject_id, role, expires_at, revoked) VALUES ($1, '1', 'customer', ` + when + `, true)`,
			`INSERT INTO password_reset_tokens (token_hash, subject_id, role, expires_at) VALUES ($1, '1', 'customer', ` + when + `)`,
			`INSERT INTO email_verification_tokens (token_hash, subject_id, role, expires_at) VALUES ($1, '1', 'customer', ` + when + `)`,
		}
		for _, s := range stmts {
			if _, err := pool.Exec(ctx, s, h); err != nil {
				t.Fatalf("seed %s: %v", s[:40], err)
			}
		}
	}

	if _, err := Purge(ctx, pool, Grace); err != nil {
		t.Fatal(err)
	}

	for _, table := range []string{"refresh_tokens", "password_reset_tokens", "email_verification_tokens"} {
		for h, wantKept := range map[string]bool{old: false, recent: true, live: true} {
			var n int
			pool.QueryRow(ctx, `SELECT COUNT(*) FROM `+table+` WHERE token_hash = $1`, h).Scan(&n)
			if (n == 1) != wantKept {
				t.Errorf("%s %s: kept=%v, want %v", table, h[:6], n == 1, wantKept)
			}
		}
		pool.Exec(ctx, `DELETE FROM `+table+` WHERE token_hash = ANY($1)`, []string{old, recent, live})
	}
}
