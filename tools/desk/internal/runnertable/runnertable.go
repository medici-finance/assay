// Package runnertable is the tier→runner configuration table.
//
// The initial native-dispatch design landed a single runner value (VerifyLoop.RunnerCmd):
// the whole runner selection was one argv, good enough to prove the native ACP dispatch path end-to-end but
// with no way to map a Tier onto a concrete runner. This file is that map. Each dispatchable
// Tier (`local`, `cheap`, `session`) resolves to a pinned runner entry `{cmd, model, pin}`;
// TierHuman stays non-dispatchable (routes via Land, unchanged). The table is the first real
// home for dual-track runner selection (Claude / Codex / Gemini) as a config row rather than
// new code (acp-dispatch-spec §4.3).
//
// It is additive-and-inert-by-default, exactly as the Native flag is: with NO runner-table
// env key present, native dispatch stays on the legacy single-value path and boot
// validation is a no-op. Nothing here flips on implicitly.
//
// Three fail-closed rules, all refusals (deskkit exit 5) — a runner is safety plumbing:
//   - MANDATORY PINNING (spec §7.3): an entry with no version pin is a config error, the same
//     posture as the repo's `.assay-versions` pins — the ACP adapter ecosystem renames and
//     releases fast, so an unpinned runner is a moving target, not a runner.
//   - UNKNOWN / NON-DISPATCHABLE TIER: a key that is not one of local/cheap/session refuses
//     (a `human` entry is a config error — TierHuman is never dispatched).
//   - THE C FLOOR: a runner that cannot ISOLATE the implementer REFUSES the work;
//     it never silently degrades to a shared checkout. isolate=false is therefore a config
//     error, not an accepted-but-degraded entry. Only CONVENIENCE gaps may degrade-with-
//     statement — never isolation.
//
// Namespace: `ASSAY_*` env keys ONLY — this is generic methodology config, never the
// product-deploy namespace (product values must not wear the ASSAY_ prefix, and this
// config must not read product keys).

package runnertable

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// Config env keys (ASSAY_* namespace only — see the package doc).
const (
	// envRunnerTableFile points at a JSON file holding the whole table:
	// {"local": {...}, "cheap": {...}, "session": {...}}. When set it is authoritative
	// and the per-tier keys are ignored.
	envRunnerTableFile = "ASSAY_RUNNER_TABLE"
	// envRunnerPrefix + <TIER> (LOCAL/CHEAP/SESSION) each hold ONE entry as a JSON object.
	envRunnerPrefix = "ASSAY_RUNNER_"
)

// dispatchableTierNames maps a config key onto its Tier. TierHuman is deliberately ABSENT: it
// is non-dispatchable (routes via Land), so a runner entry named "human" is a config error.
var dispatchableTierNames = map[string]loopengine.Tier{
	"local":   loopengine.TierLocal,
	"cheap":   loopengine.TierCheap,
	"session": loopengine.TierSession,
}

// RunnerEntry is one resolved tier→runner mapping: the agent command the engine spawns for a
// dispatchable Tier, the model it runs, and the MANDATORY version pin.
type RunnerEntry struct {
	Cmd            []string `json:"cmd"`
	Model          string   `json:"model"`
	Pin            string   `json:"pin"`
	Integrity      string   `json:"integrity"`
	verifiedDigest string
	// Isolate declares whether this runner can run the dispatched verifier in an ISOLATED
	// worktree. A nil pointer (key absent) defaults to true; an explicit false is the C-floor
	// config error (LoadRunnerTable refuses it). It is a pointer precisely so "unset" and
	// "explicitly false" are distinguishable — a plain bool would let a false silently read as
	// the zero value.
	Isolate *bool `json:"isolate,omitempty"`
}

// RunnerID pairs the verified executable with the configured model across tiers.
// Keep the model visible to statusgen's Evidence floor.
// An entry has no identity until Resolve has checked the actual executable.
func (e RunnerEntry) RunnerID(_ loopengine.Tier) string {
	if e.verifiedDigest == "" {
		return ""
	}
	id := "acp:" + e.verifiedDigest
	if e.Model != "" {
		id += "#" + e.Model
	}
	return id
}

var packagePin = regexp.MustCompile(`^(?:@[a-z0-9._-]+/)?[a-z0-9._-]+@(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Dispatch only a preinstalled executable. A package manager could resolve
// different bytes after verification, even when the manager itself was pinned.
func packageManager(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	switch strings.TrimSuffix(strings.TrimSuffix(base, ".exe"), ".cmd") {
	case "npm", "npx", "pnpm", "pnpx", "yarn", "yarnpkg", "bun", "bunx", "corepack", "pip", "pipx", "uv", "uvx", "go", "cargo":
		return true
	}
	return false
}

func (e *RunnerEntry) verifyExecutable() error {
	path := e.Cmd[0]
	if !filepath.IsAbs(path) || !packagePin.MatchString(e.Pin) {
		return deskkit.Refused("runner table: use an absolute executable path and an exact package version pin")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return deskkit.Unverifiable("runner table: cannot resolve executable", err)
	}
	if packageManager(real) {
		return deskkit.Refused("runner table: package managers cannot be runners")
	}
	file, err := os.Open(real)
	if err != nil {
		return deskkit.Unverifiable("runner table: cannot read executable", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0) {
		return deskkit.Refused("runner table: expected a regular executable")
	}
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return deskkit.Unverifiable("runner table: cannot hash executable", err)
	}
	actual := "sha256:" + hex.EncodeToString(h.Sum(nil))
	if actual != e.Integrity {
		return deskkit.Refused("runner table: executable does not match pinned integrity")
	}
	e.Cmd = slices.Clone(e.Cmd)
	e.Cmd[0] = real
	e.verifiedDigest = actual
	return nil
}

// RunnerTable maps each dispatchable Tier to its resolved, validated RunnerEntry.
type RunnerTable struct {
	entries map[loopengine.Tier]RunnerEntry
}

// RunnerTableConfigured reports whether ANY runner-table env key is present. When none is,
// native dispatch stays on the LE/15 legacy single-value path and boot validation is a no-op
// (additive-and-inert-by-default). getenv is injected for tests.
func RunnerTableConfigured(getenv func(string) string) bool {
	if strings.TrimSpace(getenv(envRunnerTableFile)) != "" {
		return true
	}
	for name := range dispatchableTierNames {
		if strings.TrimSpace(getenv(envRunnerPrefix+strings.ToUpper(name))) != "" {
			return true
		}
	}
	return false
}

// LoadRunnerTable builds the tier→runner table from config, failing CLOSED on every rule in the
// package doc. getenv and readFile are injected for tests; a nil readFile uses os.ReadFile.
func LoadRunnerTable(getenv func(string) string, readFile func(string) ([]byte, error)) (*RunnerTable, error) {
	if readFile == nil {
		readFile = os.ReadFile
	}

	raw := map[string]RunnerEntry{}
	if path := strings.TrimSpace(getenv(envRunnerTableFile)); path != "" {
		data, err := readFile(path)
		if err != nil {
			return nil, deskkit.Unverifiable("runner table: cannot read "+envRunnerTableFile+" file "+path, err)
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, deskkit.Refused("runner table: " + path + " is not valid JSON: " + err.Error())
		}
	} else {
		for name := range dispatchableTierNames {
			val := strings.TrimSpace(getenv(envRunnerPrefix + strings.ToUpper(name)))
			if val == "" {
				continue
			}
			var e RunnerEntry
			if err := json.Unmarshal([]byte(val), &e); err != nil {
				return nil, deskkit.Refused("runner table: " + envRunnerPrefix + strings.ToUpper(name) + " is not valid JSON: " + err.Error())
			}
			raw[name] = e
		}
	}

	if len(raw) == 0 {
		return nil, deskkit.Refused("runner table: no runner entries configured (set " + envRunnerTableFile + " or " + envRunnerPrefix + "<TIER>)")
	}

	// Deterministic key order so a table with several errors reports the same one every run.
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)

	entries := make(map[loopengine.Tier]RunnerEntry, len(raw))
	for _, name := range names {
		tier, ok := dispatchableTierNames[name]
		if !ok {
			return nil, deskkit.Refused(fmt.Sprintf(
				"runner table: unknown/non-dispatchable tier key %q — refusing (dispatchable tiers are local, cheap, session; human is non-dispatchable and routes via Land)", name))
		}
		if err := validateEntry(name, raw[name]); err != nil {
			return nil, err
		}
		entry := raw[name]
		if err := entry.verifyExecutable(); err != nil {
			return nil, err
		}
		entries[tier] = entry
	}
	return &RunnerTable{entries: entries}, nil
}

// validateEntry enforces the fail-closed rules for one entry (all refusals).
func validateEntry(name string, e RunnerEntry) error {
	if len(e.Cmd) == 0 || strings.TrimSpace(e.Cmd[0]) == "" {
		return deskkit.Refused(fmt.Sprintf(
			"runner table: tier %q has no cmd — refusing (a runner that reaches the network needs an explicit command)", name))
	}
	// Mandatory pinning (spec §7.3): an unpinned runner is a config error.
	if strings.TrimSpace(e.Pin) == "" {
		return deskkit.Refused(fmt.Sprintf(
			"runner table: tier %q runner %v has no version pin — refusing (pinning is mandatory; an unpinned runner is a config error, spec §7.3, same posture as .assay-versions)", name, e.Cmd))
	}
	if packageManager(e.Cmd[0]) {
		return deskkit.Refused("runner table: install and pin the executable directly instead of using a package manager")
	}
	// The C floor: a runner that cannot isolate refuses; it never degrades.
	if e.Isolate != nil && !*e.Isolate {
		return deskkit.Refused(fmt.Sprintf(
			"runner table: tier %q runner %v declares isolate=false — REFUSED (a runner that cannot isolate the implementer refuses the work; isolation never silently degrades to a shared checkout — C floor)", name, e.Cmd))
	}
	return nil
}

// Resolve returns the runner entry for a dispatchable tier, or a refusal if the tier is not
// configured — an unconfigured tier must never resolve to a silent no-runner dispatch.
func (t *RunnerTable) Resolve(tier loopengine.Tier) (RunnerEntry, error) {
	e, ok := t.entries[tier]
	if !ok {
		return RunnerEntry{}, deskkit.Refused(fmt.Sprintf(
			"runner table: no runner configured for tier %q — refusing (add it to the tier→runner table)", tier))
	}
	// Recheck at dispatch, even for a long-lived table.
	if err := e.verifyExecutable(); err != nil {
		return RunnerEntry{}, err
	}
	return e, nil
}

// ValidateReachable checks the table covers every tier the loop can actually EMIT. An
// unconfigured-but-reachable tier is a BOOT error, not a dispatch-time surprise (brief Task 3 /
// spec §4.3): the desk refuses to boot with a hole a TierPolicy decision could fall into.
func (t *RunnerTable) ValidateReachable(reachable []loopengine.Tier) error {
	for _, tier := range reachable {
		if _, ok := t.entries[tier]; !ok {
			return deskkit.Refused(fmt.Sprintf(
				"runner table: tier %q is reachable (a TierPolicy decision can emit it) but has no configured runner — refusing to boot (an unconfigured reachable tier is a startup error, not a dispatch-time surprise)", tier))
		}
	}
	return nil
}
