package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"cartly/backend/internal/config"
	"cartly/backend/internal/db"
)

func testLedger(t *testing.T) (*PGLedger, string) {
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
	var owner string
	email := fmt.Sprintf("ledger-%d@example.com", time.Now().UnixNano())
	if err := pool.QueryRow(context.Background(), `INSERT INTO users (email, password_hash, role, first_name, last_name)
		VALUES ($1, 'x', 'owner', 'L', 'L') RETURNING id`, email).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM uploads WHERE owner_id = $1`, owner)
		pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, owner)
	})
	return &PGLedger{DB: pool}, owner
}

func name(i int) string { return fmt.Sprintf("%032x.png", time.Now().UnixNano()+int64(i)) }

func TestLedgerEnforcesQuota(t *testing.T) {
	l, owner := testLedger(t)
	ctx := context.Background()
	if err := l.Record(ctx, owner, name(0), MaxUploadBytesPerOwner-10); err != nil {
		t.Fatal(err)
	}
	if err := l.Record(ctx, owner, name(1), 11); !errors.Is(err, ErrQuotaExceeded) {
		t.Errorf("byte limit not enforced: %v", err)
	}
	if err := l.Record(ctx, owner, name(2), 10); err != nil {
		t.Errorf("upload within the limit refused: %v", err)
	}
	// File count limit.
	l.DB.Exec(ctx, `DELETE FROM uploads WHERE owner_id = $1`, owner)
	for i := 0; i < MaxUploadsPerOwner; i++ {
		if err := l.Record(ctx, owner, name(10+i), 1); err != nil {
			t.Fatalf("upload %d: %v", i, err)
		}
	}
	if err := l.Record(ctx, owner, name(9999), 1); !errors.Is(err, ErrQuotaExceeded) {
		t.Errorf("file limit not enforced: %v", err)
	}
}

func TestSweepRemovesOnlyOldUnusedTrackedFiles(t *testing.T) {
	l, owner := testLedger(t)
	ctx := context.Background()
	dir := t.TempDir()
	write := func(n string) { os.WriteFile(filepath.Join(dir, n), []byte("img"), 0o644) }

	unused, used, fresh, untracked := name(1), name(2), name(3), name(4)
	for _, n := range []string{unused, used, fresh, untracked} {
		write(n)
	}
	for _, n := range []string{unused, used, fresh} {
		if err := l.Record(ctx, owner, n, 3); err != nil {
			t.Fatal(err)
		}
	}
	l.DB.Exec(ctx, `UPDATE uploads SET created_at = NOW() - INTERVAL '2 days' WHERE filename IN ($1, $2)`, unused, used)

	// A product still uses "used".
	var store string
	l.DB.QueryRow(ctx, `INSERT INTO stores (user_id, name, slug) VALUES ($1, 'L', $2) RETURNING id`,
		owner, fmt.Sprintf("ledger-%d", time.Now().UnixNano())).Scan(&store)
	t.Cleanup(func() {
		l.DB.Exec(ctx, `DELETE FROM products WHERE store_id = $1`, store)
		l.DB.Exec(ctx, `DELETE FROM stores WHERE id = $1`, store)
	})
	if _, err := l.DB.Exec(ctx, `INSERT INTO products (store_id, name, slug, price, stock_quantity, image_url)
		VALUES ($1, 'P', 'p', 1, 1, $2)`, store, "http://api.test/uploads/"+used); err != nil {
		t.Fatal(err)
	}

	l.Blobs = DiskBlobs{Dir: dir}
	removed, err := l.Sweep(ctx, UploadGracePeriod)
	if err != nil || removed != 1 {
		t.Fatalf("removed %d, err %v", removed, err)
	}
	exists := func(n string) bool { _, err := os.Stat(filepath.Join(dir, n)); return err == nil }
	if exists(unused) {
		t.Error("old unused upload was kept")
	}
	if !exists(used) || !exists(fresh) || !exists(untracked) {
		t.Error("an image in use, a new upload or an untracked file was deleted")
	}
}
