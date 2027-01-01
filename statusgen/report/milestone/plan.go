package milestone

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

const schema = "milestone-v1"

// record is one version of one milestone.
type record struct {
	path, key             string // key is <cell>:<repo>:<stream>:m-<NN>
	version               uint64
	title, owner          string
	contributes, requires []workref.Result
	evidence              []string // of every criterion, each once
	criteria              []criterion
}

type criterion struct {
	id                     string
	contributors, evidence []string
}

func (r record) ref() string { return refOf(r.key, r.version) }

func refOf(key string, version uint64) string { return key + "@" + strconv.FormatUint(version, 10) }

func pin(r workref.Result) string { return refOf(r.String(), r.Revision) }

// plan is what one stream says about its milestones. A record that is wrong is refused, one
// that cannot be judged is unknown, and with either the plan is no complete list.
type plan struct {
	records          []record
	refused, unknown []gap
	unlisted         int // how many are unknown only because nobody listed the files
}

type gap struct{ path, why string }

func (p *plan) refuse(at, format string, a ...any) {
	p.refused = append(p.refused, gap{at, fmt.Sprintf(format, a...)})
}

func (p *plan) doubt(at, format string, a ...any) {
	p.unknown = append(p.unknown, gap{at, fmt.Sprintf(format, a...)})
}

// scope is the repository whose names a reference may leave out.
type scope struct {
	owner *workref.Context
	reg   workref.Registry
}

func scopeOf(t *tree.Tree) (scope, error) {
	r := t.Reg
	if len(r.Aliases) == 0 {
		return scope{}, errors.New("no docs/streams/graph-repos.yaml alias registry")
	}
	var roots []workref.Root
	var published []string
	for alias, a := range r.Aliases {
		roots = append(roots, workref.Root{Cell: a.Cell, Repo: alias})
		if !a.Unpublished {
			published = append(published, alias)
		}
	}
	reg, err := workref.NewRegistry(roots, nil)
	if err != nil {
		return scope{}, fmt.Errorf("alias registry: %w", err)
	}
	self := r.Self
	if self == "" {
		if len(published) != 1 {
			return scope{}, errors.New("alias registry names no self alias and not exactly one published alias")
		}
		self = published[0]
	}
	if _, ok := r.Aliases[self]; !ok {
		return scope{}, fmt.Errorf("self alias %q is not in the alias registry", self)
	}
	return scope{&workref.Context{Cell: r.Cell, Repo: self}, reg}, nil
}

// readPlan reads a stream's milestones; nil means the stream has none by its own word.
func readPlan(t *tree.Tree, s *tree.Stream, sc scope, caps readercaps.Advertisement) *plan {
	p := &plan{}
	raw := s.Meta["reader-requirements"]
	if raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	var need readercaps.Requirements
	if err == nil {
		need, err = readercaps.DecodeRequirements(b)
	}
	if err != nil {
		p.doubt("README.md", "reader-requirements unreadable: %v; milestone opt-in could not be checked", err)
		return p
	}
	if !slices.ContainsFunc(need.Required, func(o readercaps.Operation) bool {
		return slices.Contains(o.Schemas, schema) || slices.Contains(o.Semantics, schema)
	}) {
		return nil
	}
	if res := readercaps.Assess(need, readercaps.Observation{State: readercaps.Current, Advertisement: caps}); res.State != readercaps.Supported {
		p.doubt("README.md", "this statusgen does not support this stream's reader-requirements (%s: %s); milestone records are not read, coverage unknown", res.State, res.Reason)
		return p
	}
	entries, err := t.Entries(path.Join(s.Path, "milestones"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		p.doubt("milestones", "opted-in stream has no canonical milestones directory; coverage unknown, not an empty plan")
		return p
	case err != nil:
		p.doubt("milestones", "milestones directory unreadable: %v; coverage unknown, not an empty plan", err)
		return p
	}
	byRef := map[string][]record{}
	for _, e := range entries {
		at := "milestones/" + e.Name
		switch {
		case !e.Mode.IsRegular():
			p.refuse(at, "not a regular file (%s); a milestone location must not be a link or nested path", e.Mode)
		case e.Name == "README.md":
		case !fileRe.MatchString(e.Name):
			p.doubt(at, "unrecognized entry in the milestones directory; it may hide a record")
		case e.Err != nil:
			p.doubt(at, "record unreadable: %v", e.Err)
		default:
			if r, ok := parse(p, sc, s.Name, at, string(e.Raw), t.Paths); ok {
				byRef[r.ref()] = append(byRef[r.ref()], r)
			}
		}
	}
	for ref, rs := range byRef {
		if len(rs) == 1 {
			p.records = append(p.records, rs[0])
			continue
		}
		for _, r := range rs {
			p.refuse(r.path, "duplicate record for %s; exactly one record per identity and contract version, so none is loaded", ref)
		}
	}
	slices.SortFunc(p.records, func(a, b record) int { return strings.Compare(a.ref(), b.ref()) })
	return p
}

var (
	fileRe      = regexp.MustCompile(`^m-[0-9]{2,}-[a-z0-9][a-z0-9-]*\.md$`)
	criterionRe = regexp.MustCompile(`^C[0-9]{2,}$`)
	// a title that is only a wave, or only an id in any of its forms
	labelRe  = regexp.MustCompile(`(?i)^(([a-z0-9-]+[:/]){0,3}[mb]-?[0-9]+(@[0-9]+)?|wave[ -]?[0-9]+|w[0-9]+)$`)
	fields   = []string{"schema", "milestone", "contract-version", "title", "owner", "sources", "contributes", "requires-milestones"}
	sections = []string{"Outcome", "Supported scope", "Acceptance", "Coverage", "Prerequisites", "Acceptance authority", "Change and open decisions"}
)

// parse reads one record. paths says what the repository holds; nil leaves provenance unchecked.
func parse(p *plan, sc scope, stream, at, raw string, paths map[string]tree.PathKind) (r record, ok bool) {
	ok = true
	bad := func(format string, a ...any) { p.refuse(at, format, a...); ok = false }
	block, body, err := briefdoc.Split(raw)
	var m map[string]any
	if err == nil {
		m, err = briefdoc.ParseMapping(block)
	}
	if err != nil {
		bad("frontmatter: %v", err)
		return r, false
	}
	for k := range m {
		if !slices.Contains(fields, k) {
			bad("unknown key %q (closed milestone-v1 key set)", k)
		}
	}
	for _, k := range fields {
		if _, has := m[k]; !has {
			bad("missing required key %q", k)
		}
	}
	if !ok {
		return r, false
	}
	list := func(k string) []string {
		xs, isList := m[k].([]any)
		var out []string
		for _, x := range xs {
			s, isText := x.(string)
			isList = isList && isText
			out = append(out, s)
		}
		if !isList {
			bad("%s must be an array of strings", k)
			return nil
		}
		return out
	}
	resolve := func(what, ref string, kind workref.Profile) (workref.Result, bool) {
		x, err := workref.Resolve(ref, sc.owner, sc.reg, kind)
		if err != nil {
			bad("%s %q: %v", what, ref, err)
		}
		return x, err == nil
	}
	if m["schema"] != schema {
		bad("schema must be %s", schema)
	}
	version, _ := m["contract-version"].(int)
	if version < 1 {
		bad("contract-version must be a positive integer")
	}
	r.path, r.version = at, uint64(max(version, 0))
	r.title, _ = m["title"].(string)
	if t := strings.TrimSpace(r.title); t == "" || labelRe.MatchString(t) {
		bad("title must state a useful outcome, not only an ID or wave label")
	}
	if r.owner, _ = m["owner"].(string); strings.TrimSpace(r.owner) == "" {
		bad("owner must be a non-empty string")
	}
	switch key, isText := m["milestone"].(string); {
	case !isText:
		bad("milestone must be a string")
	case strings.Contains(key, "@"):
		bad("milestone key carries a version selector; the version comes only from contract-version")
	case ok:
		x, err := workref.Resolve(refOf(key, r.version), nil, sc.reg, workref.TypedMilestone)
		if err != nil {
			bad("milestone %q: %v", key, err)
		} else if r.key = x.String(); x.Cell != sc.owner.Cell || x.Repo != sc.owner.Repo || x.Stream != stream {
			bad("milestone %q is owned by %s:%s:%s, not this record's location %s:%s:%s", key, x.Cell, x.Repo, x.Stream, sc.owner.Cell, sc.owner.Repo, stream)
		}
	}
	sources := list("sources")
	if len(sources) == 0 {
		bad("sources must be a non-empty array of strings")
	}
	covered := map[string]bool{}
	for _, ref := range list("contributes") {
		x, good := resolve("contributes", ref, workref.TypedBrief)
		if _, twice := covered[x.LogicalKey]; good && twice {
			bad("contributes names %s twice", x.LogicalKey)
		} else if good {
			covered[x.LogicalKey] = false
			r.contributes = append(r.contributes, x)
		}
	}
	for _, ref := range list("requires-milestones") {
		if x, good := resolve("requires-milestones", ref, workref.TypedMilestone); good {
			r.requires = append(r.requires, x)
		}
	}
	for _, s := range sections {
		if !briefdoc.HasContent(briefdoc.Section(body, s, false)) {
			bad("body section %q is missing or empty", s)
		}
	}
	if !ok {
		return r, false
	}
	var criteria []string
	rows := table(briefdoc.Section(body, "Acceptance", false), "ID")
	if len(rows) == 0 {
		bad("Acceptance must hold a criterion table whose first column is ID")
	}
	for _, c := range rows {
		switch {
		case !criterionRe.MatchString(c[0]):
			bad("criterion ID %q must match C<NN>", c[0])
		case slices.Contains(criteria, c[0]):
			bad("criterion %s is defined twice", c[0])
		default:
			criteria = append(criteria, c[0])
		}
	}
	mapped := map[string][]string{}
	from := map[string][]string{}
	rows = table(briefdoc.Section(body, "Coverage", false), "Criterion", "Contributors", "Evidence")
	if rows == nil {
		bad("Coverage must hold a Criterion | Contributors | Evidence table")
	}
	for _, c := range rows {
		_, twice := mapped[c[0]]
		switch {
		case len(c) < 3:
			bad("coverage row %q has fewer than three cells", strings.Join(c, " | "))
			continue
		case !slices.Contains(criteria, c[0]):
			bad("coverage names undefined criterion %q", c[0])
			continue
		case twice:
			bad("criterion %s is mapped twice in Coverage", c[0])
			continue
		}
		mapped[c[0]] = items(c[2])
		for _, ref := range items(c[1]) {
			x, good := resolve("criterion "+c[0]+" contributor", ref, workref.TypedBrief)
			if _, listed := covered[x.LogicalKey]; good && !listed {
				bad("criterion %s names contributor %s, which is not in contributes", c[0], x.LogicalKey)
			} else if good {
				covered[x.LogicalKey] = true
				from[c[0]] = append(from[c[0]], x.LogicalKey)
			}
		}
	}
	if !ok {
		return r, false
	}
	check := func(what, ref string) {
		file, _, _ := strings.Cut(ref, "#")
		clean := path.Clean(file)
		switch {
		case file == "" || strings.Contains(file, "://") || strings.ContainsAny(ref, " \t"):
			p.doubt(at, "%s %q is not a repository path; it cannot be checked offline", what, ref)
		case strings.HasPrefix(file, "/") || !fs.ValidPath(clean) || clean != strings.TrimSuffix(file, "/"):
			bad("%s %q escapes or is not a clean repository-relative path", what, ref)
		case paths == nil:
			p.unlisted++
			p.doubt(at, "%s %q: repository tree unavailable; provenance unknown", what, ref)
		case paths[clean] == tree.Absent:
			p.doubt(at, "%s %q could not be read: there is no such file", what, ref)
		}
	}
	for _, c := range criteria {
		evidence, has := mapped[c]
		r.criteria = append(r.criteria, criterion{c, from[c], evidence})
		if !has {
			p.doubt(at, "criterion %s has no coverage row; it is uncovered, not satisfied", c)
		} else if len(from[c])+len(evidence) == 0 {
			p.doubt(at, "criterion %s has neither a contributing brief nor existing evidence (unmapped work)", c)
		}
		for _, e := range evidence {
			if check("criterion "+c+" evidence", e); !slices.Contains(r.evidence, e) {
				r.evidence = append(r.evidence, e)
			}
		}
	}
	for _, x := range r.contributes {
		if !covered[x.LogicalKey] {
			p.doubt(at, "contribution %s maps to no acceptance criterion (unmapped work)", x.LogicalKey)
		}
	}
	for _, s := range sources {
		check("source", s)
	}
	return r, ok
}

// table returns the rows of the section's first table, when its header starts with head.
func table(section string, head ...string) [][]string {
	var out [][]string
	seen := false
	for l := range strings.Lines(section) {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") {
			if seen {
				break
			}
			continue
		}
		cells := strings.Split(strings.TrimSuffix(l[1:], "|"), "|")
		for i, c := range cells {
			cells[i] = strings.TrimSpace(strings.ReplaceAll(c, "`", ""))
		}
		if strings.Trim(strings.Join(cells, ""), ":-") == "" {
			continue
		}
		if !seen {
			if seen = true; len(cells) < len(head) || !strings.EqualFold(strings.Join(cells[:len(head)], "|"), strings.Join(head, "|")) {
				return nil
			}
			out = [][]string{}
			continue
		}
		out = append(out, cells)
	}
	return out
}

func items(cell string) (out []string) {
	for _, v := range strings.Split(cell, ",") {
		if v = strings.TrimSpace(v); v != "" && v != "—" && v != "-" && !strings.EqualFold(v, "none") {
			out = append(out, v)
		}
	}
	return out
}
