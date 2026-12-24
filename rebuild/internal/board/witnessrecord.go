package board

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A version 2 witness is a JSON record in the tree, named by the digest of its canonical form: what ran, and a digest of
// every file the row was allowed to read.

const recordDir = "docs/streams/witnesses/"

var (
	hexDigestRe  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	jsonNumberRe = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
	recordTexts  = strings.Fields("brief row command_sha256 expect_sha256 class_sha256 runner runner_source runner_class network " +
		"tools_source origin result exit output_sha256 date cr scope tree_digest")
	recordOrigins = []string{"source_cell", "source_cr"} // a back-filled record's own
	recordSets    = []string{"tools", "inputs", "implicit", "attributes"}
)

func hexSum(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

func textSum(s string) string { return hexSum(oneSpaced(s)) }

type witnessRecord struct {
	text   map[string]string
	sets   map[string]map[string]string
	dirty  []string
	commit string // where it ran; told, never trusted
}

// strictJSON reads one value and nothing after it, refusing what encoding/json lets pass: repeated keys, bad UTF-8, lone
// surrogates. Numbers keep their spelling.
type strictJSON struct {
	s   string
	pos int
}

func readStrictJSON(raw string) (any, error) {
	if !utf8.ValidString(raw) {
		return nil, errors.New("not valid UTF-8")
	}
	r := &strictJSON{s: raw}
	val, err := r.value(0)
	if err != nil {
		return nil, err
	}
	if r.peek(); r.pos != len(r.s) {
		return nil, errors.New("trailing data after the value")
	}
	return val, nil
}

func (r *strictJSON) bad(format string, a ...any) error {
	return fmt.Errorf("offset %d: %s", r.pos, fmt.Sprintf(format, a...))
}

// peek is the next byte past white space, 0 at the end.
func (r *strictJSON) peek() byte {
	for ; r.pos < len(r.s); r.pos++ {
		if !strings.ContainsRune(" \t\n\r", rune(r.s[r.pos])) {
			return r.s[r.pos]
		}
	}
	return 0
}

func (r *strictJSON) value(depth int) (any, error) {
	if depth > 32 {
		return nil, r.bad("nested too deeply")
	}
	c := r.peek()
	if r.pos >= len(r.s) {
		return nil, r.bad("unexpected end of input")
	}
	for word, val := range map[string]any{"true": true, "false": false, "null": nil} {
		if strings.HasPrefix(r.s[r.pos:], word) {
			r.pos += len(word)
			return val, nil
		}
	}
	switch {
	case c == '{':
		obj := map[string]any{}
		return obj, r.items('}', "object", func() error {
			if r.peek() != '"' {
				return r.bad("an object key must be a string")
			}
			key, err := r.str()
			if err != nil {
				return err
			}
			if _, dup := obj[key]; dup {
				return r.bad("duplicate key %q", key)
			}
			if r.peek() != ':' {
				return r.bad("expected ':' after key %q", key)
			}
			r.pos++
			obj[key], err = r.value(depth + 1)
			return err
		})
	case c == '[':
		list := []any{}
		err := r.items(']', "array", func() error {
			val, err := r.value(depth + 1)
			list = append(list, val)
			return err
		})
		return list, err
	case c == '"':
		return r.str()
	case c == '-' || c >= '0' && c <= '9':
		rest := r.s[r.pos:]
		n := rest[:len(rest)-len(strings.TrimLeft(rest, "+-.eE0123456789"))]
		if r.pos += len(n); !jsonNumberRe.MatchString(n) {
			return nil, r.bad("malformed number %q", n)
		}
		return json.Number(n), nil
	}
	return nil, r.bad("unexpected character %q", c)
}

// items reads a bracketed list up to its closing byte.
func (r *strictJSON) items(end byte, kind string, item func() error) error {
	r.pos++
	if r.peek() == end {
		r.pos++
		return nil
	}
	for {
		if err := item(); err != nil {
			return err
		}
		c := r.peek()
		switch {
		case r.pos >= len(r.s):
			return r.bad("unterminated %s", kind)
		case c != ',' && c != end:
			return r.bad("expected ',' or '%c' in an %s", end, kind)
		}
		if r.pos++; c == end {
			return nil
		}
	}
}

func (r *strictJSON) str() (string, error) {
	r.pos++
	var b strings.Builder
	for r.pos < len(r.s) {
		c := r.s[r.pos]
		if c < 0x20 {
			return "", r.bad("an unescaped control character in a string")
		}
		if r.pos++; c == '"' {
			return b.String(), nil
		}
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if r.pos >= len(r.s) {
			return "", r.bad("unterminated escape")
		}
		e := r.s[r.pos]
		r.pos++
		if i := strings.IndexByte(`"\/bfnrt`, e); i >= 0 {
			b.WriteByte("\"\\/\b\f\n\r\t"[i])
			continue
		}
		if e != 'u' {
			return "", r.bad("an unknown escape \\%c", e)
		}
		char, err := r.hex4()
		if err != nil {
			return "", err
		}
		if char >= 0xD800 && char < 0xDC00 && strings.HasPrefix(r.s[r.pos:], `\u`) {
			r.pos += 2
			low, err := r.hex4()
			if err != nil {
				return "", err
			}
			if low >= 0xDC00 && low <= 0xDFFF {
				char = 0x10000 + (char-0xD800)<<10 + (low - 0xDC00)
			}
		}
		if char >= 0xD800 && char <= 0xDFFF {
			return "", r.bad("an unpaired surrogate")
		}
		b.WriteRune(char)
	}
	return "", r.bad("unterminated string")
}

func (r *strictJSON) hex4() (rune, error) {
	if r.pos+4 > len(r.s) {
		return 0, r.bad("a short \\u escape")
	}
	n, err := strconv.ParseUint(r.s[r.pos:r.pos+4], 16, 32)
	if err != nil {
		return 0, r.bad("a malformed \\u escape")
	}
	r.pos += 4
	return rune(n), nil
}

// canonicalJSON is the one spelling a record's name is the digest of: sorted keys, no spaces, few escapes.
func canonicalJSON(val any) string {
	var parts []string
	switch t := val.(type) {
	case string:
		var b strings.Builder
		for _, r := range t {
			if i := strings.IndexRune("\"\\\n\r\t", r); i >= 0 {
				b.WriteString(`\` + string(`"\nrt`[i]))
			} else if r < 0x20 || r == 0x2028 || r == 0x2029 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
		return `"` + b.String() + `"`
	case []any:
		for _, e := range t {
			parts = append(parts, canonicalJSON(e))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		for _, k := range sortedPaths(t) {
			parts = append(parts, canonicalJSON(k)+":"+canonicalJSON(t[k]))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case nil:
		return "null"
	}
	return fmt.Sprint(val)
}

// parseWitnessRecord reads a record strictly, with the name its content gives it.
func parseWitnessRecord(raw string) (rec witnessRecord, id string, err error) {
	val, err := readStrictJSON(raw)
	if err != nil {
		return rec, "", fmt.Errorf("the record is not JSON: %v", err)
	}
	obj, ok := val.(map[string]any)
	if !ok {
		return rec, "", errors.New("the record is not a JSON object")
	}
	known := slices.Concat(recordTexts, recordSets, []string{"schema", "dirty_paths", "informational"})
	slices.Sort(known)
	for _, k := range known {
		if _, there := obj[k]; !there {
			return rec, "", fmt.Errorf("the record has no %q", k)
		}
	}
	for _, k := range sortedPaths(obj) {
		if !slices.Contains(known, k) && !slices.Contains(recordOrigins, k) {
			return rec, "", fmt.Errorf("the record carries the unknown field %q", k)
		}
	}
	if rec, err = typedRecord(obj); err == nil {
		err = rec.sound()
	}
	if err != nil {
		return witnessRecord{}, "", err
	}
	return rec, hexSum(canonicalJSON(obj)), nil
}

func typedRecord(obj map[string]any) (rec witnessRecord, err error) {
	wrong := func(format string, a ...any) (witnessRecord, error) {
		return rec, fmt.Errorf("a record field has the wrong type: "+format, a...)
	}
	num, ok := obj["schema"].(json.Number)
	if !ok {
		return wrong(`"schema" is not a number`)
	}
	schema, err := strconv.Atoi(num.String())
	if err != nil {
		return wrong("schema %s is not an integer", num)
	}
	rec.text, rec.sets = map[string]string{}, map[string]map[string]string{}
	for _, k := range slices.Concat(recordTexts, recordOrigins) {
		val, there := obj[k]
		if rec.text[k], ok = val.(string); there && !ok {
			return wrong("%q is not a string", k)
		}
	}
	for _, k := range recordSets {
		set, ok := obj[k].(map[string]any)
		if !ok {
			return wrong("%q is not an object", k)
		}
		rec.sets[k] = map[string]string{}
		for _, name := range sortedPaths(set) {
			if rec.sets[k][name], ok = set[name].(string); !ok {
				return wrong("%q.%q is not a string", k, name)
			}
		}
	}
	paths, ok := obj["dirty_paths"].([]any)
	if !ok {
		return wrong(`"dirty_paths" is not an array`)
	}
	for _, p := range paths {
		s, ok := p.(string)
		if !ok {
			return wrong("a dirty path is not a string")
		}
		rec.dirty = append(rec.dirty, s)
	}
	info, ok := obj["informational"].(map[string]any)
	if !ok {
		return wrong(`"informational" is not an object`)
	}
	for _, k := range sortedPaths(info) {
		if !in(k, "commit", "dirty") {
			return rec, fmt.Errorf("the record carries the unknown field informational.%q", k)
		}
	}
	if rec.commit, ok = info["commit"].(string); !ok {
		return wrong(`"commit" is not a string`)
	}
	if _, ok = info["dirty"].(bool); !ok {
		return wrong(`"informational.dirty" is not a boolean`)
	}
	if schema != 2 {
		return rec, fmt.Errorf("the record's schema is %d, not 2", schema)
	}
	return rec, nil
}

// sound checks what a record's fields may say.
func (rec witnessRecord) sound() error {
	for _, k := range []string{"command_sha256", "expect_sha256", "class_sha256"} {
		if !hexDigestRe.MatchString(rec.text[k]) {
			return fmt.Errorf("%s is not a 64-hex digest", k)
		}
	}
	switch origin := rec.text["origin"]; origin {
	case "run":
	case "backfill":
		if rec.text["source_cr"] == "" || rec.text["source_cell"] == "" {
			return errors.New("a back-filled record carries no source_cr or source_cell")
		}
	default:
		return fmt.Errorf("origin %q is neither run nor backfill", origin)
	}
	switch scope := rec.text["scope"]; scope {
	case scopeDeclared:
	case scopeWhole:
		if !hexDigestRe.MatchString(rec.text["tree_digest"]) {
			return errors.New("a whole-tree record carries no 64-hex tree_digest")
		}
	default:
		return fmt.Errorf("scope %q is neither declared nor whole-tree", scope)
	}
	for _, set := range []string{"inputs", "implicit", "attributes"} {
		for _, p := range sortedPaths(rec.sets[set]) {
			sum := rec.sets[set][p]
			if err := recordPath(p); err != nil {
				return err
			}
			if set == "attributes" && !hexDigestRe.MatchString(sum) {
				return fmt.Errorf("the attribute digest of %s is not 64-hex", p)
			}
			if set != "attributes" && sum != absentInput && !objectIDRe.MatchString(sum) {
				return fmt.Errorf("the digest of %s is neither a blob id nor %q", p, absentInput)
			}
		}
	}
	for _, p := range rec.dirty {
		if err := recordPath(p); err != nil {
			return err
		}
	}
	return nil
}

func recordPath(p string) error {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
		return fmt.Errorf("the path %q is not repo-relative and slash-separated", p)
	}
	if path.Clean(p) != p || in(p, ".", "..") || strings.HasPrefix(p, "../") {
		return fmt.Errorf("the path %q is not a clean repo-relative path", p)
	}
	return nil
}
