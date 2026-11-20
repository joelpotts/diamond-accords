//go:build embedspa

// Package web holds the built Vue app so the Go server can serve it (E14.3).
// Build the app first (npm run build-only), then
// go build -tags embedspa ./cmd/server. Without the tag the FS is empty, so
// plain go build and go test need no frontend build.
package web

import "embed"

// Dist is web/dist. The all: prefix keeps files that start with _ or . (some
// Vite chunks).
//
//go:embed all:dist
var Dist embed.FS

// Embedded says whether the app is in this binary.
const Embedded = true
