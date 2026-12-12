// Command migrate manages the database schema.
//
//	go run ./cmd/migrate            apply pending migrations (same as "up")
//	go run ./cmd/migrate status     show which migrations have run
//	go run ./cmd/migrate baseline 4 mark 001-004 as applied without running
//	                                them (for a database set up by hand)
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"cartly/backend/internal/config"
	"cartly/backend/internal/db"
	"cartly/backend/internal/migrate"
	"cartly/backend/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	all, err := migrate.Load(migrations.Files)
	if err != nil {
		return err
	}
	pool := db.Connect(cfg)
	defer pool.Close()
	ctx := context.Background()

	cmd := "up"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "up":
		ran, err := migrate.Up(ctx, pool, all)
		for _, name := range ran {
			fmt.Println("applied", name)
		}
		if err == nil && len(ran) == 0 {
			fmt.Println("database is up to date")
		}
		return err
	case "status":
		list, err := migrate.List(ctx, pool, all)
		for _, s := range list {
			mark := "pending"
			if s.Applied {
				mark = "applied"
			}
			fmt.Printf("%-8s %s\n", mark, s.Name)
		}
		return err
	case "baseline":
		if len(args) != 2 {
			return fmt.Errorf("usage: migrate baseline <version>")
		}
		v, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("version must be a number: %w", err)
		}
		return migrate.Baseline(ctx, pool, all, v)
	default:
		return fmt.Errorf("unknown command %q (use up, status or baseline)", cmd)
	}
}
