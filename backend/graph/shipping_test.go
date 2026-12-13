package graph

import (
	"strings"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

// testAddress is a valid delivery address for tests that place orders.
func testAddress() *model.ShippingAddressInput {
	return &model.ShippingAddressInput{
		FullName: "Asha Rao", Phone: "+91 98765 43210", Line1: "12 MG Road",
		City: "Bengaluru", PostalCode: "560001", Country: "India",
	}
}

func TestValidShipping(t *testing.T) {
	blank := "   "
	cases := []struct {
		name  string
		edit  func(a *model.ShippingAddressInput)
		error string // "" means valid
	}{
		{"valid", func(a *model.ShippingAddressInput) {}, ""},
		{"UK postcode", func(a *model.ShippingAddressInput) { a.PostalCode = "sw1a 1aa" }, ""},
		{"blank line 2 is dropped", func(a *model.ShippingAddressInput) { a.Line2 = &blank }, ""},
		{"missing name", func(a *model.ShippingAddressInput) { a.FullName = "  " }, "recipient name is required"},
		{"missing street", func(a *model.ShippingAddressInput) { a.Line1 = "" }, "address line 1 is required"},
		{"missing city", func(a *model.ShippingAddressInput) { a.City = "" }, "city is required"},
		{"missing country", func(a *model.ShippingAddressInput) { a.Country = "" }, "country is required"},
		{"letters as phone", func(a *model.ShippingAddressInput) { a.Phone = "call me" }, "phone"},
		{"too short phone", func(a *model.ShippingAddressInput) { a.Phone = "123" }, "phone"},
		{"bad postcode", func(a *model.ShippingAddressInput) { a.PostalCode = "<b>" }, "postal code"},
		{"overlong street", func(a *model.ShippingAddressInput) { a.Line1 = strings.Repeat("x", 201) }, "200 characters"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := testAddress()
			c.edit(a)
			err := validShipping(a)
			if c.error == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			ae, ok := classify(err)
			if err == nil || !ok || ae.Code != apperr.BadInput || !strings.Contains(err.Error(), c.error) {
				t.Fatalf("want BAD_USER_INPUT containing %q, got %v", c.error, err)
			}
		})
	}
	a := testAddress()
	a.Line2 = &blank
	a.PostalCode = " sw1a 1aa "
	if err := validShipping(a); err != nil || a.Line2 != nil || a.PostalCode != "SW1A 1AA" {
		t.Errorf("address not normalized: line2=%v postal=%q err=%v", a.Line2, a.PostalCode, err)
	}
	if err := validShipping(nil); err == nil || !strings.Contains(err.Error(), "delivery address is required") {
		t.Errorf("missing address must be refused, got %v", err)
	}
}

func TestCreateOrder_RequiresAddressAndTouchesNoStock(t *testing.T) {
	f := newOrderFixture(t, "ship_required")
	p := f.product(t, "ship-req", "10.00", 5)
	mr := &mutationResolver{f.r}
	for name, addr := range map[string]*model.ShippingAddressInput{
		"none": nil,
		"bad":  {FullName: "A", Phone: "nope", Line1: "x", City: "y", PostalCode: "1234", Country: "z"},
	} {
		_, err := mr.CreateOrder(contextAsCustomer(f.customerID), model.NewOrder{
			StoreID: f.storeID, Shipping: addr, Items: []*model.OrderItemInput{{ProductID: p, Quantity: 1}},
		})
		if err == nil {
			t.Errorf("%s address: order must be refused", name)
		}
	}
	if got := f.stock(t, p); got != 5 {
		t.Errorf("refused orders changed stock to %d", got)
	}
}

func TestOrders_SellerAndBuyerSeeDeliveryDetails(t *testing.T) {
	f := newOrderFixture(t, "ship_shown")
	p := f.product(t, "ship-shown", "10.00", 5)
	placed, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	if placed.Shipping == nil || placed.Shipping.City != "Bengaluru" {
		t.Fatalf("createOrder must return the address, got %+v", placed.Shipping)
	}
	check := func(who string, orders []*model.Order, err error) {
		t.Helper()
		if err != nil || len(orders) != 1 {
			t.Fatalf("%s: want 1 order, got %d (%v)", who, len(orders), err)
		}
		o := orders[0]
		if o.Shipping == nil || o.Shipping.FullName != "Asha Rao" || o.Shipping.PostalCode != "560001" || o.Shipping.Line2 != nil {
			t.Errorf("%s: wrong address %+v", who, o.Shipping)
		}
		if o.CustomerEmail == nil || *o.CustomerEmail != "ship_shown_customer@example.com" {
			t.Errorf("%s: wrong buyer email %v", who, o.CustomerEmail)
		}
	}
	qr := &queryResolver{f.r}
	seller, err := qr.MyOrders(contextAsOwner(f.ownerID), nil, nil)
	check("seller", seller, err)
	buyer, err := qr.CustomerOrders(contextAsCustomer(f.customerID), nil, nil)
	check("buyer", buyer, err)
}
