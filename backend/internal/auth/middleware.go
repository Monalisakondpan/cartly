package auth

import (
    "context"
    "net/http"
    "strings"
    "time"
)

type contextKey string

const UserContextKey contextKey = "user"

type UserContext struct {
    UserID string
    Role   string
}

// SessionCheck reports whether a token's account may still act: it exists,
// is not suspended, and its sessions were not cut off after issuedAt.
// A nil SessionCheck accepts every validly signed token.
type SessionCheck func(ctx context.Context, userID, role string, issuedAt time.Time) bool

func Middleware(secret string, check SessionCheck) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            authHeader := r.Header.Get("Authorization")


            if authHeader != "" {
                tokenString := strings.TrimPrefix(authHeader, "Bearer ")

                claims, err := ParseToken(tokenString, secret)
                if err == nil && claims.IssuedAt != nil &&
                    (check == nil || check(r.Context(), claims.UserID, claims.Role, claims.IssuedAt.Time)) {
                    userCtx := &UserContext {
                        UserID: claims.UserID,
                        Role:   claims.Role,
                    }
                    ctx := context.WithValue(r.Context(), UserContextKey, userCtx)
                    r = r.WithContext(ctx)
                 }
             }
             
             next.ServeHTTP(w, r)
        
         })
     }
}
   
func GetUserFromContext(ctx context.Context) *UserContext {
    user, ok := ctx.Value(UserContextKey).(*UserContext)
    if !ok {
        return nil
    }
     return user
}   