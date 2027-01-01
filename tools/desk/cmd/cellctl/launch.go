package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/medici-finance/assay/perfrec"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"golang.org/x/term"
)

// repairAdmissionValue is the ASSAY_REPAIR_ADMISSION value this cell composes into a launched
// desk's environment, or "" when the gate is off or unset. Only the literal "on" composes the
// key — "off", unset, and any other value are IDENTICAL absence, exactly as the deskdispatch
// consumer treats them: deskkit.RepairAdmissionEnabled enables the dispatch-boundary gate ONLY
// on "on", so composing the key with any other value (or an explicit "off") would be
// indistinguishable to the consumer from omitting it, and the shipped default is off. Reading
// c.Env is what makes this durable: it is the process environment with cell.env overlaid, so a
// cell that writes ASSAY_REPAIR_ADMISSION=on into its cell.env turns the gate on for every desk
// it launches, not only for a shell that happened to `export` it once.
func (c *Cell) repairAdmissionValue() string {
	if strings.TrimSpace(c.Env.Get(deskkit.EnvRepairAdmission)) == "on" {
		return "on"
	}
	return ""
}

// The two variables a cell with a database composes into every role window, from its cell.env
// CELL_DB_DSN and CELL_DB_PASSFILE (docs/postgres.md). libpq reads PGPASSFILE itself, so the
// password is never an environment value or an argv element: only the DSN (which `check` proves
// carries no password) and the path of the 0600 credential file are composed.
const (
	envCellDBDSN      = "ASSAY_CELL_DB_DSN"
	envCellDBPassfile = "PGPASSFILE"
)

// cellDBValues is the (DSN, passfile path) pair this cell composes into a launched desk's
// environment. Both are "" when CELL_DB_DSN is unset: a cell with no database is unchanged, as
// with repairAdmissionValue. With the DSN set and CELL_DB_PASSFILE unset the path is "" (and so
// not composed); `check` reports that as a MISS.
func (c *Cell) cellDBValues() (dsn, passfile string) {
	dsn = strings.TrimSpace(c.Env.Get("CELL_DB_DSN"))
	if dsn == "" {
		return "", ""
	}
	return dsn, strings.TrimSpace(c.Env.Get("CELL_DB_PASSFILE"))
}

// cellDBComposed is the pair cellDBValues returns, withheld ("", "") when the DSN carries a
// password: no compose site (host launch, scrubbed launch, codex argv, dry-run plan) ever sees a
// password-bearing value, and desk refuses the launch itself (cellDBRefusal).
func (c *Cell) cellDBComposed() (dsn, passfile string) {
	dsn, passfile = c.cellDBValues()
	if dsnCarriesPassword(dsn) {
		return "", ""
	}
	return dsn, passfile
}

// cellDBRefusal is the reason `desk` refuses to launch, or "" when the cell may launch: a
// CELL_DB_DSN that carries a password is never composed into a window or onto a harness argv.
func (c *Cell) cellDBRefusal() string {
	if dsn, _ := c.cellDBValues(); dsn != "" && dsnCarriesPassword(dsn) {
		return "desk: CELL_DB_DSN carries a password (a password= keyword or URI userinfo) — remove it; libpq reads the password from CELL_DB_PASSFILE (the value is not printed)"
	}
	return ""
}

// cellDBEnv composes the cell database variables into a host launch environment. An empty value
// is skipped, never exported as `KEY=`, and a key this cell does not compose is REMOVED: the
// launching shell may already carry another cell's ASSAY_CELL_DB_DSN or PGPASSFILE (every role
// window of a database cell does), and a cell with no database, or with no passfile, must not
// inherit it.
func (c *Cell) cellDBEnv(env []string) []string {
	dsn, passfile := c.cellDBComposed()
	env = envUnset(env, envCellDBDSN)
	env = envUnset(env, envCellDBPassfile)
	if dsn != "" {
		env = envSet(env, envCellDBDSN, dsn)
	}
	if passfile != "" {
		env = envSet(env, envCellDBPassfile, passfile)
	}
	return env
}

// forgeEndpointEnv sets GITLAB_API_BASE in a host role window to the GitLab base this cell's own
// cell.env states (#4841), over any value the launching shell carried. desktoken reads that key
// from its process environment and deliberately has no default, so a cell that sets its base
// only in cell.env could not cold-mint from inside its own role window.
//
// The base is cell.env's GITLAB_API_BASE when it is set non-empty, else cell.env's
// FORGE_API_BASE (the key loadCell treats as primary for a GitLab cell) — what loadCell resolves
// with no inherited environment. Only a GitLab cell has one. A cell.env that states neither
// leaves the inherited environment exactly as it was: cellctl's compiled gitlab.com fallback is
// never forwarded, so desktoken's refusal on an unconfigured GitLab base still stands.
// FORGE_API_BASE itself is not exported: nothing in the window reads it, and a nested cellctl
// would rank it over its own cell's cell.env.
func (c *Cell) forgeEndpointEnv(env []string) []string {
	if base := c.forgeEndpointBase(); base != "" {
		env = envSet(env, "GITLAB_API_BASE", base)
	}
	return env
}

// forgeEndpointBase is shared by host, Codex command and scrubbed environments.
// Only the cell.env layer can declare a destination; never forward defaults or
// arbitrary inherited values onto Codex argv or across the scrubbed boundary.
// Changes to this credential destination require security review (#4845).
func (c *Cell) forgeEndpointBase() string {
	if c.Forge != "gitlab" {
		return ""
	}
	if v := c.Env.Get("GITLAB_API_BASE"); strings.TrimSpace(v) != "" && c.Env.Source("GITLAB_API_BASE") == layerCellEnv {
		return v
	}
	if v := c.Env.Get("FORGE_API_BASE"); strings.TrimSpace(v) != "" && c.Env.Source("FORGE_API_BASE") == layerCellEnv {
		return v
	}
	return ""
}

// forgeEndpointExportBase guards the new argv/plan surfaces. URL userinfo,
// queries and fragments can hold credentials, so refuse them before output.
// Keep the host-window resolver unchanged; HTTPS, inheritance and conflicting
// keys remain separate policy work. Never echo the URL or a parser error.
func (c *Cell) forgeEndpointExportBase() (string, error) {
	base := c.forgeEndpointBase()
	if base == "" {
		return "", nil
	}
	u, err := url.Parse(base)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("cell forge endpoint must be parseable and contain no URL userinfo, query or fragment before export to Codex commands or scrubbed plans")
	}
	return base, nil
}

// deskLaunch is the LIVE (non-dry-run) half of `desk`: persist what --set asked for, enable the
// plugin on the claude arm, fetch the shared checkout under a lock, bring the role worktree up
// to main, generate the shims, and exec the harness.
//
// Every process here goes through os/exec — no syscall, no shell — so the Windows consequence
// this brief names is not made worse.
func (c *Cell) deskLaunch(role, harness, model, modelDisp, session, wt, cfg, provider string, prov Provider, deskRoots string, persist bool, persistKVs []string, policyRes *PolicyResolution, cockpit cockpitResolution, performance ...perfrec.Context) {
	// Refuse storage-heavy boot work before fetch/worktree creation as well as
	// atomically rechecking at child enrollment in the process supervisor.
	if err := launchStep("launch-storage-admission", func() error { _, err := c.launchPrepareLaunch(); return err }); err != nil {
		exitBecause(6, err)
	}
	if persist {
		applyEnvKVs(c.Env, filepath.Join(c.Dir, "cell.env"), false, persistKVs)
	}
	// Enabling the assay@assay plugin is a CLAUDE-specific action — skipped on the codex arm
	// (skills are discovered per the codex harness check block) and on a scrubbed cell (there is
	// no host cfg there; the plugin state lives under the cell's own CLAUDE_CONFIG_DIR).
	if harness == "claude" && c.Kind != "scrubbed" {
		// A non-zero exit here is not always a real failure: `claude plugin enable` also exits 1
		// when the plugin is already enabled, printing `… is already enabled` — so the NOTICE
		// fires only when the captured output does NOT match that shape.
		launchStepV("launch-plugin-enable", func() {
			cmd := exec.Command("claude", "plugin", "enable", "assay@assay")
			cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+cfg)
			out, err := cmd.CombinedOutput()
			if err != nil && !strings.Contains(string(out), "already enabled") {
				fmt.Fprintf(os.Stderr, "NOTICE: could not enable assay@assay in %s — inside the session: /plugin install assay@assay\n", cfg)
			}
		})
	}

	var sha string
	launchStepV("launch-fetch-main", func() { sha = c.fetchMainUnderLock(role) })
	_ = os.MkdirAll(filepath.Join(c.Dir, "worktrees"), 0o755)
	launchStepV("launch-worktree", func() {
		if _, err := os.Stat(filepath.Join(wt, ".git")); err == nil {
			// An existing tree is MERGED up to the fetched main, or the boot stops — never left
			// behind with a notice (#1157).
			c.mergeRoleWorktree(wt, sha)
		} else if dwt, ok := c.worktreeViaDeskwt(role, session); ok {
			_ = os.Remove(wt)
			if lerr := os.Symlink(dwt, wt); lerr != nil {
				die("desk: could not link %s -> %s: %v", wt, dwt, lerr)
			}
			fmt.Printf("[worktree] created by deskwt role-init: %s (linked from %s)\n", dwt, wt)
		} else {
			branch := fmt.Sprintf("%s-cell/%s-%s", c.Name, role, time.Now().Format("20060102-150405"))
			if err := c.git(c.Repo, "worktree", "add", wt, "-b", branch, sha); err != nil {
				die("desk: could not create worktree %s: %v", wt, err)
			}
		}
	})
	// A live role window's tree is LOCKED, so a worktree prune never takes it from under the
	// session. Re-locking an already-locked tree is a no-op here, not a failure.
	_ = c.git(c.Repo, "worktree", "lock", "--reason", "cellctl "+c.Name+"/"+role+" live session", wt)
	fmt.Printf("[worktree] %s @ %s (locked)\n", wt, short8(sha))
	if deskRoots != "" && c.wantsSessionRoots(role) {
		launchStepV("launch-session-roots", func() { deskRoots = c.prepareSessionRoots(deskRoots) })
	}

	if c.Deskd == "1" && !c.deskdUp() {
		fmt.Fprintf(os.Stderr, "NOTICE: cell deskd is NOT up on %s — in your shell: CELL_ATTENDED=1 cellctl deskd %s\n", c.DeskdAddr, c.Name)
	}
	// Codex composes command environments natively; other harnesses retain
	// their existing shim contract, including the separate scrubbed path.
	if harness != "codex" || c.Kind == "scrubbed" {
		c.genShims()
	}
	if harness == "codex" {
		c.ensureCodexResidentRules(wt)
	}
	if c.Kind == "scrubbed" {
		c.scrubbedDeskLaunchWithOptions(role, harness, model, session, wt, provider, cockpit, performance...)
		return
	}
	// The worktree now exists (created, or merged up to main), so its own .claude settings —
	// and every parent directory's — are rechecked before the harness starts.
	if err := claudePolicyPreflight(policyRes, cfg, wt); err != nil {
		fmt.Fprintln(os.Stderr, err)
		die("model policy settings preflight failed: %s", firstOutLine(err.Error()))
	}
	providerDisp := provider
	if policyRes != nil {
		providerDisp = policyRes.Provider
	}
	effortDisp := "harness-default"
	if policyRes != nil {
		effortDisp = policyRes.Effort
	}
	if cockpit.Cockpit != "" {
		fmt.Printf("[cockpit] %s=%s (%s)\n", envAssayCockpit, cockpit.Cockpit, cockpit.Why)
	}
	fmt.Printf("[launch] %s/%s kind=%s%s model=%s effort=%s provider=%s harness=%s session=%s config=%s cwd=%s desk_roots=%s (desk verbs → HOME=%s)\n",
		c.Name, role, c.Kind, c.identityShown(), modelDisp, effortDisp, orDefault(providerDisp, "anthropic"), harness, session, cfg, wt, orDefault(deskRoots, "unset"), c.Home)

	// A host window binds no role secret (rolesecret.go): a path variable the launching shell
	// carried is removed, so no host window looks like, or is, a holding window.
	env := unsetRoleSecretEnv(c.muharBudgetEnv(c.telemetryEnv(c.cacheEnv(os.Environ()))))
	if len(performance) > 0 {
		child := deskkit.PerfAgentContext(performance[0], perfDeskFunction(role), nil, nil)
		env = deskkit.PerfContextEnv(env, child, false)
	}
	if harness != "codex" {
		env = envSet(env, "PATH", filepath.Join(c.Dir, "shim")+string(filepath.ListSeparator)+c.Env.Get("PATH"))
	}
	// A peer window (#5877) is composed from this shell with every identity, git,
	// ssh and netrc name removed and the cell's own paths and the fail-closed marker set, by the
	// same function the custody check composes with. Both harness arms take it.
	if c.Kind == "peer" {
		if err := c.writePeerGitWrapper(); err != nil {
			die("desk: %v", err)
		}
		env, _ = c.peerWindowEnv(env)
	}
	// The pinned desk-tools directory the shims above were generated against (genShims reads
	// the same deskToolsBin), so deskboot's binary-pin step classifies them against the SAME
	// directory, including one set only in defaults.env or cell.env.
	env = envSet(env, deskkit.DeskToolsBinEnv, deskToolsBin(c.Env))
	env = envSet(env, "DESK_LOOP", role)
	env = envSet(env, "DESK_SESSION", session)
	env = envSet(env, "ASSAY_SOURCE_REVISION", sha)
	env = envSet(env, "ASSAY_HARNESS", harness)
	// The cell marker every child of this role inherits: the only proof of ownership a later
	// reconcile accepts before it stops a process this role's dead session left behind.
	env = c.stampCellMarker(env, role)
	// CELL_ROLE_CONTEXT dispatch_instructions: the role's own value, or none —
	// an inherited ASSAY_DISPATCH_INSTRUCTIONS is removed either way. Every harness carries it.
	env = c.dispatchInstructionsEnv(role, harness, env)
	var commsErr error
	env, commsErr = c.deskCommsEnv(role, env)
	if commsErr != nil {
		die("desk comms: %v", commsErr)
	}
	if deskRoots != "" {
		env = envSet(env, "DESK_ROOTS", deskRoots)
	}
	// The dispatch-boundary repair-admission opt-in (deskkit.EnvRepairAdmission), composed here
	// so a cell can turn the gate on DURABLY through its cell.env rather than only via a one-off
	// `export`. Composed for every role — the gate only actually runs inside deskdispatch (a
	// worker-desk verb), so carrying the key for the other roles is a harmless no-op. Off/unset
	// leaves the key ABSENT, which the consumer reads identically to "off".
	if rav := c.repairAdmissionValue(); rav != "" {
		env = envSet(env, deskkit.EnvRepairAdmission, rav)
	}
	// The cell's database pointer (CELL_DB_DSN / CELL_DB_PASSFILE), composed for every role and
	// absent when the cell has none. The codex arm forwards both by name.
	env = c.cellDBEnv(env)
	// The cell's one resolved cockpit (see cmdDesk) — ALWAYS set on a host window, so an
	// ASSAY_COCKPIT the launching shell happened to carry never outlives the cell's own value.
	if cockpit.Cockpit != "" {
		env = envSet(env, envAssayCockpit, cockpit.Cockpit)
	}
	// The host harnesses receive the endpoint here. Codex resolves the same
	// cell-declared base in codexCommandEnvironment, keeping its operator process
	// environment intact and exposing only the endpoint to command subprocesses.
	if harness != "codex" {
		env = c.forgeEndpointEnv(env)
	}
	var argv []string
	if harness == "codex" {
		// The resolved config (including a positional override) goes to the
		// command environment only, for command-side preflight of other policy
		// routes; the Codex process env itself is left as inherited. A provider
		// endpoint has no Codex equivalent. Under a policy, its -c overrides
		// (model_provider/model_reasoning_effort/agents.default_subagent_*) are propagated —
		// effort propagation into the actual launch argv, not just the model name.
		argv = []string{"codex"}
		if policyRes != nil {
			argv = append(argv, policyRes.CodexArgs...)
		}
		commandArgs, err := c.codexEnvironmentArgs(envSet(env, "CLAUDE_CONFIG_DIR", cfg))
		if err != nil {
			die("desk: %v", err)
		}
		argv = append(argv, commandArgs...)
		capacityArgs, err := c.codexCapacityArgs(role)
		if err != nil {
			die("desk: Codex capacity: %v", err)
		}
		argv = append(argv, capacityArgs...)
		bash, err := codexBashPath()
		if err != nil {
			die("desk: %v", err)
		}
		argv = append(argv, "--sandbox", "danger-full-access", "-C", wt, "-m", model,
			codexRolePrompt(role, runtime.GOOS, bash))
		if c.Cadence == nil {
			argv[len(argv)-1] = codexStandingPrompt(role, argv[len(argv)-1])
		}
		// CELL_ROLE_CONTEXT instructions: one inline developer-instructions
		// override before the prompt, so the standing and the cadence form both carry it.
		argv = c.roleContextArgv(role, harness, argv)
	} else if harness == "cursor" {
		if err := c.prepareCursorWorkspace(role, wt); err != nil {
			die("cursor workspace: %v", err)
		}
		if c.Cadence != nil {
			if err := cursorHeadlessPreflight("agent"); err != nil {
				die("cursor cadence: %v", err)
			}
		}
		argv = c.cursorLaunchArgv(role, model, wt, policyRes)
		env = cursorLaunchEnv(env)
	} else {
		env = envSet(env, "CLAUDE_CONFIG_DIR", cfg)
		// Automated desks do not need the extra next-prompt generation request.
		env = envSet(env, "CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION", "false")
		// Bound the context a long desk window carries: auto-compact at 200K so a sustained
		// session stops re-reading an ever-growing prefix every turn (cached-input spend against
		// provider rate windows; 1M-context models never trip it otherwise). Neutral for
		// 200K-context models, which compact there anyway. A cell overrides it via cell.env.
		env = envSet(env, "CLAUDE_CODE_AUTO_COMPACT_WINDOW", c.Env.GetOr("CLAUDE_CODE_AUTO_COMPACT_WINDOW", autoCompactWindowDefault))
		if provider != "" {
			// An inherited API key wins over the auth token and silently routes to Anthropic,
			// so it is UNSET first; then the model plus the three tier aliases are pinned to a
			// name the provider's endpoint accepts.
			env = envUnset(env, "ANTHROPIC_API_KEY")
			pmodel := prov.Model
			if pmodel == "" {
				pmodel = model
			}
			env = envSet(env, "ANTHROPIC_BASE_URL", prov.BaseURL)
			env = envSet(env, "ANTHROPIC_AUTH_TOKEN", prov.TokenVal)
			env = envSet(env, "ANTHROPIC_MODEL", model)
			env = envSet(env, "ANTHROPIC_DEFAULT_OPUS_MODEL", pmodel)
			env = envSet(env, "ANTHROPIC_DEFAULT_SONNET_MODEL", pmodel)
			env = envSet(env, "ANTHROPIC_DEFAULT_HAIKU_MODEL", pmodel)
		}
		argv = []string{"claude", "--name", session, "--model", model, "/assay:" + role}
		if policyRes != nil {
			// The policy's own env block (ANTHROPIC_MODEL/CLAUDE_CODE_SUBAGENT_MODEL/
			// ANTHROPIC_DEFAULT_*_MODEL, ANTHROPIC_BASE_URL for the anthropic provider) is
			// applied on top of whatever the glm/kimi credential block above just set. Effort
			// travels only as `--effort`: CLAUDE_CODE_EFFORT_LEVEL would outrank agent
			// frontmatter, so it is neither set here nor allowed to leak in from the ambient
			// shell — a child agent's `effort:` frontmatter must stay able to raise that child
			// above the session level the flag pins.
			for k, v := range policyRes.ClaudeEnv {
				env = envSet(env, k, v)
			}
			env = envUnset(env, "MAX_THINKING_TOKENS")
			env = envUnset(env, "CLAUDE_CODE_EFFORT_LEVEL")
			// --settings is the RUNTIME half: an availableModels allowlist of the provider's
			// pinned IDs plus the PreModelSwitch / PreToolUse(Agent|Task) hooks that call back
			// into this binary, so neither a mid-session switch nor a child agent can reach a
			// model the launch-time resolution would have refused.
			cellsRoot, _ := c.reenter()
			settings, err := policyClaudeSettings(selfPath(), cellsRoot, c.Dir, policyRes)
			if err != nil {
				die("model policy: cannot build --settings: %v", err)
			}
			argv = []string{"claude", "--effort", policyRes.Effort, "--settings", settings, "--name", session, "--model", model, "/assay:" + role}
		}
		// CELL_ROLE_CONTEXT (#2438): the role's own starting context, added to whichever argv the
		// lines above composed. Unchanged when the cell declares nothing for this role.
		argv = c.roleContextArgv(role, harness, argv)
	}
	if c.Cadence != nil {
		c.runCadencedHarness(role, harness, argv, env, wt)
		return
	}
	if c.cadenceLease != nil {
		c.runInteractiveHarness(role, argv, env, wt)
		return
	}
	c.recordBundle(context.Background(), role, harness, env, wt)
	runForeground(argv, env, wt)
}

// scrubbedDeskLaunch is the live scrubbed launch: take the session lock, then run
// `env -i <allowlist> <harness argv>` as the SOLE command of a new tmux session on this cell's
// PRIVATE SOCKET. `env -i` inside that pane discards whatever ambient environment the private
// tmux SERVER itself was started with, so nothing of the launching shell reaches the harness
// regardless of what launched the socket.
func (c *Cell) scrubbedDeskLaunch(role, harness, model, session, wt string, performance ...perfrec.Context) {
	c.scrubbedDeskLaunchWithOptions(role, harness, model, session, wt, "", cockpitResolution{Cockpit: "tmux"}, performance...)
}

func (c *Cell) scrubbedDeskLaunchWithOptions(role, harness, model, session, wt, provider string, cockpit cockpitResolution, performance ...perfrec.Context) {
	if _, err := exec.LookPath("tmux"); err != nil {
		die("desk: tmux is required for a scrubbed cell (the private-socket session) and is not on PATH")
	}
	scope, err := c.scrubbedRoleScope(wt)
	if err != nil {
		die("scrubbed launch refused: %v", err)
	}
	if err := c.checkIsolation(scope, harness); err != nil {
		die("scrubbed launch refused: %v", err)
	}
	// The provider entrypoint validates the original role path, then resolves
	// the registration again before starting the harness.
	if provider == "" {
		wt = scope.Worktree
	}
	argv := c.scrubbedLaunchArgv(role, harness, model, session, wt, provider)
	if provider == "" {
		argv, err = scope.Command(argv)
		if err != nil {
			die("scrubbed launch refused: %v", err)
		}
	}
	_ = os.MkdirAll(filepath.Join(c.Dir, "run"), 0o700)
	sockpath := filepath.Join(c.Dir, "run", "tmux.sock")
	sessname := c.Name + "-cell"
	lockdir := filepath.Join(c.Dir, "run", "lock.d")
	// The lock is taken BEFORE the tmux new-session call — this is what a race between two
	// concurrent `desk` invocations serialises on. The pid it holds is provisional (this
	// process) until the pane exists, at which point it is rewritten to the PANE's pid, the
	// process that actually outlives this invocation when it is not attaching.
	c.takeSessionLock(lockdir, sessname)
	if exec.Command("tmux", "-S", sockpath, "has-session", "-t", tmuxTarget(sessname)).Run() == nil {
		_ = os.RemoveAll(lockdir)
		die("desk: session %s is already running on the private socket (%s) — cellctl down %s to release", sessname, sockpath, c.Name)
	}
	env := scrubbedDisplayEnv(c.scrubbedComposeEnv(role, harness, session), cockpit.Cockpit)
	if len(performance) > 0 {
		child := deskkit.PerfAgentContext(performance[0], perfDeskFunction(role), nil, nil)
		env.Pairs = deskkit.PerfContextEnv(env.Pairs, child, false)
	}
	if p, err := c.cachePolicy(); err != nil {
		die("Go cache policy: %v", err)
	} else if p != nil {
		argv = append([]string{selfPath(), "cache-run"}, argv...)
	}
	// tmux executes multiple arguments directly, without parsing policy text
	// or environment values as shell input.
	launch := []string{"-S", sockpath, "new-session", "-d", "-s", sessname, "-c", scope.Worktree, "/usr/bin/env", "-i"}
	launch = append(launch, env.Pairs...)
	launch = append(launch, argv...)
	fmt.Printf("[launch] %s/%s kind=scrubbed model=%s harness=%s session=%s cwd=%s (env -i composed — see docs/cellctl.md Scrubbed cells)\n",
		c.Name, role, model, harness, sessname, wt)
	if err := exec.Command("tmux", launch...).Run(); err != nil {
		_ = os.RemoveAll(lockdir)
		die("scrubbed session launch failed: %v", err)
	}
	if out, err := exec.Command("tmux", "-S", sockpath, "list-panes", "-t", tmuxTarget(sessname), "-F", "#{pane_pid}").Output(); err == nil {
		if pane := firstLine(string(out)); pane != "" {
			writePid(lockdir, pane)
		}
	}
	if cockpit.Cockpit == "herdr" {
		if err := c.scrubbedHerdrAttach(sockpath, sessname); err != nil {
			die("scrubbed Herdr attach failed: %v; private session remains running — inspect status/down", err)
		}
		return
	}
	if isTTY(os.Stdin) {
		runForeground([]string{"tmux", "-S", sockpath, "attach", "-t", tmuxTarget(sessname)}, os.Environ(), "")
		return
	}
	fmt.Printf("[cell] attach: %s   ·   down: cellctl down %s\n", privateAttachLine(sockpath, sessname), c.Name)
}

// privateAttachLine is the command that attaches to a session on a private socket, for a person to
// paste: the cells root is part of the socket's path and may hold a space.
func privateAttachLine(sockpath, sessname string) string {
	sh := paneShellFor(runtime.GOOS, "tmux")
	return fmt.Sprintf("tmux -S %s attach -t %s", sh.quote(sockpath), sh.quote(tmuxTarget(sessname)))
}

// runForeground replaces this process with argv as far as the caller can tell: it hands over
// stdio, waits, and exits with the child's status. It goes through os/exec rather than an
// exec(2) syscall so the package adds no direct syscall use (row 9) — the observable difference
// is one extra process in the tree.
func runForeground(argv []string, env []string, dir string) {
	// Managed launches need child-tree custody even outside house cadence.
	for _, kv := range env {
		if strings.HasPrefix(kv, "ASSAY_GO_CACHE_POLICY=") && kv != "ASSAY_GO_CACHE_POLICY=" {
			runCachedForeground(argv, env, dir)
			return
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		exitWith(exitStatus(err))
	}
	exitWith(0)
}

func envSet(env []string, k, v string) []string {
	out := env[:0:0]
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if key != k && !(runtime.GOOS == "windows" && strings.EqualFold(key, k)) {
			out = append(out, kv)
		}
	}
	return append(out, k+"="+v)
}

func envUnset(env []string, k string) []string {
	out := env[:0:0]
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if key != k && !(runtime.GOOS == "windows" && strings.EqualFold(key, k)) {
			out = append(out, kv)
		}
	}
	return out
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

func short8(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// isTTY is bash's `[[ -t 0 ]]` — a real isatty(3), not a mode test.
//
// This FAILS CLOSED and the distinction matters: `os.ModeCharDevice` is set for /dev/null too,
// so a mode test reports an unattended run (stdin from /dev/null, a pipe, cron, CI) as attended.
// On `cellctl up` that is exactly the widening the attended affirmation exists to prevent — from
// "an operator ran this" to "anything that ran cellctl at all" — and it would carry that
// affirmation into a credential mint. Anything that is not a terminal answers false.
func isTTY(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
