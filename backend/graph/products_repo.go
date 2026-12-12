package graph

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"cartly/backend/internal/apperr"
)

// removeProduct deletes a seller's product, or archives it when it has
// been ordered. Order items reference the product, so deleting it would
// either fail or wipe out order history; archiving hides it from the store,
// stops new orders and keeps past orders intact.
func (r *Resolver) removeProduct(ctx context.Context, ownerID, productID string) (bool, error) {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var ordered bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM order_items WHERE product_id = p.id)
		 FROM products p JOIN stores s ON s.id = p.store_id
		 WHERE p.id = $1 AND s.user_id = $2 AND p.archived_at IS NULL
		 FOR UPDATE OF p`, productID, ownerID,
	).Scan(&ordered)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, apperr.New(apperr.NotFound, "product not found or unauthorized")
	}
	if err != nil {
		return false, err
	}

	if ordered {
		if _, err := tx.Exec(ctx, `UPDATE products SET archived_at = NOW() WHERE id = $1`, productID); err != nil {
			return false, err
		}
		// Suggestions for a product that is gone from the store are moot.
		if _, err := tx.Exec(ctx, `DELETE FROM agent_proposals WHERE product_id = $1 AND status = 'PENDING'`, productID); err != nil {
			return false, err
		}
	} else if _, err := tx.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
