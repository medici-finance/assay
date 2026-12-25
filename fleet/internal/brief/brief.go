// Package brief turns the repository's briefs (docs/streams/<stream>/brief-NN-*.md) into fleet jobs under the
// rules the old tools (statusgen, deskboard, deskpathguard) use. It only reads.
package brief

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// Brief is one row of a stream's board with its brief file.
type Brief struct {
	ID     string // "<stream>/<NN>"
	Title  string
	Path   string // "" when the board row has no brief file
	Text   string
	Checks []api.Check // every Verify row, frozen; none is ever dropped

	// Hold says why a plain unattended worker cannot settle this brief, "" when it can. HoldKinds are the
	// distinct reasons without the row numbers, for counting.
	Hold      string
	HoldKinds []string

	// Problem is set when the brief cannot be read by the rules. Such a brief is never eligible.
	Problem string

	// From the board (stream README).
	Status, Verified, Reviewed string
	StreamStatus               string
	Wave                       int

	// From the frontmatter.
	Schema        string // "" for an old brief without frontmatter
	Gate          string // model or human. Any risk answered yes means human
	Risk          map[string]string
	Depends       []string
	Gates         []Edge // must be done or verified first
	Feathers      []Edge // only a notice
	Effort        string
	ExecTier      string
	HomedIn       string // the work belongs in this other repository
	BlockedBy     string
	Authored      string
	Design        string
	DecisionIssue int
	Ruling        string
	Version       int

	Rows      []Row
	Finding   string   // an open finding names this brief
	Landed    Delivery // the merged change that carries this brief's trailer (ParseCommit only)
	HumanPass bool     // gate human, implemented, and its last recorded verify run passed

	unread  []string // frontmatter conditions this package cannot evaluate
	partial []int    // pull requests the brief itself says delivered only a part (delivery: covers: partial)
}

// Edge is one gates: or feathers: entry.
type Edge struct{ Ref, Type, Reason string }

// RiskGated reports a brief that needs a human decision.
func (b Brief) RiskGated() bool { return b.Gate != "model" }

var (
	briefFile = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)
	register  = regexp.MustCompile(`(?i)register,\s+not\s+a\s+stream`)
	registers = words("intake findings requirements decisions deploys verify-outcomes witnesses")
	schemas   = words("brief-v1 brief-v2 brief-v3 brief-v4")
	riskKeys  = []string{"regulatory", "customer", "irreversible", "sensitive-data"}
	repoName  = regexp.MustCompile(`^[^/\s]+/[^/\s]+$`)
	leadDate  = regexp.MustCompile(`^\s*(\d{4}-\d{2}-\d{2})`)
)

// designCutover: a risk-gated brief authored after this date needs an approved design record before work starts.
const designCutover = "2026-09-05"

// tree holds the files the rules read, by repository path.
type tree map[string]string

// wanted selects them: stream boards and briefs, the findings and the design decisions.
func wanted(p string) bool {
	rest, ok := strings.CutPrefix(p, "docs/streams/")
	dir, name, two := strings.Cut(rest, "/")
	if !ok || !two || strings.Contains(name, "/") || !strings.HasSuffix(name, ".md") {
		return false
	}
	if registers[dir] {
		return dir == "findings" || dir == "decisions"
	}
	return name == "README.md" || strings.HasPrefix(name, "brief-")
}

// Parse reads the briefs from a checkout's root. Archived streams are not on the board and are not returned.
func Parse(root fs.FS) ([]Brief, error) {
	t := tree{}
	dirs := map[string]bool{}
	streams, err := fs.ReadDir(root, "docs/streams")
	if err != nil {
		return nil, err
	}
	for _, d := range streams {
		if !d.IsDir() {
			continue
		}
		dirs[d.Name()] = true
		files, err := fs.ReadDir(root, path.Join("docs/streams", d.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			p := path.Join("docs/streams", d.Name(), f.Name())
			if !wanted(p) || !f.Type().IsRegular() {
				continue
			}
			raw, err := fs.ReadFile(root, p)
			if err != nil {
				return nil, err
			}
			t[p] = string(raw)
		}
	}
	return parseTree(t, dirs)
}

func parseTree(t tree, dirs map[string]bool) ([]Brief, error) {
	var out []Brief
	index := map[string]int{}
	for _, dir := range sorted(dirs) {
		if registers[dir] {
			continue
		}
		readme := path.Join("docs/streams", dir, "README.md")
		text, ok := t[readme]
		if !ok {
			return nil, fmt.Errorf("stream directory %s has no README.md", dir)
		}
		stream, rows, err := parseBoard(text)
		if err != nil {
			if register.MatchString(text) {
				continue
			}
			return nil, fmt.Errorf("%s: %w", readme, err)
		}
		for _, b := range rows {
			if _, dup := index[b.ID]; dup {
				return nil, fmt.Errorf("%s: %s is on the board twice", readme, b.ID)
			}
			index[b.ID] = len(out)
			out = append(out, b)
		}
		for _, p := range sorted(t) {
			m := briefFile.FindStringSubmatch(path.Base(p))
			if path.Dir(p) != path.Dir(readme) || m == nil {
				continue
			}
			id := stream + "/" + m[1]
			i, onBoard := index[id]
			if !onBoard {
				// The old board does not offer it either, but an owner should see it.
				i = len(out)
				index[id] = i
				out = append(out, Brief{ID: id, Gate: "human", Problem: "no row on the stream board"})
			}
			b := &out[i]
			if b.Path != "" {
				b.fail("two brief files: %s and %s", b.Path, p)
				continue
			}
			b.Path, b.Text = p, strings.ReplaceAll(t[p], "\r\n", "\n")
			if err := b.parseFile(); err != nil {
				b.Gate = "human"
				b.fail("%v", err)
			}
			if stream != dir {
				b.fail("the board names its stream %q but sits in %s", stream, dir)
			}
		}
	}
	if err := applyFindings(t, out, index); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].setHold(t)
	}
	return out, nil
}

func (b *Brief) fail(format string, a ...any) {
	if b.Problem != "" {
		b.Problem += "; "
	}
	b.Problem += fmt.Sprintf(format, a...)
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// frontmatter splits the fenced YAML from the body. ok is false when there is none.
func frontmatter(text string) (fm, body string, ok bool, err error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return "", strings.Join(lines, "\n"), false, nil
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[1:i], "\n"), strings.Join(lines[i+1:], "\n"), true, nil
		}
	}
	return "", "", false, errors.New("frontmatter is not closed")
}

// parseBoard reads a stream README: its name, status and the first table with Brief and Status columns.
func parseBoard(text string) (stream string, rows []Brief, err error) {
	fm, body, ok, err := frontmatter(text)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", nil, errors.New("no frontmatter")
	}
	var head struct{ Stream, Status string }
	if err := yaml.Unmarshal([]byte(fm), &head); err != nil {
		return "", nil, err
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		cols := boardCells(line)
		col := map[string]int{}
		for j, c := range cols {
			col[strings.ToLower(strings.TrimSpace(c))] = j
		}
		_, hasBrief := col["brief"]
		_, hasStatus := col["status"]
		if !hasBrief || !hasStatus {
			continue
		}
		for _, need := range []string{"#", "wave", "verified", "reviewed"} {
			if _, ok := col[need]; !ok {
				return "", nil, fmt.Errorf("the briefs table has no column %q", need)
			}
		}
		for _, row := range lines[min(i+2, len(lines)):] {
			if !strings.HasPrefix(strings.TrimSpace(row), "|") {
				break
			}
			cells := boardCells(row)
			if len(cells) != len(cols) {
				return "", nil, fmt.Errorf("a row has %d cells and the header %d: %q", len(cells), len(cols), row)
			}
			get := func(name string) string { return strings.TrimSpace(cells[col[name]]) }
			wave, err := strconv.Atoi(get("wave"))
			if err != nil {
				return "", nil, fmt.Errorf("brief %s: wave %q is not a number", get("#"), get("wave"))
			}
			rows = append(rows, Brief{
				ID: head.Stream + "/" + get("#"), Title: get("brief"), Wave: wave, StreamStatus: head.Status,
				Status: strings.ToLower(get("status")), Verified: undash(get("verified")), Reviewed: undash(get("reviewed")),
				Gate: "human", // until its file says otherwise
			})
		}
		break
	}
	return head.Stream, rows, nil
}

// boardCells drops the empty cells made by the outer pipes; a cell of spaces is a real empty cell.
func boardCells(line string) []string {
	c := splitRow(line)
	for len(c) > 1 && c[0] == "" {
		c = c[1:]
	}
	for len(c) > 1 && c[len(c)-1] == "" {
		c = c[:len(c)-1]
	}
	return c
}

func undash(s string) string {
	if s == "—" || s == "-" || s == "–" {
		return ""
	}
	return s
}

// parseFile reads the brief's own text. An error means the frontmatter breaks the schema.
func (b *Brief) parseFile() error {
	fm, body, ok, err := frontmatter(b.Text)
	if err != nil {
		return err
	}
	b.Rows = verifyRows(verifySection(body))
	for _, r := range b.Rows {
		b.Checks = append(b.Checks, r.Check)
	}
	if !ok {
		return nil // an old brief: judged by waves alone
	}
	var f map[string]any
	if err := yaml.Unmarshal([]byte(fm), &f); err != nil {
		return err
	}
	r := reader{f: f}
	schema, _ := f["schema"].(string)
	if !schemas[schema] {
		if strings.HasPrefix(schema, "brief-") {
			return fmt.Errorf("unknown schema %q", schema)
		}
		return nil // an old brief
	}
	b.Schema = schema
	for _, k := range strings.Fields("brief title wave depends unblocks effort gate risk issues authored sources") {
		if _, ok := f[k]; !ok {
			r.bad("%s is missing", k)
		}
	}
	b.Title = r.text("title")
	b.Depends = r.list("depends")
	b.Effort = r.text("effort")
	b.ExecTier = r.text("exec-tier")
	b.BlockedBy = r.text("blocked-by")
	b.HomedIn = r.text("homed-in")
	b.Design = strings.TrimSpace(r.text("design"))
	b.Ruling = strings.TrimSpace(r.text("ruling"))
	b.DecisionIssue = r.number("decision-issue", 0)
	b.Version = r.number("version", 1)
	switch t := f["authored"].(type) {
	case string:
		b.Authored = t
	case time.Time:
		b.Authored = t.Format("2006-01-02")
	}
	if b.HomedIn != "" && !repoName.MatchString(b.HomedIn) {
		r.bad("homed-in %q is not owner/name", b.HomedIn)
	}
	if schema != "brief-v1" {
		b.Gates = r.edges("gates", "on", true)
		b.Feathers = r.edges("feathers", "ref", false)
	}
	for _, k := range []string{"measures", "requires-milestones"} {
		if _, ok := f[k]; ok {
			b.unread = append(b.unread, k)
		}
	}
	deliveries, _ := f["delivery"].([]any)
	for _, d := range deliveries {
		m, _ := d.(map[string]any)
		in, _ := m["in"].(string)
		if _, num, ok := strings.Cut(in, "#"); ok && m["covers"] == "partial" {
			if pr, err := strconv.Atoi(num); err == nil {
				b.partial = append(b.partial, pr)
			}
		}
	}
	b.Gate = r.text("gate")
	if b.Gate != "model" && b.Gate != "human" {
		r.bad("gate %q is not model or human", b.Gate)
	}
	b.Risk = map[string]string{}
	risk, _ := f["risk"].(map[string]any)
	for _, k := range riskKeys {
		v, _ := risk[k].(string)
		if v != "yes" && v != "no" {
			r.bad("risk %s must be yes or no", k)
		}
		if v != "no" {
			b.Gate = "human"
		}
		b.Risk[k] = v
	}
	if len(risk) > len(riskKeys) {
		r.bad("risk has an unknown question")
	}
	// brief: must name this file, as "<stream>/<NN>" or from v2 on "<cell>:<repo>:<stream>:<NN>".
	name := r.text("brief")
	if parts := strings.Split(name, ":"); schema != "brief-v1" && len(parts) == 4 {
		name = parts[2] + "/" + parts[3]
	}
	if name != b.ID {
		r.bad("the file says it is brief %q", r.text("brief"))
	}
	b.HumanPass = b.Gate == "human" && b.Status == "implemented" && lastRunPassed(evidenceSection(body))
	return r.err
}

// reader takes typed values out of the frontmatter and remembers what was wrong.
type reader struct {
	f   map[string]any
	err error
}

func (r *reader) bad(format string, a ...any) { r.err = errors.Join(r.err, fmt.Errorf(format, a...)) }

func (r *reader) text(k string) string {
	s, ok := r.f[k].(string)
	if _, present := r.f[k]; present && !ok {
		r.bad("%s must be text", k)
	}
	return s
}

func (r *reader) number(k string, absent int) int {
	v, present := r.f[k]
	if !present {
		return absent
	}
	n, ok := v.(int)
	if !ok {
		r.bad("%s must be a whole number", k)
	}
	return n
}

func (r *reader) list(k string) []string {
	if r.f[k] == nil {
		return nil
	}
	items, ok := r.f[k].([]any)
	var out []string
	for _, it := range items {
		s, isText := it.(string)
		ok = ok && isText
		out = append(out, s)
	}
	if !ok {
		r.bad("%s must be a list of text", k)
	}
	return out
}

func (r *reader) edges(k, refKey string, full bool) []Edge {
	if r.f[k] == nil {
		return nil
	}
	items, ok := r.f[k].([]any)
	if !ok {
		r.bad("%s must be a list", k)
	}
	var out []Edge
	for _, it := range items {
		if s, isText := it.(string); isText && !full {
			out = append(out, Edge{Ref: s, Type: "build-dep"})
			continue
		}
		m, _ := it.(map[string]any)
		var e Edge
		e.Ref, _ = m[refKey].(string)
		e.Type, _ = m["type"].(string)
		e.Reason, _ = m["reason"].(string)
		if e.Ref == "" || full && (e.Type == "" || e.Reason == "") {
			r.bad("%s has an entry without %s, type and reason", k, refKey)
		}
		out = append(out, e)
	}
	return out
}

// applyFindings marks briefs named by an unresolved finding. A finding on a whole stream marks nothing.
func applyFindings(t tree, all []Brief, index map[string]int) error {
	for _, p := range sorted(t) {
		if path.Dir(p) != "docs/streams/findings" || path.Base(p) == "README.md" {
			continue
		}
		fm, _, ok, err := frontmatter(t[p])
		var f struct {
			ID       string
			Affects  []string
			Resolved bool
		}
		if err == nil && ok {
			err = yaml.Unmarshal([]byte(fm), &f)
		}
		if err != nil || !ok {
			return fmt.Errorf("%s: unreadable finding: %v", p, err)
		}
		for _, a := range f.Affects {
			stream, num, _ := strings.Cut(a, "/")
			if i, ok := index[stream+"/"+strings.TrimPrefix(num, "brief-")]; ok && !f.Resolved {
				all[i].Finding = f.ID
			}
		}
	}
	return nil
}

// setHold works out what an unattended worker cannot do for this brief. gate: human alone is not a hold: the
// fleet builds it and waits for the owner before landing.
func (b *Brief) setHold(t tree) {
	var why []string
	seen := map[string]bool{}
	hold := func(kind, reason string) {
		why = append(why, reason)
		if !seen[kind] {
			seen[kind] = true
			b.HoldKinds = append(b.HoldKinds, kind)
		}
	}
	if b.Problem != "" {
		hold("unreadable brief", b.Problem)
	}
	if b.Path == "" {
		hold("no brief file", "the board row has no brief file")
	}
	if b.BlockedBy != "" {
		hold("blocked-by "+b.BlockedBy, "blocked by "+b.BlockedBy)
	}
	if b.RiskGated() && b.DecisionIssue != 0 && b.Ruling == "" {
		hold("decision not ruled", fmt.Sprintf("decision issue #%d has no recorded ruling", b.DecisionIssue))
	}
	if m := leadDate.FindStringSubmatch(b.Authored); b.RiskGated() && m != nil && m[1] > designCutover {
		if _, ok := t["docs/streams/decisions/"+b.Design+".md"]; !ok || !strings.HasPrefix(b.Design, "DR-") {
			hold("no design record", "it needs an approved design record before work starts")
		}
	}
	if b.Path != "" && len(b.Rows) == 0 {
		hold("no checks", "it has no Verify rows")
	}
	ids := map[string]bool{}
	for i, r := range b.Rows {
		if ids[r.ID] { // both rows stay; the second gets its own id so its evidence cannot stand for the first
			hold("duplicate row id", "two Verify rows are numbered "+r.ID)
			b.Checks[i].ID = fmt.Sprintf("%s (row %d)", r.ID, i+1)
		}
		ids[r.ID] = true
		if kind, reason := r.cannotRun(); kind != "" {
			hold(kind, reason)
		}
	}
	b.Hold = strings.Join(why, "; ")
}

var (
	strictVerdict = regexp.MustCompile(`\*\*VERIFY: (PASS|FAIL)\b[^*]*\*\*`)
	anyFail       = regexp.MustCompile(`VERIFY:[ \t]*FAIL`)
	struck        = regexp.MustCompile(`~~[^~]*~~`)
)

// lastRunPassed reads recorded verify runs: a strict **VERIFY: PASS** must stand, with no FAIL of any form after
// it. Quoted, fenced and struck-through text does not count.
func lastRunPassed(evidence string) bool {
	raw := false
	for _, m := range strictVerdict.FindAllStringSubmatch(evidence, -1) {
		raw = raw || m[1] == "PASS"
	}
	pass, fenced := false, false
	for _, line := range strings.Split(evidence, "\n") {
		t := strings.TrimSpace(line)
		if hasAnyPrefix(t, "```", "~~~") {
			fenced = !fenced
			continue
		}
		if fenced || strings.HasPrefix(t, ">") {
			continue
		}
		line = struck.ReplaceAllString(line, "")
		lastPass := -1
		for _, m := range strictVerdict.FindAllStringSubmatchIndex(line, -1) {
			if line[m[2]:m[3]] == "PASS" {
				pass, lastPass = true, m[0]
			}
		}
		for _, m := range anyFail.FindAllStringIndex(line, -1) {
			if m[0] > lastPass {
				pass = false
			}
		}
	}
	return raw && pass
}
