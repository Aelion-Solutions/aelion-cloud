package ui

import "embed"

// Dist is the embedded Next.js static export (or the placeholder page).
//
//go:embed all:dist
var Dist embed.FS
