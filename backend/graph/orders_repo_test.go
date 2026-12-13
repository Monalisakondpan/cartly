package graph

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

// countingQuerier counts database round trips.
type countingQuerier struct {
	querier
	n int
}

func (c *countingQuerier) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.n++
	return c.querier.Query(ctx, sql, args...)
}

func TestLoadOrderItems_OneQueryForManyOrders(t *testing.T) {
	f := newOrderFixture(t, "nplus1")
	p := f.product(t, "np-item", "2.50", 100)
	q := f.product(t, "np-item2", "1.00", 100)
	for i := 0; i < 6; i++ {
		if _, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1}, &model.OrderItemInput{ProductID: q, Quantity: 2}); err != nil {
			t.Fatal(err)
		}
	}

	orders, err := (&queryResolver{f.r}).MyOrders(contextAsOwner(f.ownerID), nil, nil)
	if err != nil || len(orders) != 6 {
		t.Fatalf("MyOrders: %d orders, %v", len(orders), err)
	}
	for _, o := range orders {
		if len(o.Items) != 2 {
			t.Errorf("order %s has %d items, want 2", o.ID, len(o.Items))
		}
		o.Items = nil
	}

	counter := &countingQuerier{querier: f.r.DB}
	if err := loadOrderItems(context.Background(), counter, orders); err != nil {
		t.Fatal(err)
	}
	if counter.n != 1 {
		t.Errorf("loading items for %d orders took %d queries, want 1", len(orders), counter.n)
	}
}

func TestCreateOrder_IdempotencyKeyIsPerCustomer(t *testing.T) {
	a := newOrderFixture(t, "idem-a")
	b := newOrderFixture(t, "idem-b")
	p := a.product(t, "idem-item", "9.99", 10)
	key := "checkout-key-shared"

	// Place A's order with the key.
	keyed, err := (&mutationResolver{a.r}).CreateOrder(contextAsCustomer(a.customerID),
		model.NewOrder{StoreID: a.storeID, IdempotencyKey: &key, Shipping: testAddress(), Items: []*model.OrderItemInput{{ProductID: p, Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}

	// Customer B sends the same key: must NOT receive A's order.
	got, err := (&mutationResolver{b.r}).CreateOrder(contextAsCustomer(b.customerID),
		model.NewOrder{StoreID: a.storeID, IdempotencyKey: &key, Shipping: testAddress(), Items: []*model.OrderItemInput{{ProductID: p, Quantity: 1}}})
	if got != nil && got.ID == keyed.ID {
		t.Fatalf("customer B received customer A's order %s", keyed.ID)
	}
	if ae, ok := classify(err); err == nil || !ok || ae.Code != apperr.Conflict {
		t.Errorf("want a CONFLICT error for a key used by someone else, got %v", err)
	}
}

func TestCreateOrder_SimultaneousDoubleSubmitPlacesOneOrder(t *testing.T) {
	f := newOrderFixture(t, "double")
	p := f.product(t, "double-item", "5.00", 10)
	key := "double-click-key"

	const clicks = 5
	ids := make(chan string, clicks)
	errs := make(chan error, clicks)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < clicks; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			o, err := (&mutationResolver{f.r}).CreateOrder(contextAsCustomer(f.customerID),
				model.NewOrder{StoreID: f.storeID, IdempotencyKey: &key, Shipping: testAddress(), Items: []*model.OrderItemInput{{ProductID: p, Quantity: 2}}})
			if err != nil {
				errs <- err
				return
			}
			ids <- o.ID
		}()
	}
	close(start)
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Errorf("a duplicate submit failed instead of returning the order: %v", err)
	}
	seen := map[string]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 1 || f.stock(t, p) != 8 {
		t.Errorf("%d distinct orders, stock %d; want 1 order and stock 8", len(seen), f.stock(t, p))
	}
}
