package graph

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"cartly/backend/graph/model"
)

// querier is satisfied by both the pool and a transaction, so these
// data-access functions work inside or outside a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// loadOrderItems fetches the items of many orders in ONE query and attaches
// them. Loading them order by order (the N+1 pattern) cost one database
// round trip per order: 101 queries for 100 orders.
func loadOrderItems(ctx context.Context, q querier, orders []*model.Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(orders))
	byID := make(map[string]*model.Order, len(orders))
	for _, o := range orders {
		id, err := strconv.ParseInt(o.ID, 10, 64)
		if err != nil {
			return err
		}
		ids = append(ids, id)
		byID[o.ID] = o
		o.Items = []*model.OrderItem{}
	}

	rows, err := q.Query(ctx,
		`SELECT oi.order_id, oi.id, oi.product_id, p.name, oi.quantity, oi.price_at_purchase
		 FROM order_items oi
		 LEFT JOIN products p ON p.id = oi.product_id
		 WHERE oi.order_id = ANY($1) ORDER BY oi.order_id, oi.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var orderID string
		var oi model.OrderItem
		if err := rows.Scan(&orderID, &oi.ID, &oi.ProductID, &oi.ProductName, &oi.Quantity, &oi.PriceAtPurchase); err != nil {
			return err
		}
		if o := byID[orderID]; o != nil {
			o.Items = append(o.Items, &oi)
		}
	}
	return rows.Err()
}

// findOrderByIdempotencyKey returns this customer's earlier order placed
// with the same key, or nil. It is scoped to the customer: before, any
// customer who sent another customer's key got that customer's order back.
func findOrderByIdempotencyKey(ctx context.Context, q querier, customerID, key string) (*model.Order, error) {
	var o model.Order
	err := q.QueryRow(ctx,
		`SELECT id, store_id, customer_id, status, total FROM orders
		 WHERE idempotency_key = $1 AND customer_id = $2`, key, customerID,
	).Scan(&o.ID, &o.StoreID, &o.CustomerID, &o.Status, &o.Total)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := loadOrderItems(ctx, q, []*model.Order{&o}); err != nil {
		return nil, err
	}
	return &o, nil
}

// isDuplicateIdempotencyKey reports whether err is the unique violation
// raised when the same order is submitted twice at the same moment.
func isDuplicateIdempotencyKey(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "orders_idempotency_key_key"
}
