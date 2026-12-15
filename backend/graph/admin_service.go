package graph

// Platform administration: overviews, store removal and account suspension.
// The GraphQL resolvers in schema.resolvers.go call these.

import (
	"context"

	zlog "github.com/rs/zerolog/log"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

func (r *Resolver) adminDeleteStore(ctx context.Context, storeID string) (bool, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "admin" {
		return false, apperr.New(apperr.Forbidden, "unauthorized: admin access required")
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var ownerID *string
	if err := tx.QueryRow(ctx, `SELECT user_id FROM stores WHERE id = $1 AND closed_at IS NULL`, storeID).Scan(&ownerID); err != nil {
		return false, apperr.New(apperr.NotFound, "store not found")
	}
	// The store is closed and its orders kept; only the seller's account
	// is deleted, and its sessions ended.
	cancelled, err := closeStore(ctx, tx, storeID)
	if err != nil {
		return false, err
	}
	if ownerID != nil {
		if err := auth.RevokeAllRefreshTokens(ctx, tx, *ownerID, "owner"); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, *ownerID); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	r.notifyOrderStatus(ctx, "cancelled", cancelled...)
	zlog.Info().Str("store_id", storeID).Str("admin_id", user.UserID).Int("orders_cancelled", len(cancelled)).
		Msg("store closed and seller account deleted by admin")
	return true, nil
}

func (r *Resolver) allStores(ctx context.Context, limit *int32, offset *int32) ([]*model.StoreWithOwner, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "admin" {
		return nil, apperr.New(apperr.Forbidden, "unauthorized: admin access required")
	}

	l, o, err := pageArgs(limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx,
		`SELECT s.id, s.name, s.slug, u.email,
		        COALESCE(u.first_name, '') || ' ' || COALESCE(u.last_name, ''),
		        (SELECT COUNT(*) FROM products WHERE store_id = s.id AND archived_at IS NULL),
		        (SELECT COUNT(*) FROM orders WHERE store_id = s.id)
		 FROM stores s
		 JOIN users u ON s.user_id = u.id
		 ORDER BY s.id
		 LIMIT $1 OFFSET $2`,
		l, o,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stores []*model.StoreWithOwner
	for rows.Next() {
		var s model.StoreWithOwner
		if err := rows.Scan(&s.ID, &s.Name, &s.Slug, &s.OwnerEmail, &s.OwnerName, &s.ProductCount, &s.OrderCount); err != nil {
			return nil, err
		}
		stores = append(stores, &s)
	}
	return stores, nil
}

func (r *Resolver) platformStats(ctx context.Context) (*model.PlatformStats, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "admin" {
		return nil, apperr.New(apperr.Forbidden, "unauthorized: admin access required")
	}

	// One round trip instead of four.
	var stats model.PlatformStats
	err := r.DB.QueryRow(ctx, `SELECT
		(SELECT COUNT(*) FROM stores WHERE closed_at IS NULL),
		(SELECT COUNT(*) FROM users WHERE role = 'owner'),
		(SELECT COUNT(*) FROM customers),
		(SELECT COUNT(*) FROM orders)`,
	).Scan(&stats.TotalStores, &stats.TotalOwners, &stats.TotalCustomers, &stats.TotalOrders)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

func (r *Resolver) allOwners(ctx context.Context, limit *int32, offset *int32) ([]*model.OwnerWithStats, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "admin" {
		return nil, apperr.New(apperr.Forbidden, "unauthorized: admin access required")
	}

	l, o, err := pageArgs(limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx,
		`SELECT id, email, first_name, last_name, country, suspended_at IS NOT NULL FROM users WHERE role = 'owner' ORDER BY id LIMIT $1 OFFSET $2`,
		l, o,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var owners []*model.OwnerWithStats
	for rows.Next() {
		var o model.OwnerWithStats
		if err := rows.Scan(&o.ID, &o.Email, &o.FirstName, &o.LastName, &o.Country, &o.Suspended); err != nil {
			return nil, err
		}
		owners = append(owners, &o)
	}
	return owners, nil
}

func (r *Resolver) allCustomers(ctx context.Context, limit *int32, offset *int32) ([]*model.CustomerWithStats, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "admin" {
		return nil, apperr.New(apperr.Forbidden, "unauthorized: admin access required")
	}

	l, o, err := pageArgs(limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx,
		`SELECT id, email, full_name, suspended_at IS NOT NULL FROM customers ORDER BY id LIMIT $1 OFFSET $2`,
		l, o,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var customers []*model.CustomerWithStats
	for rows.Next() {
		var c model.CustomerWithStats
		if err := rows.Scan(&c.ID, &c.Email, &c.FullName, &c.Suspended); err != nil {
			return nil, err
		}
		customers = append(customers, &c)
	}
	return customers, nil
}

func (r *Resolver) allOrders(ctx context.Context, limit *int32, offset *int32) ([]*model.OrderWithDetails, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "admin" {
		return nil, apperr.New(apperr.Forbidden, "unauthorized: admin access required")
	}

	l, o, err := pageArgs(limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx,
		`SELECT o.id, o.store_id, s.name, o.customer_id, c.email, o.status, o.total
		 FROM orders o
		 JOIN stores s ON o.store_id = s.id
		 JOIN customers c ON o.customer_id = c.id
		 ORDER BY o.id DESC
		 LIMIT $1 OFFSET $2`,
		l, o,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*model.OrderWithDetails
	for rows.Next() {
		var o model.OrderWithDetails
		if err := rows.Scan(&o.ID, &o.StoreID, &o.StoreName, &o.CustomerID, &o.CustomerEmail, &o.Status, &o.Total); err != nil {
			return nil, err
		}
		orders = append(orders, &o)
	}
	return orders, nil
}
