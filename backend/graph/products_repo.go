package graph

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/storage"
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

// checkCategory makes sure a category chosen for a product belongs to the
// product's own store. Without it a seller could file products under
// another store's category, breaking the separation between stores.
func (r *Resolver) checkCategory(ctx context.Context, categoryID *string, storeID string) error {
	if categoryID == nil || *categoryID == "" {
		return nil
	}
	var ok bool
	if err := r.DB.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM categories WHERE id = $1 AND store_id = $2)`, *categoryID, storeID,
	).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.New(apperr.BadInput, "that category does not exist in your store")
	}
	return nil
}

// ownedProductStore returns the store of a live product owned by ownerID.
func (r *Resolver) ownedProductStore(ctx context.Context, ownerID, productID string) (string, error) {
	var storeID string
	err := r.DB.QueryRow(ctx,
		`SELECT p.store_id FROM products p JOIN stores s ON s.id = p.store_id
		 WHERE p.id = $1 AND s.user_id = $2 AND p.archived_at IS NULL`, productID, ownerID,
	).Scan(&storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.New(apperr.NotFound, "product not found or unauthorized")
	}
	return storeID, err
}

// checkImageURL accepts no image, the product's current image, or an image
// uploaded to this server. Anything else, e.g. a link to another website,
// is refused (see storage.IsUploadedImageURL).
func (r *Resolver) checkImageURL(ctx context.Context, url *string, productID string) error {
	if url == nil || *url == "" {
		return nil
	}
	base := "http://localhost:8080"
	if r.Config != nil && r.Config.UploadBaseURL != "" {
		base = r.Config.UploadBaseURL
	}
	if storage.IsUploadedImageURL(base, *url) {
		return nil
	}
	if productID != "" {
		var current *string
		if err := r.DB.QueryRow(ctx, `SELECT image_url FROM products WHERE id = $1`, productID).Scan(&current); err == nil &&
			current != nil && *current == *url {
			return nil // unchanged, e.g. an image saved before this rule existed
		}
	}
	return apperr.New(apperr.BadInput, "product images must be uploaded with the image upload button")
}
