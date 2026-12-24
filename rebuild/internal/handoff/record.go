// Package handoff compares a planned change with a snapshot of the plans it touches: who owns and consumes the
// target, whether an earlier receipt still holds, and whether amendments may land. It reads nothing but the snapshot.
package handoff

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/verdictsig"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const (
	schemaV1       = "context-handoff-v1"
	schemaV2       = "context-handoff-v2" // adds the withdrawn lifecycle
	schemaV3       = "context-handoff-v3" // adds the product section
	ManifestSchema = "amendment-manifest-v1"
)

// The tags are the contract: `is` names a pattern, `one` lists the allowed values, `min` asks for one item. A
// pointer may be null; every key must be present, and no other may be.
type (
	Handoff struct {
		Schema     string       `json:"schema" one:"context-handoff-v1 context-handoff-v2 context-handoff-v3"`
		DeclaredBy string       `json:"declared_by" is:"declaring"`
		Target     Target       `json:"target"`
		Discovery  Discovery    `json:"discovery"`
		Impacts    []Impact     `json:"impacts"`
		Amendments []Amendment  `json:"amendments"`
		History    []History    `json:"history"`
		ActiveWork []ActiveWork `json:"active_work"`
		Readiness  Readiness    `json:"readiness"`
		Product    *Product     `json:"product,omitempty"`
	}
	Target struct {
		State            string           `json:"state" one:"draft proposed approved"`
		Revision         string           `json:"revision" is:"revision"`
		Approval         *Approval        `json:"approval"`
		Intent           string           `json:"intent" is:"text"`
		Contracts        []ContractChange `json:"contracts"`
		Transition       *string          `json:"transition" is:"text"`
		AcceptanceSource string           `json:"acceptance_source" is:"locator"`
	}
	Approval struct {
		Revision  string `json:"revision" is:"revision"`
		Reference string `json:"reference" is:"locator"`
	}
	ContractChange struct {
		Name string  `json:"name" is:"name"`
		From *string `json:"from" is:"locator"`
		To   string  `json:"to" is:"locator"`
	}
	Discovery struct {
		Sources         []Source `json:"sources"`
		Queries         []Query  `json:"queries"`
		DependencySlice []string `json:"dependency_slice" is:"brief"`
		Coverage        Coverage `json:"coverage"`
	}
	Source struct {
		ID         string  `json:"id" is:"name"`
		Revision   *string `json:"revision" is:"revision"`
		Membership string  `json:"membership" one:"included excluded"`
		Reason     string  `json:"reason" is:"text"`
	}
	Query struct {
		Rule       string            `json:"rule" is:"name"`
		Version    string            `json:"version" is:"locator"`
		Parameters map[string]string `json:"parameters"`
		Results    []string          `json:"results" is:"locator"`
		Truncated  bool              `json:"truncated"`
	}
	Coverage struct {
		State       string        `json:"state" one:"complete partial"`
		Enumerated  []string      `json:"enumerated" is:"name"`
		Unavailable []Unavailable `json:"unavailable"`
	}
	Unavailable struct {
		Source string `json:"source" is:"name"`
		Reason string `json:"reason" is:"text"`
	}
	Impact struct {
		Subject      string       `json:"subject" is:"brief"`
		Lifecycle    string       `json:"lifecycle" one:"todo in-progress implemented verified done blocked unknown withdrawn"`
		Evidence     *string      `json:"evidence" is:"locator"`
		Relationship Relationship `json:"relationship"`
		Disposition  string       `json:"disposition" one:"retain amend split replace retire defer unresolved"`
		Reason       string       `json:"reason" is:"text"`
	}
	Relationship struct {
		Basis   string `json:"basis" one:"declared observed inferred"`
		Edge    string `json:"edge" one:"provides consumes owns enforces persists changes assumes realizes replaces migrates requires checked-by"`
		Locator string `json:"locator" is:"locator"`
	}
	Amendment struct {
		ID         string   `json:"id" is:"name"`
		Subject    string   `json:"subject" is:"brief"`
		Action     string   `json:"action" one:"amend split replace retire"`
		Changes    []Change `json:"changes" min:"1"`
		ReplacedBy []string `json:"replaced_by" is:"brief"`
		Candidate  *Patch   `json:"candidate"`
	}
	Change struct {
		Aspect string `json:"aspect" one:"task dependencies consumers delivery verify scope"`
		Before string `json:"before"`
		After  string `json:"after"`
	}
	Patch struct {
		BaseRevision string `json:"base_revision" is:"revision"`
		Digest       string `json:"digest" is:"digest"`
	}
	History struct {
		Kind       string      `json:"kind" one:"evidence source-account decision-account source-identity"`
		Subject    string      `json:"subject" is:"brief"`
		Locator    string      `json:"locator" is:"locator"`
		Digest     string      `json:"digest" is:"digest"`
		Correction *Correction `json:"correction"`
	}
	Correction struct {
		Rationale         string `json:"rationale" is:"text"`
		Source            string `json:"source" is:"locator"`
		Review            string `json:"review" is:"locator"`
		ReplacementDigest string `json:"replacement_digest" is:"digest"`
	}
	ActiveWork struct {
		Subject       string `json:"subject" is:"brief"`
		Claim         string `json:"claim" is:"locator"`
		BriefRevision string `json:"brief_revision" is:"revision"`
		ObservedAt    string `json:"observed_at" is:"time"`
		Owner         string `json:"owner" is:"role"`
		Checkpoint    string `json:"checkpoint" is:"text"`
		Treatment     string `json:"treatment" one:"adjust cancel reconcile"`
		Acknowledged  bool   `json:"acknowledged"`
	}
	Readiness struct {
		Unresolved    []string `json:"unresolved" is:"brief"`
		DecidingRole  string   `json:"deciding_role" is:"role"`
		NextAct       string   `json:"next_act" one:"explore approve publish dispatch"`
		Prerequisites []string `json:"prerequisites" is:"text"`
		Facts         Facts    `json:"facts"`
	}
	Facts struct {
		SourceAvailable     bool `json:"source_available"`
		ProposalApproved    bool `json:"proposal_approved"`
		DeploymentQualified bool `json:"deployment_qualified"`
	}

	Product struct {
		Targets      []ProductTarget     `json:"targets"`
		Bindings     []ProductBinding    `json:"bindings"`
		Assessments  []ProductAssessment `json:"assessments"`
		Dispositions []Disposition       `json:"dispositions"`
	}
	ProductTarget struct {
		Outcome   string `json:"outcome" is:"outcome"`
		Revision  string `json:"revision" is:"outcome-revision"`
		Approval  string `json:"approval" one:"approved unapproved unavailable"`
		Reference string `json:"reference" is:"locator"`
	}
	ProductBinding struct {
		Subject  string  `json:"subject" is:"brief"`
		State    string  `json:"state" one:"bound unbound none could-not-check"`
		Outcome  *string `json:"outcome" is:"outcome"`
		Declared *string `json:"declared" is:"outcome-revision"`
		Selected *string `json:"selected" is:"outcome-revision"` // the revision first declared, kept across rechecks
		Locator  string  `json:"locator" is:"locator"`
		Reason   string  `json:"reason" is:"text"`
	}
	ProductAssessment struct {
		Subject  string  `json:"subject" is:"brief"`
		Outcome  *string `json:"outcome" is:"outcome"`
		Relation string  `json:"relation" one:"primary secondary"`
		Bound    *string `json:"bound" is:"outcome-revision"`
		Current  *string `json:"current" is:"outcome-revision"`
		Result   string  `json:"result" one:"aligned mismatch unknown not-applicable"`
		Coverage string  `json:"coverage" one:"covered unbound undiscovered approval-unavailable target-unknown could-not-check"`
		Reason   string  `json:"reason" is:"text"`
	}
	Disposition struct {
		Subject          string `json:"subject" is:"brief"`
		Outcome          string `json:"outcome" is:"outcome"`
		ExpectedRevision string `json:"expected_revision" is:"outcome-revision"`
		Decision         string `json:"decision" one:"continue adapt stop"`
		Rationale        string `json:"rationale" is:"text"`
		DecidedBy        string `json:"decided_by" is:"role"`
		Basis            string `json:"basis" is:"digest"`
	}

	Manifest struct {
		Schema     string  `json:"schema" is:"manifest"`
		DeclaredBy string  `json:"declared_by" is:"declaring"`
		Handoff    string  `json:"handoff" is:"digest"`
		Entries    []Entry `json:"entries"`
	}
	Entry struct {
		Obligation      string   `json:"obligation" is:"name"`
		Brief           string   `json:"brief" is:"brief"`
		Action          string   `json:"action" one:"amend split replace retire"`
		DeliveryPaths   []string `json:"delivery_paths" min:"1" is:"path"`
		ContractVersion *string  `json:"contract_version" is:"locator"`
		Depends         []string `json:"depends" is:"brief"`
		TestCommands    []string `json:"test_commands" is:"text"`
		ActiveWork      string   `json:"active_work" is:"text"`
		Effort          string   `json:"effort" one:"S M L"`
		Binding         Binding  `json:"binding"`
	}
	// Binding is where an obligation is met: a patch, or another brief.
	Binding struct {
		Patch    *Patch
		FollowUp *string
	}
)

// Error is a refused record: the rule it breaks, and where.
type Error struct{ Rule, Path, Msg string }

func (e *Error) Error() string { return e.Rule + ": " + e.Path + ": " + e.Msg }

func refuse(rule, path, format string, a ...any) error {
	return &Error{rule, path, fmt.Sprintf(format, a...)}
}

func idx(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

const space = "\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

type pattern struct {
	re   *regexp.Regexp
	what string
}

var (
	revisionRe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	digestRe   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	nameRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	locatorRe  = regexp.MustCompile("^[^" + space + "]+$")
	textRe     = regexp.MustCompile("[^" + space + "]")
	timeRe     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	segmentRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	outcomeRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	schemeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	coverageRe = regexp.MustCompile(`^\$\.discovery\.coverage\.[a-z]+$`)

	patterns = map[string]pattern{
		"revision":         {revisionRe, "revision (7-64 lower-case hex)"},
		"digest":           {digestRe, "digest (sha256:<64 hex>)"},
		"name":             {nameRe, "name"},
		"role":             {nameRe, "role name"},
		"outcome-revision": {nameRe, "outcome revision name"},
		"locator":          {locatorRe, "locator"},
		"path":             {locatorRe, "repo-relative path"},
		"text":             {textRe, "non-blank text"},
		"time":             {timeRe, "UTC timestamp (YYYY-MM-DDTHH:MM:SSZ)"},
		"outcome":          {outcomeRe, "qualified requirement reference (<cell>:<repo>:REQ-<slug>)"},
	}
)

// Digest names a record, whatever its spacing or key order.
func (h *Handoff) Digest() string { return PatchDigest(h.Canonical()) }

func PatchDigest(raw []byte) string { return "sha256:" + kit.Sha256Hex(raw) }

func (h *Handoff) Canonical() []byte {
	raw, err := json.Marshal(h)
	if err == nil {
		raw, err = verdictsig.Canonical(raw)
	}
	if err != nil {
		panic("handoff: spelling a decoded record: " + err.Error())
	}
	return raw
}

// parseStrict reads one JSON value and refuses a repeated key, which encoding/json would let through.
func parseStrict(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, refuse("malformed", "$", "input is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec, "$")
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, refuse("malformed", "$", "trailing data after the record")
	}
	return v, nil
}

func parseValue(dec *json.Decoder, path string) (any, error) {
	bad := func(err error) (any, error) { return nil, refuse("malformed", path, "%v", err) }
	tok, err := dec.Token()
	if err != nil {
		return bad(err)
	}
	list, object := []any{}, map[string]any{}
	switch tok {
	default:
		return tok, nil
	case json.Delim('['), json.Delim('{'):
	}
	for dec.More() {
		at, key := idx(path, len(list)), ""
		if tok == json.Delim('{') {
			k, err := dec.Token()
			if err != nil {
				return bad(err)
			}
			key, _ = k.(string)
			at = path + "." + key
			if _, dup := object[key]; dup {
				return nil, refuse("duplicate-key", at, "key appears more than once")
			}
		}
		v, err := parseValue(dec, at)
		if err != nil {
			return nil, err
		}
		if tok == json.Delim('{') {
			object[key] = v
		} else {
			list = append(list, v)
		}
	}
	if _, err := dec.Token(); err != nil {
		return bad(err)
	}
	if tok == json.Delim('{') {
		return object, nil
	}
	return list, nil
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	}
	return "number"
}

func wrongType(path, want string, v any) error {
	return refuse("wrong-type", path, "want %s, got %s", want, kindOf(v))
}

// decoder fills a record from a parsed value by the tags of its type, and stops at the first fault.
type decoder struct {
	declaring *workref.Context // completes the references inside the record
	schema    any
}

func (d *decoder) decode(dst, v any, path string) error {
	err := d.value(reflect.ValueOf(dst).Elem(), v, path, "")
	var e *Error
	if errors.As(err, &e) {
		switch {
		case e.Path == "$.schema" && e.Rule == "bad-value":
			e.Rule = "schema-version"
		case e.Path == "$.target.approval.revision":
			e.Rule = "approval"
		case e.Rule == "missing-field" && coverageRe.MatchString(e.Path):
			e.Rule = "coverage"
		}
	}
	return err
}

func (d *decoder) value(dst reflect.Value, v any, path string, tag reflect.StructTag) error {
	if b, ok := dst.Addr().Interface().(*Binding); ok {
		return d.binding(b, v, path)
	}
	switch dst.Kind() {
	case reflect.Pointer:
		if v == nil && tag.Get("json") != "product,omitempty" {
			return nil
		}
		dst.Set(reflect.New(dst.Type().Elem()))
		return d.value(dst.Elem(), v, path, tag)
	case reflect.Struct:
		return d.object(dst, v, path)
	case reflect.Map:
		m, ok := v.(map[string]any)
		if !ok {
			return wrongType(path, "object", v)
		}
		all := map[string]string{}
		for _, k := range kit.SortedKeys(m) {
			if all[k], ok = m[k].(string); !ok {
				return wrongType(path+"."+k, "string", m[k])
			}
		}
		dst.Set(reflect.ValueOf(all))
	case reflect.Slice:
		a, ok := v.([]any)
		if !ok {
			return wrongType(path, "array", v)
		}
		if len(a) == 0 && tag.Get("min") != "" {
			return refuse("bad-value", path, "want at least 1 item(s), got 0")
		}
		dst.Set(reflect.MakeSlice(dst.Type(), len(a), len(a)))
		for i, item := range a {
			if err := d.value(dst.Index(i), item, idx(path, i), tag); err != nil {
				return err
			}
		}
		for i := 0; tag.Get("is") == "path" && i < len(a); i++ {
			if p := dst.Index(i).String(); !deliveryPath(p) {
				return refuse("bad-value", idx(path, i), "%q is not a repo-relative path", p)
			}
		}
	case reflect.Bool:
		b, ok := v.(bool)
		if !ok {
			return wrongType(path, "boolean", v)
		}
		dst.SetBool(b)
	default:
		s, ok := v.(string)
		if !ok {
			return wrongType(path, "string", v)
		}
		s, err := d.text(s, path, tag)
		dst.SetString(s)
		return err
	}
	return nil
}

func (d *decoder) text(s, path string, tag reflect.StructTag) (string, error) {
	if one := strings.Fields(tag.Get("one")); one != nil {
		if tag.Get("json") == "lifecycle" && d.schema == schemaV1 {
			one = one[:len(one)-1]
		}
		if !slices.Contains(one, s) {
			return "", refuse("bad-value", path, "%q is not one of %v", s, one)
		}
	}
	switch is := tag.Get("is"); is {
	case "":
	case "manifest":
		if s != ManifestSchema {
			return "", refuse("schema-version", path, "%q is not %q", s, ManifestSchema)
		}
	case "brief", "declaring":
		r, err := workref.ResolveQualified(s, d.declaring)
		if err != nil {
			return "", refuse("qualified-id", path, "%v", err)
		}
		if is == "declaring" {
			d.declaring = &workref.Context{Cell: r.Cell, Repo: r.Repo}
		}
		return r.Compatibility, nil
	default:
		if p := patterns[is]; !p.re.MatchString(s) {
			return "", refuse("bad-value", path, "%q is not a %s", s, p.what)
		}
	}
	return s, nil
}

func unknownField(m map[string]any, path string, keys ...string) error {
	for _, k := range kit.SortedKeys(m) {
		if !slices.Contains(keys, k) {
			return refuse("unknown-field", path+"."+k, "field is not defined by this version; a reader never drops a field it does not understand")
		}
	}
	return nil
}

func (d *decoder) object(dst reflect.Value, v any, path string) error {
	m, ok := v.(map[string]any)
	if !ok {
		return wrongType(path, "object", v)
	}
	t := dst.Type()
	keys := make([]string, t.NumField())
	for i := range keys {
		keys[i], _, _ = strings.Cut(t.Field(i).Tag.Get("json"), ",")
	}
	switch dst.Addr().Interface().(type) {
	case *Handoff:
		if d.schema = m["schema"]; d.schema != schemaV3 {
			keys = keys[:len(keys)-1]
		}
	case *Discovery:
		if m["coverage"] == nil {
			return refuse("coverage", path+".coverage", "a discovery receipt must state its coverage: what was enumerated and what was unavailable")
		}
	case *Entry:
		if _, ok := m["binding"]; !ok {
			m = maps.Clone(m)
			m["binding"] = nil // refused below as unbound, which says more than a missing key
		}
	}
	if err := unknownField(m, path, keys...); err != nil {
		return err
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return refuse("missing-field", path+"."+k, "required field is absent")
		}
	}
	for i, k := range keys {
		if err := d.value(dst.Field(i), m[k], path+"."+k, t.Field(i).Tag); err != nil {
			return err
		}
	}
	return nil
}

// binding leaves what is empty for checkBinding, which names the obligation it leaves unbound.
func (d *decoder) binding(b *Binding, v any, path string) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return refuse("amend-unbound", path, "binding is %s, not a patch or follow-up binding", kindOf(v))
	}
	if err := unknownField(m, path, "patch", "follow_up"); err != nil {
		return err
	}
	str := func(v any, path string) (string, error) {
		s, ok := v.(string)
		if !ok && v != nil {
			return "", refuse("amend-unbound", path, "want string, got %s", kindOf(v))
		}
		return s, nil
	}
	if v, ok := m["patch"]; ok {
		p, ok := v.(map[string]any)
		if !ok {
			return refuse("amend-unbound", path+".patch", "patch is %s, not a base revision and patch digest", kindOf(v))
		}
		err := unknownField(p, path+".patch", "base_revision", "digest")
		b.Patch = &Patch{}
		if err == nil {
			b.Patch.BaseRevision, err = str(p["base_revision"], path+".patch.base_revision")
		}
		if err == nil {
			b.Patch.Digest, err = str(p["digest"], path+".patch.digest")
		}
		if err != nil {
			return err
		}
	}
	if v, ok := m["follow_up"]; ok {
		if v == nil {
			return refuse("amend-unbound", path+".follow_up", "follow-up must be a brief reference, not null")
		}
		s, err := str(v, path+".follow_up")
		if err == nil && s != "" {
			s, err = d.text(s, path+".follow_up", `is:"brief"`)
		}
		b.FollowUp = &s
		return err
	}
	return nil
}

func deliveryPath(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "~") && !strings.Contains(p, "\\") && !schemeRe.MatchString(p) &&
		!slices.Contains(strings.Split(p, "/"), "..") && !strings.ContainsFunc(p, func(c rune) bool {
		return c < 0x20 || c >= 0x7f && c <= 0x9f || c == 0x061c || c == 0x200e || c == 0x200f || c >= 0x202a && c <= 0x202e || c >= 0x2066 && c <= 0x2069
	})
}

func DecodeHandoff(data []byte) (*Handoff, error) {
	h := &Handoff{}
	tree, err := parseStrict(data)
	if err == nil {
		err = new(decoder).decode(h, tree, "$")
	}
	if err == nil {
		err = checkHandoff(h)
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}

func DecodeManifest(data []byte) (*Manifest, error) {
	m := &Manifest{}
	tree, err := parseStrict(data)
	if err == nil {
		err = new(decoder).decode(m, tree, "$")
	}
	if err == nil {
		err = checkEntries(m)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}
