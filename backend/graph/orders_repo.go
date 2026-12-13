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

	// One row per item, plus the order's delivery details and the buyer's
	// email. An order with no items still yields one row (item columns NULL).
	rows, err := q.Query(ctx,
		`SELECT o.id::text, c.email, o.ship_full_name, o.ship_phone, o.ship_line1, o.ship_line2,
		        o.ship_city, o.ship_postal_code, o.ship_country,
		        oi.id, oi.product_id, p.name, oi.quantity, oi.price_at_purchase
		 FROM orders o
		 LEFT JOIN customers c ON c.id = o.customer_id
		 LEFT JOIN order_items oi ON oi.order_id = o.id
		 LEFT JOIN products p ON p.id = oi.product_id
		 WHERE o.id = ANY($1) ORDER BY o.id, oi.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var orderID string
		var email, name, phone, line1, line2, city, postal, country *string
		var itemID, productID, productName *string
		var price *float64
		var quantity *int32
		if err := rows.Scan(&orderID, &email, &name, &phone, &line1, &line2, &city, &postal, &country,
			&itemID, &productID, &productName, &quantity, &price); err != nil {
			return err
		}
		o := byID[orderID]
		if o == nil {
			continue
		}
		o.CustomerEmail = email
		// Orders placed before delivery addresses existed have none.
		if name != nil && phone != nil && line1 != nil && city != nil && postal != nil && country != nil {
			o.Shipping = &model.ShippingAddress{
				FullName: *name, Phone: *phone, Line1: *line1, Line2: line2,
				City: *city, PostalCode: *postal, Country: *country,
			}
		}
		if itemID != nil && quantity != nil && price != nil {
			oi := &model.OrderItem{ID: *itemID, ProductName: productName, Quantity: *quantity, PriceAtPurchase: *price}
			if productID != nil {
				oi.ProductID = *productID
			}
			o.Items = append(o.Items, oi)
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
