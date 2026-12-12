package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// TokenIssuer is written into every access token and required when parsing.
	TokenIssuer = "cartly"
	// AccessTokenTTL is how long a login token lasts before it must be refreshed.
	AccessTokenTTL = 15 * time.Minute
	// minSecretLength mirrors config.MinJWTSecretLength as a last line of defence.
	minSecretLength = 32
)

var (
	errWeakSecret   = errors.New("jwt secret is missing or too short")
	errUnknownRole  = errors.New("token has an unknown role")
	errMissingClaim = errors.New("token is missing its user id")
)

// validRoles are the only account types a token may carry.
var validRoles = map[string]bool{"owner": true, "customer": true, "admin": true}

type Claims struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

func GenerateToken(userID, role, secret string) (string, error) {
	if len(secret) < minSecretLength {
		return "", errWeakSecret
	}
	if !validRoles[role] {
		return "", errUnknownRole
	}
	now := time.Now()
	claims := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

// ParseToken verifies a login token. Besides the signature it requires:
//   - the HS256 algorithm, so a token can't pick a different or "none" algorithm
//   - an expiry time, so a token without one is not valid forever
//   - Cartly as the issuer
//   - a user id and one of the known roles
func ParseToken(tokenString, secret string) (*Claims, error) {
	if len(secret) < minSecretLength {
		return nil, errWeakSecret
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims,
		func(t *jwt.Token) (interface{}, error) { return []byte(secret), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(TokenIssuer),
	)
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}
	if claims.UserID == "" {
		return nil, errMissingClaim
	}
	if !validRoles[claims.Role] {
		return nil, errUnknownRole
	}
	return claims, nil
}

func GenerateRefreshToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
