package migrate

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"cartly/backend/internal/config"
	"cartly/backend/internal/db"
	"cartly/backend/migrations"
)

// isolatedPool connects with its own empty schema first on the search
// path, so these tests build a whole database without touching the shared
// test tables.
func isolatedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("SKIP_DB_TESTS") == "true" {
		t.Skip("skipping DB test")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("migtest_%d", time.Now().UnixNano())
	admin, err := pgxpool.New(context.Background(), db.ConnString(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(context.Background(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	pc, _ := pgxpool.ParseConfig(db.ConnString(cfg))
	pc.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	return pool
}

func TestUp_BuildsFreshDatabaseThenIsIdempotent(t *testing.T) {
	pool := isolatedPool(t)
	all, err := Load(migrations.Files)
	if err != nil || len(all) == 0 {
		t.Fatalf("load: %v", err)
	}
	ran, err := Up(context.Background(), pool, all)
	if err != nil || len(ran) != len(all) {
		t.Fatalf("first run applied %d/%d: %v", len(ran), len(all), err)
	}
	ran, err = Up(context.Background(), pool, all)
	if err != nil || len(ran) != 0 {
		t.Fatalf("second run should apply nothing, applied %v: %v", ran, err)
	}
	list, _ := List(context.Background(), pool, all)
	for _, s := range list {
		if !s.Applied {
			t.Errorf("%s not recorded", s.Name)
		}
	}
}

func TestUp_FailedMigrationLeavesNothingBehind(t *testing.T) {
	pool := isolatedPool(t)
	files := fstest.MapFS{
		"001_ok.sql":     {Data: []byte("CREATE TABLE first_t (x INT);")},
		"002_broken.sql": {Data: []byte("CREATE TABLE half_t (x INT); SELECT * FROM missing_table;")},
	}
	all, _ := Load(files)
	ran, err := Up(context.Background(), pool, all)
	if err == nil || !strings.Contains(err.Error(), "002_broken.sql") || len(ran) != 1 {
		t.Fatalf("want failure naming 002 after applying 001, got %v %v", ran, err)
	}
	var exists bool
	pool.QueryRow(context.Background(), `SELECT to_regclass('half_t') IS NOT NULL`).Scan(&exists)
	if exists {
		t.Error("half of the failed migration was applied")
	}
	list, _ := List(context.Background(), pool, all)
	if !list[0].Applied || list[1].Applied {
		t.Errorf("status wrong: %+v", list)
	}
}

func TestUp_ConcurrentRunnersApplyEachMigrationOnce(t *testing.T) {
	pool := isolatedPool(t)
	files := fstest.MapFS{
		"001_t.sql": {Data: []byte("CREATE TABLE once_t (x INT);")}, // fails if run twice
		"002_t.sql": {Data: []byte("INSERT INTO once_t VALUES (1);")},
	}
	all, _ := Load(files)
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := Up(context.Background(), pool, all)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent run failed: %v", err)
		}
	}
	var n int
	pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM once_t`).Scan(&n)
	if n != 1 {
		t.Errorf("002 ran %d times", n)
	}
}

func TestBaseline_SkipsHandAppliedMigrations(t *testing.T) {
	pool := isolatedPool(t)
	files := fstest.MapFS{
		"001_t.sql": {Data: []byte("CREATE TABLE base_t (x INT);")},
		"002_t.sql": {Data: []byte("CREATE TABLE new_t (x INT);")},
	}
	all, _ := Load(files)
	// The database already has 001's table, created by hand.
	pool.Exec(context.Background(), "CREATE TABLE base_t (x INT)")
	if err := Baseline(context.Background(), pool, all, 1); err != nil {
		t.Fatal(err)
	}
	ran, err := Up(context.Background(), pool, all)
	if err != nil || len(ran) != 1 || ran[0] != "002_t.sql" {
		t.Fatalf("after baseline only 002 should run: %v %v", ran, err)
	}
}

func TestLoad_RejectsBadNames(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"no number": {"init.sql": {}},
		"duplicate": {"001_a.sql": {}, "001_b.sql": {}},
	} {
		if _, err := Load(files); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
