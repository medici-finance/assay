package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// scrubbedEnvKeys is the allowlist a scrubbed cell's launch is COMPOSED from: `env -i` plus
// exactly these, in this order — the parent shell contributes nothing by default. This list is
// the SINGLE source the [plan] lines and the live `env -i` launch read. docs/cellctl.md's env
// table is written by hand and held to it in both directions by TestScrubbedEnvTableMatchesCode;
// the port's own brief diffs the two implementations against each other.
//
// The two harness-namespaced entries (CODEX_HOME / CLAUDE_CONFIG_DIR) are mutually exclusive —
// only the ACTIVE harness's var is ever exported — and DESK_ROOTS/TERM/LANG are present only
// when the source they come from (cell.env CELL_ROOTS; the launching shell) carries one.
var scrubbedEnvKeys = []string{
	"HOME", "ZDOTDIR", "SHELL", "PATH", "TMPDIR", "KUBECONFIG", "ASSAY_CONFIG_HOME", envAssayTelemetry,
	"GH_CONFIG_DIR", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "GIT_TERMINAL_PROMPT",
	"CODEX_HOME", "CLAUDE_CONFIG_DIR", "CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION", "DESK_LOOP", "DESK_SESSION", "DESK_ROOTS", "TERM", "LANG",
	envCellDBDSN, envCellDBPassfile, "GITLAB_API_BASE",
}

// scrubbedOwnKeys is every key whose value the composed launch carries and which must come from
// the cell's own configuration: its cell.env, or the machine-wide defaults file where that file
// may set the key. loadCell drops a value only the launching shell supplied, because Env also
// holds the process environment and the launch would otherwise inherit it.
//
// CELL_PATH and DESK_TOOLS_BIN are parts of PATH; CELL_HARNESS picks the harness whose directory is
// a part of PATH and whose config home is exported; CELL_ROOTS is DESK_ROOTS; the CELL_DB_ pair is
// the database pointer. A key a composed value newly reads belongs here too, unless
// docs/cellctl.md names the launching shell as one of its sources.
var scrubbedOwnKeys = []string{"CELL_PATH", "DESK_TOOLS_BIN", "CELL_HARNESS", "CELL_ROOTS", "CELL_DB_DSN", "CELL_DB_PASSFILE"}

// scrubbedHarnessPath resolves the harness binary ONCE, on the PARENT shell's PATH — the one
// parent-derived element the composed PATH keeps, named and pinned, never a bare inherited PATH.
// Nothing downstream can find it once the launch switches to `env -i`, so an unfindable harness
// is a refusal here.
func scrubbedHarnessPath(harness string) string {
	p, err := exec.LookPath(harness)
	if err != nil {
		die("desk: '%s' not found on PATH — install it before booting a scrubbed cell", harness)
	}
	abs, err := filepath.Abs(filepath.Dir(p))
	if err != nil {
		die("desk: cannot resolve the directory of '%s'", harness)
	}
	return abs
}

// scrubbedEnvValue is the VALUE one allowlist KEY resolves to for this launch, or "" when the
// key does not apply to this run (the harness-conditional pair, or a source-dependent
// pass-through) — the caller SKIPS an empty value rather than exporting `KEY=`.
//
// Switching on scrubbedEnvKeys itself is what keeps the [plan] lines, the live launch and this
// function from drifting apart: a KEY added to the list with no case arm here is a silent no-op,
// caught by the parity diff. An error is a value this cell cannot compose (an unexportable forge
// endpoint); the launch dies on it, `check` reports it as a row.
func (c *Cell) scrubbedEnvValue(key, role, harness, session, composedPath string) (string, error) {
	switch key {
	case envAssayTelemetry:
		if !c.Env.IsSet(envAssayTelemetry) {
			return "", nil // env -i already makes an absent opt-in off
		}
		return c.telemetryValue(), nil
	case "HOME":
		return c.Home, nil
	case "ZDOTDIR":
		return c.Home, nil
	case "SHELL":
		// The oracle emits $BASH — the interpreter bash itself resolved for the script, which
		// under `#!/usr/bin/env bash` is the FIRST bash on PATH. The port has no interpreter of
		// its own, so it resolves the same thing the same way rather than passing the launching
		// shell's $SHELL through (which would be a parent-derived value the scrub exists to
		// keep out).
		return lookBash(), nil
	case "PATH":
		return composedPath, nil
	case "TMPDIR":
		return filepath.Join(c.Dir, "tmp"), nil
	case "KUBECONFIG":
		// The cluster-isolation control. Row 5's mutation drops exactly this line, and row 13
		// re-proves it is still here in a build with no `parity` tag.
		return "/dev/null", nil
	case "ASSAY_CONFIG_HOME":
		return c.Config, nil
	case "GH_CONFIG_DIR":
		return filepath.Join(c.Home, ghConfigRelPath), nil
	case "GIT_CONFIG_GLOBAL":
		return filepath.Join(c.Home, ".gitconfig"), nil
	case "GIT_CONFIG_NOSYSTEM":
		return "1", nil
	case "GIT_TERMINAL_PROMPT":
		return "0", nil
	case "CODEX_HOME":
		if harness == "codex" {
			return filepath.Join(c.Home, ".codex"), nil
		}
		return "", nil
	case "CLAUDE_CONFIG_DIR":
		if harness == "claude" {
			return filepath.Join(c.Home, ".claude"), nil
		}
		return "", nil
	case "CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION":
		if harness == "claude" {
			return "false", nil
		}
		return "", nil
	case "DESK_LOOP":
		return role, nil
	case "DESK_SESSION":
		return session, nil
	case "DESK_ROOTS":
		return c.Env.Get("CELL_ROOTS"), nil
	case "TERM":
		return c.Env.Get("TERM"), nil
	case "LANG":
		return c.Env.Get("LANG"), nil
	case "GITLAB_API_BASE":
		base, err := c.forgeEndpointExportBase()
		if err != nil {
			return "", fmt.Errorf("desk: %w", err)
		}
		return base, nil
	case envCellDBDSN:
		// "" when CELL_DB_DSN is unset: a cell with no database composes neither variable.
		dsn, _ := c.cellDBComposed()
		return dsn, nil
	case envCellDBPassfile:
		_, passfile := c.cellDBComposed()
		return passfile, nil
	}
	return "", nil
}

// ComposedEnv is what `env -i` is handed (Pairs, order irrelevant there) and what the [plan]
// lines print (Sorted, KEY-sorted).
type ComposedEnv struct {
	Pairs  []string
	Sorted []string
}

// scrubbedComposeEnv walks scrubbedEnvKeys to build the composed-environment allowlist.
// CELL_PATH, when cell.env sets it, overrides only the TRAILING system part of the composed
// PATH — the shim prefix and the resolved harness dir are never overridden.
func (c *Cell) scrubbedComposeEnv(role, harness, session string) ComposedEnv {
	ce, err := c.scrubbedComposeEnvOn(c.scrubbedComposedPath(scrubbedHarnessPath(harness)), role, harness, session)
	if err != nil {
		die("%v", err)
	}
	return ce
}

// scrubbedComposeEnvOn is scrubbedComposeEnv on an already composed PATH, returning what it
// cannot compose instead of dying. `check`'s Codex probe (codexProbe) uses it directly, because a
// missing harness or an uncomposable environment is a row there, not a refusal.
func (c *Cell) scrubbedComposeEnvOn(composedPath, role, harness, session string) (ComposedEnv, error) {
	var ce ComposedEnv
	for _, k := range scrubbedEnvKeys {
		v, err := c.scrubbedEnvValue(k, role, harness, session, composedPath)
		if err != nil {
			return ComposedEnv{}, err
		}
		if v == "" {
			continue
		}
		ce.Pairs = append(ce.Pairs, k+"="+v)
	}
	ce.Pairs = c.muharBudgetEnv(ce.Pairs)
	pairs, err := c.cacheEnvErr(ce.Pairs)
	if err != nil {
		return ComposedEnv{}, err
	}
	ce.Pairs = pairs
	ce.Sorted = append([]string(nil), ce.Pairs...)
	sort.Strings(ce.Sorted)
	return ce, nil
}

// scrubbedComposedPath is the composed launch PATH: the cell's shim directory, the desk tools,
// the resolved harness directory, then the trailing system part — CELL_PATH when the cell's
// configuration sets it. Neither CELL_PATH nor DESK_TOOLS_BIN is ever the launching shell's
// (scrubbedOwnKeys). The launch and `check`'s Codex probe (codexProbe) both read it from here. An empty
// harnessDir (check, with no harness on PATH) is left out rather than composed as an empty
// element, which a PATH lookup would read as the current directory.
func (c *Cell) scrubbedComposedPath(harnessDir string) string {
	tail := scrubbedPathTail
	if v := c.Env.Get("CELL_PATH"); v != "" {
		tail = v
	}
	parts := []string{filepath.Join(c.Dir, "shim"), deskToolsBin(c.Env)}
	if harnessDir != "" {
		parts = append(parts, harnessDir)
	}
	return strings.Join(append(parts, tail), ":")
}

// lookBash is the composed SHELL value: the first `bash` on PATH, which is exactly what bash
// puts in $BASH when the oracle is started through `#!/usr/bin/env bash`.
func lookBash() string {
	if p, err := exec.LookPath("bash"); err == nil {
		if abs, aerr := filepath.Abs(p); aerr == nil {
			return abs
		}
		return p
	}
	return "/bin/bash"
}
