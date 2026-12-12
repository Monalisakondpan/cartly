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
