// Package api is the HTTP API: routes, handlers and DTOs, under /api/v1.
//
// New builds the handler. Shared pieces live in subpackages: httpx (the
// JSON error format, WriteJSON, query parsing, the request logger) and
// middleware (Recover, RequestID, Logger, RequireAdmin). See New for the
// route conventions later stories follow.
package api
