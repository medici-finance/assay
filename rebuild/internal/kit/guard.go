package kit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const (
	EnvLoop           = "DESK_LOOP"
	CellMarkerEnv     = "ASSAY_CELL"
	CellRoleMarkerEnv = "ASSAY_CELL_ROLE"

	heartbeatStale = 24 * time.Hour
	runStopPrefix  = "STOP.run."
	cellStopPrefix = "STOP.cell."
)

// loops maps each desk loop to its retired names, whose stop flags and sessions still count.
var loops = map[string][]string{
	"the-desk":    nil,
	"verify-desk": nil,
	"review-desk": {"pr-review-desk"},
	"worker-desk": {"batch-fanout"},
	"intake-desk": {"issue-loop"},
}

func CanonicalLoopName(raw string) (canonical string, known bool) {
	for name, retired := range loops {
		if raw == name || in(raw, retired...) {
			return name, true
		}
	}
	return "", false
}

func IsKnownLoopName(raw string) bool {
	_, ok := CanonicalLoopName(raw)
	return ok
}

// LoopFlagNames are the names whose STOP.<name> file stops this loop, the canonical one first.
func LoopFlagNames(raw string) (names []string, known bool) {
	canonical, ok := CanonicalLoopName(raw)
	if !ok {
		return nil, false
	}
	return append([]string{canonical}, loops[canonical]...), true
}

func KnownLoopNames() []string {
	out := SortedKeys(loops)
	for _, retired := range loops {
		out = append(out, retired...)
	}
	return sorted(out)
}

// StateDir holds the audit log, the stop flags, session beacons and performance records.
func StateDir() (string, error) { return perfrec.StateDir() }

// Guard refuses while desk tools are disabled, this loop, cell or run is stopped, or the heartbeat is stale.
// When it lets the first call after a stop through, it writes that to the audit log.
func Guard() error {
	tool := toolName()
	for _, c := range []struct {
		check             func() (string, error)
		refusal, unproven string
	}{
		{killSwitch, "desk tools disabled", "kill-switch state unverifiable (DISABLED file unreadable / HOME missing)"},
		{stopFlag, "stop flag active", "stop-flag state unverifiable (flag dir unreadable)"},
		{runStop, "run stopped", "run-stop state unverifiable (flag dir unreadable)"},
		{staleHeartbeat, "heartbeat stale", "heartbeat state unverifiable (flag dir unreadable)"},
	} {
		reason, err := c.check()
		if IsUnverifiable(err) {
			return err
		}
		if err != nil {
			return Unverifiable(c.unproven, err)
		}
		if reason != "" {
			if err := Log(Entry{Tool: tool, Verb: "guard", Result: ResultDisabled, Detail: reason}); err != nil {
				fmt.Fprintf(os.Stderr, "desk-tools: WARNING: could not write disabled audit line: %v\n", err)
			}
			return Disabled("refused: " + c.refusal + " (result=disabled) — " + reason)
		}
	}
	if last, ok := lastEntry(); ok && last.Result == ResultDisabled {
		_ = Log(Entry{Tool: tool, Verb: "guard", Result: ResultOK, Detail: "kill-switch disarmed (DISABLED cleared)"})
	}
	return nil
}

func toolName() string {
	if len(os.Args) == 0 {
		return "desk"
	}
	return filepath.Base(os.Args[0])
}

// readFlag returns a state file's trimmed text; a missing file is simply not set.
func readFlag(name string) (text string, set bool, err error) {
	dir, err := StateDir()
	if err != nil {
		return "", false, err
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	return strings.TrimSpace(string(b)), err == nil, err
}

func killSwitch() (string, error) {
	if os.Getenv("DESK_TOOLS_DISABLED") == "1" {
		return "DESK_TOOLS_DISABLED=1", nil
	}
	text, set, err := readFlag("DISABLED")
	if !set {
		return "", err
	}
	return or(firstLine(text), "kill switch file present"), nil
}

// firstFlag is the reason of the first of these flag files that is set.
func firstFlag(empty string, names ...string) (string, error) {
	for _, name := range names {
		text, set, err := readFlag(name)
		switch {
		case err != nil:
			return "", err
		case set && text == "":
			return name + empty, nil
		case set:
			return name + ": " + firstLine(text), nil
		}
	}
	return "", nil
}

var cellName = regexp.MustCompile(`^[a-z0-9-]+$`)

func ValidCellName(name string) bool { return cellName.MatchString(name) }

// CellStopFlagName is the flag that stops one loop of a cell, or the whole cell when loop is empty.
func CellStopFlagName(cell, loop string) string {
	if loop == "" {
		return cellStopPrefix + cell
	}
	return cellStopPrefix + cell + "." + loop
}

func stopFlag() (string, error) {
	const empty = " (empty reason)"
	if reason, err := firstFlag(empty, "STOP"); reason != "" || err != nil {
		return reason, err
	}
	cell := os.Getenv(CellMarkerEnv)
	forCell := func(names []string) (out []string) {
		for _, n := range names {
			if cell != "" {
				out = append(out, CellStopFlagName(cell, n))
			}
		}
		return out
	}
	if cell != "" && !ValidCellName(cell) {
		return "", Unverifiable(fmt.Sprintf(
			"cell stop flag unverifiable: %s=%q fails the cell-name rule [a-z0-9-], so no "+
				"STOP.cell.<cell> file can be checked for it (and no path is built from it) — "+
				"this is could-not-check, NOT 'no cell stop held'", CellMarkerEnv, cell), nil)
	}
	role, _ := LoopFlagNames(os.Getenv(CellRoleMarkerEnv))
	if reason, err := firstFlag(empty, forCell(append([]string{""}, role...))...); reason != "" || err != nil {
		return reason, err
	}
	loop := os.Getenv(EnvLoop)
	if loop == "" {
		return "", nil
	}
	names, known := LoopFlagNames(loop)
	if !known {
		return "", Unverifiable(fmt.Sprintf(
			"per-loop stop flag unverifiable: %s=%q names no known loop, so no STOP.<name> "+
				"file can be checked for it — this is could-not-check, NOT 'no stop flag held'. "+
				"Known loop names: %s. Fix the spelling, or register the loop in "+
				"tools/desk/internal/deskkit/loopnames.go", EnvLoop, loop, strings.Join(KnownLoopNames(), ", ")), nil)
	}
	var own []string
	for _, n := range names {
		own = append(own, "STOP."+n)
	}
	return firstFlag(empty, append(own, forCell(names)...)...)
}

// RunKey is the run this worktree was dispatched for, or "".
var RunKey = sync.OnceValue(func() string { return WorktreeConfig("", "assay.runKey") })

// WorktreeConfig reads one field of the per-worktree git config of dir.
func WorktreeConfig(dir, field string) string {
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := OutputProcess(cmd)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	path := git("rev-parse", "--git-path", "config.worktree")
	if path == "" {
		return ""
	}
	return git("config", "--file", path, "--get", field)
}

var runKeyUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func RunStopFlagName(key string) string {
	return runStopPrefix + runKeyUnsafe.ReplaceAllString(key, "-")
}

func runStop() (string, error) {
	if key := RunKey(); key != "" {
		return firstFlag(" (no reason)", RunStopFlagName(key))
	}
	return "", nil
}

// ArmRunStop stops one run.
func ArmRunStop(key, reason string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("ArmRunStop: empty run key — a per-run stop must name the run it halts")
	}
	dir, err := StateDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	body := or(strings.TrimSpace(reason), "run stopped (no reason given)")
	return os.WriteFile(filepath.Join(dir, RunStopFlagName(key)), []byte(body+"\n"), 0o600)
}

type RunStop struct {
	Key     string    `json:"key"`
	Reason  string    `json:"reason"`
	ArmedAt time.Time `json:"armed_at"`
}

func ListRunStops() ([]RunStop, error) {
	entries, err := stateFiles()
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	var stops []RunStop
	for _, e := range entries {
		key, ok := strings.CutPrefix(e.Name(), runStopPrefix)
		if !ok || key == "" {
			continue
		}
		fi, ierr := e.Info()
		text, set, _ := readFlag(e.Name())
		if ierr == nil && set {
			stops = append(stops, RunStop{Key: key, Reason: firstLine(text), ArmedAt: fi.ModTime()})
		}
	}
	return stops, err
}

func stateFiles() ([]fs.DirEntry, error) {
	dir, err := StateDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	return slices.DeleteFunc(entries, fs.DirEntry.IsDir), err
}

func staleHeartbeat() (string, error) {
	dir, err := StateDir()
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(filepath.Join(dir, "HEARTBEAT"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if age := time.Since(fi.ModTime()); age > heartbeatStale {
		return fmt.Sprintf("HEARTBEAT stale (age %s > %s)", age.Truncate(time.Second), heartbeatStale), nil
	}
	return "", nil
}

type ActiveStopFlag struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Stale  bool   `json:"stale,omitempty"`
	Inert  bool   `json:"inert,omitempty"` // nothing this flag names exists, so it stops nothing
}

// ActiveStopFlags lists every stop on this host except per-run ones.
func ActiveStopFlags() []ActiveStopFlag {
	var flags []ActiveStopFlag
	add := func(name, inert string) {
		text, set, _ := readFlag(name)
		if !set {
			return
		}
		reason := or(firstLine(text), "present (no reason)")
		if inert != "" {
			reason += " — INERT: " + inert
		}
		flags = append(flags, ActiveStopFlag{Name: name, Reason: reason, Inert: inert != ""})
	}
	add("STOP", "")
	entries, _ := stateFiles()
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, runStopPrefix) {
			continue
		}
		if cell, ok := strings.CutPrefix(name, cellStopPrefix); ok {
			add(name, cellFlagInert(cell))
		} else if loop, ok := strings.CutPrefix(name, "STOP."); ok {
			add(name, loopFlagInert(loop))
		}
	}
	if reason, err := staleHeartbeat(); err == nil && reason != "" {
		flags = append(flags, ActiveStopFlag{Name: "HEARTBEAT", Reason: reason, Stale: true})
	}
	return flags
}

func loopFlagInert(loop string) string {
	if IsKnownLoopName(loop) {
		return ""
	}
	return loop + " matches no known loop, so this flag halts nothing"
}

func cellFlagInert(name string) string {
	cell, loop, hasLoop := strings.Cut(name, ".")
	if !ValidCellName(cell) {
		return fmt.Sprintf("%q fails the cell-name rule [a-z0-9-], so no session can carry it and this flag halts nothing", cell)
	}
	if hasLoop && !IsKnownLoopName(loop) {
		return loopFlagInert(loop)
	}
	root := CellsRoot()
	if root == "" {
		return "no cells root could be resolved from this shell (no CELLS_ROOT, no home) to look for cell " + cell +
			" — if sessions of that cell exist this flag is LIVE; check before removing it"
	}
	if fi, err := os.Stat(filepath.Join(root, cell, "cell.env")); err == nil && !fi.IsDir() {
		return ""
	}
	return "no registration for cell " + cell + " under " + root + " as seen from this shell " +
		"(CELLS_ROOT / XDG_DATA_HOME) — a cell registered under another root is still stopped by this flag, " +
		"so check the cell's own root before removing it"
}

// CellsRoot is the directory holding every cell of this host, or "" when there is no home.
func CellsRoot() string {
	if v := os.Getenv("CELLS_ROOT"); v != "" {
		return v
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "assay", "cells")
}
