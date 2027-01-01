package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/medici-finance/assay/perfrec"
	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// deskInputs are the typed, already-resolved options of one `desk` launch: what the command
// layer (cobra.go) hands the launch code, so the launch code never sees argv.
type deskInputs struct {
	Performance                perfrec.Context
	CfgIn                      string
	Model                      string // --model, else DESK_MODEL_OVERRIDE
	Provider, Harness, Cockpit string // as given by flag; "" = not given
	Cadence, TickBudget        string // --flag, else the cell's CELL_CADENCE / CELL_TICK_BUDGET
	CadenceFlag, BudgetFlag    string // only what was given by flag
	Persist                    bool
	EndStaleLockHolder         bool // --end-stale-lock-holder: opt in to SIGTERM a proven-stale role-lease holder
}

const deskUsage = "cellctl desk <cell> <role> [--model <m>] [--set] [--provider <name>] [--harness <claude|codex>] [--kind <k>] [--cockpit <c>] [CLAUDE_CONFIG_DIR]"

// roleLeaseWait bounds how long a launch waits for a sibling holding its role lease.
const roleLeaseWait = 5 * time.Second

// shortRole is a role as the sessions of a cell without stamped names carry it.
func shortRole(role string) string {
	if role == "the-desk" {
		return role
	}
	return strings.TrimSuffix(role, "-desk")
}

// cmdDesk is the port of `cmd_desk`: one role window, in its own worktree, with the real HOME
// and the cell's shims — or, on a scrubbed cell, in a fully COMPOSED environment.
//
// The ordering below is load-bearing and mirrors the oracle exactly, because every refusal is a
// contract: --kind is applied before the cell loads (its preconditions are asserted there), the
// role is validated before the flags, the flags before the provider, the provider before the
// model, and the Opus rule binds the RESOLVED model whether it came from a pin or an override.
func cmdDesk(c *Cell, role string, o deskInputs) {
	c.launchStarted = perfrec.ProcessEntry().At()
	dropInheritedScratchID()

	role = normalizeRole(role)
	if !valueIn(role, knownRoles) {
		die("unknown role '%s'", role)
	}

	// Before the first refusal, so that `up` can show each of them (launch_death.go).
	if (c.houseMechanics() || c.Kind == "k8s") && c.Env.Get("DRY_RUN") != "1" {
		defer c.noteLaunchDeath(role)
	}

	// Role secrets bind only on a verified container surface; every other surface refuses here,
	// before anything is composed (the native plan re-verifies the files itself).
	c.roleSecretLaunchGate()
	// A peer cell runs its custody rows before anything is composed or printed (#5877).
	c.requirePeerCustody("desk")

	if c.kubeSelected() {
		c.kubeOptions(o)
		c.kubeStart(role)
		return
	}

	// --model overrides the cell.env pin for THIS run only; DESK_MODEL_OVERRIDE is the
	// equivalent env form for a wrapper that cannot pass a flag, and an explicit --model wins
	// when both are given. The command layer already resolved that order (cobra.go).
	modelOverride := o.Model
	persist := o.Persist
	cfgIn, provider := o.CfgIn, o.Provider
	harness := c.Harness
	if o.Harness != "" {
		harness = o.Harness
	}
	harnessFlag, cockpitFlag, providerFlag := o.Harness, o.Cockpit, o.Provider
	cadence, budget := o.Cadence, o.TickBudget
	cadenceFlag, budgetFlag := o.CadenceFlag, o.BudgetFlag

	if cockpitFlag != "" && !valueIn(cockpitFlag, cockpitValues) {
		die("desk: --cockpit must be one of %s, got '%s'", joinPipe(cockpitValues), cockpitFlag)
	}
	if persist && !anyGiven(modelOverride, harnessFlag, providerFlag, c.KindOverride, cockpitFlag, cadenceFlag, budgetFlag) {
		die("desk: --set needs --model <m> (or DESK_MODEL_OVERRIDE in the environment), --harness, --provider, --kind or --cockpit — nothing to persist otherwise")
	}
	if !valueIn(harness, harnessValues) {
		die("desk: --harness must be claude or codex, got '%s'", harness)
	}

	// CELL_MODEL_POLICY (assay#1390, porting #1388) supersedes the legacy namespace/tier
	// resolution below entirely — provider, model AND effort come from the policy file. It is
	// resolved here, before the kind switch, because a container/scrubbed cell refuses it
	// outright (same ordering as the oracle's apply_model_policy) and --set combined with an
	// active policy is refused as ambiguous when it would persist a key the policy governs.
	var policyRes *PolicyResolution
	policy, policyAbsPath, err := c.cellModelPolicy()
	if err != nil {
		die("%s", err)
	}
	if policy != nil {
		// Cursor goes through the same Resolve as every other harness: a policy with no
		// cursor provider refuses here, and one with a cursor provider resolves the model.
		if harness == "cursor" && !policy.HasCursorProvider() {
			die("%s", errNoCursorProvider())
		}
		refusePolicyPersist("desk", persist, modelOverride, harnessFlag, providerFlag)
		if c.Kind == "container" || c.Kind == "scrubbed" {
			die("model policy currently requires a house or k8s cell; %s cannot apply it", c.Kind)
		}
		policyRes, err = policy.Resolve(role, providerFlag, modelOverride, policyHarnessRequest(harness, harnessFlag))
		if err != nil {
			die("%s", err)
		}
		harness = policyRes.Harness
	}
	c.mustRoleContext(role, harness) // CELL_ROLE_CONTEXT (#2438): refuse a broken declaration before anything is created

	if harness == "cursor" && !c.houseMechanics() {
		die("cursor currently requires a house cell")
	}
	c.Cadence = resolveDeskCadence(c.Kind, harness, cadence, budget)
	if harness == "cursor" && cfgIn != "" {
		die("cursor does not accept a Claude config directory")
	}
	cfg := ""
	switch c.Kind {
	case "container":
		if cfgIn != "" || provider != "" || c.Env.Get("CELL_PROVIDER") != "" {
			die("container desks do not accept host config directories or providers; configure credentials in the container launcher")
		}
		if !valueIn(role, c.Roles) {
			die("role '%s' is not enabled in this container cell", role)
		}
	case "scrubbed":
		// Providers on this kind read only cell-owned private token files, never the shell.
		selected := provider
		if selected == "" {
			selected = c.Env.Get("CELL_PROVIDER")
		}
		provisioned := selected == ""
		if selected != "" && scrubbedProviderName.MatchString(selected) {
			_, err := os.Lstat(c.scrubbedTokenPath(selected))
			provisioned = err == nil
		}
		// Preserve the refusal contract for unprovisioned cells. A provisioned provider
		// proceeds to the full custody check below; this presence check grants no access.
		if cfgIn != "" || !provisioned {
			die("scrubbed desks do not accept a host config directory or a provider — the cell composes its own")
		}
		if !valueIn(role, c.Roles) {
			die("role '%s' is not enabled in this scrubbed cell", role)
		}
	default:
		if harness == "cursor" && cfgIn == "" {
			cfg = ""
		} else {
			cfg = resolveCfg(c.Env, cfgIn)
		}
	}

	// The oracle's policy_claude_preflight against the cell's checkout, BEFORE any worktree is
	// cut (dry run included): the Claude Code version floor, then the user/project/managed
	// settings scan that refuses an availableModels widening the policy or a local
	// modelOverrides. deskLaunch re-runs it against the role worktree once that exists.
	if err := claudePolicyPreflight(policyRes, cfg, c.Repo); err != nil {
		fmt.Fprintln(os.Stderr, err)
		die("model policy settings preflight failed: %s", firstOutLine(err.Error()))
	}

	if policyRes != nil {
		// Native providers (anthropic/codex/cursor) carry no CELL_PROVIDER_* credential row of their
		// own — the policy's env/args ARE the credential switch. glm/kimi still resolve through
		// the existing preset/cell.env provider machinery below for BASE_URL/TOKEN_ENV/TOKEN_VAL;
		// only the MODEL comes from the policy, never from the provider's own preset model.
		if policyRes.nativeAuth() {
			provider = ""
		} else {
			provider = policyRes.Provider
		}
	} else if provider == "" {
		provider = c.Env.Get("CELL_PROVIDER")
	}
	var prov Provider
	if provider != "" {
		prov = c.resolveProvider(provider)
	}

	// ONE name for both surfaces: the roster beacon (DESK_SESSION) and the session's display
	// name (--name). A house or scrubbed cell stamps the boot time on: its windows are re-booted
	// by hand across days, and the roster / claims should tell one boot from the next.
	wt := roleStatePath(filepath.Join(c.Dir, "worktrees"), role)
	session := c.Name + "-" + shortRole(role)
	if c.houseMechanics() || c.Kind == "scrubbed" {
		session = c.Name + "-" + role + "-" + utcStamp()
	}
	if harness == "codex" {
		session += "-codex"
	}
	if c.Kind != "container" {
		if _, err := os.Stat(filepath.Join(c.Config, "roster.env")); err != nil {
			die("cell home has no roster: %s/roster.env", c.Config)
		}
	}

	// mvar is also what --set persists into, so it must name the ACTIVE harness's own namespace
	// — CODEX_MODEL_<role> on codex, DESK_MODEL_<role> on claude — never the other one.
	// A pin still keyed on a retired role spelling is reused while no new-name pin exists.
	pinPrefix := "DESK_MODEL_"
	switch harness {
	case "codex":
		pinPrefix = "CODEX_MODEL_"
	case "cursor":
		pinPrefix = "CURSOR_MODEL_"
	}
	mvar := rolePinKey(c.Env, pinPrefix, role)
	var persistKVs []string
	if cadenceFlag != "" {
		persistKVs = append(persistKVs, "CELL_CADENCE="+cadenceFlag)
	}
	if budgetFlag != "" {
		persistKVs = append(persistKVs, "CELL_TICK_BUDGET="+budgetFlag)
	}
	if modelOverride != "" {
		persistKVs = append(persistKVs, mvar+"="+modelOverride)
	}
	if harnessFlag != "" {
		persistKVs = append(persistKVs, "CELL_HARNESS="+harnessFlag)
	}
	if providerFlag != "" {
		persistKVs = append(persistKVs, "CELL_PROVIDER="+providerFlag)
	}
	if c.KindOverride != "" {
		persistKVs = append(persistKVs, "CELL_KIND="+c.KindOverride)
	}
	if cockpitFlag != "" {
		persistKVs = append(persistKVs, "CELL_COCKPIT="+cockpitFlag)
	}

	// A provider is a claude-harness seam (ANTHROPIC_BASE_URL/ANTHROPIC_AUTH_TOKEN); codex has
	// no equivalent here, so the combination is refused rather than silently launching codex
	// against Anthropic with a provider the operator asked for.
	if (harness == "codex" || harness == "cursor") && provider != "" {
		die("desk: --provider '%s' is a claude-harness switch and has no codex equivalent — drop the provider or use --harness claude", provider)
	}

	// Cheap-default reset: pull aged DEFAULT pins back to the cheap default BEFORE the pin is
	// resolved, so this boot already runs on the repinned model. Explicit pins never move, and
	// a provider window's claude pins are left alone (the provider is passed in).
	c.bootModelReset(time.Now(), provider)

	var model string
	resolvedSrc := ""
	switch {
	case policyRes != nil:
		// The policy already resolved provider, model AND effort (including its own the-desk
		// non-Opus rule and deny-list check) — never run through the legacy namespace/tier
		// resolution below.
		model = policyRes.Model
		resolvedSrc = "policy:" + policyAbsPath + "@" + policyRes.PolicySHA256
	case modelOverride != "":
		// An explicit --model (or DESK_MODEL_OVERRIDE) passes through VERBATIM to the selected
		// harness — never run through the namespace/tier resolution, on either harness.
		model = modelOverride
	case provider != "" && c.Env.Get(mvar) == "" && prov.Model != "":
		// A provider's own model is what a provider window runs when neither --model nor a
		// PER-ROLE pin names one: the harness-wide default / tier fallback are Anthropic names
		// the provider's endpoint would reject.
		model = prov.Model
		resolvedSrc = "provider:" + provider + " (" + providerVar(provider, "MODEL") + ")"
	default:
		rm := c.resolveRoleModel(role, harness)
		if !rm.OK {
			die("desk: %s — set %s in cell.env, or the harness default, or a tier fallback (docs/cellctl.md Pinned models), or pass --model explicitly", rm.Src, mvar)
		}
		model, resolvedSrc = rm.Model, rm.Src
	}
	// The Opus refusal binds the RESOLVED model, override or pin alike, on the CLAUDE arm ONLY:
	// an override is not an escape hatch from it, but Opus is a Claude-family alias with no
	// meaning to codex, where this refuses nothing. Under a policy this is also already enforced
	// by ModelPolicy.Resolve; re-checking here is a no-op, never a conflicting second opinion.
	if role == "the-desk" && harness == "claude" {
		refuseOpusForTheDesk(model)
	}

	dryRun := c.Env.Get("DRY_RUN") == "1"
	if _, err := c.deskCommsEnv(role, nil); err != nil {
		die("desk comms: %v", err)
	}

	if c.Kind == "container" {
		if persist && !dryRun {
			applyEnvKVs(c.Env, filepath.Join(c.Dir, "cell.env"), false, persistKVs)
		}
		c.containerRun("desk", role, "--harness", harness, "--model", model)
		return
	}

	// modelDisp is what every line below PRINTS: the resolved model, plus "(override)" when
	// --model/DESK_MODEL_OVERRIDE is the reason, or the tier/provider source when the namespace
	// pin fell all the way through — the harness itself always gets the bare model.
	// Mirrors the oracle exactly, including its quirk under a policy: an explicit --model/
	// DESK_MODEL_OVERRIDE still displays "(override)" even though the value was actually
	// resolved (tier/alias/exact-ID, deny-checked) through the policy, because model_override
	// is never cleared once apply_model_policy consumes it as the "requested" argument.
	modelDisp := model
	if modelOverride != "" {
		modelDisp = model + " (override)"
	} else if strings.HasPrefix(resolvedSrc, "tier:") || strings.HasPrefix(resolvedSrc, "provider:") || strings.HasPrefix(resolvedSrc, "policy:") {
		modelDisp = model + " (" + resolvedSrc + ")"
	}

	// providerDisp/effortDisp are what the [dry-run]/[launch] lines print for provider/effort —
	// the REAL policy provider name (never blanked, unlike `provider` above, which is blanked for
	// anthropic/codex so the legacy credential-resolution block below is skipped for them) and
	// the policy's resolved effort, or "harness-default" with no policy (docs/cellctl-model-policy.md
	// "Inspect, launch and verify adoption").
	providerDisp, effortDisp := provider, "harness-default"
	if policyRes != nil {
		providerDisp, effortDisp = policyRes.Provider, policyRes.Effort
	}

	deskRoots := c.Env.Get("CELL_ROOTS")
	if deskRoots != "" {
		if !rootsValid(deskRoots) {
			die("cell.env: CELL_ROOTS is malformed")
		}
		if c.Env.Get("CELL_FF_ROOTS") == "1" && !dryRun {
			c.ffRoots()
		}
	} else {
		fmt.Fprintln(os.Stderr, "NOTICE: cell.env has no CELL_ROOTS — the window boots WITHOUT DESK_ROOTS (desk verbs fall back to their compiled placeholder topology)")
	}

	// The cell's ONE cockpit value, exported as ASSAY_COCKPIT into the window so the worker-desk
	// skill's worktree-create step cuts dispatched worktrees with the same cockpit the windows are
	// hosted in (tmux = the plain `git worktree add` arm). Resolved exactly as `up` resolves it —
	// --cockpit beats cell.env CELL_COCKPIT beats the `auto` default — and always to a CONCRETE
	// value: `auto` never reaches the window, so the skill's PATH-order autodetect runs only where
	// no cell launcher exported anything. An explicit cockpit that is not available is refused
	// here, as `up` refuses it, never exported as some other value. A scrubbed cell retains
	// private tmux as the process owner; Herdr is an optional display of that session.
	var cockpit cockpitResolution
	if c.Kind == "scrubbed" {
		cockpit = c.scrubbedCockpit(cockpitFlag)
		if cockpit.Err != "" {
			die("desk: %s", cockpit.Err)
		}
	} else {
		want, src := c.cockpitWant(cockpitFlag)
		cockpit = c.resolveCockpit(want, src)
		if cockpit.Err != "" {
			die("desk: %s — it is exported to the window as ASSAY_COCKPIT, so an unavailable explicit choice is refused rather than replaced; install it, or pass --cockpit tmux (or set CELL_COCKPIT)", cockpit.Err)
		}
	}

	// The reconcile preflight (#2880): stale state a previous session of this role left behind is
	// inventoried once, by pid and start time, and on a terminal cleared on one confirmation —
	// before the lease below is taken, since recovery takes it itself.
	if c.houseMechanics() {
		c.reconcilePreflight("desk", []string{role}, nil, dryRun, "desk: unfinished cadence pass; inspect and reconcile before restarting")
	}

	// A CELL_DB_DSN that carries a password is refused before anything is composed or printed.
	if msg := c.cellDBRefusal(); msg != "" {
		die("%s", msg)
	}

	if dryRun {
		c.printCachePolicy()
		if c.Cadence != nil {
			fmt.Printf("[cadence] interval=%s budget=%s owner=cellctl (planned; not armed)\n", c.Cadence.Interval, c.Cadence.Budget)
		}
		kindShown := c.Kind
		if c.KindOverride != "" {
			kindShown += " (override)"
		}
		fmt.Printf("[dry-run] cell=%s kind=%s%s role=%s model=%s effort=%s provider=%s harness=%s cfg=%s wt=%s session=%s desk_roots=%s shims→HOME=%s\n",
			c.Name, kindShown, c.identityShown(), role, modelDisp, effortDisp, orDefault(providerDisp, "anthropic"), harness, cfg, wt, session,
			orDefault(deskRoots, "unset"), c.Home)
		if deskRoots != "" && c.wantsSessionRoots(role) {
			fmt.Printf("[dry-run] verify roots: DESK_ROOTS=%s (per-session trees at each root's origin/main; %s=1 reads the shared checkouts)\n",
				c.sessionRootsPlan(deskRoots), verifyRootsOptOut)
		}
		// When the repair-admission opt-in is on, show it composed into the launch — the exact
		// KEY=VALUE the child process (and, through it, deskdispatch) will carry. Off/unset is
		// absent here, matching the composed environment (deskLaunch omits it).
		for _, kv := range c.muharBudgetEnv(nil) {
			fmt.Printf("[dry-run] env %s (host mutation budget opt-in)\n", kv)
		}
		if rav := c.repairAdmissionValue(); rav != "" {
			fmt.Printf("[dry-run] env %s=%s (repair-admission dispatch gate opt-in)\n", deskkit.EnvRepairAdmission, rav)
		}
		// The role's dispatch-instruction value, exactly as deskLaunch composes it, so the line can
		// be fed to `deskdispatch --dry-run`. Absent when the role declares none.
		if v := c.dispatchInstructionsValue(role, harness); v != "" {
			fmt.Printf("[dry-run] env %s=%s (role-context dispatch_instructions)\n", deskkit.EnvDispatchInstructions, v)
		}
		// The cell database pointer, one line each, exactly as deskLaunch composes it: absent
		// when CELL_DB_DSN is unset. Neither value is a password.
		if dsn, passfile := c.cellDBComposed(); dsn != "" {
			fmt.Printf("[dry-run] env %s=%s (cell database, from CELL_DB_DSN)\n", envCellDBDSN, dsn)
			if passfile != "" {
				fmt.Printf("[dry-run] env %s=%s (cell database credential file, from CELL_DB_PASSFILE)\n", envCellDBPassfile, passfile)
			}
		}
		if c.Kind == "scrubbed" && cockpit.Cockpit == "herdr" {
			fmt.Printf("[dry-run] cockpit=%s (%s; process owner=private tmux)\n", cockpit.Cockpit, cockpit.Why)
		} else if c.Kind != "scrubbed" && cockpit.Cockpit != "" {
			fmt.Printf("[dry-run] env %s=%s (%s)\n", envAssayCockpit, cockpit.Cockpit, cockpit.Why)
		}
		if harness == "claude" && c.Kind != "scrubbed" {
			fmt.Println("[dry-run] env CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION=false")
		}
		c.printRoleContextPlan(role, harness) // silent unless CELL_ROLE_CONTEXT is set
		if persist {
			for _, kv := range persistKVs {
				fmt.Printf("[dry-run] --set: would persist %s into %s/cell.env (not written — dry run)\n", kv, c.Dir)
			}
		}
		if c.Kind == "scrubbed" {
			// The [dry-run] line above stays — this ADDS the plan grammar the scrubbed-cell
			// brief defines and the parity harness diffs against.
			env := scrubbedDisplayEnv(c.scrubbedComposeEnv(role, harness, session), cockpit.Cockpit)
			c.printPlan(env, wt, c.scrubbedLaunchArgv(role, harness, model, session, wt, provider))
			if provider != "" {
				fmt.Printf("[plan] provider token-file=%s (contents omitted)\n", c.scrubbedTokenPath(provider))
			}
		}
		return
	}

	c.printCachePolicy()
	if c.houseMechanics() {
		lease, err := c.admitRole(role, o.EndStaleLockHolder)
		if err != nil {
			die("desk: %v", err)
		}
		defer lease.Close()
		defer c.noteLaunchDeath(role) // before the lease is let go
		c.cadenceLease = lease
	}
	c.deskLaunch(role, harness, model, modelDisp, session, wt, cfg, provider, prov, deskRoots, persist, persistKVs, policyRes, cockpit, o.Performance)
}

// admitRole is a house role window's admission: it takes the role lease, clears a STOP that
// `cellctl down` wrote, refuses an unfinished prior owner, and records the owner mode. Every
// error leaves the lease released.
func (c *Cell) admitRole(role string, endStale bool) (*cellcadence.Lease, error) {
	dir := c.cadenceDir(role)
	// A sibling launch of this role may hold the lease for a moment; wait a little,
	// then name the holder and say whether it is current. Only an explicit
	// --end-stale-lock-holder lets a proven-stale own-cell holder be ended.
	var lease *cellcadence.Lease
	err := launchStep("launch-role-lease", func() (aerr error) {
		lease, aerr = cellcadence.AcquireRole(dir, cellcadence.RoleLock{
			Cell: c.Name, Role: role, Wait: roleLeaseWait, EndStale: endStale,
			OptIn: "--end-stale-lock-holder", Log: os.Stderr,
		})
		return aerr
	})
	if err != nil {
		return nil, fmt.Errorf("role already owned or cannot lock: %w", err)
	}
	refuse := func(err error) (*cellcadence.Lease, error) {
		_ = lease.Close()
		return nil, err
	}
	// A STOP that `cellctl down` wrote ends with that down: under the lease no supervisor of
	// this role is reading it. A STOP an operator or another tool wrote stays (#6116).
	if removed, err := clearDownStop(dir); err != nil {
		return refuse(fmt.Errorf("cannot clear the stop cellctl down wrote: %w", err))
	} else if removed {
		fmt.Fprintf(os.Stderr, "[cadence] %s: cleared the stop cellctl down wrote\n", role)
	}
	// An unfinished prior child may survive its supervisor. Never start even an
	// interactive replacement until the operator has reconciled that child.
	state, err := cellcadence.Read(dir)
	if err != nil && !errors.Is(err, cellcadence.ErrNoState) {
		return refuse(fmt.Errorf("cadence state unreadable: %w", err))
	}
	if err == nil && (state.Cell != c.Name || state.Role != role) {
		return refuse(errors.New("cadence checkpoint belongs to another cell or role"))
	}
	if state.Running {
		return refuse(errors.New("unfinished cadence pass; inspect and reconcile before restarting"))
	}
	mode := "interactive"
	if c.Cadence != nil {
		mode = "cadence"
	}
	if err := writeRoleMode(dir, mode); err != nil {
		return refuse(fmt.Errorf("cannot record role ownership: %w", err))
	}
	return lease, nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func utcStamp() string { return time.Now().UTC().Format("20060102T150405Z") }

// resolveCfg is the host CLAUDE_CONFIG_DIR a k8s or house window keeps: the positional if given,
// else $CLAUDE_CONFIG_DIR, else $HOME/.claude. It must be a directory.
func resolveCfg(e *Env, in string) string {
	if in == "" {
		in = mustResolve(claudeConfigDirFor(runtime.GOOS, e))
	}
	st, err := os.Stat(in)
	if err != nil || !st.IsDir() {
		die("CLAUDE_CONFIG_DIR not a directory: %s", in)
	}
	abs, err := filepath.Abs(in)
	if err != nil {
		die("CLAUDE_CONFIG_DIR not a directory: %s", in)
	}
	return abs
}

// refusePolicyPersist is the one --set gate under an active model policy (#8173). The policy
// owns provider, model and harness selection, so persisting --model, --harness or --provider
// (or DESK_MODEL_OVERRIDE, which desk treats as --model) would write a legacy key the policy
// ignores: that is refused as ambiguous. --kind, --cockpit, --cadence and --tick-budget are not
// policy-governed and persist normally through the same applyEnvKVs path. `up` and `desk` both
// call this, so neither can refuse a plain --kind/--cockpit --set on its own again.
func refusePolicyPersist(verb string, persist bool, model, harness, provider string) {
	if persist && anyGiven(model, harness, provider) {
		die("%s: --set with a model policy is ambiguous; edit the policy or provider defaults instead", verb)
	}
}

// anyGiven reports whether any of the per-run overrides was actually given. `--set` persists
// only what an invocation NAMED — a cell's own values are never re-written by a `--set` that did
// not name them — so "nothing to persist" is a refusal, not a silent no-op.
func anyGiven(vals ...string) bool {
	for _, v := range vals {
		if v != "" {
			return true
		}
	}
	return false
}
