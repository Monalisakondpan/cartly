// Package session moves the website's refresh tokens into httpOnly cookies.
//
// A refresh token kept in localStorage can be read by any script that runs
// on the page, so a single injected script could steal a 30-day session.
// An httpOnly cookie is sent by the browser but can't be read by scripts.
// Mobile apps keep using the token in the response body (secure storage).
package session

import (
	"context"
	"net/http"
	"time"
)

// ClientHeader marks requests from the website. Only those get cookies; it
// also forces a CORS preflight, so other sites can't send it from a form.
const ClientHeader = "X-Cartly-Client"

// CookiePath limits the cookie to the API endpoint.
const CookiePath = "/query"

var roles = map[string]bool{"owner": true, "customer": true, "admin": true}

// ValidRole reports whether role has its own refresh cookie.
func ValidRole(role string) bool { return roles[role] }

// CookieName is the cookie for one role. The website can hold an owner,
// a customer and an admin session at the same time.
func CookieName(role string) string { return "cartly_rt_" + role }

type ctxKey struct{}

type state struct {
	w      http.ResponseWriter
	r      *http.Request
	secure bool
}

// Middleware gives resolvers access to the request's cookies and lets them
// set cookies on the response. secure adds the Secure flag (HTTPS only).
func Middleware(secure bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), ctxKey{}, &state{w: w, r: r, secure: secure})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func from(ctx context.Context) *state {
	s, _ := ctx.Value(ctxKey{}).(*state)
	return s
}

// IsWebClient reports whether the request came from the website.
func IsWebClient(ctx context.Context) bool {
	s := from(ctx)
	return s != nil && s.r.Header.Get(ClientHeader) == "web"
}

// RefreshCookie returns the role's refresh token cookie, or "".
func RefreshCookie(ctx context.Context, role string) string {
	s := from(ctx)
	if s == nil || !ValidRole(role) {
		return ""
	}
	c, err := s.r.Cookie(CookieName(role))
	if err != nil {
		return ""
	}
	return c.Value
}

// SetRefreshCookie stores token in the role's httpOnly cookie.
func SetRefreshCookie(ctx context.Context, role, token string, ttl time.Duration) {
	set(ctx, role, token, int(ttl/time.Second))
}

// ClearRefreshCookie deletes the role's cookie.
func ClearRefreshCookie(ctx context.Context, role string) {
	set(ctx, role, "", -1)
}

func set(ctx context.Context, role, value string, maxAge int) {
	s := from(ctx)
	if s == nil || !ValidRole(role) {
		return
	}
	http.SetCookie(s.w, &http.Cookie{
		Name:     CookieName(role),
		Value:    value,
		Path:     CookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secure,
		// Strict: the browser never sends it on requests started by
		// another site, which blocks cross-site request forgery.
		SameSite: http.SameSiteStrictMode,
	})
}
