package graph

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"cartly/backend/graph/model"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/session"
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

	payload, err := mr.RefreshToken(context.Background(), ptr(oldTok), nil)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if payload.Token == "" || payload.RefreshToken == "" || payload.RefreshToken == oldTok {
		t.Fatalf("want a new access token and a new, different refresh token, got %+v", payload)
	}

	// The new refresh token works once more.
	if _, err := mr.RefreshToken(context.Background(), ptr(payload.RefreshToken), nil); err != nil {
		t.Fatalf("rotated token should work: %v", err)
	}
}

func TestRefresh_ReuseRevokesAllSessions(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	_, stolen := newOwnerSession(t, r, "sess-reuse@example.com")

	// The real user refreshes first, getting a new token.
	payload, err := mr.RefreshToken(context.Background(), ptr(stolen), nil)
	if err != nil {
		t.Fatal(err)
	}
	// An attacker replays the old copy after the short grace period for
	// simultaneous refreshes: rejected as reuse...
	expireGrace(t, r)
	if _, err := mr.RefreshToken(context.Background(), ptr(stolen), nil); !errors.Is(err, auth.ErrRefreshTokenReuse) {
		t.Fatalf("want reuse error, got %v", err)
	}
	// ...and the whole token family is ended, including the newest token.
	if _, err := mr.RefreshToken(context.Background(), ptr(payload.RefreshToken), nil); err == nil {
		t.Fatal("after reuse is detected, every session of that account must be revoked")
	}
}

// expireGrace moves every rotation back past the reuse grace period.
func expireGrace(t *testing.T, r *Resolver) {
	t.Helper()
	if _, err := r.DB.Exec(context.Background(),
		`UPDATE refresh_tokens SET rotated_at = rotated_at - INTERVAL '1 hour' WHERE rotated_at IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
}

// Two browser tabs refreshing at the same moment send the same token. That
// must not look like theft and log the user out everywhere.
func TestRefresh_SimultaneousRefreshesKeepTheSession(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	_, tok := newOwnerSession(t, r, "sess-race@example.com")

	var wg sync.WaitGroup
	var mu sync.Mutex
	fresh := map[string]bool{}
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := mr.RefreshToken(context.Background(), ptr(tok), nil)
			if err != nil {
				t.Errorf("simultaneous refresh failed: %v", err)
				return
			}
			mu.Lock()
			fresh[p.RefreshToken] = true
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(fresh) != 5 {
		t.Fatalf("each refresh must get its own new token, got %d distinct", len(fresh))
	}
	for next := range fresh {
		if _, err := mr.RefreshToken(context.Background(), ptr(next), nil); err != nil {
			t.Errorf("a token from a simultaneous refresh must keep working: %v", err)
		}
	}
}

func TestRefresh_LogoutAllRemovesTheGrace(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, tok := newOwnerSession(t, r, "sess-grace-logout@example.com")
	if _, err := mr.RefreshToken(context.Background(), ptr(tok), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := mr.LogoutAllDevices(contextAsOwner(ownerID)); err != nil {
		t.Fatal(err)
	}
	if _, err := mr.RefreshToken(context.Background(), ptr(tok), nil); err == nil {
		t.Fatal("after logging out of all devices, a just-rotated token must not refresh")
	}
}

func TestRefresh_RejectsUnknownAndExpired(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, _ := newOwnerSession(t, r, "sess-expired@example.com")

	if _, err := mr.RefreshToken(context.Background(), ptr("not-a-real-token"), nil); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Errorf("unknown token: want invalid error, got %v", err)
	}

	expired := issueToken(t, r, ownerID, "owner")
	r.DB.Exec(context.Background(),
		`UPDATE refresh_tokens SET expires_at = NOW() - INTERVAL '1 hour' WHERE subject_id = $1`, ownerID)
	if _, err := mr.RefreshToken(context.Background(), ptr(expired), nil); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Errorf("expired token: want invalid error, got %v", err)
	}
}

func TestLogout_EndsOnlyThisSession(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	ownerID, laptop := newOwnerSession(t, r, "sess-logout@example.com")
	phone := issueToken(t, r, ownerID, "owner")

	ok, err := mr.Logout(context.Background(), ptr(laptop), nil)
	if err != nil || !ok {
		t.Fatalf("logout failed: %v", err)
	}
	if _, err := mr.RefreshToken(context.Background(), ptr(laptop), nil); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Errorf("logged-out token must not refresh, got %v", err)
	}
	// Using the logged-out token again must not be treated as theft:
	// the phone stays logged in.
	if _, err := mr.RefreshToken(context.Background(), ptr(phone), nil); err != nil {
		t.Errorf("other device must stay logged in, got %v", err)
	}
}

func TestLogout_UnknownTokenStillReturnsTrue(t *testing.T) {
	r := setupTestResolver(t)
	ok, err := (&mutationResolver{r}).Logout(context.Background(), ptr("unknown-token"), nil)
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
		if _, err := mr.RefreshToken(ctx, ptr(tok), nil); err == nil {
			t.Errorf("%s session should be ended", name)
		}
	}
	if _, err := mr.RefreshToken(ctx, ptr(customerTok), nil); err != nil {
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
	ownerID, sessionTok := newOwnerSession(t, r, "sess-reset@example.com")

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
	if _, err := mr.RefreshToken(ctx, ptr(sessionTok), nil); err == nil {
		t.Fatal("sessions from before the password reset must be ended")
	}
}

func ptr[T any](v T) *T { return &v }

// webRequest runs fn with the context of a website request carrying cookies,
// and returns the response so its Set-Cookie headers can be checked.
func webRequest(t *testing.T, cookies map[string]string, fn func(ctx context.Context)) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", "/query", nil)
	req.Header.Set(session.ClientHeader, "web")
	for k, v := range cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	rec := httptest.NewRecorder()
	session.Middleware(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fn(r.Context()) })).ServeHTTP(rec, req)
	return rec
}

func cookieValue(rec *httptest.ResponseRecorder, name string) (string, bool) {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c.Value, c.MaxAge >= 0
		}
	}
	return "", false
}

func TestWebsiteSessionUsesHttpOnlyCookie(t *testing.T) {
	r := setupTestResolver(t)
	mr := &mutationResolver{r}
	email := fmt.Sprintf("cookie-%d@example.com", time.Now().UnixNano())
	hash, _ := auth.HashPassword("Cookie#2026x")
	if _, err := r.DB.Exec(context.Background(),
		`INSERT INTO customers (email, password_hash, full_name) VALUES ($1, $2, 'Cookie Test')`, email, hash); err != nil {
		t.Fatal(err)
	}

	// Login from the website: the token goes into the cookie, not the body.
	var body string
	rec := webRequest(t, nil, func(ctx context.Context) {
		p, err := mr.LoginCustomer(ctx, model.LoginCustomerInput{Email: email, Password: "Cookie#2026x"})
		if err != nil {
			t.Fatal(err)
		}
		body = p.RefreshToken
	})
	first, ok := cookieValue(rec, session.CookieName("customer"))
	if body != "" || !ok || first == "" {
		t.Fatalf("body %q, cookie %q", body, first)
	}

	// Refresh with only the role: the cookie is read and rotated.
	rec = webRequest(t, map[string]string{session.CookieName("customer"): first}, func(ctx context.Context) {
		p, err := mr.RefreshToken(ctx, nil, ptr("customer"))
		if err != nil || p.Token == "" || p.RefreshToken != "" {
			t.Fatalf("refresh: %+v %v", p, err)
		}
	})
	second, ok := cookieValue(rec, session.CookieName("customer"))
	if !ok || second == "" || second == first {
		t.Fatalf("cookie not rotated: %q", second)
	}

	// Logout revokes the cookie's token and deletes the cookie.
	rec = webRequest(t, map[string]string{session.CookieName("customer"): second}, func(ctx context.Context) {
		if ok, err := mr.Logout(ctx, nil, ptr("customer")); !ok || err != nil {
			t.Fatalf("logout: %v %v", ok, err)
		}
	})
	if _, alive := cookieValue(rec, session.CookieName("customer")); alive {
		t.Error("logout did not delete the cookie")
	}
	if _, err := mr.RefreshToken(context.Background(), ptr(second), nil); err == nil {
		t.Error("token still works after logout")
	}

	// No cookie: refresh fails cleanly, logout still succeeds.
	webRequest(t, nil, func(ctx context.Context) {
		if _, err := mr.RefreshToken(ctx, nil, ptr("customer")); !errors.Is(err, auth.ErrInvalidRefreshToken) {
			t.Errorf("refresh without cookie: %v", err)
		}
		if ok, err := mr.Logout(ctx, nil, ptr("customer")); !ok || err != nil {
			t.Errorf("logout without cookie: %v %v", ok, err)
		}
		if _, err := mr.RefreshToken(ctx, nil, ptr("superadmin")); err == nil {
			t.Error("unknown role accepted")
		}
		if _, err := mr.RefreshToken(ctx, nil, nil); err == nil {
			t.Error("no token and no role accepted")
		}
	})
}
