package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCLINonHelpParity compares the cellctl binary under test with transcripts captured from
// the PRE-migration Go binary (the commit recorded in the golden file), through the fixture
// world's DRY_RUN and file-only cells. It is deliberately not the shell parity script: that
// script defaults BOTH sides to the shell oracle, so a bare run proves nothing about the Go
// migration. Help output is excluded by design (help is generated from the command tree now);
// every case here is a non-help command whose stdout, stderr and exit code are contracts.
//
// Recording (only when the old binary is available) is explicit:
//
//	CELLCTL_GOLDEN_RECORD=/path/to/pre-migration/cellctl CELLCTL_GOLDEN_BASE=<sha> \
//	  go test ./cmd/cellctl -run '^TestCLINonHelpParity$'
//
// Cases whose behavior was deliberately changed are recorded here too and listed in
// deliberateDiffs with their reason; each is written up in the compatibility table
// (docs/cellctl-cli-compat.md), which TestCLICompatDoc requires, and a listed difference that
// stops differing fails this test, so the table cannot go stale in either direction.

const goldenPath = "testdata/cli-nonhelp-golden.json"

type goldenStep struct {
	env  []string
	args []string
}

type goldenCase struct {
	name   string
	policy bool // install the shipped example model policy first
	extra  string
	setup  func(t *testing.T, w *cliWorld)
	steps  []goldenStep
}

func st(args ...string) goldenStep { return goldenStep{args: args} }
func stEnv(env string, args ...string) goldenStep {
	return goldenStep{env: strings.Fields(env), args: args}
}

var dry = "DRY_RUN=1"

// goldenCases is the retained non-help surface. Names are stable keys in the golden file.
func goldenCases() []goldenCase {
	return []goldenCase{
		{name: "ls", steps: []goldenStep{st("ls")}},
		{name: "version-flag", steps: []goldenStep{st("--version")}},
		{name: "version-verb", steps: []goldenStep{st("version")}},
		{name: "unknown-verb", steps: []goldenStep{st("frobnicate")}},
		{name: "missing-cell", steps: []goldenStep{st("desk"), st("show"), st("status"), st("up"), st("down"), st("set"), st("cadence")}},
		{name: "unknown-cell", steps: []goldenStep{st("show", "nope"), st("status", "nope"), stEnv(dry, "desk", "nope", "worker-desk")}},
		{name: "status", steps: []goldenStep{st("status", "example"), st("status", "scrub")}},
		{name: "deskd-needs-attended", steps: []goldenStep{
			st("deskd", "example"),
			st("--cells-root", "<ROOT>/cells", "deskd", "example"),
			st("--cells-root", "relative", "deskd", "example"),
		}},
		{name: "show", steps: []goldenStep{
			st("show", "example"),
			st("show", "example", "--model", "opus"),
			st("show", "example", "--harness", "codex", "--cockpit", "tmux"),
			st("show", "example", "--provider", "kimi"),
			st("show", "example", "--kind", "house"),
			st("show", "scrub"),
		}},
		{name: "show-refusals", steps: []goldenStep{
			st("show", "example", "--harness", "gemini"),
			st("show", "example", "--cockpit", "vim"),
			st("show", "example", "--kind", "bogus"),
			st("show", "example", "--model"),
			st("show", "example", "stray"),
		}},
		{name: "desk-house", extra: "DESK_MODEL_worker_desk=sonnet\nDESK_MODEL_the_desk=fable\nDESK_MODEL_DEFAULT=opus\n", steps: []goldenStep{
			stEnv(dry, "desk", "example", "worker-desk"),
			stEnv(dry, "desk", "example", "the-desk"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "haiku"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "-dash-leading"),
			stEnv(dry+" DESK_MODEL_OVERRIDE=envmodel", "desk", "example", "worker-desk"),
			stEnv(dry+" DESK_MODEL_OVERRIDE=envmodel", "desk", "example", "worker-desk", "--model", "flagmodel"),
			stEnv(dry, "desk", "example", "worker-desk", "--provider", "kimi"),
			stEnv(dry, "desk", "example", "worker-desk", "--provider", "glm", "--model", "glm-x"),
			stEnv(dry, "desk", "example", "worker-desk", "--harness", "codex"),
			stEnv(dry, "desk", "example", "worker-desk", "--cockpit", "tmux"),
			stEnv(dry, "desk", "example", "worker-desk", "--cadence", "5m", "--tick-budget", "2m"),
			stEnv(dry, "desk", "example", "worker-desk", "--cadence", "off"),
			stEnv(dry, "desk", "example", "worker-desk", "<ROOT>/claude-config"),
			stEnv(dry, "desk", "example", "worker-desk", "--kind", "house"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "one", "--model", "two"),
		}},
		{name: "desk-refusals", steps: []goldenStep{
			st("desk", "example"),
			stEnv(dry, "desk", "example", "no-such-desk"),
			stEnv(dry, "desk", "example", "worker-desk", "--harness", "gemini"),
			stEnv(dry, "desk", "example", "worker-desk", "--cockpit", "vim"),
			stEnv(dry, "desk", "example", "worker-desk", "--kind", "bogus"),
			stEnv(dry, "desk", "example", "worker-desk", "--set"),
			stEnv(dry, "desk", "example", "worker-desk", "--model"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", ""),
			stEnv(dry, "desk", "example", "worker-desk", "--provider", "nosuchprovider"),
			stEnv(dry, "desk", "scrub", "worker-desk", "--provider", "kimi"),
			stEnv(dry, "desk", "scrub", "worker-desk", "<ROOT>/claude-config"),
			stEnv(dry, "desk", "scrub", "not-enabled-role"),
		}},
		{name: "desk-set-round-trip", steps: []goldenStep{
			stEnv(dry, "desk", "example", "worker-desk", "--model", "persisted", "--set"),
			st("show", "example"),
			stEnv(dry, "desk", "example", "worker-desk"),
			stEnv(dry, "desk", "example", "worker-desk", "--harness", "codex", "--model", "cx", "--set"),
			st("show", "example"),
		}},
		{name: "desk-scrubbed", steps: []goldenStep{
			stEnv(dry, "desk", "scrub", "the-desk"),
			stEnv(dry, "desk", "scrub", "worker-desk", "--model", "sonnet"),
			stEnv(dry, "desk", "scrub", "worker-desk", "--harness", "codex"),
		}},
		{name: "desk-policy", policy: true, steps: []goldenStep{
			stEnv(dry, "desk", "example", "review-desk"),
			stEnv(dry, "desk", "example", "worker-desk"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "glm-5.3-flash[1m]"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "x", "--set"),
			stEnv(dry, "desk", "example", "intake-desk"),
			st("show", "example"),
		}},
		{name: "up", steps: []goldenStep{
			stEnv(dry, "up", "example"),
			stEnv(dry, "up", "example", "--no-the-desk"),
			stEnv(dry, "up", "example", "--no-attach", "--model", "haiku"),
			stEnv(dry, "up", "example", "--cockpit", "tmux"),
			stEnv(dry, "up", "example", "--provider", "kimi", "--harness", "codex"),
			stEnv(dry, "up", "example", "--automate", "daily"),
			stEnv(dry, "up", "example", "--harness", "gemini"),
			stEnv(dry, "up", "example", "--cockpit", "vim"),
			stEnv(dry, "up", "example", "--set"),
			stEnv(dry, "up", "scrub"),
		}},
		{name: "down", steps: []goldenStep{
			stEnv(dry, "down", "example"),
			stEnv(dry, "down", "example", "--keep-deskd"),
			stEnv(dry, "down", "example", "--cockpit", "tmux"),
			stEnv(dry, "down", "example", "--cockpit", "vim"),
			stEnv(dry, "down", "scrub", "--keep-deskd"),
		}},
		{name: "set", steps: []goldenStep{
			st("set", "example", "DESK_MODEL_DEFAULT=opus"),
			st("set", "example", "DESK_MODEL_DEFAULT=sonnet", "CELL_COCKPIT=tmux"),
			st("show", "example"),
			st("set", "example", "worker-desk", "--model", "haiku"),
			st("set", "example", "worker-desk", "--harness", "codex", "--model", "gpt-x"),
			st("set", "example", "--cockpit", "tmux", "--provider", "kimi"),
			st("set", "example", "--harness", "codex"),
			st("show", "example"),
			st("set", "example", "NOT_A_KNOWN_KEY=1"),
			st("set", "example", "NOT_A_KNOWN_KEY=1", "--force"),
			st("show", "example"),
		}},
		{name: "set-refusals", steps: []goldenStep{
			st("set", "example"),
			st("set", "example", "worker-desk"),
			st("set", "example", "worker-desk", "--model", "m", "A=b"),
			st("set", "example", "worker-desk", "the-desk", "--model", "m"),
			st("set", "example", "--model", "m"),
			st("set", "example", "notakv"),
			st("set", "example", "--kind", "bogus"),
			st("set", "example", "--cockpit", "vim"),
			st("set", "example", "worker-desk", "--harness", "gemini", "--model", "m"),
			st("set", "example", "--harness"),
		}},
		{name: "new-house", steps: []goldenStep{
			st("new", "fresh", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo"),
			st("show", "fresh"),
			st("new", "fresh", "--kind", "house", "--repo", "<ROOT>/repo"),
			st("ls"),
		}},
		{name: "new-refusals", steps: []goldenStep{
			st("new"),
			st("new", "x", "--kind", "bogus"),
			st("new", "x", "extra"),
			st("new", "x", "--kind", "scrubbed"),
			st("new", "x", "--kind", "scrubbed", "--repo", "<ROOT>/repo"),
			st("new", "x", "--kind", "scrubbed", "--repo", "<ROOT>/repo", "--repo-slug", "bad slug"),
			st("new", "x", "--kind", "container"),
			st("new", "x", "--container-config", "<ROOT>/none.json"),
			st("new", "x", "--forge", "bogus"),
		}},
		{name: "check", setup: func(t *testing.T, w *cliWorld) {
			// The recorded scrubbed check reports a mode violation. MkdirAll
			// honors umask, so establish this negative control explicitly.
			if err := os.Chmod(filepath.Join(w.cellsRoot, "scrub", "home", ".config", "assay"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, steps: []goldenStep{st("check", "example"), st("check", "example", "<ROOT>/claude-config"), st("check", "scrub")}},
		{name: "cadence", steps: []goldenStep{
			st("cadence", "example", "status"),
			st("cadence", "example", "stop", "worker-desk"),
			st("cadence", "example", "status", "worker-desk"),
			st("cadence", "example", "resume", "worker-desk"),
			st("cadence", "example", "recover", "worker-desk"),
			st("cadence", "example", "recover", "worker-desk", "--confirm-stopped"),
			st("cadence", "example", "status", "no-role"),
			st("cadence", "example", "bogus"),
			st("cadence", "example", "stop", "worker-desk", "--confirm-stopped"),
			st("cadence", "example"),
			st("cadence", "scrub", "status"),
		}},
		{name: "cache", steps: []goldenStep{
			st("cache", "example", "status"),
			st("cache", "example"),
			st("cache", "example", "recover", "--confirm-stopped"),
		}},
		// The space pin keeps `cache clean` independent of the runner's free disk (cacheSpacePin).
		{name: "cache-enabled", extra: "CELL_GO_CACHE=on\nCELL_GO_CACHE_ROOT=<ROOT>/gocache\n" + cacheSpacePin + "\n", steps: []goldenStep{
			st("cache", "example"),
			st("cache", "example", "bogus"),
			st("cache", "example", "recover"),
			st("cache", "example", "status"),
			st("cache", "example", "clean"),
			st("cache", "example", "recover", "--confirm-stopped"),
		}},
		{name: "comms", steps: []goldenStep{
			st("comms", "example", "check"),
			st("comms", "example"),
			st("comms", "example", "bogus"),
			st("comms", "example", "recover"),
		}},
		{name: "scratch", steps: []goldenStep{
			st("scratch", "example"),
			st("scratch", "example", "bogus"),
			st("scratch", "example", "sweep"),
			st("scratch", "example", "sweep", "extra"),
			st("scratch", "example", "inventory"),
			st("scratch", "example", "inventory", "--path", "<ROOT>/nowhere"),
			st("scratch", "example", "ack"),
			st("scratch", "example", "run"),
			st("scratch", "example", "run", "--source", "<ROOT>/repo"),
			st("scratch", "example", "run", "--source", "<ROOT>/repo", "--", "true"),
			st("scratch", "example", "sweep", "--max-age", "bogus"),
			st("scratch", "example", "sweep", "--max-bytes", "-1"),
		}},
		{name: "providers", steps: []goldenStep{
			st("providers"),
			st("providers", "init"),
			st("providers", "init"),
			st("providers", "bogus"),
		}},
		{name: "internal-entrypoints", steps: []goldenStep{
			st("container-run"),
			st("container-run", "example", "worker-desk", "claude", "m"),
			st("cache-run"),
			st("model-policy"),
			st("model-policy", "hook", "relative", "worker-desk", "anthropic", "", "claude", "abc"),
			st("model-policy", "hook", "<ROOT>/cells/example", "worker-desk", "anthropic", "", "claude", ""),
			st("model-policy", "hook", "<ROOT>/cells/example", "worker-desk", "anthropic", "", "claude", "abc"),
			st("cache-run", "true"),
			st("cache-run", "sh", "-c", "exit 7"),
		}},
		{name: "completion-entrypoints", steps: []goldenStep{
			st("__complete", "desk", "x"),
			st("__completeNoDesc", "desk"),
			st("--cells-root", "<ROOT>/cells", "__complete", "x"),
		}},
		{name: "flags-before-positionals", steps: []goldenStep{
			st("scratch", "example", "--apply", "sweep"),
			st("cadence", "example", "--confirm-stopped", "recover", "worker-desk"),
			stEnv(dry, "desk", "example", "--model", "early", "worker-desk"),
			st("show", "--harness", "codex", "example"),
		}},
		{name: "single-dash-outside-scratch", steps: []goldenStep{
			stEnv(dry, "desk", "example", "worker-desk", "-model", "dash"),
			st("show", "example", "-harness", "codex"),
			st("-version"),
			st("version", "extra"),
		}},
		{name: "cells-root-spellings", steps: []goldenStep{
			st("--cells-root=<ROOT>/cells", "ls"),
			st("-cells-root", "<ROOT>/cells", "ls"),
			st("--cells-root=<ROOT>/cells", "cache-run", "true"),
			st("--cells-root=<ROOT>/cells", "model-policy", "hook", "relative", "worker-desk", "anthropic", "", "claude", "abc"),
			st("-cells-root", "relative", "model-policy", "hook", "a", "b", "c", "d", "e", "f"),
		}},
		{name: "refusal-order", steps: []goldenStep{
			stEnv(dry, "desk", "example", "badrole", "--model", ""),
		}},
		// The old parser read the first --kind of desk, up and show by scanning the whole line
		// before its flag loop, so a --kind in another flag's value position was still the kind,
		// and a later --kind was skipped unread even with no value after it.
		{name: "kind-whole-line", steps: []goldenStep{
			stEnv(dry, "desk", "example", "worker-desk", "--kind", "house", "--kind"),
			stEnv(dry, "up", "example", "--kind", "house", "--kind"),
			st("show", "example", "--kind", "house", "--kind"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "--kind"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "--kind", "bogus"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "--kind", "scrubbed", "<ROOT>/claude-config"),
			stEnv(dry, "desk", "scrub", "worker-desk", "--model", "--kind", "house", "<ROOT>/claude-config"),
			stEnv(dry, "up", "example", "--model", "--kind"),
			stEnv(dry, "up", "example", "--provider", "--kind"),
			stEnv(dry, "up", "scrub", "--provider", "--kind", "house", "<ROOT>/claude-config"),
			st("show", "example", "--model", "--kind"),
			st("show", "example", "--provider", "--kind"),
			st("show", "example", "--provider", "--kind", "house"),
			st("show", "scrub", "--kind", "house", "--kind", "--kind"),
		}},
		// The old pre-scan read only the separate `--kind <k>`; a `--kind=<k>` word was the flag
		// parser's alone, so in another flag's value position it was that flag's value and after a
		// bare `--` it was a positional (the old parser refused the `--`; decision entry 4 accepts
		// it, so that line is refused by the scrubbed cell instead, still exit 3 and not re-kinded).
		{name: "kind-equals-value-position", steps: []goldenStep{
			stEnv(dry, "desk", "scrub", "worker-desk", "--model", "--kind=house", "<ROOT>/claude-config"),
			stEnv(dry, "up", "scrub", "--provider", "--kind=house"),
			stEnv(dry, "desk", "scrub", "worker-desk", "--", "--kind=house", "<ROOT>/claude-config"),
			stEnv(dry, "desk", "example", "worker-desk", "--model", "--kind=bogus"),
		}},
		// The separate `--kind <k>` after a bare `--` was refused with the `--` itself; decision
		// entry 4 accepts the `--`, and the words after it are operands, so the line is refused by
		// the scrubbed cell, still exit 3 and not re-kinded. Ahead of the `--` the word kinds the
		// cell as it always did (the old parser refused the `--`, so that line runs only now).
		{name: "kind-after-terminator", steps: []goldenStep{
			stEnv(dry, "desk", "scrub", "worker-desk", "--", "--kind", "house", "<ROOT>/claude-config"),
			stEnv(dry, "up", "scrub", "--", "--kind", "house", "<ROOT>/claude-config"),
			stEnv(dry, "desk", "scrub", "worker-desk", "--kind", "house", "--", "<ROOT>/claude-config"),
		}},
		// new read most values with a helper that took a missing trailing value as empty.
		{name: "new-trailing-value", steps: []goldenStep{
			st("new", "f1", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--forge"),
			st("new", "f2", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--port"),
			st("show", "f2"),
			st("new", "f3", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--roles"),
			st("new", "f4", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--orgs"),
			st("new", "f5", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--cells-yaml"),
			st("new", "f6", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--launcher"),
			st("new", "f7", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--repo-slug"),
			st("new", "f8", "--kind", "house", "--repo", "<ROOT>/repo", "--roots"),
			st("new", "f9", "--forge"),
			st("new", "f10", "--kind"),
			st("new", "f11", "--kind", "house", "--repo", "<ROOT>/repo", "--roots", "o/r=<ROOT>/repo", "--repo", "--forge"),
			st("ls"),
		}},
		{name: "scratch-terminator", steps: []goldenStep{
			st("scratch", "--", "example", "sweep"),
			st("scratch", "--", "example"),
		}},
		{name: "cells-root", steps: []goldenStep{
			st("--cells-root", "<ROOT>/cells", "ls"),
			st("--cells-root", "relative", "ls"),
			st("--cells-root", "<ROOT>/cells"),
			st("--cells-root"),
			st("--cells-root", "<ROOT>/other", "ls"),
			st("--cells-root", "<ROOT>/cells", "show", "example"),
		}},
	}
}

type goldenFile struct {
	BaseSHA string              `json:"base_sha"`
	Note    string              `json:"note"`
	Cases   map[string][]cliRun `json:"cases"`
}

// runGoldenCase executes one case against bin in a fresh world and returns normalized results.
func runGoldenCase(t *testing.T, bin string, c goldenCase) []cliRun {
	t.Helper()
	extra := c.extra
	w := newCLIWorld(t, "")
	extra = strings.ReplaceAll(extra, "<ROOT>", w.root)
	if extra != "" {
		w.writeHouseEnv(t, extra)
	}
	if c.policy {
		w.installPolicy(t)
	}
	if c.setup != nil {
		c.setup(t, w)
	}
	var out []cliRun
	for _, s := range c.steps {
		args := make([]string, len(s.args))
		for i, a := range s.args {
			args[i] = strings.ReplaceAll(a, "<ROOT>", w.root)
		}
		env := make([]string, len(s.env))
		for i, e := range s.env {
			env[i] = strings.ReplaceAll(e, "<ROOT>", w.root)
		}
		r := w.runBin(t, bin, env, args...)
		r.Args = append([]string(nil), s.args...)
		if len(s.env) > 0 {
			r.Args = append([]string{"env:" + strings.Join(s.env, ",")}, r.Args...)
		}
		r.Stdout, r.Stderr = w.norm(r.Stdout), w.norm(r.Stderr)
		out = append(out, r)
	}
	return out
}

// deliberateDiff is one reviewed difference from the pre-migration transcript: the new exit code
// and the exact new stderr (stdout is still required to match). The reason is the compatibility
// report's row (docs/cellctl-cli-compat.md); an entry that stops differing is itself a failure.
//
// A line the old binary refused and the new one runs has output of its own, so such an entry
// names fragments instead: stdoutHas replaces the stdout-must-match rule, and stderrHas replaces
// the exact-stderr rule (the roster echo is in it, and is world-specific).
//
// stdoutReplace returns old/new PAIRS (any even count), applied in order to the old stdout;
// stderrAppend is text the new binary prints after the whole old stderr.
type deliberateDiff struct {
	code          int
	stderrReplace []string
	stderrAppend  string
	stdoutReplace func() []string
	stderr        string
	why           string
	stdoutHas     []string
	stderrHas     []string
}

const (
	whyNoEcho     = "help, --version, version and parse failures print no roster echo: nothing acts, so there is no effective configuration to show"
	whyParseText  = "a malformed command line is now refused by the parser with its own wording and the usage exit (3)"
	whyShape      = "refused as before (exit 3, nothing run), by the shape check in the parser's words and without the roster echo"
	whyHookBlocks = "a refused line that names the model-policy hook exits with the hook's blocking 2, where the legacy unknown-verb exit 3 was non-blocking"
	echoFragment  = "assay-config:"
)

const whyNoDeskdPane = "#2881: a house cell with no deskd opens no placeholder 'cell' window; the one-line note goes to up's stderr"

func noDeskdNote(cell string) string {
	return "[cell] " + cell + " is a house cell with no deskd (DESKD=1 in cell.env to stand one)\n"
}

// noDeskdPane is the dry-run line the pre-migration binary printed for the placeholder window.
func noDeskdPane(cell string) string {
	return "[dry-run] cell: echo '" + strings.TrimSuffix(noDeskdNote(cell), "\n") + "'\n"
}

func noDeskdDiff(cell string) deliberateDiff {
	return deliberateDiff{code: 0, stdoutReplace: func() []string { return []string{noDeskdPane(cell), ""} },
		stderrAppend: noDeskdNote(cell), why: whyNoDeskdPane}
}

const whyLabels = "#6127: a house cell's install ensures the forge label set and check reports it; with no roster role bound in the fixture world, new prints NOT ENSURED with its finish command and check adds one could-not-check row"

// labelExpectation is shared by the frozen shell oracle and pre-migration Go
// transcript adapters. It is expected output, independent of the implementation.
func labelExpectation(name, repo string) string {
	b, err := os.ReadFile(filepath.Join("../../../cellctl/testdata/parity", name+".txt"))
	if err != nil {
		panic(err)
	}
	return strings.ReplaceAll(string(b), "<repo>", repo)
}

// labelsNotEnsured is the line `new --kind house` adds after the scaffold line on
// the fixture world, whose cell roster binds no role yet.
func labelsNotEnsured(repo string) string {
	return labelExpectation("labels-new", repo)
}

func labelsNewDiff(cell string) deliberateDiff {
	scaffolded := "[new] scaffolded <ROOT>/cells/" + cell + " (house cell) — cellctl check " + cell + ", then cellctl desk " + cell + " <role>\n"
	return deliberateDiff{code: 0, stdoutReplace: func() []string { return []string{scaffolded, scaffolded + labelsNotEnsured("o/r")} },
		stderrReplace: []string{"", ""}, why: whyLabels}
}

func labelsCheckDiff() deliberateDiff {
	return deliberateDiff{code: 1, stdoutReplace: func() []string {
		// The map is initialized in every helper subprocess too, from arbitrary cwd.
		// Read shared fixture bytes only when the transcript comparison needs them.
		row := "  MISS  root example-org/example-repo carries docs/streams/\n"
		return []string{row, row + labelExpectation("labels-check", "")}
	}, stderrReplace: []string{"", ""}, why: whyLabels}
}

const whyIntakePin = "a freshly scaffolded cell pins the intake role to a strong tier (DESK_MODEL_intake_desk=opus), so show reports that one role line from the new pin instead of the default"

func intakePinShowDiff() deliberateDiff {
	return deliberateDiff{code: 0, stdoutReplace: func() []string {
		return []string{"[show] model intake-desk=sonnet (cell.env DESK_MODEL_DEFAULT)\n", "[show] model intake-desk=opus (cell.env DESK_MODEL_intake_desk)\n"}
	}, stderrReplace: []string{"", ""}, why: whyIntakePin}
}

func unknownCmd(name string) string {
	return shapeErr("unknown command \"" + name + "\" for \"cellctl\"")
}

func shapeErr(msg string) string { return "cellctl: " + msg + "\nRun 'cellctl --help' for usage.\n" }

var deliberateDiffs = map[string]deliberateDiff{
	// #6127: the house install's labels step and check's labels row.
	"check/0":              labelsCheckDiff(),
	"check/1":              labelsCheckDiff(),
	"new-house/0":          labelsNewDiff("fresh"),
	"new-trailing-value/0": labelsNewDiff("f1"),
	"new-trailing-value/1": labelsNewDiff("f2"),
	"new-trailing-value/3": labelsNewDiff("f3"),
	"new-trailing-value/4": labelsNewDiff("f4"),
	"new-trailing-value/5": labelsNewDiff("f5"),

	// A new house cell pins the intake role to a strong tier, so `show` on a
	// freshly scaffolded cell reports it. Every other byte and all stderr still must match.
	"new-house/1":          intakePinShowDiff(),
	"new-trailing-value/2": intakePinShowDiff(),

	"check/2": {code: 1, stdoutReplace: func() []string {
		return []string{"cockpit: herdr (auto: on PATH)", "cockpit: tmux (scrubbed auto: private socket)"}
	}, stderrReplace: []string{"", ""}, why: "scrubbed display support: check reports the actual private tmux process surface unless Herdr is explicitly selected; all other bytes remain equal"},

	// #2696 deliberately replaces the implicit Codex cadence and adds native
	// admission. Retain the original transcript and compare all other bytes.
	"desk-house/8": {code: 0, stdoutReplace: func() []string {
		return []string{"[cadence] interval=5m0s budget=20m0s owner=cellctl (planned; not armed)\n", ""}
	}, stderrReplace: []string{"", ""}, why: "#2696: Codex desks default to interactive native Goals"},
	"desk-policy/4": {code: 0, stdoutReplace: func() []string {
		return []string{"[cadence] interval=5m0s budget=20m0s owner=cellctl (planned; not armed)\n", ""}
	}, stderrReplace: []string{"", ""}, why: "#2696: Codex desks default to interactive native Goals"},
	"desk-set-round-trip/3": {code: 0, stdoutReplace: func() []string {
		return []string{"[cadence] interval=5m0s budget=20m0s owner=cellctl (planned; not armed)\n", ""}
	}, stderrReplace: []string{"", ""}, why: "#2696: dry-run persistence retains the interactive default"},
	"up/4": {code: 0, stdoutReplace: func() []string {
		return []string{" --cadence '5m0s' --tick-budget '20m0s'", "", noDeskdPane("example"), ""}
	}, stderrAppend: noDeskdNote("example"), why: "#2696: up commands retain the interactive default; " + whyNoDeskdPane},

	// #2881: a house cell with no deskd opens only its role windows; the note moves to stderr.
	"up/0":              noDeskdDiff("example"),
	"up/1":              noDeskdDiff("example"),
	"up/2":              noDeskdDiff("example"),
	"up/3":              noDeskdDiff("example"),
	"kind-whole-line/1": noDeskdDiff("example"),
	"kind-whole-line/9": noDeskdDiff("scrub"),
	"desk-scrubbed/2": {code: 0, stdoutReplace: func() []string {
		return []string{"--sandbox danger-full-access", "--sandbox workspace-write", bashQuote(`Invoke the "assay:worker-desk" skill now.`), bashQuote(codexStandingPrompt("worker-desk", codexSupervisionPrompt(`Invoke the "assay:worker-desk" skill now.`+codexStampPrompt)))}
	}, stderrReplace: []string{"", ""}, why: "#2696, #3324, #6706: scrubbed Codex argv uses workspace-write and carries native admission, the mode-split stamp reminder and shared supervision guidance; all other bytes remain equal"},

	// Maintenance adds wipe to cache diagnostics; all other transcript bytes stay identical.
	"cache-enabled/0": {code: 3, why: "cache wipe is now supported", stderrReplace: []string{"status|clean|recover", "status|clean|wipe|recover"}},
	"cache-enabled/1": {code: 3, why: "cache wipe is now supported", stderrReplace: []string{"status|clean|recover", "status|clean|wipe|recover"}},
	"cache-enabled/2": {code: 3, why: "cache wipe is now supported", stderrReplace: []string{"status|clean|recover", "status|clean|wipe|recover"}},
	// #2879 records the compiler-cache trim age in the policy and the trimmed
	// entries and bytes in every report; the policy also carries the consumers'
	// GOFLAGS (-trimpath by default) and, since #7275, the managed GOTMPDIR
	// opt-in; all other transcript bytes stay identical. The policy's budget and floor
	// read the fixture's pins (cacheSpacePin): test hermeticity, not a product change.
	"cache-enabled/3": {code: 6, stdoutReplace: cacheEnabledFields, stderrReplace: []string{"cellctl cache <cell> status", "cellctl cache example status"}, why: "#2879: reports carry the build trim age and trimmed bytes; the command in a storage refusal names the cell; " + whySpacePin},
	"cache-enabled/4": {code: 0, stdoutReplace: cacheEnabledFields, stderrReplace: []string{"", ""}, why: "#2879: reports carry the build trim age and trimmed bytes; " + whySpacePin},
	"version-flag/0":  {code: 0, stderr: "", why: whyNoEcho},
	"version-verb/0":  {code: 0, stderr: "", why: whyNoEcho},
	"unknown-verb/0":  {code: 3, stderr: "cellctl: unknown command \"frobnicate\" for \"cellctl\"\nRun 'cellctl --help' for usage.\n", why: whyParseText},
	"show-refusals/3": {code: 3, stderr: "cellctl: flag needs an argument: --model\nRun 'cellctl --help' for usage.\n", why: whyParseText},
	"desk-refusals/6": {code: 3, stderr: "cellctl: flag needs an argument: --model\nRun 'cellctl --help' for usage.\n", why: whyParseText},
	"set-refusals/9":  {code: 3, stderr: "cellctl: flag needs an argument: --harness\nRun 'cellctl --help' for usage.\n", why: whyParseText},
	"scratch/10":      {code: 3, stderr: "cellctl: invalid argument \"bogus\" for \"--max-age\" flag: time: invalid duration \"bogus\"\nRun 'cellctl --help' for usage.\n", why: whyParseText + "; scratch's old flag-package exit 2 becomes 3"},
	"cells-root/3":    {code: 3, stderr: "cellctl: flag needs an argument: --cells-root\nRun 'cellctl --help' for usage.\n", why: whyParseText},

	// A bare `--` is accepted (decision entry 4), so the --kind=house after it is a positional and
	// the scrubbed cell refuses the host config directory: exit 3, nothing run, not re-kinded, where
	// the old parser refused the `--` itself.
	"kind-equals-value-position/2": {code: 3, why: "a bare `--` is accepted (decision entry 4); the --kind= word after it is a positional, never the kind",
		stderrHas: []string{echoFragment, "cellctl: scrubbed desks do not accept a host config directory or a provider"}},

	// The same for the separate `--kind <k>` after the `--`: an operand, so the scrubbed cell refuses
	// the host config directory (exit 3, nothing run, not re-kinded). Ahead of the `--` the separate
	// word is the kind, as it always was; only the `--` after it is new (decision entry 4).
	"kind-after-terminator/0": {code: 3, why: "a bare `--` is accepted (decision entry 4); the --kind word after it is an operand, never the kind",
		stderrHas: []string{echoFragment, "cellctl: scrubbed desks do not accept a host config directory or a provider"}},
	"kind-after-terminator/1": {code: 3, why: "a bare `--` is accepted (decision entry 4); the --kind word after it is an operand, never the kind",
		stderrHas: []string{echoFragment, "cellctl: scrubbed desks do not accept a host config directory or a provider"}},
	"kind-after-terminator/2": {code: 0, why: "a bare `--` is accepted (decision entry 4); a --kind ahead of it kinds the cell as before",
		stdoutHas: []string{"[dry-run] cell=scrub kind=house (override) role=worker-desk", "cfg=<ROOT>/claude-config"},
		stderrHas: []string{echoFragment}},

	// The hidden completion entrypoints refuse like any unknown command.
	"completion-entrypoints/0": {code: 3, stderr: unknownCmd("__complete"), why: whyParseText},
	"completion-entrypoints/1": {code: 3, stderr: unknownCmd("__completeNoDesc"), why: whyParseText},
	"completion-entrypoints/2": {code: 3, stderr: unknownCmd("__complete"), why: whyParseText},

	// Shapes the legacy parser refused and the shape check (shape.go) refuses again, before
	// anything parses: the same exit 3 with nothing run, in the parser's words and without the
	// roster echo. The verb-position lines are unknown verbs (decision entry 2); the wording of the
	// others is the change the compatibility report's "Refused shapes" section sets out.
	"flags-before-positionals/0": {code: 3, stderr: shapeErr(`scratch: flag "--apply" comes before the command's positional arguments; flags follow them`), why: whyShape},
	"flags-before-positionals/1": {code: 3, stderr: shapeErr(`cadence: flag "--confirm-stopped" comes before the command's positional arguments; flags follow them`), why: whyShape},
	"flags-before-positionals/2": {code: 3, stderr: shapeErr(`desk: flag "--model" comes before the command's positional arguments; flags follow them`), why: whyShape},
	"flags-before-positionals/3": {code: 3, stderr: shapeErr(`show: flag "--harness" comes before the command's positional arguments; flags follow them`), why: whyShape},

	"single-dash-outside-scratch/0": {code: 3, stderr: shapeErr(`desk: single-dash flag "-model" (only scratch takes that spelling; write --model)`), why: whyShape},
	"single-dash-outside-scratch/1": {code: 3, stderr: shapeErr(`show: single-dash flag "-harness" (only scratch takes that spelling; write --harness)`), why: whyShape},
	"single-dash-outside-scratch/2": {code: 3, stderr: unknownCmd("-version"), why: whyParseText},
	"single-dash-outside-scratch/3": {code: 3, stderr: shapeErr(`unknown command "extra" for "cellctl version"`), why: whyParseText},

	"cells-root-spellings/0": {code: 3, stderr: unknownCmd("--cells-root=<ROOT>/cells"), why: whyParseText},
	"cells-root-spellings/1": {code: 3, stderr: unknownCmd("-cells-root"), why: whyParseText},
	"cells-root-spellings/2": {code: 3, stderr: unknownCmd("--cells-root=<ROOT>/cells"), why: whyParseText},
	"cells-root-spellings/3": {code: 2, stderr: unknownCmd("--cells-root=<ROOT>/cells"), why: whyParseText + "; " + whyHookBlocks},
	"cells-root-spellings/4": {code: 2, stderr: unknownCmd("-cells-root"), why: whyParseText + "; " + whyHookBlocks},

	// #5877 adds the peer kind, so every refusal that lists the kinds names it; all other
	// transcript bytes stay identical.
	"show-refusals/2":       peerKindDiff(kindListOld, kindListNew),
	"desk-refusals/4":       peerKindDiff(kindListOld, kindListNew),
	"set-refusals/6":        peerKindDiff(kindListOld, kindListNew),
	"kind-whole-line/4":     peerKindDiff(kindListOld, kindListNew),
	"kind-whole-line/3":     peerKindDiff(kindNeedsOld, kindNeedsNew),
	"kind-whole-line/7":     peerKindDiff(kindNeedsOld, kindNeedsNew),
	"kind-whole-line/8":     peerKindDiff(kindNeedsOld, kindNeedsNew),
	"kind-whole-line/10":    peerKindDiff(kindNeedsOld, kindNeedsNew),
	"kind-whole-line/11":    peerKindDiff(kindNeedsOld, kindNeedsNew),
	"new-refusals/1":        peerKindDiff(kindProseOld, kindProseNew),
	"new-trailing-value/10": peerKindDiff(kindProseOld, kindProseNew),
}

const (
	kindListOld  = "k8s|house|container|scrubbed, got"
	kindListNew  = "k8s|house|container|scrubbed|peer, got"
	kindNeedsOld = "(k8s|house|container|scrubbed)"
	kindNeedsNew = "(k8s|house|container|scrubbed|peer)"
	kindProseOld = "k8s, house, container or scrubbed, got"
	kindProseNew = "k8s, house, container, scrubbed or peer, got"
)

// peerKindDiff is the #5877 refusal-text change: the kind list gains peer, exit 3 unchanged.
func peerKindDiff(from, to string) deliberateDiff {
	return deliberateDiff{code: 3, stderrReplace: []string{from, to}, why: "#5877: the kind list gains peer"}
}

// cacheTrimFields is the #2879 report change, plus the policy's default GOFLAGS and managed
// GOTMPDIR (#7275), as old/new replacement pairs.
func cacheTrimFields() []string {
	return []string{
		`"minimum_free_bytes":10737418240}`, `"minimum_free_bytes":10737418240,"build_max_age_seconds":86400,"goflags":"-trimpath","gotmpdir":true}`,
		`"reclaimed_logical_bytes":0,`, `"reclaimed_logical_bytes":0,"trimmed_build_entries":0,"trimmed_build_bytes":0,`,
	}
}

// cacheSpacePin is what every golden case that turns the managed cache on pins in its
// cell.env, as the cache package's own tests do: the free-space floor and the budget. A
// `cache clean` defers (exit 6, storage-deferred) on a host with less free disk than the
// floor (10 GiB by default), and its report adds a launch_shortfall on a host with less than
// the floor plus a quarter of the budget (2 GiB more by default). Left at the defaults, the
// transcript would depend on the runner's disk rather than on the binary under test; pinned,
// the margin is 256 KiB.
const cacheSpacePin = "CELL_GO_CACHE_MIN_FREE=0\nCELL_GO_CACHE_BYTES=1048576"

// cacheSpaceKeys are the cell.env keys cacheSpacePin must set.
var cacheSpaceKeys = []string{"CELL_GO_CACHE_MIN_FREE=", "CELL_GO_CACHE_BYTES="}

const whySpacePin = "test hermeticity, not a product difference: the fixture pins the free-space floor (0) and the budget (1048576), so the policy reports those"

// cacheEnabledFields is cacheTrimFields plus the one change the fixture's space pin makes:
// the policy reports the pinned budget and floor where the recording reported the defaults.
// That is test hermeticity, not a product difference; every other byte still must match.
func cacheEnabledFields() []string {
	return append(cacheTrimFields(),
		`"budget_bytes":8589934592,"minimum_free_bytes":10737418240,`, `"budget_bytes":1048576,"minimum_free_bytes":0,`)
}

// cacheSpaceUnpinned returns "case/step" for every golden step whose cell.env or step
// environment turns the managed cache on without pinning each of cacheSpaceKeys.
func cacheSpaceUnpinned(cases []goldenCase) []string {
	var out []string
	for _, c := range cases {
		extra := strings.Split(c.extra, "\n")
		for i, s := range c.steps {
			on, pinned := false, map[string]bool{}
			for _, kv := range append(append([]string(nil), extra...), s.env...) {
				on = on || kv == "CELL_GO_CACHE=on"
				for _, k := range cacheSpaceKeys {
					pinned[k] = pinned[k] || strings.HasPrefix(kv, k)
				}
			}
			if on && (!pinned[cacheSpaceKeys[0]] || !pinned[cacheSpaceKeys[1]]) {
				out = append(out, fmt.Sprintf("%s/%d", c.name, i))
			}
		}
	}
	return out
}

// regression: F-parity-floor-hermetic
func TestGoldenCacheSpacePinned(t *testing.T) {
	if bad := cacheSpaceUnpinned(goldenCases()); len(bad) > 0 {
		t.Errorf("golden steps turn CELL_GO_CACHE=on without pinning the free-space margin (%q): %v", cacheSpacePin, bad)
	}
}

// TestGoldenCacheSpaceGuardFires is the guard's positive control: planted cases that omit
// the pin, or half of it, in cell.env or in a step's environment are flagged; a pinned or
// cache-off case is not.
func TestGoldenCacheSpaceGuardFires(t *testing.T) {
	clean := []goldenStep{st("cache", "example", "clean")}
	planted := []goldenCase{
		{name: "no-pin", extra: "CELL_GO_CACHE=on\n", steps: clean},
		{name: "step-env", steps: []goldenStep{stEnv("CELL_GO_CACHE=on", "cache", "example", "clean")}},
		{name: "floor-only", extra: "CELL_GO_CACHE=on\nCELL_GO_CACHE_MIN_FREE=0\n", steps: clean},
		{name: "budget-only", extra: "CELL_GO_CACHE=on\nCELL_GO_CACHE_BYTES=1048576\n", steps: clean},
		{name: "pinned", extra: "CELL_GO_CACHE=on\n" + cacheSpacePin + "\n", steps: clean},
		{name: "off", steps: clean},
	}
	got := strings.Join(cacheSpaceUnpinned(planted), " ")
	if want := "no-pin/0 step-env/0 floor-only/0 budget-only/0"; got != want {
		t.Errorf("guard flagged %q, want %q", got, want)
	}
}

// diffHolds reports whether a listed difference still has exactly the recorded new shape.
func diffHolds(d deliberateDiff, got, old cliRun) bool {
	if got.Code != d.code {
		return false
	}
	if d.stdoutReplace != nil {
		pairs, want := d.stdoutReplace(), old.Stdout
		for i := 0; i+1 < len(pairs); i += 2 {
			want = strings.ReplaceAll(want, pairs[i], pairs[i+1])
		}
		if got.Stdout != want {
			return false
		}
	} else if d.stdoutHas == nil {
		if got.Stdout != old.Stdout {
			return false
		}
	} else {
		for _, f := range d.stdoutHas {
			if !strings.Contains(got.Stdout, f) {
				return false
			}
		}
	}
	if d.stderrReplace != nil || d.stderrAppend != "" {
		want := old.Stderr
		if d.stderrReplace != nil {
			want = strings.ReplaceAll(want, d.stderrReplace[0], d.stderrReplace[1])
		}
		return got.Stderr == want+d.stderrAppend
	}
	if d.stderrHas == nil {
		return got.Stderr == d.stderr
	}
	for _, f := range d.stderrHas {
		if !strings.Contains(got.Stderr, f) {
			return false
		}
	}
	return true
}

// regression: #2696
func TestCLINonHelpParity(t *testing.T) {
	cases := goldenCases()
	if rec := os.Getenv("CELLCTL_GOLDEN_RECORD"); rec != "" {
		g := goldenFile{
			BaseSHA: os.Getenv("CELLCTL_GOLDEN_BASE"),
			Note:    "Transcripts of the pre-migration Go cellctl at base_sha over the fixture world (cli_world_test.go). Regenerate only from that binary.",
			Cases:   map[string][]cliRun{},
		}
		for _, c := range cases {
			g.Cases[c.name] = runGoldenCase(t, rec, c)
		}
		raw, err := json.MarshalIndent(g, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Skipf("recorded %d cases from %s; not a comparison", len(cases), rec)
	}
	raw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("golden transcripts missing: %v", err)
	}
	var g goldenFile
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if g.BaseSHA == "" || len(g.Cases) == 0 {
		t.Fatal("golden file has no base_sha or no cases")
	}
	bin := cellctlBinary(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			want, ok := g.Cases[c.name]
			if !ok {
				t.Fatalf("case %s has no recorded transcript", c.name)
			}
			got := runGoldenCase(t, bin, c)
			got = append([]cliRun(nil), got...)
			want = append([]cliRun(nil), want...)
			for i := range got {
				got[i].Stdout, got[i].Stderr = hostNorm(got[i].Stdout), hostNorm(got[i].Stderr)
			}
			for i := range want {
				want[i].Stdout, want[i].Stderr = hostNorm(want[i].Stdout), hostNorm(want[i].Stderr)
			}
			if len(got) != len(want) {
				t.Fatalf("case %s: %d steps recorded, %d run", c.name, len(want), len(got))
			}
			for i := range want {
				key := fmt.Sprintf("%s/%d", c.name, i)
				if d, ok := deliberateDiffs[key]; ok {
					same := got[i].Code == want[i].Code && got[i].Stdout == want[i].Stdout && got[i].Stderr == want[i].Stderr
					if same {
						t.Errorf("%s is listed as a deliberate difference but matches the pre-migration transcript: drop the entry", key)
					}
					if !diffHolds(d, got[i], want[i]) {
						t.Errorf("%s %v: the deliberate difference (%s) no longer holds\n  exit   want %d got %d\n  stdout want %q got %q\n  stderr want %q\n         got  %q",
							key, want[i].Args, d.why, d.code, got[i].Code, want[i].Stdout, got[i].Stdout, d.stderr, got[i].Stderr)
					}
					continue
				}
				if got[i].Code != want[i].Code || got[i].Stdout != want[i].Stdout || got[i].Stderr != want[i].Stderr {
					t.Errorf("case %s step %d %v diverges from the pre-migration transcript (%s)\n"+
						"  exit   want %d got %d\n  stdout want %q\n         got  %q\n  stderr want %q\n         got  %q",
						c.name, i, want[i].Args, g.BaseSHA, want[i].Code, got[i].Code,
						want[i].Stdout, got[i].Stdout, want[i].Stderr, got[i].Stderr)
				}
			}
		})
	}
	if len(g.Cases) != len(cases) {
		t.Errorf("golden file holds %d cases, the table has %d: regenerate or remove the stale ones", len(g.Cases), len(cases))
	}
}
