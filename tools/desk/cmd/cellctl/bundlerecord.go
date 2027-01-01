package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cursorbundle"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const bundleSchema = "bundle-launch-v1"

// bundleListTimeout bounds how long a launch waits for the plugin list.
const bundleListTimeout = 15 * time.Second

// The reasons a launch could not read its bundle version. The set is closed: the error behind a
// reason can quote a path or the plugin CLI's output, so it is never recorded or printed.
const (
	bundleCLIFailed        = "plugin-cli-failed"
	bundleNotListed        = "plugin-not-listed"
	bundleFileMissing      = "managed-file-missing"
	bundleFileUnreadable   = "managed-file-unreadable"
	bundleVersionMalformed = "version-malformed"
)

var bundleReasons = []string{bundleCLIFailed, bundleNotListed, bundleFileMissing, bundleFileUnreadable, bundleVersionMalformed}

// bundleRecord is the plugin bundle one harness process started with. A session loads its bundle
// once, so this stays true for as long as that process runs.
type bundleRecord struct {
	Schema     string    `json:"schema"`
	Cell       string    `json:"cell"`
	Role       string    `json:"role"`
	Harness    string    `json:"harness"`
	Version    string    `json:"version"`
	LaunchedAt time.Time `json:"launched_at"`
	Reason     string    `json:"reason"`
}

func bundleRecordPath(dir string) string { return filepath.Join(dir, "bundle.json") }

// bundlePluginCLI is claudePluginCLI's list with a deadline, because a launch waits for it: a list
// that hangs is ended with ctx. A variable so the tests supply a fake.
var bundlePluginCLI = func(ctx context.Context, wt, cfg string) pluginCLI {
	return pluginCLI{list: func() ([]byte, error) {
		if cfg == "" {
			return nil, errors.New("no CLAUDE_CONFIG_DIR")
		}
		cmd := exec.CommandContext(ctx, "claude", "plugin", "list", "--json")
		cmd.Dir = wt
		cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+cfg)
		cmd.WaitDelay = time.Second // a grandchild holding the pipe does not hold the launch
		return cmd.Output()
	}}
}

// recordBundle writes the role's bundle record just before its harness process starts. It never
// blocks a launch: a version it cannot read is recorded as a reason, and a record it cannot write
// is left absent, which status reports as no-record. Codex has no plugin placement to read, so it
// gets no record either.
func (c *Cell) recordBundle(ctx context.Context, role, harness string, env []string, wt string) {
	dir := c.cadenceDir(role)
	_ = os.Remove(bundleRecordPath(dir)) // the previous process's bundle is not this one's
	r := bundleRecord{Schema: bundleSchema, Cell: c.Name, Role: role, Harness: harness}
	switch harness {
	case "claude":
		ctx, cancel := context.WithTimeout(ctx, bundleListTimeout)
		defer cancel()
		r.Version, r.Reason = claudeBundle(bundlePluginCLI(ctx, wt, lookupEnv(env, "CLAUDE_CONFIG_DIR")), wt)
	case "cursor":
		r.Version, r.Reason = cursorBundle(wt)
	default:
		return
	}
	r.LaunchedAt = time.Now().UTC()
	b, err := json.Marshal(r)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	_ = writeFileAtomic(bundleRecordPath(dir), append(b, '\n'), 0o600)
}

func claudeBundle(cli pluginCLI, wt string) (version, reason string) {
	raw, err := cli.list()
	if err != nil || !json.Valid(raw) {
		return "", bundleCLIFailed
	}
	version, err = projectRecord(raw, wt)
	if err != nil {
		return "", bundleNotListed
	}
	return releaseOrMalformed(version)
}

func cursorBundle(wt string) (version, reason string) {
	raw, err := os.ReadFile(filepath.Join(wt, filepath.FromSlash(cursorbundle.StatePath)))
	if errors.Is(err, os.ErrNotExist) {
		return "", bundleFileMissing
	}
	var managed struct {
		Version string `json:"version"`
	}
	if err != nil || json.Unmarshal(raw, &managed) != nil {
		return "", bundleFileUnreadable
	}
	return releaseOrMalformed(managed.Version)
}

func releaseOrMalformed(version string) (string, string) {
	if !pinVersion.MatchString(version) {
		return "", bundleVersionMalformed
	}
	return version, ""
}

// readBundleRecord returns the record of the role's running process, or the could-not-check code.
// started is when that process's run began: an older record belongs to an earlier process.
func (c *Cell) readBundleRecord(role string, started time.Time) (bundleRecord, string) {
	var r bundleRecord
	raw, err := os.ReadFile(bundleRecordPath(c.cadenceDir(role)))
	if errors.Is(err, os.ErrNotExist) {
		return r, "no-record"
	}
	if err != nil || json.Unmarshal(raw, &r) != nil || r.Schema != bundleSchema {
		return r, "record-unreadable"
	}
	switch {
	case r.Cell != c.Name:
		return r, "record-other-cell"
	case r.Role != role:
		return r, "record-other-role"
	case r.LaunchedAt.Before(started):
		return r, "no-record"
	case r.Version == "" && slices.Contains(bundleReasons, r.Reason):
		return r, "version-empty/" + r.Reason
	case r.Reason != "" || !pinVersion.MatchString(r.Version):
		return r, "record-unreadable"
	}
	return r, ""
}

// printBundleStatus says whether the role's running session holds the pinned bundle. It only
// reads, and prints nothing for a role with no harness process: a stopped one, or a cadenced one
// between runs, whose next run loads the bundle afresh.
func (c *Cell) printBundleStatus(role string) {
	dir := c.cadenceDir(role)
	s, err := cellcadence.Read(dir)
	if err != nil || s.Cell != c.Name || s.Role != role || !s.Running {
		return // the cadence line already says what is wrong with the checkpoint
	}
	if busy, err := cellcadence.Probe(dir); err != nil || !busy {
		return
	}
	fmt.Printf("[bundle] role=%s %s\n", role, c.bundleState(role, s.LastStart))
}

func (c *Cell) bundleState(role string, started time.Time) string {
	r, code := c.readBundleRecord(role, started)
	if code != "" {
		return "could-not-check: " + code
	}
	pin, err := marketplacePin(roleStatePath(filepath.Join(c.Dir, "worktrees"), role))
	if err != nil {
		return "could-not-check: pin-unreadable"
	}
	// Both sides already matched X.Y.Z, so the order is defined; if it is not, it is not current.
	order, ok := deskkit.CompareReleaseTags("v"+r.Version, "v"+pin)
	switch {
	case !ok:
		return "could-not-check: record-unreadable"
	case order < 0:
		_, cell := c.reenter() // the name an operator types, which CELL= need not repeat
		return fmt.Sprintf("stale launched=%s pin=v%s — relaunch: cellctl cycle %s %s", r.Version, pin, cell, role)
	case order > 0:
		return fmt.Sprintf("ahead launched=%s pin=v%s", r.Version, pin)
	}
	return "current " + r.Version
}
