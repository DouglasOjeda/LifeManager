package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOptional(t *testing.T) {
	t.Parallel()
	type body struct {
		Name Optional[string] `json:"name"`
		N    Optional[int32]  `json:"n"`
	}
	tests := []struct {
		in       string
		wantName Optional[string]
		wantN    Optional[int32]
		wantErr  bool
	}{
		{in: `{}`},
		{in: `{"name":null}`, wantName: Optional[string]{Set: true, Null: true}},
		{in: `{"name":"x","n":3}`, wantName: Optional[string]{Set: true, Value: "x"}, wantN: Optional[int32]{Set: true, Value: 3}},
		{in: `{"name":""}`, wantName: Optional[string]{Set: true}},
		{in: `{"n":"3"}`, wantErr: true},
		{in: `{"n":null,"name":"x"}`, wantName: Optional[string]{Set: true, Value: "x"}, wantN: Optional[int32]{Set: true, Null: true}},
		{in: `{"name":"x","n":3000000000}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			var b body
			err := json.Unmarshal([]byte(tt.in), &b)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if b.Name != tt.wantName || b.N != tt.wantN {
				t.Errorf("got name %+v n %+v, want %+v %+v", b.Name, b.N, tt.wantName, tt.wantN)
			}
		})
	}
}

// A wrong type inside an Optional names the field, the same as a plain
// field does.
func TestOptionalWrongTypeNamesField(t *testing.T) {
	t.Parallel()
	type body struct {
		Name      Optional[string] `json:"name"`
		SortOrder Optional[int32]  `json:"sort_order"`
		Plain     int32            `json:"plain"`
	}
	tests := map[string]string{
		`{"sort_order":3000000000}`:     "sort_order has the wrong type",
		`{"sort_order":"1"}`:            "sort_order has the wrong type",
		`{"name":"x","sort_order":1.5}`: "sort_order has the wrong type",
		`{"name":5}`:                    "name has the wrong type",
		`{"plain":3000000000}`:          "plain has the wrong type",
		`{"sort_order":}`:               "request body is not valid JSON",
		`{"sort_order":1,"other":true}`: `unknown field "other"`,
	}
	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(in))
			var b body
			var ve ValidationError
			if err := DecodeJSON(r, &b); !errors.As(err, &ve) {
				t.Fatalf("DecodeJSON error = %v, want a ValidationError", err)
			}
			if ve.Message != want {
				t.Errorf("message = %q, want %q", ve.Message, want)
			}
		})
	}
}
