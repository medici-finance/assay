package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Cursor Agent is the agent executable, not the Cursor desktop editor. Keep
// arguments separate and use only flags advertised by its CLI. Session identity
// travels through DESK_SESSION because this CLI has no --name flag.
func (c *Cell) cursorLaunchArgv(role, model, wt string, policyRes *PolicyResolution) []string {
	prompt := fmt.Sprintf("Invoke the %q skill now.", "assay:"+role)
	if c.Cadence == nil {
		prompt += " This is a standing interactive desk. Read .cursor/references/cursor.md and apply its Interactive desk cadence section during role boot. " + c.cursorStrongNote(role, policyRes)
	}
	return []string{"agent", "--workspace", wt, "--model", model, prompt}
}

// cursorStrongNote is the boot-prompt reminder that a Cursor desk may set a subagent to
// the cell's configured strong-tier model for work that requires one. The id is the
// cell's TIER_MODEL_TOP_CURSOR, never CURSOR_MODEL_default: that is a launch pin and may
// read `auto`, which is not a strong model and is never named as one. The hold in
// .cursor/references/cursor.md (Execution model selection) stays for a live session
// model the desk cannot confirm, a weaker one, and an unconfirmed inherit.
//
// verify-desk gets its own note: its routine drain runs at the local session model and
// never launches a stronger one (the verify-desk row of that section), so it is never
// told to launch a strong subagent for routine strong work. Its one strong launch is the
// floor-tier re-verify of a gate: human brief.
//
// Under a model policy the id is the policy's cursor top tier, which the policy has already
// checked (exact ID, not floating, not denied); TIER_MODEL_TOP_CURSOR is a legacy pin the
// policy supersedes and is never read, so a value the policy refuses is never named.
func (c *Cell) cursorStrongNote(role string, policyRes *PolicyResolution) string {
	id := ""
	if policyRes != nil {
		id = policyRes.tiers["top"].Model
	} else if c.Env != nil {
		id = strings.TrimSpace(c.Env.Get("TIER_MODEL_TOP_CURSOR"))
	}
	configured := id != "" && !strings.EqualFold(id, "auto")
	if role == "verify-desk" {
		note := "Strong tier: the routine verify drain runs at this session's local model and never launches a stronger configured model; it holds an exec-tier: strong brief this session's model cannot meet (see the verify-desk row of Execution model selection in .cursor/references/cursor.md)."
		if configured {
			return note + fmt.Sprintf(" Its one strong launch is the floor-tier re-verify of a gate: human brief, on the configured strong-tier model %q.", id)
		}
		return note + " This cell configures no strong-tier model id (TIER_MODEL_TOP_CURSOR is unset or auto), so the floor-tier re-verify of a gate: human brief is held unless this session's own model is confirmed strong; Auto is never treated as strong."
	}
	if !configured {
		return "Strong tier: this cell configures no strong-tier model id (TIER_MODEL_TOP_CURSOR is unset or auto), so an exec-tier: strong item is held unless this session's own model is confirmed strong; Auto is never treated as strong."
	}
	return fmt.Sprintf("Strong tier: for work that requires strong tier, set the subagent to the configured strong-tier model %q (see Execution model selection in .cursor/references/cursor.md) and launch it; a CURSOR_MODEL_default of auto is the cell launch pin, not this session's model, and is not by itself a reason to hold. Keep the hold when the model that will run the work is unconfirmed, weaker, or an unconfirmed inherit.", id)
}

// Cursor authenticates through its own configuration. Preserve the composed
// role, roots and shim path, without passing Claude's endpoint/model overrides.
func cursorLaunchEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if key == "CLAUDE_CONFIG_DIR" || strings.HasPrefix(key, "ANTHROPIC_") || strings.HasPrefix(key, "CLAUDE_CODE_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// cursorConfigurationError refuses a Cursor route that would fall through to a
// different harness or borrow a Claude endpoint. Under a model policy, Cursor is
// governed only by the policy's cursor provider: a policy without one refuses, and
// no other provider may be named for it.
func cursorConfigurationError(kind, provider string, policy *ModelPolicy) error {
	if !houseMechanicsKind(kind) {
		return fmt.Errorf("cursor currently requires a house cell; %s is unsupported", kind)
	}
	if policy != nil {
		if !policy.HasCursorProvider() {
			return errNoCursorProvider()
		}
		if provider != "" && provider != "cursor" {
			return fmt.Errorf("cursor under a model policy uses only the policy's cursor provider; CELL_PROVIDER and --provider %s are unsupported", provider)
		}
		return nil
	}
	if provider != "" {
		return fmt.Errorf("cursor uses its own authentication; CELL_PROVIDER and --provider are unsupported")
	}
	return nil
}

// Source-checkout placement is not inherited by a git worktree when the files
// are uncommitted. Discovery must describe the workspace the role will execute in.
func (c *Cell) cursorSkillsDiscoverable() bool {
	for _, role := range c.Roles {
		if cursorWorkspaceError(roleStatePath(filepath.Join(c.Dir, "worktrees"), role), role) != nil {
			return false
		}
	}
	return len(c.Roles) > 0
}

// prepareCursorWorkspace verifies the installer placement in the actual role
// workspace. It never copies instructions or weakens/replaces user configuration.
func (c *Cell) prepareCursorWorkspace(role, wt string) error {
	if err := cursorWorkspaceError(wt, role); err != nil {
		forge := c.Forge
		if forge == "" {
			forge = "github"
		}
		quoted := bashQuote(wt)
		if runtime.GOOS == "windows" {
			quoted = "'" + strings.ReplaceAll(wt, "'", "''") + "'"
		}
		return fmt.Errorf("%w; install into the actual role workspace: deskinstall --harness cursor --forge %s --repo %s", err, forge, quoted)
	}
	if c.Cadence != nil {
		// Project permissions are workspace-relative too. Do not enable unattended
		// writes when local source-checkout denials disappeared in the worktree.
		source := filepath.Join(c.Repo, ".cursor", "cli.json")
		expected, err := os.ReadFile(source)
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("cannot read source Cursor project permissions: %w", err)
		}
		if err == nil {
			actual, readErr := os.ReadFile(filepath.Join(wt, ".cursor", "cli.json"))
			if readErr != nil || !bytes.Equal(expected, actual) {
				return fmt.Errorf("Cursor cadence requires the source project permissions from %s in %s unchanged; place or commit that config into the actual role workspace before retrying", source, filepath.Join(wt, ".cursor", "cli.json"))
			}
		}
	}
	return nil
}

func cursorWorkspaceError(wt, role string) error {
	role = normalizeRole(role)
	if !valueIn(role, knownRoles) {
		return fmt.Errorf("unknown Cursor role %q", role)
	}
	for _, rel := range []string{
		filepath.Join(".cursor", "skills", role, "SKILL.md"),
		filepath.Join(".cursor", "references", "cursor.md"),
		filepath.Join(".cursor", "references", "desk-shell.md"),
		filepath.Join(".cursor", "references", "tick-contract.md"),
	} {
		path := filepath.Join(wt, rel)
		if !isRegular(path) {
			return fmt.Errorf("Cursor workspace is missing required file %s", path)
		}
		if data, err := os.ReadFile(path); err != nil || len(bytes.TrimSpace(data)) == 0 {
			return fmt.Errorf("Cursor workspace required file is unreadable or empty: %s", path)
		}
	}
	agents, err := os.ReadFile(filepath.Join(wt, "AGENTS.md"))
	const begin, end = "<!-- assay:bindings:begin -->", "<!-- assay:bindings:end -->"
	text := string(agents)
	b, e := strings.Index(text, begin), strings.Index(text, end)
	if err != nil || strings.Count(text, begin) != 1 || strings.Count(text, end) != 1 || e <= b+len(begin) || strings.TrimSpace(text[b+len(begin):e]) == "" {
		return fmt.Errorf("Cursor workspace lacks complete Assay bindings in %s", filepath.Join(wt, "AGENTS.md"))
	}
	return nil
}

// Cursor's supported unattended route is print+force; force still honors explicit
// denials. Refuse older/unknown executables whose help does not state that rule.
// No --trust, sandbox override, config rewrite, or automatic MCP grant is added.
func cursorHeadlessPreflight(executable string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	help, err := exec.CommandContext(ctx, executable, "--help").Output()
	if err != nil {
		return fmt.Errorf("cannot verify Cursor unattended permission support: %w", err)
	}
	return cursorHeadlessHelpError(string(help))
}

func cursorHeadlessHelpError(help string) error {
	normalized := strings.Join(strings.Fields(help), " ")
	if !strings.Contains(normalized, "--print") || !strings.Contains(normalized, "--output-format") || !strings.Contains(normalized, "--force Force allow commands unless explicitly denied") {
		return fmt.Errorf("Cursor cadence requires agent --help to advertise print mode and --force honoring explicit denials; this installed agent is unsupported")
	}
	return nil
}
