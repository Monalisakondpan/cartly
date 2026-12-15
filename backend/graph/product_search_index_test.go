package graph

import (
	"context"
	"strings"
	"testing"
)

// Searching by part of a name can use the trigram index instead of reading
// every product. The check runs on a temporary copy of the products table
// (same columns and indexes) filled with 5,000 rows, because on the nearly
// empty test table any index can stand in for a full read.
func TestProductSearch_CanUseTrigramIndex(t *testing.T) {
	r := setupTestResolver(t)
	ctx := context.Background()
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	for _, s := range []string{
		`CREATE TEMP TABLE products_search_check (LIKE products INCLUDING DEFAULTS INCLUDING INDEXES) ON COMMIT DROP`,
		`INSERT INTO products_search_check (store_id, name, slug, price)
		 SELECT 1, 'Product ' || md5(g::text), 'p-' || g, 10 FROM generate_series(1, 5000) g`,
		`ANALYZE products_search_check`,
		// Rules out reading the whole table, so the plan shows whether the
		// trigram index can serve the search at all.
		`SET LOCAL enable_seqscan = off`,
	} {
		if _, err := tx.Exec(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := tx.Query(ctx, `EXPLAIN SELECT id FROM products_search_check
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
	// Only a trigram index can serve ILIKE '%...%' as an index condition.
	if !strings.Contains(plan.String(), "Index Cond: ((name)::text ~~* '%green tea%'::text)") {
		t.Errorf("search does not use the trigram index:\n%s", plan.String())
	}
}
