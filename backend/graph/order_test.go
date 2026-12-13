package graph

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"cartly/backend/graph/model"
)

type orderFixture struct {
	r          *Resolver
	storeID    string
	customerID string
	ownerID    string
}

// newOrderFixture creates an owner, a store and a customer, all removed
// again when the test ends.
func newOrderFixture(t *testing.T, name string) *orderFixture {
	t.Helper()
	if os.Getenv("SKIP_DB_TESTS") == "true" {
		t.Skip("skipping DB test")
	}
	r := setupTestResolver(t)
	ctx := context.Background()
	f := &orderFixture{r: r}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.DB.QueryRow(ctx, `INSERT INTO users (email, password_hash, role, first_name, last_name)
		VALUES ($1, 'x', 'owner', 'O', 'O') RETURNING id`, name+"_owner@example.com").Scan(&f.ownerID))
	must(r.DB.QueryRow(ctx, `INSERT INTO stores (user_id, name, slug) VALUES ($1, 'S', $2) RETURNING id`,
		f.ownerID, name+"-store").Scan(&f.storeID))
	must(r.DB.QueryRow(ctx, `INSERT INTO customers (email, password_hash, full_name)
		VALUES ($1, 'x', 'C') RETURNING id`, name+"_customer@example.com").Scan(&f.customerID))
	t.Cleanup(func() {
		r.DB.Exec(ctx, `DELETE FROM order_items WHERE order_id IN (SELECT id FROM orders WHERE store_id = $1)`, f.storeID)
		r.DB.Exec(ctx, `DELETE FROM orders WHERE store_id = $1`, f.storeID)
		r.DB.Exec(ctx, `DELETE FROM products WHERE store_id = $1`, f.storeID)
		r.DB.Exec(ctx, `DELETE FROM stores WHERE id = $1`, f.storeID)
		r.DB.Exec(ctx, `DELETE FROM users WHERE id = $1`, f.ownerID)
		r.DB.Exec(ctx, `DELETE FROM customers WHERE id = $1`, f.customerID)
	})
	return f
}

func (f *orderFixture) product(t *testing.T, slug, price string, stock int) string {
	t.Helper()
	var id string
	if err := f.r.DB.QueryRow(context.Background(), `INSERT INTO products (store_id, name, slug, price, stock_quantity)
		VALUES ($1, $2, $2, $3::numeric, $4) RETURNING id`, f.storeID, slug, price, stock).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *orderFixture) order(items ...*model.OrderItemInput) (*model.Order, error) {
	return (&mutationResolver{f.r}).CreateOrder(contextAsCustomer(f.customerID), model.NewOrder{StoreID: f.storeID, Items: items, Shipping: testAddress()})
}

func (f *orderFixture) stock(t *testing.T, id string) int {
	t.Helper()
	var n int
	f.r.DB.QueryRow(context.Background(), `SELECT stock_quantity FROM products WHERE id = $1`, id).Scan(&n)
	return n
}

func TestCreateOrder_RejectsNonPositiveQuantity(t *testing.T) {
	f := newOrderFixture(t, "qty")
	p := f.product(t, "qty-item", "10.00", 5)
	for _, q := range []int32{0, -5, MaxLineQuantity + 1} {
		if _, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: q}); err == nil || !strings.Contains(err.Error(), "quantity") {
			t.Errorf("quantity %d: want rejection, got %v", q, err)
		}
	}
	if got := f.stock(t, p); got != 5 {
		t.Errorf("stock changed to %d by rejected orders", got)
	}
	if _, err := f.order(); err == nil {
		t.Error("empty order must be rejected")
	}
}

func TestCreateOrder_ConcurrentBuyersCannotOversell(t *testing.T) {
	f := newOrderFixture(t, "race")
	p := f.product(t, "last-item", "25.00", 1)

	const buyers = 10
	var wg sync.WaitGroup
	results := make(chan error, buyers)
	start := make(chan struct{})
	for i := 0; i < buyers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1})
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	ok := 0
	for err := range results {
		if err == nil {
			ok++
		} else if !strings.Contains(err.Error(), "insufficient stock") {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 || f.stock(t, p) != 0 {
		t.Fatalf("%d buyers got the last item, stock is now %d; want exactly 1 and 0", ok, f.stock(t, p))
	}
}

func TestCreateOrder_TotalIsExact(t *testing.T) {
	f := newOrderFixture(t, "exact")
	a := f.product(t, "a-item", "0.10", 100)
	b := f.product(t, "b-item", "0.20", 100)
	c := f.product(t, "c-item", "19.99", 100)
	order, err := f.order(
		&model.OrderItemInput{ProductID: a, Quantity: 1},
		&model.OrderItemInput{ProductID: b, Quantity: 1},
		&model.OrderItemInput{ProductID: c, Quantity: 3},
	)
	if err != nil {
		t.Fatal(err)
	}
	// 0.10 + 0.20 + 3 x 19.99 = 60.27 exactly.
	var total string
	f.r.DB.QueryRow(context.Background(), `SELECT total::text FROM orders WHERE id = $1`, order.ID).Scan(&total)
	if total != "60.27" {
		t.Errorf("stored total = %s, want 60.27", total)
	}
}

func TestCreateOrder_LockOrderPreventsDeadlock(t *testing.T) {
	f := newOrderFixture(t, "deadlock")
	a := f.product(t, "dl-a", "1.00", 1000)
	b := f.product(t, "dl-b", "1.00", 1000)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			x, y := a, b
			if i%2 == 1 {
				x, y = b, a // opposite order in the request
			}
			_, err := f.order(&model.OrderItemInput{ProductID: x, Quantity: 1}, &model.OrderItemInput{ProductID: y, Quantity: 1})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("order failed (deadlock?): %v", err)
		}
	}
	if f.stock(t, a) != 980 || f.stock(t, b) != 980 {
		t.Errorf("stock a=%d b=%d, want 980 each", f.stock(t, a), f.stock(t, b))
	}
}

func TestProductPrice_Validation(t *testing.T) {
	f := newOrderFixture(t, "price")
	mr := &mutationResolver{f.r}
	ctx := contextAsOwner(f.ownerID)
	for i, bad := range []float64{0, -1, 19.999} {
		_, err := mr.CreateProduct(ctx, model.NewProduct{StoreID: f.storeID, Name: "P", Slug: fmt.Sprintf("bad-%d", i), Price: bad, StockQuantity: 1})
		if err == nil || !strings.Contains(err.Error(), "price") {
			t.Errorf("price %v: want rejection, got %v", bad, err)
		}
	}
	if _, err := mr.CreateProduct(ctx, model.NewProduct{StoreID: f.storeID, Name: "P", Slug: "neg-stock", Price: 5, StockQuantity: -1}); err == nil {
		t.Error("negative stock must be rejected")
	}
	p, err := mr.CreateProduct(ctx, model.NewProduct{StoreID: f.storeID, Name: "P", Slug: "good", Price: 19.99, StockQuantity: 1})
	if err != nil || p.Price != 19.99 {
		t.Fatalf("valid product: %v %v", p, err)
	}
	bad := -3.0
	if _, err := mr.UpdateProduct(ctx, p.ID, model.UpdateProductInput{Price: &bad}); err == nil {
		t.Error("update to a negative price must be rejected")
	}
}

func TestDatabaseRejectsNegativeStock(t *testing.T) {
	f := newOrderFixture(t, "check")
	p := f.product(t, "chk", "1.00", 1)
	_, err := f.r.DB.Exec(context.Background(), `UPDATE products SET stock_quantity = -1 WHERE id = $1`, p)
	if err == nil || !strings.Contains(err.Error(), "products_stock_non_negative") {
		t.Errorf("database must refuse negative stock even if the app has a bug: %v", err)
	}
}
