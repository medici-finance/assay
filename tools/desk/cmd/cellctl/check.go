package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// checker accumulates `cellctl check`'s rows and its exit code. Three row kinds, and the
// distinction between them is the whole point of the verb:
//
//	ok    — the precondition holds
//	MISS  — it does not, and `check` exits 1
//	n/a   — it belongs to the OTHER kind or forge, and is STATED, never silently skipped, so a
//	        half-provisioned or mis-kinded cell reads as such rather than clean
//	warn  — VISIBLE but non-fatal: it names a condition that will degrade the desks without
//	        being a precondition cellctl can assert (staying current with an upstream is an
//	        operator step), so it must not decide the exit code
//	?     — COULD-NOT-CHECK: the precondition is real but this run could not read it (no
//	        credential, an unreadable answer). It is never an ok row, and a run that has one
//	        never closes "all preconditions met"; like warn it leaves the exit code alone, so
//	        a precheck that gates on the exit code is not broken by a row it cannot act on
type checker struct {
	ok        bool
	unchecked int
	faults    int
}

func (k *checker) chk(cond bool, format string, args ...any) {
	if cond {
		fmt.Printf("  ok    %s\n", fmt.Sprintf(format, args...))
		return
	}
	fmt.Printf("  MISS  %s\n", fmt.Sprintf(format, args...))
	k.ok = false
}

func (k *checker) na(format string, args ...any) {
	fmt.Printf("  n/a   %s\n", fmt.Sprintf(format, args...))
}
func (k *checker) warn(format string, args ...any) {
	fmt.Printf("  warn  %s\n", fmt.Sprintf(format, args...))
}
func (k *checker) cnc(format string, args ...any) {
	fmt.Printf("  ?     could-not-check: %s\n", fmt.Sprintf(format, args...))
	k.unchecked++
}

// fault is a storage limit that is crossed. It is not a MISS: `up --automate` reads the exit,
// and a full scratch root must not stop every scheduled run. The summary never reads clean.
func (k *checker) fault(format string, args ...any) {
	fmt.Printf("  FAULT %s\n", fmt.Sprintf(format, args...))
	k.faults++
}

func cmdCheck(cell, cfgArg string) {
	c := loadCell(cell)
	if c.kubeSelected() {
		if cfgArg != "" {
			die("compatibility check accepts no host config directory")
		}
		c.kubeRuntime(false)
		fmt.Println("checked-clean: compatibility profile and explicit static target validated offline; effective custody and candidate image require qualification")
		return
	}
	k := &checker{ok: true}

	policy, policySource, policyErr := c.cellModelPolicy()
	if policyErr != nil {
		die("%s", policyErr)
	}
	if c.Harness == "cursor" {
		if err := cursorConfigurationError(c.Kind, c.Env.Get("CELL_PROVIDER"), policy); err != nil {
			die("check: %v", err)
		}
	}
	if policy != nil && (c.Kind == "container" || c.Kind == "scrubbed") {
		die("model policy requires a house or k8s cell")
	}
	// The cheap-default reset a boot runs first, applied read-only before any model row
	// resolves, so the rows report what the next boot runs.
	resetMoves, resetErr := c.pendingModelReset(c.Env.Get("CELL_PROVIDER"))
	modelResetRows := func() {
		if resetErr != nil {
			k.chk(false, "model reset: cell.env %v", resetErr)
		}
		for _, m := range resetMoves {
			k.warn("model reset pending: %s (the next boot writes it)", m.notice())
		}
	}

	if c.Kind == "container" {
		if cfgArg != "" {
			die("container check does not accept a host config directory")
		}
		for _, role := range c.Roles {
			rm := c.resolveRoleModel(role, c.Harness)
			if !rm.OK {
				die("%s", rm.Src)
			}
			if role == "the-desk" && c.Harness == "claude" {
				refuseOpusForTheDesk(rm.Model)
			}
			fmt.Printf("[model] role=%s harness=%s model=%s\n", role, c.Harness, rm.Model)
		}
		c.checkCellDefaults(k)
		modelResetRows()
		// Every launch of a container cell refuses CELL_ROLE_CONTEXT, so its check must say so
		// instead of passing: the row is a MISS and the exit is non-zero. The container's own
		// check still runs. Nothing is printed for a cell that does not set the key.
		if _, err := c.cellRoleContext(); err != nil {
			k.chk(false, "%s", err)
		}
		// The same for CELL_DB_DSN: a container cell cannot reach the cell database yet.
		c.checkCellDB(k)
		// Role secrets (CELL_ROLE_SECRETS): no rows unless the cell sets the keys.
		c.checkRoleSecrets(k)
		c.containerRun("check")
		if !k.ok {
			exitWith(1)
		}
		return
	}

	fmt.Printf("[check] cell=%s dir=%s kind=%s forge=%s\n", c.Name, c.Dir, c.Kind, c.Forge)
	c.checkCellDefaults(k)
	modelResetRows()
	// A scrubbed cell's whole point is that it never touches the operator's real config home —
	// this row is n/a there (checkScrubbed proves the cell's OWN config home instead), unlike
	// k8s/house where the cell's custody IS (a copy of, or a symlink to) that directory.
	// A scrubbed cell needs no operator home at all, so an unresolvable one only changes the
	// wording of its n/a row and never stops the check; the k8s/house arm still refuses.
	if c.Kind == "scrubbed" {
		real, err := configHomeFor(runtime.GOOS, c.Env)
		if err != nil {
			real = "the operator's config home"
		}
		k.na("operator config home — not applicable on a scrubbed cell (it never reads %s; see the config-home rows below)", real)
	} else {
		real := realConfigHome(c.Env)
		k.chk(isDir(real), "operator config home (symlink targets): %s", real)
	}
	k.chk(isRegular(filepath.Join(c.Config, "roster.env")), "roster: %s/roster.env", c.Config)
	k.chk(!hasBrokenSymlink(filepath.Join(c.Home, ".config")), "App key symlinks resolve")
	k.chk(c.ForgeAPIBase != "", "forge endpoint (%s): %s", c.Forge, c.ForgeAPIBase)

	// the-desk's resolved model, same precedence cmd_desk uses. `check` is deliberately never
	// affected by --model / DESK_MODEL_OVERRIDE: it has no --model flag and does not read the
	// override, so this row reports what a PLAIN boot would resolve to.
	theDeskModel := c.Env.GetOr("DESK_MODEL_the_desk", c.Env.Get("DESK_MODEL_DEFAULT"))
	if c.Harness == "cursor" {
		k.na("Claude coordinator pin — Cursor uses its own model namespace")
	} else if policy != nil {
		k.na("legacy coordinator pin — model policy takes precedence")
	} else if isOpusPin(theDeskModel) {
		k.chk(false, "the-desk model: the-desk runs on the top tier; an Opus pin is refused for the coordinator — resolved DESK_MODEL_the_desk=%s (from DESK_MODEL_the_desk or DESK_MODEL_DEFAULT); set DESK_MODEL_the_desk=fable (or another non-Opus id) in cell.env", theDeskModel)
	} else {
		k.chk(true, "the-desk model: %s", theDeskModel)
	}

	// Per-role harness + resolved-model rows (#986): what `cellctl desk <cell> <role>` (no
	// --model) would resolve to on THIS cell's harness, for every role the cell runs. A role
	// with no per-harness pin and no tier match is a MISS naming exactly what was checked,
	// surfaced HERE rather than discovered as a startup failure.
	for _, role := range c.Roles {
		if policy != nil {
			route, err := policy.Resolve(role, "", "", policyHarnessRequest(c.Harness, ""))
			if err != nil {
				k.chk(false, "%s", err)
				continue
			}
			k.chk(true, "role %s: provider=%s harness=%s model=%s effort=%s source=%s sha256=%s", role, route.Provider, route.Harness, route.Model, route.Effort, policySource, policy.SHA256)
			// The same per-role preflight `up` runs before opening windows (credential, harness
			// on PATH, Claude version floor, settings conflict scan) — a MISS here is a boot `up`
			// would refuse.
			if err := c.policyPreflight(route, policyConfigDir(c.Env, cfgArg)); err != nil {
				k.chk(false, "model policy: %s — %s", role, err)
			} else {
				k.chk(true, "model policy: %s", role)
			}
			continue
		}
		rm := c.resolveRoleModel(role, c.Harness)
		if c.Kind == "scrubbed" && c.Harness == "claude" && c.Env.Get("CELL_PROVIDER") != "" && rm.Src != rolePinKey(c.Env, "DESK_MODEL_", role) {
			if model, _ := c.providerValue(c.Env.Get("CELL_PROVIDER"), "MODEL"); model != "" {
				rm.Model, rm.Src, rm.OK = model, "provider:"+c.Env.Get("CELL_PROVIDER"), true
			}
		}
		switch {
		case !rm.OK:
			k.chk(false, "model pin: role=%s harness=%s — %s", role, c.Harness, rm.Src)
		case role == "the-desk" && c.Harness == "claude" && isOpusPin(rm.Model):
			k.chk(false, "model pin: role=%s harness=%s — the-desk runs on the top tier; an Opus pin is refused for the coordinator — resolved %s=%s; set DESK_MODEL_the_desk=fable (or another non-Opus id) in cell.env", role, c.Harness, rm.Src, rm.Model)
		default:
			k.chk(true, "model pin: role=%s harness=%s model=%s (from %s)", role, c.Harness, rm.Model, rm.Src)
		}
	}
	// Per-role starting context (#2438). No rows at all unless CELL_ROLE_CONTEXT is set.
	c.checkRoleContext(k, cfgArg, func(role string) string {
		if policy != nil {
			if route, err := policy.Resolve(role, "", "", policyHarnessRequest(c.Harness, "")); err == nil {
				return route.Harness
			}
		}
		return c.Harness
	})

	// The cell's DEFAULT provider. Unset is a legitimate n/a (Anthropic, the long-standing
	// default) rather than a MISS — a provider is opt-in per cell. Values shown are the
	// endpoint, the token env var's NAME, the model and whether the named variable is set —
	// never a token value.
	if policy != nil {
		seen := map[string]bool{}
		for _, role := range c.Roles {
			route, err := policy.Resolve(role, "", "", policyHarnessRequest(c.Harness, ""))
			if err != nil || seen[route.Provider] {
				continue
			}
			seen[route.Provider] = true
			if route.nativeAuth() {
				k.na("provider %s uses native harness authentication", route.Provider)
				continue
			}
			base, _ := c.providerValue(route.Provider, "BASE_URL")
			tokenVar, _ := c.providerValue(route.Provider, "TOKEN_ENV")
			k.chk(base != "", "provider %s endpoint: %s", route.Provider, base)
			k.chk(tokenVar != "" && c.Env.Get(tokenVar) != "", "provider %s: token environment variable %s is set", route.Provider, tokenVar)
		}
	} else if p := c.Env.Get("CELL_PROVIDER"); p != "" && c.Kind == "scrubbed" {
		_, err := c.providerCredential(p)
		k.chk(c.Harness == "claude", "scrubbed provider requires the claude harness")
		k.chk(err == nil, "scrubbed provider %s: cell-owned token file (%v)", p, err)
	} else if p := c.Env.Get("CELL_PROVIDER"); p != "" {
		baseVar, tokVar := providerVar(p, "BASE_URL"), providerVar(p, "TOKEN_ENV")
		baseVal, baseSrc := c.providerValue(p, "BASE_URL")
		tokVal, tokSrc := c.providerValue(p, "TOKEN_ENV")
		modelVal, modelSrc := c.providerValue(p, "MODEL")
		k.chk(baseVal != "", "provider %s: %s=%s (%s)", p, baseVar, orDefault(baseVal, "<unset>"), baseSrc)
		suffix := ""
		if tokVal != "" {
			suffix = "=" + tokVal
		}
		k.chk(tokVal != "", "provider %s: %s (names the token env var, never the token)%s (%s)", p, tokVar, suffix, tokSrc)
		if tokVal != "" {
			k.chk(c.Env.Get(tokVal) != "", "provider %s: $%s is set in this shell", p, tokVal)
		}
		if modelVal != "" {
			k.chk(true, "provider %s: model=%s (%s; exported as ANTHROPIC_MODEL + ANTHROPIC_DEFAULT_{OPUS,SONNET,HAIKU}_MODEL at launch)", p, modelVal, modelSrc)
		} else {
			k.na("provider %s: model — no %s and no preset; the role pin is exported as is", p, providerVar(p, "MODEL"))
		}
	} else if c.Harness == "cursor" {
		k.na("provider — Cursor uses native harness authentication")
	} else {
		k.na("provider — CELL_PROVIDER unset (Anthropic, the default; set CELL_PROVIDER + CELL_PROVIDER_<NAME>_BASE_URL/_TOKEN_ENV in cell.env to switch it)")
	}

	// The cell database pointer (CELL_DB_DSN / CELL_DB_PASSFILE). No rows unless it is set.
	c.checkCellDB(k)
	// Role secrets: a host kind binds none, so a cell that sets the keys gets a MISS.
	c.checkRoleSecrets(k)

	// Under a policy each role carries its own harness, so the checks follow the SET of
	// routed harnesses: the codex preconditions run when any role routes to codex, and a
	// Cursor row runs when any role routes to cursor, whatever order the roles resolve in.
	harnessCheck := *c
	if policy != nil {
		routed := map[string]bool{}
		for _, role := range c.Roles {
			if route, err := policy.Resolve(role, "", "", policyHarnessRequest(c.Harness, "")); err == nil {
				routed[route.Harness] = true
			}
		}
		switch {
		case routed["codex"]:
			harnessCheck.Harness = "codex"
		case c.Harness == "cursor":
			harnessCheck.Harness = "cursor"
		default:
			harnessCheck.Harness = "claude"
		}
		if routed["cursor"] && c.Harness != "cursor" {
			// A cursor cell gets its Cursor rows from the kind's own section.
			if err := cursorConfigurationError(c.Kind, "", policy); err != nil {
				k.chk(false, "a role routes to cursor: %v", err)
			} else {
				k.chk(onPath("agent"), "Cursor Agent (agent) on PATH (a role routes to cursor)")
			}
		}
	}
	harnessCheck.checkCodexHarness(k)
	switch c.Kind {
	case "house":
		c.checkHouse(k, cfgArg)
	case "peer":
		c.checkPeer(k, cfgArg)
	case "scrubbed":
		if cfgArg != "" {
			die("scrubbed check does not accept a host config directory")
		}
		c.checkScrubbed(k)
	default:
		c.checkK8s(k)
	}

	// Stream-root drift. The roots are what the desk verbs READ, and nothing in cellctl
	// advances them, so a root behind its upstream is the failure that presents as a
	// permanently stale board rather than as an error anywhere. Never fatal.
	if roots := c.Env.Get("CELL_ROOTS"); roots != "" {
		for _, e := range rootEntries(roots) {
			name, p := e[0], e[1]
			st, ok := rootsState(p)
			if !ok {
				k.na("root %s — not comparable (missing, detached HEAD, or no upstream); drift unknown", name)
				continue
			}
			if st.Behind != "0" {
				k.warn("root %s: %s is %s commit(s) BEHIND %s — the desks read this tree (fix: git -C %s merge --ff-only %s, or CELL_FF_ROOTS=1 in cell.env)", name, st.Branch, st.Behind, st.Upstream, deskkit.ShellQuote(p), deskkit.ShellQuote(st.Upstream))
			} else {
				k.chk(true, "root %s current with %s (branch %s)", name, st.Upstream, st.Branch)
			}
			if st.Ahead != "0" {
				k.warn("root %s: %s is %s commit(s) ahead of %s (unpushed work)", name, st.Branch, st.Ahead, st.Upstream)
			}
			if st.Dirty != "0" {
				k.warn("root %s: %s uncommitted change(s) in %s", name, st.Dirty, p)
			}
		}
	}

	if !c.houseMechanics() {
		k.chk(onPath("tmux"), "tmux (the always-works cockpit, and every other cockpit's fallback)")
	}
	// The COCKPIT row resolves exactly as `up` will and says why, so "which surface will my role
	// windows appear in" is answerable before booting. An explicit CELL_COCKPIT that is not
	// available is a MISS (it is what `up` would refuse on); `auto` can never MISS.
	want, src := c.cockpitWant("")
	var res cockpitResolution
	if c.Kind == "scrubbed" {
		res = c.scrubbedCockpit("")
	} else {
		res = c.resolveCockpit(want, src)
	}
	if res.Err == "" {
		if c.houseMechanics() {
			if res.Cockpit == "tmux" {
				k.chk(onPath("tmux"), "tmux (the selected cockpit)")
			} else {
				k.na("tmux — not required by selected %s cockpit", res.Cockpit)
			}
		}
		fmt.Printf("  ok    cockpit: %s (%s)\n", res.Cockpit, res.Why)
		// The same resolved value is what every role window exports as ASSAY_COCKPIT — the
		// worker-desk worktree-create arm — so the row says which arm that is, not only which
		// surface.
		if c.Kind != "scrubbed" {
			arm := res.Cockpit + " worktree create"
			if res.Cockpit == "tmux" {
				arm = "plain git worktree add, no cockpit CLI needed"
			}
			fmt.Printf("  ok    %s=%s exported into every role window (worker-desk worktree arm: %s)\n", envAssayCockpit, res.Cockpit, arm)
		}
	} else {
		fmt.Printf("  MISS  cockpit: %s\n", res.Err)
		k.ok = false
	}
	// Orca reachability is stated whenever orca is installed, whichever cockpit won: its CLI is
	// a thin client of the desktop app, and an unreachable app is why `auto` passed it over.
	if c.Kind == "scrubbed" && onPath("orca") {
		k.na("orca — not used by scrubbed cells (reachability not probed)")
	} else if onPath("orca") {
		if c.orcaReachable() {
			fmt.Println("  ok    orca desktop app reachable (its CLI is a thin client)")
		} else {
			fmt.Println("  n/a   orca on PATH but its desktop app is not reachable — auto passes it over; start the app (or 'orca serve') to use it")
		}
	} else {
		k.na("orca — not installed (auto uses herdr if present, else tmux)")
	}

	for _, link := range c.oldOwnLinks() {
		// Not a MISS: deskboot accepts a link that leads to a pinned tool, and check does not follow it.
		k.cnc("desk shims: deskboot refuses the earlier launch's link %s unless it leads to a pinned desk tool; remove it once with: rm %s", link, bashQuote(link))
	}
	if c.Deskd == "1" {
		k.chk(isExecFile(filepath.Join(c.Dir, "bin", "deskd")), "deskd binary: %s/bin/deskd", c.Dir)
		k.chk(isExecFile(filepath.Join(c.Dir, "bin", "deskcli")), "deskcli binary: %s/bin/deskcli", c.Dir)
		k.chk(c.deskdUp(), "deskd up on %s", c.DeskdAddr)
	} else {
		k.na("deskd — not required on this %s cell with DESKD=0 (set DESKD=1 in cell.env to require one)", c.Kind)
	}

	c.checkStorage(k)
	k.summary()
}

// summary closes a check: exit 1 when any row missed. A run whose only open rows are storage
// faults or could-not-check keeps exit 0 (up's precheck reads the exit) but never says "all preconditions
// met": what was not checked is not clean.
func (k *checker) summary() {
	if k.ok && k.faults > 0 {
		fmt.Printf("[check] every launch precondition that could be checked is met; %d FAULT row(s), %d could-not-check row(s) — not clean\n", k.faults, k.unchecked)
		return
	}
	if k.ok && k.unchecked > 0 {
		fmt.Printf("[check] every checked precondition met; %d could-not-check row(s) (?) — not clean until each is checked\n", k.unchecked)
		return
	}
	if k.ok {
		fmt.Println("[check] all preconditions met")
		return
	}
	fmt.Println("[check] fix the MISS rows first")
	exitWith(1)
}

// ghConfigNA is the gh-config row on a gitlab cell: the gh CLI config is GitHub custody, so a
// gitlab cell neither needs nor links one (GitLab custody is the role token store).
const ghConfigNA = "gh config link — not applicable on a gitlab cell (GitLab custody is the role token store)"

// ghConfigRow is the ONE place a k8s or house check reports the gh-config link, keyed on the
// cell's forge: a MISS when a github cell lacks it, n/a on a gitlab cell. Every arm that reports
// the row goes through here, so no check can assert this GitHub-only precondition forge-blind.
func (c *Cell) ghConfigRow(k *checker) {
	if c.Forge == "gitlab" {
		k.na(ghConfigNA)
		return
	}
	k.chk(exists(filepath.Join(c.Home, ghConfigRelPath)), "gh config linked: %s/.config/gh", c.Home)
}

// checkK8s: its own deskd, its own roster and keys, a cells.yaml slice.
func (c *Cell) checkK8s(k *checker) {
	k.chk(isDir(filepath.Join(c.Repo, ".git")), "cell.env CELL_REPO is a git checkout: %s", c.Repo)
	k.chk(isRegular(c.CellsCfg), "cells config: %s", c.CellsCfg)
	if roots := c.Env.Get("CELL_ROOTS"); roots != "" {
		k.chk(rootsValid(roots), "CELL_ROOTS well-formed (exported as DESK_ROOTS at boot)")
	} else {
		k.na("CELL_ROOTS unset — role windows boot WITHOUT DESK_ROOTS (the verbs fall back to their compiled placeholder topology)")
	}
	switch c.Forge {
	case "github":
		k.chk(isRegular(filepath.Join(c.Config, "apps.env")), "apps.env: %s/apps.env", c.Config)
		c.ghConfigRow(k)
		// The App key and the org list exist to mint deskd's per-org tokens, so they are
		// preconditions only when this cell requires a deskd.
		if c.Deskd == "1" {
			k.chk(isReadable(c.Env.GetOr("DESKD_APP_PEM", "/nonexistent")), "deskd read App key: %s", c.Env.GetOr("DESKD_APP_PEM", "unset"))
			k.chk(c.Env.Get("ORGS") != "", "orgs to mint tokens for: %s", c.Env.GetOr("ORGS", "unset"))
		} else {
			k.na("deskd read App key / orgs to mint — not applicable with DESKD=0 (no deskd on this cell)")
		}
		k.na("GitLab role token store — not applicable on a github cell")
	case "gitlab":
		k.chk(c.Env.Get("GITLAB_GROUP") != "", "GitLab group: %s", c.Env.GetOr("GITLAB_GROUP", "unset"))
		k.chk(isDir(c.Env.GetOr("GITLAB_TOKEN_STORE", "/nonexistent")), "GitLab role token store: %s", c.Env.GetOr("GITLAB_TOKEN_STORE", "unset"))
		// NOT gated on DESKD, unlike the github arm's App key: despite the deskd- prefix,
		// DESKD_GITLAB_TOKEN_FILE is ALSO the credential the boot fetch uses, and that runs with
		// DESKD=0. A gitlab cell needs this token to fetch CELL_REPO at all.
		k.chk(isReadable(c.Env.GetOr("DESKD_GITLAB_TOKEN_FILE", "/nonexistent")),
			"GitLab cell token (0600, hand-provisioned; deskd read + boot fetch credential): %s", c.Env.GetOr("DESKD_GITLAB_TOKEN_FILE", "unset"))
		// CELL_REPO's own fetch transport, not just the API token: probes the SAME credential
		// helper the boot fetch uses, so a broken/missing token is a MISS here rather than a
		// boot-time hang at an interactive Username prompt.
		k.chk(c.gitlabFetchReachable(), "GitLab fetch transport reachable (ls-remote, prompts disabled): %s", c.Repo)
		// GitHub-only preconditions on a GitLab cell are reported explicitly, never dropped: a
		// stray App PEM is a MISS (a github artifact on a gitlab cell is a misconfiguration to
		// surface), and the gh-config link is n/a.
		if pem := c.Env.Get("DESKD_APP_PEM"); pem != "" {
			k.chk(false, "stray GitHub App PEM on a gitlab cell (DESKD_APP_PEM should be unset): %s", pem)
		} else {
			k.na("GitHub App PEM — not applicable on a gitlab cell")
		}
		c.ghConfigRow(k)
	default:
		k.chk(false, "known forge (github|gitlab): %s", c.Forge)
	}
	k.chk(isExecFile(filepath.Join(deskToolsBin(c.Env), "deskboot")), "desk-tools: %s/deskboot", deskToolsBin(c.Env))
	if c.Kind == "k8s" {
		hostToolRows(k, runtime.GOOS, deskkit.InstalledTool, systemGitVersion)
	}
}

// checkHouse: the operator's own desks. What must hold is what a hand boot gets wrong — the
// checkout is a real git checkout, the roster the desk verbs will read PARSES (not merely
// exists), every stream root in the map is a checkout carrying docs/streams/, the desk verbs are
// installed, and the assay plugin is enabled for the checkout the windows will open in.
func (c *Cell) checkHouse(k *checker, cfgArg string) {
	k.chk(isGitCheckout(c.Repo), "cell.env CELL_REPO is a git checkout: %s", c.Repo)
	// Require an independent expected resource: one that is not cell-owned (the
	// cell link under any spelling, or anything inside a cell home), the same
	// test capture applies. Active desk-tool config must agree with it.
	// Directory identity still permits relative links and alternate spellings.
	real := realConfigHome(c.Env)
	active := mustResolve(configHomeFor(runtime.GOOS, c.Env))
	linkNode, nodeErr := os.Lstat(filepath.Clean(c.Config))
	linked, linkErr := os.Stat(c.Config)
	target, targetErr := os.Stat(real)
	used, usedErr := os.Stat(active)
	k.chk(nodeErr == nil && linkNode.Mode()&os.ModeSymlink != 0 &&
		!cellOwnedConfig(real, c.Home, c.Config) && linkErr == nil && targetErr == nil && usedErr == nil &&
		linked.IsDir() && target.IsDir() && os.SameFile(linked, target) && os.SameFile(used, target),
		"config home linked to the operator's: %s -> %s", c.Config, real)
	k.chk(exists(filepath.Join(c.Home, ".gitconfig")), "gitconfig linked: %s/.gitconfig", c.Home)
	c.ghConfigRow(k)
	k.chk(c.rosterParses(), "roster parses under the cell home: deskroster repos --scope scan")
	k.chk(rootsValid(c.Env.Get("CELL_ROOTS")), "CELL_ROOTS well-formed: %s", c.Env.Get("CELL_ROOTS"))
	for _, e := range rootEntries(c.Env.Get("CELL_ROOTS")) {
		k.chk(isDir(e[1]), "root %s exists: %s", e[0], e[1])
		k.chk(isDir(filepath.Join(e[1], "docs", "streams")), "root %s carries docs/streams/", e[0])
	}
	c.labelsRows(k)
	for _, v := range strings.Fields(houseVerbs) {
		k.chk(isExecFile(filepath.Join(deskToolsBin(c.Env), v)), "desk verb: %s/%s", deskToolsBin(c.Env), v)
	}
	if c.Harness == "cursor" {
		k.chk(onPath("agent"), "Cursor Agent (agent) on PATH")
		k.chk(c.cursorSkillsDiscoverable(), "Cursor role skills and bindings installed in actual role workspaces under %s/worktrees (deskinstall --harness cursor)", c.Dir)
		k.na("Claude config/plugin — not required by Cursor")
	} else if c.Harness == "codex" && c.Env.Get("CELL_MODEL_POLICY") == "" {
		k.na("Claude config/plugin — not required by Codex")
	} else {
		cfg := resolveCfg(c.Env, cfgArg)
		k.chk(onPath("claude"), "claude on PATH")
		k.chk(c.pluginEnabled(cfg), "plugin assay@assay enabled for %s (config %s)", c.Repo, cfg)
	}
	k.na("cells config / apps.env / deskd App key — not applicable on a house cell (the operator's own config home is used as is)")
}

// checkScrubbed: what a hand-composed environment gets wrong. Unlike checkHouse (which proves a
// SYMLINK resolves), a scrubbed cell's whole point is that nothing is shared with the operator's
// real config — so this proves the config home is a REAL directory at 0700, every PEM under it
// is a regular 0600 file, the roster scopes the cell to exactly one repo, the harness is logged
// in under the CELL's own home, the roster parses, every CELL_ROOTS entry resolves, the desk
// verbs are installed, and the lock/run directory is writable.
func (c *Cell) checkScrubbed(k *checker) {
	k.chk(isGitCheckout(c.Repo), "cell.env CELL_REPO is a git checkout: %s", c.Repo)
	k.chk(isDir(c.Config) && !isSymlink(c.Config), "config home is a REAL directory (never a symlink): %s", c.Config)
	k.chk(modeIs(c.Config, 0o700), "config home mode 0700: %s", c.Config)

	// Every PEM the cell's apps.env names, plus every *-app.pem present directly under the cell
	// config home — de-duplicated. None present yet is a legitimate n/a (the hand step from
	// `new`'s README has not run), never a MISS.
	var pems []string
	if matches, _ := filepath.Glob(filepath.Join(c.Config, "*-app.pem")); matches != nil {
		for _, m := range matches {
			if exists(m) || isSymlink(m) {
				pems = append(pems, m)
			}
		}
	}
	if f, err := os.Open(filepath.Join(c.Config, "apps.env")); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if i := strings.Index(line, "_PEM="); i >= 0 {
				if v := line[i+len("_PEM="):]; v != "" {
					pems = append(pems, v)
				}
			}
		}
		f.Close()
	}
	if len(pems) == 0 {
		k.na("role App PEMs — none present yet under %s (copy them in as regular 0600 files, per the cell's README)", c.Config)
	} else {
		seen := map[string]bool{}
		for _, f := range pems {
			if seen[f] {
				continue
			}
			seen[f] = true
			switch {
			case isSymlink(f):
				k.chk(false, "PEM %s is a regular file (not a symlink)", f)
			case !isRegular(f):
				k.chk(false, "PEM %s exists", f)
			default:
				k.chk(modeIs(f, 0o600), "PEM %s is regular, mode 0600", f)
			}
		}
	}

	allowed := c.rosterAllowedRepos()
	k.chk(allowed == c.Env.Get("CELL_REPO_SLUG"),
		"roster ASSAY_ALLOWED_REPOS is exactly %s (a scrubbed cell is scoped to one repo)", c.Env.Get("CELL_REPO_SLUG"))

	if c.Harness == "codex" {
		k.chk(c.codexLoggedIn(), "harness login under the cell home: codex login status (CODEX_HOME=%s/.codex)", c.Home)
	} else {
		ok := isDir(filepath.Join(c.Home, ".claude"))
		if ok {
			args, err := c.scrubbedScope(c.Home).Command([]string{"claude", "--version"})
			ok = err == nil
			if ok {
				cmd := exec.Command(args[0], args[1:]...)
				cmd.Env = []string{"HOME=" + c.Home, "CLAUDE_CONFIG_DIR=" + filepath.Join(c.Home, ".claude"), "PATH=/usr/bin:/bin", "KUBECONFIG=/dev/null"}
				cmd.Dir = c.Home
				ok = cmd.Run() == nil
			}
		}
		k.chk(ok, "harness login under the cell home: %s/.claude present, claude --version (CLAUDE_CONFIG_DIR=%s/.claude)", c.Home, c.Home)
	}
	k.chk(c.rosterParses(), "roster parses under the cell home: deskroster repos --scope scan")
	if roots := c.Env.Get("CELL_ROOTS"); roots != "" {
		k.chk(rootsValid(roots), "CELL_ROOTS well-formed: %s", roots)
		for _, e := range rootEntries(roots) {
			k.chk(isDir(e[1]), "root %s exists: %s", e[0], e[1])
			k.chk(isDir(filepath.Join(e[1], "docs", "streams")), "root %s carries docs/streams/", e[0])
		}
	} else {
		k.na("CELL_ROOTS — unset (role windows boot WITHOUT DESK_ROOTS)")
	}
	for _, v := range strings.Fields(houseVerbs) {
		k.chk(isExecFile(filepath.Join(deskToolsBin(c.Env), v)), "desk verb: %s/%s", deskToolsBin(c.Env), v)
	}
	runDir := filepath.Join(c.Dir, "run")
	k.chk(os.MkdirAll(runDir, 0o700) == nil && isWritableDir(runDir), "lock/run dir writable: %s", runDir)
}

// checkCodexHarness: run only when this cell's CELL_HARNESS is codex — a claude-only cell
// reports n/a, never silently skipped, mirroring every other kind/forge-specific block.
func (c *Cell) checkCodexHarness(k *checker) {
	if c.Harness != "codex" {
		k.na("codex harness preconditions — CELL_HARNESS=%s (set CELL_HARNESS=codex in cell.env, or --harness codex per run, to require them)", c.Harness)
		return
	}
	k.chk(onPath("codex"), "codex on PATH")
	if c.Kind == "scrubbed" {
		// One row naming why: the Codex rows below fail on the same error (codexProbeCtx).
		if _, _, err := c.codexProbeEnv(); err != nil {
			k.chk(false, "codex probe environment composes for this cell: %v", err)
		}
	}
	k.chk(onPath("codex") && c.codexProbe("", "--version").Run() == nil, "codex --version")
	// A saved login passes `codex login status` even when its credential can no longer be
	// refreshed; only a real call shows that, and `cellctl smoke` (scrubbed cells) makes one.
	authed := onPath("codex") && c.codexLoggedIn()
	if c.Kind == "scrubbed" {
		k.chk(authed, "codex authenticated (codex login status, or equivalent) under CODEX_HOME=%s/.codex — a saved login can pass here and still fail to refresh; cellctl smoke %s proves it answers", c.Home, c.Name)
	} else {
		k.chk(authed, "codex authenticated (codex login status, or equivalent) — a saved login can pass here and still fail to refresh")
	}
	k.chk(c.codexMultiAgentOn(), "Codex multi_agent effective state is enabled (codex features list)")
	for _, role := range c.Roles {
		args, err := c.codexCapacityArgs(role)
		if err != nil {
			k.chk(false, "Codex %s capacity: %v", role, err)
			continue
		}
		k.chk(true, "Codex %s launch capacity: %s (cell roster; excludes primary thread)", role, args[1])
	}
	k.chk(fileContains(filepath.Join(c.Repo, "AGENTS.md"), "Assay resident operating rules"),
		"resident-rules fragment present: %s/AGENTS.md", c.Repo)
	if c.Kind == "scrubbed" {
		k.chk(c.codexSkillsDiscoverable(), "skills discoverable: marketplace plugin assay@assay, or .agents/skills/ placed (CODEX_HOME=%s/.codex)", c.Home)
	} else {
		k.chk(c.codexSkillsDiscoverable(), "skills discoverable: marketplace plugin assay@assay, or .agents/skills/ placed")
	}
}

// codexProbe is the one way a `check` row runs the Codex CLI (#8114): in the Codex home and
// PATH the cell's launch gives the harness, so the row reads what a launch will read. A
// scrubbed launch composes CODEX_HOME=<cell home>/.codex and scrubbedComposedPath's PATH (its
// trailing part is CELL_PATH), and the binary is resolved on that PATH. As in `cellctl smoke`,
// a scrubbed probe is handed only the composed allowlist (scrubbedComposeEnvOn), never the
// checker's own environment: the composed PATH starts in the cell's shim directory. A house or
// k8s launch keeps the operator's own Codex home (codexCommandEnvironment), which is the
// checker's own environment. Run in the checker's environment, a scrubbed row read the caller's
// ~/.codex: a false MISS from a shell with none, a false pass from the operator's own.
func (c *Cell) codexProbe(dir string, args ...string) *exec.Cmd {
	return c.codexProbeCtx(context.Background(), dir, args...)
}

func (c *Cell) codexProbeCtx(ctx context.Context, dir string, args ...string) *exec.Cmd {
	if c.Kind != "scrubbed" {
		bin := "codex" // the checker's own PATH and environment: a house or k8s launch's
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		cmd.Env = os.Environ()
		return cmd
	}
	path, env, err := c.codexProbeEnv()
	cmd := codexCmdOn(ctx, c.Home, path, env, args...)
	if err == nil && cmd.Err == nil {
		var isolated []string
		isolated, err = c.scrubbedScope(c.Home).Command(cmd.Args)
		if err == nil {
			cmd = exec.CommandContext(ctx, isolated[0], isolated[1:]...)
			cmd.Dir = c.Home
			cmd.Env = env
		}
	}
	if err != nil {
		// The cell's environment cannot be composed: fail the row with that reason. The
		// checker's own environment is never a fallback (env is empty here).
		cmd.Err = err
	}
	return cmd
}

// codexCmdOn is a Codex run resolved on the composed PATH path and handed exactly env. A codex
// not on that PATH fails the run as an unfindable harness does, rather than let the bare name
// resolve on this process's own PATH.
func codexCmdOn(ctx context.Context, dir, path string, env []string, args ...string) *exec.Cmd {
	bin, found := lookPathIn("codex", path)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	if !found {
		cmd.Err = &exec.Error{Name: "codex", Err: exec.ErrNotFound}
	}
	return cmd
}

// codexProbeEnv is a scrubbed probe's composed PATH and environment, or why this cell's
// environment cannot be composed (an unresolvable Go cache policy, an unexportable forge
// endpoint). On an error the environment is empty, never the checker's own.
func (c *Cell) codexProbeEnv() (string, []string, error) {
	harnessDir := ""
	if p, err := exec.LookPath("codex"); err == nil {
		if abs, aerr := filepath.Abs(filepath.Dir(p)); aerr == nil {
			harnessDir = abs
		}
	}
	path := c.scrubbedComposedPath(harnessDir)
	ce, err := c.scrubbedComposeEnvOn(path, "check", "codex", c.Name+"-check")
	if err != nil {
		return path, []string{}, err
	}
	return path, ce.Pairs, nil
}

// lookPathIn resolves name on the given PATH value rather than this process's own, and reports
// whether it found it. Only absolute entries are searched. The oracle's `env -i PATH=… codex`
// would also search a relative entry; the composed PATH has none (shim, desk-tools bin,
// absolute harness dir, then the system tail), so the two agree in practice.
func lookPathIn(name, path string) (string, bool) {
	for _, d := range filepath.SplitList(path) {
		if !filepath.IsAbs(d) {
			continue
		}
		if p, err := exec.LookPath(filepath.Join(d, name)); err == nil {
			return p, true
		}
	}
	return name, false
}

// codexLoggedIn: `codex login status`, or its --json form, under codexProbe's environment.
func (c *Cell) codexLoggedIn() bool {
	return c.codexProbe("", "login", "status").Run() == nil ||
		c.codexProbe("", "login", "status", "--json").Run() == nil
}

// codexHelpHas is helpHas for the Codex CLI, run under codexProbe's environment.
func (c *Cell) codexHelpHas(tok string, args ...string) bool {
	var out bytes.Buffer
	cmd := c.codexProbe("", append(args, "--help")...)
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run()
	return helpAdvertises(out.String(), tok)
}

// codexSkillsDiscoverable: either discovery arm satisfies invoke-by-name — arm A (marketplace
// plugin assay@assay installed) or arm B (skills copied into the checkout's .agents/skills/).
// Checked against CELL_REPO, the checkout the role worktree is cut from.
func (c *Cell) codexSkillsDiscoverable() bool {
	if onPath("codex") && c.codexHelpHas("list", "plugin") {
		cmd := c.codexProbe(c.Repo, "plugin", "list")
		if out, err := cmd.Output(); err == nil && strings.Contains(strings.ToLower(string(out)), "assay") {
			return true
		}
	}
	entries, err := os.ReadDir(filepath.Join(c.Repo, ".agents", "skills"))
	if err != nil {
		return false
	}
	for _, en := range entries {
		if en.IsDir() {
			return true
		}
	}
	return false
}

// ---- small filesystem predicates, one spelling each ----

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isRegular(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func isSymlink(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&os.ModeSymlink != 0
}

func isReadable(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func isWritableDir(p string) bool {
	probe := filepath.Join(p, ".cellctl-write-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	f.Close()
	_ = os.Remove(probe)
	return true
}

func modeIs(p string, want os.FileMode) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().Perm() == want
}

// hasBrokenSymlink walks a tree looking for a symlink whose target does not resolve — the
// oracle's `find … -type l ! -exec test -e {} \; -print`.
func hasBrokenSymlink(root string) bool {
	found := false
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return nil
		}
		if _, serr := os.Stat(p); serr != nil {
			found = true
		}
		return nil
	})
	return found
}

func fileContains(p, needle string) bool {
	raw, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), needle)
}
