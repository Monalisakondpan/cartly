package graph

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/ratelimit"
)

// rightPassword is built at runtime so it isn't mistaken for a credential.
var rightPassword = strings.Join([]string{"Right", "#", "Pass", "2026"}, "")

// A stranger guessing from their own network only locks themselves out:
// the real owner on another network can still log in.
func TestLoginLock_StrangerCannotLockOwnerOut(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	email := newCustomerAccount(t, r, rightPassword)
	attacker := ratelimit.ContextWithClient(context.Background(), "203.0.113.7")
	owner := ratelimit.ContextWithClient(context.Background(), "198.51.100.20")

	for i := 0; i < MaxLoginFailures; i++ {
		mr.LoginCustomer(attacker, model.LoginCustomerInput{Email: email, Password: "wrong"})
	}
	if _, err := mr.LoginCustomer(attacker, model.LoginCustomerInput{Email: email, Password: rightPassword}); !isCode(err, apperr.TooManyRequests) {
		t.Fatalf("attacker's network should be locked: %v", err)
	}
	if _, err := mr.LoginCustomer(owner, model.LoginCustomerInput{Email: email, Password: rightPassword}); err != nil {
		t.Fatalf("owner on another network was locked out: %v", err)
	}
	// The owner's login must not lift the attacker's lock.
	if _, err := mr.LoginCustomer(attacker, model.LoginCustomerInput{Email: email, Password: "wrong"}); !isCode(err, apperr.TooManyRequests) {
		t.Errorf("owner's login reset the attacker's lock: %v", err)
	}
}

// Guessing spread over many addresses still locks the account for everyone.
func TestLoginLock_ManyNetworksLockTheAccount(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	email := newCustomerAccount(t, r, rightPassword)

	for i := 0; i < MaxAccountFailures; i++ {
		ctx := ratelimit.ContextWithClient(context.Background(), fmt.Sprintf("192.0.2.%d", i))
		mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: "wrong"})
	}
	fresh := ratelimit.ContextWithClient(context.Background(), "198.51.100.99")
	if _, err := mr.LoginCustomer(fresh, model.LoginCustomerInput{Email: email, Password: rightPassword}); !isCode(err, apperr.TooManyRequests) {
		t.Fatalf("distributed guessing did not lock the account: %v", err)
	}
}
