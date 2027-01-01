// Command deskboot is the BOOT-seam adapter verb for the desk drain loops.
//
// WHAT IT IS. Every desk role opens its window with the same six-step ceremony — declare
// the loop identity, prune stale worktrees, lock this session's worktree, register the
// role on the roster, run the operating-envelope preflight, prove a token mints — and then
// reads the board. That ceremony was carried as ~40-90 lines of prose in each role's
// skill, five copies of one procedure, and five copies drift. deskboot is the one
// implementation: two sessions booting the same role now execute the same steps in the
// same order, because the machinery is COMPUTED rather than re-interpreted.
//
// THE ENGINE SEAM. The drain engine's contract has a pre-loop phase (boot) before its
// per-item Dispatch and its per-result Land. deskboot is the ADAPTER a loop's boot phase
// calls; it is not an engine hook, and the engine's Go API is not its interface. Desk
// skills and desk sessions bind to this CLI, never to the engine internals — which is what
// lets the engine change shape underneath without a prose rewrite.
//
// FAIL CLOSED, WITH THE STEP NAMED. Exit 0 means the WHOLE boot completed. Any other exit
// names the step that stopped it and what to do about it. There is no partial success and
// no silent state: a boot that got through four steps and could not do the fifth is a
// FAILED boot, because the role is then operating with an envelope nobody checked. The
// half-booted desk that claims work anyway is the failure mode this verb exists to remove.
//
// WHAT IT DOES NOT DO. It never claims work, never files an issue about the desk's own
// envelope (each failing check already names its own remedy), never prints a token value,
// and never retries a rejected probe under another identity. A probe REJECTION is a STOP.
//
// Exit codes (deskkit contract): 0 boot complete · 3 disabled · 5 refused (a precondition
// the caller controls: unknown role, loop identity unset or mismatched, shared checkout) ·
// 6 unverifiable (a step ran and could not be proven green — a red preflight, a mint that
// did not produce a usable token, a board fetch that failed). See deskkit/exitcodes.go.
package main

import (
	"fmt"
	"os"

	"github.com/medici-finance/assay/perfrec"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

const usage = `deskboot — one command for a desk role's boot sequence (engine seam: BOOT).

USAGE:
  deskboot <role> [--root DIR] [--repo OWNER/NAME] [--quiet] [--dry-run]
  deskboot --version

<role> is the LOOP name the role presents in $DESK_LOOP — one of the names the kill
switch knows (deskboot --help prints the live set below). The token/preflight role is
DERIVED from it, so a session names its role once and cannot spell the two halves apart.

STEPS, in order. Each prints one line; the first red one stops the boot and NAMES itself.

  1 loop-identity     $DESK_LOOP is set and resolves to <role>'s loop class, so a
                      STOP.<name> flag a human is holding actually halts this session.
  2 worktree-prune    ` + "`deskwt prune`" + ` — bounded worktree growth. Only fully-merged
                      worktrees are removed, and none that holds an uncommitted or
                      untracked file, or an ignored one that nothing rebuilds. The
                      same sweep collects stale LOCAL branches whose content is provably
                      on origin/main (merged, or every patch already landed); unique-patch
                      branches, main/master, and anything checked out anywhere are kept.
  3 worktree-lock     locks THIS session's worktree so the prune supervisor cannot
                      reclaim it underneath a live desk. Refuses to boot in the shared
                      checkout — isolate first: the refusal names the exact fix,
                      ` + "`deskwt role-init <role> --repo-root <path>`" + ` (and
                      ` + "`cellctl desk <cell> <role>`" + ` when cellctl is on PATH).
  4 roster-set        ` + "`deskroster set --role <role>`" + ` — self-declares the session so
                      "who owns this desk" is answerable without a round-trip.
  5 roster-preflight  ` + "`deskroster preflight --role <token-role> --root <root>`" + ` — the
                      five-check operating envelope. A red preflight is could-not-run for
                      the WHOLE pass: nothing is claimed.
  6 token-mint        ` + "`desktoken <token-role> --repo <repo>`" + ` — proves the role's App
                      token mints from THIS shell before auto-mode tightens. Prints the
                      cache PATH and its age; never the token value.
  7 board-fetch       fetches origin/main read-only and summarises the board at
                      FETCH_HEAD. Read-only by construction: a write-mode board regen from
                      a session home strews generated files across the shared checkout.
  8 worktree-current  proves THIS tree is the main step 7 read: HEAD contains FETCH_HEAD
                      and the worktree's .assay-versions equals FETCH_HEAD's. A tree behind
                      main used to boot green and silent, then read STALE:drift on its
                      first board read while its loop refused every flip. Refuses (exit 6)
                      naming the one-line self-heal, run in the worktree:
                      ` + "`git merge refs/remotes/origin/main`" + ` — merge, never rebase.
                      Read-only: it reports, it never merges for you (` + "`cellctl desk`" + `
                      merges at boot; this proves it did).
  9 first-sweep-prereqs  proves the setup the role's first sweep reads exists:
                      the roster's ASSAY_REPO_FORGES names a forge for <repo> (roster
                      only — desksupervise's stop inspection never takes the origin host),
                      and desk-tools provenance resolves — a desk-tools (or
                      desk-tools-<os>-<arch>) pin line, a full-commit desk-tools-source
                      line, or the in-tree refs/remotes/origin/main:tools/desk. A
                      statusgen-only pin file is not provenance, however well it matches
                      main's. Refuses (exit 6) naming every gap and its remedy. Read-only.
 10 binary-pin        classifies every cell shim by the path it execs (never by what the
                      binary prints): under DESK_TOOLS_BIN is pinned, under the hotfix
                      overlay is a local hotfix, anywhere else refuses (exit 6). Prints
                      ` + "`binary-pin OK: all pinned (<pin>)`" + ` or, per hotfix, ` + "`binary-pin: running hotfix\n                      <tool> <tag> over pin <pin> (source <sha12>, expires <date>)`" + `, and refuses (exit 6)
                      a hotfix that is not root-owned, was tampered with, outlived its pin,
                      expired, exceeds the ruled ceiling, carries another source rule, or
                      whose source the forge no longer reports on main. Read-only; runs no
                      hotfix binary.

--dry-run prints the plan (every step, its command, and the derived role/repo) and stops
before step 2 — nothing is pruned, locked, registered, minted or fetched.
--quiet suppresses the per-step OK lines; failures and the summary always print.

Exit: 0 boot complete · 3 disabled · 5 refused (caller precondition) · 6 unverifiable
(a step ran and could not be proven green — including a worktree behind origin/main, or a
setup missing what the first sweep reads).`

// perfVerbs is deskboot's registered first-argument set for the opt-in local perf record
// (deskkit.PerfRun): the role names it boots (the compiled roster knownRoles
// derives) plus --version/--help. args[0] is recorded only when it is one of these, and as
// "other" otherwise, so no argv text can reach the record.
func perfVerbs() []string { return append(knownRoles(), "--version", "--help") }

func main() {
	selected := perfrec.ResolveContext(perfrec.ContextInput{})

	// Explicit roster class: deskboot ACTS on the roster (it registers a role and
	// resolves the repo set), so ciEligible=false — it reads the config-home file and
	// never the environment, in CI as well as locally.
	deskkit.SetToolClass(deskkit.ClassForTool(false))
	standingOrders = orders.ForSession
	// Echo the effective roster once per run: a control surface that lives in settings
	// rather than in a diff is only visible at RUN time.
	deskkit.EchoEffectiveConfig(os.Stderr)
	if !deskkit.CheckVerbActivation(os.Stderr) {
		os.Exit(deskkit.ExitUnverifiable)
	}
	os.Exit(deskkit.PerfRunMeasured("deskboot", perfVerbs(), os.Args[1:], func(a []string, measurement *perfrec.Session) (int, perfrec.Context) {
		sink := func(c perfrec.Context) {
			selected = c
			if measurement != nil {
				measurement.SelectContext(c)
			}
		}
		return runSelected(a, sink), selected
	}))
}

func run(args []string) int { return runSelected(args, nil) }

func runSelected(args []string, sink func(perfrec.Context)) int {
	// --version / help are pure reads: no kill-switch gate, no audit line.
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		sha, built := deskkit.Version()
		fmt.Printf("deskboot sourceSHA=%s builtAt=%s releaseTag=%s\n", sha, built, deskkit.ReleaseTagOrDev())
		return deskkit.ExitOK
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(os.Stderr, usage)
		fmt.Fprintln(os.Stderr, "\nKNOWN ROLES (derived from the kill switch's loop roster):")
		for _, r := range knownRoles() {
			fmt.Fprintf(os.Stderr, "  %-16s token-role %s\n", r, tokenRoleFor(r))
		}
		if len(args) == 0 {
			return deskkit.ExitRefused
		}
		return deskkit.ExitOK
	}

	// The kill-switch check is the FIRST gated action. Guard writes its own
	// result=disabled audit line and maps to exit 3.
	if err := deskkit.Guard(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Running from source (go run / unstamped) is a drift risk — say so loudly.
	deskkit.WarnIfUnpinned(os.Stderr)

	err := cmdBoot(args, sink)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
	}
	return deskkit.ExitCodeOf(err)
}
