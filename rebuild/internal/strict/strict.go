// Package strict decodes JSON that must say exactly what its reader knows.
package strict

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// Decode refuses a key that is given twice or that v has no field for, spelt exactly, and anything after the value. It
// names every such key.
func Decode(raw []byte, v any) error {
	w := walker{d: json.NewDecoder(bytes.NewReader(raw))}
	w.d.UseNumber()
	if err := w.value(reflect.TypeOf(v).Elem(), "$"); err != nil {
		return fmt.Errorf("strict decode: %w", err)
	}
	if _, err := w.d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("strict decode: trailing data after the value")
	}
	if w.wrong != nil {
		return errors.Join(w.wrong...)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("strict decode: %w", err)
	}
	return nil
}

type walker struct {
	d     *json.Decoder
	wrong []error
}

func (w *walker) say(format string, a ...any) { w.wrong = append(w.wrong, fmt.Errorf(format, a...)) }

var own = reflect.TypeFor[json.Unmarshaler]()

// value reads one value of type t, nil for a value of no known type. A wrong type is left to the decoder.
func (w *walker) value(t reflect.Type, at string) error {
	token, err := w.d.Token()
	open, nested := token.(json.Delim)
	if err != nil || !nested {
		return err
	}
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t != nil && (t.Implements(own) || reflect.PointerTo(t).Implements(own) || (t.Kind() == reflect.Slice) != (open == '[')) {
		t = nil
	}
	seen := map[string]bool{}
	for i := 0; w.d.More(); i++ {
		inner, where := t, fmt.Sprintf("%s[%d]", at, i)
		if open == '{' {
			token, err := w.d.Token()
			if err != nil {
				return err
			}
			key, _ := token.(string)
			if seen[key] {
				w.say("%s: key %q is given twice", at, key)
			}
			seen[key], where = true, at+"."+key
			if t != nil && t.Kind() == reflect.Struct {
				if inner = field(t, key); inner == nil {
					w.say("%s: key %q is not a field of this object (keys are case-sensitive)", at, key)
				}
			}
		} else if t != nil {
			inner = t.Elem()
		}
		if err := w.value(inner, where); err != nil {
			return err
		}
	}
	_, err = w.d.Token()
	return err
}

// field finds the field a key names; one without a name in its tag goes by its Go name.
func field(t reflect.Type, key string) reflect.Type {
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == key || name == "" && f.Name == key {
			return f.Type
		}
	}
	return nil
}
