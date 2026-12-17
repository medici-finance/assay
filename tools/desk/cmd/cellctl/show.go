package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const showUsage = "cellctl show <cell> [--kind <k>] [--cockpit <c>] [--harness <h>] [--provider <p>] [--model <m>]"

// cmdShow is a READ: the EFFECTIVE value of every per-run choice, one greppable
// `[show] KEY=VALUE (source)` line each, where source is `flag` (given on this invocation),
// `cell.env` (the file's own line) or `default` (the compiled fallback) — plus one
// `[show] model <role>=<m> (source)` line per role, the same resolution a plain `desk` boot
// would make on the shown harness.
//
// It launches nothing and writes nothing. The same flags `desk`/`up` take are accepted so "what
// would THIS invocation resolve to" is answerable BEFORE booting it; a `--kind` the cell is not
// provisioned for refuses exactly as `desk` would.
func cmdShow(c *Cell, v *cli.Values, extra []string) {
	if len(extra) > 0 {
		die("show: unexpected argument '%s'", extra[0])
	}
	envfile := filepath.Join(c.Dir, "cell.env")

	needValue(v, "cockpit", "--cockpit needs a value ("+joinPipe(cockpitValues)+")")
	needValue(v, "harness", "--harness needs a value ("+joinPipe(harnessValues)+")")
	needValue(v, "provider", "--provider needs a value")
	needValue(v, "model", "--model needs a value")
	harnessFlag, cockpitFlag, providerFlag, modelFlag := v.String("harness"), v.String("cockpit"), v.String("provider"), v.String("model")
	if harnessFlag != "" && !valueIn(harnessFlag, harnessValues) {
		die("show: --harness must be one of %s, got '%s'", joinPipe(harnessValues), harnessFlag)
	}
	if cockpitFlag != "" && !valueIn(cockpitFlag, cockpitValues) {
		die("show: --cockpit must be one of %s, got '%s'", joinPipe(cockpitValues), cockpitFlag)
	}

	// showLine: source is flag > cell.env line > machine-wide defaults file > default.
	showLine := func(key, flag, eff string) {
		src := "default"
		switch {
		case flag != "":
			src = "flag"
		default:
			if _, ok := envFileValue(envfile, key); ok {
				src = "cell.env"
			} else if c.Env.Source(key) == layerDefaults {
				src = cellDefaultsFile
			} else if key == envAssayTelemetry && c.Env.Source(key) == layerProcess {
				src = layerProcess
			}
		}
		fmt.Printf("[show] %s=%s (%s)\n", key, eff, src)
	}

	policy, policyPath, err := c.cellModelPolicy()
	if err != nil {
		die("%s", err)
	}

	fmt.Printf("[show] cell=%s dir=%s\n", c.Name, c.Dir)
	if c.Env.IsSet(envAssayTelemetry) {
		showLine(envAssayTelemetry, "", c.telemetryValue())
	}
	// Surface the repair-admission opt-in whenever cell.env carries it, on or off, so `show`
	// answers "would a desk booted from this cell turn the dispatch gate on" the same way a
	// DRY_RUN boot would. "on" is what deskLaunch composes; anything else is identical absence
	// to the deskdispatch consumer.
	// The machine-wide defaults file can carry it too, and a launch composes it from there just
	// the same, so that source is named rather than left out.
	ra, inCellEnv := envFileValue(envfile, deskkit.EnvRepairAdmission)
	src := "cell.env"
	if !inCellEnv && c.Env.Source(deskkit.EnvRepairAdmission) == layerDefaults {
		ra, src = c.Env.Get(deskkit.EnvRepairAdmission), cellDefaultsFile
	}
	if inCellEnv || src == cellDefaultsFile {
		composed := "not composed — off/unset behaves identically to the deskdispatch gate"
		if strings.TrimSpace(ra) == "on" {
			composed = "composed into every desk launch"
		}
		fmt.Printf("[show] %s=%s (%s; %s)\n", deskkit.EnvRepairAdmission, ra, src, composed)
	}
	showLine("CELL_KIND", c.KindOverride, c.Kind)
	want, _ := c.cockpitWant(cockpitFlag)
	showLine("CELL_COCKPIT", cockpitFlag, want)
	harness := harnessFlag
	if harness == "" {
		harness = c.Harness
	}
	showLine("CELL_HARNESS", harnessFlag, harness)
	provider := providerFlag
	if provider == "" {
		provider = c.Env.Get("CELL_PROVIDER")
	}
	if harness == "cursor" {
		if err := cursorConfigurationError(c.Kind, provider, policy); err != nil {
			die("show: %v", err)
		}
	}
	if policy != nil {
		showLine("CELL_PROVIDER", providerFlag, orDefault(provider, "unset (resolved per role by policy)"))
	} else if provider != "" {
		showLine("CELL_PROVIDER", providerFlag, provider)
		// The provider's effective endpoint, token env NAME (+ set/unset — never its value) and
		// model, each tagged cell.env / preset / unset.
		pb, pbs := c.providerValue(provider, "BASE_URL")
		pt, pts := c.providerValue(provider, "TOKEN_ENV")
		pm, pms := c.providerValue(provider, "MODEL")
		tokstate := "unset"
		if pt != "" && c.Env.Get(pt) != "" {
			tokstate = "set"
		}
		fmt.Printf("[show] provider %s base_url=%s (%s)\n", provider, orDefault(pb, "<unset>"), pbs)
		if c.Kind == "scrubbed" {
			fmt.Printf("[show] provider %s token_file=%s (cell-owned; shell tokens ignored)\n", provider, c.scrubbedTokenPath(provider))
		} else {
			fmt.Printf("[show] provider %s token_env=%s (%s; %s in this shell)\n", provider, orDefault(pt, "<unset>"), pts, tokstate)
		}
		fmt.Printf("[show] provider %s model=%s (%s)\n", provider, orDefault(pm, "<unset>"), pms)
	} else if harness == "cursor" {
		fmt.Printf("[show] CELL_PROVIDER=unset (Cursor native authentication)\n")
	} else {
		fmt.Printf("[show] CELL_PROVIDER=%s (%s)\n", "unset", "default: anthropic")
	}

	// A model policy SUPERSEDES the legacy per-role pin/tier resolution below (#1390, porting
	// #1388): every role row comes from the policy instead, and the file's own sha256 is shown
	// once so `show`'s output matches what a `desk`/dry-run boot would actually run.
	if policy != nil {
		fmt.Printf("[show] policy=%s sha256=%s (role rows supersede legacy cell defaults below)\n", policyPath, policy.SHA256)
	}

	// The cheap-default reset a boot would run first, applied read-only so the rows below are
	// what that boot resolves.
	pending := map[string]bool{}
	moves, err := c.pendingModelReset(provider)
	if err != nil {
		die("show: cell.env: %v", err)
	}
	for _, m := range moves {
		pending[m.Key] = true
		fmt.Printf("[show] %s [pending: the next boot writes it]\n", m.notice())
	}

	for _, r := range c.Roles {
		if policy != nil {
			res, err := policy.Resolve(r, providerFlag, modelFlag, policyHarnessRequest(harness, harnessFlag))
			if err != nil {
				fmt.Printf("[show] model %s=%s (%s)\n", r, "unresolved", err)
				continue
			}
			fmt.Printf("[show] model %s=%s provider=%s harness=%s effort=%s (policy:%s@%s)\n",
				r, res.Model, res.Provider, res.Harness, res.Effort, policyPath, res.PolicySHA256)
			continue
		}
		if modelFlag != "" {
			fmt.Printf("[show] model %s=%s (flag)\n", r, modelFlag)
			continue
		}
		rm := c.resolveRoleModel(r, harness)
		if c.Kind == "scrubbed" && provider != "" && harness == "claude" && rm.Src != rolePinKey(c.Env, "DESK_MODEL_", r) {
			if model, _ := c.providerValue(provider, "MODEL"); model != "" {
				fmt.Printf("[show] model %s=%s (provider:%s)\n", r, model, provider)
				continue
			}
		}
		if !rm.OK {
			fmt.Printf("[show] model %s=%s (%s)\n", r, "unresolved", rm.Src)
			continue
		}
		src := ""
		if strings.HasPrefix(rm.Src, "tier:") {
			src = "default: " + rm.Src
		} else if pending[rm.Src] {
			src = "pending model-reset of cell.env " + rm.Src
		} else if _, ok := envFileValue(envfile, rm.Src); ok {
			src = "cell.env " + rm.Src
		} else if c.Env.Source(rm.Src) == layerDefaults {
			src = cellDefaultsFile + " " + rm.Src
		} else {
			src = "default: " + rm.Src
		}
		fmt.Printf("[show] model %s=%s (%s)\n", r, rm.Model, src)
	}
}
