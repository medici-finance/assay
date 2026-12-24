package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/board"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// With ASSAY_TELEMETRY=1 a run leaves one record of how long its parts took. Without a performance context the record has
// the stages of the board run; with one it has the parts below instead.

var (
	perfVerbs = strings.Fields(`version init verifyrun verifyclosure evidenceverdict verifyflip mergecheck shardcheck phantoms
		enforcement-status backfill reconcile outcomes regen conform patterns instance runtime-resource migrate brief newbrief
		lint verify-gate-close context`)
	perfModes = strings.Fields(`check lint lint-audit instrument-audit record write-and-record verify-issues decision-issues
		owed-issues drive-issues watchdog drive-snapshot signoff-digest scan-issues transcribe-scan transcribe-verdict
		transcribe-scan-delta close-verify auto-flip-model register-links alarms verif-backlog autonomy ladder issues
		self-improvement cynefin dora dora-timing dora-json trend roadmap consumers corroborate bottleneck intake-exits
		intake-debt throughput leadtime flow-efficiency flow first-pass-yield review-rework decision-latency net-flow assayscore
		launch requirements-rollup export-evidence export-audit-pack graph gate-scores next-up eligibility coverage
		cluster-pending-queue gate-telemetry telemetry telemetry-dry-run`)
	perfStages = strings.Fields("parse lint briefs ordering evidence links claims view render write corroborate")
	perfParts  = strings.Fields("discover parse evaluate render write deskread")
)

func perfVerb(args []string) string {
	if len(args) == 0 {
		return "regen"
	}
	if args[0] == "--version" {
		return "version"
	}
	if v := perfrec.Verb(perfVerbs, args); v != perfrec.Other {
		return v
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
			if v := perfrec.Verb(perfModes, []string{name}); v != perfrec.Other {
				return v
			}
		}
	}
	if !strings.HasPrefix(args[0], "-") {
		return perfrec.Other
	}
	return "regen"
}

type part struct {
	name string
	stop func()
}

type measurement struct {
	stages, parts *perfrec.Session
	context       perfrec.Context
	mu            sync.Mutex
	open          []*part // each lies in the one before it, and only the last one's clock runs
}

var perf *measurement

func startPerf() {
	if !perfrec.Enabled() {
		return
	}
	perf = &measurement{stages: perfrec.Begin(perfrec.ProcessEntry(), perfStages)}
	end := func() {}
	board.Stage = func(name string) {
		if end(); name == "" {
			end = func() {}
		} else {
			end = perf.stages.Phase(name)
		}
	}
}

// choosePerf settles the context once the flags are read. Without a profile in it there are only stages.
func choosePerf(l *line) {
	if perf == nil || perf.context.InvocationID() != "" {
		return
	}
	var in perfrec.ContextInput
	if l != nil {
		for name, to := range map[string]*perfrec.Value{"perf-profile": &in.Profile, "perf-session-id": &in.SessionID,
			"perf-agent-id": &in.AgentID, "perf-parent-agent-id": &in.ParentAgentID, "perf-parent-invocation-id": &in.ParentInvocationID,
			"perf-loop-role": &in.DeskRole, "perf-role": &in.Role} {
			if given := l.all(name); len(given) > 0 {
				*to = perfrec.Value{Value: given[len(given)-1], Present: true}
			}
		}
		in.Work = l.all("perf-work")
		in.WorkPresent = len(in.Work) > 0
	}
	perf.context = perfrec.ResolveContext(in)
	board.PerfFlags = perf.childFlags
	if perf.context.Profile() != "" {
		perf.parts = perfrec.BeginSelected(perfrec.ProcessEntry(), perfParts, perf.context)
		board.Span = perf.enter
		perf.enter("evaluate")
	}
}

func (m *measurement) enter(name string) (leave func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := len(m.open); n > 0 {
		if m.open[n-1].name == name {
			return func() {}
		}
		m.open[n-1].stop()
	}
	p := &part{name, m.parts.Phase(name)}
	m.open = append(m.open, p)
	return sync.OnceFunc(func() { m.leave(p) })
}

func (m *measurement) leave(p *part) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.open) - 1; i >= 0; i-- {
		if m.open[i] != p {
			continue
		}
		p.stop()
		last := i == len(m.open)-1
		if m.open = append(m.open[:i], m.open[i+1:]...); last && i > 0 {
			m.open[i-1].stop = m.parts.Phase(m.open[i-1].name)
		}
		return
	}
}

// childFlags pass the context on to a deskread run.
func (m *measurement) childFlags() (flags []string) {
	if m.context.Profile() == "" {
		flags = append(flags, "--perf-profile=off")
	}
	for _, kv := range perfrec.ContextEnv(nil, m.context, true) {
		key, value, _ := strings.Cut(kv, "=")
		name := "--perf-" + strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(key, "ASSAY_PERF_")), "_", "-") + "="
		var work []json.RawMessage
		if name != "--perf-work=" || json.Unmarshal([]byte(value), &work) != nil || len(work) == 0 {
			if name == "--perf-work=" {
				value = ""
			}
			flags = append(flags, name+value)
			continue
		}
		for _, w := range work {
			flags = append(flags, name+string(w))
		}
	}
	return flags
}

// recordPerf writes the record. A run is never failed by it.
func recordPerf(exit int) {
	if perf == nil {
		return
	}
	choosePerf(nil)
	dir, err := perfrec.StateDir()
	if err != nil {
		return
	}
	s, role := perf.stages, perfrec.RoleNone
	if perf.parts != nil {
		s = perf.parts
		if n := len(perf.open); n > 0 {
			perf.open[n-1].stop()
		}
		if r := perf.context.Data().Role; r != "" {
			role = r
		}
	} else {
		s.Add(perfrec.CounterHTTP, board.Requests())
	}
	rec := s.Finish("statusgen", perfVerb(os.Args[1:]), role, exit, perfrec.Revision(""))
	if perf.parts == nil {
		rec = perfrec.WithRelease(rec, statusgenVersion)
	}
	_ = perfrec.Append(dir, rec, time.Now())
}
