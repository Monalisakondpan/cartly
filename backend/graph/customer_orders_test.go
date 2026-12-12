package graph

import (
	"context"
	"testing"

	"cartly/backend/graph/model"
)

func TestCustomerOrdersShowsOnlyOwnOrdersNewestFirst(t *testing.T) {
	f := newOrderFixture(t, "custhist")
	other := newOrderFixture(t, "custhist-other")
	mug := f.product(t, "mug", "12.50", 10)
	tea := f.product(t, "tea", "4.00", 10)

	first, err := f.order(&model.OrderItemInput{ProductID: mug, Quantity: 2})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.order(&model.OrderItemInput{ProductID: tea, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Another customer's order must never appear.
	otherMug := other.product(t, "mug", "1.00", 5)
	if _, err := other.order(&model.OrderItemInput{ProductID: otherMug, Quantity: 1}); err != nil {
		t.Fatal(err)
	}

	qr := &queryResolver{f.r}
	got, err := qr.CustomerOrders(contextAsCustomer(f.customerID), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != second.ID || got[1].ID != first.ID {
		t.Fatalf("want [%s %s], got %d orders", second.ID, first.ID, len(got))
	}
	o := got[1]
	if o.StoreName == nil || *o.StoreName != "S" || o.CreatedAt == nil || *o.CreatedAt == "" {
		t.Errorf("missing store name or date: %+v", o)
	}
	if len(o.Items) != 1 || o.Items[0].ProductName == nil || *o.Items[0].ProductName != "mug" || o.Items[0].Quantity != 2 {
		t.Errorf("items: %+v", o.Items)
	}

	// Paging.
	one := int32(1)
	page2, err := qr.CustomerOrders(contextAsCustomer(f.customerID), &one, &one)
	if err != nil || len(page2) != 1 || page2[0].ID != first.ID {
		t.Errorf("page 2: %v %v", page2, err)
	}
	bad := int32(1000)
	if _, err := qr.CustomerOrders(contextAsCustomer(f.customerID), &bad, nil); err == nil {
		t.Error("limit 1000 accepted")
	}
	// Owners and anonymous visitors can't use it.
	if _, err := qr.CustomerOrders(contextAsOwner(f.ownerID), nil, nil); err == nil {
		t.Error("owner could read customer orders")
	}
}

func TestListsArePaged(t *testing.T) {
	f := newOrderFixture(t, "paging")
	mug := f.product(t, "mug", "1.00", 50)
	var ids []string
	for i := 0; i < 3; i++ {
		o, err := f.order(&model.OrderItemInput{ProductID: mug, Quantity: 1})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, o.ID)
	}
	qr := &queryResolver{f.r}
	two, one := int32(2), int32(1)

	page, err := qr.MyOrders(contextAsOwner(f.ownerID), &two, nil)
	if err != nil || len(page) != 2 || page[0].ID != ids[2] {
		t.Fatalf("first page: %v %v", page, err)
	}
	page, err = qr.MyOrders(contextAsOwner(f.ownerID), &two, &two)
	if err != nil || len(page) != 1 || page[0].ID != ids[0] {
		t.Fatalf("second page: %v %v", page, err)
	}
	stores, err := qr.Stores(context.Background(), &one, nil)
	if err != nil || len(stores) != 1 {
		t.Errorf("stores page: %d %v", len(stores), err)
	}
	for _, bad := range []struct{ l, o int32 }{{0, 0}, {101, 0}, {10, -1}, {10, MaxPageOffset + 1}} {
		if _, err := qr.MyOrders(contextAsOwner(f.ownerID), &bad.l, &bad.o); err == nil {
			t.Errorf("limit %d offset %d accepted", bad.l, bad.o)
		}
	}
}
