package auth

import (
	"unicode"

	"golang.org/x/crypto/bcrypt"

	"cartly/backend/internal/apperr"
)

const (
	MinPasswordLength = 8
	// bcrypt only uses the first 72 bytes of a password. Anything longer
	// would be silently cut, so it is rejected instead.
	MaxPasswordBytes = 72
)

// ValidatePassword enforces the password policy on the server. The web form
// checks the same rules, but the API can be called directly, so the server
// must not rely on the browser.
func ValidatePassword(password string) error {
	if len(password) < MinPasswordLength {
		return apperr.New(apperr.BadInput, "password must be at least 8 characters")
	}
	if len(password) > MaxPasswordBytes {
		return apperr.New(apperr.BadInput, "password must be 72 characters or fewer")
	}
	var upper, lower, digit, special bool
	for _, c := range password {
		switch {
		case unicode.IsUpper(c):
			upper = true
		case unicode.IsLower(c):
			lower = true
		case unicode.IsDigit(c):
			digit = true
		default:
			special = true
		}
	}
	switch {
	case !upper:
		return apperr.New(apperr.BadInput, "password must contain an uppercase letter")
	case !lower:
		return apperr.New(apperr.BadInput, "password must contain a lowercase letter")
	case !digit:
		return apperr.New(apperr.BadInput, "password must contain a number")
	case !special:
		return apperr.New(apperr.BadInput, "password must contain a special character")
	}
	return nil
}

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

func CheckPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}
