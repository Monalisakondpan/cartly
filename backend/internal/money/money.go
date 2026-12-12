// Package money handles prices as whole cents (int64), never as float64.
//
// Floats cannot represent most decimal amounts exactly (0.1 + 0.2 is
// 0.30000000000000004), so adding them up drifts. Postgres stores prices as
// NUMERIC(10,2); this package moves between that and exact integer cents.
package money

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Cents is an amount of money in the smallest currency unit.
type Cents int64

// Max is the largest amount NUMERIC(10,2) can hold: 99,999,999.99.
const Max Cents = 9_999_999_999

var (
	ErrNegative  = errors.New("amount cannot be negative")
	ErrTooLarge  = errors.New("amount is too large")
	ErrPrecision = errors.New("amount can have at most 2 decimal places")
	ErrInvalid   = errors.New("amount is not a valid number")
)

// FromFloat converts an API amount such as 19.99 to cents. It rejects
// amounts with more than two decimals instead of silently rounding them.
func FromFloat(f float64) (Cents, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, ErrInvalid
	}
	if f < 0 {
		return 0, ErrNegative
	}
	scaled := f * 100
	rounded := math.Round(scaled)
	// 19.99*100 is 1998.9999999999998 in float64; allow that tiny error,
	// but not a real third decimal like 19.999.
	if math.Abs(scaled-rounded) > 1e-6 {
		return 0, ErrPrecision
	}
	if rounded > float64(Max) {
		return 0, ErrTooLarge
	}
	return Cents(rounded), nil
}

// Parse reads a NUMERIC value as text from Postgres, e.g. "19.99" or "5".
// Parsing the text avoids ever passing the amount through a float.
func Parse(s string) (Cents, error) {
	s = strings.TrimSpace(s)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 {
		return 0, ErrInvalid
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, ErrInvalid
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, ErrInvalid
	}
	if w > int64(Max)/100 {
		return 0, ErrTooLarge
	}
	c := Cents(w*100 + f)
	if neg {
		return 0, ErrNegative
	}
	return c, nil
}

// Mul multiplies a price by a quantity, failing on overflow past Max.
func (c Cents) Mul(qty int64) (Cents, error) {
	if qty < 0 {
		return 0, ErrNegative
	}
	if qty != 0 && c > Max/Cents(qty) {
		return 0, ErrTooLarge
	}
	return c * Cents(qty), nil
}

// Add adds two amounts, failing past Max.
func (c Cents) Add(o Cents) (Cents, error) {
	if c > Max-o {
		return 0, ErrTooLarge
	}
	return c + o, nil
}

// String formats for Postgres NUMERIC, e.g. "19.99". Postgres converts the
// text to NUMERIC exactly.
func (c Cents) String() string {
	return fmt.Sprintf("%d.%02d", c/100, c%100)
}

// Float is for the GraphQL API, whose price fields are Float. A NUMERIC(10,2)
// value always round-trips through float64 to the same two decimals.
func (c Cents) Float() float64 {
	return float64(c) / 100
}
