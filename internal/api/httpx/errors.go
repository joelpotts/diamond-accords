// Package httpx holds the API's shared HTTP helpers: the JSON error format,
// JSON responses, query parsing and the request-scoped logger. Handlers and
// middleware use these so every response looks the same.
package httpx

import (
	"errors"
	"fmt"
	"net/http"
)

// Standard error codes (§14).
const (
	CodeBadRequest       = "bad_request"
	CodeUnauthorized     = "unauthorized"
	CodeForbidden        = "forbidden"
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeConflict         = "conflict"
	CodeUnavailable      = "unavailable"
	CodeInternal         = "internal"
)

// APIError is an error a client may see: its status, code and message are
// sent as is. Any other error becomes a 500 "internal" whose text is only
// logged.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

// Errorf builds an APIError.
func Errorf(status int, code, format string, args ...any) *APIError {
	return &APIError{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

// BadRequest is a 400 bad_request.
func BadRequest(format string, args ...any) *APIError {
	return Errorf(http.StatusBadRequest, CodeBadRequest, format, args...)
}

// NotFound is a 404 not_found.
func NotFound(format string, args ...any) *APIError {
	return Errorf(http.StatusNotFound, CodeNotFound, format, args...)
}

// Conflict is a 409 conflict.
func Conflict(format string, args ...any) *APIError {
	return Errorf(http.StatusConflict, CodeConflict, format, args...)
}

// Unavailable is a 503 unavailable.
func Unavailable(format string, args ...any) *APIError {
	return Errorf(http.StatusServiceUnavailable, CodeUnavailable, format, args...)
}

// ErrInternal is the body of every 500: the real error is logged, never sent.
var ErrInternal = &APIError{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "internal server error"}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WriteError sends err in the standard shape:
//
//	{"error":{"code":"not_found","message":"..."}}
//
// An *APIError (possibly wrapped) is sent as is. Anything else is logged
// with the request's logger and sent as a 500 "internal".
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var ae *APIError
	if !errors.As(err, &ae) {
		Logger(r.Context()).Error("internal error", "method", r.Method, "path", r.URL.Path, "err", err)
		ae = ErrInternal
	}
	WriteJSON(w, ae.Status, errorBody{errorDetail{ae.Code, ae.Message}})
}
