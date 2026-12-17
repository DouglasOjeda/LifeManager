package httpx

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
)

// Optional is a JSON field for PATCH bodies that tells apart a field that is
// missing (Set false), sent as null (Set true, Null true) and sent with a
// value (Set true, Value holds it).
type Optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSONFrom decodes the value from the same decoder as the outer
// object, so a wrong type is reported with the field name ("sort_order has
// the wrong type"). On Go 1.27 encoding/json runs on json v2, which passes
// errors from an UnmarshalJSON method through unchanged, without the field.
//
// It runs only when the field is present in the body, so Set is true
// exactly when the client sent it.
func (o *Optional[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	o.Set = true
	if dec.PeekKind() == 'n' {
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		o.Null = true
		return nil
	}
	return jsonv2.UnmarshalDecode(dec, &o.Value)
}
