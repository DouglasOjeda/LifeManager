// Package httpx holds HTTP helpers shared by every handler: JSON in and out,
// the error shape from ARCHITECTURE.md, the error returning handler adapter,
// and platform middleware.
package httpx

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

// Sentinel errors. Services return these (wrapped is fine) and WriteError
// turns them into the matching status and code.
var (
	ErrUnauthenticated  = errors.New("unauthenticated")
	ErrForbidden        = errors.New("forbidden")
	ErrNotFound         = errors.New("not found")
	ErrMethodNotAllowed = errors.New("method not allowed")
	ErrConflict         = errors.New("conflict")
	ErrRateLimited      = errors.New("rate limited")
)

// messageError gives a sentinel error a client facing message other than
// the default one for its code.
type messageError struct {
	err error
	msg string
}

func (e messageError) Error() string { return e.msg }
func (e messageError) Unwrap() error { return e.err }

// WithMessage returns err with msg as the message WriteError sends, for
// example WithMessage(ErrUnauthenticated, "invalid email or password").
// The status and code still come from err. It has no effect on errors that
// become a 500, so internals still never reach the client.
func WithMessage(err error, msg string) error {
	return messageError{err: err, msg: msg}
}

// ValidationError is a 400. Message is shown to the user; Fields maps a JSON
// field name to what is wrong with it.
type ValidationError struct {
	Message string
	Fields  map[string]string
}

func (e ValidationError) Error() string { return "validation failed: " + e.Message }

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// WriteError writes err in the API error shape. Known errors map to their
// status; anything else is logged with the request id and becomes a generic
// 500 so SQL errors and internals never reach the client.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var ve ValidationError
	var vp *ValidationError
	var me messageError
	msg := func(def string) string {
		if errors.As(err, &me) {
			return me.msg
		}
		return def
	}
	switch {
	case errors.As(err, &ve):
		writeValidation(w, ve)
	case errors.As(err, &vp) && vp != nil:
		writeValidation(w, *vp)
	case errors.Is(err, ErrUnauthenticated):
		writeErrorBody(w, http.StatusUnauthorized, "unauthenticated", msg("authentication required"), nil)
	case errors.Is(err, ErrForbidden):
		writeErrorBody(w, http.StatusForbidden, "forbidden", msg("forbidden"), nil)
	case errors.Is(err, ErrNotFound):
		writeErrorBody(w, http.StatusNotFound, "not_found", msg("not found"), nil)
	case errors.Is(err, ErrMethodNotAllowed):
		writeErrorBody(w, http.StatusMethodNotAllowed, "method_not_allowed", msg("method not allowed"), nil)
	case errors.Is(err, ErrConflict):
		writeErrorBody(w, http.StatusConflict, "conflict", msg("conflict"), nil)
	case errors.Is(err, ErrRateLimited):
		writeErrorBody(w, http.StatusTooManyRequests, "rate_limited", msg("too many requests"), nil)
	default:
		slog.ErrorContext(r.Context(), "request failed",
			"err", err,
			"request_id", middleware.GetReqID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
		)
		writeInternal(w)
	}
}

func writeValidation(w http.ResponseWriter, ve ValidationError) {
	msg := ve.Message
	if msg == "" {
		msg = "validation failed"
	}
	writeErrorBody(w, http.StatusBadRequest, "validation_failed", msg, ve.Fields)
}

func writeInternal(w http.ResponseWriter) {
	writeErrorBody(w, http.StatusInternalServerError, "internal", "internal server error", nil)
}

func writeErrorBody(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	WriteJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message, Fields: fields}})
}
