package graph

import (
	"context"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/auth"
)

func contextAsAdmin() context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.UserContext{UserID: "1", Role: "admin"})
}

// placeOrder creates an order with one item and sets its status directly.
func (f *orderFixture) placeOrder(t *testing.T, productID, status string) string {
	t.Helper()
	o, err := f.order(&model.OrderItemInput{ProductID: productID, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.DB.Exec(context.Background(), `UPDATE orders SET status = $1 WHERE id = $2`, status, o.ID); err != nil {
		t.Fatal(err)
	}
	return o.ID
}

func (f *orderFixture) orderStatus(t *testing.T, id string) string {
	t.Helper()
	var s string
	if err := f.r.DB.QueryRow(context.Background(), `SELECT status FROM orders WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatalf("order %s is gone: %v", id, err)
	}
	return s
}

func TestDeleteStore_KeepsOrdersAndHidesStore(t *testing.T) {
	f := newOrderFixture(t, "closeseller")
	ctx := context.Background()
	p := f.product(t, "close-item", "10.00", 10)
	pending := f.placeOrder(t, p, "pending")
	shipped := f.placeOrder(t, p, "shipped")

	ok, err := (&mutationResolver{f.r}).DeleteStore(contextAsOwner(f.ownerID))
	if err != nil || !ok {
		t.Fatalf("close store: %v", err)
	}

	if got := f.orderStatus(t, pending); got != "cancelled" {
		t.Errorf("unshipped order should be cancelled, got %s", got)
	}
	if got := f.orderStatus(t, shipped); got != "shipped" {
		t.Errorf("shipped order must stay shipped, got %s", got)
	}

	// The customer still sees both orders, with the store's name.
	orders, err := (&queryResolver{f.r}).CustomerOrders(contextAsCustomer(f.customerID), nil, nil)
	if err != nil || len(orders) != 2 || orders[0].StoreName == nil || *orders[0].StoreName != "S" {
		t.Fatalf("customer history after close: %v %+v", err, orders)
	}

	// The store and its products are gone from the site.
	if s, _ := (&queryResolver{f.r}).StoreBySlug(ctx, "closeseller-store"); s != nil {
		t.Error("closed store must not be found by its slug")
	}
	var live int
	f.r.DB.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE store_id = $1 AND archived_at IS NULL`, f.storeID).Scan(&live)
	if live != 0 {
		t.Errorf("products should be archived, %d still live", live)
	}
	if _, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1}); err == nil {
		t.Error("ordering from a closed store must fail")
	}
	if s, err := (&queryResolver{f.r}).MyStore(contextAsOwner(f.ownerID)); err == nil && s != nil {
		t.Error("the seller must no longer reach the closed store")
	}

	// The seller can open a new store, even on the same web address.
	ns, err := (&mutationResolver{f.r}).CreateStore(contextAsOwner(f.ownerID), model.NewStore{Name: "Again", Slug: "closeseller-store"})
	if err != nil {
		t.Fatalf("seller should be able to open a new store: %v", err)
	}
	t.Cleanup(func() { f.r.DB.Exec(ctx, `DELETE FROM stores WHERE id = $1`, ns.ID) })

	// Closing twice is refused rather than repeated.
	if _, err := closeStoreOnce(f, ns.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := closeStoreOnce(f, ns.ID); err == nil {
		t.Error("closing an already closed store should fail")
	}
}

func closeStoreOnce(f *orderFixture, storeID string) (int64, error) {
	ctx := context.Background()
	tx, err := f.r.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	ids, err := closeStore(ctx, tx, storeID)
	if err != nil {
		return 0, err
	}
	return int64(len(ids)), tx.Commit(ctx)
}

func TestAdminDeleteStore_KeepsOrdersRemovesSeller(t *testing.T) {
	f := newOrderFixture(t, "closeadmin")
	ctx := context.Background()
	p := f.product(t, "admin-item", "5.00", 5)
	o := f.placeOrder(t, p, "paid")
	if err := auth.StoreRefreshToken(ctx, f.r.DB, "seller-session-token-for-close-test", f.ownerID, "owner"); err != nil {
		t.Fatal(err)
	}

	ok, err := (&mutationResolver{f.r}).AdminDeleteStore(contextAsAdmin(), f.storeID)
	if err != nil || !ok {
		t.Fatalf("admin delete: %v", err)
	}

	if got := f.orderStatus(t, o); got != "cancelled" {
		t.Errorf("paid but unshipped order should be cancelled, got %s", got)
	}
	var users int
	f.r.DB.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = $1`, f.ownerID).Scan(&users)
	if users != 0 {
		t.Error("the seller's account should be deleted")
	}
	var live int
	f.r.DB.QueryRow(ctx, `SELECT COUNT(*) FROM refresh_tokens WHERE subject_id = $1 AND role = 'owner' AND NOT revoked`, f.ownerID).Scan(&live)
	if live != 0 {
		t.Error("the seller's sessions should be ended")
	}
	rows, err := (&queryResolver{f.r}).AllOrders(contextAsAdmin(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if row.ID == o {
			found = true
		}
	}
	if !found {
		t.Error("the order must still be in the admin's order list")
	}
	if _, err := (&mutationResolver{f.r}).AdminDeleteStore(contextAsAdmin(), f.storeID); err == nil {
		t.Error("deleting an already closed store should report not found")
	}
}

func TestDatabaseRefusesToDeleteStoreWithOrders(t *testing.T) {
	f := newOrderFixture(t, "closedb")
	p := f.product(t, "db-item", "5.00", 5)
	f.placeOrder(t, p, "pending")
	if _, err := f.r.DB.Exec(context.Background(), `DELETE FROM stores WHERE id = $1`, f.storeID); err == nil {
		t.Fatal("deleting a store with orders must be refused by the database")
	}
}
