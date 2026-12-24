package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// carriage says HOW a verify-desk dispatch requirement reaches the dispatched verifier.
type carriage int

const (
	// carriedInPrompt: rendered into the dispatch prompt. Every Probe MUST appear in the
	// rendered output.
	carriedInPrompt carriage = iota
	// carriedByEngine: enforced structurally elsewhere in the adapter/engine and deliberately
	// NOT prompt prose (a rule the code refuses to break beats a rule the worker is asked to
	// follow). Note names where.
	carriedByEngine
	// notYetCarried: a KNOWN, TRACKED gap — the dispatch kit carries the requirement, this
	// template does not yet. Issue is mandatory, and every Probe MUST be ABSENT from the
	// rendered prompt, so the day someone lands the prose the registry has to be updated with
	// it.
	notYetCarried
)

// dispatchRequirement maps ONE clause of the verifier dispatch kit,
// `tools/desk/cmd/deskdispatch/references/verifier-prompt.md`, onto this template. Anchors are
// the substrings that identify the kit clause; Probes are substrings of the rendered prompt.
type dispatchRequirement struct {
	ID      string   // stable slug, independent of either side's wording
	Anchors []string // ALL must appear (case-insensitively) in the kit clause this maps to
	How     carriage
	Probes  []string // must appear in the rendered prompt (carriedInPrompt) / must NOT (notYetCarried)
	Issue   int      // tracking issue; REQUIRED for notYetCarried
	Note    string
}

// dispatchRequirements is the ONE in-code enumeration of the verifier dispatch kit's clauses —
// it replaces the prose list that used to live in renderDispatchPrompt's doc-comment and that
// silently fell out of date (the canonical text gained the name-and-derive step, the template
// and its doc-comment did not).
//
// WHY THE KIT AND NOT THE SKILL. The requirement list used to be prose in verify-desk's
// SKILL.md ("Its prompt MUST carry:"). The skill was restructured and now states plainly that
// the prompt is a KIT rather than prose written there, naming
// tools/desk/cmd/deskdispatch/references/verifier-prompt.md (plus the common-clauses kit) as
// its declared source, emitted verbatim by `deskdispatch --kit verifier`. So the kit is the
// canonical statement, and this registry is bound to it. The kit's clause set is WIDER than
// the old bullet list, which is why this table is longer: every clause is enumerated, and each
// records how — or whether — THIS template carries it. Narrowing the source back to one
// section would drop requirements out of the gate silently.
//
// TestDispatchRequirements_MatchSkillMD binds this table to the kit in both directions: a kit
// clause with no entry here is red, an entry that no longer matches any clause is red, and a
// carriedInPrompt entry whose Probes are missing from the render is red. The enforcement is
// clause-granular: it catches a requirement ADDED, REMOVED or RENAMED in the kit, not wording
// drift strictly inside one clause.
//
// The match is 1:1 — each entry must claim EXACTLY one clause and each clause exactly one
// entry. Anchors are therefore multi-token and specific on purpose: a single common token is
// one unrelated kit edit away from claiming a second clause, and an entry that claims a second
// clause marks it covered, silencing the orphan check. See the test's doc comment for the live
// instance this bound was written from.
//
// One requirement is deliberately NOT in this table: the dispatch TIER (the local session
// model, never a paid/external or larger tier). It is a routing decision made by TierPolicy in
// tier.go, not a clause of the verifier kit, so it has no kit clause to be 1:1 with. Its
// carriage in the rendered prompt is pinned directly by
// TestDispatchPrompt_TierIsTheLocalSessionModel instead.
//
// Bound worth stating plainly: enforcement is clause-granular, so wording drift strictly
// inside one clause still passes.
var dispatchRequirements = []dispatchRequirement{
	{ID: "pre-work-dispatcher-attestation", Anchors: []string{"pre-work dispatcher attestation", "no admission"}, How: carriedByEngine, Note: "attestRun gates native spawn, interim feeder and Land against the shared immutable run record"},
	{
		// Kit § "The common clauses come first".
		ID: "isolation-own-private-tmp-worktree",
		// The kit clause states the isolation floor by reference (the common-clauses kit) and
		// adds the verifier-specific part: a TEMPORARY worktree cut off origin/main at the
		// merged head, never the shared checkout. It does not name /private/tmp; that stays a
		// Probe only (the rendered prompt is stricter than the kit, which is fine).
		Anchors: []string{"isolation floor", "never the shared checkout"},
		How:     carriedInPrompt,
		Probes:  []string{"Isolation (MANDATORY)", "/private/tmp"},
		Note:    "assertNoSharedCheckout refuses to emit a prompt naming a shared checkout",
	},
	{
		// Kit § "Run every row", clause 1.
		ID: "brief-verify-table-and-target-sha",
		// "sha" alone collided with the name-and-derive clause once that clause gained both
		// "Verify table" and a `git show <sha>` example; "merged main sha" plus "item path" is
		// the phrasing unique to THIS clause. See the 1:1 rationale on
		// TestDispatchRequirements_MatchSkillMD.
		Anchors: []string{"item path", "verify table", "merged main sha"},
		How:     carriedInPrompt,
		Probes:  []string{"Brief: ", "Target SHA"},
		Note:    "verify table supplied by the board read via Payload[\"verify_table\"]",
	},
	{
		ID:      "preflight-exact-acceptance-commands",
		Anchors: []string{"preflight the exact acceptance commands", "approved executor envelope"},
		How:     carriedInPrompt,
		Probes: []string{"Preflight the exact acceptance commands before execution.",
			"Never silently add a test filter", "reviewed amendment alone does not supersede the original baseline",
			"Never invent a CLI override"},
	},
	{
		// Kit § 2: a register rule in force supersedes a conflicting Expect clause, bounded to
		// records whose ruling corroborates; valid exceptions keep the clause.
		ID:      "register-rule-supersedes-expect-clause",
		Anchors: []string{"decision-register rule in force supersedes", "conflicting expect clause"},
		How:     carriedInPrompt,
		Probes: []string{"A decision-register rule in force supersedes a conflicting Expect clause.",
			"Corroborate the ruling before applying it;",
			"superseded clause and the record's `accepted:` entry relied on",
			"is no exception", "never edit the witness or route around it"},
	},
	{
		ID:      "original-acceptance-row-inventory",
		Anchors: []string{"account for the original row inventory", "immutable original acceptance table"},
		How:     carriedInPrompt,
		Probes: []string{"Account for the original row inventory.", "incomplete even on exit 0",
			"supplemental rows receive no original acceptance credit", "Verification-Table"},
	},
	{
		ID:      "rule-51-lint-host-selection",
		Anchors: []string{"route rule 51 lint before opening the bracket", "--rule51"},
		How:     carriedInPrompt,
		Probes: []string{"--rows <host-ids> --rule51", "disjoint `--rows`", "same admission and source",
			"Never add a remote", "Linux verifier with a working sandbox", "verifyrun --check"},
	},
	{
		// Kit § "Run every row": the container lane for a check:ci row the host cannot sandbox.
		ID:      "check-ci-container-admission-bracket",
		Anchors: []string{"check:ci", "admission bracket", "container-netns", "never substitute a locally built binary"},
		How:     carriedInPrompt,
		Probes: []string{"runs in the container lane", "--open-bracket", "--container-image-digest sha256:", "--close-bracket", "Admission-Bracket:", "Never substitute a locally built binary in an admitted run.",
			// regression: #4168 — each outcome and limit the clause must state.
			"never any other well-formed value", "A usage refusal", "An admission refusal", "with `deskevidence`",
			"span-lines=tree-digest:1,container-image:1,attestation:1", "`verdict=match` is not credit", "`credit=credited`",
			"no container engine", "needs git history", "the bracket digest does not match", "(version 2)"},
	},
	{
		// Kit § "Run every row", clause 2.
		ID:      "run-every-verify-row-observed-output",
		Anchors: []string{"run every verify row", "exit code"},
		How:     carriedInPrompt,
		Probes:  []string{"run EVERY row", "exit code"},
	},
	{
		// Kit § "Run every row", clause 3. Split out of the entry above when the kit stated it
		// as its own clause: an unrun row is a distinct requirement from running every row, and
		// folding the two would let one of them vanish behind the other's anchors.
		ID:      "unrun-row-recorded-explicitly",
		Anchors: []string{"recorded as explicitly unrun", "never assumed to pass"},
		How:     carriedInPrompt,
		Probes:  []string{"explicitly unrun"},
	},
	{
		// Kit § "Run every row", clause 4.
		ID:      "verifier-is-not-the-implementer",
		Anchors: []string{"item's implementer", "fresh agent"},
		How:     carriedInPrompt,
		Probes:  []string{"NOT this brief's implementer"},
		Note:    "the engine's author!=runner guard refuses structurally; the prompt restates it",
	},
	{
		// Kit § "Run every row", clause 5.
		ID:      "structured-result-evidence-rows-and-verdict",
		Anchors: []string{"evidence rows", "verify: pass"},
		How:     carriedInPrompt,
		Probes:  []string{"STRUCTURED result", "PASS|FAIL|BLOCKED"},
		Note:    "free text never reaches the board: Land consumes only the typed Result",
	},
	{
		// Kit § "Evidence format", clause 1.
		ID:      "evidence-row-dated-and-runner-attributed",
		Anchors: []string{"never a bare check mark", "unattributed row"},
		How:     carriedByEngine,
		Note: "renderEvidence (land.go) builds every row from the typed Result and stamps the " +
			"date and the dispatched runner itself, so a bare check mark is not expressible; " +
			"the prompt asks for the runner identity, never for a hand-typed markdown row",
	},
	{
		// Kit § "Evidence format", clause 2.
		ID:      "unrun-reason-in-the-observed-cell",
		Anchors: []string{"could not run", "observed cell"},
		How:     carriedByEngine,
		Note: "renderEvidence (land.go) copies Result.Rows[i].Output into the observed cell " +
			"verbatim, so whatever the verifier said about an unrun row reaches the board " +
			"unedited; the asking half is the unrun clause carried in the prompt",
	},
	{
		// Kit § "Evidence format", clause 3.
		ID:      "plain-wording-not-read-as-unrun",
		Anchors: []string{"board tooling", "which filter excluded it"},
		How:     notYetCarried,
		Probes:  []string{"board tooling"},
		Issue:   187,
		Note: "Gap, recorded rather than assumed. The kit warns the verifier that the board's " +
			"own lint reads unrun-sounding phrasing in an Evidence cell as an unrun row; this " +
			"template says nothing about it and renderEvidence does not rewrite an Output " +
			"cell, so nothing carries it today. Surfaced by the kit reconciliation.",
	},
	{
		// Kit § "Evidence format", clause 4.
		ID:      "no-backticked-path-in-an-evidence-cell",
		Anchors: []string{"backticked file path", "link checker"},
		How:     notYetCarried,
		Probes:  []string{"link checker"},
		Issue:   187,
		Note: "Gap, recorded rather than assumed. A backticked path in an observed cell trips " +
			"the board's link checker; the verifier is the only party that can avoid writing " +
			"one, and this template does not tell it so. Surfaced by the kit reconciliation.",
	},
	{
		// Kit § "Risk-bearing value — ENUMERATE, then rank, then derive". The kit states this
		// one as a verbatim block to paste, not as bullets, so it is one clause.
		ID:      "name-and-derive-risk-bearing-value",
		Anchors: []string{"risk-bearing value", "enumerate"},
		How:     notYetCarried,
		Probes:  []string{"risk-bearing value"},
		Issue:   1267,
		Note: "Residual gap, and the reason this registry exists. The canonical wording has " +
			"now LANDED — it is the kit's ENUMERATE → rank → derive block, to be pasted " +
			"verbatim — so the old 'wait for the upstream rewrite' reason is spent; what is " +
			"left is the work: paste the block and flip to carriedInPrompt. Reaching it needs " +
			"the item's risk class in the prompt path (Item.Risk is already typed).",
	},
	{
		// Kit § "A FAIL is a result, not an interruption" — prose, one clause.
		ID:      "fail-does-not-advance-file-and-continue",
		Anchors: []string{"does not advance", "continue the drain"},
		How:     carriedByEngine,
		Note: "Land (land.go) routes VerdictFail to Evidence-without-flip plus FileBug and " +
			"returns — the item stays at implemented and the drain continues. The engine files " +
			"the change failure; it is not something the verifier is asked to remember",
	},
	{
		ID:      "host-closure-approval-custody",
		Anchors: []string{"corroborate closure authority on the host", "grants no approval"},
		How:     carriedInPrompt,
		Probes: []string{"Closure authority:", "--acceptance-forge", "minted GitHub verifier credential", "recorded human rulings", "Without opt-in",
			"unknown repository authority stays held", "never clear Git configuration"},
		Note: "the existing closure-audit adapter binds explicit permission and same-role custody; the prompt carries the host-side landing requirement",
	},
	{
		// Kit § "What a verifier may and may not flip", clause 1.
		ID:      "land-evidence-as-produced-never-a-wave",
		Anchors: []string{"land evidence as it is produced", "phantom verification debt"},
		How:     carriedByEngine,
		Note: "the engine lands per Result: Land (land.go) takes ONE Result and writes its " +
			"Evidence before returning, so there is no wave buffer for a pass to accumulate in",
	},
	{
		// Kit § "What a verifier may and may not flip", clause 2.
		ID:      "risk-keyed-floor-upper-rung-is-human",
		Anchors: []string{"risk-flagged item", "human gate"},
		How:     carriedByEngine,
		Note: "TierPolicy (tier.go) routes risk-flagged items to TierHuman, which the engine " +
			"never dispatches — a routing decision, not prompt prose",
	},
	{
		// Kit § "What a verifier may and may not flip", clause 3.
		ID:      "irreversible-evidence-written-status-left",
		Anchors: []string{"irreversible item", "never flips it"},
		How:     carriedByEngine,
		Note: "TierPolicy routes an irreversible item to TierHuman (fail-safe — never dispatched " +
			"by the model path), and Land keeps the Evidence-only lane: on an irreversible PASS it " +
			"writes Evidence with flip=false plus a human checkpoint (tier.go, land.go) — the " +
			"model path structurally cannot flip one",
	},
	{
		// Kit § "What a verifier may and may not flip", clause 4.
		ID:      "ci-owned-flips-are-watched-not-overridden",
		Anchors: []string{"ci owns a status flip", "refusal line"},
		How:     notYetCarried,
		Probes:  []string{"refusal line"},
		Issue:   187,
		Note: "Gap, recorded rather than assumed. Nothing in this template or the engine tells " +
			"a verifier to read a CI run's refusal line instead of flipping a stuck row by " +
			"hand. Surfaced by the kit reconciliation.",
	},
	{
		// Kit § "Packet first — a reading aid, never evidence" — prose, one clause.
		ID:      "packet-first-reading-aid-never-evidence",
		Anchors: []string{"packet: <absolute path>", "reading aid only"},
		How:     notYetCarried,
		Probes:  []string{"Packet: "},
		Issue:   2439,
		Note: "The clause is conditional: it binds only when the assignment carries a packet " +
			"line, and is inert without one. This template writes no packet and emits no such " +
			"line, so nothing here switches it on. The probe is the line itself: the day this " +
			"loop emits one, the carriage test goes red until the clause comes with it — the " +
			"never-evidence half above all, since a result comes only from running the row.",
	},
}

// renderDispatchPrompt builds the per-item verifier prompt from the fixed template + the
// item's typed payload. This template is the ONLY per-loop-authored prose (arch doc §4).
//
// What it MUST carry is NOT re-listed here — a second prose copy of the canonical list is
// exactly what went stale. The enumeration is dispatchRequirements above, checked against the
// verifier dispatch kit by TestDispatchRequirements_MatchSkillMD. Change the prompt below and
// you change the registry with it, or the test says so.
// This is an illustrative metadata shape, never observations to copy into Evidence.
const wakeOutcomeRowsExample = `{"rows":[2],"rows_total":4,"rows_passed":3,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"could-not-run"},{"row":"6a","result":"pass"},{"row":"R","result":"pass"}]}`

// A gapped inventory needs exact results: row 10 is held out of nine original rows.
const wakeOutcomeGappedRowsExample = `{"rows":[10],"rows_total":9,"rows_passed":8,"row_results":[{"row":1,"result":"pass"},{"row":2,"result":"pass"},{"row":3,"result":"pass"},{"row":4,"result":"pass"},{"row":5,"result":"pass"},{"row":6,"result":"pass"},{"row":7,"result":"pass"},{"row":8,"result":"pass"},{"row":10,"result":"could-not-run"}]}`

// nonDecisiveKey marks a verified or done brief (briefscan.go, #5759): its BLOCKED
// or could-not-check result is outcome-only — deskevidence refuses the Evidence
// append, so the verifier lands the outcome record alone and opens no Evidence PR.
const (
	nonDecisiveKey         = "non_decisive"
	nonDecisiveOutcomeOnly = "outcome-only"
)

// outcomeOnlyClause is the dispatch-prompt clause for an outcome-only brief.
func outcomeOnlyClause(status string) string {
	if status == "" {
		status = "verified"
	}
	return "This brief is already " + status + ". A BLOCKED or could-not-check result is recorded in the outcome record ONLY: " +
		"land it with `deskevidence <owner/repo> <branch> --root <home> --outcome-record <file> --outcome-only`, the record's sha the admitted " +
		"observation commit and `\"evidence_withheld\":\"non-decisive-verdict-on-verified-brief\"` stated; open NO Evidence PR " +
		"(deskevidence refuses that Evidence append). Only a reproducing FAIL or a fresh PASS earns an Evidence append.\n"
}

func renderDispatchPrompt(it loopengine.Item, tier loopengine.Tier) string {
	verifyTable := it.Payload["verify_table"]
	native := payloadValue(it, recordsKey) == "yes"
	if strings.TrimSpace(verifyTable) == "" {
		verifyTable = "(read the brief's ## Verify table and run every row)"
		if native {
			verifyTable = "(read the `checks:` list in the brief's frontmatter; `statusgen verifyrun` runs every check in it)"
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "VERIFY %s (tier=%s, local session model — never opus/external)\n\n", it.ID, tier)
	fmt.Fprintf(&b, "Brief: %s\n", it.BriefPath)
	if root := payloadValue(it, "root"); root != "" {
		// Multi-root plan: the brief path above is relative to THIS root, so name it — the
		// verifier cuts its own worktree FROM this checkout and never writes in it.
		fmt.Fprintf(&b, "Repo: %s — checkout root (cut your worktree FROM it; never write in it): %s\n",
			payloadValue(it, "repo"), root)
	}
	fmt.Fprintf(&b, "Target SHA (merged main to run against): %s\n\n", it.TargetSHA)
	b.WriteString("Isolation (MANDATORY):\n")
	b.WriteString("- Create and work in your OWN temporary worktree under /private/tmp off the target SHA.\n")
	b.WriteString("- Never touch a shared checkout; never `git restore`/`git clean`; path-specific `git add` only.\n\n")
	// Keep these acceptance clauses verbatim with the kit; the sync test compares full clauses.
	b.WriteString("- **Preflight the exact acceptance commands before execution.** Read every required row's Command, Expect and class against the approved executor envelope: offline/network limits, available tools, sandbox, timeout, output location and fail-first side effects. For protected tables use the original acceptance commands and provenance from `deskpathguard rederive --root <home> --brief <path>`. Read `docs/protected-paths.md` section \"Recording closure after re-derivation\" for the immutable table marker and original-row obligations; if that contract or its required objects are unavailable, report incomplete evidence. If a command cannot run as admitted, record the exact command and reason unrun and route the missing capability or a reviewed check-definition repair. Never silently add a test filter, replace a command, shorten its scope or relax the sandbox to make it runnable. A separately labelled supplemental probe (including a tighter test selector) can diagnose a blocker but discharges no original row. A definition repair requires fresh dispatch/admission after it lands. For a protected table, a reviewed amendment alone does not supersede the original baseline: closure still requires the delivered table and original obligations. Retain their provenance and hold when no supported acceptance-transition path exists. Never invent a CLI override, relabel a supplemental probe as acceptance, or repoint delivery to bypass that obligation.\n")
	b.WriteString("- **A decision-register rule in force supersedes a conflicting Expect clause.** A brief's acceptance is its delivered Verify table plus the decision-register rules in force at the verified commit. A record is in force only when, at that commit, (1) it is not withdrawn; (2) every `**Status:**` line it carries has first token `approved` or `routed` (a record with no Status line is judged on its ruling alone; any other token, `accepted` included, supersedes nothing); (3) its `ruling:` link corroborates under all six registers-v1 §7.5 conditions (an unedited comment by a personal account the human-login map resolves to the driver, naming the record's `DR-` id, on an issue whose decision-gate marker names the record or a brief whose `design:` cites it); and (4) no later record in force supersedes it for that clause. Any other record supersedes nothing. Corroborate the ruling before applying it; a failed forge read is could-not-check: hold, never \"no rule\". When an Expect clause conflicts with a rule in force and the brief declares no valid exception naming it, judge the row against the rule, not the clause. The row still runs its delivered Command; the Evidence cell quotes the superseded clause and the record's `accepted:` entry relied on, names the record id and the ruling URL, and states that you corroborated it. Write that note in the Observed cell and leave the Expected cell as delivered. Quote the clause in a code span; in a passing row the note's own words must not use unrun, not run, deferred, skipped, HELD or could-not-check, and a clause that itself contains HELD or could-not-check is cited by Verify row number and position, never quoted. A row that holds under the rule passes. No acceptance transition is needed and the Verify text is not edited, though a brief may still take an ordinary human-approved transition that drops the overruled clause from its Expect. Until briefs gain an `exceptions:` key, an exception is a section in the brief that names the rule's `DR-` id and cites the driver's own-hand approval as an issue-comment URL passing §7.5 conditions 1 to 5 whose text also names the brief (path or `<stream>/<NN>` id) and grants it the exception; the rule's own `ruling:` comment is never an exception approval. One without such a URL, or failing any of these, is no exception, and one whose comment cannot be read is could-not-check: hold. A valid exception keeps its clause. A rule no tool checks yet still binds, and you judge it. The tools do not apply supersession yet: `statusgen verifyrun` judges the delivered Expect, so a superseded clause that sets the exit or a machine-read output assertion records `fail` and closure refuses the row. Record the exact refusal and hold; never edit the witness or route around it.\n")
	b.WriteString("- **Account for the original row inventory.** For a protected table, re-derive its immutable original acceptance table before execution and retain its provenance. Zero rows, a missing original row, or a filtered run with no required-row coverage is incomplete even on exit 0. Preserve every original row ID, Command, Expect, class and fail-first obligation. Author-added and supplemental rows receive no original acceptance credit. Retain the immutable `Verification-Table` marker required by the protected-table closure contract.\n")
	if !native {
		b.WriteString("- **Route rule 51 lint before opening the bracket.** For a clean repo-wide lint Expect, identify the exact commands in `docs/brief-rules.md` rule 51, such as `statusgen --root . --lint`. Exclude pipelines, extra commands, scoped lint and rows already passing `--acceptance-forge`. Put eligible ordinary `check` rows in the admitted host selection even on macOS. Use `--rows <host-ids> --rule51` on that invocation and a disjoint `--rows` selection on the inner container run, under the same admission and source. Keep protected host rows together in one invocation. Honor partial-run limits. Preserve the authored command and offline result. Only the pinned host tool can stamp a failed lint after a fresh forge read. Container history deliberately omits origin. Never add a remote, credential or network access to the container. A `check:ci` lint still needs network isolation. If the host cannot sandbox it, the container can record the offline run only. Route any required stamp to a Linux verifier with a working sandbox under fresh admission. Check the assembled table with `verifyrun --check` before claiming PASS.\n")
		b.WriteString("- **A `check:ci` row the host cannot sandbox runs in the container lane.** Where the default `unshare --net` sandbox is unavailable (a non-Linux host such as darwin, or a Linux host with unprivileged user namespaces disabled), run the row inside the closed admission bracket that `docs/brief-rules.md` rule 45 and the verify-desk skill's \"Pre-work admission\" section define, within one dispatch and with no edit to the home between the steps: (1) on the host, `statusgen verifyrun --open-bracket --root <home> --brief <path> --out <receipt>`, with `<receipt>` outside the home, adding `--module-cache <dir>` (a new empty directory outside the home, never the host's own module cache) when the home lists Go module roots in `images/verify-runner/go-module-roots.txt`; (2) in a `--network none` container started with `--init` (so PID 1 reaps the processes a row orphans) by digest from the pinned verify-runner image (`docs/release-images.md`), with the receipt mounted read-only and with the container flags the open step prints (the module cache mounted read-only, `GOPROXY=off`, `GOTOOLCHAIN=local`), `statusgen verifyrun --sandbox=container-netns --brief <path> --admission-receipt <receipt> --container-image-digest sha256:<64 hex> --witness <file>`, with `<file>` a new file outside the home and the digest that of the pinned image the container actually started from, never any other well-formed value; (3) on the host, `statusgen verifyrun --close-bracket --root <home> --brief <path> --admission-receipt <receipt> --witness <file>`. Land the closed witness file's bytes, its `Admission-Bracket:` line included, as the Evidence block with `deskevidence`, after `statusgen verifyrun --bracket-digest --witness <file>` reports `verdict=match`. After landing, `statusgen verifyrun --bracket-digest --witness <brief>` on the landed brief must report `verdict=match` and `span-lines=tree-digest:1,container-image:1,attestation:1` on that bracket's own `bracket=` line. `verdict=match` is not credit: the landing desk still requires `credit=credited` from `statusgen verifyrun --bracket-digest --witness <brief> --credit --source <40 hex>`. A usage refusal (the message names a flag or output path of your own invocation as missing, malformed or misplaced) says nothing about the row: correct only that argument and run the step again, never by dropping or relaxing a sandbox or admission requirement. An admission refusal (of the home, receipt, witness, identity or admission check) ends the attempt: record the row as could-not-run, quoting it, and never alter the home, receipt or witness to get past it. Both exit 2, so tell them apart by the message, and treat a doubtful one as an admission refusal. Also record the row as could-not-run, with the reason, when the installed statusgen has no `--open-bracket`; when there is no container engine or the pinned image is not available offline; and when the bracket digest does not match. A mismatch is any verdict other than `match` before landing (do not land the table), or such a verdict or other `span-lines` after landing (the row is not attested); repair it only by a fresh admitted run, never by editing the witness or bracket. A row that needs git history runs in this lane only when the open step also took `--git-history <dir>` (a new directory outside the home) and the container mounts that directory read-only exactly as the open step prints, because a linked worktree's git directory is not otherwise mounted in the container; without it, run the row on the host, splitting a mixed table with `--rows`, and where the host cannot sandbox it either, record it as could-not-run. Pass the `--user` flag the open step prints, so rows run as the host user and not as root. A cross-repository (version 2) receipt uses the same bracket, with `--root` naming the deliverable home in every step, the container step included (the home as mounted there), and `--brief` the tracking repository's brief outside it, and is credited only when both repositories pass the repository checks. Never substitute a locally built binary in an admitted run. Never substitute another image, or an unsandboxed run, for a missing engine or pinned image.\n")
	}
	b.WriteString("\n")
	if payloadValue(it, "wake_runnable_rows") != "" {
		b.WriteString("Verify table — account for EVERY row. Under this unchanged partial receipt, execute only the newly runnable identities listed below; retain prior PASS as prior observations and held rows as explicitly unrun. These lists govern this partial run, never a whole-brief PASS.\n")
	} else {
		b.WriteString("Verify table — run EVERY row, record command -> exit code -> key observed output line\n")
	}
	b.WriteString("(real output, never a claim; a row that cannot run is recorded as explicitly unrun):\n")
	b.WriteString(verifyTable)
	b.WriteString("\n\n")
	if deferred := payloadValue(it, "deferred_rows"); deferred != "" {
		// Per-row derivation (briefscan.go): these rows name an online lane or a longitudinal
		// window in their Command cell. They are recorded as explicitly unrun — the rest run.
		if payloadValue(it, "wake_runnable_rows") != "" {
			fmt.Fprintf(&b, "Rows to record as explicitly UNRUN (not runnable offline): %s\n\n", deferred)
		} else {
			fmt.Fprintf(&b, "Rows to record as explicitly UNRUN (not runnable offline; run every other row): %s\n\n", deferred)
		}
	}
	if held := payloadValue(it, "wake_held_rows"); held != "" {
		// Wake partial (example-stream/16): a still-unchanged wake receipt holds these rows.
		// Record them as explicitly unrun and run only the newly-runnable rows — a partial run
		// must NOT report a whole-brief PASS, so the held rows can never be closed by this run.
		fmt.Fprintf(&b, "Rows still WAKE-HELD (unchanged blocker; record as explicitly UNRUN — do NOT re-run them, and do NOT report a whole-brief PASS): %s\n\n", held)
	}
	if rows := payloadValue(it, "wake_runnable_rows"); rows != "" {
		fmt.Fprintf(&b, "Newly runnable row identities under the unchanged partial receipt: %s. Run only these rows within the admitted execution envelope.\n\n", rows)
	}
	if rows := payloadValue(it, "wake_passed_rows"); rows != "" {
		fmt.Fprintf(&b, "Prior receipt PASS observations (do NOT re-run or relabel as fresh Evidence, and never infer a whole-brief PASS): %s\n\n", rows)
	}
	if native {
		b.WriteString(recordContract(it))
	} else {
		b.WriteString("Evidence submission: keep separate Date (YYYY-MM-DD) and Runner cells on every execution observation in PASS, FAIL and BLOCKED submissions, including unrun rows and supplemental host observations with no acceptance credit. For unrun rows attribute observation of the blocker, not execution. A dated heading or commit author is insufficient. Recover missing attribution from retained run records or rerun; never guess it or invent execution witnesses. Preserve admitted witness bytes; deskevidence owns the on-behalf-of stamp. Run deskevidence --dry-run before publication and repair any refusal without a lifecycle flip.\n")
		b.WriteString("Closure authority: for GitHub landings, pass --acceptance-forge explicitly to deskevidence and deskevidence flip on the host, including when the full closure lint reads another brief's transition. It permits fresh approval reads with the invocation's minted GitHub verifier credential; it grants no approval, row credit or lifecycle advancement. Opted-in audits include recorded human rulings; missing or foreign custody holds before launch. Without opt-in, audits receive only a noncredential refusal marker, closing stored-login fallback; a decision gate requiring a recorded ruling remains held because it cannot authenticate. Keep the actual caller role and authored network-off Verify commands unchanged. Submit the verified outcome to deskevidence. Lint PROBLEMs naming other briefs are notices there. A PROBLEM on a brief the record closes or without a recognizable brief key refuses the record. A Verify row requiring clean repo-wide lint still needs its own pinned host witness under brief rule 51. For the closure being recorded, unknown repository authority stays held and refuted approvals still refuse. Retain diagnostics and never clear Git configuration, substitute an origin or borrow a stored human login to make authority pass. Local approval flips require the existing verifier session's own authority and a proven authorized origin. Other forges retain the ordinary landing path; unsupported GitHub approval reads remain held.\n")
		b.WriteString("Outcome-record producer contract: rows names only exact identities still held by this receipt; never list every covered row in rows. When rows is non-empty, row_results is required for ALL original Verify IDs and their observed results. This includes non-contiguous numeric, suffixed and label inventories. When rows is empty or omitted, row_results remains optional. A verified record omits rows. Derive these fields only from this run's real witnessed Evidence, never from this illustrative example. For existing draft records using covered rows, follow the producer migration at https://github.com/medici-finance/assay/blob/main/docs/verify-outcome-rows.md#producer-migration-covered-rows-are-not-held-rows; preserve historical records and report missing row evidence rather than guessing.\n")
		b.WriteString("Outcome row metadata example: " + wakeOutcomeRowsExample + "\n")
		b.WriteString("Gapped row metadata example: " + wakeOutcomeGappedRowsExample + "\n")
		if payloadValue(it, nonDecisiveKey) == nonDecisiveOutcomeOnly {
			b.WriteString(outcomeOnlyClause(payloadValue(it, "status")))
		}
	}
	b.WriteString("You are NOT this brief's implementer (verifier != author). Fresh agent only.\n")
	if native {
		b.WriteString("Report back a STRUCTURED result: the path of the run record and whether it landed, each check with its result and reason,\n")
	} else {
		b.WriteString("Report back a STRUCTURED result: one Evidence row per Verify row (command, exit, output),\n")
	}
	b.WriteString("a clear verdict PASS|FAIL|BLOCKED, and your runner identity. Free-text verdicts are not accepted.\n")
	return b.String()
}

// renderEvidenceOnlyPrompt is the DISPATCH-FOR-EVIDENCE prompt: the ordinary verifier prompt at
// the local session tier, headed by the ONE clause that differs — write Evidence rows and the
// outcome sidecar row, never a status flip. reason names the human gate / risk answer that
// withholds the flip, so the agent reads the permission and its limit together.
func renderEvidenceOnlyPrompt(it loopengine.Item, reason string) string {
	what := "Evidence rows plus the outcome sidecar row"
	if payloadValue(it, recordsKey) == "yes" {
		what = "the run"
	}
	return "EVIDENCE-ONLY (" + reason + "): gather and record " + what + " " +
		"for this brief. NEVER flip its status — the human's merge is the flip.\n\n" +
		renderDispatchPrompt(it, loopengine.TierLocal)
}

// assertNoSharedCheckout is the in-code backstop: the emitted dispatch instruction must
// never name a shared-checkout path. If the rendered prompt or any payload value contains a
// shared-checkout marker, dispatch refuses (fail closed) rather than emit a leaky instruction.
func assertNoSharedCheckout(prompt string) error {
	// Shared-checkout markers: the canonical worktrees-parent and the main checkout name.
	for _, bad := range []string{
		"/tracker/.claude/worktrees",
		"worktrees/thedesk",
	} {
		if strings.Contains(prompt, bad) {
			return fmt.Errorf("dispatch prompt names a shared-checkout path %q (isolation violation) — refusing", bad)
		}
	}
	return nil
}

// bindDispatchWorld is the dispatch half of the run-bound prerequisite record
// (example-stream/50). After admission and BEFORE any prompt is emitted or child
// launched, the item's admitted record must exist and still hold; it is then
// bound into the receipt (and, for a run in its own home, persisted with the
// run record so the executor's own --check-verifier recheck consumes it). A
// missing record is could-not-check, a moved input refuses: neither spends a
// Verify row, and neither is a FAIL about the code.
func (v *VerifyLoop) bindDispatchWorld(it loopengine.Item, home string, receipt deskkit.VerifierReceipt, persist bool) (deskkit.VerifierReceipt, error) {
	if v.World == nil {
		return receipt, nil
	}
	w, ok := v.World.item(it.ID)
	if !ok {
		return receipt, deskkit.Unverifiable("environment could-not-check: "+it.ID+" has no admitted prerequisite record; re-plan before dispatch", nil)
	}
	if err := w.Recheck(v.World.probes); err != nil {
		return receipt, err
	}
	if persist {
		if _, err := deskkit.BindVerifierWorld(home, w); err != nil {
			return receipt, err
		}
	}
	receipt.World = &w
	return receipt, nil
}
