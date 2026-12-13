package graph

import (
	"context"
	"strings"
	"sync"
	"testing"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
)

const oldPassword = "Old#Pass2026"

// newPasswordAccount creates an owner whose password is oldPassword, with
// two active sessions (e.g. laptop and phone).
func newPasswordAccount(t *testing.T, email string) (*Resolver, string) {
	t.Helper()
	r := setupTestResolver(t)
	ownerID, _ := newOwnerSession(t, r, email)
	hash, err := auth.HashPassword(oldPassword)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := r.DB.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2`, hash, ownerID); err != nil {
		t.Fatal(err)
	}
	issueToken(t, r, ownerID, "owner")
	t.Cleanup(func() { r.DB.Exec(ctx, `DELETE FROM login_attempts WHERE email_hash = $1`, loginKey(email)) })
	return r, ownerID
}

func activeSessions(t *testing.T, r *Resolver, ownerID string) int {
	t.Helper()
	var n int
	if err := r.DB.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM refresh_tokens WHERE subject_id = $1 AND role = 'owner' AND revoked = false`, ownerID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func passwordIs(t *testing.T, r *Resolver, ownerID, password string) bool {
	t.Helper()
	var hash string
	if err := r.DB.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id = $1`, ownerID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	return auth.CheckPassword(password, hash)
}

func TestChangePassword_ChangesItAndEndsEverySession(t *testing.T) {
	r, ownerID := newPasswordAccount(t, "pw_change@example.com")
	if activeSessions(t, r, ownerID) != 2 {
		t.Fatal("setup: want 2 sessions")
	}
	ok, err := (&mutationResolver{r}).ChangePassword(contextAsOwner(ownerID), oldPassword, "New#Pass2026")
	if err != nil || !ok {
		t.Fatalf("change failed: %v", err)
	}
	if !passwordIs(t, r, ownerID, "New#Pass2026") || passwordIs(t, r, ownerID, oldPassword) {
		t.Error("password was not replaced")
	}
	if n := activeSessions(t, r, ownerID); n != 0 {
		t.Errorf("%d sessions still active after a password change", n)
	}
}

func TestChangePassword_RefusesBadRequests(t *testing.T) {
	r, ownerID := newPasswordAccount(t, "pw_refuse@example.com")
	mr := &mutationResolver{r}
	cases := []struct{ name, current, next, want string }{
		{"wrong current password", "Guess#1234", "New#Pass2026", "current password is incorrect"},
		{"same as current", oldPassword, oldPassword, "must be different"},
		{"weak new password", oldPassword, "short", "at least 8 characters"},
	}
	for _, c := range cases {
		_, err := mr.ChangePassword(contextAsOwner(ownerID), c.current, c.next)
		ae, ok := classify(err)
		if err == nil || !ok || ae.Code != apperr.BadInput || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want BAD_USER_INPUT %q, got %v", c.name, c.want, err)
		}
	}
	if !passwordIs(t, r, ownerID, oldPassword) || activeSessions(t, r, ownerID) != 2 {
		t.Error("a refused change must leave the password and sessions alone")
	}
	if _, err := mr.ChangePassword(context.Background(), oldPassword, "New#Pass2026"); err == nil {
		t.Error("anonymous caller must be refused")
	}
}

// A stolen access token must not allow unlimited password guessing.
func TestChangePassword_WrongGuessesLockTheAccount(t *testing.T) {
	r, ownerID := newPasswordAccount(t, "pw_lock@example.com")
	mr := &mutationResolver{r}
	for i := 0; i < MaxLoginFailures; i++ {
		mr.ChangePassword(contextAsOwner(ownerID), "Guess#000"+string(rune('0'+i)), "New#Pass2026")
	}
	_, err := mr.ChangePassword(contextAsOwner(ownerID), oldPassword, "New#Pass2026")
	if ae, ok := classify(err); err == nil || !ok || ae.Code != apperr.TooManyRequests {
		t.Fatalf("want the account locked even with the right password, got %v", err)
	}
	if !passwordIs(t, r, ownerID, oldPassword) {
		t.Error("password changed while locked")
	}
}

func TestChangePassword_TwoChangesAtOnceOnlyOneWins(t *testing.T) {
	r, ownerID := newPasswordAccount(t, "pw_race@example.com")
	mr := &mutationResolver{r}
	var wg sync.WaitGroup
	results := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := mr.ChangePassword(contextAsOwner(ownerID), oldPassword, "Race#Pass200"+string(rune('0'+i)))
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Errorf("%d changes succeeded from the same current password, want exactly 1", wins)
	}
}
