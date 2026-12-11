package middleware

import (
	"math"
	"testing"
)

func TestGetSessionNumber(t *testing.T) {
	// simple int
	if n, ok := GetSessionNumber(5); !ok || n != 5 {
		t.Fatalf("expected 5, got %v (ok=%v)", n, ok)
	}

	// int64 within platform bounds
	if n, ok := GetSessionNumber(int64(7)); !ok || n != 7 {
		t.Fatalf("expected 7, got %v (ok=%v)", n, ok)
	}

	// string numeric
	if n, ok := GetSessionNumber("9"); !ok || n != 9 {
		t.Fatalf("expected 9, got %v (ok=%v)", n, ok)
	}

	// non-numeric string
	if _, ok := GetSessionNumber("notint"); ok {
		t.Fatalf("expected parse failure")
	}

	// float64 integral
	if n, ok := GetSessionNumber(9876.0); !ok || n != 9876 {
		t.Fatalf("float64 integral failed: got %v (ok=%v)", n, ok)
	}

	// float64 fractional should fail
	if _, ok := GetSessionNumber(3.14); ok {
		t.Fatalf("float64 fractional should fail")
	}

	// float64 NaN/Inf should fail
	if _, ok := GetSessionNumber(math.NaN()); ok {
		t.Fatalf("float64 NaN should fail")
	}
	if _, ok := GetSessionNumber(math.Inf(1)); ok {
		t.Fatalf("float64 Inf should fail")
	}

	// sanity: very large float that won't fit in platform int should fail
	if _, ok := GetSessionNumber(1e20); ok {
		t.Fatalf("too-large float64 should fail")
	}
}
