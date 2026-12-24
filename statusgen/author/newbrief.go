package author

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
	"gopkg.in/yaml.v3"
)

// Exit codes of newbrief.
const (
	WriteFailed = 1
	Refused     = 2
)

// RiskKeys are the four questions, in the order they are asked and written.
var RiskKeys = [...]string{"regulatory", "customer", "irreversible", "sensitive-data"}

// Ask is what the author typed, and what the caller read for it.
type Ask struct {
	Stream, Number, Title, Effort string
	Depends                       []string
	Risk                          map[string]string // the answers as typed
	Gate                          string            // always refused: the answers decide
	Command, Shell                string            // the first check
	Schema                        string            // "" = the stream's own, "legacy", or "brief-v4"
	Milestones                    []string
	Readers                       map[string][]byte // capability files of the other readers, by name

	Open        []OpenPR
	OpenMissing string // why the open pull requests were not read
	Fresh       string // "<date> @ <commit>" of the main branch just fetched
	NoFresh     string // why there is none
	UUID        string // for a brief-v4 id
}

const (
	v1 = "brief-v1"
	v2 = "brief-v2"
	v4 = "brief-v4"
)

// draft is a brief on its way to being a file.
type draft struct {
	Ask
	s                *tree.Stream
	schema, num, id  string
	file             string
	wave             int
	deps             []*tree.Brief
	refs, yes, extra []string
}

// NewBrief plans the brief's file, its row and the edge back from each brief it depends on. The
// caller loads the tree with these files and asks Judge before writing.
func NewBrief(t *tree.Tree, a Ask) tree.Plan {
	p := tree.Plan{Files: tree.Files{}}
	if err := newBrief(t, a, &p); err != nil {
		return p.Fail(Refused, "statusgen newbrief: %v.", err)
	}
	return p
}

func newBrief(t *tree.Tree, a Ask, p *tree.Plan) error {
	d := &draft{Ask: a}
	if i := slices.IndexFunc(t.Streams, func(s *tree.Stream) bool { return s.Name == a.Stream }); i >= 0 {
		d.s = t.Streams[i]
	}
	switch {
	case strings.TrimSpace(a.Gate) != "":
		return errors.New("--gate is not accepted: the gate follows from the four risk answers")
	case d.s == nil:
		return fmt.Errorf("there is no stream %q under docs/streams: a brief is added to an existing stream", a.Stream)
	case strings.TrimSpace(a.Title) == "" || strings.ContainsAny(a.Title, "\r\n"):
		return errors.New("--title is needed, on one line")
	case !slices.Contains([]string{"S", "M", "L"}, a.Effort):
		return fmt.Errorf("effort %q is not S, M or L", a.Effort)
	}
	for _, step := range []func(*tree.Tree, *tree.Plan) error{d.risks, d.pickSchema, d.number, d.edges, d.identity} {
		if err := step(t, p); err != nil {
			return err
		}
	}
	readme := path.Join(d.s.Path, "README.md")
	raw, err := t.Read(readme)
	if err != nil {
		return err
	}
	row, err := addRow(string(raw), d)
	if err != nil {
		return fmt.Errorf("%s: %w", readme, err)
	}
	d.file = path.Join(d.s.Path, "brief-"+d.num+"-"+slug(a.Title)+".md")
	if _, err := t.Read(d.file); err == nil {
		return fmt.Errorf("%s exists already and is not overwritten", d.file)
	}
	text, err := d.render(t)
	if err != nil {
		return err
	}
	p.Files[d.file], p.Files[readme] = []byte(text), []byte(row)
	p.Say("created  %s", d.file)
	p.Say("updated  %s (brief %s row)", readme, d.num)
	for _, b := range d.deps {
		raw, err := t.Read(b.Path)
		if err != nil {
			return err
		}
		back := a.Stream + "/" + d.num
		if b.Schema == v4 {
			back = a.Stream + ":b-" + d.num
		}
		next, err := addUnblocks(string(raw), back)
		if err != nil {
			return fmt.Errorf("%s: %w", b.Path, err)
		}
		if next != string(raw) {
			p.Files[b.Path] = []byte(next)
		}
		p.Say("updated  %s (unblocks: += %s)", b.Path, back)
	}
	p.Say("\nbrief %s — gate: %s (derived from risk), wave: %d", d.id, d.gate(), d.wave)
	return nil
}

func (d *draft) risks(*tree.Tree, *tree.Plan) error {
	for _, k := range RiskKeys {
		switch strings.ToLower(strings.TrimSpace(d.Risk[k])) {
		case "yes":
			d.yes = append(d.yes, k)
		case "no":
		case "":
			return fmt.Errorf("the risk question %q is not answered: say --%s yes or no, because the gate follows from it", k, k)
		default:
			return fmt.Errorf("the risk question %q got %q: answer yes or no", k, d.Risk[k])
		}
	}
	return nil
}

func (d *draft) gate() string {
	if d.yes != nil {
		return "human"
	}
	return "model"
}

// pickSchema follows the stream; brief-v4 is written only when every reader said it can read it.
func (d *draft) pickSchema(*tree.Tree, *tree.Plan) error {
	d.schema = v1
	for _, b := range d.s.Briefs {
		if !b.Placeholder && strings.HasPrefix(b.Schema, "brief-v") && b.Schema > d.schema {
			d.schema = b.Schema
		}
	}
	switch d.Schema {
	case v4:
		d.schema = v4
		if len(d.Readers) == 0 {
			return errors.New("--schema brief-v4 needs --reader-caps for each other reader: this tool cannot speak for them")
		}
		for name, raw := range d.Readers {
			if err := reads(raw); err != nil {
				return fmt.Errorf("--schema brief-v4 is refused: %s: %w", name, err)
			}
		}
		return nil
	case "", "legacy":
		if len(d.Milestones) > 0 || len(d.Readers) > 0 {
			return errors.New("--requires-milestone and --reader-caps need --schema brief-v4: an older brief cannot carry them")
		}
		if d.schema == v4 && d.Schema == "" {
			return errors.New("this stream has brief-v4 briefs: choose --schema brief-v4 or --schema legacy")
		}
		if d.schema > v2 {
			d.schema = v2
		}
		return nil
	}
	return fmt.Errorf("schema %q is not legacy or brief-v4", d.Schema)
}

var needs = readercaps.Requirements{Schema: readercaps.RequirementsSchema, Required: []readercaps.Operation{
	{Operation: "syntax", Schemas: []string{v4}, Semantics: []string{}},
}}

func reads(raw []byte) error {
	adv, err := readercaps.DecodeAdvertisement(raw)
	if err != nil { // the reader's whole --version --json document is as good
		var doc struct {
			ReaderCapabilities json.RawMessage `json:"readerCapabilities"`
		}
		if json.Unmarshal(raw, &doc) != nil || doc.ReaderCapabilities == nil {
			return err
		}
		if adv, err = readercaps.DecodeAdvertisement(doc.ReaderCapabilities); err != nil {
			return err
		}
	}
	if r := readercaps.Assess(needs, readercaps.Observation{State: readercaps.Current, Advertisement: adv}); r.State != readercaps.Supported {
		return fmt.Errorf("%s: %s", r.State, r.Reason)
	}
	return nil
}

func (d *draft) number(_ *tree.Tree, p *tree.Plan) (err error) {
	if d.OpenMissing != "" {
		p.Warn("statusgen newbrief: could-not-check: open pull requests were not read (%s), so one of them may hold the same number.", d.OpenMissing)
	}
	if d.NoFresh != "" {
		p.Warn("statusgen newbrief: could-not-check: no freshness stamp was written (%s).", d.NoFresh)
	}
	d.num, err = allot(d.s, d.Number, d.Open, p)
	return err
}

// edges resolves what the brief waits for. A brief that is not there would never be done.
func (d *draft) edges(t *tree.Tree, _ *tree.Plan) error {
	seen := map[fact.ID]bool{}
	for _, dep := range d.Depends {
		r, ok := tree.ParseRef(strings.TrimSpace(dep))
		switch {
		case !ok || r.ID == "":
			return fmt.Errorf("dependency %q is not a brief: use <stream>/<NN>", dep)
		case r.Cell != "" || r.Repo != "" || r.Rev != 0:
			return fmt.Errorf("dependency %q names another repository or a revision: use <stream>/<NN>", dep)
		case seen[r.ID]:
			return fmt.Errorf("dependency %q is given twice", dep)
		}
		seen[r.ID] = true
		b := t.ByID[r.ID]
		if b == nil || b.Path == "" || b.Archived || b.Placeholder || !strings.HasPrefix(b.Schema, "brief-v") {
			return fmt.Errorf("dependency %s has no brief file on the board", r.ID)
		}
		d.deps = append(d.deps, b)
		d.wave = max(d.wave, b.Wave+1)
		if ref := string(r.ID); d.schema == v4 {
			d.refs = append(d.refs, r.ID.Stream()+":b-"+r.ID.Num())
		} else {
			d.refs = append(d.refs, ref)
		}
	}
	first := true
	for _, b := range d.s.Briefs {
		if d.deps == nil && strings.HasPrefix(b.Schema, "brief-v") && (first || b.Wave < d.wave) {
			d.wave, first = b.Wave, false
		}
	}
	return nil
}

func (d *draft) identity(t *tree.Tree, _ *tree.Plan) error {
	d.id = d.Stream + "/" + d.num
	if d.schema == v1 {
		return nil
	}
	var own []string
	for a, e := range t.Reg.Aliases {
		if d.s.Repo != "" && !e.Unpublished && e.Repo == d.s.Repo {
			own = append(own, a)
		}
	}
	if len(own) != 1 {
		return fmt.Errorf("a %s id needs the one alias of this stream's repository: %q has %d published in docs/streams/graph-repos.yaml", d.schema, d.s.Repo, len(own))
	}
	at := t.Reg.Cell + ":" + own[0] + ":" + d.Stream + ":"
	if d.id = at + d.num; d.schema == v2 {
		return nil
	}
	d.id = at + "b-" + d.num
	req, err := yaml.Marshal(map[string]any{"reader-requirements": map[string]any{"schema": needs.Schema, "required": []any{
		map[string]any{"operation": "syntax", "schemas": []string{v4}, "semantics": []string{}}}}})
	if err != nil {
		return err
	}
	d.extra = append(d.extra, "id: "+d.UUID)
	seen := map[string]bool{}
	for _, m := range d.Milestones {
		r, ok := tree.ParseRef(m)
		if !ok || r.Milestone == "" || r.Rev == 0 || strings.Contains(m, "/") || seen[r.Repo+":"+r.Milestone] {
			return fmt.Errorf("milestone %q must be <stream>:m-<NN>@<version>, once", m)
		}
		seen[r.Repo+":"+r.Milestone] = true
	}
	if d.Milestones != nil {
		d.extra = append(d.extra, "requires-milestones: "+list(d.Milestones))
	}
	d.extra = append(d.extra, strings.TrimSuffix(string(req), "\n"))
	return nil
}

func slug(title string) string {
	s := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	if len(s) == 0 {
		return "brief"
	}
	return strings.Join(s, "-")
}

func scalar(s string) string {
	b, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimSuffix(string(b), "\n")
}

func list(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = fmt.Sprintf("%q", s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// check is the brief's first check, from the command the author gave.
func (d *draft) check() (string, error) {
	run := strings.TrimSpace(d.Command)
	if n := len(run); n > 2 && run[0] == '`' && run[n-1] == '`' {
		run = strings.TrimSpace(run[1 : n-1])
	}
	shell := strings.ToLower(strings.TrimSpace(d.Shell))
	if run == "" {
		if run = "go test ./..."; shell != "" && shell != "sh" {
			return "", fmt.Errorf("--shell %s needs a --verify-command", shell)
		}
	}
	if m := blank(run); m != "" {
		return "", fmt.Errorf("the command still has the placeholder %s: put the real value there", m)
	}
	tags := ""
	if shell != "" && shell != "sh" {
		tags = "\n    tags: [" + scalar("shell:"+shell) + "]"
	}
	return "checks:\n  - id: \"1\"\n    class: ci" + tags + "\n    run: " + strings.ReplaceAll(scalar(run), "\n", "\n    ") +
		"\n    expect: [{kind: exit, op: \"==\", value: \"0\"}]", nil
}

// blank finds a <word> left to fill in. `cmd < in > out` closes after a space and is no placeholder.
func blank(cmd string) string {
	for rest := cmd; ; {
		_, after, ok := strings.Cut(rest, "<")
		if !ok {
			return ""
		}
		if word, _, ok := strings.Cut(after, ">"); ok && word != "" && word == strings.TrimSpace(word) && !strings.ContainsAny(word, "<&(|;'\"") {
			return "<" + word + ">"
		}
		rest = after
	}
}

func (d *draft) render(t *tree.Tree) (string, error) {
	check, err := d.check()
	if err != nil {
		return "", err
	}
	risk := make([]string, len(RiskKeys))
	for i, k := range RiskKeys {
		if risk[i] = k + ": no"; slices.Contains(d.yes, k) {
			risk[i] = k + ": yes"
		}
	}
	w := []string{"---", "brief: " + d.id, "title: " + scalar(d.Title), `why: ""`, fmt.Sprintf("wave: %d", d.wave),
		"depends: " + list(d.refs), "unblocks: []", "effort: " + d.Effort, "gate: " + d.gate(), "risk: {" + strings.Join(risk, ", ") + "}"}
	if d.yes != nil {
		w = append(w, "gate-why: "+scalar("The risk answer is yes for "+strings.Join(d.yes, ", ")+"."))
	}
	w = append(w, "issues: []", "files: []", "schema: "+d.schema)
	if d.schema != v1 {
		w = append(w, "version: 1")
	}
	w = append(w, d.extra...)
	w = append(w, check, "authored: "+t.Now.UTC().Format("2006-01-02")+" by statusgen newbrief", "sources:", "  - "+scalar(d.Stream+": "+d.Title))
	if d.Fresh != "" {
		w = append(w, "  - "+scalar("freshness-checked "+d.Fresh+" (origin/main)"))
	}
	w = append(w, "---", "", "# Brief "+d.num+" — "+d.Title, "", "## Context", "")
	if d.yes != nil {
		w = append(w, "## Human decision", "<!-- What must be decided, the options, and the recommendation. Fill this in before the work starts. -->", "")
	}
	return strings.Join(append(w, skeleton), "\n"), nil
}

const skeleton = `## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at implemented: whoever builds a brief never verifies it.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1.

<!-- The checks are in the frontmatter. Add one for each that applies, and tag it:
     mutation     the change adds a guard: break what it guards and see it fail
     neighbour    another reader uses the same output: run that one too
     flow         another component reads the value: go end to end
     dereference  the brief states a fact: look it up, do not count that it is written -->
`

// addRow puts the brief in the stream's table. Columns it does not know stay a dash.
func addRow(readme string, d *draft) (string, error) {
	lines := strings.Split(readme, "\n")
	head := slices.IndexFunc(lines, func(l string) bool {
		c := lowerCells(l)
		return slices.Contains(c, "brief") && slices.Contains(c, "wave") && slices.Contains(c, "status")
	})
	if head < 0 {
		return "", errors.New("it has no brief table (| # | Brief | Wave | ... | Status | ...)")
	}
	cell := map[string]string{"#": d.num, "wave": fmt.Sprint(d.wave), "effort": d.Effort, "status": string(fact.Todo), "gate": d.gate(),
		"brief": "[" + strings.ReplaceAll(d.Title, "|", `\|`) + "](./brief-" + d.num + "-" + slug(d.Title) + ".md)"}
	row := "|"
	for _, c := range lowerCells(lines[head]) {
		if v, ok := cell[c]; ok {
			row += " " + v + " |"
		} else {
			row += " — |"
		}
	}
	if strings.HasSuffix(lines[head], "\r") {
		row += "\r"
	}
	at, me := head+2, 0
	ordered := d.s.Native || d.s.Marked || d.s.Board == "generated"
	me, _, _ = numKey(d.num)
	for ; at < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[at]), "|"); at++ {
		if n, _, ok := numKey(legacy.Cells(lines[at])[0]); ordered && ok && n > me {
			break
		}
	}
	return strings.Join(slices.Insert(lines, min(at, len(lines)), row), "\n"), nil
}

func lowerCells(line string) []string {
	if !strings.HasPrefix(strings.TrimSpace(line), "|") {
		return nil
	}
	c := slices.Clone(legacy.Cells(line))
	for i := range c {
		c[i] = strings.ToLower(strings.TrimSpace(c[i]))
	}
	return c
}

// addUnblocks adds one edge to the frontmatter list and leaves every other byte alone.
func addUnblocks(text, ref string) (string, error) {
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines) && strings.TrimSpace(lines[i]) != "---"; i++ {
		body, eol := strings.CutSuffix(lines[i], "\r")
		key, val, _ := strings.Cut(body, ":")
		if key != "unblocks" {
			continue
		}
		same := func(s string) bool { return strings.Trim(strings.TrimSpace(s), `"'`) == ref }
		cr := ""
		if eol {
			cr = "\r"
		}
		inner, open := strings.CutPrefix(strings.TrimSpace(val), "[")
		inner, shut := strings.CutSuffix(inner, "]")
		if inner = strings.TrimSpace(inner); open && shut {
			if slices.ContainsFunc(strings.Split(inner, ","), same) {
				return text, nil
			}
			if inner != "" {
				inner += ", "
			}
			lines[i] = fmt.Sprintf("unblocks: [%s%q]%s", inner, ref, cr)
			return strings.Join(lines, "\n"), nil
		}
		if strings.TrimSpace(val) != "" {
			break
		}
		lead := "  - "
		at := i + 1
		for ; at < len(lines); at++ {
			before, item, ok := strings.Cut(lines[at], "- ")
			if !ok || strings.TrimSpace(before) != "" {
				break
			}
			if lead = before + "- "; same(item) {
				return text, nil
			}
		}
		return strings.Join(slices.Insert(lines, at, fmt.Sprintf("%s%q%s", lead, ref, cr)), "\n"), nil
	}
	return "", fmt.Errorf("its unblocks: is not a list this tool can add to: add %q by hand", ref)
}

// Judge keeps the plan only if the tree with its files breaks no rule that the tree before kept.
func Judge(p tree.Plan, before, after *tree.Tree) tree.Plan {
	bad := introduced(after, before)
	if len(bad) == 0 {
		return p
	}
	for _, f := range bad {
		p.Warn("%s", line(f))
	}
	return p.Fail(Refused, "statusgen newbrief: the brief would break the rules above, so nothing was written.")
}

func line(f tree.Finding) string {
	where := f.Path
	if f.Brief != "" {
		where = string(f.Brief)
	}
	return where + ": " + f.Msg + " [" + f.Rule + "]"
}

type subject struct {
	rule, where, key string
}

func subjectOf(f tree.Finding) subject {
	if f.Brief != "" {
		return subject{f.Rule, string(f.Brief), f.Key}
	}
	return subject{f.Rule, f.Path, f.Key}
}

// introduced lists the problems t has and none of the others has.
func introduced(t *tree.Tree, others ...*tree.Tree) []tree.Finding {
	old := map[subject]bool{}
	for _, o := range others {
		for _, f := range tree.Run(o, rules.Table) {
			old[subjectOf(f)] = true
		}
	}
	c := *t
	c.Base = others[0]
	return slices.DeleteFunc(tree.Run(&c, rules.Table), func(f tree.Finding) bool { return f.Sev != tree.Problem || old[subjectOf(f)] })
}
