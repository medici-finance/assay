// Package cellcache owns opt-in, per-cell Go cache storage. It never adopts an
// existing unmarked cache or clears a root while a managed consumer is active.
package cellcache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const EnvPolicy = "ASSAY_GO_CACHE_POLICY"
const schema = "cell-go-cache-v1"

type Policy struct {
	Root   string `json:"root"`
	Domain string `json:"domain"`
	Budget int64  `json:"budget_bytes"`
	Floor  uint64 `json:"minimum_free_bytes"`
	// BuildMaxAge is the age, in seconds, past which a compiler-cache entry
	// may be trimmed even while consumers hold records (see trimBuild). Zero
	// is a policy serialized before the field existed: it means the default,
	// and omitempty keeps such a policy's serialization byte-identical, so a
	// consumer launched by an older cellctl still matches its own policy.
	BuildMaxAge int64 `json:"build_max_age_seconds,omitempty"`
	// LowWaterPercent is where a trim stops, as a percentage of
	// Budget: once a trim starts it takes compiler-cache entries oldest first
	// until the logical size is at or under this mark, so the next admission
	// lands well under the high-water mark instead of just below it. Zero
	// means DefaultLowWaterPercent; omitempty keeps a policy that never set it
	// serialized byte-identically to one written before the field existed.
	LowWaterPercent int64 `json:"low_water_percent,omitempty"`
	// TrimMinAge is the age, in seconds, under which no compiler-cache entry
	// is ever trimmed, however far over the low-water mark the cache is. Zero
	// means DefaultTrimMinAge, with the same omitempty reasoning.
	TrimMinAge int64 `json:"trim_min_age_seconds,omitempty"`
	// GoFlags is the GOFLAGS every consumer of this cache builds with. Resolve
	// sets it to TrimpathFlag unless the cell opts out (CELL_GO_TRIMPATH=off):
	// without -trimpath, cmd/go keys every non-GOROOT package's cache entry on
	// its absolute directory, so the same code built in each new dispatch
	// worktree is compiled and stored again under a new key, and a shared cache
	// grows by one full compile set per worktree. Empty is a policy serialized
	// before the field existed: omitempty keeps it byte-identical and Env then
	// exports no GOFLAGS, so a consumer launched by an older cellctl still
	// matches its own policy.
	GoFlags string `json:"goflags,omitempty"`
	// MeasurementMaxAge, in seconds, is a freshness bound a launch owner may
	// ask for: bounded launch preparation and enrollment refuse a recorded
	// measurement older than it (reclaimable, one clean clears it). Zero, the
	// default, asks for none: a measurement whose only defect is age admits
	// and is reported stale with its age. omitempty keeps a policy that never
	// set it serialized byte-identically to one written before it existed.
	MeasurementMaxAge int64 `json:"measurement_max_age_seconds,omitempty"`
	// GoTmp exports GOTMPDIR=<root>/tmp, so the work directories cmd/go
	// creates for every build ("go-build*") land under the managed root, where
	// maintenance removes the ones a killed build left behind (sweepTmp).
	// Resolve sets it. False is a policy serialized before the field existed:
	// omitempty keeps it byte-identical and Env then exports no GOTMPDIR, so a
	// consumer launched by an older cellctl still matches its own policy.
	GoTmp bool `json:"gotmpdir,omitempty"`
}

// MeasurementBound is the freshness bound the policy asks bounded launch
// admission for, or zero for none.
func (p Policy) MeasurementBound() time.Duration {
	return time.Duration(p.MeasurementMaxAge) * time.Second
}

// TrimpathFlag is the flag a managed cache's consumers build with by default.
const TrimpathFlag = "-trimpath"

// HighWaterPercent is the share of Budget above which the cache is trimmed
// even without pressure. It is the margin Admit's lock-free test requires
// (an estimate at or under Budget/4*3), so a trimmed cache admits without
// the lock.
const HighWaterPercent = 75

// DefaultLowWaterPercent is the compiled low-water mark: a trim takes the
// cache down to 60% of its budget, a band of 15 points under the high-water
// mark so the next few builds do not immediately re-trigger it.
const DefaultLowWaterPercent = 60

// DefaultTrimMinAge is the compiled trim safety floor, and MinTrimMinAge the
// least a policy may set. cmd/go refreshes an entry's mtime when it looks up
// one stamped more than an hour ago, so an entry a running build looked up is
// at most about an hour old at lookup. A floor of at least 2h therefore keeps
// such an entry for at least an hour after that lookup; it does not protect a
// build step that opens the entry's path later than that (the residual
// docs/cellctl-go-cache.md names). The minimum matches MinBuildMaxAge, so no
// policy lets the trim come closer to the use stamp than the age trim could.
const (
	DefaultTrimMinAge = 2 * time.Hour
	MinTrimMinAge     = 2 * time.Hour
)

// DefaultBuildMaxAge is the compiled build-cache trim age.
const DefaultBuildMaxAge = 24 * time.Hour

// MinBuildMaxAge keeps every trim cutoff above the Go toolchain's own use
// stamp: cmd/go refreshes an entry's mtime when it reads one whose mtime is
// more than an hour old, so an entry a running build has used is never older
// than about an hour. Two hours leaves that refresh a full hour of margin.
const MinBuildMaxAge = 2 * time.Hour

// BuildAge is the effective trim age: the recorded one, or the default for a
// policy recorded before the field existed.
func (p Policy) BuildAge() time.Duration {
	if p.BuildMaxAge == 0 {
		return DefaultBuildMaxAge
	}
	return time.Duration(p.BuildMaxAge) * time.Second
}

// HighWater is the logical size above which a check trims without pressure:
// exactly the estimate Admit's lock-free test refuses above.
func (p Policy) HighWater() int64 { return p.Budget / 4 * 3 }

// LowWater is the logical size a trim aims for: the recorded percentage of
// Budget, or the default for a policy that never set one.
func (p Policy) LowWater() int64 {
	pct := p.LowWaterPercent
	if pct == 0 {
		pct = DefaultLowWaterPercent
	}
	return p.Budget / 100 * pct
}

// MinAge is the effective trim safety floor: the recorded one, or the default.
func (p Policy) MinAge() time.Duration {
	if p.TrimMinAge == 0 {
		return DefaultTrimMinAge
	}
	return time.Duration(p.TrimMinAge) * time.Second
}

// Resolve uses cell.env's existing resolver, before HOME changes. Ambient Go
// variables are deliberately not overrides. An override must name a new private
// root or a root already marked for this exact canonical cell directory.
func Resolve(cell string, get func(string) string) (*Policy, error) {
	mode := get("CELL_GO_CACHE")
	if mode == "" || mode == "off" {
		return nil, nil
	}
	if mode != "on" {
		return nil, fmt.Errorf("CELL_GO_CACHE must be on or off")
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil, fmt.Errorf("managed Go cache requires macOS or Linux; this platform is unsupported")
	}
	canonical, err := filepath.EvalSymlinks(cell)
	if err != nil {
		return nil, err
	}
	canonical, err = filepath.Abs(canonical)
	if err != nil {
		return nil, err
	}
	p := &Policy{Root: filepath.Join(canonical, "go-cache"), Domain: DomainFor(canonical), Budget: 8 << 30, Floor: 10 << 30}
	if v := get("CELL_GO_CACHE_ROOT"); v != "" {
		p.Root = v
	}
	if v := get("CELL_GO_CACHE_BYTES"); v != "" {
		p.Budget, err = strconv.ParseInt(v, 10, 64)
		if err != nil || p.Budget <= 0 {
			return nil, fmt.Errorf("CELL_GO_CACHE_BYTES must be a positive byte count")
		}
	}
	if v := get("CELL_GO_CACHE_MIN_FREE"); v != "" {
		p.Floor, err = strconv.ParseUint(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("CELL_GO_CACHE_MIN_FREE must be a nonnegative byte count")
		}
	}
	p.BuildMaxAge = int64(DefaultBuildMaxAge / time.Second)
	if v := get("CELL_GO_CACHE_BUILD_MAX_AGE"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < MinBuildMaxAge || d%time.Second != 0 {
			return nil, fmt.Errorf("CELL_GO_CACHE_BUILD_MAX_AGE must be a whole-second duration of at least %s", MinBuildMaxAge)
		}
		p.BuildMaxAge = int64(d / time.Second)
	}
	// The low-water mark and the trim floor are written only when overridden:
	// left at zero they mean the compiled defaults, so a default policy
	// serializes exactly as it did before either field existed.
	if v := get("CELL_GO_CACHE_LOW_WATER_PERCENT"); v != "" {
		p.LowWaterPercent, err = strconv.ParseInt(v, 10, 64)
		if err != nil || p.LowWaterPercent <= 0 || p.LowWaterPercent >= HighWaterPercent {
			return nil, fmt.Errorf("CELL_GO_CACHE_LOW_WATER_PERCENT must be a whole percentage above 0 and below %d", HighWaterPercent)
		}
	}
	if v := get("CELL_GO_CACHE_TRIM_MIN_AGE"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < MinTrimMinAge || d%time.Second != 0 {
			return nil, fmt.Errorf("CELL_GO_CACHE_TRIM_MIN_AGE must be a whole-second duration of at least %s", MinTrimMinAge)
		}
		p.TrimMinAge = int64(d / time.Second)
	}
	p.GoTmp = true
	switch get("CELL_GO_TRIMPATH") {
	case "", "on":
		p.GoFlags = TrimpathFlag
	case "off":
	default:
		return nil, fmt.Errorf("CELL_GO_TRIMPATH must be on or off")
	}
	return p, p.Validate()
}

func (p Policy) Validate() error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return fmt.Errorf("managed Go cache requires macOS or Linux")
	}
	if !filepath.IsAbs(p.Root) || filepath.Clean(p.Root) != p.Root || filepath.Dir(p.Root) == p.Root {
		return fmt.Errorf("cache root must be a clean absolute directory")
	}
	b, err := hex.DecodeString(p.Domain)
	if err != nil || len(b) != sha256.Size || p.Budget <= 0 {
		return fmt.Errorf("invalid cache domain or budget")
	}
	// Zero is the pre-field default; anything else must clear Go's use stamp.
	// The upper bound keeps the seconds-to-Duration conversion from overflowing.
	if p.BuildMaxAge != 0 && (p.BuildMaxAge < int64(MinBuildMaxAge/time.Second) || p.BuildMaxAge > int64(math.MaxInt64/int64(time.Second))) {
		return fmt.Errorf("build cache trim age must be at least %s", MinBuildMaxAge)
	}
	// The low-water mark must sit under the high-water mark, or a trim would
	// stop above the size that started it and Admit would never clear.
	if p.LowWaterPercent != 0 && (p.LowWaterPercent < 0 || p.LowWaterPercent >= HighWaterPercent) {
		return fmt.Errorf("cache low-water mark must be above 0%% and below %d%% of the budget", HighWaterPercent)
	}
	// The floor must clear Go's hourly use stamp by at least an hour, or a
	// trim could take an entry a running build looked up moments earlier.
	if p.TrimMinAge != 0 && (p.TrimMinAge < int64(MinTrimMinAge/time.Second) || p.TrimMinAge > int64(math.MaxInt64/int64(time.Second))) {
		return fmt.Errorf("cache trim safety floor must be at least %s", MinTrimMinAge)
	}
	if p.MeasurementMaxAge < 0 || p.MeasurementMaxAge > int64(math.MaxInt64/int64(time.Second)) {
		return fmt.Errorf("cache measurement freshness bound must be a nonnegative number of seconds")
	}
	return validatePath(p.Root)
}
func (p Policy) Env() []string {
	b, _ := json.Marshal(p)
	env := []string{EnvPolicy + "=" + string(b), "GOCACHE=" + filepath.Join(p.Root, "build"), "GOMODCACHE=" + filepath.Join(p.Root, "mod"), "GOPATH=" + filepath.Join(p.Root, "gopath")}
	if p.GoTmp {
		env = append(env, "GOTMPDIR="+filepath.Join(p.Root, tmpDir))
	}
	if p.GoFlags != "" {
		env = append(env, "GOFLAGS="+p.GoFlags)
	}
	return env
}

// WithAmbientGoFlags returns p with the launching environment's own GOFLAGS
// kept ahead of the policy's flags, so an operator's GOFLAGS is extended, never
// silently replaced. A flag the ambient value already sets, with any value, is
// not added: an explicit -trimpath=false stays the operator's choice, since
// cmd/go lets the later of two settings win. A policy with no GoFlags (opted
// out) is returned unchanged: it exports no GOFLAGS, and the ambient value
// passes through untouched.
func (p Policy) WithAmbientGoFlags(ambient string) Policy {
	if p.GoFlags == "" || strings.TrimSpace(ambient) == "" {
		return p
	}
	fields := strings.Fields(ambient)
	set := map[string]bool{}
	for _, f := range fields {
		set[goFlagName(f)] = true
	}
	for _, f := range strings.Fields(p.GoFlags) {
		if !set[goFlagName(f)] {
			fields = append(fields, f)
		}
	}
	p.GoFlags = strings.Join(fields, " ")
	return p
}

// goFlagName is a GOFLAGS field's flag name: "-trimpath=false" and
// "--trimpath" both name "trimpath".
func goFlagName(f string) string {
	name, _, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
	return name
}
func FromEnv(env []string) (*Policy, error) {
	value := ""
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if ok && k == EnvPolicy {
			value = v
		}
	}
	if value == "" {
		return nil, nil
	}
	var p Policy
	if err := json.Unmarshal([]byte(value), &p); err != nil {
		return nil, fmt.Errorf("invalid managed cache policy: %w", err)
	}
	return &p, p.Validate()
}

// MinFree is the free-space floor in force: override (the value of DESK_MIN_FREE_BYTES)
// when it is set, else the policy's Floor, else none (0).
func MinFree(p *Policy, override string, set bool) (uint64, error) {
	if set {
		floor, err := strconv.ParseUint(override, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("DESK_MIN_FREE_BYTES must be a nonnegative byte count: %w", err)
		}
		return floor, nil
	}
	if p == nil {
		return 0, nil
	}
	return p.Floor, nil
}

// DiskFree is the space an unprivileged writer has left on the volume holding path.
func DiskFree(path string) (uint64, error) { return diskFree(path) }

// Deferred is a retryable storage hold, never an empty queue. No claim or work
// is created by Check. Retry the same dispatch after space returns; the existing
// dispatch claim remains the duplicate-dispatch authority.
type Deferred struct{ Report Report }

func (d *Deferred) Error() string {
	// A reason that carries a headroom remedy, or the command to run, already
	// says what can work; the generic advice after it would contradict it.
	advice := "; free space or wait for consumers"
	if s := d.Report.LaunchShortfall; strings.Contains(d.Report.Reason, cleanCommand) || s != nil && strings.Contains(d.Report.Reason, s.Remedy) {
		advice = ""
	}
	return fmt.Sprintf("storage-deferred: %s; inspect cellctl cache <cell> status%s, then retry the same item (nothing claimed)", d.Report.Reason, advice)
}

// AfterClean rewords a refusal that came although the launch had just run the
// clean itself: the remedy no longer starts with running it.
func (d *Deferred) AfterClean() {
	const again = cleanFirst + "; if it still refuses, "
	const now = "the clean this launch just ran was not enough: "
	d.Report.Reason = strings.Replace(d.Report.Reason, again, now, 1)
	if s := d.Report.LaunchShortfall; s != nil {
		reworded := *s
		reworded.Remedy = strings.Replace(s.Remedy, again, now, 1)
		d.Report.LaunchShortfall = &reworded
	}
}
