package graph

// Orders: checkout, order lists and status changes.
// The GraphQL resolvers in schema.resolvers.go call these.

import (
	"context"
	"errors"
	"fmt"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/email"
	"cartly/backend/internal/money"
)

func (r *Resolver) createOrder(ctx context.Context, input model.NewOrder) (*model.Order, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "customer" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as a customer")
	}

	if err := r.requireVerifiedEmail(ctx, "customer", user.UserID); err != nil {
		return nil, err
	}

	hasKey := input.IdempotencyKey != nil && *input.IdempotencyKey != ""
	if hasKey {
		existing, err := findOrderByIdempotencyKey(ctx, r.DB, user.UserID, *input.IdempotencyKey)
		if err != nil || existing != nil {
			return existing, err
		}
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := validOrderItems(input.Items); err != nil {
		return nil, err
	}
	ship := input.Shipping
	if err := validShipping(ship); err != nil {
		return nil, err
	}
	var storeOpen bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM stores WHERE id = $1 AND closed_at IS NULL AND `+ownerNotSuspended+`)`,
		input.StoreID).Scan(&storeOpen); err != nil {
		return nil, err
	}
	if !storeOpen {
		return nil, apperr.New(apperr.NotFound, "this store is not taking orders")
	}

	type lineItem struct {
		productID string
		quantity  int32
		price     money.Cents
	}
	var lineItems []lineItem
	var total money.Cents

	// Lock rows in a fixed order (by product ID) so two orders for the same
	// products can never deadlock waiting on each other.
	for _, item := range sortedByProduct(input.Items) {
		// Check and decrement stock in one statement. The row lock makes
		// concurrent orders for the last item queue up: the first succeeds,
		// the next sees stock 0 and fails, so stock can never go negative.
		var priceText string
		err := tx.QueryRow(ctx,
			`UPDATE products SET stock_quantity = stock_quantity - $1
			 WHERE id = $2 AND store_id = $3 AND stock_quantity >= $1 AND archived_at IS NULL
			 RETURNING price::text`,
			item.Quantity, item.ProductID, input.StoreID,
		).Scan(&priceText)
		if errors.Is(err, pgx.ErrNoRows) {
			var stock int32
			err := tx.QueryRow(ctx,
				`SELECT stock_quantity FROM products WHERE id = $1 AND store_id = $2 AND archived_at IS NULL`,
				item.ProductID, input.StoreID,
			).Scan(&stock)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.New(apperr.NotFound, "product not found: %s", item.ProductID)
			}
			if err != nil {
				return nil, err
			}
			return nil, apperr.New(apperr.Conflict, "insufficient stock for product %s: requested %d, available %d", item.ProductID, item.Quantity, stock)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to update stock for product %s: %w", item.ProductID, err)
		}

		price, err := money.Parse(priceText)
		if err != nil {
			return nil, fmt.Errorf("product %s has an unreadable price %q: %w", item.ProductID, priceText, err)
		}
		line, err := price.Mul(int64(item.Quantity))
		if err == nil {
			total, err = total.Add(line)
		}
		if err != nil {
			return nil, apperr.New(apperr.BadInput, "order total is too large")
		}
		lineItems = append(lineItems, lineItem{productID: item.ProductID, quantity: item.Quantity, price: price})
	}

	if err := checkExpectedTotal(input.ExpectedTotal, total); err != nil {
		return nil, err // the deferred rollback puts the stock back
	}

	var order model.Order
	err = tx.QueryRow(ctx,
		`INSERT INTO orders (store_id, customer_id, status, total, idempotency_key,
		     ship_full_name, ship_phone, ship_line1, ship_line2, ship_city, ship_postal_code, ship_country)
		 VALUES ($1, $2, 'pending', $3, $4, $5, $6, $7, $8, $9, $10, $11)
		 RETURNING id, store_id, customer_id, status, total`,
		input.StoreID, user.UserID, total.String(), input.IdempotencyKey,
		ship.FullName, ship.Phone, ship.Line1, ship.Line2, ship.City, ship.PostalCode, ship.Country,
	).Scan(&order.ID, &order.StoreID, &order.CustomerID, &order.Status, &order.Total)
	if hasKey && isDuplicateIdempotencyKey(err) {
		// The same checkout was submitted twice at once and the other request
		// won. Undo this attempt (including its stock changes) and return the
		// order that was placed, if it is this customer's.
		tx.Rollback(ctx)
		existing, ferr := findOrderByIdempotencyKey(ctx, r.DB, user.UserID, *input.IdempotencyKey)
		if ferr != nil {
			return nil, ferr
		}
		if existing == nil {
			return nil, err // key belongs to someone else: CONFLICT via the presenter
		}
		return existing, nil
	}
	if err != nil {
		return nil, err
	}

	for _, li := range lineItems {
		var oi model.OrderItem
		err := tx.QueryRow(ctx,
			`INSERT INTO order_items (order_id, product_id, quantity, price_at_purchase)
			 VALUES ($1, $2, $3, $4)
			 RETURNING id, product_id, quantity, price_at_purchase`,
			order.ID, li.productID, li.quantity, li.price.String(),
		).Scan(&oi.ID, &oi.ProductID, &oi.Quantity, &oi.PriceAtPurchase)
		if err != nil {
			return nil, err
		}
		order.Items = append(order.Items, &oi)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	order.Shipping = &model.ShippingAddress{
		FullName: ship.FullName, Phone: ship.Phone, Line1: ship.Line1, Line2: ship.Line2,
		City: ship.City, PostalCode: ship.PostalCode, Country: ship.Country,
	}

	var customerEmail, customerName string
	if emailErr := r.DB.QueryRow(ctx, `SELECT email, full_name FROM customers WHERE id = $1`, user.UserID).Scan(&customerEmail, &customerName); emailErr == nil {
		order.CustomerEmail = &customerEmail
		r.Mailer.SendAsync(customerEmail, email.OrderConfirmation(customerName, order.ID, total.String()), "order_confirmation")
	}

	return &order, nil
}

func (r *Resolver) updateOrderStatus(ctx context.Context, orderID string, input model.UpdateOrderStatusInput) (*model.Order, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}
	return r.changeOrderStatus(ctx, orderActor{role: "owner", id: user.UserID}, orderID, input.Status)
}

func (r *Resolver) cancelMyOrder(ctx context.Context, orderID string) (*model.Order, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "customer" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as a customer")
	}
	return r.changeOrderStatus(ctx, orderActor{role: "customer", id: user.UserID}, orderID, "cancelled")
}

func (r *Resolver) customerOrders(ctx context.Context, limit *int32, offset *int32) ([]*model.Order, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "customer" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as a customer")
	}
	l, o, err := pageArgs(limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx,
		`SELECT o.id, o.store_id, s.name, o.created_at, o.customer_id, o.status, o.total
		 FROM orders o
		 JOIN stores s ON s.id = o.store_id
		 WHERE o.customer_id = $1
		 ORDER BY o.created_at DESC, o.id DESC
		 LIMIT $2 OFFSET $3`,
		user.UserID, l, o,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []*model.Order{}
	for rows.Next() {
		var ord model.Order
		var storeName string
		var created time.Time
		if err := rows.Scan(&ord.ID, &ord.StoreID, &storeName, &created, &ord.CustomerID, &ord.Status, &ord.Total); err != nil {
			return nil, err
		}
		createdAt := created.UTC().Format(time.RFC3339)
		ord.StoreName, ord.CreatedAt = &storeName, &createdAt
		orders = append(orders, &ord)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if err := loadOrderItems(ctx, r.DB, orders); err != nil {
		return nil, err
	}
	return orders, nil
}

func (r *Resolver) myOrders(ctx context.Context, limit *int32, offset *int32) ([]*model.Order, error) {
	user := auth.GetUserFromContext(ctx)
	if user == nil || user.Role != "owner" {
		return nil, apperr.New(apperr.Unauthenticated, "unauthorized: must be logged in as an owner")
	}

	l, o, err := pageArgs(limit, offset)
	if err != nil {
		return nil, err
	}
	rows, err := r.DB.Query(ctx,
		`SELECT o.id, o.store_id, o.customer_id, o.status, o.total
		 FROM orders o
		 JOIN stores s ON o.store_id = s.id
		 WHERE s.user_id = $1
		 ORDER BY o.id DESC
		 LIMIT $2 OFFSET $3`,
		user.UserID, l, o,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []*model.Order{}
	for rows.Next() {
		var o model.Order
		if err := rows.Scan(&o.ID, &o.StoreID, &o.CustomerID, &o.Status, &o.Total); err != nil {
			return nil, err
		}
		orders = append(orders, &o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if err := loadOrderItems(ctx, r.DB, orders); err != nil {
		return nil, err
	}
	return orders, nil
}
