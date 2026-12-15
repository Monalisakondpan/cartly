package graph

import (
	"context"
	"strings"
	"testing"
)

// Searching by part of a name can use the trigram index instead of reading
// every product. Sequential scans are switched off for this one query so the
// planner shows whether the index is usable at all; on a tiny test table it
// would otherwise prefer a scan.
func TestProductSearch_CanUseTrigramIndex(t *testing.T) {
	r := setupTestResolver(t)
	ctx := context.Background()
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `EXPLAIN SELECT id FROM products
		WHERE archived_at IS NULL AND name ILIKE '%green tea%'`)
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for rows.Next() {
		var line string
		rows.Scan(&line)
		plan.WriteString(line + "\n")
	}
	if !strings.Contains(plan.String(), "products_name_trgm_idx") {
		t.Errorf("search does not use the trigram index:\n%s", plan.String())
	}
}
