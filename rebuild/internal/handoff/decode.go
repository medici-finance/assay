package handoff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const (
	RuleSchemaVersion = "schema-version"
	ruleApproval      = "approval"
	ruleBadValue      = "bad-value"
	ruleCoverage      = "coverage"
	ruleMalformed     = "malformed"
	ruleMissing       = "missing-field"
	ruleQualified     = "qualified-id"
	ruleType          = "wrong-type"
)

const space = "\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

type form struct {
	re   *regexp.Regexp
	what string
}

var (
	locatorText = regexp.MustCompile("^[^" + space + "]+$")
	nameText    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	forms       = map[string]form{
		"revision": {regexp.MustCompile(`^[0-9a-f]{7,64}$`), "revision (7-64 lower-case hex)"},
		"digest":   {regexp.MustCompile(`^sha256:[0-9a-f]{64}$`), "digest (sha256:<64 hex>)"},
		"name":     {nameText, "name"},
		"role":     {nameText, "role name"},
		"version":  {nameText, "outcome revision name"},
		"locator":  {locatorText, "locator"},
		"path":     {locatorText, "repo-relative path"},
		"text":     {regexp.MustCompile("[^" + space + "]"), "non-blank text"},
		"time":     {regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`), "UTC timestamp (YYYY-MM-DDTHH:MM:SSZ)"},
		"outcome": {regexp.MustCompile(`^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`),
			"qualified requirement reference (<cell>:<repo>:REQ-<slug>)"},
	}
)

func is(kind, s string) bool { return forms[kind].re.MatchString(s) }

// parse reads one JSON value and refuses a key that comes twice.
func parse(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, refuse(ruleMalformed, "$", "input is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec, "$")
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, refuse(ruleMalformed, "$", "trailing data after the record")
	}
	return v, nil
}

func parseValue(dec *json.Decoder, path string) (any, error) {
	bad := func(err error) (any, error) { return nil, refuse(ruleMalformed, path, "%s", err) }
	tok, err := dec.Token()
	if err != nil {
		return bad(err)
	}
	object, list := map[string]any{}, []any{}
	switch tok {
	case json.Delim('{'):
		for dec.More() {
			t, err := dec.Token()
			if err != nil {
				return bad(err)
			}
			k, _ := t.(string)
			if _, twice := object[k]; twice {
				return nil, refuse("duplicate-key", path+"."+k, "key appears more than once")
			}
			if object[k], err = parseValue(dec, path+"."+k); err != nil {
				return nil, err
			}
		}
		if _, err := dec.Token(); err != nil {
			return bad(err)
		}
		return object, nil
	case json.Delim('['):
		for dec.More() {
			v, err := parseValue(dec, at(path, len(list)))
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		if _, err := dec.Token(); err != nil {
			return bad(err)
		}
		return list, nil
	}
	return tok, nil
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	}
	return "string"
}

// reader fills a record from parsed JSON as its tags say, and stops at the first thing wrong.
type reader struct {
	schema    any
	declaring *workref.Identity // the first brief named, whose cell and repository complete the others
}

func (r *reader) read(v any, path string, to reflect.Value, tag reflect.StructTag) error {
	wrong := func(want string) error { return refuse(ruleType, path, "want %s, got %s", want, kindOf(v)) }
	if b, ok := to.Addr().Interface().(*Binding); ok {
		return r.binding(v, path, b)
	}
	switch to.Kind() {
	case reflect.Pointer:
		if v == nil {
			return nil
		}
		to.Set(reflect.New(to.Type().Elem()))
		return r.read(v, path, to.Elem(), tag)
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return wrong("object")
		}
		return r.fields(m, path, to)
	case reflect.Map:
		m, ok := v.(map[string]any)
		if !ok {
			return wrong("object")
		}
		out := map[string]string{}
		for _, k := range kit.SortedKeys(m) {
			s := ""
			if err := r.read(m[k], path+"."+k, reflect.ValueOf(&s).Elem(), ""); err != nil {
				return err
			}
			out[k] = s
		}
		to.Set(reflect.ValueOf(out))
	case reflect.Slice:
		list, ok := v.([]any)
		if !ok {
			return wrong("array")
		}
		if least, _ := strconv.Atoi(tag.Get("min")); len(list) < least {
			return refuse(ruleBadValue, path, "want at least %d item(s), got %d", least, len(list))
		}
		to.Set(reflect.MakeSlice(to.Type(), len(list), len(list)))
		for i, item := range list {
			if err := r.read(item, at(path, i), to.Index(i), tag); err != nil {
				return err
			}
		}
		for i := 0; tag.Get("is") == "path" && i < len(list); i++ {
			if p := to.Index(i).String(); !isDelivery(p) {
				return refuse(ruleBadValue, at(path, i), "%q is not a repo-relative path", p)
			}
		}
	case reflect.Bool:
		b, ok := v.(bool)
		if !ok {
			return wrong("boolean")
		}
		to.SetBool(b)
	default:
		s, ok := v.(string)
		if !ok {
			return wrong("string")
		}
		s, err := r.text(s, path, tag.Get("is"))
		if err != nil {
			return err
		}
		to.SetString(s)
	}
	return nil
}

func (r *reader) text(s, path, kind string) (string, error) {
	switch kind {
	case "":
		return s, nil
	case "manifest":
		if s != ManifestSchema {
			return "", refuse(ruleBadValue, path, "%q is not %q", s, ManifestSchema)
		}
		return s, nil
	case "qid":
		id, err := qualified(s, r.declaring)
		if err != nil {
			return "", refuse(ruleQualified, path, "%v", err)
		}
		if r.declaring == nil {
			r.declaring = &id
		}
		return name(id), nil
	case "edge":
		kind = edges
	case "lifecycle":
		if kind = "todo|in-progress|implemented|verified|done|blocked|unknown"; r.schema != SchemaV1 {
			kind += "|withdrawn"
		}
	}
	if f, ok := forms[kind]; ok {
		if !f.re.MatchString(s) {
			return "", refuse(ruleBadValue, path, "%q is not a %s", s, f.what)
		}
	} else if s == "" || strings.Contains(s, "|") || !strings.Contains("|"+kind+"|", "|"+s+"|") {
		return "", refuse(ruleBadValue, path, "%q is not one of %v", s, strings.Split(kind, "|"))
	}
	return s, nil
}

func known(m map[string]any, path string, keys ...string) error {
	for _, k := range kit.SortedKeys(m) {
		if !slices.Contains(keys, k) {
			return refuse("unknown-field", path+"."+k, "field is not defined by this version; a reader never drops a field it does not understand")
		}
	}
	return nil
}

func (r *reader) fields(m map[string]any, path string, to reflect.Value) error {
	t := to.Type()
	if t == reflect.TypeFor[Discovery]() && m["coverage"] == nil {
		return refuse(ruleCoverage, path+".coverage", "a discovery receipt must state its coverage: what was enumerated and what was unavailable")
	}
	missing := ruleMissing
	if t == reflect.TypeFor[Coverage]() {
		missing = ruleCoverage
	}
	var keys []string
	for i := range t.NumField() {
		k, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if k == "product" && r.schema != SchemaV3 {
			continue
		}
		keys = append(keys, k)
	}
	if err := known(m, path, keys...); err != nil {
		return err
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok && k != "binding" { // that one is refused with the name of its obligation
			return refuse(missing, path+"."+k, "required field is absent")
		}
	}
	for i, k := range keys {
		if k == "product" && m[k] == nil {
			return refuse(ruleType, path+"."+k, "want object, got null")
		}
		if err := r.read(m[k], path+"."+k, to.Field(i), t.Field(i).Tag); err != nil {
			return err
		}
	}
	return nil
}

func (r *reader) record(v any, path string, to any) error {
	err := r.read(v, path, reflect.ValueOf(to).Elem(), "")
	if e, ok := err.(*Error); ok {
		if e.Path == "$.schema" && e.Rule == ruleBadValue {
			e.Rule = RuleSchemaVersion
		} else if e.Path == "$.target.approval.revision" {
			e.Rule = ruleApproval
		}
	}
	return err
}

func Decode(data []byte) (*Handoff, error) {
	v, err := parse(data)
	if err != nil {
		return nil, err
	}
	var r reader
	if m, ok := v.(map[string]any); ok {
		r.schema = m["schema"]
	}
	h := &Handoff{}
	if err := r.record(v, "$", h); err != nil {
		return nil, err
	}
	return h, h.check()
}

// RuleOf is the rule that a refusal of Decode names.
func RuleOf(err error) string {
	if e, ok := err.(*Error); ok {
		return e.Rule
	}
	return ""
}

// settle passes a made receipt through the decoder, so that one it would refuse is never handed on.
func (h *Handoff) settle() (*Handoff, error) {
	fill(reflect.ValueOf(h).Elem())
	raw, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	out, err := Decode(raw)
	if err != nil {
		return nil, unfit(err)
	}
	return out, nil
}

func unfit(err error) error {
	return fmt.Errorf("resolver produced a receipt the contract refuses: %w", err)
}

// fill makes the empty lists and maps of a record non-nil, which its JSON needs.
func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			fill(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i))
		}
	case reflect.Slice:
		if v.IsNil() {
			v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		}
		for i := range v.Len() {
			fill(v.Index(i))
		}
	case reflect.Map:
		if v.IsNil() {
			v.Set(reflect.MakeMap(v.Type()))
		}
	}
}
