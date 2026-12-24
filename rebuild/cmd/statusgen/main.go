// Command statusgen checks the streams of a repository and writes its board.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/board"
)

// Set at link time.
var (
	statusgenVersion       = "dev"
	statusgenBuiltAt       = ""
	statusgenHotfixExpires = ""
)

func gapExit(what ...string) int {
	for _, w := range what {
		fmt.Fprintln(os.Stderr, "statusgen: not rebuilt yet:", w)
	}
	return board.NotRebuilt
}

func fail(code int, format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "statusgen: "+format+"\n", a...)
	return code
}

func main() {
	startPerf()
	checkHotfix()
	board.Version = statusgenVersion
	code := 0
	if missing := board.Guard(func() { code = run(os.Args[1:]) }); missing != "" {
		code = gapExit(missing)
	}
	exit(code)
}

func exit(code int) {
	recordPerf(code)
	os.Exit(code)
}

func run(argv []string) int {
	if len(argv) > 0 && argv[0] != "" && !strings.HasPrefix(argv[0], "-") || slices.Equal(argv, []string{"--version"}) ||
		slices.Equal(argv, []string{"--version", "--json"}) {
		return subcommand(argv[0], argv[1:])
	}
	a, code, done := parse(argv)
	if done {
		return code
	}
	return a.run()
}

func subcommand(name string, args []string) int {
	switch strings.TrimPrefix(name, "--") {
	case "version":
		if len(args) == 0 {
			fmt.Println(board.Version)
			return 0
		}
		if slices.Equal(args, []string{"--json"}) {
			fmt.Println(board.VersionJSON())
			return 0
		}
	}
	if verb := verbs[name]; verb != nil {
		return verb(args, os.Stdout, os.Stderr)
	}
	if slices.Contains(unbuiltSubcommands, name) {
		return gapExit("the subcommand " + name)
	}
	fmt.Fprintf(os.Stderr, "statusgen: unknown subcommand %q\n", name)
	fmt.Fprintln(os.Stderr, "known subcommands: init, newbrief, verifyrun, verifyclosure, evidenceverdict, verifyflip, mergecheck, shardcheck, conform, "+
		"brief, context, backfill, reconcile, lifecycle-preflight, regen, migrate, lint, verify-gate-close, acceptance-route, human-name, "+
		"milestone-report, enforcement-status, phantoms, preview-stamps, version")
	fmt.Fprintln(os.Stderr, "(for the default regenerate, pass flags only — e.g. --root DIR, --check, --lint)")
	return 2
}

// verbs are the subcommands that are built.
var verbs = map[string]func(args []string, stdout, stderr io.Writer) int{
	"acceptance-route":    board.AcceptanceRoute,
	"backfill":            board.Backfill,
	"brief":               board.BriefInfo,
	"conform":             board.Conform,
	"context":             board.Context,
	"delivery-bind":       board.DeliveryBind,
	"enforcement-status":  board.EnforcementStatus,
	"evidenceverdict":     board.EvidenceVerdict,
	"human-name":          board.HumanName,
	"init":                board.Init,
	"instance":            board.Instance,
	"lifecycle-preflight": board.LifecyclePreflight,
	"lint":                board.NamedLint,
	"mergecheck":          board.MergeCheck,
	"migrate":             board.Migrate,
	"milestone-report":    board.MilestoneReport,
	"newbrief":            board.NewBrief,
	"outcomes":            board.Outcomes,
	"patterns":            board.Patterns,
	"phantoms":            board.Phantoms,
	"preview-stamps":      board.PreviewStamps,
	"receipt":             board.Receipt,
	"reconcile":           board.Reconcile,
	"regen":               board.Regen,
	"rowread":             board.RowRead,
	"runtime-resource":    board.RuntimeResource,
	"shardcheck":          board.ShardCheck,
	"verify-gate-close":   board.VerifyGateClose,
	"verifyclosure":       board.VerifyClosure,
	"verifyflip":          board.VerifyFlip,
	"verifyrun":           board.VerifyRun,
	board.OfflineVerb:     board.EnterOffline,
	"withdrawal-audit":    board.WithdrawalAudit,
	"witnessdigest":       board.WitnessDigest,
}

var unbuiltSubcommands = []string{"__verifyrun-contract-stage"}

func (a *line) run() int {
	switch {
	case a.str("coverage-replay-at") != "" && (!a.on("coverage") || a.str("brief") == "" || a.on("consumers") || a.on("lint")):
		return fail(2, "--coverage-replay-at requires --coverage and --brief, and cannot be used with --consumers or --lint")
	case a.str("delivery") != "" && !a.on("consumers"):
		return fail(2, "--delivery requires --consumers")
	case a.str("bottleneck-out") != "" && !a.on("bottleneck"):
		return fail(2, "--bottleneck-out requires --bottleneck")
	}
	cfg := board.LoadConfig(os.Getenv("GITHUB_ACTIONS") == "true" && !a.on("scan-issues"))
	for _, line := range cfg.Lines() {
		fmt.Fprintln(os.Stderr, line)
	}
	lint, base := a.on("lint"), a.str("diff-base")
	if lint && len(cfg.Problems) > 0 {
		fmt.Println("LINT: REFUSED configuration; trust-dependent checks could-not-check")
		return fail(5, "configuration REFUSED; trust-dependent checks could-not-check")
	}
	roots := a.all("root")
	for i, r := range roots {
		if slices.Contains(roots[:i], r) {
			return fail(2, "--root %q given twice — each root must be distinct", r)
		}
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}
	switch {
	case a.str("record-base") != "" && (!lint || base != ""):
		return fail(2, "--record-base is set by --diff-base on its inner --lint runs; it does not combine with --diff-base or another mode")
	case a.on("all") && !lint:
		return fail(2, "--all is only valid with --lint")
	case lint && a.on("json") && (len(roots) > 1 || base != ""):
		return fail(2, "--lint --json reports one root's findings; it does not combine with --diff-base or multiple roots")
	}
	if len(roots) > 1 {
		names := []string{}
		for _, m := range modes {
			if m.oneRoot && a.wants(m.flag) {
				names = append(names, "--"+m.flag)
			}
		}
		if slices.Sort(names); len(names) > 0 {
			return fail(2, "%s accepts exactly one --root; got %d. Run it once per root — no sub-command narrows to the first root.", names[0], len(roots))
		}
	}
	if a.on("consumer-receipts") && a.str("drive-snapshot") != "" {
		return fail(2, "--consumer-receipts reads the forge; --drive-snapshot is offline and does not take it")
	}
	return a.dispatch(cfg, roots)
}

func (a *line) wants(name string) bool {
	switch v := a.get(name).(type) {
	case bool:
		return v
	case string:
		return v != ""
	}
	return false
}

func (a *line) options() board.Options {
	or := func(n, least, otherwise int) int {
		if n < least {
			return otherwise
		}
		return n
	}
	span := or(a.num("span"), 1, 20)
	return board.Options{Budget: a.all("budget"), Scope: a.str("scope"), AllowEmptyRoot: a.on("allow-empty-root"), RequireClaims: a.on("require-claims"),
		RecordBase: a.str("record-base"), ShowAll: a.on("all"), JSON: a.on("json"), StaleIssueDays: or(a.num("stale-issue-days"), 0, 7), Span: span,
		Overflow: or(a.num("overflow-threshold"), 0, span), StandingAge: or(a.num("standing-age-days"), 0, 7), Flood: or(a.num("flood-threshold"), 0, 7),
		Siblings: a.all("sibling-root"), SiblingMerge: a.on("sibling-merge"), RoleClaims: a.on("role-claims"),
		Forge: a.on("forge"), Receipts: a.on("consumer-receipts") && a.on("forge"), Approvals: a.on("acceptance-forge")}
}

func (a *line) dispatch(cfg *board.Config, roots []string) int {
	opts := a.options()
	health, err := board.ParseMainHealth(a.str("main-health"))
	if err != nil {
		return fail(2, "%v", err)
	}
	opts.MainHealth = health
	for _, spec := range opts.Budget {
		if _, _, err := board.ParseBudget(spec); err != nil {
			return fail(2, "%v", err)
		}
	}
	for _, m := range modes {
		if m.flag == "" {
			if text, code := m.check(a); code != 0 {
				return fail(code, "%s", text)
			}
			continue
		}
		if !a.wants(m.flag) {
			continue
		}
		if m.run == nil {
			return gapExit("--" + m.flag)
		}
		v := board.NewView(roots[0], cfg, opts)
		code := m.run(a, v)
		if missing := v.Unbuilt(); len(missing) > 0 {
			return gapExit(missing...)
		}
		return code
	}
	return a.board(cfg, roots, opts)
}

// mode is a report or an act asked for by one flag, in the order the flags are looked at. One without a flag is a check on the way.
type mode struct {
	flag    string
	oneRoot bool
	run     func(*line, *board.View) int
	check   func(*line) (text string, code int)
}

func refuseWhen(bad func(*line) bool, text string) mode {
	return mode{check: func(a *line) (string, int) {
		if bad(a) {
			return text, 2
		}
		return "", 0
	}}
}

func plain(report func(*board.View) int) func(*line, *board.View) int {
	return func(_ *line, v *board.View) int { return report(v) }
}

func backlog(a *line, v *board.View) int {
	return v.Backlog(a.str("history"), a.str("since"), a.on("daily") && !a.on("weekly"))
}

func metric(name string) mode {
	return mode{flag: name, oneRoot: true, run: func(a *line, v *board.View) int { return v.Metric(name, a.str("since"), a.str("until")) }}
}

// filing prints issues to file, leaving out those whose marker is in the file named by another flag.
func filing(name string, issues func(*board.View, string) int, markers string) mode {
	return mode{flag: name, oneRoot: true, run: func(a *line, v *board.View) int { return issues(v, a.str(markers)) }}
}

func consumers(a *line, v *board.View) int {
	q := board.ConsumerQuery{Base: a.str("base"), Brief: a.str("brief"), Delivery: a.str("delivery")}
	q.Derive = q.Brief != ""
	code := 0
	a.flags.Visit(func(f *flag.Flag) {
		if !slices.Contains([]string{"base", "delivery", "brief"}, f.Name) || code != 0 {
			return
		}
		if f.Value.String() == "" {
			code = fail(2, "--consumers: COULD-NOT-CHECK: explicit --%s is empty", f.Name)
		}
		q.Derive = q.Derive && f.Name != "base"
	})
	if code != 0 {
		return code
	}
	return v.Consumers(q)
}

func exportEvidence(a *line, v *board.View) int {
	args := a.flags.Args()
	if len(args) < 2 {
		return fail(2, "--export-evidence requires two positional arguments: <from> <to> (YYYY-MM-DD)")
	}
	out, stamp := "", ""
	for i := 2; i+1 < len(args); i++ {
		switch args[i] {
		case "-o":
			out = args[i+1]
		case "-generated":
			stamp = args[i+1]
		}
	}
	if out == "" {
		return fail(2, "--export-evidence requires -o <output>")
	}
	at, code := generated(stamp)
	if code != 0 {
		return code
	}
	return v.ExportEvidence(args[0], args[1], out, at)
}

func exportPack(a *line, v *board.View) int {
	if strings.TrimSpace(a.str("release")) == "" {
		return fail(2, "--export-audit-pack requires -release <tag>")
	}
	if strings.TrimSpace(a.str("o")) == "" {
		return fail(2, "--export-audit-pack requires -o <output>")
	}
	stamp := a.str("generated")
	if strings.TrimSpace(stamp) == "" {
		stamp = ""
	}
	at, code := generated(stamp)
	if code != 0 {
		return code
	}
	return v.ExportAuditPack(a.str("release"), a.str("o"), at)
}

func generated(stamp string) (at time.Time, code int) {
	if stamp == "" {
		return at, 0
	}
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return at, fail(2, "-generated must be RFC3339 (e.g. 2026-08-03T00:00:00Z), got %q", stamp)
	}
	return at, 0
}

var modes = []mode{
	{flag: "coverage-replay-at", run: func(a *line, v *board.View) int {
		return v.CoverageReplay(a.str("brief"), a.str("coverage-replay-at"))
	}},
	filing("verify-issues", (*board.View).VerifyIssues, "existing-markers"),
	filing("decision-issues", (*board.View).DecisionIssues, "decision-markers"),
	filing("owed-issues", (*board.View).OwedIssues, "owed-markers"),
	filing("drive-issues", (*board.View).DriveIssues, "drive-markers"),
	{flag: "watchdog", run: plain((*board.View).Watchdog)},
	{flag: "drive-snapshot", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.DriveSnapshot(a.str("drive-snapshot"), a.on("check"), a.flags.Args())
	}},
	{flag: "signoff-digest", oneRoot: true, run: plain((*board.View).SignoffDigest)},
	refuseWhen(func(a *line) bool {
		return (a.str("judgments") != "" || a.str("scan-target") != "") && !a.on("scan-issues")
	},
		"--judgments and --scan-target apply to --scan-issues only"),
	refuseWhen(func(a *line) bool { return a.str("scan-target") != "" && a.str("judgments") == "" },
		"--scan-target is the commit target for --judgments; pass both or neither"),
	{flag: "scan-issues", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.ScanIssues(board.ScanOptions{DryRun: a.on("dry-run"), Judgments: a.str("judgments"), Target: a.str("scan-target")})
	}},
	{flag: "transcribe-scan", oneRoot: true, run: func(a *line, v *board.View) int { return v.TranscribeScan(a.on("dry-run")) }},
	{flag: "transcribe-scan-delta", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.TranscribeScanDelta(a.on("dry-run"), a.str("scan-delta-pubkey"))
	}},
	{flag: "transcribe-verdict", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.TranscribeVerdict(a.on("dry-run"), a.str("pubkey"))
	}},
	{flag: "close-verify", oneRoot: true, run: func(a *line, v *board.View) int { return v.CloseVerify(a.str("close-verify")) }},
	{flag: "auto-flip-model", oneRoot: true, run: func(a *line, v *board.View) int { return v.AutoFlipModel(a.on("dry-run"), a.on("check")) }},
	{flag: "alarms", oneRoot: true, run: plain((*board.View).Alarms)},
	{flag: "verif-backlog", oneRoot: true, run: backlog},
	{flag: "trend", oneRoot: true, run: backlog},
	{flag: "dora", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.Dora(a.str("since"), strings.ToLower(strings.TrimSpace(a.str("by"))))
	}},
	{flag: "dora-timing", oneRoot: true, run: func(a *line, v *board.View) int { return v.DoraTiming(a.str("since"), a.str("until")) }},
	{flag: "dora-json", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.DoraFeed(a.str("since"), a.str("until"), a.num("dora-limit"))
	}},
	{flag: "autonomy", oneRoot: true, run: func(a *line, v *board.View) int { return v.Autonomy(a.str("since")) }},
	{flag: "ladder", oneRoot: true, run: func(a *line, v *board.View) int { return v.Ladder(a.str("since")) }},
	{flag: "issues", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.Issues(board.IssueQuery{Heal: a.on("self-improvement"), JSON: a.on("json"), Series: a.on("series"), Team: a.str("team-logins")})
	}},
	{flag: "cynefin", oneRoot: true, run: func(a *line, v *board.View) int { return v.Cynefin(a.on("daily") && !a.on("weekly")) }},
	{flag: "decision-gate", oneRoot: true, run: func(a *line, v *board.View) int { return v.DecisionGate(a.str("pr"), a.str("decision-gate-base")) }},
	refuseWhen(func(a *line) bool { return a.str("ruling-brief") != "" && a.str("ruling-record") == "" }, "--ruling-brief needs --ruling-record"),
	refuseWhen(func(a *line) bool {
		return a.str("ruling-record") != "" && (!a.on("corroborate") || strings.TrimSpace(a.str("pr")) != "")
	}, "--ruling-record needs --corroborate and no --pr (it corroborates one record outside any PR)"),
	{flag: "ruling-record", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.CorroborateRecord(a.str("ruling-record"), a.str("ruling-brief"))
	}},
	{flag: "corroborate", run: func(a *line, v *board.View) int { return v.Corroborate(a.str("pr")) }},
	{flag: "consumers", oneRoot: true, run: consumers},
	{flag: "bottleneck", oneRoot: true, run: func(a *line, v *board.View) int { return v.Bottleneck(a.str("bottleneck-out")) }},
	{flag: "intake-debt", oneRoot: true, run: plain((*board.View).IntakeDebt)},
	{flag: "intake-handoffs", oneRoot: true, run: plain((*board.View).IntakeHandoffs)},
	{flag: "intake-exits", oneRoot: true, run: plain((*board.View).IntakeExits)},
	metric("throughput"),
	metric("leadtime"),
	metric("flow-efficiency"),
	{flag: "flow", oneRoot: true, run: func(a *line, v *board.View) int {
		return v.Flow(a.str("since"), a.str("until"), a.on("forge"), a.get("ci-hours-per-day").(float64))
	}},
	metric("first-pass-yield"),
	metric("review-rework"),
	metric("decision-latency"),
	metric("net-flow"),
	metric("assayscore"),
	{flag: "roadmap", oneRoot: true, run: func(a *line, v *board.View) int { return v.Roadmap(a.str("cadence")) }},
	refuseWhen(func(a *line) bool { return a.str("cadence") != "" }, "--cadence requires --roadmap"),
	{flag: "launch", oneRoot: true, run: func(a *line, v *board.View) int { return v.Launch(a.str("launch-target")) }},
	{flag: "requirements-rollup", oneRoot: true, run: func(a *line, v *board.View) int { return v.Rollup(a.str("since")) }},
	{flag: "graph", oneRoot: true, run: func(a *line, v *board.View) int { return v.Graph(a.str("graph")) }},
	{flag: "gate-scores", oneRoot: true, run: plain((*board.View).GateScores)},
	{flag: "next-up", oneRoot: true, run: plain((*board.View).DispatchList)},
	{flag: "eligibility", oneRoot: true, run: plain((*board.View).EligibilityReport)},
	{flag: "coverage", oneRoot: true, run: plain((*board.View).Coverage)},
	{flag: "cluster-pending-queue", oneRoot: true, run: plain((*board.View).ClusterQueue)},
	{flag: "gate-telemetry", oneRoot: true, run: plain((*board.View).GateTelemetry)},
	{flag: "telemetry-dry-run", oneRoot: true, run: func(a *line, v *board.View) int {
		if a.armed() {
			v.Telemetry(true)
			return 0
		}
		fmt.Fprintln(os.Stderr, "telemetry: not armed — pass --telemetry AND set ASSAY_TELEMETRY=1 to preview the payload. Nothing collected.")
		return 0
	}},
	{flag: "export-evidence", oneRoot: true, run: exportEvidence},
	{flag: "export-audit-pack", oneRoot: true, run: exportPack},
	{flag: "register-links", oneRoot: true, run: plain((*board.View).LinkEntries)},
	{flag: "lint-audit", run: plain((*board.View).LintAudit)},
	{flag: "instrument-audit", oneRoot: true, run: func(a *line, v *board.View) int { return v.FlagAudit(paths(a.str("roots"), ",")) }},
}

// board is what remains when no other mode was asked for: the lint, the views written, or the views checked.
func (a *line) board(cfg *board.Config, roots []string, opts board.Options) int {
	opts.Mode = "write"
	for _, m := range []string{"lint", "check", "record", "write-and-record"} {
		if a.on(m) {
			opts.Mode = m
			break
		}
	}
	if !slices.Contains([]string{"", "example-app", "example-service", "assay", "platform"}, opts.Scope) {
		return fail(2, "--scope %q is not a known product (example-app|example-service|assay|platform)", opts.Scope)
	}
	if file := a.str("changed"); file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			return fail(2, "--changed: %v", err)
		}
		opts.Changed = paths(string(raw), "\n")
	}
	if only := a.str("changed-only"); only != "" {
		named := paths(only, ",")
		switch {
		case os.Getenv("GITHUB_ACTIONS") == "true":
			fmt.Fprintln(os.Stderr, changedOnlyRefusal)
			return 1
		case a.str("changed") != "":
			return fail(2, "--changed-only and --changed are mutually exclusive (both feed the same path-scoping plumbing; use one)")
		case opts.Mode != "lint":
			return fail(2, "--changed-only is only valid with --lint (it demotes specific checks' out-of-scope defects, nothing else)")
		case len(named) == 0:
			return fail(2, "--changed-only was given but no paths parsed from it (comma-separated repo-relative paths expected)")
		}
		fmt.Fprintf(os.Stderr, "statusgen: --changed-only SCOPED LINT — examining %d path(s) only:\n", len(named))
		for _, p := range named {
			fmt.Fprintf(os.Stderr, "  %s\n", p)
		}
		fmt.Fprintln(os.Stderr, changedOnlyBanner)
		opts.Changed = named
	}
	base := a.str("diff-base")
	if base != "" && opts.Mode != "lint" {
		return fail(2, "--diff-base is only valid with --lint")
	}
	if code, why := board.CheckReadable(roots); code != 0 {
		return fail(code, "%s", why)
	}
	if base != "" {
		d := board.DiffLint{Config: cfg, Base: base, All: opts.ShowAll}
		if d.All {
			d.Pass = append(d.Pass, "--all")
		}
		for _, b := range opts.Budget {
			d.Pass = append(d.Pass, "--budget", b)
		}
		for _, name := range []string{"changed", "scope"} {
			if value := a.str(name); value != "" {
				d.Pass = append(d.Pass, "--"+name, value)
			}
		}
		if opts.Approvals {
			d.Pass = append(d.Pass, "--acceptance-forge")
		}
		return d.Run(roots)
	}
	code := 0
	var missing []string
	if len(roots) > 1 {
		code, missing = board.RunRoots(roots, cfg, opts)
	} else {
		v := board.NewView(roots[0], cfg, opts)
		code = v.Run()
		missing = v.Unbuilt()
	}
	if len(missing) > 0 {
		return gapExit(missing...)
	}
	if a.armed() {
		for _, root := range roots {
			board.NewView(root, cfg, opts).Telemetry(false)
		}
	} else if a.on("telemetry") {
		fmt.Fprintln(os.Stderr, "telemetry: --telemetry given but ASSAY_TELEMETRY is not \"1\" — telemetry stays OFF (both are required).")
	}
	return code
}

// armed is whether both the flag and the environment ask for telemetry.
func (l *line) armed() bool { return l.on("telemetry") && os.Getenv("ASSAY_TELEMETRY") == "1" }

func paths(raw, sep string) (out []string) {
	for p := range strings.SplitSeq(raw, sep) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

const (
	changedOnlyRefusal = "statusgen: --changed-only refuses to run inside the CI gate (GITHUB_ACTIONS=true) — the CI gate requires a full, unscoped --lint. --changed-only is a LOCAL pre-push convenience only; there is no flag, environment variable or argument order that overrides this refusal. Run the full `statusgen --root . --lint` instead."
	changedOnlyBanner  = "This demotes a pre-existing defect outside this path set, in the DAR-sync, stream-cap, stream-source, register-integrity and verify-script-diff checks, from PROBLEM to NOTICE. It does NOT skip those checks and it does NOT narrow any other check's full-tree reach — every check still runs across the whole tree. This is a local pre-push convenience, never a substitute for a full `statusgen --root . --lint` — the CI gate always runs the unscoped check."
)
