package deskkit

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

func visibilities(register string) func(ForgeRepo) (string, error) {
	return func(r ForgeRepo) (string, error) {
		switch slug := r.Slug(); slug {
		case "example-org/register":
			return register, nil
		case "example-org/open":
			return "public", nil
		case "example-org/closed":
			return "private", nil
		case "example-org/inside":
			return "internal", nil
		case "example-org/odd":
			return "public-ish", nil
		}
		return "", errors.New("not found")
	}
}

func TestHideReferences(t *testing.T) {
	const w = WithheldRef
	for in, want := range map[string]string{
		"#7":                                         "#7",
		"example-org/register#7":                     "example-org/register#7",
		"Example-Org/Open#7":                         "Example-Org/Open#7",
		"example-org/closed#7":                       w,
		"example-org/inside#7":                       w,
		"example-org/odd#7":                          w,
		"example-org/unread#7":                       w,
		"group/part/project!7":                       w,
		"example-org/closed":                         w,
		"example-org/open":                           "example-org/open",
		"example-org/closed@0123456":                 w,
		"https://github.com/example-org/open/pull/7": "https://github.com/example-org/open/pull/7",
		"https://github.com/example-org/closed":      w,
		"https://github.com/example-org/closed/issues/7#issuecomment-1":   w,
		"https://git.example.com/group/part/project/-/merge_requests/7":   w,
		"https://git.example.com/example-org/closed/actions/runs/7":       w,
		"https://docs.example.com/guide/start":                            "https://docs.example.com/guide/start",
		"example-stream/14":                                               "example-stream/14",
		"docs/streams/example-stream/brief-14-stub.md":                    "docs/streams/example-stream/brief-14-stub.md",
		"waits for example-org/closed#7 (see example-org/open#8), <soon>": "waits for " + w + " (see example-org/open#8), <soon>",
	} {
		raw, err := json.Marshal(map[string]any{"example-org/closed#1": []any{map[string]any{"any name": in}}, "n": 1})
		if err != nil {
			t.Fatal(err)
		}
		out, err := HideReferences(raw, "example-org/register", visibilities("public"))
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		if s := got["example-org/closed#1"].([]any)[0].(map[string]any)["any name"]; s != want {
			t.Errorf("%s: got %s, want %s", in, s, want)
		}
		if in == want && string(out) != string(raw) {
			t.Errorf("%s: the bytes changed though nothing was hidden", in)
		}
		if kept, err := HideReferences(raw, "example-org/register", visibilities("private")); err != nil || string(kept) != string(raw) {
			t.Errorf("%s: a private register got %s, %v", in, kept, err)
		}
	}
	if _, err := HideReferences([]byte(`"example-org/closed#7"`), "example-org/unread", visibilities("")); err == nil {
		t.Error("a register whose visibility cannot be read was written to")
	}
}

// fill puts text into every string that v can hold.
func fill(v reflect.Value, text string) {
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), text)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), text)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() && v.Type() != reflect.TypeFor[time.Time]() {
				fill(v.Field(i), text)
			}
		}
	case reflect.String:
		v.SetString(text)
	}
}

func TestNoFieldOfAnEventNamesAHiddenRepository(t *testing.T) {
	var e fact.Event
	fill(reflect.ValueOf(&e).Elem(), "example-org/closed#7")
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), "closed") < 20 {
		t.Fatalf("the event was not filled: %s", raw)
	}
	out, err := HideReferences(raw, "example-org/register", visibilities("public"))
	if err != nil || strings.Contains(string(out), "closed") {
		t.Fatalf("%v: %s", err, out)
	}
}
