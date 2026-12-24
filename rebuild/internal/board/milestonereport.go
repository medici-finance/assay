package board

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// `milestone-report` prints one milestone as JSON (milestone-report/v1): its work now and at earlier days, what it still
// waits for, and the longest chain of that.

type milestoneReport struct {
	Contract     string              `json:"contract"`
	Selected     string              `json:"selected"`
	Repo         string              `json:"repo"`
	GeneratedAt  time.Time           `json:"generatedAt"`
	Provenance   planProvenance      `json:"provenance"`
	Coverage     string              `json:"coverage"`
	Unknowns     []string            `json:"unknowns,omitempty"`
	Milestone    *reportMilestone    `json:"milestone"`
	Timezone     string              `json:"timezone"`
	Points       []planPoint         `json:"points"`
	ScopeChanges []scopeChange       `json:"scopeChanges,omitempty"`
	Unfinished   []reportNode        `json:"unfinished,omitempty"`
	Completed    []reportNode        `json:"completed,omitempty"`
	Requirements []reportRequirement `json:"requirements,omitempty"`
	Edges        []reportEdge        `json:"edges,omitempty"`
	CriticalPath reportPath          `json:"criticalPath"`
}

type planSource struct {
	Repo     string `json:"repo"`
	Path     string `json:"path"`
	Revision string `json:"revision"`
}

type planProvenance struct {
	Availability string       `json:"availability"`
	Sources      []planSource `json:"sources,omitempty"`
	ObservedAt   time.Time    `json:"observed_at"`
	Reason       string       `json:"reason,omitempty"`
	Diagnostics  []string     `json:"diagnostics,omitempty"`
}

type evidencePath struct {
	Kind string `json:"kind"`
	Repo string `json:"repo"`
	Path string `json:"path"`
}

// reportMilestone is the record. No reader observes acceptances yet, so what is left of the work is never stated.
type reportMilestone struct {
	Ref   string   `json:"ref"`
	Title string   `json:"title"`
	Owner string   `json:"owner,omitempty"`
	Scope []string `json:"scope"`
	Work  struct {
		State     string `json:"state"`
		Remaining int    `json:"remaining"`
		Reason    string `json:"reason"`
	} `json:"work"`
	Acceptance struct {
		State  string `json:"state"`
		Reason string `json:"reason"`
	} `json:"acceptance"`
	Availability  string         `json:"availability"`
	Prerequisites []string       `json:"prerequisites,omitempty"`
	Holds         []planHold     `json:"holds,omitempty"`
	Evidence      []evidencePath `json:"evidence,omitempty"`
}

type reportNode struct {
	Ref      string        `json:"ref"`
	Title    string        `json:"title,omitempty"`
	Status   string        `json:"status"`
	Effort   string        `json:"effort,omitempty"`
	Gate     string        `json:"gate,omitempty"`
	Parked   bool          `json:"parked,omitempty"`
	Reason   string        `json:"reason,omitempty"`
	Evidence *evidencePath `json:"evidence,omitempty"`
}

type reportRequirement struct {
	Ref    string `json:"ref"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Direct bool   `json:"direct,omitempty"`
	Parked bool   `json:"parked,omitempty"`
}

type reportEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

type reportPath struct {
	Nodes       []string `json:"nodes"`
	Weight      int      `json:"weight"`
	Provisional bool     `json:"provisional"`
	Reasons     []string `json:"reasons,omitempty"`
}

func MilestoneReport(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("milestone-report", stderr)
	root := fs.String("root", ".", "repository root to read; a full, clean clone, since readings are bound to its HEAD")
	want := fs.String("milestone", "", "milestone to report, <cell>:<repo>:<stream>:m-<NN>[@<version>]")
	zone := fs.String("tz", "", "IANA timezone of the daily points (required; there is no default)")
	at := fs.String("as-of", "", "RFC 3339 instant of the last point (default: now)")
	if fs.Parse(args) != nil {
		return 2
	}
	v := NewView(*root, LoadConfig(false), Options{})
	defer v.git.close()
	v.now = v.now.UTC()
	asOf := v.now
	var err error
	if *at != "" {
		asOf, err = time.Parse(time.RFC3339, *at)
	}
	if err != nil || fs.NArg() > 0 || *want == "" || *zone == "" || asOf.After(v.now) {
		fmt.Fprintln(stderr, "statusgen milestone-report: needs --milestone REF and --tz IANA-NAME, takes no arguments, and --as-of must be a past RFC 3339 instant")
		return 2
	}
	var out []byte
	r, err := v.milestoneReport(*want, *zone, asOf)
	if err == nil {
		out, err = json.MarshalIndent(r, "", "  ")
	}
	if err == nil {
		_, err = stdout.Write(append(out, '\n'))
	}
	if err != nil {
		fmt.Fprintf(stderr, "statusgen milestone-report: could-not-check — %v\n", err)
		return 6
	}
	return 0
}

func (v *View) milestoneReport(want, zone string, asOf time.Time) (*milestoneReport, error) {
	reg, err := v.aliases()
	if err != nil {
		return nil, err
	}
	owner, known, why := reg.planOwner()
	if why != "" {
		return nil, fmt.Errorf("the owning root could not be established: %s", why)
	}
	if err := v.open(true); err != nil {
		return nil, err
	}
	ref, s, err := v.selectMilestone(want, owner, known)
	if err != nil {
		return nil, err
	}
	head := v.git.line("rev-parse", "HEAD")
	if head == "" {
		return nil, errors.New("no source revision: the root's HEAD could not be read")
	}
	repo := reg.Repos[owner.Repo].Repo
	r := &milestoneReport{Contract: "milestone-report/v1", Selected: ref, Repo: repo, GeneratedAt: v.now, Timezone: zone, Coverage: "unknown"}
	record := r.fromPlan(v, s, planSource{repo, "docs/streams/" + s.Name + "/README.md", head})
	if record != nil && slices.Contains(r.Milestone.Prerequisites, ref) {
		return nil, fmt.Errorf("milestone report: dependency cycle: %s requires itself", ref)
	}
	gap, unread, h := "", "", &planHistory{}
	if s.plan == nil || len(s.plan.records) == 0 {
		gap = "the milestone's records were not read, so its membership history was not read"
	} else {
		h, gap = v.planHistory(s.Name, repo, reg, owner)
		events, err := v.statusMoves()
		if err != nil || !exists(v.path(historyFile)) {
			unread = "the lifecycle history could not be read"
		}
		h.follow(events)
	}
	if r.Points, err = h.points(ref, zone, asOf); err != nil {
		return nil, err
	}
	name := v.briefNames()
	for i := range r.Points {
		p := &r.Points[i]
		if why := cmp.Or(gap, unread); why != "" {
			p.Unknown, p.Counts, p.Blocked = append([]string{why}, p.Unknown...), nil, nil
		}
		p.Blocked = name(p.Blocked)
	}
	r.ScopeChanges = h.changes(ref, r.Points[0].At, asOf, name)
	r.CriticalPath = reportPath{Nodes: []string{}, Provisional: true, Reasons: []string{"the selected milestone could not be read"}}
	if record != nil {
		w := v.newReportWalk(r, repo)
		w.milestone(ref)
		w.finish()
	}
	return r, r.faults()
}

// selectMilestone finds a milestone and the stream that owns it; without a version it takes the only one there is.
func (v *View) selectMilestone(want string, owner *workref.Context, known workref.Registry) (string, *Stream, error) {
	spelled, versioned := want, strings.Contains(want, "@")
	if !versioned {
		spelled += "@1"
	}
	id, err := workref.Resolve(spelled, owner, known, workref.Milestone)
	if err != nil {
		return "", nil, fmt.Errorf("milestone %q: %w", want, err)
	}
	key := id.Identity.String()
	if id.Cell != owner.Cell || id.Repo != owner.Repo {
		return "", nil, fmt.Errorf("milestone %s is owned by another root; run the report there", key)
	}
	var s *Stream
	for _, at := range v.streams {
		if at.Name == id.Stream {
			s = at
		}
	}
	if s == nil {
		return "", nil, fmt.Errorf("no loaded stream %q owns milestone %s", id.Stream, key)
	}
	if versioned {
		return milestoneRef(key, id.Revision), s, nil
	}
	var found []string
	if s.plan != nil {
		for _, m := range s.plan.records {
			if m.key == key {
				found = append(found, m.ref())
			}
		}
	}
	if len(found) != 1 {
		return "", nil, fmt.Errorf("milestone %s has %d readable versions (%s); name one as @<version>", key, len(found), strings.Join(found, ", "))
	}
	return found[0], s, nil
}

// unknowns is everything that keeps the milestones of the tree from being known.
func (g *plannedBoard) unknowns() (all []string) {
	if g == nil {
		return nil
	}
	refs := map[string]bool{}
	for name, n := range g.nodes {
		if ref, ok := strings.CutPrefix(name, "milestone "); ok && n.loaded {
			refs[ref] = true
		}
	}
	for _, row := range g.rows {
		for _, need := range row.needs {
			refs[planName(need)] = true
		}
	}
	for _, ref := range sortedPaths(refs) {
		for _, h := range g.holds(ref, g.unknown) {
			if h.State == couldNotCheck {
				all = append(all, h.Ref+": "+h.Reason)
			}
		}
	}
	all = append(all, g.unknown...)
	slices.Sort(all)
	return slices.Compact(all)
}

// fromPlan fills in the selected record and how much of the stream's plan could be read.
func (r *milestoneReport) fromPlan(v *View, s *Stream, source planSource) *milestone {
	r.Provenance = planProvenance{ObservedAt: v.now}
	p := &r.Provenance
	var records []milestone
	if s.plan != nil {
		for _, note := range append(slices.Clone(s.plan.refused), s.plan.unknown...) {
			r.Unknowns = append(r.Unknowns, note.path+": "+note.why)
		}
		r.Unknowns = append(r.Unknowns, v.planned.unknowns()...)
		slices.Sort(r.Unknowns)
		records = s.plan.records
	}
	why := ""
	switch {
	case s.plan == nil:
		why = "stream did not opt in to milestone-v1"
	case len(records) > 0:
		p.Sources = []planSource{source}
	case len(r.Unknowns) > 0:
		why, p.Diagnostics = "the milestone plan could not be read", slices.Clone(r.Unknowns)
	default:
		p.Sources = []planSource{source}
	}
	i := slices.IndexFunc(records, func(m milestone) bool { return m.ref() == r.Selected })
	if i < 0 {
		p.Availability, p.Reason = couldNotCheck, cmp.Or(why, "the stream's milestone plan has no record of this version")
		r.Unknowns = append([]string{p.Reason}, r.Unknowns...)
		return nil
	}
	p.Availability, p.Reason = "partial", "milestone coverage is incomplete"
	m := &records[i]
	it := &reportMilestone{Ref: m.ref(), Title: m.Title, Owner: m.Owner, Scope: []string{}, Availability: "unknown", Holds: v.planned.holds(m.ref(), v.planned.unknown)}
	it.Work.State, it.Work.Reason = "unknown", "readiness coverage for this milestone is incomplete"
	it.Acceptance.State, it.Acceptance.Reason = couldNotCheck, it.Work.Reason
	for _, w := range m.contributes {
		it.Scope = append(it.Scope, w.LogicalKey)
	}
	for _, need := range m.requires {
		it.Prerequisites = append(it.Prerequisites, planName(need))
	}
	for _, c := range m.criteria {
		for _, file := range c.evidence {
			if e := pathEvidence(source.Repo, file); e != nil && !slices.Contains(it.Evidence, *e) {
				it.Evidence = append(it.Evidence, *e)
			}
		}
	}
	r.Milestone = it
	return m
}

var ownerNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

func ownerName(repo string) bool {
	owner, name, _ := strings.Cut(repo, "/")
	return ownerNameRe.MatchString(repo) && !in(owner, ".", "..") && !in(name, ".", "..")
}

// pathEvidence is a file of the repository as evidence, nil when it cannot be named as one.
func pathEvidence(repo, file string) *evidencePath {
	unclean := slices.ContainsFunc(strings.Split(file, "/"), func(part string) bool { return in(part, "", ".", "..") })
	control := strings.ContainsFunc(file, func(c rune) bool { return c < ' ' || c == 0x7f || c == '\\' })
	if unclean || control || !ownerName(repo) {
		return nil
	}
	return &evidencePath{"path", repo, file}
}

// faults are what makes the report one that its readers would refuse.
func (r *milestoneReport) faults() error {
	var all []error
	bad := func(format string, a ...any) { all = append(all, fmt.Errorf("milestone report: "+format, a...)) }
	if r.Repo == "" {
		bad("selected, repo, timezone and generatedAt are required")
	}
	if len(r.Provenance.Sources) > 0 && !ownerName(r.Repo) {
		bad("source: repo %q is not <owner>/<name>", r.Repo)
	}
	for i := range r.Points {
		if i > 0 && !r.Points[i].At.After(r.Points[i-1].At) {
			bad("points[%d] is not after the point before it", i)
		}
	}
	return errors.Join(all...)
}

// briefNames replaces the uuids of briefs with their keys, and sorts.
func (v *View) briefNames() func([]string) []string {
	keys := map[string]string{}
	if v.planned != nil {
		for _, key := range sortedPaths(v.planned.rows) {
			row := v.planned.rows[key]
			if bf := v.briefOf(row.stream, row.Num); bf != nil && bf.ID != "" {
				keys[bf.ID] = key
			}
		}
	}
	return func(ids []string) (out []string) {
		for _, id := range ids {
			uuid, revision, pinned := strings.Cut(id, "@")
			if key := keys[uuid]; key != "" {
				if id = key; pinned {
					id += "@" + revision
				}
			}
			out = append(out, id)
		}
		slices.Sort(out)
		return out
	}
}

// briefOf is the last typed file that carries a brief's number.
func (v *View) briefOf(s *Stream, num string) (found *BriefFile) {
	for _, file := range v.briefPaths(s) {
		if n, ok := briefNum(file); ok && n == num {
			if bf, err := v.brief(file); err == nil && bf != nil {
				found = bf
			}
		}
	}
	return found
}

// reportWalk collects what the selected milestone waits for, down to finished briefs.
type reportWalk struct {
	*View
	r      *milestoneReport
	repo   string
	parked map[string]bool // milestones of streams that are not active
	nodes  map[string]reportNode
	needs  map[string]reportRequirement
	edges  map[reportEdge]bool
	walked map[string]bool
}

func (v *View) newReportWalk(r *milestoneReport, repo string) *reportWalk {
	w := &reportWalk{View: v, r: r, repo: repo, parked: map[string]bool{}, nodes: map[string]reportNode{},
		needs: map[string]reportRequirement{}, edges: map[reportEdge]bool{}, walked: map[string]bool{}}
	for _, s := range v.streams {
		if s.plan != nil {
			for _, m := range s.plan.records {
				w.parked[m.ref()] = s.Status != "active"
			}
		}
	}
	return w
}

func (w *reportWalk) milestone(ref string) {
	n := w.planned.nodes["milestone "+ref]
	if w.walked[ref] || n == nil {
		return
	}
	w.walked[ref] = true
	for _, work := range n.works {
		w.brief(work.key, work.unknown)
		w.edges[reportEdge{work.key, ref, "contributes"}] = true
	}
	for _, before := range n.milestones() {
		w.require(before, "")
		w.edges[reportEdge{before, ref, "requires"}] = true
	}
}

func (w *reportWalk) brief(key, unread string) {
	row, scanned := w.planned.rows[key]
	n, seen := w.nodes[key]
	if !seen {
		n = reportNode{Ref: key}
		if scanned {
			n = reportNode{Ref: key, Title: row.Title, Status: row.Status, Effort: row.Effort, Gate: row.Gate, Parked: row.stream.Status != "active"}
			for _, file := range w.briefPaths(row.stream) {
				if num, ok := briefNum(file); ok && num == row.Num {
					n.Evidence = pathEvidence(w.repo, w.rel(file))
					break
				}
			}
		}
	}
	if !scanned && unread == "" {
		unread = "brief " + key + " is not in a loaded source snapshot"
	} else if scanned && row.Status != "withdrawn" && !in(row.Status, briefStatuses...) {
		unread = fmt.Sprintf("the brief's status %q is not a lifecycle state", row.Status)
	}
	if unread != "" {
		n.Status, n.Reason = "unknown", unread
	}
	w.nodes[key] = n
	if n.Status == "done" || w.walked[key] || !scanned {
		return
	}
	w.walked[key] = true
	for _, need := range w.planned.nodes["brief "+key].needs {
		if dep, ok := strings.CutPrefix(need, "brief "); ok {
			w.brief(dep, "")
			w.edges[reportEdge{dep, key, "depends"}] = true
		}
	}
	for _, need := range row.needs {
		ref, unresolved := planName(need), ""
		if need.Revision == 0 {
			unresolved = w.unresolved(ref)
		}
		w.require(ref, unresolved)
		w.edges[reportEdge{ref, key, "start-requirement"}] = true
	}
}

func (w *reportWalk) unresolved(ref string) string {
	reg, _ := w.aliases()
	owner, known, _ := reg.planOwner()
	_, err := workref.Resolve(ref, owner, known, workref.Milestone)
	return fmt.Sprintf("the reference did not resolve: %v", err)
}

func (w *reportWalk) require(ref, unresolved string) {
	if _, seen := w.needs[ref]; seen || ref == w.r.Selected {
		return
	}
	q := reportRequirement{Ref: ref, State: couldNotCheck, Reason: unresolved, Direct: slices.Contains(w.r.Milestone.Prerequisites, ref), Parked: w.parked[ref]}
	if n := w.planned.nodes["milestone "+ref]; unresolved == "" && (n == nil || !n.loaded) {
		q.Reason = "not a loaded record version"
	} else if unresolved == "" {
		w.judge(&q)
	}
	w.needs[ref] = q
	w.milestone(ref)
}

func (w *reportWalk) judge(q *reportRequirement) {
	holds := w.planned.holds(q.Ref, w.planned.unknown)
	left := 0
	for _, h := range holds {
		if h.Kind == "work" {
			left++
		}
	}
	ours := slices.IndexFunc(w.r.Milestone.Holds, func(h planHold) bool { return h.Kind == "prerequisite" && h.Ref == q.Ref })
	switch q.Reason = holds[0].Reason; {
	case left > 0:
		q.State, q.Reason = unsatisfied, fmt.Sprintf("%d contributing briefs remain", left)
	case blockedBy(holds):
		q.State, q.Reason = unsatisfied, "the evaluator holds this milestone: "+q.Reason
	case ours >= 0:
		q.Reason = w.r.Milestone.Holds[ours].Reason
	}
}

func (w *reportWalk) finish() {
	r, done := w.r, map[string]bool{}
	for _, key := range sortedPaths(w.nodes) {
		if n := w.nodes[key]; n.Status == "done" {
			done[key] = true
			r.Completed = append(r.Completed, n)
		} else {
			r.Unfinished = append(r.Unfinished, n)
		}
	}
	for _, ref := range sortedPaths(w.needs) {
		r.Requirements = append(r.Requirements, w.needs[ref])
	}
	for e := range w.edges {
		if !done[e.From] && !done[e.To] {
			r.Edges = append(r.Edges, e)
		}
	}
	slices.SortFunc(r.Edges, func(a, b reportEdge) int {
		return strings.Compare(a.From+"\x00"+a.To+"\x00"+a.Kind, b.From+"\x00"+b.To+"\x00"+b.Kind)
	})
	r.CriticalPath = r.criticalPath()
}

// weight is how much work a brief still is, and why that is not certain.
func (n reportNode) weight() (weight int, unsure string) {
	switch n.Status {
	case "implemented":
		return 1, ""
	case "verified":
		return 0, ""
	case "withdrawn":
		return 0, n.Ref + " is withdrawn but still listed; re-scoping it is a human decision"
	case "unknown":
		return 0, n.Ref + " has no readable status"
	}
	if weight = strings.Index("SML", n.Effort) + 1; len(n.Effort) != 1 || weight == 0 {
		weight, unsure = 0, n.Ref+" has no S, M or L effort"
	}
	if n.Gate == "human" {
		weight++
	}
	return weight, unsure
}

// criticalPath is the heaviest chain of what is not done, and the longer of two as heavy.
func (r *milestoneReport) criticalPath() reportPath {
	weight, into := map[string]int{}, map[string][]string{}
	why := []string{"milestone coverage is unknown"}
	for _, n := range r.Unfinished {
		w, unsure := n.weight()
		if weight[n.Ref] = w; unsure != "" {
			why = append(why, unsure)
		}
	}
	for _, q := range r.Requirements {
		if q.State == couldNotCheck {
			why = append(why, q.Ref+" could not be checked")
		}
	}
	for _, e := range r.Edges {
		into[e.To] = append(into[e.To], e.From)
	}
	best, open, cycle := map[string]reportPath{}, map[string]bool{}, false
	var visit func(string) reportPath
	visit = func(at string) (top reportPath) {
		if found, ok := best[at]; ok {
			return found
		}
		if open[at] {
			cycle = true
			return top
		}
		open[at] = true
		for _, from := range into[at] {
			if c := visit(from); c.Weight > top.Weight || c.Weight == top.Weight && len(c.Nodes) > len(top.Nodes) {
				top = c
			}
		}
		open[at] = false
		best[at] = reportPath{Nodes: append(slices.Clone(top.Nodes), at), Weight: top.Weight + weight[at]}
		return best[at]
	}
	path := visit(r.Selected)
	if cycle {
		path, why = reportPath{Nodes: []string{}}, append(why, "the prerequisites contain a dependency cycle")
	}
	path.Provisional, path.Reasons = true, why
	return path
}
