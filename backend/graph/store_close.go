package graph

import (
	"context"

	"github.com/jackc/pgx/v5"

	"cartly/backend/internal/apperr"
)

// closeStore closes a store inside tx. Nothing is deleted: orders are the
// customers' history and the shop's sales records, so they stay, while the
// store and its products disappear from the site.
//
//   - Orders that were not shipped yet are cancelled: the store can no
//     longer send them. Shipped and cancelled orders are kept as they are.
//   - Products are archived, so they can't be bought any more.
//   - The store is marked closed and detached from its seller, so every
//     "my store" query stops finding it and the seller can open a new one.
//
// It returns the IDs of the orders it cancelled, so their customers can be
// told once the transaction has committed.
func closeStore(ctx context.Context, tx pgx.Tx, storeID string) ([]string, error) {
	// Lock the store first so a concurrent order or second close waits.
	var closed bool
	err := tx.QueryRow(ctx, `SELECT closed_at IS NOT NULL FROM stores WHERE id = $1 FOR UPDATE`, storeID).Scan(&closed)
	if err == pgx.ErrNoRows {
		return nil, apperr.New(apperr.NotFound, "store not found")
	}
	if err != nil {
		return nil, err
	}
	if closed {
		return nil, apperr.New(apperr.NotFound, "store not found")
	}

	rows, err := tx.Query(ctx,
		`UPDATE orders SET status = 'cancelled'
		 WHERE store_id = $1 AND status IN ('pending', 'paid') RETURNING id::text`, storeID)
	if err != nil {
		return nil, err
	}
	cancelled, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE products SET archived_at = NOW() WHERE store_id = $1 AND archived_at IS NULL`, storeID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE stores SET closed_at = NOW(), user_id = NULL WHERE id = $1`, storeID); err != nil {
		return nil, err
	}
	return cancelled, nil
}
