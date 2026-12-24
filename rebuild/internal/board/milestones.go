package board

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/readers"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// A stream whose README asks for readers of milestone-v1 keeps its plan in milestones/, one record a file. This version
// does not say it reads milestone-v1, so today every such plan is held unknown and no record is opened.

const milestoneSchema = "milestone-v1"

type milestone struct {
	key, Title, Owner, path string // path from the stream's directory
	version                 uint64
	Sources                 []string
	contributes, requires   []workref.Result
	criteria                []criterion
}

func milestoneRef(key string, version uint64) string {
	return key + "@" + strconv.FormatUint(version, 10)
}

func (m *milestone) ref() string { return milestoneRef(m.key, m.version) }

type criterion struct {
	id                     string
	contributors, evidence []string
}

type planNote struct{ path, why string }

// milestonePlan is a stream's milestones. The list is complete only when nothing was refused and nothing is unknown.
type milestonePlan struct {
	records          []milestone
	refused, unknown []planNote
}

func (p *milestonePlan) refuse(at, format string, a ...any) {
	p.refused = append(p.refused, planNote{at, fmt.Sprintf(format, a...)})
}

func (p *milestonePlan) doubt(at, format string, a ...any) {
	p.unknown = append(p.unknown, planNote{at, fmt.Sprintf(format, a...)})
}

func (p *milestonePlan) known() bool { return len(p.refused)+len(p.unknown) == 0 }

// attachMilestones reads the plan of every stream that asks for one.
func (v *View) attachMilestones() {
	var plans []*milestonePlan
	have := map[string]bool{}
	for _, s := range v.streams {
		raw, _ := v.read(s.Dir + "/README.md")
		need, err := readers.RequirementsOf(raw)
		if err != nil {
			s.plan = &milestonePlan{}
			s.plan.doubt("README.md", "reader-requirements unreadable: %v; milestone opt-in could not be checked", err)
			continue
		}
		if !slices.ContainsFunc(need.Required, func(o readers.Operation) bool {
			return in(milestoneSchema, o.Schemas...) || in(milestoneSchema, o.Semantics...)
		}) {
			continue
		}
		s.plan = &milestonePlan{}
		if r := readers.Assess(need, reads()); r.State == readers.Supported {
			v.readPlan(s)
		} else {
			s.plan.doubt("README.md", "this statusgen does not support this stream's reader-requirements (%s: %s); milestone records are not read, coverage unknown", r.State, r.Reason)
		}
		plans = append(plans, s.plan)
		for _, m := range s.plan.records {
			have[m.ref()] = true
		}
	}
	for _, p := range plans {
		for _, m := range p.records {
			for _, r := range m.requires {
				if ref := milestoneRef(r.Identity.String(), r.Revision); !have[ref] {
					p.doubt(m.path, "prerequisite %s is not a loaded record version; coverage unknown", ref)
				}
			}
		}
		slices.SortStableFunc(p.records, func(a, b milestone) int {
			if d := strings.Compare(a.key, b.key); d != 0 {
				return d
			}
			return cmp.Compare(a.version, b.version)
		})
	}
}

// roots are the repositories a typed reference may name.
func (reg *aliasRegistry) roots() (out []workref.Root) {
	for _, alias := range slices.Sorted(maps.Keys(reg.Repos)) {
		cell := reg.Repos[alias].Cell
		if cell == "" {
			cell = reg.Cell
		}
		out = append(out, workref.Root{Cell: cell, Repo: alias})
	}
	return out
}

// planOwner is who owns the records of this repository.
func (reg *aliasRegistry) planOwner() (owner *workref.Context, known workref.Registry, why string) {
	if reg == nil {
		return nil, known, "no docs/streams/graph-repos.yaml alias registry"
	}
	known, err := workref.NewRegistry(reg.roots(), nil)
	if err != nil {
		return nil, known, "alias registry: " + err.Error()
	}
	self := reg.Self
	if self == "" {
		var published []string
		for alias, e := range reg.Repos {
			if !e.Unpublished {
				published = append(published, alias)
			}
		}
		if len(published) != 1 {
			return nil, known, "alias registry names no self alias and not exactly one published alias"
		}
		self = published[0]
	}
	if _, ok := reg.Repos[self]; !ok {
		return nil, known, fmt.Sprintf("self alias %q is not in the alias registry", self)
	}
	return &workref.Context{Cell: reg.Cell, Repo: self}, known, ""
}

// planReader reads the records of one stream, never through a link out of the repository.
type planReader struct {
	*milestonePlan
	stream string
	owner  *workref.Context
	known  workref.Registry
	tree   fs.FS
	at     string // the record being read
	bad    bool   // whether it was refused
}

var (
	milestoneFileRe  = regexp.MustCompile(`^m-[0-9]{2,}-[a-z0-9][a-z0-9-]*\.md$`)
	criterionRe      = regexp.MustCompile(`^C[0-9]{2,}$`)
	milestoneLabelRe = regexp.MustCompile(`(?i)^(m-?[0-9]+|wave[ -]?[0-9]+|w[0-9]+)$`)
	milestoneKeys    = []string{"contract-version", "contributes", "milestone", "owner", "requires-milestones", "schema", "sources", "title"}
	milestoneParts   = []string{"Outcome", "Supported scope", "Acceptance", "Coverage", "Prerequisites", "Acceptance authority",
		"Change and open decisions"}
)

func (v *View) readPlan(s *Stream) {
	r := planReader{milestonePlan: s.plan, stream: filepath.Base(s.Dir)}
	reg, err := v.aliases()
	why := ""
	r.owner, r.known, why = reg.planOwner()
	if err != nil {
		r.owner, why = nil, err.Error()
	}
	if r.owner == nil {
		r.doubt("", "owning root is not established (%s); no record can be attributed, coverage unknown", why)
		return
	}
	entries, err := r.list(v.root)
	if errors.Is(err, fs.ErrNotExist) {
		r.doubt("milestones", "opted-in stream has no canonical milestones directory; coverage unknown, not an empty plan")
		return
	}
	if err != nil {
		r.doubt("milestones", "milestones directory unreadable: %v; coverage unknown, not an empty plan", err)
		return
	}
	first, twice := map[string]string{}, map[string]bool{}
	for _, e := range entries {
		if r.at = "milestones/" + e.Name(); e.Type() != 0 {
			r.refuse(r.at, "not a regular file (%s); a milestone location must not be a link or nested path", e.Type())
			continue
		}
		if e.Name() == "README.md" {
			continue
		}
		if !milestoneFileRe.MatchString(e.Name()) {
			r.doubt(r.at, "unrecognized entry in the milestones directory; it may hide a record")
			continue
		}
		raw, err := fs.ReadFile(r.tree, path.Join("docs/streams", r.stream, r.at))
		if err != nil {
			r.doubt(r.at, "record unreadable: %v", err)
			continue
		}
		r.bad = false
		if m := r.record(string(raw)); !r.bad {
			if at, dup := first[m.ref()]; dup {
				r.refuse(r.at, "duplicate record for %s (also %s); exactly one record per identity and contract version", m.ref(), at)
				twice[m.ref()] = true
				continue
			}
			first[m.ref()] = r.at
			r.records = append(r.records, m)
		}
	}
	r.records = slices.DeleteFunc(r.records, func(m milestone) bool {
		if twice[m.ref()] {
			r.refuse(m.path, "duplicate record for %s; neither copy is loaded", m.ref())
		}
		return twice[m.ref()]
	})
}

func (r *planReader) list(root string) ([]fs.DirEntry, error) {
	tree, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("%v", err) // whatever is wrong, it is not a missing plan
	}
	r.tree = tree.FS()
	dir := path.Join("docs/streams", r.stream, "milestones")
	info, err := tree.Lstat(filepath.FromSlash(dir))
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory (%s)", dir, info.Mode().Type())
	}
	return fs.ReadDir(r.tree, dir)
}

// no refuses the record being read.
func (r *planReader) no(format string, a ...any) {
	r.bad = true
	r.refuse(r.at, format, a...)
}

func (r *planReader) record(raw string) (m milestone) {
	block, body, err := briefdoc.Split(raw)
	var fields map[string]any
	if err == nil {
		fields, err = briefdoc.ParseMapping(block)
	}
	if err != nil {
		r.no("frontmatter: %v", err)
		return m
	}
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		if !in(k, milestoneKeys...) {
			r.no("unknown key %q (closed milestone-v1 key set)", k)
		}
	}
	for _, k := range milestoneKeys {
		if _, ok := fields[k]; !ok {
			r.no("missing required key %q", k)
		}
	}
	if r.bad {
		return m
	}
	if fields["schema"] != any(milestoneSchema) {
		r.no("schema must be %s", milestoneSchema)
	}
	version, _ := fields["contract-version"].(int)
	if version < 1 {
		r.no("contract-version must be a positive integer")
	}
	m.path, m.version = r.at, uint64(version)
	if m.Title, _ = fields["title"].(string); blankCell(m.Title) || milestoneLabelRe.MatchString(strings.TrimSpace(m.Title)) {
		r.no("title must state a useful outcome, not only an ID or wave label")
	}
	if m.Owner, _ = fields["owner"].(string); blankCell(m.Owner) {
		r.no("owner must be a non-empty string")
	}
	r.identity(&m, fields["milestone"])
	var ok bool
	if m.Sources, ok = allStrings(fields["sources"]); !ok || len(m.Sources) == 0 {
		r.no("sources must be a non-empty array of strings")
	}
	works, ok := allStrings(fields["contributes"])
	if !ok {
		r.no("contributes must be an array of strings")
	}
	named := map[string]bool{}
	for _, ref := range works {
		w, err := workref.Resolve(ref, r.owner, r.known, workref.Brief)
		if err != nil {
			r.no("contributes %q: %v", ref, err)
		} else if named[w.LogicalKey] {
			r.no("contributes names %s twice", w.LogicalKey)
		} else {
			named[w.LogicalKey] = true
			m.contributes = append(m.contributes, w)
		}
	}
	needs, ok := allStrings(fields["requires-milestones"])
	if !ok {
		r.no("requires-milestones must be an array of strings")
	}
	for _, ref := range needs {
		if w, err := workref.Resolve(ref, r.owner, r.known, workref.Milestone); err != nil {
			r.no("requires-milestones %q: %v", ref, err)
		} else {
			m.requires = append(m.requires, w)
		}
	}
	for _, title := range milestoneParts {
		if !briefdoc.HasContent(briefdoc.Section(body, title, false)) {
			r.no("body section %q is missing or empty", title)
		}
	}
	if r.bad {
		return m
	}
	m.criteria = r.coverage(body, m.contributes)
	if !r.bad {
		for _, source := range m.Sources {
			r.source("source", source)
		}
	}
	return m
}

// identity resolves the record's own key, once the fields before it stand.
func (r *planReader) identity(m *milestone, value any) {
	key, text := value.(string)
	if !text {
		r.no("milestone must be a string")
	} else if strings.Contains(key, "@") {
		r.no("milestone key carries a version selector; the version comes only from contract-version")
	} else if !r.bad {
		w, err := workref.Resolve(milestoneRef(key, m.version), nil, r.known, workref.Milestone)
		if err != nil {
			r.no("milestone %q: %v", key, err)
			return
		}
		if w.Cell != r.owner.Cell || w.Repo != r.owner.Repo || w.Stream != r.stream {
			r.no("milestone %q is owned by %s:%s:%s, not this record's location %s:%s:%s", key, w.Cell, w.Repo, w.Stream, r.owner.Cell, r.owner.Repo, r.stream)
		}
		m.key = w.Identity.String()
	}
}

// coverage reads which briefs and what evidence stand behind each acceptance criterion.
func (r *planReader) coverage(body string, works []workref.Result) (out []criterion) {
	accept := plainTable(briefdoc.Section(body, "Acceptance", false))
	if len(accept) < 2 || !strings.EqualFold(accept[0][0], "ID") {
		r.no("Acceptance must hold a criterion table whose first column is ID")
		return nil
	}
	at := map[string]int{}
	for _, row := range accept[1:] {
		if _, dup := at[row[0]]; !criterionRe.MatchString(row[0]) {
			r.no("criterion ID %q must match C<NN>", row[0])
		} else if dup {
			r.no("criterion %s is defined twice", row[0])
		} else {
			at[row[0]] = len(out)
			out = append(out, criterion{id: row[0]})
		}
	}
	rows := plainTable(briefdoc.Section(body, "Coverage", false))
	if len(rows) < 1 || len(rows[0]) < 3 || !slices.EqualFunc(rows[0][:3], []string{"Criterion", "Contributors", "Evidence"}, strings.EqualFold) {
		r.no("Coverage must hold a Criterion | Contributors | Evidence table")
		return nil
	}
	used, mapped := map[string]bool{}, map[string]bool{}
	for _, w := range works {
		used[w.LogicalKey] = false
	}
	for _, row := range rows[1:] {
		if len(row) < 3 {
			r.no("coverage row %q has fewer than three cells", strings.Join(row, " | "))
			continue
		}
		id := row[0]
		i, ok := at[id]
		if !ok {
			r.no("coverage names undefined criterion %q", id)
			continue
		}
		if mapped[id] {
			r.no("criterion %s is mapped twice in Coverage", id)
			continue
		}
		mapped[id] = true
		for _, ref := range cellItems(row[1]) {
			w, err := workref.Resolve(ref, r.owner, r.known, workref.Brief)
			if err != nil {
				r.no("criterion %s contributor %q: %v", id, ref, err)
			} else if _, listed := used[w.LogicalKey]; !listed {
				r.no("criterion %s names contributor %s, which is not in contributes", id, w.LogicalKey)
			} else {
				used[w.LogicalKey] = true
				out[i].contributors = append(out[i].contributors, w.LogicalKey)
			}
		}
		out[i].evidence = cellItems(row[2])
	}
	if r.bad {
		return nil
	}
	for _, c := range out {
		if !mapped[c.id] {
			r.doubt(r.at, "criterion %s has no coverage row; it is uncovered, not satisfied", c.id)
			continue
		}
		if len(c.contributors)+len(c.evidence) == 0 {
			r.doubt(r.at, "criterion %s has neither a contributing brief nor existing evidence (unmapped work)", c.id)
		}
		for _, e := range c.evidence {
			r.source("criterion "+c.id+" evidence", e)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(used)) {
		if !used[key] {
			r.doubt(r.at, "contribution %s maps to no acceptance criterion (unmapped work)", key)
		}
	}
	return out
}

// source checks that what a record points at is a path of this repository, and there.
func (r *planReader) source(what, ref string) {
	p, _, _ := strings.Cut(ref, "#")
	clean := path.Clean(p)
	switch {
	case p == "" || strings.Contains(p, "://") || strings.ContainsAny(ref, " \t"):
		r.doubt(r.at, "%s %q is not a repository path; it cannot be checked offline", what, ref)
	case strings.HasPrefix(p, "/") || !fs.ValidPath(clean) || clean != strings.TrimSuffix(p, "/"):
		r.no("%s %q escapes or is not a clean repository-relative path", what, ref)
	case r.tree != nil: // nil for a record of an old commit
		if _, err := fs.Stat(r.tree, clean); err != nil {
			r.doubt(r.at, "%s %q could not be read: %v", what, ref, err)
		}
	}
}

// plainTable reads the first table of a section. It knows neither escaped pipes nor code spans.
func plainTable(section string) (rows [][]string) {
	for line := range strings.SplitSeq(section, "\n") {
		if !isTableRow(line) {
			if rows != nil {
				break
			}
			continue
		}
		if rows == nil {
			rows = [][]string{}
		}
		cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "|"), "|"), "|")
		for i, c := range cells {
			cells[i] = strings.TrimSpace(strings.ReplaceAll(c, "`", ""))
		}
		if slices.ContainsFunc(cells, func(c string) bool { return strings.Trim(c, ":-") != "" }) {
			rows = append(rows, cells)
		}
	}
	return rows
}

func cellItems(cell string) (out []string) {
	for item := range strings.SplitSeq(cell, ",") {
		if item = strings.TrimSpace(item); !in(item, "", "—", "-") && !strings.EqualFold(item, "none") {
			out = append(out, item)
		}
	}
	return out
}

func blankCell(s string) bool { return strings.TrimSpace(s) == "" }

func allStrings(v any) (out []string, ok bool) {
	list, ok := v.([]any)
	for _, e := range list {
		s, text := e.(string)
		if !text {
			return nil, false
		}
		out = append(out, s)
	}
	return out, ok
}

// region is what a README shows of the plan, between the milestone markers.
func (p *milestonePlan) region() string {
	b := &strings.Builder{}
	b.WriteString("_Generated by `statusgen regen --readmes` from `milestones/`. Do not edit. Work remaining, acceptance and availability are not recorded here; read them from the stream view or `deskboard milestones`._\n\n")
	var gaps []string
	for _, r := range p.refused {
		gaps = append(gaps, "refused "+r.path+": "+r.why)
	}
	for _, u := range p.unknown {
		gaps = append(gaps, "unknown "+u.path+": "+u.why)
	}
	slices.Sort(gaps)
	if p.known() {
		fmt.Fprintf(b, "Coverage: known (%d milestone records).\n", len(p.records))
	} else {
		fmt.Fprintf(b, "Coverage: unknown (%d milestone records read, %d gaps). Nothing below is a complete list.\n", len(p.records), len(gaps))
		for _, g := range gaps {
			b.WriteString("\n- " + oneSpaced(g))
		}
		b.WriteString("\n")
	}
	if len(p.records) == 0 {
		return strings.TrimRight(b.String(), "\n")
	}
	b.WriteString("\n| Milestone | Title | Supported scope | Prerequisites | Evidence |\n|---|---|---|---|---|\n")
	members := map[string][]string{}
	for _, m := range p.records {
		var scope, before, evidence []string
		for _, w := range m.contributes {
			scope = append(scope, w.LogicalKey)
			members[w.LogicalKey] = append(members[w.LogicalKey], m.ref())
		}
		for _, r := range m.requires {
			before = append(before, milestoneRef(r.Identity.String(), r.Revision))
		}
		for _, c := range m.criteria {
			evidence = append(evidence, c.evidence...)
		}
		slices.Sort(evidence)
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s |\n", codeCell(m.ref()), textCell(m.Title), codeCells(scope), codeCells(before),
			codeCells(slices.Compact(evidence)))
	}
	if len(members) > 0 {
		b.WriteString("\nMembership (brief to the milestones that list it):\n\n| Brief | Milestones |\n|---|---|\n")
	}
	for _, brief := range slices.Sorted(maps.Keys(members)) {
		slices.Sort(members[brief])
		fmt.Fprintf(b, "| %s | %s |\n", codeCell(brief), codeCells(members[brief]))
	}
	return strings.TrimRight(b.String(), "\n")
}

func textCell(s string) string {
	if s = oneSpaced(s); s == "" {
		return emptyCell
	}
	return escapePipes(s)
}

func codeCell(s string) string {
	if s == "" || strings.ContainsAny(s, "`\n\r") {
		return textCell(s)
	}
	return "`" + escapePipes(s) + "`"
}

func codeCells(items []string) string {
	if len(items) == 0 {
		return emptyCell
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = codeCell(it)
	}
	return strings.Join(out, "<br>")
}
