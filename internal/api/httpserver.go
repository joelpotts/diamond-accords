package api

import (
	"net/http"
	"time"
)

// Server timeouts (E5.5). Normal routes get all of them; stream routes lift
// the read and write deadlines for their request and set a deadline per
// write instead (SSE_WRITE_TIMEOUT).
const (
	ReadHeaderTimeout = 10 * time.Second
	ReadTimeout       = 30 * time.Second
	WriteTimeout      = RequestTimeout
	IdleTimeout       = 120 * time.Second
)

// NewHTTPServer returns the http.Server for the API on addr, with the
// timeouts above. Use it rather than a bare http.Server: the API relies on
// WriteTimeout for its normal routes' write deadline.
func NewHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: ReadHeaderTimeout,
		ReadTimeout:       ReadTimeout,
		WriteTimeout:      WriteTimeout,
		IdleTimeout:       IdleTimeout,
	}
}
