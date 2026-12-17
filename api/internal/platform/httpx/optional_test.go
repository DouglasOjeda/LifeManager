package httpx

import (
	"encoding/json"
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
