package middleware

import (
	"math"
	"strconv"
)

// SessionName is the name of the session cookie
const SessionName = "id-100-session"

// Session keys. The cookie only identifies the bag and the bag session it was issued in;
// everything else (player, city, quota) is read from the database on every request.
const (
	SessionKeyToken      = "token"
	SessionKeySessionNum = "session_number"
)

// GetSessionNumber safely converts a session value to int
func GetSessionNumber(v interface{}) (int, bool) {
	// Determine platform int bounds using strconv.IntSize
	bits := strconv.IntSize
	maxInt64 := int64(1<<(bits-1) - 1)
	minInt64 := -int64(1 << (bits - 1))

	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		if n >= minInt64 && n <= maxInt64 {
			return int(n), true
		}
		return 0, false
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		if math.Trunc(n) != n {
			return 0, false
		}
		// Ensure the float value fits in the platform int range before converting
		if n < float64(minInt64) || n > float64(maxInt64) {
			return 0, false
		}
		asInt64 := int64(n)
		return int(asInt64), true
	case string:
		if x, err := strconv.Atoi(n); err == nil {
			return x, true
		}
	}
	return 0, false
}
