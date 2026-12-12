package graph

import (
	"context"
	"errors"
	"sync"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/auth"
)

const strongPassword = "BrandNewPass123!"

// newResetLink creates an owner account and a valid reset link for it.
func newResetLink(t *testing.T, r *Resolver, email string) (ownerID, link string) {
	t.Helper()
	ctx := context.Background()
	if err := r.DB.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, role, first_name, last_name)
		 VALUES ($1, 'x', 'owner', 'Reset', 'Owner') RETURNING id`, email,
	).Scan(&ownerID); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	t.Cleanup(func() {
		r.DB.Exec(ctx, `DELETE FROM password_reset_tokens WHERE subject_id = $1 AND role = 'owner'`, ownerID)
		r.DB.Exec(ctx, `DELETE FROM refresh_tokens WHERE subject_id = $1 AND role = 'owner'`, ownerID)
		r.DB.Exec(ctx, `DELETE FROM users WHERE id = $1`, ownerID)
	})
	link, err := auth.GenerateResetToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.StoreResetToken(ctx, r.DB, link, ownerID, "owner"); err != nil {
		t.Fatal(err)
	}
	return ownerID, link
}

func passwordHashOf(t *testing.T, r *Resolver, ownerID string) string {
	t.Helper()
	var h string
	if err := r.DB.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id = $1`, ownerID).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestResetPassword_ChangesPasswordOnce(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, link := newResetLink(t, r, "reset-once@example.com")

	if ok, err := mr.ResetPassword(context.Background(), link, strongPassword); err != nil || !ok {
		t.Fatalf("reset failed: %v", err)
	}
	if !auth.CheckPassword(strongPassword, passwordHashOf(t, r, ownerID)) {
		t.Fatal("the new password was not saved")
	}
	if _, err := mr.ResetPassword(context.Background(), link, "AnotherPass456!"); !errors.Is(err, auth.ErrInvalidResetToken) {
		t.Fatalf("a used link must be rejected, got %v", err)
	}
	if !auth.CheckPassword(strongPassword, passwordHashOf(t, r, ownerID)) {
		t.Fatal("a used link must not change the password again")
	}
}

func TestResetPassword_ConcurrentUseSucceedsOnlyOnce(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	_, link := newResetLink(t, r, "reset-race@example.com")

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, err := mr.ResetPassword(context.Background(), link, strongPassword); err == nil && ok {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("one reset link must work exactly once, got %d successes", successes)
	}
}

func TestResetPassword_WeakPasswordDoesNotUseUpLink(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, link := newResetLink(t, r, "reset-weak@example.com")

	for _, weak := range []string{"a", "password", "Password1"} {
		if _, err := mr.ResetPassword(context.Background(), link, weak); err == nil {
			t.Errorf("weak password %q must be rejected by the server", weak)
		}
	}
	if passwordHashOf(t, r, ownerID) != "x" {
		t.Fatal("a rejected password must not change anything")
	}
	if _, err := mr.ResetPassword(context.Background(), link, strongPassword); err != nil {
		t.Fatalf("the link must still work after a rejected password, got %v", err)
	}
}

func TestResetPassword_RejectsExpiredAndUnknownLinks(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, link := newResetLink(t, r, "reset-expired@example.com")
	r.DB.Exec(context.Background(),
		`UPDATE password_reset_tokens SET expires_at = NOW() - INTERVAL '1 minute' WHERE subject_id = $1`, ownerID)

	if _, err := mr.ResetPassword(context.Background(), link, strongPassword); !errors.Is(err, auth.ErrInvalidResetToken) {
		t.Errorf("expired link: want invalid error, got %v", err)
	}
	if _, err := mr.ResetPassword(context.Background(), "made-up-token", strongPassword); !errors.Is(err, auth.ErrInvalidResetToken) {
		t.Errorf("unknown link: want invalid error, got %v", err)
	}
}

func TestStoreResetToken_NewLinkInvalidatesOlderOnes(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, oldLink := newResetLink(t, r, "reset-newer@example.com")

	newLink, _ := auth.GenerateResetToken()
	if err := auth.StoreResetToken(context.Background(), r.DB, newLink, ownerID, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := mr.ResetPassword(context.Background(), oldLink, strongPassword); !errors.Is(err, auth.ErrInvalidResetToken) {
		t.Errorf("an older link must stop working once a newer one is sent, got %v", err)
	}
	if _, err := mr.ResetPassword(context.Background(), newLink, strongPassword); err != nil {
		t.Errorf("the newest link must work, got %v", err)
	}
}

func TestRequestPasswordReset_CooldownAndNoEnumeration(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ctx := context.Background()
	ownerID, _ := newResetLink(t, r, "reset-cooldown@example.com")

	count := func() int {
		var n int
		r.DB.QueryRow(ctx, `SELECT COUNT(*) FROM password_reset_tokens WHERE subject_id = $1 AND role = 'owner'`, ownerID).Scan(&n)
		return n
	}
	before := count()
	for i := 0; i < 3; i++ {
		if ok, err := mr.RequestPasswordReset(ctx, "reset-cooldown@example.com", "owner"); err != nil || !ok {
			t.Fatalf("request failed: %v", err)
		}
	}
	if got := count(); got != before {
		t.Errorf("requests inside the cooldown must not create new links, had %d now %d", before, got)
	}

	ok, err := mr.RequestPasswordReset(ctx, "nobody-here@example.com", "owner")
	if err != nil || !ok {
		t.Errorf("unknown emails must get the same answer as real ones, got %v %v", ok, err)
	}
}

func TestRegister_RejectsWeakPasswordOnServer(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	if _, err := mr.RegisterCustomer(context.Background(), customerInput("weak-customer@example.com", "123")); err == nil {
		t.Fatal("the server must reject a weak password even if the browser check is bypassed")
	}
	var n int
	r.DB.QueryRow(context.Background(), `SELECT COUNT(*) FROM customers WHERE email = 'weak-customer@example.com'`).Scan(&n)
	if n != 0 {
		t.Fatal("no account may be created with a rejected password")
	}
}

func customerInput(email, password string) model.RegisterCustomerInput {
	return model.RegisterCustomerInput{Email: email, Password: password, FullName: "Weak Customer"}
}
