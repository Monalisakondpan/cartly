package graph

import (
	"context"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

func suspend(t *testing.T, r *Resolver, role, id string, on bool) {
	t.Helper()
	if _, err := (&mutationResolver{r}).AdminSetAccountSuspended(contextAsAdmin(), role, id, on); err != nil {
		t.Fatalf("suspend %s %s=%v: %v", role, id, on, err)
	}
}

func TestSuspendCustomer_BlocksLoginAndSessionsUntilReactivated(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ctx := context.Background()
	const password = "Right#Pass2026"
	email := newCustomerAccount(t, r, password)
	login, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	id := login.Customer.ID
	t.Cleanup(func() {
		r.DB.Exec(ctx, `DELETE FROM refresh_tokens WHERE subject_id = $1 AND role = 'customer'`, id)
		r.DB.Exec(ctx, `DELETE FROM customers WHERE id = $1`, id)
	})

	suspend(t, r, "customer", id, true)

	if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: password}); !isCode(err, apperr.Forbidden) {
		t.Errorf("suspended login: want FORBIDDEN, got %v", err)
	}
	if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: "Wrong#Pass1"}); !isCode(err, apperr.Unauthenticated) {
		t.Errorf("a wrong password must not reveal the suspension, got %v", err)
	}
	if _, err := mr.RefreshToken(ctx, ptr(login.RefreshToken), nil); err == nil {
		t.Error("the session from before the suspension must not refresh")
	}
	list, err := (&queryResolver{r}).AllCustomers(contextAsAdmin(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		if c.ID == id && !c.Suspended {
			t.Error("admin list must show the account as suspended")
		}
	}

	suspend(t, r, "customer", id, false)
	if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: password}); err != nil {
		t.Errorf("reactivated account must log in: %v", err)
	}
}

func TestSuspendSeller_HidesStoreAndStopsOrders(t *testing.T) {
	f := newOrderFixture(t, "suspend_seller")
	p := f.product(t, "suspend-item", "3.00", 5)
	qr := &queryResolver{f.r}
	slug := "suspend_seller-store"

	suspend(t, f.r, "owner", f.ownerID, true)
	if s, err := qr.StoreBySlug(context.Background(), slug); err != nil || s != nil {
		t.Errorf("suspended seller's store must be hidden, got %+v, %v", s, err)
	}
	if _, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1}); !isCode(err, apperr.NotFound) {
		t.Errorf("order from a suspended seller: want NOT_FOUND, got %v", err)
	}
	if f.stock(t, p) != 5 {
		t.Error("a refused order changed stock")
	}

	suspend(t, f.r, "owner", f.ownerID, false)
	if s, err := qr.StoreBySlug(context.Background(), slug); err != nil || s == nil {
		t.Errorf("store must be back after reactivation, got %v", err)
	}
	if _, err := f.order(&model.OrderItemInput{ProductID: p, Quantity: 1}); err != nil {
		t.Errorf("order after reactivation: %v", err)
	}
}

func TestSuspend_OnlyAdminsAndOnlySellersOrCustomers(t *testing.T) {
	f := newOrderFixture(t, "suspend_rules")
	mr := &mutationResolver{f.r}
	if _, err := mr.AdminSetAccountSuspended(contextAsOwner(f.ownerID), "customer", f.customerID, true); !isCode(err, apperr.Forbidden) {
		t.Errorf("a seller must not suspend accounts, got %v", err)
	}
	if _, err := mr.AdminSetAccountSuspended(contextAsAdmin(), "admin", "1", true); !isCode(err, apperr.BadInput) {
		t.Errorf("admins can't be suspended here, got %v", err)
	}
	if _, err := mr.AdminSetAccountSuspended(contextAsAdmin(), "customer", "999999999", true); !isCode(err, apperr.NotFound) {
		t.Errorf("unknown account: want NOT_FOUND, got %v", err)
	}
}
