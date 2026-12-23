package store

import "github.com/nrednav/cuid2"

// NewID generates a collision-resistant opaque id (cuid2), matching the
// id style of the previous Prisma layer. IDs are opaque strings to clients.
func NewID() string {
	return cuid2.Generate()
}
