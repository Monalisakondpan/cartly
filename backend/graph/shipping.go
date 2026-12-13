package graph

import (
	"regexp"
	"strings"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
)

var (
	// Digits with the usual separators, optionally starting with +.
	phonePattern = regexp.MustCompile(`^\+?[0-9][0-9 ()\-]{5,18}[0-9]$`)
	// Letters, digits, spaces and hyphens: fits postcodes worldwide
	// (e.g. 560001, SW1A 1AA, 10115, K1A-0B1).
	postalPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 \-]{1,10}[A-Za-z0-9]$`)
)

// validShipping trims a delivery address in place and checks every field.
// A clear message per field helps the buyer fix the form.
func validShipping(in *model.ShippingAddressInput) error {
	if in == nil {
		return apperr.New(apperr.BadInput, "a delivery address is required")
	}
	for _, f := range []struct {
		label string
		value *string
		max   int
	}{
		{"recipient name", &in.FullName, 100},
		{"address line 1", &in.Line1, 200},
		{"city", &in.City, 100},
		{"country", &in.Country, 100},
	} {
		if err := validName(f.label, f.value, f.max); err != nil {
			return err
		}
	}
	if in.Line2 != nil {
		line2 := strings.TrimSpace(*in.Line2)
		if line2 == "" {
			in.Line2 = nil
		} else {
			if err := validName("address line 2", &line2, 200); err != nil {
				return err
			}
			in.Line2 = &line2
		}
	}
	in.Phone = strings.TrimSpace(in.Phone)
	if !phonePattern.MatchString(in.Phone) {
		return apperr.New(apperr.BadInput, "phone must be a phone number of 7-20 digits, e.g. +91 98765 43210")
	}
	in.PostalCode = strings.ToUpper(strings.TrimSpace(in.PostalCode))
	if !postalPattern.MatchString(in.PostalCode) {
		return apperr.New(apperr.BadInput, "postal code must be 3-12 letters, digits, spaces or hyphens")
	}
	return nil
}
