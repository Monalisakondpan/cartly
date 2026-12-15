package graph

import (
	"context"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/money"
	"cartly/backend/internal/shipping"
)

// cartProducts returns the current price, stock and name of the products in
// a cart, so checkout shows what the customer will really pay. Products that
// were deleted, or a store that closed or is suspended, give no rows.
func (r *Resolver) cartProducts(ctx context.Context, storeSlug string, ids []string) ([]*model.Product, error) {
	if len(ids) > MaxOrderLines {
		return nil, apperr.New(apperr.BadInput, "a cart can have at most %d products", MaxOrderLines)
	}
	out := []*model.Product{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.DB.Query(ctx,
		`SELECT p.id, p.store_id, p.category_id, p.name, p.slug, p.description, p.price, p.stock_quantity, p.image_url, p.weight_grams
		 FROM products p JOIN stores ON stores.id = p.store_id
		 WHERE stores.slug = $1 AND p.id::text = ANY($2) AND p.archived_at IS NULL
		   AND stores.closed_at IS NULL AND `+ownerNotSuspended+`
		 ORDER BY p.id`, storeSlug, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.StoreID, &p.CategoryID, &p.Name, &p.Slug, &p.Description,
			&p.Price, &p.StockQuantity, &p.ImageURL, &p.WeightGrams); err != nil {
			return nil, err
		}
		suggested := shipping.SuggestPackage(p.WeightGrams)
		p.SuggestedPackage = &suggested
		out = append(out, &p)
	}
	return out, rows.Err()
}

// checkExpectedTotal refuses an order whose real total differs from the one
// the customer was shown, so a price change is never charged silently.
func checkExpectedTotal(expected *float64, total money.Cents) error {
	if expected == nil {
		return nil
	}
	shown, err := money.FromFloat(*expected)
	if err != nil {
		return apperr.New(apperr.BadInput, "expectedTotal is not a valid amount")
	}
	if shown != total {
		return apperr.New(apperr.Conflict,
			"prices changed since you added these items: the total is now %s instead of %s; review your cart and place the order again",
			total.String(), shown.String())
	}
	return nil
}
