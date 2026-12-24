package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// readers are the two tools the flow model is read from.
type readers struct{ statusgen, deskboard string }

func findReaders() (r readers, err error) {
	if r.statusgen, err = findReader("ASSAY_STATUSGEN", "statusgen"); err == nil {
		r.deskboard, err = findReader("ASSAY_DESKBOARD", "deskboard")
	}
	return r, err
}

// findReader resolves a tool. The override may choose another build of it, never another program.
func findReader(env, want string) (string, error) {
	bin := cmp.Or(strings.TrimSpace(os.Getenv(env)), want)
	if base := toolName(bin); base != want {
		return "", kit.Refused(env + "=" + bin + " does not name " + want + " (base name " + base +
			"); the override may point at a different " + want + " build, never at a different binary")
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return "", kit.Unverifiable(bin+" is not on PATH (set "+env+" to override)", err)
	}
	if toolName(path) != want {
		return "", kit.Refused(env + " resolved to " + path + ", which is not " + want)
	}
	return path, nil
}

// toolName is the last part of a path of any system, without .exe.
func toolName(p string) string {
	p = p[strings.LastIndexAny(p, `/\`)+1:]
	if len(p) > 4 && strings.EqualFold(p[len(p)-4:], ".exe") {
		p = p[:len(p)-4]
	}
	return p
}

type cell struct{ name, path string }

func cellName(path string) string {
	if slug := slugAt(path); slug != "" {
		return slug
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Base(path)
}

var gap = regexp.MustCompile(`\s+`)

// resolveCells takes the roots named, else ./.assay/cells.txt with "name path" or "path" lines, else here.
func resolveCells(roots []string, cwd string) (out []cell, err error) {
	for _, p := range roots {
		out = append(out, cell{cellName(p), p})
	}
	if len(roots) > 0 {
		return out, nil
	}
	lines, found, err := configLines(filepath.Join(cwd, ".assay", "cells.txt"), 0)
	if !found {
		return []cell{{cellName(cwd), "."}}, nil
	}
	for _, l := range lines {
		c := cell{filepath.Base(l), l}
		if f := gap.Split(l, 2); len(f) == 2 {
			c = cell{f[0], strings.TrimSpace(f[1])}
		}
		out = append(out, c)
	}
	return out, err
}

// boardAt is the short commit a cell's board is read at.
func boardAt(path string) string {
	if r, err := git.Open(path); err == nil {
		if id, err := r.Resolve("HEAD"); err == nil {
			return id[:min(len(id), 7)]
		}
	}
	return "could-not-check"
}

// runReader runs a reader tool as it is, with this process's environment.
func runReader(bin string, args ...string) (stdout, stderr []byte, err error) {
	var o, e bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	return o.Bytes(), e.Bytes(), err
}

func withoutControls(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// diagnostic is the first line a tool wrote on stderr that is not its roster echo.
func diagnostic(stderr []byte) string {
	for l := range strings.SplitSeq(string(stderr), "\n") {
		if !strings.HasPrefix(l, "assay-config") {
			return withoutControls(l)
		}
	}
	return ""
}

// reading is one reader's answer, or why there is none.
type reading[T any] struct {
	val *T
	why string
}

func ask[T any](label, bin string, args ...string) (r reading[T]) {
	stdout, stderr, err := runReader(bin, args...)
	if err != nil {
		r.why = diagnostic(stderr)
		if exit := (*exec.ExitError)(nil); r.why == "" && errors.As(err, &exit) {
			r.why = fmt.Sprintf("exit %d, no diagnostic", exit.ExitCode())
		}
		r.why = cmp.Or(r.why, err.Error())
		say("deskinbox: FLOW READER FAILED %s: %s", label, r.why)
		return r
	}
	raw := bytes.TrimSpace(stdout)
	if !json.Valid(raw) || string(raw) == "null" || string(raw) == "false" {
		say("deskinbox: FLOW READER %s exited 0 but did not emit JSON", label)
		r.why = "reader exited 0 but its output is not JSON"
		return r
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		r.why = "reader output is JSON but not the expected shape: " + withoutControls(err.Error())
		say("deskinbox: FLOW READER %s: %s", label, r.why)
		return r
	}
	r.val = &v
	return r
}

// What the readers print. Fields nothing here shows are still named: a value of the wrong type in one of
// them makes the reading unusable.
type (
	bottleneckStageJSON struct {
		Stage        string `json:"stage"`
		WIP          int    `json:"wip"`
		MedianDwell  string `json:"median_dwell"`
		UnknownDwell int    `json:"unknown_dwell"`
	}
	bottleneckJSON struct {
		Constraint string                `json:"constraint"`
		Stages     []bottleneckStageJSON `json:"stages"`
	}
	intakeDebtJSON struct {
		State     string `json:"state"`
		Untriaged int    `json:"untriaged"`
	}
	netFlowStreamJSON struct {
		Arrivals    int `json:"arrivals"`
		Completions int `json:"completions"`
	}
	netFlowJSON struct {
		State   string              `json:"state"`
		Streams []netFlowStreamJSON `json:"streams"`
	}
	throughputStageJSON struct {
		Stage       string   `json:"stage"`
		Depth       *int     `json:"depth"`
		Slots       int      `json:"slots"`
		SlotsSource string   `json:"slotsSource"`
		Ratio       *float64 `json:"ratio"`
		MaxSlots    int      `json:"maxSlots"`
		BoundBy     string   `json:"boundBy"`
		Blind       string   `json:"blind"`
		DepthNote   string   `json:"depthNote"`
	}
	throughputJSON struct {
		Bottleneck  string                `json:"bottleneck"`
		StagesRead  int                   `json:"stagesRead"`
		StagesTotal int                   `json:"stagesTotal"`
		Advice      string                `json:"advice"`
		Stages      []throughputStageJSON `json:"stages"`
	}
)

// stageDefs are the stages of the pipeline. pool is the name deskboard throughput gives the stage's queue;
// a stage without one has no loop that owns it.
var stageDefs = []struct{ name, label, pool string }{
	{"intake", "raw-intake front door", "intake"},
	{"todo", "authored, not started", "dispatch"},
	{"in-progress", "dispatched, being worked", ""},
	{"review", "open PRs, no verdict at head", "review"},
	{"implemented", "merged, awaiting a verifier", "verify"},
	{"verified", "verified, awaiting the flip", ""},
	{"done", "exited the pipeline", ""},
}

// stage is one box of the diagram. A nil count was not read (blind) or does not exist here (na).
type stage struct {
	name, label          string
	count                *int
	partial              bool
	blind, na, source    string
	dwell                string
	queue, slots         *int
	queueBlind, capacity string
	ratio                *float64
	bottleneck           bool
}

type row struct {
	cell, root, sha       string
	fleet                 bool
	constraint, judgedBy  string
	arrivals, completions *int
	flowBlind, capacity   string
	stages                []stage
}

func (r row) title() string {
	if r.fleet {
		return "fleet"
	}
	return r.cell
}

type model struct {
	asOf, since, bottleneck, advice string
	stagesRead, stagesTotal, cells  int
	rows                            []row
	blind                           []string
	failed                          int // readers that gave no answer
}

const (
	tocSource = "statusgen --bottleneck --json (.constraint — WIP x dwell, the ToC locator)"

	interiorNote = "could-not-check: no reader in the tree emits per-stage transition counts for a window. " +
		"`--net-flow` measures arrivals INTO the pipeline and completions OUT of it, not the " +
		"steps between, and a delta inferred from two board reads would be a measurement this " +
		"system does not take."

	flowNote = "This diagram RENDERS AUTHORED STATUS. The board lints consistency between status " +
		"cells, Evidence and PRs; it does not measure whether the work is done. Every count " +
		"here is exactly as good as the status somebody wrote."
)

var flowSources = []string{
	"statusgen --bottleneck --json — per-stage board WIP and median dwell, one call per cell",
	"statusgen --intake-debt --json — the intake front-door depth and its oldest entry",
	"statusgen --net-flow --json — arrivals into and completions out of the pipeline for the window",
	"deskboard throughput --json — per-stage queue depth against resolved pool width, and the bottleneck",
}

// collect asks every reader and draws one row for the fleet, and one for each cell when there are more.
func (r readers) collect(cells []cell, since string) model {
	m := model{asOf: started.UTC().Format(time.RFC3339), since: cmp.Or(since, "the reader's default window"), cells: len(cells),
		stagesTotal: 4}
	failed := func(why string) {
		if why != "" {
			m.failed++
		}
	}
	var rows []row
	for _, c := range cells {
		named := func(flag string) (string, []string) {
			return "statusgen " + flag + " (" + c.name + ")", []string{"--root", c.path, flag, "--json"}
		}
		label, args := named("--bottleneck")
		wip := ask[bottleneckJSON](label, r.statusgen, args...)
		label, args = named("--intake-debt")
		intake := ask[intakeDebtJSON](label, r.statusgen, args...)
		label, args = named("--net-flow")
		if since != "" {
			args = append(args, "--since", since)
		}
		flow := ask[netFlowJSON](label, r.statusgen, args...)
		failed(wip.why)
		failed(intake.why)
		failed(flow.why)
		rows = append(rows, cellRow(c, wip, intake, flow))
	}
	pools := ask[throughputJSON]("deskboard throughput", r.deskboard, "throughput", "--json")
	failed(pools.why)
	m.advice = "COULD-NOT-CHECK: `deskboard throughput` was not read (" + pools.why +
		"), so no stage here carries a queue, a slot count or a ratio, and NO bottleneck is named. Blind is not idle."
	if tp := pools.val; tp != nil {
		m.advice, m.stagesRead, m.stagesTotal = tp.Advice, tp.StagesRead, tp.StagesTotal
		for _, d := range stageDefs {
			if d.pool != "" && d.pool == tp.Bottleneck {
				m.bottleneck = d.name
			}
		}
	}
	fleet := fleetRow(rows, pools, m.bottleneck)
	m.rows = []row{fleet}
	if len(rows) > 1 {
		m.rows = append(m.rows, rows...)
	}
	if pools.val == nil {
		m.blind = append(m.blind, "deskboard throughput: "+pools.why)
	}
	for _, s := range fleet.stages {
		if s.queueBlind != "" {
			m.blind = append(m.blind, "queue depth for `"+s.name+"` — "+s.queueBlind)
		}
	}
	for _, c := range rows {
		if c.flowBlind != "" {
			m.blind = append(m.blind, c.cell+" — "+c.flowBlind)
		}
		for _, s := range c.stages {
			if s.blind != "" {
				m.blind = append(m.blind, s.name+" — "+s.blind)
			}
		}
	}
	slices.Sort(m.blind)
	m.blind = slices.Compact(m.blind)
	return m
}

func cellRow(c cell, wip reading[bottleneckJSON], intake reading[intakeDebtJSON], flow reading[netFlowJSON]) row {
	out := row{cell: c.name, root: c.path, sha: boardAt(c.path), judgedBy: tocSource,
		capacity: "pool width is resolved fleet-wide, so this block carries no slots or ratio — see the fleet row"}
	if wip.val != nil {
		out.constraint = wip.val.Constraint
	}
	switch net := flow.val; {
	case net == nil:
		out.flowBlind = "statusgen --net-flow: " + flow.why
	case net.State != "ok":
		out.flowBlind = "statusgen --net-flow reported state=" + cmp.Or(net.State, "absent")
	default:
		out.arrivals, out.completions = new(int), new(int)
		for _, s := range net.Streams {
			*out.arrivals += s.Arrivals
			*out.completions += s.Completions
		}
	}
	for _, d := range stageDefs {
		s := stage{name: d.name, label: d.label, source: "statusgen --bottleneck --json (.stages[].wip) @ " + out.sha}
		var board *bottleneckStageJSON
		if wip.val != nil {
			if i := slices.IndexFunc(wip.val.Stages, func(b bottleneckStageJSON) bool { return b.Stage == d.name }); i >= 0 {
				board = &wip.val.Stages[i]
				s.dwell = board.MedianDwell
			}
		}
		switch debt := intake.val; {
		case d.name == "review":
			s.na, s.source = "read fleet-wide by `deskboard throughput`, which resolves no per-cell figure", ""
		case d.name != "intake" && board != nil:
			s.count = &board.WIP
		case d.name != "intake":
			s.blind = "statusgen --bottleneck: " + cmp.Or(wip.why, "stage not emitted")
		case debt == nil:
			s.blind = "statusgen --intake-debt: " + intake.why
		case debt.State != "measured":
			s.blind = "statusgen --intake-debt reported state=" + cmp.Or(debt.State, "absent")
		default:
			s.count, s.source = &debt.Untriaged, "statusgen --intake-debt --json (.untriaged) @ "+out.sha
		}
		out.stages = append(out.stages, s)
	}
	return out
}

// add sums figures of which some may be unread.
func add(sum **int, n *int) {
	if n == nil {
		return
	}
	if *sum == nil {
		*sum = new(int)
	}
	**sum += *n
}

func fleetRow(cells []row, pools reading[throughputJSON], bottleneck string) row {
	out := row{cell: "fleet", fleet: true, judgedBy: "per cell only: the ToC constraint is computed per root and is not summable"}
	if len(cells) == 1 {
		out.constraint, out.judgedBy = cells[0].constraint, tocSource
	}
	for _, c := range cells {
		add(&out.arrivals, c.arrivals)
		add(&out.completions, c.completions)
		out.flowBlind = cmp.Or(out.flowBlind, c.flowBlind)
	}
	for i, d := range stageDefs {
		s := stage{name: d.name, label: d.label, source: "statusgen --bottleneck --json (.stages[].wip), summed over cells",
			bottleneck: d.name == bottleneck}
		for _, c := range cells {
			at := c.stages[i]
			add(&s.count, at.count)
			s.partial = s.partial || at.count == nil
			s.blind = cmp.Or(s.blind, at.blind)
			if len(cells) == 1 {
				s.dwell = at.dwell
			}
		}
		var pool *throughputStageJSON
		if pools.val != nil && d.pool != "" {
			if at := slices.IndexFunc(pools.val.Stages, func(p throughputStageJSON) bool { return p.Stage == d.pool }); at >= 0 {
				pool = &pools.val.Stages[at]
			}
		}
		switch {
		case d.pool == "":
			s.capacity = "no loop owns this stage — it has no pool to size"
		case pool == nil:
			s.queueBlind = cmp.Or(pools.why, "deskboard throughput not read")
		default:
			s.queue, s.slots, s.ratio = pool.Depth, &pool.Slots, pool.Ratio
			if pool.Depth == nil {
				s.queueBlind = cmp.Or(pool.Blind, "depth not read")
			}
		}
		switch d.name {
		case "intake":
			s.source = "statusgen --intake-debt --json (.untriaged), summed over cells"
		case "review":
			s.source, s.count, s.partial = "deskboard throughput --json (review depth)", s.queue, false
			s.blind = "deskboard throughput: " + cmp.Or(pools.why, "stage not emitted")
			if pool != nil {
				s.blind = "deskboard throughput: " + s.queueBlind
			}
		}
		if s.count != nil {
			s.blind = ""
		} else {
			s.partial = false
			s.blind = cmp.Or(s.blind, "no reader supplied this stage")
		}
		out.stages = append(out.stages, s)
	}
	return out
}

var dayForm = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

func runFlow(set *cli.Set) error {
	kit.PerfCommand(verbs, "flow")
	v, err := set.Resolve(cli.Inputs{})
	if err != nil {
		return refuse("deskinbox: %v", err)
	}
	since, out := v.String("since"), v.String("html")
	if since != "" && !dayForm.MatchString(since) {
		return refuse("deskinbox: --since must be YYYY-MM-DD (got %q)", since)
	}
	if err := begin("flow"); err != nil {
		return err
	}
	cwd, err := workingDir()
	if err != nil {
		return fail(err)
	}
	cells, err := resolveCells(v.Strings("root"), cwd)
	if err != nil {
		return fail(err)
	}
	if len(cells) == 0 {
		return refuse("deskinbox: no cells to read (no --root, no ./.assay/cells.txt)")
	}
	r, err := findReaders()
	if err != nil {
		return fail(err)
	}
	m := r.collect(cells, since)
	if out == "" {
		fmt.Print(m.text())
	} else {
		lines := append(pageHead("Assay inbox — pipeline flow"), "<body>", "<main>", "<h1>Pipeline flow</h1>")
		if err := writePage(out, append(lines, m.html()...)); err != nil {
			return err
		}
		fmt.Printf("deskinbox: wrote the flow diagram to %s\n", out)
	}
	fmt.Printf("deskinbox: flow across %d cell(s)", m.cells)
	if m.failed == 0 {
		fmt.Println()
		return nil
	}
	fmt.Printf("; %d reader(s) FAILED — THIS FLOW IS INCOMPLETE (see stderr)\n", m.failed)
	return kit.Exit(kit.ExitUnverifiable)
}
