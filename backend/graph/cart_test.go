package graph

import (
	"context"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

func TestCartProducts_ReturnsCurrentPricesAndSkipsGone(t *testing.T) {
	f := newOrderFixture(t, "cartprod")
	mug := f.product(t, "cp-mug", "10.00", 5)
	gone := f.product(t, "cp-gone", "3.00", 5)
	f.r.DB.Exec(context.Background(), `UPDATE products SET price = 12.50 WHERE id = $1`, mug)
	f.r.DB.Exec(context.Background(), `UPDATE products SET archived_at = NOW() WHERE id = $1`, gone)

	got, err := (&queryResolver{f.r}).CartProducts(context.Background(), "cartprod-store", []string{mug, gone, "999999"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != mug || got[0].Price != 12.5 || got[0].StockQuantity != 5 {
		t.Fatalf("want only the mug at its new price 12.50, got %+v", got)
	}

	tooMany := make([]string, MaxOrderLines+1)
	for i := range tooMany {
		tooMany[i] = mug
	}
	if _, err := (&queryResolver{f.r}).CartProducts(context.Background(), "cartprod-store", tooMany); !isCode(err, apperr.BadInput) {
		t.Errorf("more than %d ids must be refused, got %v", MaxOrderLines, err)
	}
}

func TestCreateOrder_RefusesWhenThePriceChanged(t *testing.T) {
	f := newOrderFixture(t, "pricechg")
	mug := f.product(t, "pc-mug", "10.00", 5)
	mr := &mutationResolver{f.r}
	shown := 20.0 // 2 x 10.00, the price in the customer's cart
	f.r.DB.Exec(context.Background(), `UPDATE products SET price = 11.00 WHERE id = $1`, mug)

	_, err := mr.CreateOrder(contextAsCustomer(f.customerID), model.NewOrder{
		StoreID: f.storeID, Items: []*model.OrderItemInput{{ProductID: mug, Quantity: 2}},
		Shipping: testAddress(), ExpectedTotal: &shown,
	})
	if !isCode(err, apperr.Conflict) {
		t.Fatalf("an order at a changed price must be refused with CONFLICT, got %v", err)
	}
	if f.stock(t, mug) != 5 {
		t.Error("a refused order must not take stock")
	}

	now := 22.0
	o, err := mr.CreateOrder(contextAsCustomer(f.customerID), model.NewOrder{
		StoreID: f.storeID, Items: []*model.OrderItemInput{{ProductID: mug, Quantity: 2}},
		Shipping: testAddress(), ExpectedTotal: &now,
	})
	if err != nil || o.Total != 22 {
		t.Fatalf("an order at the current price must go through, got %+v %v", o, err)
	}
}
