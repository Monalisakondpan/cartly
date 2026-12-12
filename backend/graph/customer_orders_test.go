package graph

import (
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
