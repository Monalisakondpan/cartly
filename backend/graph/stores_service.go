package graph

// Stores: opening, editing, closing and looking them up.
// The GraphQL resolvers in schema.resolvers.go call these.

import (
	"context"

	zlog "github.com/rs/zerolog/log"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

func (r *Resolver) createStore(ctx context.Context, input model.NewStore) (*model.Store, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}
	if err := validName("store name", &input.Name, 255); err != nil {
		return nil, err
	}
	if input.Description != nil && len(*input.Description) > 1000 {
		return nil, apperr.New(apperr.BadInput, "description must be 1000 characters or fewer")
	}
	if err := validSlug(input.Slug); err != nil {
		return nil, err
	}
	if err := r.requireVerifiedEmail(ctx, "owner", user.UserID); err != nil {
		return nil, err
	}

	var store model.Store
	err := r.DB.QueryRow(ctx,
		`INSERT INTO stores (user_id, name, slug, description)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, user_id, name, slug, description`,
		user.UserID, input.Name, input.Slug, input.Description,
	).Scan(&store.ID, &store.UserID, &store.Name, &store.Slug, &store.Description)
	if err != nil {
		return nil, err
	}
	return &store, nil
}

func (r *Resolver) updateStore(ctx context.Context, input model.UpdateStoreInput) (*model.Store, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}
	if input.Name != nil {
		if err := validName("store name", input.Name, 255); err != nil {
			return nil, err
		}
	}
	if input.Description != nil && len(*input.Description) > 1000 {
		return nil, apperr.New(apperr.BadInput, "description must be 1000 characters or fewer")
	}
	if input.Slug != nil {
		if err := validSlug(*input.Slug); err != nil {
			return nil, err
		}
	}

	var store model.Store
	err := r.DB.QueryRow(ctx,
		`UPDATE stores
		 SET name = COALESCE($1, name),
		     slug = COALESCE($2, slug),
		     description = COALESCE($3, description)
		 WHERE user_id = $4
		 RETURNING id, user_id, name, slug, description`,
		input.Name, input.Slug, input.Description, user.UserID,
	).Scan(&store.ID, &store.UserID, &store.Name, &store.Slug, &store.Description)
	if err != nil {
		return nil, apperr.New(apperr.NotFound, "store not found or update failed")
	}
	return &store, nil
}

func (r *Resolver) deleteStore(ctx context.Context) (bool, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return false, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var storeID string
	if err := tx.QueryRow(ctx, `SELECT id FROM stores WHERE user_id = $1`, user.UserID).Scan(&storeID); err != nil {
		return false, apperr.New(apperr.NotFound, "store not found")
	}
	// Closed, not deleted: the orders stay for the customers and the records.
	cancelled, err := closeStore(ctx, tx, storeID)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	r.notifyOrderStatus(ctx, "cancelled", cancelled...)
	zlog.Info().Str("store_id", storeID).Int("orders_cancelled", len(cancelled)).Msg("store closed by its seller")
	return true, nil
}

func (r *Resolver) myStore(ctx context.Context) (*model.Store, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in")
	}
	// Customer and owner IDs come from different tables, so a customer's ID can
	// equal some seller's ID. Only owners have a store.
	if user.Role != "owner" {
		return nil, nil
	}

	var store model.Store
	err := r.DB.QueryRow(ctx,
		`SELECT id, user_id, name, slug, description FROM stores WHERE user_id = $1`,
		user.UserID,
	).Scan(&store.ID, &store.UserID, &store.Name, &store.Slug, &store.Description)
	if err != nil {
		return nil, nil
	}
	return &store, nil
}

func (r *Resolver) storeBySlug(ctx context.Context, slug string) (*model.Store, error) {
	var store model.Store
	err := r.DB.QueryRow(ctx,
		`SELECT id, user_id, name, slug, description FROM stores WHERE slug = $1 AND closed_at IS NULL AND `+ownerNotSuspended,
		slug,
	).Scan(&store.ID, &store.UserID, &store.Name, &store.Slug, &store.Description)
	if err != nil {
		return nil, nil
	}
	return &store, nil
}

func (r *Resolver) stores(ctx context.Context, limit *int32, offset *int32) ([]*model.Store, error) {
	l, o, err := pageArgs(limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx,
		`SELECT id, user_id, name, slug, description FROM stores WHERE closed_at IS NULL AND `+ownerNotSuspended+` ORDER BY id LIMIT $1 OFFSET $2`,
		l, o,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stores []*model.Store
	for rows.Next() {
		var s model.Store
		if err := rows.Scan(&s.ID, &s.UserID, &s.Name, &s.Slug, &s.Description); err != nil {
			return nil, err
		}
		stores = append(stores, &s)
	}
	return stores, nil
}
