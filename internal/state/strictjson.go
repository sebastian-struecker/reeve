package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// decodeStrict decodes JSON into v, refusing what encoding/json lets
// through: a key twice in one object (the last one wins there), a key not
// spelled as v's fields are (it matches without regard to case), an
// unknown key and anything after the value. So what reeve reads is what
// any other reader of the same bytes reads.
func decodeStrict(b []byte, v any) error {
	names := map[string]bool{}
	jsonNames(reflect.TypeOf(v), names)
	if err := checkKeys(json.NewDecoder(bytes.NewReader(b)), names); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("more follows the JSON value")
	}
	return nil
}

// jsonNames adds the JSON names of t's fields, and of the structs they
// hold, to names.
func jsonNames(t reflect.Type, names map[string]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || name == "-" || name == "" {
			continue
		}
		if !names[name] {
			names[name] = true
			jsonNames(f.Type, names)
		}
	}
}

// checkKeys walks one JSON value, refusing a repeated key in an object
// and a key names doesn't hold as it is spelled.
func checkKeys(dec *json.Decoder, names map[string]bool) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch tok {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := k.(string)
			if seen[key] || !names[key] {
				return fmt.Errorf("the key %q is repeated or not one reeve writes", key)
			}
			seen[key] = true
			if err := checkKeys(dec, names); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for dec.More() {
			if err := checkKeys(dec, names); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = dec.Token() // the closing } or ]
	return err
}
