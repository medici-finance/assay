package tree

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/issueflow"
	"github.com/medici-finance/assay/statusgen/fact"
)

// briefFileNum returns NN of "brief-NN[a][-slug].md".
func briefFileNum(name string) (string, bool) {
	s, ok := strings.CutPrefix(name, "brief-")
	s, md := strings.CutSuffix(s, ".md")
	num, _, _ := strings.Cut(s, "-")
	return num, ok && md && fact.BriefNum(num)
}

// issueFileNum returns the stem of "[<repo>-]issue-N.md".
func issueFileNum(name string) (string, bool) {
	s, ok := strings.CutSuffix(name, ".md")
	return s, ok && strings.Contains(s, "issue-") && slug(s) && fact.BriefNum(s)
}

// file is one brief or placeholder file on its own, before a stream claims it.
type file struct {
	*Brief
	num, body string
	err       error // not readable as a brief: the row, if any, stands alone
	plain     bool  // no brief schema: a note that shares the name pattern, or a pre-schema brief
}

func readBrief(src source, c *Config, p, num string) file {
	b := &Brief{Path: p}
	raw, err := src.read(p)
	if err != nil {
		return file{Brief: b, num: num, err: err}
	}
	f, body, err := parseFront(raw)
	if err != nil {
		return file{Brief: b, num: num, body: body, err: err, plain: err == errNoFront}
	}
	b.BodyHash = fact.Sum([]byte(body))
	b.Meta, b.Schema = f.m, f.str("schema")
	schema := strings.ToLower(b.Schema) // lint asks for the right spelling, of a file that is known for a brief
	if schema == "placeholder-v1" {
		b.placeholder(&f, src, c)
	} else {
		b.fields(&f)
	}
	b.Bad = f.bad
	return file{Brief: b, num: num, body: body, plain: !b.Placeholder && !strings.HasPrefix(schema, "brief-v")}
}

func (b *Brief) fields(f *front) {
	b.UUID, b.Name, b.Title = f.str("id"), f.str("brief"), f.str("title")
	b.Wave, b.Effort, b.Gate = f.num("wave"), strings.ToUpper(f.str("effort")), f.gate()
	b.Value, b.ExecTier, b.Domain = f.word("value"), f.word("exec-tier"), f.word("domain")
	if b.Revision = f.num("version"); f.m["version"] == nil {
		b.Revision = 1
	}
	b.Authored = f.dateLed("authored")
	b.Depends, b.Unblocks = plainRefs(f.list("depends")), plainRefs(f.list("unblocks"))
	b.Gates, b.Feathers = edges(f, "gates", "on"), edges(f, "feathers", "ref")
	for _, m := range f.maps("handoffs", "consumer", "needs", "contract") {
		b.Handoffs = append(b.Handoffs, fact.Handoff{Consumer: plainRef(m["consumer"]), Needs: m["needs"], Contract: m["contract"]})
	}
	b.Milestones, b.Issues = f.list("requires-milestones"), f.list("issues")
	b.Files, b.Inputs, b.Satisfies = f.list("files"), f.list("inputs"), f.list("satisfies")
	if _, prose := f.m["consumers"].(string); !prose {
		b.Consumers = f.list("consumers")
	}
	b.BlockedBy, b.HomedIn, b.DeliverableRepo = f.word("blocked-by"), f.str("homed-in"), f.str("deliverable_repo")
	b.Design, b.Ruling, b.DecisionIssue = f.str("design"), f.str("ruling"), f.num("decision-issue")
	b.Measures = f.optStr("measures")
	b.Why, b.GateWhy, b.ExecTierWhy, b.SplitFrom = f.str("why"), f.str("gate-why"), f.str("exec-tier-why"), f.str("split-from")
	b.Sources, b.Supersedes, b.TrackedIn = f.list("sources"), f.list("supersedes"), f.list("tracked-in")
	for _, m := range f.maps("delivery", "in", "covers", "note") {
		b.Delivers = append(b.Delivers, Delivers{m["in"], strings.ToLower(m["covers"]), m["note"]})
	}
	b.Parallel = shards(f)
	for _, m := range f.maps("holds", "why", "ask", "id", "state", "ruling", "on-card", "typed") {
		b.Holds = append(b.Holds, Hold{ID: m["id"], Ask: m["ask"], Why: m["why"], State: cmp.Or(strings.ToLower(m["state"]), HoldOpen), Ruling: m["ruling"],
			OnCard: strings.EqualFold(m["on-card"], "true") && m["id"] != "", // a card cannot list what has no name
			Typed:  strings.EqualFold(m["typed"], "true")})
	}
	if l, ok := f.m["holds"].([]any); f.m["holds"] != nil && (!ok || len(b.Holds) < len(l)) {
		b.Holds = append(b.Holds, Hold{Why: "a hold of this brief does not read", State: HoldOpen}) // which is no way around it
	}
	b.risk(f)
	if f.m["withdrawn-date"] != nil || f.m["withdrawn-reason"] != nil || f.m["superseded-by"] != nil {
		w := &Withdrawal{Reason: f.str("withdrawn-reason"), SupersededBy: f.list("superseded-by")}
		if d := f.date("withdrawn-date"); !d.IsZero() {
			w.Date = d.Format(time.DateOnly)
		}
		b.Withdrawal = w
	}
}

// Plans: the brief says that it changes this file.
func (b *Brief) Plans(file string) bool {
	return slices.ContainsFunc(b.Files, func(own string) bool {
		return file == own || strings.HasSuffix(own, "/") && strings.HasPrefix(file, own)
	})
}

func (b *Brief) risk(f *front) {
	m, ok := f.m["risk"].(map[string]any)
	if !ok {
		if f.m["risk"] != nil {
			f.wrong("risk", "a mapping")
		}
		return
	}
	set := 0
	for k, to := range map[string]*bool{"regulatory": &b.Risk.Regulatory, "customer": &b.Risk.Customer,
		"irreversible": &b.Risk.Irreversible, "sensitive-data": &b.Risk.SensitiveData} {
		v := m[k]
		if s, text := v.(string); text {
			v = strings.ToLower(strings.TrimSpace(s))
		}
		switch v {
		case "yes", true:
			*to = true
			set++
		case "no", false:
			set++
		case nil:
		default:
			f.wrong("risk "+k, "yes or no")
		}
	}
	b.RiskSet = set == 4
}

// plainRef drops what a same-repository spelling adds, so that edges compare as ids.
func plainRef(s string) string {
	if r, ok := ParseRef(s); ok && r.ID != "" && r.Repo == "" {
		return string(r.ID)
	}
	return s
}

func plainRefs(l []string) []string {
	for i := range l {
		l[i] = plainRef(l[i])
	}
	return l
}

func edges(f *front, key, ref string) (out []fact.Edge) {
	for _, m := range f.maps(key, ref, "type", "reason") {
		e := fact.Edge{Ref: plainRef(m[ref]), Type: strings.ToLower(m["type"]), Reason: m["reason"]}
		if e.Type == "" && key == "feathers" {
			e.Type = "build-dep"
		}
		out = append(out, e)
	}
	return out
}

func shards(f *front) (out []Shard) {
	l, _ := f.m["parallel-streams"].([]any)
	for i, x := range l {
		m, _ := x.(map[string]any)
		s := front{m: m}
		out = append(out, Shard{s.str("name"), s.list("files")})
		if m == nil || s.bad != nil {
			f.bad = append(f.bad, fmt.Sprintf("parallel-streams entry %d needs a name and files", i+1))
		}
	}
	return out
}

// notWork are the labels that say an issue is a state of the machinery, not something to build;
// decisionOwed those that say it waits for somebody's decision. topology.yaml states both.
var (
	notWork      = []string{"verify-gate", "live-verify", "needs-decision", "review-request", "needs-human"}
	decisionOwed = []string{"needs-decision", "question", "needs-human"}
)

// NotWork lists the labels that keep an issue off the board.
func NotWork() []string { return slices.Clone(notWork) }

// NotWork: one of its labels keeps it off the board.
func (i *Issue) NotWork() bool {
	return slices.ContainsFunc(i.Labels, func(l string) bool { return slices.Contains(notWork, strings.ToLower(strings.TrimSpace(l))) })
}

func (b *Brief) placeholder(f *front, src source, c *Config) {
	b.Placeholder, b.Name = true, f.str("brief")
	b.Wave, b.Value, b.Labels = f.num("wave"), f.word("value"), f.list("labels")
	b.Blocked, b.CloseCandidate = f.str("blocked"), f.str("close-candidate")
	b.Gate, b.Effort = f.gate(), strings.ToUpper(f.str("effort"))
	if b.Effort == "" {
		b.Effort = "M"
	}
	if b.Gate == "" {
		b.Gate = c.PlaceholderGate(b.Labels)
	}
	item := fmt.Sprintf("%s#%d", f.str("repo"), f.num("issue"))
	b.Issues = []string{item}
	b.Title = fmt.Sprintf("%s — see issue (gate:%s, effort:%s)", item, b.Gate, b.Effort)
	if b.CloseCandidate != "" {
		b.Title = "[close:" + b.CloseCandidate + "] " + b.Title
	}
	if b.Blocked != "" {
		b.Title = "[blocked:" + b.Blocked + "] " + b.Title
	}
	if a := b.triage(f, src, item); !issueflow.RepairDispositionSettled(a) {
		b.Intake, b.IntakeWhy = a.State, a.Reason
		b.Title = "[intake:" + a.State + "] " + b.Title
	}
}

func (b *Brief) triage(f *front, src source, item string) issueflow.IntakeAssessment {
	h, err := companion(src, b.Path, f.str("handoff"))
	if err != nil {
		f.bad = append(f.bad, err.Error())
	}
	if h == nil {
		h = &issueflow.IntakeHandoff{}
	}
	return Assess(*h, item, f.str("handoff-opened"), b.Labels, h.Schema != "")
}

// companion reads the judgment that lies beside a record: nil when the record names none. Only a
// file of the same folder is read, and no link that leads out of it is followed.
func companion(src source, owner, name string) (*issueflow.IntakeHandoff, error) {
	if name == "" {
		return nil, nil
	}
	if path.Base(name) != name || path.Ext(name) != ".json" {
		return nil, fmt.Errorf("handoff %q must be the name of a .json file beside it", name)
	}
	read := func() ([]byte, error) { return src.read(path.Join(path.Dir(owner), name)) }
	if d, ok := src.(*disk); ok {
		read = func() ([]byte, error) {
			dir, err := os.OpenRoot(filepath.Join(d.root, path.Dir(owner)))
			if err != nil {
				return nil, err
			}
			defer func() { _ = dir.Close() }()
			return dir.ReadFile(name)
		}
	}
	raw, err := read()
	if err != nil {
		return nil, fmt.Errorf("handoff %s: %w", name, err)
	}
	h, err := issueflow.DecodeIntakeHandoff(raw)
	if err != nil {
		return nil, fmt.Errorf("handoff %s: %w", name, err)
	}
	return &h, nil
}

// Assess is what a judgment comes to on one source event. complete says that all of it was read.
func Assess(h issueflow.IntakeHandoff, item, opened string, labels []string, complete bool) issueflow.IntakeAssessment {
	c := issueflow.CandidateForLabels(issueflow.Candidate{}, labels)
	for _, l := range labels {
		l = strings.ToLower(strings.TrimSpace(l))
		c.Excluded = c.Excluded || slices.Contains(notWork, l)
		c.DecisionOwed = c.DecisionOwed || slices.Contains(decisionOwed, l)
		c.HelpWanted = c.HelpWanted || l == "help wanted"
	}
	in := issueflow.IntakeFacts{Item: item, Opened: opened, Complete: complete, Candidate: c}
	if h.Verification != nil {
		in.Verification = issueflow.HandoffFacts{Source: h.Verification.Source}
	}
	return issueflow.AssessIntakeHandoff(h, in)
}

// take fills b from the README row that lists it; the brief file wins where both speak.
func (b *Brief) take(r row) {
	b.InTable = true
	b.Legacy = &Legacy{Verified: r.verified, Reviewed: r.reviewed, Cell: r.cell, Status: r.status, Effort: r.effort, Wave: r.wave}
	if b.Meta != nil {
		if b.Title == "" {
			b.Title = r.title
		}
		return
	}
	b.Title, b.Wave, b.Effort = r.title, r.wave, r.effort
}

// Shown is the status that people read. `blocked-by: env` shows as blocked while the work is open, and
// the records keep the state that the brief returns to when the key goes.
func (b *Brief) Shown() fact.Status {
	if b.BlockedBy == "env" && (b.State.Status == fact.Todo || b.State.Status == fact.InProgress) {
		return fact.Blocked
	}
	return b.State.Status
}

var errTable = errors.New("brief table")

// BoardBegin and BoardEnd go around the brief table that statusgen writes.
const (
	BoardBegin = "<!-- statusgen:briefs:begin -->"
	BoardEnd   = "<!-- statusgen:briefs:end -->"
)

func readStream(src source, dir string) (*Stream, []row, error) {
	s := &Stream{Name: path.Base(dir), Path: dir}
	raw, err := src.read(path.Join(dir, "README.md"))
	if err != nil {
		return s, nil, err
	}
	f, body, err := parseFront(raw)
	if err != nil {
		if isRegisterIndex(string(raw)) {
			return nil, nil, nil
		}
		return s, nil, err
	}
	s.Title = heading(body)
	s.Repo, s.Serves, s.Status = f.str("repo"), f.str("serves"), f.word("status")
	s.Priority, s.Track, s.External = strings.ToUpper(f.str("priority")), f.word("track"), f.str("external")
	s.Tiering, s.Theme, s.Owner = f.str("tiering"), f.str("theme"), f.str("owner")
	s.Board, s.Spec, s.Traced = f.str("board"), f.str("spec"), f.flag("traced")
	s.Marked = strings.Contains(body, BoardBegin) && strings.Contains(body, BoardEnd)
	s.Issues, s.MaxConcurrent = f.list("issues"), f.num("max-concurrent")
	s.Meta, s.Extra = f.m, maps.Clone(f.m)
	for _, k := range []string{"stream", "status", "priority", "track", "issues", "external", "tiering",
		"max-concurrent", "serves", "theme", "owner", "repo", "board", "traced", "spec"} {
		delete(s.Extra, k)
	}
	if n := f.str("stream"); n != s.Name {
		f.bad = append(f.bad, "stream: "+strconv.Quote(n)+" is not the directory's name")
	}
	rows, bad := briefTable(body)
	s.Bad = append(f.bad, bad...)
	if bad != nil {
		err = fmt.Errorf("%w: %s", errTable, strings.Join(bad, "; "))
	}
	return s, rows, err
}

func heading(body string) string {
	for l := range strings.SplitSeq(body, "\n") {
		if h, ok := strings.CutPrefix(l, "# "); ok {
			return strings.TrimSpace(h)
		}
	}
	return ""
}

// isRegisterIndex: a README without readable frontmatter may say that its directory is a register.
func isRegisterIndex(raw string) bool {
	return strings.Contains(strings.ToLower(strings.Join(strings.Fields(raw), " ")), "register, not a stream")
}
