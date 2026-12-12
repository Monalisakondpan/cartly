package graph

import (
	"context"

	"cartly/backend/internal/apperr"
	"cartly/backend/internal/auth"
	"cartly/backend/internal/session"
)

// handOverRefreshToken gives a new refresh token to the client. The website
// gets it as an httpOnly cookie and an empty string in the body, so page
// scripts never see it; apps get it in the body as before.
func handOverRefreshToken(ctx context.Context, role, token string) string {
	if session.IsWebClient(ctx) {
		session.SetRefreshCookie(ctx, role, token, auth.RefreshTokenTTL)
		return ""
	}
	return token
}

// refreshTokenFrom picks the refresh token for refreshToken and logout: the
// argument if an app sent one, otherwise the cookie of the given role.
// cookieRole is set when the token came from a cookie.
func refreshTokenFrom(ctx context.Context, token, role *string) (raw, cookieRole string, err error) {
	if token != nil && *token != "" {
		return *token, "", nil
	}
	if role == nil || *role == "" {
		return "", "", apperr.New(apperr.BadInput, "refreshToken or role is required")
	}
	if !session.ValidRole(*role) {
		return "", "", apperr.New(apperr.BadInput, "role must be owner, customer or admin")
	}
	return session.RefreshCookie(ctx, *role), *role, nil
}
