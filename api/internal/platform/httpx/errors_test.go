package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type wantBody struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
	} `json:"error"`
}

func decodeErrorBody(t *testing.T, rec *httptest.ResponseRecorder) wantBody {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var b wantBody
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("body is not JSON: %v (%q)", err, rec.Body.String())
	}
	return b
}

func TestWriteError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		status     int
		code       string
		message    string
		fields     map[string]string
		rawMissing string // substring that must not appear in the body
	}{
		{
			name:    "validation with fields",
			err:     ValidationError{Message: "amount_cents is required", Fields: map[string]string{"amount_cents": "required"}},
			status:  http.StatusBadRequest,
			code:    "validation_failed",
			message: "amount_cents is required",
			fields:  map[string]string{"amount_cents": "required"},
		},
		{
			name:    "validation as pointer",
			err:     &ValidationError{Message: "bad"},
			status:  http.StatusBadRequest,
			code:    "validation_failed",
			message: "bad",
		},
		{
			name:    "wrapped validation with empty message",
			err:     fmt.Errorf("creating thing: %w", ValidationError{}),
			status:  http.StatusBadRequest,
			code:    "validation_failed",
			message: "validation failed",
		},
		{
			name:    "unauthenticated",
			err:     ErrUnauthenticated,
			status:  http.StatusUnauthorized,
			code:    "unauthenticated",
			message: "authentication required",
		},
		{
			name:    "forbidden",
			err:     ErrForbidden,
			status:  http.StatusForbidden,
			code:    "forbidden",
			message: "forbidden",
		},
		{
			name:    "wrapped not found",
			err:     fmt.Errorf("loading account: %w", ErrNotFound),
			status:  http.StatusNotFound,
			code:    "not_found",
			message: "not found",
		},
		{
			name:    "method not allowed",
			err:     ErrMethodNotAllowed,
			status:  http.StatusMethodNotAllowed,
			code:    "method_not_allowed",
			message: "method not allowed",
		},
		{
			name:    "conflict",
			err:     ErrConflict,
			status:  http.StatusConflict,
			code:    "conflict",
			message: "conflict",
		},
		{
			name:    "rate limited",
			err:     ErrRateLimited,
			status:  http.StatusTooManyRequests,
			code:    "rate_limited",
			message: "too many requests",
		},
		{
			name:    "custom message keeps the code",
			err:     WithMessage(ErrUnauthenticated, "invalid email or password"),
			status:  http.StatusUnauthorized,
			code:    "unauthenticated",
			message: "invalid email or password",
		},
		{
			name:    "wrapped custom message",
			err:     fmt.Errorf("logging in: %w", WithMessage(ErrRateLimited, "slow down")),
			status:  http.StatusTooManyRequests,
			code:    "rate_limited",
			message: "slow down",
		},
		{
			name:       "custom message on an unknown error stays internal",
			err:        WithMessage(errors.New("SQLSTATE 42P01"), "leaked"),
			status:     http.StatusInternalServerError,
			code:       "internal",
			message:    "internal server error",
			rawMissing: "leaked",
		},
		{
			name:       "unknown error hides details",
			err:        errors.New(`ERROR: relation "users" does not exist (SQLSTATE 42P01)`),
			status:     http.StatusInternalServerError,
			code:       "internal",
			message:    "internal server error",
			rawMissing: "SQLSTATE",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), tt.err)

			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			b := decodeErrorBody(t, rec)
			if b.Error.Code != tt.code {
				t.Errorf("code = %q, want %q", b.Error.Code, tt.code)
			}
			if b.Error.Message != tt.message {
				t.Errorf("message = %q, want %q", b.Error.Message, tt.message)
			}
			if !reflect.DeepEqual(b.Error.Fields, tt.fields) {
				t.Errorf("fields = %v, want %v", b.Error.Fields, tt.fields)
			}
			if tt.fields == nil && strings.Contains(rec.Body.String(), `"fields"`) {
				t.Errorf("body has a fields key when there are no fields: %s", rec.Body.String())
			}
			if tt.rawMissing != "" && strings.Contains(rec.Body.String(), tt.rawMissing) {
				t.Errorf("body leaks %q: %s", tt.rawMissing, rec.Body.String())
			}
		})
	}
}

func TestH(t *testing.T) {
	ok := H(func(w http.ResponseWriter, _ *http.Request) error {
		WriteJSON(w, http.StatusCreated, map[string]string{"id": "1"})
		return nil
	})
	rec := httptest.NewRecorder()
	ok(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusCreated || strings.TrimSpace(rec.Body.String()) != `{"id":"1"}` {
		t.Fatalf("ok handler: %d %s", rec.Code, rec.Body.String())
	}

	failing := H(func(http.ResponseWriter, *http.Request) error { return ErrNotFound })
	rec = httptest.NewRecorder()
	failing(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound || decodeErrorBody(t, rec).Error.Code != "not_found" {
		t.Fatalf("failing handler: %d %s", rec.Code, rec.Body.String())
	}
}
