package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/loop"
)

// rules bind how a verifier runs the rows.
const rules = "Isolation (MANDATORY):\n" +
	"- Create and work in your OWN temporary worktree under /private/tmp off the target SHA.\n" +
	"- Never touch a shared checkout; never `git restore`/`git clean`; path-specific `git add` only.\n\n" +
	"- **Preflight the exact acceptance commands before execution.** Read every required row's Command, Expect and class against the approved executor envelope: offline/network limits, available tools, sandbox, timeout, output location and fail-first side effects. For protected tables use the original acceptance commands and provenance from `deskpathguard rederive --root <home> --brief <path>`. Read `docs/protected-paths.md` section \"Recording closure after re-derivation\" for the immutable table marker and original-row obligations; if that contract or its required objects are unavailable, report incomplete evidence. If a command cannot run as admitted, record the exact command and reason unrun and route the missing capability or a reviewed check-definition repair. Never silently add a test filter, replace a command, shorten its scope or relax the sandbox to make it runnable. A separately labelled supplemental probe (including a tighter test selector) can diagnose a blocker but discharges no original row. A definition repair requires fresh dispatch/admission after it lands. For a protected table, a reviewed amendment alone does not supersede the original baseline: closure still requires the delivered table and original obligations. Retain their provenance and hold when no supported acceptance-transition path exists. Never invent a CLI override, relabel a supplemental probe as acceptance, or repoint delivery to bypass that obligation.\n" +
	"- **A decision-register rule in force supersedes a conflicting Expect clause.** A brief's acceptance is its delivered Verify table plus the decision-register rules in force at the verified commit. A record is in force only when, at that commit, (1) it is not withdrawn; (2) every `**Status:**` line it carries has first token `approved` or `routed` (a record with no Status line is judged on its ruling alone; any other token, `accepted` included, supersedes nothing); (3) its `ruling:` link corroborates under all six registers-v1 §7.5 conditions (an unedited comment by a personal account the human-login map resolves to the driver, naming the record's `DR-` id, on an issue whose decision-gate marker names the record or a brief whose `design:` cites it); and (4) no later record in force supersedes it for that clause. Any other record supersedes nothing. Corroborate the ruling before applying it; a failed forge read is could-not-check: hold, never \"no rule\". When an Expect clause conflicts with a rule in force and the brief declares no valid exception naming it, judge the row against the rule, not the clause. The row still runs its delivered Command; the Evidence cell quotes the superseded clause and the record's `accepted:` entry relied on, names the record id and the ruling URL, and states that you corroborated it. Write that note in the Observed cell and leave the Expected cell as delivered. Quote the clause in a code span; in a passing row the note's own words must not use unrun, not run, deferred, skipped, HELD or could-not-check, and a clause that itself contains HELD or could-not-check is cited by Verify row number and position, never quoted. A row that holds under the rule passes. No acceptance transition is needed and the Verify text is not edited, though a brief may still take an ordinary human-approved transition that drops the overruled clause from its Expect. Until briefs gain an `exceptions:` key, an exception is a section in the brief that names the rule's `DR-` id and cites the driver's own-hand approval as an issue-comment URL passing §7.5 conditions 1 to 5 whose text also names the brief (path or `<stream>/<NN>` id) and grants it the exception; the rule's own `ruling:` comment is never an exception approval. One without such a URL, or failing any of these, is no exception, and one whose comment cannot be read is could-not-check: hold. A valid exception keeps its clause. A rule no tool checks yet still binds, and you judge it. The tools do not apply supersession yet: `statusgen verifyrun` judges the delivered Expect, so a superseded clause that sets the exit or a machine-read output assertion records `fail` and closure refuses the row. Record the exact refusal and hold; never edit the witness or route around it.\n" +
	"- **Account for the original row inventory.** For a protected table, re-derive its immutable original acceptance table before execution and retain its provenance. Zero rows, a missing original row, or a filtered run with no required-row coverage is incomplete even on exit 0. Preserve every original row ID, Command, Expect, class and fail-first obligation. Author-added and supplemental rows receive no original acceptance credit. Retain the immutable `Verification-Table` marker required by the protected-table closure contract.\n" +
	"- **Route rule 51 lint before opening the bracket.** For a clean repo-wide lint Expect, identify the exact commands in `docs/brief-rules.md` rule 51, such as `statusgen --root . --lint`. Exclude pipelines, extra commands, scoped lint and rows already passing `--acceptance-forge`. Put eligible ordinary `check` rows in the admitted host selection even on macOS. Use `--rows <host-ids> --rule51` on that invocation and a disjoint `--rows` selection on the inner container run, under the same admission and source. Keep protected host rows together in one invocation. Honor partial-run limits. Preserve the authored command and offline result. Only the pinned host tool can stamp a failed lint after a fresh forge read. Container history deliberately omits origin. Never add a remote, credential or network access to the container. A `check:ci` lint still needs network isolation. If the host cannot sandbox it, the container can record the offline run only. Route any required stamp to a Linux verifier with a working sandbox under fresh admission. Check the assembled table with `verifyrun --check` before claiming PASS.\n" +
	"- **A `check:ci` row the host cannot sandbox runs in the container lane.** Where the default `unshare --net` sandbox is unavailable (a non-Linux host such as darwin, or a Linux host with unprivileged user namespaces disabled), run the row inside the closed admission bracket that `docs/brief-rules.md` rule 45 and the verify-desk skill's \"Pre-work admission\" section define, within one dispatch and with no edit to the home between the steps: (1) on the host, `statusgen verifyrun --open-bracket --root <home> --brief <path> --out <receipt>`, with `<receipt>` outside the home, adding `--module-cache <dir>` (a new empty directory outside the home, never the host's own module cache) when the home lists Go module roots in `images/verify-runner/go-module-roots.txt`; (2) in a `--network none` container started with `--init` (so PID 1 reaps the processes a row orphans) by digest from the pinned verify-runner image (`docs/release-images.md`), with the receipt mounted read-only and with the container flags the open step prints (the module cache mounted read-only, `GOPROXY=off`, `GOTOOLCHAIN=local`), `statusgen verifyrun --sandbox=container-netns --brief <path> --admission-receipt <receipt> --container-image-digest sha256:<64 hex> --witness <file>`, with `<file>` a new file outside the home and the digest that of the pinned image the container actually started from, never any other well-formed value; (3) on the host, `statusgen verifyrun --close-bracket --root <home> --brief <path> --admission-receipt <receipt> --witness <file>`. Land the closed witness file's bytes, its `Admission-Bracket:` line included, as the Evidence block with `deskevidence`, after `statusgen verifyrun --bracket-digest --witness <file>` reports `verdict=match`. After landing, `statusgen verifyrun --bracket-digest --witness <brief>` on the landed brief must report `verdict=match` and `span-lines=tree-digest:1,container-image:1,attestation:1` on that bracket's own `bracket=` line. `verdict=match` is not credit: the landing desk still requires `credit=credited` from `statusgen verifyrun --bracket-digest --witness <brief> --credit --source <40 hex>`. A usage refusal (the message names a flag or output path of your own invocation as missing, malformed or misplaced) says nothing about the row: correct only that argument and run the step again, never by dropping or relaxing a sandbox or admission requirement. An admission refusal (of the home, receipt, witness, identity or admission check) ends the attempt: record the row as could-not-run, quoting it, and never alter the home, receipt or witness to get past it. Both exit 2, so tell them apart by the message, and treat a doubtful one as an admission refusal. Also record the row as could-not-run, with the reason, when the installed statusgen has no `--open-bracket`; when there is no container engine or the pinned image is not available offline; and when the bracket digest does not match. A mismatch is any verdict other than `match` before landing (do not land the table), or such a verdict or other `span-lines` after landing (the row is not attested); repair it only by a fresh admitted run, never by editing the witness or bracket. A row that needs git history runs in this lane only when the open step also took `--git-history <dir>` (a new directory outside the home) and the container mounts that directory read-only exactly as the open step prints, because a linked worktree's git directory is not otherwise mounted in the container; without it, run the row on the host, splitting a mixed table with `--rows`, and where the host cannot sandbox it either, record it as could-not-run. Pass the `--user` flag the open step prints, so rows run as the host user and not as root. A cross-repository (version 2) receipt uses the same bracket, with `--root` naming the deliverable home in every step, the container step included (the home as mounted there), and `--brief` the tracking repository's brief outside it, and is credited only when both repositories pass the repository checks. Never substitute a locally built binary in an admitted run. Never substitute another image, or an unsandboxed run, for a missing engine or pinned image.\n" +
	"\n"

// landing binds how it hands in what it saw.
const landing = "Evidence submission: keep separate Date (YYYY-MM-DD) and Runner cells on every execution observation in PASS, FAIL and BLOCKED submissions, including unrun rows and supplemental host observations with no acceptance credit. For unrun rows attribute observation of the blocker, not execution. A dated heading or commit author is insufficient. Recover missing attribution from retained run records or rerun; never guess it or invent execution witnesses. Preserve admitted witness bytes; deskevidence owns the on-behalf-of stamp. Run deskevidence --dry-run before publication and repair any refusal without a lifecycle flip.\n" +
	"Closure authority: for GitHub landings, pass --acceptance-forge explicitly to deskevidence and deskevidence flip on the host, including when the full closure lint reads another brief's transition. It permits fresh approval reads with the invocation's minted GitHub verifier credential; it grants no approval, row credit or lifecycle advancement. Opted-in audits include recorded human rulings; missing or foreign custody holds before launch. Without opt-in, audits receive only a noncredential refusal marker, closing stored-login fallback; a decision gate requiring a recorded ruling remains held because it cannot authenticate. Keep the actual caller role and authored network-off Verify commands unchanged. Submit the verified outcome to deskevidence. Lint PROBLEMs naming other briefs are notices there. A PROBLEM on a brief the record closes or without a recognizable brief key refuses the record. A Verify row requiring clean repo-wide lint still needs its own pinned host witness under brief rule 51. For the closure being recorded, unknown repository authority stays held and refuted approvals still refuse. Retain diagnostics and never clear Git configuration, substitute an origin or borrow a stored human login to make authority pass. Local approval flips require the existing verifier session's own authority and a proven authorized origin. Other forges retain the ordinary landing path; unsupported GitHub approval reads remain held.\n" +
	"Outcome-record producer contract: rows names only exact identities still held by this receipt; never list every covered row in rows. When rows is non-empty, row_results is required for ALL original Verify IDs and their observed results. This includes non-contiguous numeric, suffixed and label inventories. When rows is empty or omitted, row_results remains optional. A verified record omits rows. Derive these fields only from this run's real witnessed Evidence, never from this illustrative example. For existing draft records using covered rows, follow the producer migration at https://github.com/medici-finance/assay/blob/main/docs/verify-outcome-rows.md#producer-migration-covered-rows-are-not-held-rows; preserve historical records and report missing row evidence rather than guessing.\n" +
	"Outcome row metadata example: " +
	`{"rows":[2],"rows_total":4,"rows_passed":3,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"could-not-run"},{"row":"6a","result":"pass"},{"row":"R","result":"pass"}]}` +
	"\n" +
	"Gapped row metadata example: " +
	`{"rows":[10],"rows_total":9,"rows_passed":8,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"pass"},{"row":3,"result":"pass"},{"row":4,"result":"pass"},{"row":5,"result":"pass"},{"row":6,"result":"pass"},{"row":7,"result":"pass"},{"row":8,"result":"pass"},{"row":10,"result":"could-not-run"}]}` +
	"\n"

// answer is what it reports back.
const answer = "You are NOT this brief's implementer (verifier != author). Fresh agent only.\n" +
	"Report back a STRUCTURED result: one Evidence row per Verify row (command, exit, output),\n" +
	"a clear verdict PASS|FAIL|BLOCKED, and your runner identity. Free-text verdicts are not accepted.\n"

const (
	partialRun = "Verify table — account for EVERY row. Under this unchanged partial receipt, execute only the newly runnable identities listed below; retain prior PASS as prior observations and held rows as explicitly unrun. These lists govern this partial run, never a whole-brief PASS.\n"
	fullRun    = "Verify table — run EVERY row, record command -> exit code -> key observed output line\n"
	realOutput = "(real output, never a claim; a row that cannot run is recorded as explicitly unrun):\n" +
		"(read the brief's ## Verify table and run every row)\n\n"
)

// sharedCheckouts may never be named in a prompt.
var sharedCheckouts = []string{"/tracker/.claude/worktrees", "worktrees/thedesk"}

// prompt is what the verifier of an item is told. shown spells out what is invisible, for a plan read as text.
func (it *item) prompt(shown bool) string {
	show := func(s string) string {
		if shown {
			return loop.PlanField(s)
		}
		return s
	}
	var b strings.Builder
	say := func(format string, values ...string) {
		if values[0] == "" {
			return
		}
		a := make([]any, len(values))
		for i, v := range values {
			a[i] = show(v)
		}
		fmt.Fprintf(&b, format, a...)
	}
	say("VERIFY %s (tier=local, local session model — never opus/external)\n\n", it.id)
	b.WriteString("Brief: " + show(it.brief) + "\n")
	if it.root != "" {
		b.WriteString("Repo: " + show(it.repo) + " — checkout root (cut your worktree FROM it; never write in it): " + show(it.root) + "\n")
	}
	b.WriteString("Target SHA (merged main to run against): " + show(it.sha) + "\n\n" + rules)
	others := "; run every other row"
	if it.wake.runnable != "" {
		others = ""
		b.WriteString(partialRun)
	} else {
		b.WriteString(fullRun)
	}
	b.WriteString(realOutput)
	say("Rows to record as explicitly UNRUN (not runnable offline"+others+"): %s\n\n", it.deferred)
	say("Rows still WAKE-HELD (unchanged blocker; record as explicitly UNRUN — do NOT re-run them, and do NOT report a whole-brief PASS): "+
		"%s\n\n", it.wake.held)
	say("Newly runnable row identities under the unchanged partial receipt: %s. Run only these rows within the admitted execution "+
		"envelope.\n\n", it.wake.runnable)
	say("Prior receipt PASS observations (do NOT re-run or relabel as fresh Evidence, and never infer a whole-brief PASS): %s\n\n",
		it.wake.passed)
	b.WriteString(landing)
	if it.outcomeOnly() {
		say("This brief is already %s. A BLOCKED or could-not-check result is recorded in the outcome record ONLY: "+
			"land it with `deskevidence <owner/repo> <branch> --root <home> --outcome-record <file> --outcome-only`, the record's sha the admitted "+
			"observation commit and `\"evidence_withheld\":\"non-decisive-verdict-on-verified-brief\"` stated; open NO Evidence PR "+
			"(deskevidence refuses that Evidence append). Only a reproducing FAIL or a fresh PASS earns an Evidence append.\n", it.status)
	}
	b.WriteString(answer)
	return b.String()
}

func (it *item) evidencePrompt(reason string, shown bool) string {
	return "EVIDENCE-ONLY (" + reason + "): gather and record Evidence rows plus the outcome sidecar row " +
		"for this brief. NEVER flip its status — the human's merge is the flip.\n\n" + it.prompt(shown)
}

func checkIsolation(prompt string) error {
	for _, bad := range sharedCheckouts {
		if strings.Contains(prompt, bad) {
			return kit.Refusedf("dispatch prompt names a shared-checkout path %q (isolation violation) — refusing", bad)
		}
	}
	return nil
}
