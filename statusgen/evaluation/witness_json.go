package evaluation

import (
	"errors"
	"fmt"
	"regexp"

	"strconv"
	"strings"
	"unicode/utf8"
)

// jsonNumber is a JSON number kept as its literal text.
type jsonNumber string

var jsonNumberRe = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

type jsonReader struct {
	s   string
	pos int
}

// decodeJSON parses raw into map[string]any, []any, string, bool, jsonNumber
// or nil.
func decodeJSON(raw []byte) (any, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("not valid UTF-8")
	}
	r := &jsonReader{s: string(raw)}
	v, err := r.value(0)
	if err != nil {
		return nil, err
	}
	r.space()
	if r.pos != len(r.s) {
		return nil, errors.New("trailing data after the value")
	}
	return v, nil
}

func (r *jsonReader) space() {
	for r.pos < len(r.s) {
		switch r.s[r.pos] {
		case ' ', '\t', '\n', '\r':
			r.pos++
		default:
			return
		}
	}
}

func (r *jsonReader) errf(format string, a ...any) error {
	return fmt.Errorf("offset %d: %s", r.pos, fmt.Sprintf(format, a...))
}

func (r *jsonReader) value(depth int) (any, error) {
	if depth > 32 {
		return nil, r.errf("nested too deeply")
	}
	r.space()
	if r.pos >= len(r.s) {
		return nil, r.errf("unexpected end of input")
	}
	switch c := r.s[r.pos]; {
	case c == '{':
		return r.object(depth)
	case c == '[':
		return r.array(depth)
	case c == '"':
		return r.str()
	case strings.HasPrefix(r.s[r.pos:], "true"):
		r.pos += 4
		return true, nil
	case strings.HasPrefix(r.s[r.pos:], "false"):
		r.pos += 5
		return false, nil
	case strings.HasPrefix(r.s[r.pos:], "null"):
		r.pos += 4
		return nil, nil
	case c == '-' || (c >= '0' && c <= '9'):
		start := r.pos
		for r.pos < len(r.s) && strings.IndexByte("+-.eE0123456789", r.s[r.pos]) >= 0 {
			r.pos++
		}
		n := r.s[start:r.pos]
		if !jsonNumberRe.MatchString(n) {
			return nil, r.errf("malformed number %q", n)
		}
		return jsonNumber(n), nil
	default:
		return nil, r.errf("unexpected character %q", c)
	}
}

func (r *jsonReader) object(depth int) (any, error) {
	r.pos++ // {
	obj := map[string]any{}
	r.space()
	if r.pos < len(r.s) && r.s[r.pos] == '}' {
		r.pos++
		return obj, nil
	}
	for {
		r.space()
		if r.pos >= len(r.s) || r.s[r.pos] != '"' {
			return nil, r.errf("an object key must be a string")
		}
		k, err := r.str()
		if err != nil {
			return nil, err
		}
		if _, dup := obj[k]; dup {
			return nil, r.errf("duplicate key %q", k)
		}
		r.space()
		if r.pos >= len(r.s) || r.s[r.pos] != ':' {
			return nil, r.errf("expected ':' after key %q", k)
		}
		r.pos++
		v, err := r.value(depth + 1)
		if err != nil {
			return nil, err
		}
		obj[k] = v
		r.space()
		if r.pos >= len(r.s) {
			return nil, r.errf("unterminated object")
		}
		switch r.s[r.pos] {
		case ',':
			r.pos++
		case '}':
			r.pos++
			return obj, nil
		default:
			return nil, r.errf("expected ',' or '}' in an object")
		}
	}
}

func (r *jsonReader) array(depth int) (any, error) {
	r.pos++ // [
	arr := []any{}
	r.space()
	if r.pos < len(r.s) && r.s[r.pos] == ']' {
		r.pos++
		return arr, nil
	}
	for {
		v, err := r.value(depth + 1)
		if err != nil {
			return nil, err
		}
		arr = append(arr, v)
		r.space()
		if r.pos >= len(r.s) {
			return nil, r.errf("unterminated array")
		}
		switch r.s[r.pos] {
		case ',':
			r.pos++
		case ']':
			r.pos++
			return arr, nil
		default:
			return nil, r.errf("expected ',' or ']' in an array")
		}
	}
}

func (r *jsonReader) str() (string, error) {
	r.pos++ // opening quote
	var b strings.Builder
	for {
		if r.pos >= len(r.s) {
			return "", r.errf("unterminated string")
		}
		c := r.s[r.pos]
		switch {
		case c == '"':
			r.pos++
			return b.String(), nil
		case c < 0x20:
			return "", r.errf("an unescaped control character in a string")
		case c != '\\':
			b.WriteByte(c)
			r.pos++
			continue
		}
		r.pos++ // backslash
		if r.pos >= len(r.s) {
			return "", r.errf("unterminated escape")
		}
		e := r.s[r.pos]
		r.pos++
		switch e {
		case '"', '\\', '/':
			b.WriteByte(e)
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'u':
			cp, err := r.hex4()
			if err != nil {
				return "", err
			}
			if cp >= 0xD800 && cp < 0xDC00 {
				if !strings.HasPrefix(r.s[r.pos:], `\u`) {
					return "", r.errf("an unpaired surrogate")
				}
				r.pos += 2
				lo, err := r.hex4()
				if err != nil {
					return "", err
				}
				if lo < 0xDC00 || lo > 0xDFFF {
					return "", r.errf("an unpaired surrogate")
				}
				cp = 0x10000 + (cp-0xD800)<<10 + (lo - 0xDC00)
			} else if cp >= 0xDC00 && cp <= 0xDFFF {
				return "", r.errf("an unpaired surrogate")
			}
			b.WriteRune(rune(cp))
		default:
			return "", r.errf("an unknown escape \\%c", e)
		}
	}
}

func (r *jsonReader) hex4() (int, error) {
	if r.pos+4 > len(r.s) {
		return 0, r.errf("a short \\u escape")
	}
	n, err := strconv.ParseUint(r.s[r.pos:r.pos+4], 16, 32)
	if err != nil {
		return 0, r.errf("a malformed \\u escape")
	}
	r.pos += 4
	return int(n), nil
}

func jsonStringField(obj map[string]any, k string) (string, error) {
	s, ok := obj[k].(string)
	if !ok {
		return "", fmt.Errorf("a record field has the wrong type: %q is not a string", k)
	}
	return s, nil
}
