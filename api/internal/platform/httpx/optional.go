package httpx

import (
	"bytes"
	"encoding/json"
)

// Optional is a JSON field for PATCH bodies that tells apart a field that is
// missing (Set false), sent as null (Set true, Null true) and sent with a
// value (Set true, Value holds it).
type Optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON runs only when the field is present in the body, so Set is
// true exactly when the client sent it.
func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}
