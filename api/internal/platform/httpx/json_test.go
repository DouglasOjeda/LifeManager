package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	type payload struct {
		Name        string `json:"name"`
		AmountCents int64  `json:"amount_cents"`
	}
	tests := []struct {
		name      string
		body      string
		wantErr   string // empty means success
		wantField string // the one entry in Fields, if any
	}{
		{name: "valid", body: `{"name":"coffee","amount_cents":-450}`},
		{name: "empty body", body: ``, wantErr: "request body is required"},
		{name: "broken JSON", body: `{"name":`, wantErr: "request body is not valid JSON"},
		{name: "syntax error", body: `{name: 1}`, wantErr: "request body is not valid JSON"},
		{name: "unknown field", body: `{"name":"x","nope":1}`, wantErr: `unknown field "nope"`, wantField: "nope"},
		{name: "wrong type", body: `{"amount_cents":"12.50"}`, wantErr: "amount_cents has the wrong type", wantField: "amount_cents"},
		{name: "two objects", body: `{"name":"a"}{"name":"b"}`, wantErr: "request body must contain a single JSON object"},
		{name: "too large", body: `{"name":"` + strings.Repeat("a", MaxBodyBytes) + `"}`, wantErr: "request body must be at most 1048576 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			var p payload
			err := DecodeJSON(r, &p)

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("DecodeJSON: %v", err)
				}
				if p.Name != "coffee" || p.AmountCents != -450 {
					t.Fatalf("decoded %+v", p)
				}
				return
			}
			var ve ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("error %v is not a ValidationError", err)
			}
			if ve.Message != tt.wantErr {
				t.Fatalf("message = %q, want %q", ve.Message, tt.wantErr)
			}
			if tt.wantField == "" && len(ve.Fields) != 0 || tt.wantField != "" && (len(ve.Fields) != 1 || ve.Fields[tt.wantField] == "") {
				t.Errorf("fields = %v, want only %q", ve.Fields, tt.wantField)
			}
		})
	}
}
