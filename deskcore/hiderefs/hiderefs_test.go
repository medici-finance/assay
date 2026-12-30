package hiderefs

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

const register = "example-org/register"

// named is the roster that the shared cases are about.
var named = NewRoster([]string{"example-org/open", "neighbour/*"}, "https://code.example.net/api/v4")

// visibilities reads the cases that every writer of records tests itself with.
func visibilities(t *testing.T, of string) (map[string]string, Visibility) {
	t.Helper()
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var in struct {
		Visibility map[string]string
		Cases      map[string]string
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	in.Visibility[register] = of
	return in.Cases, func(slug string) (string, error) {
		if v := in.Visibility[slug]; v != "" {
			return v, nil
		}
		return "", errors.New("not found")
	}
}

func TestHide(t *testing.T) {
	cases, open := visibilities(t, "public")
	_, closed := visibilities(t, "private")
	for in, want := range cases {
		raw, err := json.Marshal(map[string]any{"example-org/closed#1": []any{map[string]any{"any name": in}}, "n": 1})
		if err != nil {
			t.Fatal(err)
		}
		out, err := Hide(raw, register, named, open)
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
		if kept, err := Hide(raw, register, named, closed); err != nil || string(kept) != string(raw) {
			t.Errorf("%s: a private register got %s, %v", in, kept, err)
		}
	}
}

func TestHideByMember(t *testing.T) {
	_, open := visibilities(t, "public")
	for in, want := range map[string]string{
		`{"model":"vendor/model-1"}`:                      `{"model":"vendor/model-1"}`,
		`{"model":"example-org/closed#7"}`:                `{"model":"withheld"}`,
		`{"model":"m","repo":"vendor/model-1"}`:           `{"model":"m","repo":"withheld"}`,
		`{"model":"m","list":["a/b","example-org/open"]}`: `{"model":"m","list":["withheld","example-org/open"]}`,
	} {
		if got, err := Hide([]byte(in), register, named, open); err != nil || string(got) != want {
			t.Errorf("%s: got %s, %v", in, got, err)
		}
	}
}

func TestHideCannotTell(t *testing.T) {
	_, silent := visibilities(t, "")
	var unread *RegisterError
	if _, err := Hide([]byte(`"example-org/open#7"`), register, named, silent); !errors.As(err, &unread) {
		t.Errorf("a register of unknown visibility: %v", err)
	}
	if got, err := Hide([]byte(`"example-org/open#7"`), register, named, nil); err != nil || string(got) != `"withheld"` {
		t.Errorf("nothing can be read: %s, %v", got, err)
	}
	if _, err := Hide([]byte(`{`), register, named, nil); !errors.Is(err, ErrNotJSON) {
		t.Errorf("no JSON: %v", err)
	}
}
