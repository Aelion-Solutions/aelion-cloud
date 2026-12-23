// Package common holds tiny helpers shared by service packages.
package common

import "time"

// ISO formats a timestamp exactly like JavaScript's Date.toISOString():
// UTC with millisecond precision and a trailing Z.
func ISO(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// ISOPtr formats a nullable timestamp; nil stays nil.
func ISOPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := ISO(*t)
	return &s
}
