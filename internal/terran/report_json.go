package terran

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"unicode/utf8"
)

// DecodeObject rejects ambiguous input at the reporter and MCP boundaries.
// In particular encoding/json alone accepts null for a selection and merges
// repeated fields, either of which could broaden a request to the whole fleet.
func DecodeObject(data []byte, dst any) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' || !utf8.Valid(data) {
		return errors.New("invalid object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if !validValue(dec, reflect.TypeOf(dst), 0) {
		return errors.New("invalid object")
	}
	return decodeStrict(data, dst)
}

func validValue(dec *json.Decoder, t reflect.Type, depth int) bool {
	if depth > 32 {
		return false
	}
	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// The next layer validates raw parameters with its own schema. Rejecting
	// them here would lose the enclosing JSON-RPC request ID.
	if t == reflect.TypeFor[json.RawMessage]() {
		var raw json.RawMessage
		return dec.Decode(&raw) == nil
	}
	v, err := dec.Token()
	if err != nil || v == nil {
		return false
	}
	switch v {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			key, ok := k.(string)
			if err != nil || !ok || seen[key] {
				return false
			}
			seen[key] = true
			var child reflect.Type
			if t != nil && t.Kind() == reflect.Struct {
				for i := 0; i < t.NumField(); i++ {
					f := t.Field(i)
					tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
					if key == tag && tag != "" && tag != "-" {
						child = f.Type
						break
					}
				}
				if child == nil {
					return false
				}
			}
			if !validValue(dec, child, depth+1) {
				return false
			}
		}
		_, err = dec.Token()
	case json.Delim('['):
		var elem reflect.Type
		if t != nil && t.Kind() == reflect.Slice {
			elem = t.Elem()
		}
		for dec.More() {
			if !validValue(dec, elem, depth+1) {
				return false
			}
		}
		_, err = dec.Token()
	}
	return err == nil
}
