package settings

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ValidationError marks a setting value the server rejects outright, so route
// handlers can return a 400 instead of a generic 500.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

type numRange struct{ min, max float64 }

// numericRanges bounds the known numeric settings. The admin UI and the setup
// wizard already clamp most of these; this is the backend's own guard so a
// direct API call cannot persist a negative or absurd value.
var numericRanges = map[string]numRange{
	"security.sessionTimeout":   {1, 525600}, // minutes
	"security.refreshTokenDays": {1, 365},
	"security.maxLoginAttempts": {1, 20},
	"security.lockoutDuration":  {1, 525600}, // minutes
	"security.apiRateLimit":     {1, 1000000},
	"servers.defaultMemory":     {1, 1048576}, // MiB
	"servers.maxMemory":         {1, 1048576}, // MiB
	"servers.defaultDisk":       {1, 104857600},
	"servers.backupRetention":   {0, 36500},
}

var githubRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// validateSetting rejects clearly-invalid values for known keys. Unknown keys
// and keys without a rule pass through unchanged.
func validateSetting(key string, value any) error {
	if r, ok := numericRanges[key]; ok {
		n, ok := toNumber(value)
		if !ok {
			return &ValidationError{Msg: key + " must be a number"}
		}
		if n < r.min || n > r.max {
			return &ValidationError{Msg: fmt.Sprintf("%s must be between %g and %g", key, r.min, r.max)}
		}
	}

	if key == "aero.githubRepo" || (strings.HasPrefix(key, "plugins.") && strings.HasSuffix(key, ".githubRepo")) {
		s, ok := value.(string)
		if !ok {
			return &ValidationError{Msg: key + " must be a string"}
		}
		if s != "" && (!githubRepoRe.MatchString(s) || strings.Contains(s, "..")) {
			return &ValidationError{Msg: key + ` must be in "owner/repo" form`}
		}
	}

	return nil
}

// toNumber accepts JSON numbers (float64), native ints, and numeric strings
// (internal callers such as the setup wizard persist numbers as strings).
func toNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	default:
		return 0, false
	}
}
