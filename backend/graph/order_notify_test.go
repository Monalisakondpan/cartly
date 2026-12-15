package graph

import (
	"context"
	"strings"
	"testing"
	"time"

	"cartly/backend/graph/model"
)

func TestOrderStatus_EmailsTheCustomer(t *testing.T) {
	f := newOrderFixture(t, "statusmail")
	box := withMailbox(f.r)
	// With email switched on, only a confirmed customer may order.
	f.r.DB.Exec(context.Background(), `UPDATE customers SET email_verified_at = NOW() WHERE id = $1`, f.customerID)
	mug := f.product(t, "sm-mug", "5.00", 9)
	o, err := f.order(&model.OrderItemInput{ProductID: mug, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"paid", "shipped"} {
		if _, err := f.setStatus(o.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	const to = "statusmail_customer@example.com"
	var subjects []string
	for i := 0; i < 100 && len(subjects) < 3; i++ { // order confirmation + 2 status emails
		box.mu.Lock()
		subjects = subjects[:0]
		for _, m := range box.sent[to] {
			subjects = append(subjects, m.Subject)
		}
		box.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	got := strings.Join(subjects, " | ")
	if !strings.Contains(got, "is confirmed") || !strings.Contains(got, "is on its way") {
		t.Fatalf("customer must get an email for each status change, got %q", got)
	}
}
