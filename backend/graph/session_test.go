package graph

import (
	"context"
	"errors"
	"sync"
	"testing"

	"cartly/backend/internal/auth"
)

// newOwnerSession creates an owner account and one refresh token for it.
func newOwnerSession(t *testing.T, r *Resolver, email string) (ownerID, refreshToken string) {
	t.Helper()
	ctx := context.Background()
	if err := r.DB.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, role, first_name, last_name)
		 VALUES ($1, 'x', 'owner', 'Sess', 'Owner') RETURNING id`, email,
	).Scan(&ownerID); err != nil {
		t.Fatalf("setup failed: %v", err)
	}
	t.Cleanup(func() {
		r.DB.Exec(ctx, `DELETE FROM refresh_tokens WHERE subject_id = $1 AND role = 'owner'`, ownerID)
		r.DB.Exec(ctx, `DELETE FROM users WHERE id = $1`, ownerID)
	})
	return ownerID, issueToken(t, r, ownerID, "owner")
}

func issueToken(t *testing.T, r *Resolver, subjectID, role string) string {
	t.Helper()
	tok, err := auth.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.StoreRefreshToken(context.Background(), r.DB, tok, subjectID, role); err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestRefresh_RotatesToken(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	_, oldTok := newOwnerSession(t, r, "sess-rotate@example.com")

	payload, err := mr.RefreshToken(context.Background(), oldTok)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if payload.Token == "" || payload.RefreshToken == "" || payload.RefreshToken == oldTok {
		t.Fatalf("want a new access token and a new, different refresh token, got %+v", payload)
	}

	// The new refresh token works once more.
	if _, err := mr.RefreshToken(context.Background(), payload.RefreshToken); err != nil {
		t.Fatalf("rotated token should work: %v", err)
	}
}

func TestRefresh_ReuseRevokesAllSessions(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	_, stolen := newOwnerSession(t, r, "sess-reuse@example.com")

	// The real user refreshes first, getting a new token.
	payload, err := mr.RefreshToken(context.Background(), stolen)
	if err != nil {
		t.Fatal(err)
	}
	// An attacker replays the old copy: rejected as reuse...
	if _, err := mr.RefreshToken(context.Background(), stolen); !errors.Is(err, auth.ErrRefreshTokenReuse) {
		t.Fatalf("want reuse error, got %v", err)
	}
	// ...and the whole token family is ended, including the newest token.
	if _, err := mr.RefreshToken(context.Background(), payload.RefreshToken); err == nil {
		t.Fatal("after reuse is detected, every session of that account must be revoked")
	}
}

func TestRefresh_ConcurrentUseSucceedsOnlyOnce(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	_, tok := newOwnerSession(t, r, "sess-race@example.com")

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := mr.RefreshToken(context.Background(), tok); err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("a refresh token must be usable exactly once, got %d successes", successes)
	}
}

func TestRefresh_RejectsUnknownAndExpired(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, _ := newOwnerSession(t, r, "sess-expired@example.com")

	if _, err := mr.RefreshToken(context.Background(), "not-a-real-token"); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Errorf("unknown token: want invalid error, got %v", err)
	}

	expired := issueToken(t, r, ownerID, "owner")
	r.DB.Exec(context.Background(),
		`UPDATE refresh_tokens SET expires_at = NOW() - INTERVAL '1 hour' WHERE subject_id = $1`, ownerID)
	if _, err := mr.RefreshToken(context.Background(), expired); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Errorf("expired token: want invalid error, got %v", err)
	}
}

func TestLogout_EndsOnlyThisSession(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, laptop := newOwnerSession(t, r, "sess-logout@example.com")
	phone := issueToken(t, r, ownerID, "owner")

	ok, err := mr.Logout(context.Background(), laptop)
	if err != nil || !ok {
		t.Fatalf("logout failed: %v", err)
	}
	if _, err := mr.RefreshToken(context.Background(), laptop); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Errorf("logged-out token must not refresh, got %v", err)
	}
	// Using the logged-out token again must not be treated as theft:
	// the phone stays logged in.
	if _, err := mr.RefreshToken(context.Background(), phone); err != nil {
		t.Errorf("other device must stay logged in, got %v", err)
	}
}

func TestLogout_UnknownTokenStillReturnsTrue(t *testing.T) {
	r := setupTestResolver(t)
	ok, err := (&mutationResolver{r}).Logout(context.Background(), "unknown-token")
	if err != nil || !ok {
		t.Fatalf("logout must not reveal whether a token exists, got %v %v", ok, err)
	}
}

func TestLogoutAllDevices_EndsEverySessionOfThatAccountOnly(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ctx := context.Background()
	ownerID, laptop := newOwnerSession(t, r, "sess-all@example.com")
	phone := issueToken(t, r, ownerID, "owner")
	// A customer can have the same numeric ID as the owner: a different person.
	customerTok := issueToken(t, r, ownerID, "customer")
	t.Cleanup(func() {
		r.DB.Exec(ctx, `DELETE FROM refresh_tokens WHERE subject_id = $1 AND role = 'customer'`, ownerID)
	})

	if _, err := mr.LogoutAllDevices(contextAsOwner(ownerID)); err != nil {
		t.Fatalf("logoutAllDevices failed: %v", err)
	}
	for name, tok := range map[string]string{"laptop": laptop, "phone": phone} {
		if _, err := mr.RefreshToken(ctx, tok); err == nil {
			t.Errorf("%s session should be ended", name)
		}
	}
	if _, err := mr.RefreshToken(ctx, customerTok); err != nil {
		t.Errorf("a different account with the same ID must not be logged out, got %v", err)
	}
}

func TestLogoutAllDevices_RequiresLogin(t *testing.T) {
	r := setupTestResolver(t)
	if _, err := (&mutationResolver{r}).LogoutAllDevices(context.Background()); err == nil {
		t.Fatal("anonymous callers must be rejected")
	}
}

func TestResetPassword_EndsExistingSessions(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ctx := context.Background()
	ownerID, session := newOwnerSession(t, r, "sess-reset@example.com")

	resetTok, err := auth.GenerateResetToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.StoreResetToken(ctx, r.DB, resetTok, ownerID, "owner"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.DB.Exec(ctx, `DELETE FROM password_reset_tokens WHERE subject_id = $1`, ownerID) })

	if _, err := mr.ResetPassword(ctx, resetTok, "BrandNewPass123!"); err != nil {
		t.Fatalf("reset failed: %v", err)
	}
	if _, err := mr.RefreshToken(ctx, session); err == nil {
		t.Fatal("sessions from before the password reset must be ended")
	}
}
