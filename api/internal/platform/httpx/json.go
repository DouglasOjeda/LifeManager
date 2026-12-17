package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// MaxBodyBytes is the largest request body DecodeJSON accepts.
const MaxBodyBytes = 1 << 20 // 1 MB

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status is already sent, so all we can do is log.
		slog.Error("writing JSON response", "err", err)
	}
}

// HandlerFunc is an http handler that returns an error instead of writing
// it. Wrap it with H.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// H adapts a HandlerFunc to http.HandlerFunc, writing any returned error
// with WriteError. Handlers can then just `return err`.
func H(f HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := f(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

// DecodeJSON reads one JSON object from the request body into dst. The body
// is limited to MaxBodyBytes and unknown fields are rejected. Every failure
// is a ValidationError with a message safe to show the client. When the
// problem is one field (unknown, or the wrong type), Fields names it too.
func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return ValidationError{Message: "request body must contain a single JSON object"}
	}
	return nil
}

func decodeError(err error) ValidationError {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var maxErr *http.MaxBytesError
	msg := func(m string) ValidationError { return ValidationError{Message: m} }
	switch {
	case errors.Is(err, io.EOF):
		return msg("request body is required")
	case errors.As(err, &maxErr):
		return msg(fmt.Sprintf("request body must be at most %d bytes", maxErr.Limit))
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		return msg("request body is not valid JSON")
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return ValidationError{
			Message: fmt.Sprintf("%s has the wrong type", typeErr.Field),
			Fields:  map[string]string{typeErr.Field: "wrong type"},
		}
	case errors.As(err, &typeErr):
		return msg("request body has the wrong type")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		// encoding/json has no typed error for this one.
		quoted := strings.TrimPrefix(err.Error(), "json: unknown field ")
		ve := msg("unknown field " + quoted)
		if name, uerr := strconv.Unquote(quoted); uerr == nil {
			ve.Fields = map[string]string{name: "unknown field"}
		}
		return ve
	default:
		return msg("request body is not valid JSON")
	}
}
