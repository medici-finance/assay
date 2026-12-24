package perfrec

import (
	"regexp"
	"runtime/debug"
	"slices"
	"sync"
	"syscall"
	"time"
)

// Mark is the start of a measured interval.
type Mark struct {
	boundary string
	at       time.Time
	cpuMs    int64
	cpu      string
}

func (m Mark) At() time.Time { return m.at }

func cpuMillis() (int64, bool) {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return 0, false
	}
	ms := func(t syscall.Timeval) int64 { return int64(t.Sec)*1000 + int64(t.Usec)/1000 }
	return ms(ru.Utime) + ms(ru.Stime), true
}

func mark(boundary string) Mark {
	m := Mark{boundary: boundary, at: time.Now(), cpu: CPUFailed}
	if ms, ok := cpuMillis(); ok {
		m.cpuMs, m.cpu = ms, CPUMeasured
	}
	return m
}

// CallerMark starts an interval here rather than at process start.
func CallerMark() Mark { return mark(BoundaryCaller) }

var entry = func() Mark {
	if !Enabled() {
		return Mark{boundary: BoundaryProcess, at: time.Now(), cpu: CPUMissing}
	}
	return mark(BoundaryProcess)
}()

// ProcessEntry is the mark taken when this process initialised.
func ProcessEntry() Mark { return entry }

// Session measures one invocation. A nil *Session does nothing, so callers need no telemetry checks.
type Session struct {
	start  Mark
	phases []PhaseStat // the roster in order, then "other"; Ms holds nanoseconds until Finish

	mu         sync.Mutex
	v3         *V3Data
	contextSet bool
	open       int
	overlap    bool
	counts     map[Counter]int64
}

func Begin(start Mark, phaseRoster []string) *Session {
	s := &Session{start: start, counts: map[Counter]int64{}}
	for _, name := range phaseRoster {
		if len(s.phases) < MaxPhases && Label(name) == name && name != Other && s.phaseIndex(name) < 0 {
			s.phases = append(s.phases, PhaseStat{Name: name})
		}
	}
	s.phases = append(s.phases, PhaseStat{Name: Other})
	return s
}

func BeginSelected(start Mark, roster []string, c Context) *Session {
	s := Begin(start, roster)
	s.SelectContext(c)
	return s
}

func (s *Session) phaseIndex(name string) int {
	return slices.IndexFunc(s.phases, func(p PhaseStat) bool { return p.Name == name })
}

// Phase starts one timed phase; an unlisted name counts as "other".
func (s *Session) Phase(name string) (stop func()) {
	if s == nil {
		return func() {}
	}
	i := s.phaseIndex(name)
	if i < 0 {
		i = len(s.phases) - 1
	}
	began := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.overlap = s.overlap || s.open > 0
	s.open++
	return sync.OnceFunc(func() {
		d := max(time.Since(began), 0)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.open--
		s.phases[i].N++
		s.phases[i].Ms += int64(d)
	})
}

// Add counts n more of c. Adding 0 records that c was observed.
func (s *Session) Add(c Counter, n int64) {
	if s == nil || n < 0 || !slices.Contains(Counters, c) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[c] += n
}

// SelectContext attaches the attribution, once. The record becomes perf-v3 when one was selected.
func (s *Session) SelectContext(c Context) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.contextSet {
		return false
	}
	s.contextSet = true
	if c.profile != "" {
		s.v3 = &V3Data{Profile: c.profile, Attribution: c.Data(), Kind: ObservationProcess,
			Requests: []RequestStats{}, RequestCoverage: CoverageMissing}
	}
	return true
}

// ObserveRequests declares that every request this process makes is being observed.
func (s *Session) ObserveRequests() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.v3 != nil && s.v3.RequestDrops == 0 {
		s.v3.RequestCoverage = CoverageMeasured
	}
}

func (s *Session) ObserveRequest(r RequestObservation) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.v3 == nil {
		return false
	}
	one := r.stats()
	i := slices.IndexFunc(s.v3.Requests, func(a RequestStats) bool { return a.key() == one.key() })
	if !validRequest(r) || i < 0 && len(s.v3.Requests) == maxRequestGroups {
		s.v3.RequestDrops++
		s.v3.RequestCoverage = CoverageFailed
		return false
	}
	if i < 0 {
		s.v3.Requests = append(s.v3.Requests, one)
	} else {
		s.v3.Requests[i].merge(one, new(sums))
	}
	return true
}

// Finish closes the interval and builds the record.
func (s *Session) Finish(tool, verb, role string, exit int, sha string) Record {
	if s == nil {
		return Record{}
	}
	now := time.Now()
	r := Record{Schema: SchemaV2, TS: stamp(now), Tool: Label(tool), Verb: Label(verb), Role: Label(role),
		Boundary: s.start.boundary, WallMs: max(now.Sub(s.start.at), 0).Milliseconds(), CPU: s.start.cpu, Exit: exit,
		Result: ResultForExit(exit), SourceSHA: SourceSHA(sha), Phases: []PhaseStat{}, Counters: s.counts,
		Unavailable: []Counter{}}
	if role == "" {
		r.Role = RoleNone
	}
	if r.CPU == CPUMeasured {
		if ms, ok := cpuMillis(); ok && ms >= s.start.cpuMs {
			ms -= s.start.cpuMs
			r.CPUMs = &ms
		} else {
			r.CPU = CPUFailed
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.phases {
		if p.N > 0 {
			p.Ms = time.Duration(p.Ms).Milliseconds()
			r.Phases = append(r.Phases, p)
		}
	}
	r.PhaseOverlap = s.overlap
	for _, c := range Counters {
		if _, ok := s.counts[c]; !ok {
			r.Unavailable = append(r.Unavailable, c)
		}
	}
	if s.v3 != nil {
		r.Schema, r.V3, r.Role = SchemaV3, s.v3, s.v3.Attribution.Role
		if r.Role == "" {
			r.Role = RoleNone
		}
	}
	return r
}

var vcsRevision = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func vcsSetting(key string) string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == key {
				return s.Value
			}
		}
	}
	return ""
}

// Revision is the link-time commit, or the first 12 digits of the one the Go toolchain recorded.
func Revision(stamp string) string {
	if rev := vcsSetting("vcs.revision"); stamp == "" && vcsRevision.MatchString(rev) {
		return rev[:12]
	}
	return stamp
}

// BuildTime is the link-time build time, or the time of the commit the Go toolchain recorded.
func BuildTime(stamp string) string {
	if t, err := time.Parse(time.RFC3339, vcsSetting("vcs.time")); stamp == "" && err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return stamp
}
