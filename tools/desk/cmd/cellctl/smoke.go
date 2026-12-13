package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
)

const smokeUsage = "cellctl smoke <cell> [--harness <claude|codex>] [--model <m>]"

// cmdSmoke is a scrubbed-cell-only, one-shot, tool-free, READ-ONLY readiness probe — the same
// composed environment `desk` uses, a prompt that asks nothing of any tool, and a pass/fail on
// the harness's own literal answer.
//
// Never a Verify row on a live harness (every row runs a stub); this is what an operator runs by
// hand to prove a cell actually answers before trusting it with real work.
func cmdSmoke(cell string, v *cli.Values, extra []string) {
	c := loadCell(cell)
	if c.Kind != "scrubbed" {
		die("smoke is only defined for a scrubbed cell (kind=%s, got '%s')", c.Kind, cell)
	}
	if len(extra) > 0 {
		die("smoke: unexpected argument '%s'", extra[0])
	}
	needValue(v, "harness", "--harness needs a value (claude|codex)")
	needValue(v, "model", "--model needs a value")
	harness := c.Harness
	if h := v.String("harness"); v.IsSet("harness") {
		harness = h
	}
	modelOverride := v.String("model")
	if !valueIn(harness, harnessValues) {
		die("smoke: --harness must be claude or codex, got '%s'", harness)
	}
	provider := c.Env.Get("CELL_PROVIDER")
	var prov Provider
	if provider != "" {
		if harness != "claude" {
			die("smoke: providers require the claude harness")
		}
		prov = c.resolveProvider(provider)
	}
	model := modelOverride
	if model == "" && provider != "" {
		model = prov.Model
	}
	if model == "" {
		rm := c.resolveRoleModel("smoke", harness)
		if !rm.OK {
			die("smoke: %s — pass --model explicitly", rm.Src)
		}
		model = rm.Model
	}
	const prompt = "Reply with the single word READY and nothing else."
	session := c.Name + "-smoke-" + utcStamp()
	if harness == "codex" {
		session += "-codex"
	}
	env := c.scrubbedComposeEnv("smoke", harness, session)
	var argv []string
	if harness == "codex" {
		argv = []string{"codex", "exec", "--ephemeral", "--sandbox", "read-only", "--skip-git-repo-check", "-m", model, prompt}
	} else {
		argv = []string{"claude", "-p", "--model", model, prompt}
	}
	if c.Env.Get("DRY_RUN") == "1" {
		fmt.Printf("[dry-run] cell=%s kind=scrubbed smoke harness=%s model=%s\n", c.Name, harness, model)
		c.printPlan(env, c.Home, argv)
		return
	}
	if provider != "" {
		fmt.Printf("[smoke] resolved model=%s harness=%s base_url=%s (read-only, tool-free, one shot)\n", model, harness, prov.BaseURL)
	} else {
		fmt.Printf("[smoke] resolved model=%s harness=%s (read-only, tool-free, one shot)\n", model, harness)
	}
	isolated, err := c.scrubbedScope(c.Home).Command(argv)
	if err != nil {
		die("scrubbed smoke refused: %v", err)
	}
	cmd := exec.Command(isolated[0], isolated[1:]...)
	cmd.Dir = c.Home
	cmd.Env = env.Pairs
	if provider != "" {
		cmd.Env = scrubbedProviderEnv(cmd.Env, prov, model)
	}
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	rc := 0
	if err := cmd.Run(); err != nil {
		rc = exitStatus(err)
	}
	last := lastNonBlankLine(buf.String())
	if provider != "" {
		last = strings.ReplaceAll(last, prov.TokenVal, "<redacted>")
	}
	if rc == 0 && last == "READY" {
		fmt.Println("READY")
		return
	}
	fmt.Printf("smoke: not ready: %s\n", last)
	exitWith(1)
}

// lastNonBlankLine is the oracle's `awk 'NF{l=$0} END{print l}'` — the last line carrying a
// non-whitespace field, or "" when there is none.
func lastNonBlankLine(s string) string {
	last := ""
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			last = l
		}
	}
	return last
}

var _ = os.Stdout
