package tree

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/fact"
)

var errNoFront = errors.New("no frontmatter")

// split separates frontmatter from body. Line endings are normalised first.
func split(raw string) (front, body string, err error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	first, rest, _ := strings.Cut(raw, "\n")
	if strings.TrimSpace(first) != "---" {
		return "", raw, errNoFront
	}
	for at := 0; at < len(rest); {
		l, _, more := strings.Cut(rest[at:], "\n")
		next := at + len(l) + 1
		if fact.FrontEnds(l) {
			if more {
				body = rest[next:]
			}
			return strings.TrimSuffix(rest[:at], "\n"), body, nil
		}
		at = next
	}
	return "", raw, errors.New("frontmatter is not closed")
}

func parseFront(raw []byte) (front, string, error) {
	fm, body, err := split(string(raw))
	f := front{m: map[string]any{}}
	if err == nil {
		err = yaml.Unmarshal([]byte(fm), &f.m)
	}
	if f.m == nil {
		f.m = map[string]any{}
	}
	return f, body, err
}

// front reads typed fields out of decoded YAML. A field of the wrong type stays at its zero
// value and is named in bad; an absent field is not bad.
type front struct {
	m   map[string]any
	bad []string
}

func (f *front) wrong(k, want string) { f.bad = append(f.bad, fmt.Sprintf("%s must be %s", k, want)) }

func (f *front) str(k string) string {
	switch v := f.m[k].(type) {
	case nil:
	case string:
		return strings.TrimSpace(v)
	default:
		f.wrong(k, "text")
	}
	return ""
}

// word reads a value of a closed list. What follows from it follows in any spelling, and lint asks for
// the right one.
func (f *front) word(k string) string { return strings.ToLower(f.str(k)) }

// gate reads who decides. Whatever does not say that a model does is left to a person.
func (f *front) gate() string {
	if g := f.word("gate"); g == "" || g == "model" {
		return g
	}
	return "human"
}

func (f *front) optStr(k string) *string {
	switch v := f.m[k].(type) {
	case nil:
	case string:
		return &v
	case int, int64, float64:
		s := fmt.Sprint(v)
		return &s
	default:
		f.wrong(k, "text")
	}
	return nil
}

func (f *front) num(k string) int {
	switch v := f.m[k].(type) {
	case nil:
	case int:
		return v
	default:
		f.wrong(k, "a whole number")
	}
	return 0
}

func (f *front) flag(k string) bool {
	switch v := f.m[k].(type) {
	case nil:
	case bool:
		return v
	default:
		f.wrong(k, "true or false")
	}
	return false
}

// list keeps the difference between an absent list (nil) and an empty one.
func (f *front) list(k string) []string {
	v, ok := f.m[k]
	if !ok || v == nil {
		return nil
	}
	l, ok := v.([]any)
	if !ok {
		f.wrong(k, "a list")
		return nil
	}
	out := make([]string, 0, len(l))
	for _, x := range l {
		switch x := x.(type) {
		case string:
			out = append(out, x)
		case int:
			out = append(out, fmt.Sprint(x))
		default:
			f.wrong(k, "a list of text")
			return nil
		}
	}
	return out
}

// maps reads a list of mappings whose values are text; a bare string stands for the first key.
func (f *front) maps(k string, keys ...string) []map[string]string {
	v := f.m[k]
	if v == nil {
		return nil
	}
	l, ok := v.([]any)
	if !ok {
		f.wrong(k, "a list")
		return nil
	}
	var out []map[string]string
	for i, x := range l {
		row := map[string]string{}
		switch x := x.(type) {
		case string:
			row[keys[0]] = x
		case map[string]any:
			for kk, vv := range x {
				if !slices.Contains(keys, kk) {
					f.bad = append(f.bad, fmt.Sprintf("%s entry %d has unknown key %q", k, i+1, kk))
				} else if vv != nil {
					row[kk] = strings.TrimSpace(fmt.Sprint(vv))
				}
			}
		default:
			f.bad = append(f.bad, fmt.Sprintf("%s entry %d must be a mapping", k, i+1))
			continue
		}
		out = append(out, row)
	}
	return out
}

// date accepts a YAML date or its text form.
func (f *front) date(k string) time.Time {
	switch v := f.m[k].(type) {
	case nil:
		return time.Time{}
	case time.Time:
		return v
	case string:
		if t, ok := parseDate(v); ok || v == "" {
			return t
		}
	}
	f.wrong(k, "a date")
	return time.Time{}
}

// dateLed accepts a date with words after it: "2026-10-01 by the planner".
func (f *front) dateLed(k string) time.Time {
	if s, ok := f.m[k].(string); ok {
		day, _, _ := strings.Cut(strings.TrimSpace(s), " ")
		if t, ok := parseDate(strings.TrimRight(day, ",;:—")); ok {
			return t
		}
	}
	return f.date(k)
}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, l := range []string{time.DateOnly, time.RFC3339} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
