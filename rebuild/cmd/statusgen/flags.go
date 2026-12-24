package main

import (
	"errors"
	"flag"
	"os"
	"strings"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ", ") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// perfFlags name the work a run is for, in its performance record.
var perfFlags = []string{"perf-profile", "perf-session-id", "perf-agent-id", "perf-parent-agent-id", "perf-parent-invocation-id",
	"perf-loop-role", "perf-role", "perf-work"}

// line is the parsed command line. Its readers panic on a name that is no flag of that kind.
type line struct {
	flags *flag.FlagSet
	lists map[string]*list
	given map[string]bool
}

func (l *line) on(name string) bool      { return l.get(name).(bool) }
func (l *line) str(name string) string   { return l.get(name).(string) }
func (l *line) num(name string) int      { return l.get(name).(int) }
func (l *line) all(name string) []string { return *l.lists[name] }
func (l *line) get(name string) any      { return l.flags.Lookup(name).Value.(flag.Getter).Get() }

// parse reads the command line; done is set when the run ends here, with that code.
func parse(argv []string) (l *line, code int, done bool) {
	l = &line{flags: flag.NewFlagSet(os.Args[0], flag.ContinueOnError), lists: map[string]*list{}, given: map[string]bool{}}
	for _, f := range flags {
		switch def := f.def.(type) {
		case bool:
			l.flags.Bool(f.name, def, f.usage)
		case string:
			l.flags.String(f.name, def, f.usage)
		case int:
			l.flags.Int(f.name, def, f.usage)
		case float64:
			l.flags.Float64(f.name, def, f.usage)
		case list:
			l.lists[f.name] = &list{}
			l.flags.Var(l.lists[f.name], f.name, f.usage)
		}
	}
	for _, name := range perfFlags {
		l.lists[name] = &list{}
		l.flags.Var(l.lists[name], name, "optional local performance context (never operational authority)")
	}
	if err := l.flags.Parse(argv); errors.Is(err, flag.ErrHelp) {
		return nil, 0, true
	} else if err != nil {
		return nil, 2, true
	}
	choosePerf(l)
	l.flags.Visit(func(f *flag.Flag) { l.given[f.Name] = true })
	return l, 0, false
}

var flags = []struct {
	name  string
	def   any
	usage string
}{
	{"acceptance-forge", false, "explicitly corroborate acceptance transitions on the forge; otherwise transitions remain held"},
	{"alarms", false, "print FINDINGS alarm KPIs (rate, standing-alarm age, flood) and exit"},
	{"all", false, "--lint only: list every historical notice (a finding about a record already verified/done at the merge-base) as its own line. By default --lint prints actionable findings plus one bounded per-rule historical total; nothing is removed either way and no PROBLEM or exit code changes"},
	{"allow-empty-root", false, "allow a root whose docs/streams exists but resolves to 0 streams (default: hard PROBLEM, same class as a missing/unreadable docs/streams); with this flag it downgrades to a NOTICE, for a root that has genuinely adopted the methodology but has not authored a stream yet"},
	{"assayscore", false, "emit the composite AssayScore (statusgen/08): geometric mean of the four 0–100 sub-scores (Speed/Flow/Quality/Value) rolled up from the brief-flow metrics, always published with its four sub-scores + raw inputs + baseline_window. A could-not-check dimension is excluded (never coerced to 0) and the composite is flagged `incomplete`. Reuses --since / --until / --json; Quality reads gh, Value reads through the desk-tools `deskread` verb"},
	{"auto-flip-model", false, "flip gate:model briefs verified→done from the reviewer App's APPROVED review at the merged head (records PR#+SHA; refuses on any SHA mismatch; never touches gate:human)"},
	{"autonomy", false, "emit the step-3 adoption-ladder gauges (autonomy ratio ×2 variants, token efficiency, deterministic-gate share) as a system; reuses --since / --json; diagnostic, never a target or per-person scorecard"},
	{"base", "refs/remotes/origin/main", "--consumers: base ref for the three-dot diff; with --brief and no --base/--delivery, a brief outside the diff needs a committed Verification-Table marker or a unique Brief trailer delivery. For post-merge checks pin --delivery and its first-parent --base"},
	{"bottleneck", false, "emit the daily factory-floor bottleneck report (per-stage WIP + dwell, constraint, shift, action). With --json: a side-effect-free machine-readable emitter (no dated file written) for the publish pipeline"},
	{"bottleneck-out", "", "with --bottleneck: write the dated report file to this directory instead of <root>/docs/reports/factory-floor/, so the report runs on a read-only --root. Shift detection still reads the prior reports under --root. Empty = the default location, unchanged. Ignored with --json, which writes no file"},
	{"brief", "", "brief ID (<stream>/<NN>); optional for --consumers, required for --coverage-replay-at"},
	{"budget", list{}, "word-budget check: relpath:maxwords (repeatable); overrides --lint's default of CLAUDE.md:2850"},
	{"by", "stream", "--dora grouping dimension: stream | goal"},
	{"by-size", false, "--leadtime: break the lead-time distribution down by S/M/L (currently the only supported --leadtime shape; the flag is accepted for forward compatibility with an aggregate-only mode)"},
	{"cadence", "", "with --roadmap: render a closed-window artifact — weekly (prior ISO week) | monthly (prior calendar month) — to docs/reports/<cadence>/<window>/; empty = point-in-time --roadmap"},
	{"changed", "", "file of changed repo-relative paths (one per line); path-scopes the DAR check and auto-derives --scope"},
	{"changed-only", "", "--lint only: LOCAL pre-push convenience — comma-separated repo-relative paths; scopes the lint to them and prints a loud banner naming what was examined. REFUSES (non-zero, no override) when it detects it is running inside the CI gate (GITHUB_ACTIONS=true) — the CI gate always runs the full unscoped --lint. Mutually exclusive with --changed"},
	{"check", false, "verify STATUS.md is current instead of writing it; with --auto-flip-model, exit 2 when any candidate is REFUSED or COULD-NOT-CHECK (so a stuck row fails the run visibly)"},
	{"ci-hours-per-day", 0.0, "--flow: available CI wall-clock hours per day, the ci_slot_saturation divisor. Absent (0 or unset) ⇒ could-not-check, never an invented number"},
	{"close-verify", "", "flip <stream>/<NN> verified→done with a human:<name> sign-off (refuses if not verified/gate:human)"},
	{"cluster-pending-queue", false, "emit the pod verify runner's worklist as JSON (verdict-lane/07): the briefs code-verified but cluster-pending — status implemented, every declared `check:cluster` probe parked by the offline lane (a could-not-check marker in Evidence), no VERIFY:FAIL. Each entry carries completion: flip (gate:model, no risk axis yes) or evidence-only (land Evidence, human signs). Read-only, STATUS.md-free"},
	{"consumer-receipts", false, "with --forge: derive a consumer-receipt-v1 for every declared `handoffs:` entry (graph-execution/45) so a handoff edge can be satisfied before its producer is verified. Read-only. Without --forge, or without this flag, every handoff edge is could-not-check `receipt-unavailable-offline` and the consumer waits as it did before. Refused with --drive-snapshot, which is offline"},
	{"consumers", false, "corroborate the consumers: routing claims of the briefs this branch touches against its own diff (exit 1 = a claim is DISPROVED, 2 = the diff could not be taken)"},
	{"corroborate", false, "check human:<name> stamps against PR reviews/comments for corroboration (requires --pr)"},
	{"coverage", false, "emit the evidence coverage verdict for every brief (graph-execution/03): every mandatory claim (its own Verify rows, plus a bound pattern node's mandatory evidence) must resolve `pass` at the item's revision or the brief is `held`, with the first reason. One line per brief (`<id> released|held <n-claims> <reason>`), or --json for the full {brief,released,claims} structure. Exit 0 on any verdict; exit 2 when the tree cannot be read. Offline by construction, same discipline as --eligibility"},
	{"coverage-replay-at", "", "with --coverage --brief, compare one brief's coverage at HEAD and a full local ancestor commit SHA; read-only, no closure credit"},
	{"cynefin", false, "classify active work by Cynefin domain (clear/complicated/complex/chaotic): distribution, drift, and a Disorder list of untagged briefs; reuses --json / --weekly / --daily (does not read/write STATUS.md)"},
	{"daily", false, "bucket by day for --verif-backlog / --cynefin"},
	{"decision-gate", false, "the decision-gate hold, both layers (lifecycle-v1 §4.5): refuse a gate: human brief moved to implemented/verified/done, relabelled, or dropped without a human ruling on its decision issue. Needs --pr <N> or --decision-gate-base <rev>"},
	{"decision-gate-base", "", "with --decision-gate: judge the working tree against this local revision (e.g. HEAD, for an uncommitted landing) instead of a PR's merge-base"},
	{"decision-issues", false, "emit JSON for newly-eligible needs-decision (gate:human + implemented/verified) briefs"},
	{"decision-latency", false, "emit the needs-decision queue's latency (created->closed, p50/p90 hours) + live WIP + oldest-open age. Reuses --since / --until / --json; reads through the desk-tools `deskread` verb"},
	{"decision-markers", "", "file of already-existing decision-issue markers (one per line, or raw issue bodies)"},
	{"delivery", "", "--consumers: immutable full delivery commit SHA; requires --brief and --base set to its first parent; evaluates delivered claims and tree, never the working tree"},
	{"diff-base", "", "--lint only: make the lint DIFFERENTIAL against this base ref (e.g. refs/remotes/origin/main). Evaluates the register at the merge-base of HEAD and <ref> AND at the working tree, fires PROBLEM only for problems the diff INTRODUCES, demotes pre-existing base-side problems to NOTICE, and promotes an actionable NOTICE the diff introduces on an added or edited brief to PROBLEM (notice ratchet; docs/verify-row-strength.md); always prints a base-vs-diff summary line. Fails safe to a full-strength lint (nothing demoted, ratchet reported could-not-check) when the base cannot be resolved or materialised; a head or base lint that does not complete (a tree statusgen cannot load) stops the run as could-not-check, with no comparison"},
	{"dora", false, "back-compat alias (daily-harvest/v0.1.0): emit grouped-DORA metrics (per-stream throughput+instability) from the historian; the standalone DORA CLI moved to DevLake (Ian #1213). Reuses --since / --json / --by"},
	{"dora-json", false, "emit the frozen full-DORA publish feed (change_lead_time + change_failure_rate + time_to_restore) as JSON on stdout; deployment frequency is sourced externally and is not emitted. Honest could-not-check, never a fabricated 0. Reuses --since / --until, capped by --dora-limit"},
	{"dora-limit", 500, "result cap on each recorded timing series read by --dora-json; past it the most recent records in the window are aggregated and the metric is marked partial"},
	{"dora-timing", false, "emit the recorded DORA-timing aggregate (change_lead_time + time_to_restore, p50/p90 in hours) from docs/streams/.dora-timing.jsonl; an honest could-not-check (never a fabricated 0) for an empty window. Reuses --since / --until / --json"},
	{"drive-issues", false, "emit JSON for active-drive tracking + aging operator-act issues (methodology-metrics drives phase 2)"},
	{"drive-markers", "", "file of already-existing drive-issue markers (tracking/act/ping; one per line, or raw issue bodies/comments)"},
	{"drive-snapshot", "", "print the `## Drive: <slug>` dashboard section (offline, STATUS.md-free); with --check <file> compare that file's drive-snapshot region against a fresh render (exit 0 identical, 1 drift, 2 could-not-check)"},
	{"dry-run", false, "with --scan-issues / --transcribe-scan / --auto-flip-model: list what WOULD happen without writing (the --transcribe-scan `--check` surface)"},
	{"eligibility", false, "emit the eligibility evaluator's verdict for every brief (graph-execution/01): gates:/feathers:/depends: become gating, with a reason. One line per brief (`<id>  <verdict>  <holds…>`), or --json for the full {id,verdict,holds,notices} structure. Exit 0 on any verdict; exit 2 when the tree cannot be read. Offline by construction — a forge-backed gate reports could-not-check regardless of --forge, except that --consumer-receipts --forge derives the handoff receipts"},
	{"existing-markers", "", "file of already-existing verify-gate issue markers (one per line, or raw issue bodies)"},
	{"export-audit-pack", false, "export a release-keyed audit pack: manifest.json (identical shape to --export-evidence) plus audit-pack-report.json, a per-requirement chain of briefs/PR/review verdicts for --release <tag> (docs/release-notes/<tag>.md). Requires -release and -o; optional -generated <RFC3339> for byte-reproducible output"},
	{"export-evidence", false, "export an evidence bundle tarball for the given date range (positional <from> <to>; -o <path>; optional -generated <RFC3339> for byte-reproducible output)"},
	{"first-pass-yield", false, "emit first-pass yield: the share of to:\"done\" briefs, linked to their merged PR via the Brief: trailer, merged with 0 CHANGES_REQUESTED, no VERIFY:FAIL, and no unresolved finding naming them. Reuses --since / --until / --json; reads gh"},
	{"flood-threshold", 7, "active-unresolved finding count above which the register floods (ISA-18.2)"},
	{"flow", false, "emit the flow-instruments report (graph-execution/07): per-brief eligible-to-start / active-work / external-wait / verification durations, fleet medians, ci_slot_saturation and gate_catch_override, with an environment stamp. Reuses --since / --until / --json / --forge / --ci-hours-per-day. Exit 0 only once every source was read; 3 when ci_slot_saturation or gate_catch_override is could-not-check"},
	{"flow-efficiency", false, "emit touch/(touch+wait) flow efficiency from historian dwell (in-progress = touch; todo/implemented/verified = wait) — a proxy pending a real work-start event; could-not-check under thin data. Reuses --since / --until / --json"},
	{"forge", false, "opt in to the forge-backed checks. WITHOUT it statusgen is OFFLINE: it starts no forge process and makes no network call, and every forge-backed check reports could-not-check as itself rather than reading green. WITH it those checks read through the desk-tools `deskread` verb on the forge seam. The default is offline because a check that quietly stopped looking is indistinguishable from one that looked and found nothing"},
	{"gate-scores", false, "emit awaiting-queue gate scores as JSON (brief, score, blockedCount, stream, status, repo, plus the versioned queue* classification: queueVersion, queueClass, queueBucket, queueOwner, queueNextAct, queueGate, queueRisk, queueIrreversible, queueValid, queueWhy)"},
	{"gate-telemetry", false, "emit gate-effectiveness telemetry (override rate, catch rate, ceremonial-gate detection) for one window's --root"},
	{"generated", "", "--export-audit-pack: optional RFC3339 manifest timestamp for byte-reproducible output"},
	{"graph", "", "export the derived brief/finding/intake/issue graph in \"dot\" (Graphviz) or \"jsonl\" (one node/edge object per line) form; read-only, deterministic, never touches STATUS.md"},
	{"history", "", "history log path (default docs/streams/.history.jsonl, relative to --root) for --verif-backlog"},
	{"instrument-audit", false, "instrument-liveness audit: for every flag declared in statusgen/main.go, report the consumers found by grepping the roots (default: <root>/{.github/workflows,plugins/assay/skills,plugins/assay/scripts,Makefile,tools/desk/cmd}) — WIRED (>=1), COLD (0), or DARK (0 AND declared >30d ago). Read-only, advisory; --lint NOTICEs each DARK flag, nothing is retired. With --json emits {flags:[...]}. --roots overrides the grep roots"},
	{"intake-debt", false, "emit the intake front-door debt aggregate (untriaged count, over-threshold, oldest age). With --json: a leak-safe counts-only object for the publish pipeline (no entry ids/dates)"},
	{"intake-exits", false, "emit the intake register's intake-exit-v1 records (spec/intake-exit-v1.md): with --json, one JSON line per triaged entry that maps to an exit AND carries a complete triage stamp, then a {stamped, unstamped, unmapped} summary line. Could-not-check (exit 6) when no intake register exists"},
	{"intake-handoffs", false, "emit versioned intake handoff companions and classification-needed legacy entries; v1 exits unchanged"},
	{"issues", false, "emit issue metrics (counts, age/sitting-time, internal-vs-external, by-raising-desk) as a system; diagnostic, not a target"},
	{"json", false, "machine-readable JSON output. With --lint it prints the deterministic notice report (per-rule and per-status counts, actionable and historical partitions, could-not-check states) on stdout in place of the LINT: line. Also used with --issues / --autonomy / --ladder / --cynefin / --bottleneck / --intake-debt / --intake-exits / --eligibility / --coverage"},
	{"judgments", "", "with --scan-issues: a file of recorded intake judgments (intake-handoff-v1, JSON lines); the scan publishes each placeholder's latest recorded judgment as <stem>.handoff.json and sets its handoff keys. Absent file: the scan runs as without it"},
	{"ladder", false, "emit the adoption-ladder POSITION indicator (mm/42): one computed step 0–4 from behavioral axes (autonomy ratio, gate share, dispatch autonomy, token efficiency) + the binding-constraint axis; degrades to an explicit 'unmeasured range' (never a silent zero) when the private mm/40 opmetrics day-file is absent, so it ships publicly; reuses --since / --json; diagnostic, never a target or per-person scorecard"},
	{"launch", false, "print launch-readiness rollup — transitive depends: of the go-live gate (assay-launch/05) with live status (never reads/writes STATUS.md)"},
	{"launch-target", "assay-launch/05", "target brief for --launch (default assay-launch/05)"},
	{"leadtime", false, "emit authored->done lead time (median + p85, with n) per S/M/L size bucket. Reuses --since / --until / --json; --by-size selects the (currently only) per-size breakdown"},
	{"lint", false, "run all checks without reading or writing STATUS.md (defaults --budget to CLAUDE.md:2850 unless overridden)"},
	{"lint-audit", false, "30-day check-firing audit (statusgen/01): sample daily commits, tally per-rule PROBLEM/NOTICE firings, flag COLD (0-firing, un-tested) rules as retirement candidates — read-only, advisory, never retires a rule"},
	{"main-health", "", "the INJECTED main-health input for the drives critical tier's main-red arm: `green`, or `red:<owner/repo#N>[,...]` naming the issue(s) tracking the red main. statusgen never reads live CI; omit the flag and the arm reports could-not-check (named on the board while a drive is active), never a silent green"},
	{"net-flow", false, "emit per-stream net flow (historian arrivals - completions in the window) plus a live stall flag (active ∧ backlog>0 ∧ no transition >=14d). Reuses --since / --until / --json"},
	{"next-up", false, "emit the DISPATCH queue as JSON: the claim-filtered, capped Next-up selection (todo/in-progress, unclaimed, eligible) plus the held-back decomposition (eligible/shown/heldByStreamCap/heldBySpan/claimsKnown). NOT --gate-scores, which is the awaiting-verification backlog"},
	{"o", "", "--export-audit-pack: output tarball path"},
	{"overflow-threshold", -1, "eligible-brief count above which Next-up flags overflow; <0 = same as --span"},
	{"owed-issues", false, "emit JSON for approved-but-uncited spec/scoping documents (spec/lifecycle-v1.md §8.5): one authoring-owed issue payload per document with no open owed issue"},
	{"owed-markers", "", "file of already-existing authoring-owed issue markers (one per line, or raw issue bodies)"},
	{"pr", "", "comma-separated PR numbers (required with --corroborate; with --decision-gate, the PRs to judge)"},
	{"pubkey", "", "--transcribe-verdict: verifier public-key PEM path; falls back to the ASSAY_VERIFIER_PUBKEY variable (PEM or base64-of-PEM)"},
	{"record", false, "append brief status transitions to docs/streams/.history.jsonl (main CI only)"},
	{"record-base", "", "internal, --lint only: the commit whose closed rows count as historical notices (--diff-base sets it on its inner runs)"},
	{"register-links", false, "backfill: rewrite bare F-NN/I-NN tokens in brief files to linked form"},
	{"release", "", "--export-audit-pack: the release tag to scope the pack to (resolved against docs/release-notes/<tag>.md)"},
	{"require-claims", false, "fail (exit 1, nothing written) instead of emitting a degraded board when the origin claim read fails"},
	{"requirements-rollup", false, "emit the per-release requirement traceability rollup: per requirement its acceptance criteria, the briefs that name it, each brief's status + Evidence, and a three-state verdict (satisfied | partial | could-not-check). Reuses --since / --json; reports what was authored, not measured (registers-v1 §6.4)"},
	{"review-rework", false, "emit the CHANGES_REQUESTED rounds/PR distribution over brief-linked merged PRs, from the full (un-laundered) reviews array. Reuses --since / --until / --json; reads gh"},
	{"roadmap", false, "render the roadmap deck overview page (docs/reports/roadmap/index.html)"},
	{"role-claims", false, "read claims through deskgit as the bound desk role; never fall back to ambient Git"},
	{"root", list{}, `repository root (default "."; repeatable — one STATUS.md per root)`},
	{"roots", "", "--instrument-audit: comma-separated directories to grep for flag consumers (default: the day-one consumer surface under --root); a house root adds its own workflows/skills/tools"},
	{"ruling-brief", "", "with --ruling-record (required there): the repo-relative gate: human brief the ruling must rule on — the ruling comment's decision issue must carry the brief's decision-gate marker and the comment must name the brief"},
	{"ruling-record", "", "with --corroborate instead of --pr: corroborate ONE decision record (repo-relative docs/streams/decisions/<name>.md) through its ruling: link, outside any PR (exit 0 = corroborated, 1 = not, 2 = could-not-check)"},
	{"scan-delta-pubkey", "", "--transcribe-scan-delta: issue-loop public-key PEM path; falls back to the ASSAY_ISSUE_LOOP_PUBKEY variable (PEM or base64-of-PEM)"},
	{"scan-issues", false, "emit placeholder briefs for unhandled OPEN issues across the fixed repo set (reads gh; writes files, never STATUS.md)"},
	{"scan-target", "", "with --scan-issues --judgments: the owner/repo this scan's delta is committed to. Free text in a judgment is published only when this repo is marked private in the roster AND the root's one origin push address is that repository's plain https or ssh address on the forge's own host (an SSH host alias, another host or a non-default port counts as public); absent, the root counts as public"},
	{"scope", "", "restrict per-stream lint to one product (serves:): example-app|example-service|assay|platform; overrides --changed derivation"},
	{"self-improvement", false, "with --issues: emit the self-improvement metric (self-healed vs human-touched among resolved issues + the rate, by-touch-type breakdown); reuses --json/--series/--team-logins; diagnostic, not a target"},
	{"series", false, "time series (per-period buckets) instead of a single aggregate. Used with --issues"},
	{"sibling-merge", false, "opt in to the sibling-merge-unreconciled sibling read on --lint, regen, --next-up and --roadmap (also ASSAY_SIBLING_MERGE=1); reads only repos named in DESK_ROOTS or --sibling-root"},
	{"sibling-root", list{}, `sibling checkout "<owner>/<repo>=<path>" the sibling-merge-unreconciled detector may read (repeatable; also read from DESK_ROOTS); only repos named here or in DESK_ROOTS are ever read`},
	{"signoff-digest", false, "print the human-gate sign-off digest: every brief awaiting a human sign-off, oldest-first, with Evidence links (exits non-zero with a could-not-check body when its inputs cannot be read — never an empty digest). With --json: a leak-safe aggregate (counts + oldest age only, no brief ids/titles) for the publish pipeline"},
	{"since", "", "period start (YYYY-MM-DD) for --verif-backlog / --autonomy / --ladder / --issues"},
	{"span", 20, "Next-up span-of-control cap: max items shown (default 20 — agent-worked queue, not the human EEMUA-191 7±2)"},
	{"stale-issue-days", 7, "--issues/--lint: age in days past which an open issue trips the stale-issue alarm (default 7)"},
	{"standing-age-days", 7, "standing-alarm age threshold in days (default ~1 retro-cycle)"},
	{"team-logins", "", "--issues/--self-improvement: extra comma-separated team/internal logins beyond the roster trusted logins + bots"},
	{"telemetry", false, "opt in to anonymized, counts-only statusgen telemetry (also requires ASSAY_TELEMETRY=1 in the environment); OFF by default"},
	{"telemetry-dry-run", false, "with --telemetry and ASSAY_TELEMETRY=1, print the telemetry payload and never send it"},
	{"throughput", false, "emit weighted brief throughput (effort-point sum of to:\"done\" historian transitions, S=1/M=3/L=8), issue-loop segmented from authored streams. Reuses --since / --until / --json"},
	{"transcribe-scan", false, "same-repo scan transcriber (R-7): re-derive the issue-loop placeholder delta on the candidate tree behind the clause-1 trust predicate + enactment gate; INERT until R-7 is signed. --dry-run = --check"},
	{"transcribe-scan-delta", false, "cross-repo scan-delta transcriber (R-7 cl.4): re-derive the cross-repo placeholder delta from signed issue-loop-role scan-delta issues behind the clause-4 battery + the SAME R-7 enactment gate as --transcribe-scan; INERT until R-7 is signed. --dry-run = --check"},
	{"transcribe-verdict", false, "verify verdict transcriber (R-6): land the Evidence-append + model-tier-flip delta from signed verifier verdict issues on the candidate tree behind authorship + RS256 signature + check:ci re-execution + the enactment gate; INERT until R-6 is signed. --dry-run = --check"},
	{"trend", false, "back-compat alias for --verif-backlog (daily-harvest/v0.1.0): roll the status-transition log up into the awaiting-verification backlog curve. Reuses --since / --daily / --weekly / --history"},
	{"until", "", "period end (YYYY-MM-DD, exclusive) for --dora-timing; default now"},
	{"verif-backlog", false, "roll the status-transition log up into the awaiting-verification backlog curve (impl+verif standing count over time; does not read/write STATUS.md)"},
	{"verify-issues", false, "emit JSON for newly-eligible verify-gate (gate:human + verified) briefs"},
	{"watchdog", false, "board-freeze watchdog: alarm (rc 1 + JSON issue payload) when STATUS.md freshness exceeds 2× the regen cadence; does NO board build"},
	{"weekly", false, "bucket by ISO week (default) for --verif-backlog / --cynefin"},
	{"write-and-record", false, "regenerate the board and append its status and DORA histories after a successful write (main CI only)"},
}
