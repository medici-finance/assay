package deskkit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/perfrec"
)

const (
	disabledEnv = "DESK_TOOLS_DISABLED"
	loopEnv     = "DESK_LOOP"
	// runStopPrefix is the state-dir file-name prefix for a PER-RUN stop
	// (STOP.run.<key>). It sits under the "STOP." family in the directory but is a
	// DIFFERENT concept from a per-loop STOP.<loop> flag: it halts exactly one dispatched
	// run, keyed on that run's claim key, and is resolved from the worktree's own git
	// config (never from DESK_LOOP). ActiveStopFlags() excludes this prefix so a per-run
	// stop is never mis-reported as an inert per-loop flag.
	runStopPrefix = "STOP.run."
)

// runKeyResolver reads the per-run key recorded worktree-locally by deskdispatch
// (`git config --worktree assay.runKey`). It is a TEST HOOK in the dirOverride mould:
// production reads the real worktree config; white-box tests replace it to drive the
// run-stop layer without a real git worktree. It is deliberately NOT wired to any env var
// or flag — the run key must come from the worktree the verb is running in, never from an
// operator-supplied value, or a caller could name another run's key and stop it.
//
// The key is resolved once per process: a verb that guards more than once pays one lookup.
var runKeyResolver = defaultRunKeyResolver()

// defaultRunKeyResolver builds the production resolver: processRunKey, memoised. It is a
// named factory so a test can build a FRESH default and check its wiring; reading the
// shared runKeyResolver instead would return whatever an earlier Guard() call cached.
func defaultRunKeyResolver() func() string {
	return onceRunKey(processRunKey)
}

// onceRunKey memoises read: the first call runs it, every later call returns that answer.
func onceRunKey(read func() string) func() string {
	var once sync.Once
	var key string
	return func() string {
		once.Do(func() { key = read() })
		return key
	}
}

// processRunKey is the production resolver. Inside a `go test` binary it returns "" without
// running git, so no package's tests read the run key of whatever worktree the developer
// runs them from — the default covers every test binary, with no per-package stub to forget.
// testing.Testing is fixed by the go test link step, never by an env var or flag, so a
// shipped binary always takes the real read below.
func processRunKey() string {
	if testing.Testing() {
		return ""
	}
	return gitWorktreeRunKey()
}

// gitWorktreeRunKey returns the assay.runKey recorded in the current worktree's git config,
// or "" when there is none — a verb run OUTSIDE any worktree, or in one deskdispatch never
// stamped, has no run key and skips the per-run stop layer entirely (no false refusals). A
// git error (not a worktree, key absent) is "" for the same reason: could-not-read a run key
// is "this verb is not a stoppable run", never a refusal.
func gitWorktreeRunKey() string {
	return worktreeRunKeyIn("")
}

// worktreeRunKeyIn reads assay.runKey from the per-worktree config file of the worktree at
// dir ("" = the current directory), and from nothing else: no repository-local, global,
// system or environment-supplied value can name the key.
//
// It reads the file directly rather than running `git config --worktree`, which walks every
// registered worktree of the repository before it reads anything — about 2 s per call on a
// repository with hundreds of worktrees. The file `rev-parse --git-path` names is the one
// `--worktree` reads whenever extensions.worktreeConfig is on, the mode deskdispatch stamps
// under. Without the extension `--worktree` read the repository config instead (single
// worktree) or failed (several); this read returns "" there unless the file exists.
//
// A missing file needs no pre-check: `git config --file <missing> --get` exits 1, which is
// "" below, the same answer as a file without the key. A relative path from rev-parse is
// relative to dir, and the second git call runs in dir too, so it resolves the same file.
func worktreeRunKeyIn(dir string) string { return worktreeConfigValue(dir, "assay.runKey") }

func worktreeConfigValue(dir, field string) string {
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := OutputProcess(cmd)
		return strings.TrimSpace(string(out)), err
	}
	path, err := git("rev-parse", "--git-path", "config.worktree")
	if err != nil || path == "" {
		return ""
	}
	key, err := git("config", "--file", path, "--get", field)
	if err != nil {
		return ""
	}
	return key
}

// dirOverride, when non-empty, replaces the real ~/.config/assay directory.
// It is a TEST HOOK only (white-box tests set it to a temp dir). It is deliberately
// NOT wired to any env var or flag: the kill-switch file AND the audit log live in
// this directory, so an operator-relocatable path would let a caller move — and thus
// bypass — the kill switch. Production always resolves it from $HOME.
var dirOverride string

// heartbeatStaleDuration is the age after which a HEARTBEAT file is considered stale
// and treated as a STOP-ALL. Exported so deskboard can report it and tests can verify.
var HeartbeatStaleDuration = 24 * time.Hour

// stateDirGuard, when non-nil, vets every directory deskDir resolves and may refuse it.
// It is a TEST HOOK only: this package's TestMain installs one that refuses the operator's
// REAL state directory, so no test can append to the real audit log (or drop any other
// state beside it) — the whole package is guarded, not each test remembering to call
// setup (statedirguard_test.go). Like dirOverride it is deliberately NOT wired to any env
// var or flag, and production never sets it: a nil hook leaves resolution unchanged.
var stateDirGuard func(dir string) error

func deskDir() (string, error) {
	dir := dirOverride
	if dir == "" {
		d, err := perfrec.StateDir()
		if err != nil {
			return "", err
		}
		dir = d
	}
	if stateDirGuard != nil {
		if err := stateDirGuard(dir); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// StateDir returns the desk-tools state directory (~/.config/assay), the same
// directory the kill switch, audit log, and loop flags live in. It is exported so
// desk tools can place their OWN state — read-tool snapshots (deskquiet),
// loop-heartbeat files — alongside the shared state they already depend on, reusing
// the one resolution path (and its dirOverride test hook) rather than a second one.
// The directory may not exist yet; callers MkdirAll their own subpaths. A missing
// HOME is Unverifiable — the tool cannot place state it cannot locate.
func StateDir() (string, error) {
	return deskDir()
}

func disabledFilePath() (string, error) {
	dir, err := deskDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "DISABLED"), nil
}

// killSwitchState reports whether the kill switch is armed and a human-readable
// reason. env DESK_TOOLS_DISABLED=1 arms it; otherwise the presence of the DISABLED
// file arms it (its first line is the reason). A DISABLED file that exists but cannot
// be read is an error (fail closed) — the caller must NOT proceed.
func killSwitchState() (armed bool, reason string, err error) {
	if os.Getenv(disabledEnv) == "1" {
		return true, disabledEnv + "=1", nil
	}
	path, perr := disabledFilePath()
	if perr != nil {
		return false, "", perr
	}
	b, rerr := os.ReadFile(path)
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return false, "", nil
		}
		return false, "", rerr
	}
	reason = firstLine(string(b))
	if reason == "" {
		reason = "kill switch file present"
	}
	return true, reason, nil
}

// stopFlagState checks the loop stop-flags: STOP (all loops), then STOP.cell.<cell> (every
// loop of the session's cell, when the ASSAY_CELL marker is set), then STOP.<loop> and
// STOP.cell.<cell>.<loop> (per-loop when DESK_LOOP is set; the cell form also for the loop
// ASSAY_CELL_ROLE names). Returns armed=true and the flag filename as the reason.
// A flag file that exists but cannot be read is an error (fail closed).
//
// Precedence is preserved exactly as documented (DISABLED > STOP > STOP.cell.<cell> >
// STOP.<name> = STOP.cell.<cell>.<name>); any one present is a stop. STOP is
// resolved BEFORE the loop name is even looked at, so an all-loops halt still wins over
// an unrecognised loop name — a mis-spelled DESK_LOOP can never mask a STOP.
//
// An unrecognised DESK_LOOP is Unverifiable (exit 6), NOT "no flag held": the tool cannot
// establish which flag file would speak for this loop, so it cannot report clean. See
// loopnames.go for why exit 6 rather than exit 5, and for how the blast radius is bounded
// to the mis-named session alone.
func stopFlagState() (armed bool, reason string, err error) {
	dir, derr := deskDir()
	if derr != nil {
		return false, "", derr
	}

	// Check STOP (all-loops halt).
	stopAll, rsn, serr := flagFileState(dir, "STOP")
	if serr != nil {
		return false, "", serr
	}
	if stopAll {
		return true, rsn, nil
	}

	// Check STOP.cell.<cell> (every loop of this session's cell) — only for a session that
	// carries the cellctl marker (cellstopflag.go). Resolved after STOP and before the loop
	// name, so a cell-wide stop also wins over an unrecognised DESK_LOOP. An invalid marker
	// is Unverifiable and builds no path.
	cell, cerr := sessionCell()
	if cerr != nil {
		return false, "", cerr
	}
	if cell != "" {
		cellAll, crsn, ferr := flagFileState(dir, CellStopFlagName(cell, ""))
		if ferr != nil {
			return false, "", ferr
		}
		if cellAll {
			return true, crsn, nil
		}
		// STOP.cell.<cell>.<role>: the role the marker names, when it is a known loop.
		roleArmed, rrsn, rerr := cellLoopFlagState(dir, cell, cellRoleFlagNames())
		if rerr != nil {
			return false, "", rerr
		}
		if roleArmed {
			return true, rrsn, nil
		}
	}

	// Check STOP.<loop> when DESK_LOOP is set.
	loopName := os.Getenv(loopEnv)
	if loopName == "" {
		return false, "", nil
	}

	flagNames, known := LoopFlagNames(loopName)
	if !known {
		return false, "", Unverifiable(fmt.Sprintf(
			"per-loop stop flag unverifiable: %s=%q names no known loop, so no STOP.<name> "+
				"file can be checked for it — this is could-not-check, NOT 'no stop flag held'. "+
				"Known loop names: %s. Fix the spelling, or register the loop in "+
				"tools/desk/internal/deskkit/loopnames.go",
			loopEnv, loopName, strings.Join(KnownLoopNames(), ", ")), nil)
	}

	// Any flag in the loop's name class arms it, so a rename cannot orphan a held flag.
	for _, name := range flagNames {
		flagArmed, flagReason, ferr := flagFileState(dir, "STOP."+name)
		if ferr != nil {
			return false, "", ferr
		}
		if flagArmed {
			return true, flagReason, nil
		}
	}
	// STOP.cell.<cell>.<loop> — same precedence as STOP.<loop>; only for a marked session.
	return cellLoopFlagState(dir, cell, flagNames)
}

// RunStopFlagName maps a run/claim key to the state-dir file name that stops THAT run and
// no other (STOP.run.<sanitised-key>). It is the SINGLE place the mapping lives: deskdispatch
// records the raw key in the worktree, ArmRunStop writes the file, runStopState reads it back
// in Guard, and ListRunStops recovers the key from the name — all through this one function,
// so the arming side and the reading side can never derive two different names for one run.
// The key is sanitised to the flag-file alphabet ([A-Za-z0-9._-]); any other byte becomes '-'
// so a key can neither escape the state directory nor collide with the STOP/STOP.<loop> names.
func RunStopFlagName(key string) string {
	return runStopPrefix + sanitizeRunKey(key)
}

func sanitizeRunKey(key string) string {
	var b strings.Builder
	for _, r := range key {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return b.String()
}

// runStopState checks the PER-RUN stop layer: it resolves the current worktree's run key
// (runKeyResolver) and, if a run key is present, reports whether <StateDir>/STOP.run.<key>
// exists. Absent run key ⇒ not this verb's concern (armed=false) — the layer is skipped for
// any verb not running as a stamped dispatch. A flag file that exists but cannot be read is
// an error (fail closed), exactly like the loop-wide flags.
//
// This layer sits strictly BELOW DISABLED/STOP/STOP.<loop> in Guard: it can only ADD a
// refusal for one run, never lift a loop-wide one — those are resolved and returned first.
func runStopState() (armed bool, reason string, err error) {
	key := runKeyResolver()
	if strings.TrimSpace(key) == "" {
		return false, "", nil // no run key in cwd → this verb is not a stoppable run
	}
	dir, derr := deskDir()
	if derr != nil {
		return false, "", derr
	}
	name := RunStopFlagName(key)
	b, rerr := os.ReadFile(filepath.Join(dir, name))
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return false, "", nil
		}
		return false, "", rerr // unreadable → fail closed
	}
	rsn := firstLine(string(b))
	if rsn == "" {
		rsn = name + " (no reason)"
	} else {
		rsn = name + ": " + rsn
	}
	return true, rsn, nil
}

// ArmRunStop writes the per-run stop flag for `key` into the state directory, with `reason`
// as its content (its first line is what Guard surfaces). It is the ONLY writer of a
// STOP.run.<key> file, so the format has one author: desksupervise's `stop` verb and its
// `tick` reclaim path both call it. The state dir is created 0700 if absent, matching every
// other flag writer's lazy-create. An empty key is refused — a run stop with no key would
// name no run and could not be resolved back by any verb.
func ArmRunStop(key, reason string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("ArmRunStop: empty run key — a per-run stop must name the run it halts")
	}
	dir, err := deskDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	body := strings.TrimSpace(reason)
	if body == "" {
		body = "run stopped (no reason given)"
	}
	return os.WriteFile(filepath.Join(dir, RunStopFlagName(key)), []byte(body+"\n"), 0o600)
}

// RunStop is one armed per-run stop, as ListRunStops reports it.
type RunStop struct {
	Key     string    `json:"key"`      // the run key the stop names (recovered from the file name)
	Reason  string    `json:"reason"`   // first line of the flag file
	ArmedAt time.Time `json:"armed_at"` // the flag file's mtime
}

// ListRunStops returns every armed STOP.run.<key> flag in the state directory, sorted by
// key, for the observer's `status --stops` read and the desk window's cadence sweep. A
// missing state dir is "no stops" (nil), not an error; an unreadable individual flag is
// skipped rather than aborting the listing — this is a best-effort diagnostic, like
// ActiveStopFlags, and the Guard is the authority that actually enforces a stop.
func ListRunStops() ([]RunStop, error) {
	dir, err := deskDir()
	if err != nil {
		return nil, err
	}
	entries, rerr := os.ReadDir(dir)
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return nil, nil
		}
		return nil, rerr
	}
	var stops []RunStop
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if !strings.HasPrefix(n, runStopPrefix) || n == runStopPrefix {
			continue
		}
		fi, ferr := e.Info()
		if ferr != nil {
			continue
		}
		b, berr := os.ReadFile(filepath.Join(dir, n))
		if berr != nil {
			continue
		}
		stops = append(stops, RunStop{
			Key:     strings.TrimPrefix(n, runStopPrefix),
			Reason:  firstLine(string(b)),
			ArmedAt: fi.ModTime(),
		})
	}
	sort.Slice(stops, func(i, j int) bool { return stops[i].Key < stops[j].Key })
	return stops, nil
}

// heartbeatState checks the HEARTBEAT dead-man lease. If the file exists and its mtime
// is older than HeartbeatStaleDuration, it is treated as STOP-ALL. Absent file = feature
// off. A file that exists but cannot be stat'd is an error (fail closed).
func heartbeatState() (armed bool, reason string, err error) {
	dir, derr := deskDir()
	if derr != nil {
		return false, "", derr
	}
	path := filepath.Join(dir, "HEARTBEAT")
	fi, serr := os.Stat(path)
	if serr != nil {
		if os.IsNotExist(serr) {
			return false, "", nil // feature off
		}
		return false, "", serr // unreadable → fail closed
	}
	age := time.Since(fi.ModTime())
	if age > HeartbeatStaleDuration {
		return true, fmt.Sprintf("HEARTBEAT stale (age %s > %s)", age.Truncate(time.Second), HeartbeatStaleDuration), nil
	}
	return false, "", nil
}

// flagFileState checks whether the named flag file exists. If so, armed=true with the
// flag filename as reason. Absent → not armed. Unreadable → error (fail closed).
func flagFileState(dir, name string) (armed bool, reason string, err error) {
	path := filepath.Join(dir, name)
	b, rerr := os.ReadFile(path)
	if rerr != nil {
		if os.IsNotExist(rerr) {
			return false, "", nil
		}
		return false, "", rerr
	}
	rsn := strings.TrimSpace(string(b))
	if rsn != "" {
		rsn = name + ": " + rsn
	} else {
		rsn = name + " (empty reason)"
	}
	rsn = firstLine(rsn)
	return true, rsn, nil
}

// ActiveStopFlag represents an active stop flag found in the desk-tools directory.
// It is used by deskboard to banner visible stop conditions.
type ActiveStopFlag struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Stale  bool   `json:"stale,omitempty"` // true only for stale HEARTBEAT
	// Inert marks a STOP.<name> flag whose <name> matches no known loop (see
	// loopnames.go), and a STOP.cell.<cell>[.<name>] flag whose cell name is malformed, whose
	// <name> matches no known loop, or whose cell has no registration under the cells root
	// AS THIS PROCESS RESOLVES IT. A flag with a malformed cell name or an unknown loop halts
	// NOTHING — it is a human believing they hold a stop that no loop will ever read. That
	// belief is the human-side half of the same silent failure the Guard fix closes, so the
	// board must say so rather than list the file alongside flags that really are armed.
	// The unregistered-cell case is tagged INERT too, but its Reason names the cells root this
	// process looked in and does NOT claim the flag halts nothing: the Guard keys on the
	// session's marker alone, so a cell registered under another root is still stopped.
	Inert bool `json:"inert,omitempty"`
}

// ActiveStopFlags returns the list of currently active stop flags (STOP, STOP.<name>,
// STOP.cell.<cell>[.<name>], stale HEARTBEAT). DISABLED is NOT included — it is the broader kill switch and has
// its own banner. This is a best-effort diagnostic for deskboard; a read error on the
// flag dir returns nil (the board run itself would have hit that error via Guard()).
func ActiveStopFlags() []ActiveStopFlag {
	dir, err := deskDir()
	if err != nil {
		return nil
	}
	var flags []ActiveStopFlag

	// STOP
	if r, ok := readFlagReason(dir, "STOP"); ok {
		flags = append(flags, ActiveStopFlag{Name: "STOP", Reason: r})
	}

	// STOP.<loop> — enumerate by reading directory
	entries, rerr := os.ReadDir(dir)
	if rerr == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			n := e.Name()
			// STOP.run.<key> is a per-RUN stop, a different concept from a per-loop
			// STOP.<loop> flag (ListRunStops enumerates those). Excluding the prefix here
			// keeps a per-run stop from being mis-reported as an inert per-loop flag.
			if strings.HasPrefix(n, runStopPrefix) {
				continue
			}
			// STOP.cell.<cell>[.<loop>] is cell-scoped (cellstopflag.go): inert when the cell
			// name is malformed, the loop part names no known loop, or the cell has no
			// registration under the cells root.
			if strings.HasPrefix(n, cellStopPrefix) {
				if r, ok := readFlagReason(dir, n); ok {
					why := cellFlagInertReason(strings.TrimPrefix(n, cellStopPrefix))
					if why != "" {
						r = r + " — INERT: " + why
					}
					flags = append(flags, ActiveStopFlag{Name: n, Reason: r, Inert: why != ""})
				}
				continue
			}
			if strings.HasPrefix(n, "STOP.") && n != "STOP" {
				if r, ok := readFlagReason(dir, n); ok {
					loop := strings.TrimPrefix(n, "STOP.")
					inert := !IsKnownLoopName(loop)
					if inert {
						r = r + " — INERT: " + loop + " matches no known loop, so this flag halts nothing"
					}
					flags = append(flags, ActiveStopFlag{Name: n, Reason: r, Inert: inert})
				}
			}
		}
	}

	// HEARTBEAT staleness
	armed, reason, err := heartbeatState()
	if err == nil && armed {
		flags = append(flags, ActiveStopFlag{Name: "HEARTBEAT", Reason: reason, Stale: true})
	}

	return flags
}

// readFlagReason reads the first line of the flag file as its reason, or an empty-string
// fallback. ok=false means file does not exist or is unreadable.
func readFlagReason(dir, name string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "", false
	}
	rsn := firstLine(strings.TrimSpace(string(b)))
	if rsn == "" {
		rsn = "present (no reason)"
	}
	return rsn, true
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// Guard is the MANDATORY first call of every desk tool. It checks all
// stop conditions in precedence order BEFORE any other action — including reads:
//  1. DISABLED (kill switch)
//  2. STOP (all-loops halt), then STOP.cell.<cell> (whole-cell halt when the ASSAY_CELL
//     marker is set; an invalid marker is exit 6), then STOP.<loop> / STOP.cell.<cell>.<loop>
//     (per-loop halt when DESK_LOOP set)
//  3. STOP.run.<key> (per-run halt when the worktree records assay.runKey)
//  4. HEARTBEAT staleness (dead-man lease >24h)
//
// Behaviour on armed: append an audit line (result=disabled) and return a *DeskError
// mapping to exit 3 with detail naming the exact flag. On unverifiable state → exit 6
// (fail-closed). On disarm transition → record it once.
func Guard() error {
	return guard(toolName())
}

func guard(tool string) error {
	// 1. DISABLED (kill switch — broadest precedence)
	armed, reason, err := killSwitchState()
	if err != nil {
		return Unverifiable("kill-switch state unverifiable (DISABLED file unreadable / HOME missing)", err)
	}
	if armed {
		writeDisabledAudit(tool, reason)
		return Disabled("refused: desk tools disabled (result=disabled) — " + reason)
	}

	// 2. STOP (all-loops halt)
	armed, reason, err = stopFlagState()
	if err != nil {
		// An already-typed refusal states its own cause precisely (e.g. an
		// unrecognised DESK_LOOP); re-wrapping it would bury that under a
		// "flag dir unreadable" that is not what happened.
		if IsUnverifiable(err) {
			return err
		}
		return Unverifiable("stop-flag state unverifiable (flag dir unreadable)", err)
	}
	if armed {
		writeDisabledAudit(tool, reason)
		return Disabled("refused: stop flag active (result=disabled) — " + reason)
	}

	// 3. STOP.run.<key> (per-run halt). Resolved AFTER the loop-wide flags so a per-run
	//    flag can only ADD a refusal for one run, never mask a DISABLED/STOP/STOP.<loop> —
	//    those already returned above. A verb with no run key in cwd skips this layer.
	armed, reason, err = runStopState()
	if err != nil {
		return Unverifiable("run-stop state unverifiable (flag dir unreadable)", err)
	}
	if armed {
		writeDisabledAudit(tool, reason)
		return Disabled("refused: run stopped (result=disabled) — " + reason)
	}

	// 4. HEARTBEAT staleness (dead-man lease)
	armed, reason, err = heartbeatState()
	if err != nil {
		return Unverifiable("heartbeat state unverifiable (flag dir unreadable)", err)
	}
	if armed {
		writeDisabledAudit(tool, reason)
		return Disabled("refused: heartbeat stale (result=disabled) — " + reason)
	}

	// Disarm transition recording (DISABLED transitions only).
	if lastResultWas(ResultDisabled) {
		_ = Log(Entry{Tool: tool, Verb: "guard", Result: ResultOK, Detail: "kill-switch disarmed (DISABLED cleared)"})
	}
	return nil
}

func writeDisabledAudit(tool, reason string) {
	if err := Log(Entry{Tool: tool, Verb: "guard", Result: ResultDisabled, Detail: reason}); err != nil {
		// The kill switch still wins even if we cannot record it; make the failure
		// loud rather than swallow it.
		fmt.Fprintf(os.Stderr, "desk-tools: WARNING: could not write disabled audit line: %v\n", err)
	}
}

// lastResultWas reports whether the most recent audit line has the given result.
// Transition detection is best-effort: a corrupt/unreadable file returns false here
// (the outward-write flow surfaces corruption via LoadEntries/AllowWrite as exit 6).
//
// It reads the LAST LINE by a bounded tail read (LastEntry), not by parsing the ledger
// (#1035). The question is one field of one line, and paying a whole-file parse for it cost
// every desk verb — read-only verbs included — ~0.6 s against a 105 MB ledger, on the one
// call path every desk tool is required to run first. LastEntry's three-state contract is
// exactly the best-effort one this function already documented: a missing, empty or
// unparseable-final-line ledger is false, never a refusal raised here.
func lastResultWas(result string) bool {
	e, ok := LastEntry()
	if !ok {
		return false
	}
	return e.Result == result || result == ResultDisabled && blockAfterDisabled(e)
}

// toolName derives the tool name for audit lines from the running binary
// (/opt/desk-tools/bin/<tool>). Under `go test` this is the test binary name, which
// is fine for the audit field.
func toolName() string {
	if len(os.Args) == 0 {
		return "desk"
	}
	return filepath.Base(os.Args[0])
}
