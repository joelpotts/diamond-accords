//go:build !embedspa

// Package web holds the built Vue app so the Go server can serve it (E14.3).
// Without the embedspa build tag the FS is empty, so plain go build and go
// test need no frontend build; see embed.go.
package web

import "embed"

// Dist is empty in this build.
var Dist embed.FS

// Embedded says whether the app is in this binary.
const Embedded = false
