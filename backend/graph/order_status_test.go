package graph

import (
	"strings"
	"sync"
	"testing"

	"cartly/backend/graph/model"
)

func (f *orderFixture) setStatus(id, status string) (*model.Order, error) {
	return (&mutationResolver{f.r}).UpdateOrderStatus(contextAsOwner(f.ownerID), id, model.UpdateOrderStatusInput{Status: status})
}

func TestOrderStatus_OnlyKnownStatusesAndForwardMoves(t *testing.T) {
	f := newOrderFixture(t, "status")
	p := f.product(t, "status-item", "5.00", 10)
	o, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.setStatus(o.ID, "hacked"); err == nil {
		t.Error("made-up status accepted")
	}
	if _, err := f.setStatus(o.ID, "shipped"); err == nil {
		t.Error("pending -> shipped skips payment and must be refused")
	}
	for _, s := range []string{"paid", "shipped"} {
		if _, err := f.setStatus(o.ID, s); err != nil {
			t.Fatalf("-> %s: %v", s, err)
		}
	}
	for _, back := range []string{"pending", "paid", "cancelled"} {
		if _, err := f.setStatus(o.ID, back); err == nil || !strings.Contains(err.Error(), "can't be changed") {
			t.Errorf("shipped -> %s must be refused, got %v", back, err)
		}
	}
	if got, err := f.setStatus(o.ID, "delivered"); err != nil || got.Status != "delivered" {
		t.Fatalf("shipped -> delivered: %v", err)
	}
	for _, s := range []string{"shipped", "cancelled"} {
		if _, err := f.setStatus(o.ID, s); err == nil {
			t.Errorf("delivered -> %s must be refused", s)
		}
	}
}

func TestOrderStatus_CancelRestocksOnce(t *testing.T) {
	f := newOrderFixture(t, "cancel")
	a := f.product(t, "cancel-a", "5.00", 10)
	b := f.product(t, "cancel-b", "1.00", 10)
	o, err := f.order(&model.OrderItemInput{ProductID: a, Quantity: 3}, &model.OrderItemInput{ProductID: a, Quantity: 2}, &model.OrderItemInput{ProductID: b, Quantity: 4})
	if err != nil {
		t.Fatal(err)
	}
	if f.stock(t, a) != 5 || f.stock(t, b) != 6 {
		t.Fatalf("setup stock a=%d b=%d", f.stock(t, a), f.stock(t, b))
	}

	// Two cancels racing: stock must come back exactly once.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); f.setStatus(o.ID, "cancelled") }()
	}
	wg.Wait()
	if f.stock(t, a) != 10 || f.stock(t, b) != 10 {
		t.Errorf("after cancel a=%d b=%d, want 10 and 10", f.stock(t, a), f.stock(t, b))
	}
	if _, err := f.setStatus(o.ID, "paid"); err == nil {
		t.Error("a cancelled order must not be reopened")
	}
}

func TestOrderStatus_OtherSellerCannotChange(t *testing.T) {
	f := newOrderFixture(t, "status-own")
	other := newOrderFixture(t, "status-other")
	p := f.product(t, "own-item", "5.00", 10)
	o, _ := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1})
	_, err := (&mutationResolver{other.r}).UpdateOrderStatus(contextAsOwner(other.ownerID), o.ID, model.UpdateOrderStatusInput{Status: "cancelled"})
	if err == nil || f.stock(t, p) != 9 {
		t.Errorf("another seller changed the order: %v, stock %d", err, f.stock(t, p))
	}
}

func (f *orderFixture) cancelAsCustomer(customerID, orderID string) (*model.Order, error) {
	return (&mutationResolver{f.r}).CancelMyOrder(contextAsCustomer(customerID), orderID)
}

func TestCancelMyOrder_PendingOrderIsCancelledAndRestocked(t *testing.T) {
	f := newOrderFixture(t, "self_cancel")
	p := f.product(t, "self-cancel", "5.00", 10)
	o, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 4})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.cancelAsCustomer(f.customerID, o.ID)
	if err != nil || got.Status != "cancelled" {
		t.Fatalf("cancel own pending order: %v", err)
	}
	if f.stock(t, p) != 10 {
		t.Errorf("stock %d after cancel, want 10", f.stock(t, p))
	}
}

func TestCancelMyOrder_OnlyWhilePendingAndOnlyOwnOrders(t *testing.T) {
	f := newOrderFixture(t, "self_cancel_rules")
	p := f.product(t, "self-cancel-rules", "5.00", 10)
	o, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 2})
	if err != nil {
		t.Fatal(err)
	}

	// Another customer can't cancel it, and can't learn it exists.
	other := newOrderFixture(t, "self_cancel_other")
	if _, err := f.cancelAsCustomer(other.customerID, o.ID); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("another customer's cancel: want not found, got %v", err)
	}
	// A seller token can't use the customer mutation.
	if _, err := (&mutationResolver{f.r}).CancelMyOrder(contextAsOwner(f.ownerID), o.ID); err == nil {
		t.Error("seller must not use cancelMyOrder")
	}

	if _, err := f.setStatus(o.ID, "paid"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.cancelAsCustomer(f.customerID, o.ID); err == nil || !strings.Contains(err.Error(), "can no longer be cancelled") {
		t.Errorf("paid order: want refusal, got %v", err)
	}
	if f.stock(t, p) != 8 {
		t.Errorf("refused cancels changed stock to %d", f.stock(t, p))
	}
}
