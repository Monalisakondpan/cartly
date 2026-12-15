package graph

// Product categories of a store.
// The GraphQL resolvers in schema.resolvers.go call these.

import (
	"context"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

func (r *Resolver) createCategory(ctx context.Context, input model.NewCategory) (*model.Category, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}

	var storeOwner string
	err := r.DB.QueryRow(ctx, `SELECT user_id FROM stores WHERE id = $1`, input.StoreID).Scan(&storeOwner)
	if err != nil || storeOwner != user.UserID {
		return nil, apperr.New(apperr.Forbidden, "unauthorized: you do not own this store")
	}
	if err := validName("category name", &input.Name, 100); err != nil {
		return nil, err
	}
	if err := validSlug(input.Slug); err != nil {
		return nil, err
	}

	var category model.Category
	err = r.DB.QueryRow(ctx,
		`INSERT INTO categories (store_id, name, slug)
		 VALUES ($1, $2, $3)
		 RETURNING id, store_id, name, slug`,
		input.StoreID, input.Name, input.Slug,
	).Scan(&category.ID, &category.StoreID, &category.Name, &category.Slug)
	if err != nil {
		return nil, err
	}
	return &category, nil
}

func (r *Resolver) categories(ctx context.Context, storeID string) ([]*model.Category, error) {
	rows, err := r.DB.Query(ctx,
		`SELECT id, store_id, name, slug FROM categories WHERE store_id = $1`,
		storeID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []*model.Category
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.StoreID, &c.Name, &c.Slug); err != nil {
			return nil, err
		}
		categories = append(categories, &c)
	}
	return categories, nil
}
