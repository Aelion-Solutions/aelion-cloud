package common

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Validation limits ported from services/common/validators.ts.
const (
	MinPasswordLength = 8
	MaxUsernameLength = 64
	MaxNameLength     = 255
	MaxHostnameLength = 255
	MaxLabelLength    = 63
)

var (
	usernameRegex   = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
	emailRegex      = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9.+_-]*[a-zA-Z0-9])?@[^\s@]+\.[^\s@]+$`)
	ipv4Regex       = regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)
	ipv6Regex       = regexp.MustCompile(`^([0-9a-fA-F]{0,4}:)*[0-9a-fA-F]{0,4}$|^::$|^::1$|^([0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}$`)
	labelRegex      = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)
	labelCharRegex  = regexp.MustCompile(`^[a-zA-Z0-9]$`)
	doubleColonSubs = regexp.MustCompile(`::`)
)

// ValidationResult mirrors the TS ValidationResult.
type ValidationResult struct {
	Valid bool
	Error string
}

func validationOk() ValidationResult { return ValidationResult{Valid: true} }

func validationError(msg string) ValidationResult { return ValidationResult{Error: msg} }

// ValidateRequired ports validateRequired.
func ValidateRequired(value, fieldName string) ValidationResult {
	if strings.TrimSpace(value) == "" {
		return validationError(fieldName + " is required")
	}
	return validationOk()
}

// ValidateMaxLength ports validateMaxLength.
func ValidateMaxLength(value string, maxLength int, fieldName string) ValidationResult {
	if len(value) > maxLength {
		return validationError(fmt.Sprintf("%s must not exceed %d characters", fieldName, maxLength))
	}
	return validationOk()
}

// HasControlChars reports whether s contains any control character. A NUL byte
// in particular makes Postgres text columns fail the insert with a raw driver
// error, so names are rejected up front with a clean validation message.
func HasControlChars(s string) bool {
	for _, c := range s {
		if unicode.IsControl(c) {
			return true
		}
	}
	return false
}

// ValidateUsername ports validateUsername.
func ValidateUsername(username string) ValidationResult {
	if r := ValidateRequired(username, "Username"); !r.Valid {
		return r
	}
	if r := ValidateMaxLength(username, MaxUsernameLength, "Username"); !r.Valid {
		return r
	}
	if !usernameRegex.MatchString(username) {
		return validationError("Username must contain only letters, numbers, and underscores")
	}
	return validationOk()
}

// ValidateEmail ports validateEmail.
func ValidateEmail(email string) ValidationResult {
	if r := ValidateRequired(email, "Email"); !r.Valid {
		return r
	}
	if !emailRegex.MatchString(email) {
		return validationError("Invalid email format")
	}
	return validationOk()
}

// ValidatePassword ports validatePassword.
func ValidatePassword(password string) ValidationResult {
	if len(password) < MinPasswordLength {
		return validationError(fmt.Sprintf("Password must be at least %d characters", MinPasswordLength))
	}
	return validationOk()
}

// ValidateName ports validateName.
func ValidateName(name, fieldName string) ValidationResult {
	if fieldName == "" {
		fieldName = "Name"
	}
	if r := ValidateRequired(name, fieldName); !r.Valid {
		return r
	}
	if r := ValidateMaxLength(name, MaxNameLength, fieldName); !r.Valid {
		return r
	}
	if HasControlChars(name) {
		return validationError(fieldName + " contains invalid control characters")
	}
	return validationOk()
}

// ValidateHostname ports validateHostname (RFC 1035 labels, IPv4/IPv6, localhost).
func ValidateHostname(hostname string) ValidationResult {
	if r := ValidateRequired(hostname, "Hostname"); !r.Valid {
		return r
	}
	if len(hostname) > MaxHostnameLength {
		return validationError(fmt.Sprintf("Hostname must not exceed %d characters", MaxHostnameLength))
	}
	if hostname == "localhost" {
		return validationOk()
	}
	if ipv4Regex.MatchString(hostname) {
		for _, part := range strings.Split(hostname, ".") {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 || n > 255 {
				return validationError("Invalid IPv4 address")
			}
		}
		return validationOk()
	}
	if strings.Contains(hostname, "/") || strings.Count(hostname, ":") == 1 {
		return validationError("Enter only the IP address or hostname, without http://, port or path")
	}
	if strings.Contains(hostname, ":") {
		if len(doubleColonSubs.FindAllString(hostname, -1)) > 1 {
			return validationError("Invalid IPv6 address")
		}
		if ipv6Regex.MatchString(hostname) {
			return validationOk()
		}
		return validationError("Invalid IPv6 address")
	}
	for _, label := range strings.Split(hostname, ".") {
		if len(label) > MaxLabelLength {
			return validationError(fmt.Sprintf("Hostname label must not exceed %d characters", MaxLabelLength))
		}
		if label == "" {
			return validationError("Invalid hostname format")
		}
		if !labelRegex.MatchString(label) && !labelCharRegex.MatchString(label) {
			return validationError("Invalid hostname format")
		}
	}
	return validationOk()
}
