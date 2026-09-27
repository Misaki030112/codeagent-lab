package calc

import (
	"encoding/json"
	"errors"
	"net/http"
)

// errZeroPrev is returned by PercentChange when prev is zero.
var errZeroPrev = errors.New("previous value cannot be zero")

// writeJSONError writes a structured APIError JSON body with the given HTTP status.
func writeJSONError(w http.ResponseWriter, code int, errCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(APIError{Code: errCode, Message: message})
}

// WarningsFromErrors converts a slice of parse errors into Warning values.
func WarningsFromErrors(errs []error) []Warning {
	if len(errs) == 0 {
		return nil
	}
	out := make([]Warning, len(errs))
	for i, e := range errs {
		out[i] = Warning{Message: e.Error()}
	}
	return out
}

// warningsFromErrors is the unexported alias used inside this package.
func warningsFromErrors(errs []error) []Warning {
	return WarningsFromErrors(errs)
}

// ParseDuration converts a window-size string (e.g. "5m", "1h", "30s") to
// nanoseconds. Returns (0, false) for unrecognised formats.
func ParseDuration(s string) (int64, bool) {
	if len(s) < 2 {
		return 0, false
	}
	unit := s[len(s)-1]
	var mult int64
	switch unit {
	case 's':
		mult = 1
	case 'm':
		mult = 60
	case 'h':
		mult = 3600
	default:
		return 0, false
	}
	var n int64
	for _, c := range s[:len(s)-1] {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	if n <= 0 {
		return 0, false
	}
	return n * mult * int64(1e9), true
}
