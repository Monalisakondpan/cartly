package graph

import (
	"context"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

func TestEmail_IsNotCaseSensitive(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ctx := context.Background()
	const password = "Right#Pass2026"
	t.Cleanup(func() {
		r.DB.Exec(ctx, `DELETE FROM refresh_tokens WHERE role = 'customer' AND subject_id IN (SELECT id::text FROM customers WHERE LOWER(email) = 'ann.case@example.com')`)
		r.DB.Exec(ctx, `DELETE FROM customers WHERE LOWER(email) = 'ann.case@example.com'`)
	})

	reg, err := mr.RegisterCustomer(ctx, model.RegisterCustomerInput{Email: "  Ann.Case@Example.com ", Password: password, FullName: "Ann"})
	if err != nil {
		t.Fatal(err)
	}
	if reg.Customer.Email != "ann.case@example.com" {
		t.Errorf("email must be stored in lower case, got %q", reg.Customer.Email)
	}
	if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: "ANN.CASE@example.COM", Password: password}); err != nil {
		t.Errorf("login with different capitals must work: %v", err)
	}
	_, err = mr.RegisterCustomer(ctx, model.RegisterCustomerInput{Email: "ann.CASE@example.com", Password: password, FullName: "Copy"})
	// The duplicate-key error reaches the user as CONFLICT through the presenter.
	if ae, ok := classify(err); !ok || ae.Code != apperr.Conflict {
		t.Errorf("the same address in other capitals must be refused as a duplicate, got %v", err)
	}
}
