package graph

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

// Order statuses and the moves a seller may make between them. Anything
// else is refused: a status can't be made up, and an order can't go
// backwards (shipped -> pending) or come back from cancelled or delivered.
var orderTransitions = map[string][]string{
	"pending":   {"paid", "cancelled"},
	"paid":      {"shipped", "cancelled"},
	"shipped":   {"delivered"},
	"delivered": {},
	"cancelled": {},
}

// customerTransitions are the only moves a buyer may make: cancelling an
// order the seller hasn't started on. Once it is paid, the seller decides.
var customerTransitions = map[string][]string{
	"pending": {"cancelled"},
}

// orderActor is who changes an order's status: the seller of its store or
// the customer who placed it.
type orderActor struct {
	role string // "owner" or "customer"
	id   string
}

// NextStatuses lists where an order in status s may go next.
func NextStatuses(s string) []string { return orderTransitions[s] }

func canMove(rules map[string][]string, from, to string) bool {
	for _, next := range rules[from] {
		if next == to {
			return true
		}
	}
	return false
}

// changeOrderStatus moves an order to a new status: a seller's order of
// their store, or a customer's own order. Cancelling puts the ordered
// quantities back in stock, in the same transaction, so stock is never lost.
func (r *Resolver) changeOrderStatus(ctx context.Context, who orderActor, orderID, to string) (*model.Order, error) {
	if _, known := orderTransitions[to]; !known {
		return nil, apperr.New(apperr.BadInput, "status must be one of pending, paid, shipped, delivered or cancelled")
	}
	rules, lockQuery := orderTransitions,
		`SELECT o.status FROM orders o JOIN stores s ON s.id = o.store_id
		 WHERE o.id = $1 AND s.user_id = $2 FOR UPDATE OF o`
	if who.role == "customer" {
		rules, lockQuery = customerTransitions,
			`SELECT status FROM orders WHERE id = $1 AND customer_id = $2 FOR UPDATE`
	}

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Lock the order so two status changes can't interleave (e.g. two
	// cancels restocking twice).
	var from string
	err = tx.QueryRow(ctx, lockQuery, orderID, who.id).Scan(&from)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.New(apperr.NotFound, "order not found or unauthorized")
	}
	if err != nil {
		return nil, err
	}

	if from != to {
		if !canMove(rules, from, to) {
			if who.role == "customer" {
				return nil, apperr.New(apperr.Conflict, "an order that is %s can no longer be cancelled; contact the store", from)
			}
			return nil, apperr.New(apperr.Conflict, "an order that is %s can't be changed to %s", from, to)
		}
		if to == "cancelled" {
			// Sum per product: one order can list the same product twice.
			if _, err := tx.Exec(ctx,
				`UPDATE products p SET stock_quantity = p.stock_quantity + x.qty
				 FROM (SELECT product_id, SUM(quantity) AS qty FROM order_items
				       WHERE order_id = $1 GROUP BY product_id) x
				 WHERE p.id = x.product_id`, orderID); err != nil {
				return nil, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE orders SET status = $1 WHERE id = $2`, to, orderID); err != nil {
			return nil, err
		}
	}

	var o model.Order
	if err := tx.QueryRow(ctx, `SELECT id, store_id, customer_id, status, total FROM orders WHERE id = $1`, orderID).
		Scan(&o.ID, &o.StoreID, &o.CustomerID, &o.Status, &o.Total); err != nil {
		return nil, err
	}
	if err := loadOrderItems(ctx, tx, []*model.Order{&o}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	if from != to {
		r.notifyOrderStatus(ctx, to, orderID)
	}
	return &o, nil
}
