package graph

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

func newCustomerAccount(t *testing.T, r *Resolver, password string) string {
	t.Helper()
	email := fmt.Sprintf("guard-%d@example.com", time.Now().UnixNano())
	hash, _ := auth.HashPassword(password)
	if _, err := r.DB.Exec(context.Background(),
		`INSERT INTO customers (email, password_hash, full_name) VALUES ($1, $2, 'Guard Test')`, email, hash); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		r.DB.Exec(context.Background(), `DELETE FROM login_attempts WHERE email_hash = $1`, loginKey(email))
	})
	return email
}

func isCode(err error, code apperr.Code) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == code
}

func TestLoginLocksAccountAfterRepeatedFailures(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ctx := context.Background()
	email := newCustomerAccount(t, r, "Right#Pass2026")

	for i := 1; i < MaxLoginFailures; i++ {
		if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: "wrong"}); !isCode(err, apperr.Unauthenticated) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	// One more failure reaches the limit.
	mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: "wrong"})

	// Now even the right password is refused, and the message says why.
	_, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: "Right#Pass2026"})
	if !isCode(err, apperr.TooManyRequests) {
		t.Fatalf("locked account accepted a login: %v", err)
	}
	// The same email in other capitals is the same account.
	if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: "  " + strings.ToUpper(email) + " ", Password: "Right#Pass2026"}); !isCode(err, apperr.TooManyRequests) {
		t.Errorf("lock bypassed with spacing: %v", err)
	}

	// The lock is per account and per role: the owner login with the same
	// email is unaffected.
	if err := r.checkLoginLock(ctx, "owner", email); err != nil {
		t.Errorf("lock leaked to another role: %v", err)
	}

	// After the lockout ends, the right password works and clears this
	// network's count. The account-wide count stays, so a real login doesn't
	// give someone guessing from many networks a fresh start.
	r.DB.Exec(ctx, `UPDATE login_attempts SET locked_until = NOW() - INTERVAL '1 second' WHERE email_hash = $1`, loginKey(email))
	if _, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: "Right#Pass2026"}); err != nil {
		t.Fatalf("login after lockout: %v", err)
	}
	var n int
	r.DB.QueryRow(ctx, `SELECT COUNT(*) FROM login_attempts WHERE email_hash = $1 AND source <> $2`, loginKey(email), accountWide).Scan(&n)
	if n != 0 {
		t.Errorf("successful login left %d attempt rows for its network", n)
	}
}

func TestUnknownEmailIsThrottledTheSame(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ctx := context.Background()
	ghost := fmt.Sprintf("ghost-%d@example.com", time.Now().UnixNano())
	t.Cleanup(func() { r.DB.Exec(ctx, `DELETE FROM login_attempts WHERE email_hash = $1`, loginKey(ghost)) })

	for i := 0; i < MaxLoginFailures; i++ {
		_, err := mr.LoginAdmin(ctx, model.LoginAdminInput{Email: ghost, Password: "guess"})
		if !isCode(err, apperr.Unauthenticated) || err.Error() != errInvalidLogin.Error() {
			t.Fatalf("unknown email answered differently: %v", err)
		}
	}
	// A locked unknown email looks exactly like a locked real account, so
	// the lock can't be used to find out which emails exist.
	if _, err := mr.LoginAdmin(ctx, model.LoginAdminInput{Email: ghost, Password: "guess"}); !isCode(err, apperr.TooManyRequests) {
		t.Errorf("unknown email not locked: %v", err)
	}
}

func TestFailuresOutsideTheWindowStartOver(t *testing.T) {
	r := setupTestResolver(t)
	ctx := context.Background()
	email := newCustomerAccount(t, r, "Right#Pass2026")
	for i := 0; i < MaxLoginFailures-1; i++ {
		r.recordLoginFailure(ctx, "customer", email)
	}
	r.DB.Exec(ctx, `UPDATE login_attempts SET last_failure = NOW() - INTERVAL '1 hour' WHERE email_hash = $1`, loginKey(email))
	r.recordLoginFailure(ctx, "customer", email)
	if err := r.checkLoginLock(ctx, "customer", email); err != nil {
		t.Errorf("old failures still counted: %v", err)
	}
}
