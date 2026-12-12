// Package migrate applies the numbered SQL files in migrations/ in order and
// records each one in schema_migrations, so every database (laptop, CI,
// production) can tell exactly which migrations it has.
//
// Each migration runs in its own transaction: it applies completely or not
// at all. A Postgres advisory lock makes sure two server instances starting
// together cannot run the same migration twice.
package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lockID is an arbitrary constant naming Cartly's migration lock.
const lockID = 727_001

// Migration is one SQL file such as 005_money_and_stock_checks.sql.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// Load reads and orders the migrations, rejecting duplicate numbers.
func Load(files fs.FS) ([]Migration, error) {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}
	var out []Migration
	seen := map[int]string{}
	for _, name := range names {
		num, _, ok := strings.Cut(name, "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || v <= 0 {
			return nil, fmt.Errorf("migration %q must start with a number, e.g. 007_name.sql", name)
		}
		if other, dup := seen[v]; dup {
			return nil, fmt.Errorf("migrations %q and %q share number %d", other, name, v)
		}
		seen[v] = name
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		out = append(out, Migration{Version: v, Name: name, SQL: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// Status is one migration and whether it has run.
type Status struct {
	Migration
	Applied bool
}

func ensureTable(ctx context.Context, conn *pgxpool.Conn) error {
	_, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`)
	return err
}

func applied(ctx context.Context, conn *pgxpool.Conn) (map[int]bool, error) {
	rows, err := conn.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int])
	m := map[int]bool{}
	for _, v := range versions {
		m[v] = true
	}
	return m, err
}

// withLock runs fn holding the migration lock on one connection.
func withLock(ctx context.Context, pool *pgxpool.Pool, fn func(*pgxpool.Conn) error) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockID); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockID)
	if err := ensureTable(ctx, conn); err != nil {
		return err
	}
	return fn(conn)
}

// Up applies every migration that has not run yet and returns their names.
func Up(ctx context.Context, pool *pgxpool.Pool, migrations []Migration) ([]string, error) {
	var ran []string
	err := withLock(ctx, pool, func(conn *pgxpool.Conn) error {
		done, err := applied(ctx, conn)
		if err != nil {
			return err
		}
		for _, m := range migrations {
			if done[m.Version] {
				continue
			}
			tx, err := conn.Begin(ctx)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, m.SQL); err != nil {
				tx.Rollback(ctx)
				return fmt.Errorf("migration %s failed (nothing from it was applied): %w", m.Name, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`, m.Version, m.Name); err != nil {
				tx.Rollback(ctx)
				return err
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}
			ran = append(ran, m.Name)
		}
		return nil
	})
	return ran, err
}

// Baseline records migrations up to and including version as applied
// without running them, for a database that was set up by hand before this
// tool existed.
func Baseline(ctx context.Context, pool *pgxpool.Pool, migrations []Migration, version int) error {
	return withLock(ctx, pool, func(conn *pgxpool.Conn) error {
		for _, m := range migrations {
			if m.Version > version {
				break
			}
			if _, err := conn.Exec(ctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2)
				ON CONFLICT (version) DO NOTHING`, m.Version, m.Name); err != nil {
				return err
			}
		}
		return nil
	})
}

// List reports which migrations have run.
func List(ctx context.Context, pool *pgxpool.Pool, migrations []Migration) ([]Status, error) {
	var out []Status
	err := withLock(ctx, pool, func(conn *pgxpool.Conn) error {
		done, err := applied(ctx, conn)
		for _, m := range migrations {
			out = append(out, Status{Migration: m, Applied: done[m.Version]})
		}
		return err
	})
	return out, err
}
