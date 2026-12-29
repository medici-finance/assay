// Command deskroster manages a self-declared session roster.
//
// Each desk session declares what it's working on via set/drop; list joins
// the roster with live GitHub PR state and dispatch claims to answer
// "open work -> session" without a manual round-trip.
//
// Storage is OUT-OF-GIT: ~/.config/assay/roster/<session>.json.
// This is runtime machine-local state, never committed.
//
// Exit codes (deskkit contract): 0 success/noop, 3 disabled,
// 4 rate-limited, 5 refused, 6 unverifiable.
package main

import (
	"fmt"
	"os"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

const usage = `deskroster — self-declared open-work → session roster (out-of-git).

Each desk session declares what it's working on; list joins the roster with
live GitHub PR state and dispatch claims for a full "who owns what" view.

USAGE:
  deskroster set   --repo R --pr N --what "..." [--role "..."] [--session NAME]
  deskroster set   --role LOOP --width N
  deskroster drop  --repo R --pr N [--session NAME]
  deskroster list
  deskroster mine  [--session NAME]
  deskroster width --role LOOP [--verbose]
  deskroster capacity --role LOOP --repo R[,R...] [--in-flight N] [--depth N] [--held N] [--continuation N]
  deskroster repos [--scope write|scan|topology|roots|all]
  deskroster apps
  deskroster preflight --role R [--root DIR] [--repo OWNER/NAME] [--remote NAME] [--branch NAME]
  deskroster liveness --repo OWNER/NAME
  deskroster --version

"width" is the agent-pool size of one desk LOOP — how many subagents that window
runs concurrently. It is the knob the coordinator moves when "deskboard throughput"
names a stage as the bottleneck, and the value that loop re-reads every tick.
Widths are bounded: a width the role's write budget or the shared App token's
concurrency ceiling cannot carry is REFUSED (exit 5) naming the maximum it will
accept, and a tripped circuit breaker pins the width at what is already in flight
until it clears. Widening is never a way to buy budget.

"capacity" is the READ-ONLY landing-capacity view: for each repo it reads the meters the
loop's landing write is gated by (the gate's own plan, never a copied cap), and prints each
meter's use, the remaining writes, the in-flight reservations, the further items that fit
and, with --depth, advice bounded by the actionable depth, that capacity and the roster
maximum. It is dated and scoped to this host's audit ledger; the forge's own quota and
other hosts' writes are printed as unknown. An exhausted or unreadable meter never reads
as spare capacity, held or continuation work is never a dispatch lane, and the view
changes no width and no limit. An unreadable meter exits 6.

A set width DECAYS: it is honoured for one hour and then the loop reads its shipped
default again, so a coordinator that died cannot leave a pool permanently wide.
Defaults live in ONE place (internal/deskkit/width.go) — the skill bodies point at
that table rather than stating a number that could drift from it.

"repos --scope roots" prints the configured board-root map: DESK_ROOTS replaces
the compiled defaults, with malformed or disallowed entries refused before output.
"topology" stays the compiled inventory; "all" retains write, scan and topology.

"repos" and "apps" PRINT THE LIVE SETS the tools actually use, so a skill, a
runbook or a session can READ them instead of carrying its own list. Carrying a
list is the defect: the desk skills' repo rosters had drifted from the tools' set
in BOTH directions (#258) — naming repos the tools refuse to act on (phantom
coverage) while omitting one they do (a monitoring blind spot). A list you print
cannot drift from the list you enforce.

preflight is the OPERATING-ENVELOPE check, run BEFORE any work is claimed:
five three-state checks (cold token mint, App scopes vs the role's duties, a
read-only write-transport probe, commit identity, declared sibling checkouts),
each with a named remediation. Red = could-not-run for the whole pass: one line,
exit 6, nothing claimed. "deskroster preflight --help" exits 0.

"liveness" is a read-only NOTICE surface: it asks GitHub what it CURRENTLY says about
every trusted login the roster configures (Humans, Bless, Bots) and prints a NOTICE for
each one that is not exactly what the roster expects (deleted, renamed, reclaimed,
unpinned). It never gates and never changes TrustedAuthor/TrustedHumanAuthor/Blessed's
verdict — see tools/desk/README.md's "Roster liveness" section. GitHub-only in this
version; a non-GitHub-backed --repo prints one explicit line rather than skipping silently.

Session resolution: --session flag → $DESK_SESSION → $CLAUDE_SESSION_ID.
An explicit --session always wins over an inherited environment variable.
Unresolvable → exit 6 (never guess a session identity).

Storage (out-of-git, machine-local): ~/.config/assay/roster/<session>.json

Exit: 0 ok/noop · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`

func main() {
	os.Exit(deskkit.PerfRun("deskroster", nil, os.Args[1:], func([]string) int {
		// The roster class is an EXPLICIT declaration, never the zero value by accident
		// (a correctness review found: SetToolClass had no caller anywhere,
		// so "ClassWrite is the safe default" was true only by luck). This tool ACTS on
		// the roster, so it is ciEligible=false: it reads the config-home file and never
		// the environment, in CI as well as locally.
		deskkit.SetToolClass(deskkit.ClassForTool(false))
		standingOrders = orders.ForSession
		// P3: echo the effective roster once per run. Every tool that reads a configured
		// control surface echoes it — a value that lives in settings rather than in a diff
		// is only visible at RUN time, and a NARROWING must be as visible as a widening.
		deskkit.EchoEffectiveConfig(os.Stderr)
		if !deskkit.CheckVerbActivation(os.Stderr) {
			return deskkit.ExitUnverifiable
		}
		return run(os.Args[1:])
	}))
}

func run(args []string) int {
	// --version / help are pure reads: no kill-switch gate, no audit line.
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		sha, built := deskkit.Version()
		fmt.Printf("deskroster sourceSHA=%s builtAt=%s releaseTag=%s\n", sha, built, deskkit.ReleaseTagOrDev())
		return deskkit.ExitOK
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(os.Stderr, usage)
		if len(args) == 0 {
			return deskkit.ExitRefused
		}
		return deskkit.ExitOK
	}

	// kill-switch check is the FIRST action (before flag parsing).
	if err := deskkit.Guard(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return deskkit.ExitCodeOf(err)
	}

	// Running from source (go run / unstamped) is a drift risk.
	deskkit.WarnIfUnpinned(os.Stderr)

	sub, rest := args[0], args[1:]
	var err error
	switch sub {
	case "set":
		err = cmdSet(rest)
	case "drop":
		err = cmdDrop(rest)
	case "list":
		err = cmdList()
	case "mine":
		err = cmdMine(rest)
	case "repos":
		err = cmdRepos(rest)
	case "apps":
		err = cmdApps(rest)
	case "width":
		err = cmdWidth(rest)
	case "capacity":
		err = cmdCapacity(rest)
	case "preflight":
		err = cmdPreflight(rest)
	case "liveness":
		err = cmdLiveness(rest)
	default:
		fmt.Fprintf(os.Stderr, "deskroster: unknown subcommand %q\n\n%s\n", sub, usage)
		return deskkit.ExitRefused
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
	}
	return deskkit.ExitCodeOf(err)
}
