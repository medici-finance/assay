// Package perfrec holds the opt-in local performance record: its line formats, the session that measures one
// process, the day-file writer and the reducers that summarise a history.
package perfrec

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	Schema   = "perf-v1" // single steps, and old invocations
	SchemaV2 = "perf-v2" // an invocation measured over an interval
	SchemaV3 = "perf-v3" // v2 plus work attribution and request groups
	SchemaV4 = "perf-v4" // read only: facets as versioned extensions
	SchemaV5 = "perf-v5" // v2 plus the release tag

	EnvVar        = "ASSAY_TELEMETRY"
	RetentionDays = 7
	Other         = "other"
	RoleNone      = "none"
	Unpinned      = "unpinned"
	MaxPhases     = 16

	BoundaryProcess = "process-init"
	BoundaryCaller  = "caller"

	CPUMeasured    = "measured"
	CPUUnsupported = "unsupported"
	CPUFailed      = "failed"
	CPUMissing     = "missing"
)

type Counter string

const (
	CounterSubprocess   Counter = "subprocess"
	CounterSubprocessMs Counter = "subprocessMs"
	CounterHTTP         Counter = "http"
)

// Counters is every counter an interval record accounts for, in the order they are written.
var Counters = []Counter{CounterSubprocess, CounterSubprocessMs, CounterHTTP,
	"cacheLookup", "cacheHit", "cacheMiss", "cacheRefresh", "waitShared", "waitFailed", "waitAbandon"}

type PhaseStat struct {
	Name string `json:"name"`
	N    int64  `json:"n"`
	Ms   int64  `json:"ms"`
}

// Record is one line. Its JSON tags are the v2/v5 line; v1, v3 and v4 are built from it.
type Record struct {
	Schema       string            `json:"schema"`
	TS           string            `json:"ts"`
	Tool         string            `json:"tool"`
	Verb         string            `json:"verb"`
	Role         string            `json:"role"`
	Boundary     string            `json:"boundary"`
	WallMs       int64             `json:"wallMs"`
	CPU          string            `json:"cpu"`
	CPUMs        *int64            `json:"cpuMs,omitempty"`
	Exit         int               `json:"exit"`
	Result       string            `json:"result"`
	Phases       []PhaseStat       `json:"phases"`
	PhaseOverlap bool              `json:"phaseOverlap"`
	Counters     map[Counter]int64 `json:"counters"`
	Unavailable  []Counter         `json:"unavailable"`
	SourceSHA    string            `json:"sourceSHA"`
	Install      string            `json:"install"`
	ReleaseTag   string            `json:"releaseTag,omitempty"`

	ChildProcs, ChildWallMs, ForgeCalls int64   `json:"-"` // v1 only
	V3                                  *V3Data `json:"-"`
	V4                                  *V4Data `json:"-"`
}

type wire Record // Record without its methods

type v1Line struct {
	Schema      string `json:"schema"`
	TS          string `json:"ts"`
	Tool        string `json:"tool"`
	Verb        string `json:"verb"`
	Role        string `json:"role"`
	WallMs      int64  `json:"wallMs"`
	CPUMs       *int64 `json:"cpuMs,omitempty"`
	Exit        int    `json:"exit"`
	Result      string `json:"result"`
	ChildProcs  int64  `json:"childProcs"`
	ChildWallMs int64  `json:"childWallMs"`
	ForgeCalls  int64  `json:"forgeCalls"`
	SourceSHA   string `json:"sourceSHA"`
	Install     string `json:"install"`
}

// ErrInvalid is every rejected record: a line that breaks its format is counted, never explained.
var ErrInvalid = errors.New("perfrec: invalid record")

var (
	ShaPattern       = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	InstallIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	ReleasePattern   = regexp.MustCompile(`^(?:[a-z][a-z0-9-]{0,31}/)?v[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}(?:\+hotfix-[0-9a-f]{12})?$`)
	labelPattern     = regexp.MustCompile(`^-{0,2}[a-z][a-z0-9-]{0,39}(:[a-z][a-z0-9-]{0,39})?$`)
	dayFile          = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.jsonl$`)
)

func in[T comparable](v T, allowed ...T) bool { return slices.Contains(allowed, v) }

func Enabled() bool { return os.Getenv(EnvVar) == "1" }

// StateDir is where every desk tool keeps its state: ~/.config/assay, whatever ASSAY_CONFIG_HOME says.
func StateDir() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".config", "assay"), err
}

func ResultForExit(exit int) string {
	switch exit {
	case 0:
		return "ok"
	case 3:
		return "disabled"
	case 5:
		return "refused"
	}
	return "unverifiable"
}

// Label keeps a short lower-case name and turns anything else into "other", so free text never reaches the file.
func Label(s string) string {
	if len(s) <= 64 && labelPattern.MatchString(s) {
		return s
	}
	return Other
}

// Verb is args[0] when it is on the roster.
func Verb(roster, args []string) string {
	if len(args) > 0 && args[0] != "" && slices.Contains(roster, args[0]) {
		return args[0]
	}
	return Other
}

func SourceSHA(stamp string) string {
	if ShaPattern.MatchString(stamp) {
		return stamp
	}
	return Unpinned
}

func stamp(t time.Time) string { return t.UTC().Truncate(time.Second).Format(time.RFC3339) }

// New is a v1 step record.
func New(tool, verb, role string, wall time.Duration, exit int, sha string, now time.Time) Record {
	return Record{Schema: Schema, TS: stamp(now), Tool: tool, Verb: verb, Role: role, WallMs: wall.Milliseconds(),
		Exit: exit, Result: ResultForExit(exit), SourceSHA: SourceSHA(sha)}
}

// WithRelease upgrades a v2 record to v5 when the build carries a real release tag.
func WithRelease(r Record, tag string) Record {
	if r.Schema == SchemaV2 && ReleasePattern.MatchString(tag) {
		r.Schema, r.ReleaseTag = SchemaV5, tag
	}
	return r
}

func (r Record) MarshalJSON() ([]byte, error) {
	switch r.Schema {
	case Schema:
		return json.Marshal(v1Line{r.Schema, r.TS, r.Tool, r.Verb, r.Role, r.WallMs, r.CPUMs, r.Exit, r.Result,
			r.ChildProcs, r.ChildWallMs, r.ForgeCalls, r.SourceSHA, r.Install})
	case SchemaV2, SchemaV5:
		if !validInterval(r) || (r.Schema == SchemaV5) != ReleasePattern.MatchString(r.ReleaseTag) {
			return nil, ErrInvalid
		}
		return json.Marshal(wire(r))
	case SchemaV3:
		if !validV3(r) || !validInterval(r) {
			return nil, ErrInvalid
		}
		b, _ := json.Marshal(wire(r))
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(b, &fields); err != nil {
			return nil, err
		}
		fields["v3"], _ = json.Marshal(r.V3)
		return json.Marshal(fields)
	}
	return nil, ErrInvalid
}

func strictJSON(b []byte, v any) bool {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}

// Decode reads one line of any schema and rejects one whose fields do not belong to its schema.
func Decode(line []byte) (Record, error) {
	var head struct {
		Schema schemaName `json:"schema"`
	}
	if json.Unmarshal(line, &head) != nil {
		return Record{}, ErrInvalid
	}
	if head.Schema.sawV4 {
		return decodeV4(line)
	}
	switch head.Schema.value {
	case Schema:
		var l v1Line
		if !strictJSON(line, &l) {
			return Record{}, ErrInvalid
		}
		return Record{Schema: l.Schema, TS: l.TS, Tool: l.Tool, Verb: l.Verb, Role: l.Role, WallMs: l.WallMs, CPUMs: l.CPUMs,
			Exit: l.Exit, Result: l.Result, ChildProcs: l.ChildProcs, ChildWallMs: l.ChildWallMs, ForgeCalls: l.ForgeCalls,
			SourceSHA: l.SourceSHA, Install: l.Install}, nil
	case SchemaV2, SchemaV5:
		var w wire
		if !strictJSON(line, &w) || !hasLists(w) || !validInterval(Record(w)) ||
			(w.Schema == SchemaV5) != ReleasePattern.MatchString(w.ReleaseTag) || w.Schema == SchemaV2 && w.ReleaseTag != "" {
			return Record{}, ErrInvalid
		}
		return Record(w), nil
	case SchemaV3:
		var fields map[string]json.RawMessage
		var v V3Data
		if json.Unmarshal(line, &fields) != nil || !strictJSON(fields["v3"], &v) {
			return Record{}, ErrInvalid
		}
		delete(fields, "v3")
		b, _ := json.Marshal(fields)
		var w wire
		if !strictJSON(b, &w) || !hasLists(w) || w.ReleaseTag != "" || !validInterval(Record(w)) {
			return Record{}, ErrInvalid
		}
		w.V3 = &v
		if !validV3(Record(w)) {
			return Record{}, ErrInvalid
		}
		return Record(w), nil
	}
	return Record{}, ErrInvalid
}

func hasLists(w wire) bool { return w.Phases != nil && w.Counters != nil && w.Unavailable != nil }

// schemaName notices a duplicated key: a line that says perf-v4 anywhere is held to the v4 rules.
type schemaName struct {
	value string
	sawV4 bool
}

func (s *schemaName) UnmarshalJSON(b []byte) error {
	err := json.Unmarshal(b, &s.value)
	s.sawV4 = s.sawV4 || s.value == SchemaV4
	return err
}

func validInterval(r Record) bool {
	if !in(r.Boundary, BoundaryProcess, BoundaryCaller) || r.WallMs < 0 || len(r.Phases) > MaxPhases+1 {
		return false
	}
	if r.CPU == CPUMeasured {
		if r.CPUMs == nil || *r.CPUMs < 0 {
			return false
		}
	} else if !in(r.CPU, CPUUnsupported, CPUFailed, CPUMissing) || r.CPUMs != nil {
		return false
	}
	// Every counter is either counted or listed as unavailable, exactly once.
	covered := map[Counter]bool{}
	for c, n := range r.Counters {
		if n < 0 {
			return false
		}
		covered[c] = true
	}
	for _, c := range r.Unavailable {
		if covered[c] {
			return false
		}
		covered[c] = true
	}
	if len(covered) != len(Counters) {
		return false
	}
	for _, c := range Counters {
		if !covered[c] {
			return false
		}
	}
	names := map[string]bool{}
	for _, p := range r.Phases {
		if Label(p.Name) != p.Name || names[p.Name] || p.N < 1 || p.Ms < 0 {
			return false
		}
		names[p.Name] = true
	}
	return true
}

func DayOf(name string) (time.Time, bool) {
	m := dayFile.FindStringSubmatch(name)
	if m == nil {
		return time.Time{}, false
	}
	day, err := time.Parse("2006-01-02", m[1])
	return day, err == nil
}

// OldestDay is the first UTC day kept when a history covers the given number of days including today.
func OldestDay(now time.Time, days int) time.Time {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
}

// Prune removes day files older than the retention window.
func Prune(dir string, now time.Time) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if day, ok := DayOf(e.Name()); ok && e.Type().IsRegular() && day.Before(OldestDay(now, RetentionDays)) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func readInstallID(path string) string {
	b, _ := os.ReadFile(path)
	if id := strings.TrimSpace(string(b)); InstallIDPattern.MatchString(id) {
		return id
	}
	return ""
}

// InstallID reads or creates the random id that groups this machine's records.
func InstallID(dir string) (string, error) {
	p := filepath.Join(dir, "install-id")
	if id := readInstallID(p); id != "" {
		return id, nil
	}
	id, err := NewID()
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		if got := readInstallID(p); got != "" {
			return got, nil
		}
		return id, os.WriteFile(p, []byte(id+"\n"), 0o600)
	}
	if err != nil {
		return "", err
	}
	_, werr := f.WriteString(id + "\n")
	return id, errors.Join(werr, f.Close())
}

var pruned = map[string]bool{}

// Append adds one line to today's file under stateDir/perf. Recording is best effort, so callers drop the error.
func Append(stateDir string, rec Record, now time.Time) error {
	dir := filepath.Join(stateDir, "perf")
	today := now.UTC().Format("2006-01-02") + ".jsonl"
	if rec.Schema == SchemaV3 {
		if !Enabled() || !validV3(rec) {
			return ErrInvalid
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if rec.Schema == SchemaV3 { // carries attribution: insist on private plain files
		if err := private(dir, true); err != nil {
			return err
		}
		for _, name := range []string{"install-id", today} {
			if err := private(filepath.Join(dir, name), false); err != nil {
				return err
			}
		}
	}
	if !pruned[dir] {
		pruned[dir] = true
		Prune(dir, now)
	}
	id, err := InstallID(dir)
	if err != nil {
		return err
	}
	rec.Install = id
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, today), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(line, '\n'))
	return errors.Join(werr, f.Close())
}

func private(path string, dir bool) error {
	info, err := os.Lstat(path)
	if !dir && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if dir {
		if !info.IsDir() {
			return ErrInvalid
		}
		return os.Chmod(path, 0o700)
	}
	if !info.Mode().IsRegular() {
		return ErrInvalid
	}
	return os.Chmod(path, 0o600)
}
