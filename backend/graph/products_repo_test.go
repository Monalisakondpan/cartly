package graph

import (
	"context"
	"strings"
	"testing"

	"cartly/backend/graph/model"
)

func TestDeleteProduct_UnorderedIsDeleted(t *testing.T) {
	f := newOrderFixture(t, "del-plain")
	p := f.product(t, "plain", "5.00", 3)
	if ok, err := (&mutationResolver{f.r}).DeleteProduct(contextAsOwner(f.ownerID), p); !ok || err != nil {
		t.Fatalf("delete: %v %v", ok, err)
	}
	var n int
	f.r.DB.QueryRow(context.Background(), `SELECT COUNT(*) FROM products WHERE id = $1`, p).Scan(&n)
	if n != 0 {
		t.Error("product without orders should be removed")
	}
}

func TestDeleteProduct_OrderedIsArchivedAndHistoryKept(t *testing.T) {
	f := newOrderFixture(t, "del-ordered")
	p := f.product(t, "ordered", "5.00", 3)
	o, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := (&mutationResolver{f.r}).DeleteProduct(contextAsOwner(f.ownerID), p); !ok || err != nil {
		t.Fatalf("deleting an ordered product must succeed (archive), got %v %v", ok, err)
	}

	q := &queryResolver{f.r}
	list, _ := q.Products(context.Background(), f.storeID, nil, nil, nil, nil)
	if len(list) != 0 {
		t.Error("archived product still listed in the store")
	}
	if got, _ := q.ProductBySlug(context.Background(), f.storeID, "ordered"); got != nil {
		t.Error("archived product page still reachable")
	}
	if _, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("archived product must not be orderable: %v", err)
	}
	orders, _ := q.MyOrders(contextAsOwner(f.ownerID))
	if len(orders) != 1 || orders[0].ID != o.ID || len(orders[0].Items) != 1 {
		t.Error("order history lost")
	}

	// The slug is free again for a new product.
	if _, err := (&mutationResolver{f.r}).CreateProduct(contextAsOwner(f.ownerID), model.NewProduct{
		StoreID: f.storeID, Name: "New", Slug: "ordered", Price: 3, StockQuantity: 1}); err != nil {
		t.Errorf("slug of an archived product should be reusable: %v", err)
	}
	if ok, err := (&mutationResolver{f.r}).DeleteProduct(contextAsOwner(f.ownerID), p); ok || err == nil {
		t.Error("deleting an already archived product should report not found")
	}
}
