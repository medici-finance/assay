package board

import (
	"encoding/json"
	"fmt"
	"iter"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/readers"
)

const (
	schemaV1 = "brief-v1"
	schemaV2 = "brief-v2"
	schemaV3 = "brief-v3"
	schemaV4 = "brief-v4"

	// Version is this build's statusgen version, set at link time for a release.
	devVersion = "dev"
)

var Version = devVersion

var hotfixTagRe = regexp.MustCompile(`^(v[0-9]+\.[0-9]+\.[0-9]+)\+hotfix-([0-9a-f]{12})$`)

// HotfixBase is the release a hotfix build was made over.
func HotfixBase(tag string) (base string, ok bool) {
	m := hotfixTagRe.FindStringSubmatch(tag)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// Schemas are the brief schemas this build reads.
func Schemas() []string {
	return slices.Sorted(slices.Values(append(briefdoc.SchemaVersions(), schemaV4)))
}

func reads() readers.Advertisement {
	return readers.NewAdvertisement("statusgen", Version, readers.Operation{Operation: "syntax", Schemas: Schemas(), Semantics: []string{}},
		readers.Operation{Operation: "preflight", Schemas: []string{readers.RequirementsSchema}, Semantics: []string{"required-semantics-v1"}})
}

// VersionJSON is the answer to version --json: what this build is and what it can read.
func VersionJSON() string {
	first := map[string]string{schemaV1: "v0.9.0", schemaV2: "v1.0.0", schemaV3: "v1.0.50"}
	for _, s := range Schemas() {
		if first[s] == "" {
			first[s] = Version
		}
	}
	out, _ := json.Marshal(struct {
		Version      string                `json:"version"`
		Schemas      []string              `json:"briefSchemas"`
		FirstRelease map[string]string     `json:"briefSchemaFirstRelease"`
		Reads        readers.Advertisement `json:"readerCapabilities"`
	}{Version, Schemas(), first, reads()})
	return string(out)
}

// BriefFile is a typed brief: its frontmatter and the sections the rules read.
type BriefFile struct {
	Path, Brief, Title                          string
	Wave                                        int
	Depends, Unblocks                           []string
	Effort, Gate, GateWhy, Why, Value, Domain   string
	Risk                                        map[string]string
	Issues                                      []int
	DecisionIssue                               int
	Ruling, Schema, Authored                    string
	Sources                                     []string
	ExecTier, ExecTierWhy, IndependenceOverride string
	BlockedBy, HomedIn, DeliverableRepo         string
	TrackedIn                                   []string
	Delivery                                    []DeliveryClaim
	Measures, Budget, Outcome, OutcomeRevision  *string
	SplitFrom                                   string
	Withdrawal                                  *Withdrawal
	Satisfies                                   []string
	Design                                      string
	Consumers                                   []string
	ConsumersProse                              string
	Shards                                      []Shard
	Evidence, Verify, Body                      string
	bodyLine                                    int // file line before the body's first
	DeclaredPaths, DeclaredRaw                  []string
	Version                                     int
	versioned                                   bool // it says so itself
	Gates, Feathers                             []GraphEdge
	ID                                          string
	Supersedes                                  []string
	Handoffs                                    []Handoff
	Requires                                    []string // milestones
	pins                                        []pin
	typed                                       bool // its id was spelled as brief-v4 spells one
	verifyRows                                  []VerifyRow
}

// GraphEdge is one gates: or feathers: entry.
type GraphEdge struct {
	Ref, Type, Reason string
	state, why        string // already judged, for a gate on a milestone
}

type Shard struct {
	Name  string
	Files []string
}

type Handoff struct{ Consumer, Spelling, Needs, Contract string }

type briefParse struct {
	file *BriefFile // nil when the file is not a typed brief
	err  error
}

var briefNameRe = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)

func briefNum(path string) (string, bool) {
	m := briefNameRe.FindStringSubmatch(filepath.Base(path))
	if m == nil {
		return "", false
	}
	return m[1], true
}

func (v *View) briefPaths(s *Stream) (out []string) {
	entries, _ := v.readDir(s.Dir)
	for _, e := range entries {
		if name := e.Name(); !e.IsDir() && strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md") {
			out = append(out, filepath.Join(s.Dir, name))
		}
	}
	slices.Sort(out)
	return out
}

// briefFile is the first file in a stream's directory with that number, "" when there is none.
func (v *View) briefFile(s *Stream, num string) string {
	entries, _ := v.readDir(s.Dir)
	for _, e := range entries {
		if n, ok := briefNum(e.Name()); ok && n == num {
			return filepath.Join(s.Dir, e.Name())
		}
	}
	return ""
}

func (v *View) brief(path string) (*BriefFile, error) {
	hit, ok := v.parsed[path]
	if !ok {
		raw, err := v.read(path)
		if hit.err = err; err == nil {
			hit.file, hit.err = parseBrief(path, string(raw), v.pinnedVersion)
		}
		v.parsed[path] = hit
	}
	return hit.file, hit.err
}

// Card is a typed brief with the README row it belongs to. Num is "" when the file name carries none.
type Card struct {
	*Stream
	File *BriefFile
	Num  string
	Row  *Brief
}

func (c Card) label() string { return c.Name + "/brief-" + c.Num }
func (c Card) id() string    { return c.Name + "/" + c.Num }

// cards walks every readable typed brief of the streams, in stream and then path order.
func (v *View) cards(streams []*Stream) iter.Seq[Card] {
	return func(yield func(Card) bool) {
		for _, s := range streams {
			for _, path := range v.briefPaths(s) {
				bf, err := v.brief(path)
				if err != nil || bf == nil {
					continue
				}
				num, _ := briefNum(path)
				if !yield(Card{s, bf, num, s.row(num)}) {
					return
				}
			}
		}
	}
}

// settledCards are those whose row says verified or done.
func (v *View) settledCards(streams []*Stream) iter.Seq[Card] {
	return func(yield func(Card) bool) {
		for c := range v.cards(streams) {
			if c.Num != "" && c.Row != nil && settled(c.Row.Status) && !yield(c) {
				return
			}
		}
	}
}

// isTyped is whether a document opens with frontmatter at all.
func hasFrontmatter(content string) bool {
	first, _, _ := strings.Cut(content, "\n")
	return strings.TrimSpace(first) == "---"
}

// briefBody is the text after the frontmatter, or everything when there is none to split off.
func briefBody(raw string) string {
	content := strings.ReplaceAll(raw, "\r\n", "\n")
	if hasFrontmatter(content) {
		if _, body, err := briefdoc.Split(content); err == nil {
			return body
		}
	}
	return content
}

func sectionsOf(raw string) (verify, evidence string) {
	body := briefBody(raw)
	return briefdoc.Section(body, "Verify", true), briefdoc.Section(body, "Evidence", false)
}

func v2Family(schema string) bool { return in(schema, schemaV2, schemaV3, schemaV4) }

// fieldReader takes typed values out of frontmatter, collecting every complaint in reading order.
type fieldReader struct {
	data map[string]any
	bad  []string
}

func (r *fieldReader) badf(format string, a ...any) { r.bad = append(r.bad, fmt.Sprintf(format, a...)) }

func (r *fieldReader) text(key string, to *string) {
	r.textOr(key, "", func(s string) { *to = s })
}

func (r *fieldReader) textOr(key, hint string, set func(string)) {
	val, ok := r.data[key]
	if !ok {
		return
	}
	if s, ok := val.(string); ok {
		set(s)
		return
	}
	r.badf("%s must be a string%s", key, hint)
}

func (r *fieldReader) number(key string, to *int) {
	switch n := r.data[key].(type) {
	case int:
		*to = n
	case int64:
		*to = int(n)
	default:
		if _, ok := r.data[key]; ok {
			r.badf("%s must be an integer", key)
		}
	}
}

func field[T any](r *fieldReader, key string, to *T, parse func(any) (T, error)) {
	val, ok := r.data[key]
	if !ok {
		return
	}
	out, err := parse(val)
	if err != nil {
		r.badf("%s: %v", key, err)
		return
	}
	*to = out
}

func listOf[T any](v any, want string, item func(any) (T, bool)) ([]T, error) {
	if v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list")
	}
	out := make([]T, 0, len(items))
	for _, it := range items {
		val, ok := item(it)
		if !ok {
			return nil, fmt.Errorf("must be a list of %s", want)
		}
		out = append(out, val)
	}
	return out, nil
}

func stringList(v any) ([]string, error) {
	return listOf(v, "strings", func(it any) (string, bool) { s, ok := it.(string); return s, ok })
}

func intList(v any) ([]int, error) {
	return listOf(v, "integers", func(it any) (int, bool) {
		if n, ok := it.(int64); ok {
			return int(n), true
		}
		n, ok := it.(int)
		return n, ok
	})
}

func riskAnswers(v any) (map[string]string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("must be a mapping")
	}
	keys := briefdoc.RiskKeys()
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, fmt.Errorf("missing canonical risk key %q (all four required: %s)", k, strings.Join(keys, ", "))
		}
	}
	out := map[string]string{}
	for k, val := range m {
		if !in(k, keys...) {
			return nil, fmt.Errorf("unknown risk key %q (exactly the four canonical keys are allowed)", k)
		}
		s, _ := val.(string)
		if s != "yes" && s != "no" {
			return nil, fmt.Errorf("%s must be yes or no", k)
		}
		out[k] = s
	}
	return out, nil
}

func (bf *BriefFile) anyRisk() bool {
	for _, v := range bf.Risk {
		if v == "yes" {
			return true
		}
	}
	return false
}

func shardList(v any) (out []Shard, err error) {
	if v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list of {name, files} mappings")
	}
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("entry %d must be a mapping with name: and files:", i+1)
		}
		for k := range m {
			if k != "name" && k != "files" {
				return nil, fmt.Errorf("entry %d has unknown key %q (only name and files are defined)", i+1, k)
			}
		}
		name, ok := m["name"].(string)
		if !ok {
			return nil, fmt.Errorf("entry %d: name must be a string", i+1)
		}
		files, err := stringList(m["files"])
		if err != nil {
			return nil, fmt.Errorf("entry %d files: %v", i+1, err)
		}
		out = append(out, Shard{name, files})
	}
	return out, nil
}

func (r *fieldReader) delivery() (out []DeliveryClaim) {
	val, ok := r.data["delivery"]
	list, isList := val.([]any)
	if ok && !isList {
		r.badf("delivery must be a list")
	}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			r.badf("delivery: each entry must be a mapping")
			continue
		}
		var c DeliveryClaim
		for _, f := range []struct {
			key string
			to  *string
		}{{"in", &c.In}, {"covers", &c.Covers}, {"note", &c.Note}} {
			if val, ok := m[f.key]; ok {
				if *f.to, ok = val.(string); !ok {
					r.badf("delivery: %s must be a string", f.key)
				}
			}
		}
		out = append(out, c)
	}
	return out
}

func parseBrief(path, raw string, pinned func(string) string) (*BriefFile, error) {
	if !hasFrontmatter(raw) {
		return nil, nil
	}
	front, body, err := briefdoc.Split(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	r := &fieldReader{}
	if err := yaml.Unmarshal([]byte(front), &r.data); err != nil {
		return nil, fmt.Errorf("%s: frontmatter: %w", path, err)
	}
	schema, _ := r.data["schema"].(string)
	known := Schemas()
	if !in(schema, known...) {
		if !strings.HasPrefix(schema, "brief-v") {
			return nil, nil
		}
		pin := "this repo pins no statusgen in .assay-versions"
		if p := pinned(path); p != "" {
			pin = "this repo pins statusgen " + p + " in .assay-versions"
		}
		return nil, fmt.Errorf("%s: unsupported brief schema — needs schema %s, but this statusgen (%s) supports only %s; %s is supported from a later statusgen release (spec/brief-v1.md §Schema versions lists the first release per schema); %s. Upgrade statusgen (assay:upgrade-assay) — schema evolution fails closed and is never exempted (#271)", path, schema, Version, strings.Join(known, ", "), schema, pin)
	}
	var missing []string
	for _, k := range strings.Fields("brief title wave depends unblocks effort gate risk issues authored sources") {
		if _, ok := r.data[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s: missing required field(s): %s", path, strings.Join(missing, ", "))
	}
	bf := &BriefFile{Path: path, Schema: schema}
	pointer := func(to **string) func(string) { return func(s string) { *to = &s } }
	trimmed := func(to *string) func(string) { return func(s string) { *to = strings.TrimSpace(s) } }
	r.text("brief", &bf.Brief)
	r.text("title", &bf.Title)
	r.number("wave", &bf.Wave)
	field(r, "depends", &bf.Depends, stringList)
	field(r, "unblocks", &bf.Unblocks, stringList)
	r.text("effort", &bf.Effort)
	r.text("gate", &bf.Gate)
	field(r, "risk", &bf.Risk, riskAnswers)
	field(r, "issues", &bf.Issues, intList)
	bf.Authored, _ = r.data["authored"].(string)
	field(r, "sources", &bf.Sources, stringList)
	for _, f := range []struct {
		key string
		to  *string
	}{{"gate-why", &bf.GateWhy}, {"exec-tier", &bf.ExecTier}, {"exec-tier-why", &bf.ExecTierWhy}, {"blocked-by", &bf.BlockedBy}} {
		r.text(f.key, f.to)
	}
	r.textOr("measures", "", pointer(&bf.Measures))
	r.text("homed-in", &bf.HomedIn)
	r.text("deliverable_repo", &bf.DeliverableRepo)
	field(r, "tracked-in", &bf.TrackedIn, stringList)
	bf.Delivery = r.delivery()
	r.text("split-from", &bf.SplitFrom)
	if schema == schemaV3 || schema == schemaV4 {
		bf.Withdrawal = r.withdrawal()
	}
	field(r, "parallel-streams", &bf.Shards, shardList)
	r.text("value", &bf.Value)
	r.text("domain", &bf.Domain)
	r.text("why", &bf.Why)
	if s, ok := r.data["consumers"].(string); ok {
		bf.ConsumersProse = s
	} else {
		field(r, "consumers", &bf.Consumers, stringList)
	}
	field(r, "satisfies", &bf.Satisfies, stringList)
	r.text("design", &bf.Design)
	switch b := r.data["budget"].(type) {
	case string:
		bf.Budget = &b
	case int, int64, float64:
		s := fmt.Sprint(b)
		bf.Budget = &s
	default:
		if _, ok := r.data["budget"]; ok {
			r.badf(`budget must be a scalar like "400k tokens" or "25 USD"`)
		}
	}
	r.textOr("outcome", " (a requirement id REQ-<slug>, or none)", pointer(&bf.Outcome))
	r.textOr("outcome-revision", " (the approved product target revision the brief was selected against)", pointer(&bf.OutcomeRevision))
	r.number("decision-issue", &bf.DecisionIssue)
	r.textOr("ruling", " (an issue-comment URL)", trimmed(&bf.Ruling))
	r.textOr("independence-override", ` ("human:<name> YYYY-MM-DD <reason>")`, trimmed(&bf.IndependenceOverride))
	if v2Family(schema) {
		r.v2Keys(bf)
	}
	if schema == schemaV4 {
		r.v4Keys(bf)
	} else if _, ok := r.data["requires-milestones"]; ok {
		r.badf("requires-milestones needs schema brief-v4 — a %s reader tolerates the unknown key and would silently drop the start requirement", schema)
	}
	if v2Family(schema) && schema != schemaV4 && strings.HasPrefix(bf.Brief[strings.LastIndexByte(bf.Brief, ':')+1:], "b-") {
		r.badf("brief %q uses the prefixed b- definition form, which only schema brief-v4 defines", bf.Brief)
	}
	r.handoffs(bf)
	if len(r.bad) > 0 {
		return nil, fmt.Errorf("%s: %s", path, strings.Join(r.bad, "; "))
	}
	bf.Evidence = briefdoc.Section(body, "Evidence", false)
	bf.Verify = briefdoc.Section(body, "Verify", true)
	bf.Body = body
	bf.bodyLine = strings.Count(front, "\n") + 3
	bf.DeclaredPaths, bf.DeclaredRaw = contextFiles(body)
	return bf, nil
}

// pinnedVersion is the statusgen pin of the nearest .assay-versions above a brief.
func (v *View) pinnedVersion(path string) string {
	dir := filepath.Dir(path)
	for _, d := range []string{dir, filepath.Dir(dir), v.root} {
		raw, err := v.read(filepath.Join(d, ".assay-versions"))
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			if f := strings.Fields(line); len(f) >= 2 && f[0] == "statusgen" {
				return f[1]
			}
		}
		return ""
	}
	return ""
}

var (
	filesLabelRe = regexp.MustCompile(`^\s*files:\s*(.*)$`)
	backtickRe   = regexp.MustCompile("`([^`]+)`")
	linkTextRe   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

func cleanDeclared(s string) string {
	return strings.TrimSpace(strings.TrimRight(strings.Trim(strings.TrimSpace(s), "`"), ",;"))
}

// contextFiles reads the Context section's files: label two ways: the paths it plainly names, and every
// token of it. The second is nil when a value cannot be tokenised.
func contextFiles(body string) (paths, raw []string) {
	lines := strings.Split(briefdoc.Section(body, "Context", true), "\n")
	at := slices.IndexFunc(lines, filesLabelRe.MatchString)
	if at < 0 {
		return nil, nil
	}
	inline := strings.TrimSpace(filesLabelRe.FindStringSubmatch(lines[at])[1])
	addPath := func(tok string) {
		if tok = cleanDeclared(tok); strings.ContainsAny(tok, "/.") && !slices.Contains(paths, tok) {
			paths = append(paths, tok)
		}
	}
	isBullet := func(t string) bool { return strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") }
	unbullet := func(t string) string { return strings.TrimPrefix(strings.TrimPrefix(t, "- "), "* ") }
	var values []string
	if inline != "" {
		value := inline
		for _, l := range lines[at+1:] {
			t := strings.TrimSpace(l)
			if t == "" || l == t {
				break
			}
			value += " " + t
		}
		values = []string{value}
		if first := strings.Fields(strings.ToLower(inline))[0]; strings.Trim(first, "—–-:;,.") != "none" {
			for _, tok := range strings.FieldsFunc(linkTextRe.ReplaceAllString(inline, "$1"), func(r rune) bool {
				return strings.ContainsRune(", \t`", r)
			}) {
				addPath(tok)
			}
		}
	} else {
		var block []string
		for _, l := range lines[at+1:] {
			t := strings.TrimSpace(l)
			if t == "" || !isBullet(t) && l == t {
				break
			}
			block = append(block, l)
			values = append(values, unbullet(t))
		}
		spans := backtickRe.FindAllStringSubmatch(strings.Join(block, "\n"), -1)
		for _, m := range spans {
			addPath(m[1])
		}
		for _, l := range block {
			t := unbullet(linkTextRe.ReplaceAllString(strings.TrimSpace(l), "$1"))
			if f := strings.Fields(t); len(spans) == 0 && len(f) > 0 {
				addPath(f[0])
			}
		}
	}
	for _, val := range values {
		val = linkTextRe.ReplaceAllString(val, "$1")
		if strings.Count(val, "`")%2 != 0 {
			return paths, nil
		}
		var toks []string
		for _, m := range backtickRe.FindAllStringSubmatch(val, -1) {
			toks = append(toks, m[1])
		}
		toks = append(toks, strings.FieldsFunc(backtickRe.ReplaceAllString(val, " "), func(r rune) bool {
			return strings.ContainsRune(", \t", r)
		})...)
		for _, tok := range toks {
			if tok = cleanDeclared(tok); tok != "" && !slices.Contains(raw, tok) {
				raw = append(raw, tok)
			}
		}
	}
	return paths, raw
}

// lettersOnly folds text to lower-case words for comparing two sentences.
func lettersOnly(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

func thinWhy(why, title string) string {
	const least = 25
	if n := len(strings.TrimSpace(why)); n < least {
		return fmt.Sprintf("only %d characters (want at least %d) — reads like a placeholder, not a rationale", n, least)
	}
	w, t := lettersOnly(why), lettersOnly(title)
	if w != "" && t != "" && (strings.Contains(t, w) || strings.Contains(w, t)) {
		return "restates the title instead of giving independent rationale"
	}
	return ""
}

func (r *fieldReader) v2Keys(bf *BriefFile) {
	bf.Version = 1
	_, bf.versioned = r.data["version"]
	r.number("version", &bf.Version)
	field(r, "gates", &bf.Gates, func(v any) ([]GraphEdge, error) { return edgeList(v, true) })
	field(r, "feathers", &bf.Feathers, func(v any) ([]GraphEdge, error) { return edgeList(v, false) })
	r.text("id", &bf.ID)
	field(r, "supersedes", &bf.Supersedes, stringList)
	var rows []struct{}
	field(r, "verify", &rows, verifyMeta)
}

// edgeList reads gates (always a full mapping) or feathers (a bare reference is a build dependency).
func edgeList(v any, full bool) (out []GraphEdge, err error) {
	if v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("must be a list")
	}
	refKey, shape := "ref", "reference string or a mapping with ref, type and reason"
	if full {
		refKey, shape = "on", "mapping with on, type and reason"
	}
	for i, it := range items {
		if s, ok := it.(string); ok && !full {
			out = append(out, GraphEdge{Ref: s, Type: "build-dep"})
			continue
		}
		m, ok := it.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("entry %d must be a %s", i+1, shape)
		}
		for k := range m {
			if k != refKey && k != "type" && k != "reason" {
				return nil, fmt.Errorf("entry %d has unknown key %q (only %s, type and reason are defined)", i+1, k, refKey)
			}
		}
		e := GraphEdge{Type: "build-dep"}
		if e.Ref, _ = m[refKey].(string); e.Ref == "" {
			return nil, fmt.Errorf("entry %d: %s must be a non-empty string", i+1, refKey)
		}
		for _, f := range []struct {
			key string
			to  *string
		}{{"type", &e.Type}, {"reason", &e.Reason}} {
			val, present := m[f.key]
			if !present && full {
				return nil, fmt.Errorf("entry %d: %s is required", i+1, f.key)
			}
			if s, ok := val.(string); ok {
				*f.to = s
			} else if present {
				return nil, fmt.Errorf("entry %d: %s must be a string", i+1, f.key)
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// verifyMeta checks the verify: list's shape; nothing reads its values.
func verifyMeta(v any) ([]struct{}, error) {
	items, ok := v.([]any)
	if v != nil && !ok {
		return nil, fmt.Errorf("must be a list of {id, target} mappings")
	}
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("entry %d must be a mapping with id and/or target", i+1)
		}
		for k := range m {
			if k != "id" && k != "target" {
				return nil, fmt.Errorf("entry %d has unknown key %q (only id and target are defined)", i+1, k)
			}
		}
		for _, k := range []string{"id", "target"} {
			if val, ok := m[k]; ok {
				if _, ok := val.(string); !ok {
					return nil, fmt.Errorf("entry %d: %s must be a string", i+1, k)
				}
			}
		}
	}
	return nil, nil
}

func (r *fieldReader) handoffs(bf *BriefFile) {
	val, ok := r.data["handoffs"]
	if !ok {
		return
	}
	if !v2Family(bf.Schema) {
		r.badf("handoffs: needs schema brief-v2 or later — a %s reader tolerates the unknown key, so the handoff would be in force for no reader", bf.Schema)
		return
	}
	items, ok := val.([]any)
	if val != nil && !ok {
		r.badf("handoffs: must be a list of {consumer, needs, contract} mappings")
	}
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			r.badf("handoffs: entry %d must be a mapping with consumer, needs and contract", i+1)
			continue
		}
		before := len(r.bad)
		for k := range m {
			if !in(k, "consumer", "needs", "contract") {
				r.badf("handoffs: entry %d has unknown key %q (only consumer, needs and contract are defined)", i+1, k)
			}
		}
		h := Handoff{}
		h.Consumer, _ = m["consumer"].(string)
		h.Needs, _ = m["needs"].(string)
		h.Consumer, h.Needs = strings.TrimSpace(h.Consumer), strings.TrimSpace(h.Needs)
		switch c := m["contract"].(type) {
		case int, int64:
			h.Contract = fmt.Sprint(c)
		case string:
			h.Contract = briefdoc.NormalizeRowID(c)
		}
		switch {
		case h.Consumer == "":
			r.badf("handoffs: entry %d needs consumer: a brief id", i+1)
		case h.Needs == "" || strings.ContainsAny(h.Needs, "\r\n"):
			r.badf("handoffs: entry %d needs needs: one non-empty line naming what the consumer builds on", i+1)
		case h.Contract == "":
			r.badf("handoffs: entry %d needs contract: the id of this brief's Verify row that proves the handoff", i+1)
		}
		h.Spelling = h.Consumer
		var err error
		if len(r.bad) == before {
			h.Consumer, err = consumerKey(h.Spelling, bf.Schema)
		}
		switch {
		case len(r.bad) > before:
		case err != nil:
			r.badf("handoffs: entry %d: consumer %q %v", i+1, h.Spelling, err)
		case slices.ContainsFunc(bf.Handoffs, func(o Handoff) bool { return o.Consumer == h.Consumer }):
			r.badf("handoffs: consumer %s is named twice — one handoff per consumer", h.Consumer)
		default:
			bf.Handoffs = append(bf.Handoffs, h)
		}
	}
}
