package money

import (
	"math"
	"testing"
)

func TestFromFloat(t *testing.T) {
	ok := map[float64]Cents{0: 0, 0.01: 1, 19.99: 1999, 0.1: 10, 99999999.99: Max, 1234.5: 123450}
	for in, want := range ok {
		if got, err := FromFloat(in); err != nil || got != want {
			t.Errorf("FromFloat(%v) = %v, %v; want %v", in, got, err, want)
		}
	}
	bad := map[float64]error{-0.01: ErrNegative, 19.999: ErrPrecision, 0.001: ErrPrecision, 100000000: ErrTooLarge, math.NaN(): ErrInvalid, math.Inf(1): ErrInvalid}
	for in, want := range bad {
		if _, err := FromFloat(in); err != want {
			t.Errorf("FromFloat(%v): want %v, got %v", in, want, err)
		}
	}
}

func TestParse(t *testing.T) {
	ok := map[string]Cents{"19.99": 1999, "5": 500, "5.5": 550, "0.00": 0, "99999999.99": Max}
	for in, want := range ok {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "1.234", "-1.00", ".5", "1e3"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) should fail", in)
		}
	}
}

func TestSumIsExact(t *testing.T) {
	// The float bug this package exists for: 0.1 + 0.2 != 0.3.
	if 0.1+0.2 == 0.3 {
		t.Skip("float arithmetic changed?")
	}
	a, _ := FromFloat(0.1)
	b, _ := FromFloat(0.2)
	sum, _ := a.Add(b)
	if sum.String() != "0.30" {
		t.Errorf("0.10 + 0.20 = %s", sum)
	}
	// 3 x 19.99 + 0.01 must be exactly 59.98.
	line, _ := Cents(1999).Mul(3)
	total, _ := line.Add(1)
	if total.String() != "59.98" {
		t.Errorf("got %s", total)
	}
}

func TestOverflow(t *testing.T) {
	if _, err := Max.Mul(2); err != ErrTooLarge {
		t.Errorf("Mul overflow: %v", err)
	}
	if _, err := Max.Add(1); err != ErrTooLarge {
		t.Errorf("Add overflow: %v", err)
	}
	if _, err := Cents(100).Mul(-1); err != ErrNegative {
		t.Errorf("negative quantity: %v", err)
	}
}
