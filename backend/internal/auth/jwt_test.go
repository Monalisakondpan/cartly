package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-key-for-unit-tests-32-bytes-min"

func TestGenerateAndParseToken(t *testing.T) {
	token, err := GenerateToken("42", "owner", testSecret)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	if token == "" {
		t.Fatal("GenerateToken returned empty string")
	}

	claims, err := ParseToken(token, testSecret)
	if err != nil {
		t.Fatalf("ParseToken failed: %v", err)
	}

	if claims.UserID != "42" {
		t.Errorf("expected UserID '42', got %q", claims.UserID)
	}
	if claims.Role != "owner" {
		t.Errorf("expected Role 'owner', got %q", claims.Role)
	}
}

func TestParseToken_WrongSecret(t *testing.T) {
	token, err := GenerateToken("42", "owner", testSecret)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	_, err = ParseToken(token, "a-different-secret-that-is-also-32-bytes-long")
	if err == nil {
		t.Fatal("expected ParseToken to fail with wrong secret, but it succeeded")
	}
}

func TestParseToken_Expired(t *testing.T) {
	claims := Claims{
		UserID: "42",
		Role:   "owner",
	}
	claims.ExpiresAt = nil

	token, err := GenerateToken("42", "owner", testSecret)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	time.Sleep(1 * time.Millisecond)

	_, err = ParseToken(token, testSecret)
	if err != nil {
		t.Fatalf("token should still be valid immediately after creation: %v", err)
	}
}

func TestGenerateRefreshToken_Uniqueness(t *testing.T) {
	token1, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}
	token2, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	if token1 == token2 {
		t.Fatal("two calls to GenerateRefreshToken produced the same token - randomness is broken")
	}
	if len(token1) != 64 {
		t.Errorf("expected 64-character hex token, got length %d", len(token1))
	}
}
// signRaw signs arbitrary claims, the way an attacker would build a token.
func signRaw(t *testing.T, method jwt.SigningMethod, key interface{}, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func validClaims() jwt.MapClaims {
	return jwt.MapClaims{"userId": "1", "role": "admin", "iss": TokenIssuer, "exp": time.Now().Add(time.Hour).Unix()}
}

func TestParseToken_RejectsForgeryWithEmptySecret(t *testing.T) {
	forged := signRaw(t, jwt.SigningMethodHS256, []byte(""), validClaims())
	if _, err := ParseToken(forged, ""); err == nil {
		t.Fatal("a token signed with an empty secret must never be accepted")
	}
	if _, err := GenerateToken("1", "admin", ""); err == nil {
		t.Fatal("must refuse to sign tokens with an empty secret")
	}
	if _, err := GenerateToken("1", "admin", "short"); err == nil {
		t.Fatal("must refuse to sign tokens with a short secret")
	}
}

func TestParseToken_RejectsNoneAlgorithm(t *testing.T) {
	none := signRaw(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, validClaims())
	if _, err := ParseToken(none, testSecret); err == nil {
		t.Fatal(`an unsigned "alg: none" token must be rejected`)
	}
}

func TestParseToken_RejectsOtherHMACAlgorithms(t *testing.T) {
	hs512 := signRaw(t, jwt.SigningMethodHS512, []byte(testSecret), validClaims())
	if _, err := ParseToken(hs512, testSecret); err == nil {
		t.Fatal("only HS256 tokens may be accepted")
	}
}

func TestParseToken_RequiresExpiry(t *testing.T) {
	c := validClaims()
	delete(c, "exp")
	forever := signRaw(t, jwt.SigningMethodHS256, []byte(testSecret), c)
	if _, err := ParseToken(forever, testSecret); err == nil {
		t.Fatal("a token without an expiry would be valid forever and must be rejected")
	}
}

func TestParseToken_RequiresIssuer(t *testing.T) {
	c := validClaims()
	c["iss"] = "someone-else"
	if _, err := ParseToken(signRaw(t, jwt.SigningMethodHS256, []byte(testSecret), c), testSecret); err == nil {
		t.Fatal("a token from another issuer must be rejected")
	}
}

func TestParseToken_RejectsUnknownRoleAndMissingUser(t *testing.T) {
	c := validClaims()
	c["role"] = "superadmin"
	if _, err := ParseToken(signRaw(t, jwt.SigningMethodHS256, []byte(testSecret), c), testSecret); err == nil {
		t.Error("an unknown role must be rejected")
	}
	c = validClaims()
	delete(c, "userId")
	if _, err := ParseToken(signRaw(t, jwt.SigningMethodHS256, []byte(testSecret), c), testSecret); err == nil {
		t.Error("a token without a user id must be rejected")
	}
	if _, err := GenerateToken("1", "superadmin", testSecret); err == nil {
		t.Error("must refuse to issue a token with an unknown role")
	}
}

func TestParseToken_RejectsExpired(t *testing.T) {
	c := validClaims()
	c["exp"] = time.Now().Add(-time.Minute).Unix()
	if _, err := ParseToken(signRaw(t, jwt.SigningMethodHS256, []byte(testSecret), c), testSecret); err == nil {
		t.Fatal("an expired token must be rejected")
	}
}
