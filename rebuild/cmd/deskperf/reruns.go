package main

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const (
	measured      = "measured"
	couldNotCheck = "could-not-check"

	noTokens   = "token usage is recorded for worker dispatches only"
	notCounted = "verifier dispatches that landed no outcome record are not counted: the register is the only source of runs"
)

var (
	briefKey  = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)/([0-9]+)$`)
	briefLine = regexp.MustCompile(`(?m)^brief:[ \t]*['"]?([^'"\s]+)['"]?[ \t]*$`)
	briefID   = regexp.MustCompile(`^([a-z][a-z0-9-]{0,39}:[a-z][a-z0-9-]{0,39}:[a-z][a-z0-9-]{0,39}):([0-9]{1,12})$`)

	verifiers = perfrec.V3Filter{Role: "verify"}
)

// state is a figure's standing. Its zero value means measured, and the figure is shown.
type state struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
}

func (s state) ok() bool       { return s == state{} }
func (s state) String() string { return s.State + " (" + s.Reason + ")" }

func (s state) or(v any) any {
	if s.ok() {
		return v
	}
	return s
}

func unchecked(format string, a ...any) state { return state{couldNotCheck, fmt.Sprintf(format, a...)} }

type cost struct{ wallMs, cpuMs, cpuRecords, requests int64 }

// costOf adds up verifier records.
func costOf(rs []record) (c cost, err error) {
	s, err := perfrec.ReduceV3(rs, perfrec.ProfileWorkflow, "role", verifiers)
	if err != nil {
		return c, asRefusal(err)
	}
	for _, g := range s.Groups {
		c.add(cost{g.SumOwnProcessWallMs, g.SumOwnCPUMs, int64(g.CPURecords), 0})
	}
	for _, r := range s.Requests {
		c.requests += r.Attempts
	}
	return c, nil
}

func (c *cost) add(o cost) {
	c.wallMs += o.wallMs
	c.cpuMs += o.cpuMs
	c.cpuRecords += o.cpuRecords
	c.requests += o.requests
}

func (c cost) cpuState() state {
	if c.cpuRecords == 0 {
		return unchecked("no summed row carries a CPU measure")
	}
	return state{}
}

func (c cost) String() string {
	cpu := fmt.Sprintf("%d ms (%d records)", c.cpuMs, c.cpuRecords)
	if s := c.cpuState(); !s.ok() {
		cpu = s.String()
	}
	return fmt.Sprintf("own-process wall %d ms; own CPU %s; request attempts %d", c.wallMs, cpu, c.requests)
}

type costJSON struct {
	Wall     any `json:"sumOwnProcessWallMs"`
	CPU      any `json:"sumOwnCpuMs"`
	CPUCount any `json:"cpuRecords"`
	Requests any `json:"requestAttempts"`
}

func (c cost) json(s state) costJSON {
	return costJSON{s.or(c.wallMs), s.or(c.cpuState().or(c.cpuMs)), s.or(c.cpuRecords), s.or(c.requests)}
}

// attempt is one verification run with the performance records that fall inside its window.
type attempt struct {
	outcome.Run
	label string
	state state
	rows  int
	cost  cost
}

// side is the sum over some attempts: all of them, or those that earned nothing.
type side struct {
	runs, measured int
	cost           cost
	gaps           []string
}

func (s *side) add(a attempt) {
	s.runs++
	if !a.state.ok() {
		s.gaps = append(s.gaps, a.label+" "+a.state.State)
		return
	}
	s.measured++
	s.cost.add(a.cost)
}

func (s side) state() state {
	if s.runs > 0 && s.measured == 0 {
		return unchecked("no run on this side has a measured cost: %s", strings.Join(s.gaps, ", "))
	}
	return state{}
}

type sideJSON struct {
	Runs     int `json:"runs"`
	Measured int `json:"measured"`
	costJSON
}

func (s side) json() sideJSON { return sideJSON{s.runs, s.measured, s.cost.json(s.state())} }

func (s side) String() string {
	if st := s.state(); !st.ok() {
		return st.String()
	}
	return fmt.Sprintf("%s — %d of %d run(s) measured", s.cost, s.measured, s.runs)
}

type invalidRecord struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type briefRuns struct {
	Brief         string         `json:"brief"`
	Runs          int            `json:"runs"`
	ByDisposition map[string]int `json:"byDisposition"`
	ByReason      map[string]int `json:"byReason"`

	runs       []outcome.Run
	unreadable []string
}

func countRuns(brief string, records []outcome.Record) briefRuns {
	b := briefRuns{Brief: brief, ByDisposition: map[string]int{}, ByReason: map[string]int{}}
	b.runs, b.unreadable = outcome.Runs(records)
	b.Runs = len(b.runs)
	for _, r := range b.runs {
		b.ByDisposition[r.Disposition]++
		if r.Reason != "" {
			b.ByReason[r.Reason]++
		}
	}
	return b
}

func (b briefRuns) print() {
	fmt.Printf("%s: %d verification runs, %d uncredited, %d discarded, %d unrecorded\n", b.Brief, b.Runs,
		b.ByDisposition[outcome.Uncredited], b.ByDisposition[outcome.Discarded], b.ByDisposition[outcome.Unrecorded])
}

func printEnd(invalid []invalidRecord) {
	for _, i := range invalid {
		fmt.Printf("invalid %s: %s\n", i.Path, i.Reason)
	}
	fmt.Println("not counted: " + notCounted)
}

func reruns(args []string) error {
	fs := flag.NewFlagSet("deskperf reruns", flag.ContinueOnError)
	root := fs.String("root", "", "the repository checkout whose verify-outcome register is read (required)")
	brief := fs.String("brief", "", "one brief, <stream>/<NN>: counts plus the cost block")
	days := fs.Int("days", perfrec.RetentionDays, "UTC days of perf history to join (1-7)")
	asJSON := fs.Bool("json", false, "emit one JSON object with three-state values")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *root == "" {
		return kit.Refused("--root is required: the checkout whose verify-outcome register is read")
	}
	if err := checkWindow(*days); err != nil {
		return err
	}
	if *brief != "" && !briefKey.MatchString(*brief) {
		return kit.Refusedf("--brief %q: want <stream>/<NN>", *brief)
	}
	records, err := outcome.Read(os.DirFS(*root), *root)
	if err != nil {
		return kit.Unverifiable("cannot read the verify-outcome register under "+*root, err)
	}
	valid := map[string][]outcome.Record{}
	invalid := []invalidRecord{}
	for _, r := range records {
		if *brief != "" && r.Brief != *brief {
			continue
		}
		var fields map[string]json.RawMessage
		err := json.Unmarshal(r.Raw, &fields)
		if err == nil {
			_, err = outcome.CheckAttempts(fields)
		}
		if err != nil {
			invalid = append(invalid, invalidRecord{shownPath(*root, r.Source), err.Error()})
			continue
		}
		valid[r.Brief] = append(valid[r.Brief], r)
	}
	if *brief != "" {
		b := countRuns(*brief, valid[*brief])
		for _, source := range b.unreadable {
			invalid = append(invalid, invalidRecord{shownPath(*root, source), "attempts could not be decoded"})
		}
		return oneBrief(b, *root, *days, invalid, *asJSON)
	}
	all := []briefRuns{}
	for b, rs := range valid {
		all = append(all, countRuns(b, rs))
	}
	slices.SortFunc(all, func(a, b briefRuns) int { return cmp.Or(cmp.Compare(b.Runs, a.Runs), cmp.Compare(a.Brief, b.Brief)) })
	if *asJSON {
		return printJSON(struct {
			Briefs     []briefRuns     `json:"briefs"`
			Invalid    []invalidRecord `json:"invalid"`
			NotCounted string          `json:"notCounted"`
		}{all, invalid, notCounted})
	}
	for _, b := range all {
		b.print()
	}
	printEnd(invalid)
	return nil
}

func shownPath(root, source string) string {
	_, p, _ := strings.Cut(source, ":")
	if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return p
}

// workOf names a brief the way performance records do: its frontmatter id without leading zeros, and the origin.
func workOf(root, brief string) (w perfrec.WorkRef, err error) {
	stream, num, _ := strings.Cut(brief, "/")
	pattern := filepath.Join(root, "docs", "streams", stream, "brief-"+num+"-*.md")
	files, _ := filepath.Glob(pattern)
	if len(files) != 1 {
		return w, kit.Unverifiable(fmt.Sprintf("brief file for %s: want exactly one %s, found %d", brief, pattern, len(files)), nil)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		return w, kit.Unverifiable("cannot read brief file "+files[0], err)
	}
	line := briefLine.FindStringSubmatch(briefdoc.Frontmatter(string(raw)))
	if line == nil {
		return w, kit.Unverifiable("brief file "+files[0]+" has no frontmatter brief: id", nil)
	}
	fail := func(why string) (perfrec.WorkRef, error) {
		return w, kit.Unverifiable(fmt.Sprintf("brief file %s: refused: brief id %q %s", files[0], line[1], why), nil)
	}
	id := briefID.FindStringSubmatch(line[1])
	if id == nil {
		return fail("is not <a>:<b>:<stream>:<NN> (a <stream>/<NN> key is never a perf work ref)")
	}
	n := strings.TrimLeft(id[2], "0")
	if n == "" {
		return fail("has number 0, which no perf work ref accepts")
	}
	w = perfrec.WorkRef{Kind: "brief", Repo: "example/example", Brief: id[1] + ":" + n}
	if _, _, err := perfrec.SelectV3(nil, perfrec.ProfileWorkflow, perfrec.V3Filter{Work: &w}); err != nil {
		return fail(fmt.Sprintf("maps to %q, which perfrec does not accept as a brief work ref", w.Brief))
	}
	if w.Repo, err = forge.OriginSlug(root); err != nil {
		return w, kit.Unverifiable("cannot read the origin repository of "+root, err)
	}
	return w, nil
}

// join gives each run the verifier records that name the brief and ended inside its window, each record once.
// rest is those no window holds.
func join(runs []outcome.Run, h history, work perfrec.WorkRef) (attempts []attempt, rest []record, err error) {
	kept, _, err := perfrec.SelectV3(h.records, perfrec.ProfileWorkflow, verifiers)
	if err != nil {
		return nil, nil, asRefusal(err)
	}
	rest = keep(kept, func(r record) bool {
		_, err := time.Parse(time.RFC3339, r.TS)
		return err == nil && slices.ContainsFunc(r.V3.Attribution.Work, func(w perfrec.WorkRef) bool {
			return w.Kind == "brief" && w.Repo == work.Repo && w.Brief == work.Brief
		})
	})
	oldest := perfrec.OldestDay(time.Now(), h.days)
	shown, _ := json.Marshal(work)
	for i, run := range runs {
		a := attempt{Run: run, label: fmt.Sprintf("run %d", i+1)}
		if run.Attempt > 0 {
			a.label += fmt.Sprintf(" (attempt %d)", run.Attempt)
		}
		var mine, others []record
		agents := map[string]bool{}
		for _, r := range rest {
			at, _ := time.Parse(time.RFC3339, r.TS)
			if !run.HasWindow || at.Before(run.Started) || at.After(run.Finished) {
				others = append(others, r)
				continue
			}
			mine = append(mine, r)
			agents[r.V3.Attribution.AgentID] = true
		}
		rest, a.rows = others, len(mine)
		switch {
		case !run.HasWindow:
			a.state = unchecked("no window: the record carries no started/finished for this run")
		case run.Started.Before(oldest):
			a.state = unchecked("pruned: the window starts before the oldest perf day read (%s, --days %d; the history keeps %d UTC days)",
				oldest.Format(time.DateOnly), h.days, perfrec.RetentionDays)
		case len(h.records) == 0:
			a.state = unchecked("no perf rows: %s", h.whyEmpty())
		case len(mine) == 0:
			a.state = unchecked("no perf rows: no workflow perf row with role verify and work %s in the window "+
				"(the verifier dispatch records it only when given --perf-work)", shown)
		case len(agents) > 1:
			a.state = state{"ambiguous", fmt.Sprintf("%d distinct agentIds in one window; excluded from both sums, never split", len(agents))}
		default:
			if a.cost, err = costOf(mine); err != nil {
				return nil, nil, err
			}
		}
		attempts = append(attempts, a)
	}
	return attempts, rest, nil
}

type attemptJSON struct {
	Run         int    `json:"run"`
	Source      string `json:"source"`
	Attempt     int    `json:"attempt,omitempty"`
	Disposition string `json:"disposition"`
	Reason      string `json:"reason,omitempty"`
	Started     string `json:"started,omitempty"`
	Finished    string `json:"finished,omitempty"`
	State       string `json:"state"`
	StateReason string `json:"stateReason,omitempty"`
	Rows        any    `json:"rows"`
	costJSON
}

type briefJSON struct {
	briefRuns
	Days           int             `json:"days"`
	WorkRef        perfrec.WorkRef `json:"workRef"`
	Attempts       []attemptJSON   `json:"attempts"`
	Total          sideJSON        `json:"total"`
	Waste          sideJSON        `json:"uncreditedPlusDiscarded"`
	Share          any             `json:"share"`
	Unassigned     map[string]any  `json:"unassigned"`
	VerifierTokens state           `json:"verifierTokens"`
	NotCounted     string          `json:"notCounted"`
	Invalid        []invalidRecord `json:"invalid"`
}

func oneBrief(b briefRuns, root string, days int, invalid []invalidRecord, asJSON bool) error {
	if b.Runs == 0 && len(invalid) == 0 {
		return kit.Unverifiable(fmt.Sprintf("the verify-outcome register under %s has no record for %s", root, b.Brief), nil)
	}
	work, err := workOf(root, b.Brief)
	if err != nil {
		return err
	}
	h, err := readHistory(days)
	if err != nil {
		return err
	}
	attempts, rest, err := join(b.runs, h, work)
	if err != nil {
		return err
	}
	var total, waste side
	for _, a := range attempts {
		total.add(a)
		if a.Disposition == outcome.Uncredited || a.Disposition == outcome.Discarded {
			waste.add(a)
		}
	}
	share, shareState := "", state{}
	switch {
	case total.measured == 0:
		shareState = unchecked("no measured total")
	case !waste.state().ok():
		shareState = unchecked("the uncredited-plus-discarded part has no measured run")
	case total.cost.wallMs == 0:
		shareState = unchecked("the measured total is 0 ms")
	default:
		share = fmt.Sprintf("%.1f%%", 100*float64(waste.cost.wallMs)/float64(total.cost.wallMs))
	}
	var restState state
	if len(h.records) == 0 {
		restState = unchecked("no perf rows: %s", h.whyEmpty())
	}
	restCost, err := costOf(rest)
	if err != nil {
		return err
	}
	tokens := unchecked(noTokens)
	if asJSON {
		out := briefJSON{briefRuns: b, Days: days, WorkRef: work, Attempts: []attemptJSON{}, Total: total.json(), Waste: waste.json(),
			Share:          shareState.or(share),
			Unassigned:     map[string]any{"rows": restState.or(len(rest)), "sumOwnProcessWallMs": restState.or(restCost.wallMs)},
			VerifierTokens: tokens, NotCounted: notCounted, Invalid: invalid}
		for i, a := range attempts {
			j := attemptJSON{Run: i + 1, Source: a.Source, Attempt: a.Attempt, Disposition: a.Disposition, Reason: a.Reason,
				State: cmp.Or(a.state.State, measured), StateReason: a.state.Reason, Rows: a.state.or(a.rows), costJSON: a.cost.json(a.state)}
			if a.HasWindow {
				j.Started, j.Finished = a.Started.Format(time.RFC3339), a.Finished.Format(time.RFC3339)
			}
			out.Attempts = append(out.Attempts, j)
		}
		return printJSON(out)
	}
	b.print()
	if len(b.ByReason) > 0 {
		var parts []string
		for _, k := range kit.SortedKeys(b.ByReason) {
			parts = append(parts, fmt.Sprintf("%s %d", k, b.ByReason[k]))
		}
		fmt.Println("reasons: " + strings.Join(parts, ", "))
	}
	shown, _ := json.Marshal(work)
	fmt.Printf("cost — workflow perf rows, role verify, work %s, last %d UTC day(s):\n", shown, days)
	for _, a := range attempts {
		what, window, spent := a.Disposition, "no window", a.state.String()
		if a.Reason != "" {
			what += " " + a.Reason
		}
		if a.HasWindow {
			window = a.Started.Format(time.RFC3339) + " to " + a.Finished.Format(time.RFC3339)
		}
		if a.state.ok() {
			spent = fmt.Sprintf("%s; %d row(s)", a.cost, a.rows)
		}
		fmt.Printf("  %s %s [%s]: %s\n", a.label, what, window, spent)
	}
	fmt.Println("total: " + total.String())
	fmt.Println("uncredited+discarded: " + waste.String())
	if shareState.ok() {
		fmt.Printf("share: %s of the measured total own-process wall\n", share)
	} else {
		fmt.Printf("share: %s\n", shareState)
	}
	if restState.ok() {
		fmt.Printf("unassigned: %d row(s), own-process wall %d ms — rows for this brief outside every attempt window, in neither sum\n",
			len(rest), restCost.wallMs)
	} else {
		fmt.Printf("unassigned: %s\n", restState)
	}
	fmt.Printf("verifier tokens: %s\n", tokens)
	printEnd(invalid)
	return nil
}
