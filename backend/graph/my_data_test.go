package graph

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

func TestExportMyData_CustomerGetsAccountAndOrders(t *testing.T) {
	f := newOrderFixture(t, "exportme")
	mug := f.product(t, "ex-mug", "5.00", 9)
	if _, err := f.order(&model.OrderItemInput{ProductID: mug, Quantity: 2}); err != nil {
		t.Fatal(err)
	}
	out, err := (&queryResolver{f.r}).ExportMyData(contextAsCustomer(f.customerID))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Account struct{ Email string } `json:"account"`
		Orders  []struct {
			Items    []struct{ Product string } `json:"items"`
			Shipping struct{ City string }      `json:"shipping"`
		} `json:"orders"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("export must be JSON: %v", err)
	}
	if doc.Account.Email != "exportme_customer@example.com" || len(doc.Orders) != 1 ||
		doc.Orders[0].Items[0].Product != "ex-mug" || doc.Orders[0].Shipping.City == "" {
		t.Errorf("export is missing data: %s", out)
	}
	if _, err := (&queryResolver{f.r}).ExportMyData(contextAsAdmin()); !isCode(err, apperr.Unauthenticated) {
		t.Errorf("admins have no export, got %v", err)
	}
}

func TestDeleteMyAccount_Customer(t *testing.T) {
	f := newOrderFixture(t, "delcust")
	ctx := context.Background()
	const password = "Right#Pass2026"
	hash, _ := auth.HashPassword(password)
	f.r.DB.Exec(ctx, `UPDATE customers SET password_hash = $1 WHERE id = $2`, hash, f.customerID)
	mug := f.product(t, "dc-mug", "5.00", 9)
	o, err := f.order(&model.OrderItemInput{ProductID: mug, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	mr := &mutationResolver{f.r}
	cust := contextAsCustomer(f.customerID)

	if _, err := mr.DeleteMyAccount(cust, "Wrong#Pass1"); !isCode(err, apperr.BadInput) {
		t.Errorf("a wrong password must be refused, got %v", err)
	}
	if _, err := mr.DeleteMyAccount(cust, password); !isCode(err, apperr.Conflict) {
		t.Errorf("deleting with an order on its way must be refused, got %v", err)
	}
	if _, err := f.setStatus(o.ID, "cancelled"); err != nil {
		t.Fatal(err)
	}
	if ok, err := mr.DeleteMyAccount(cust, password); err != nil || !ok {
		t.Fatalf("delete failed: %v", err)
	}

	var email, shipName, line1 string
	f.r.DB.QueryRow(ctx, `SELECT email FROM customers WHERE id = $1`, f.customerID).Scan(&email)
	f.r.DB.QueryRow(ctx, `SELECT ship_full_name, ship_line1 FROM orders WHERE id = $1`, o.ID).Scan(&shipName, &line1)
	if !strings.HasSuffix(email, "@deleted.invalid") || shipName != "Deleted customer" || line1 != "" {
		t.Errorf("personal data must be wiped, got email=%q name=%q line1=%q", email, shipName, line1)
	}
	if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: "delcust_customer@example.com", Password: password}); err == nil {
		t.Error("a deleted account must not log in")
	}
	if f.r.SessionValid(ctx, f.customerID, "customer", o2time()) {
		t.Error("a deleted account's sessions must end")
	}
}

func TestDeleteMyAccount_SellerClosesStoreFirst(t *testing.T) {
	f := newOrderFixture(t, "delseller")
	ctx := context.Background()
	const password = "Right#Pass2026"
	hash, _ := auth.HashPassword(password)
	f.r.DB.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2`, hash, f.ownerID)
	mug := f.product(t, "ds-mug", "5.00", 9)
	o, err := f.order(&model.OrderItemInput{ProductID: mug, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := (&mutationResolver{f.r}).DeleteMyAccount(contextAsOwner(f.ownerID), password); err != nil || !ok {
		t.Fatalf("delete failed: %v", err)
	}
	var users int
	f.r.DB.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE id = $1`, f.ownerID).Scan(&users)
	if users != 0 {
		t.Error("the seller account must be deleted")
	}
	if got := f.orderStatus(t, o.ID); got != "cancelled" {
		t.Errorf("the store's unshipped order must be cancelled and kept, got %q", got)
	}
}

// o2time is a moment safely before any cut-off set during the test.
func o2time() time.Time { return time.Now().Add(-time.Minute) }
