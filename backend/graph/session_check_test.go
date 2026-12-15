package graph

import (
	"context"
	"testing"
	"time"

	"cartly/backend/graph/model"
)

// A session that is cut off must stop working on the very next request,
// not when its 15-minute access token runs out.
func TestSessionValid_CutOffSuspendedAndDeleted(t *testing.T) {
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
	issued := time.Now().Add(-2 * time.Second)

	if !r.SessionValid(ctx, id, "customer", issued) {
		t.Fatal("a fresh session must be valid")
	}

	if _, err := mr.LogoutAllDevices(contextAsCustomer(id)); err != nil {
		t.Fatal(err)
	}
	if r.SessionValid(ctx, id, "customer", issued) {
		t.Error("a token issued before 'log out of all devices' must stop working at once")
	}
	if !r.SessionValid(ctx, id, "customer", time.Now().Add(time.Second)) {
		t.Error("a token issued after the cut-off (a new login) must work")
	}

	suspend(t, r, "customer", id, true)
	if r.SessionValid(ctx, id, "customer", time.Now().Add(time.Second)) {
		t.Error("a suspended account must be refused even with a new token")
	}
	suspend(t, r, "customer", id, false)

	if r.SessionValid(ctx, "999999999", "customer", time.Now()) {
		t.Error("a deleted account must be refused")
	}
	if r.SessionValid(ctx, id, "superuser", time.Now()) {
		t.Error("an unknown role must be refused")
	}
}

func TestChangePassword_CutsOffOtherAccessTokens(t *testing.T) {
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
	issued := time.Now().Add(-2 * time.Second)
	if _, err := mr.ChangePassword(contextAsCustomer(id), password, "Other#Pass2027"); err != nil {
		t.Fatal(err)
	}
	if r.SessionValid(ctx, id, "customer", issued) {
		t.Error("after a password change, older access tokens must stop working")
	}
}
