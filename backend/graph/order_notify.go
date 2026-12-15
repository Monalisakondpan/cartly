package graph

import (
	"context"

	"cartly/backend/internal/email"
	"cartly/backend/internal/requestid"
)

// notifyOrderStatus emails each order's customer that it moved to status
// (paid, shipped, delivered or cancelled). Call it after the change has
// committed. A failed lookup is logged and skipped: the order change
// itself already succeeded.
func (r *Resolver) notifyOrderStatus(ctx context.Context, status string, orderIDs ...string) {
	if !r.Mailer.Enabled() || len(orderIDs) == 0 {
		return
	}
	rows, err := r.DB.Query(ctx,
		`SELECT o.id::text, c.email, c.full_name, s.name
		 FROM orders o JOIN customers c ON c.id = o.customer_id JOIN stores s ON s.id = o.store_id
		 WHERE o.id::text = ANY($1)`, orderIDs)
	if err != nil {
		requestid.Logger(ctx).Error().Err(err).Msg("order status email: lookup failed")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, to, name, store string
		if err := rows.Scan(&id, &to, &name, &store); err != nil {
			requestid.Logger(ctx).Error().Err(err).Msg("order status email: lookup failed")
			return
		}
		if msg, ok := email.OrderStatus(name, id, store, status); ok {
			r.Mailer.SendAsync(to, msg, "order_"+status)
		}
	}
}
