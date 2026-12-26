package cli

import (
	"slices"
	"strings"
)

// ownTool: the workflow records left statusgen for a command of their own.
const ownTool = "; no release carries it, so build it: `cd workflow && go build -o DIR/assay-workflow ./cmd/assay-workflow`"

// onEnv and onRule are where a name was that is neither a command nor a flag.
const onEnv, onRule = "the environment", "the rules"

type swap struct {
	names   string // each is refused as a command and as a flag
	takes   string // flags that went with it
	instead string
	in      string // the names were flags of these commands only, or see onEnv
}

// replaced is every command, flag, rule and variable of the last release that this one does not
// have, and what to do instead. It is here for one release. An old call must hear why it did
// nothing: silence would read as a pass.
var replaced = []swap{
	{"acceptance-route", "", "its open remarks are on the brief's sign-off card, which --verify-issues raises; closing the card rules on them", ""},
	{"export-evidence", "", "a brief's records, in docs/streams/<stream>/records/<NN>, are its evidence; `statusgen export` prints each brief's state, check results and runs", ""},
	{"export-audit-pack", "release o generated", "nothing replaces the pack; the records under docs/streams are the evidence, and `statusgen export` prints each brief's state, check results and runs", ""},
	{"requirements-rollup", "", "nothing replaces the summary; the requirements themselves stay in docs/streams/requirements", ""},
	{"telemetry", "telemetry-dry-run", "nothing replaces it; statusgen sends no data", ""},
	{"context", "", "nothing replaces the receipt; read the brief and what its sources name", ""},
	{"flow", "ci-hours-per-day", "use --leadtime and --flow-efficiency", ""},
	{"lifecycle-preflight", "", "lint and --decision-gate judge a change against its base", ""},
	{"owed-issues", "owed-markers", "nothing opens these issues; STATUS.md names every row that has no brief file", ""},
	{"sibling-merge", "sibling-root", "lint looks into the registered repositories beside this one, or where DESK_ROOTS puts them; to check several together, repeat --root", ""},
	{"patterns", "", "use `assay-workflow patterns` with the same flags" + ownTool, ""},
	{"instance", "", "use `assay-workflow instance` with the same flags" + ownTool, ""},
	{"runtime-resource", "", "use `assay-workflow runtime-resource` with the same flags" + ownTool, ""},

	{"coverage", "coverage-replay-at", "use verifyclosure", ""},
	{"receipt", "", "use eligibility --json", ""},
	{"phantoms", "", "lint reports them", ""},
	{"witnessdigest", "", "a record names its checks by hash", ""},
	{"delivery-bind", "", "reconcile records deliveries", ""},
	{"backfill-history backfill outcomes", "", "use migrate records-v1", ""},
	{"drive-issues", "drive-markers", "use --drive-snapshot", ""},
	{"transcribe-scan-delta", "scan-delta-pubkey", "not in this version; issues of other repositories come in through --scan-issues", ""},
	{"register-links", "", "lint reports what does not link", ""},
	{"instrument-audit", "roots", "`statusgen rules` lists every rule", ""},
	{"lint-audit", "", "lint --json counts every rule", ""},
	{"issues", "stale-issue-days team-logins", "ask the forge for its issues", ""},
	{"self-improvement", "", "ask the forge for its issues", ""},
	{"ladder", "", "use --autonomy", ""},
	{"cluster-pending-queue", "", "--gate-scores names the class of every brief", ""},
	{"__verifyrun-netns __verifyrun-contract-stage", "", "use verifyrun, which starts its own sandbox", ""},

	{"changed changed-only scope", "", "lint reads the whole repository in seconds", ""},
	{"require-claims", "", "read claimsKnown in the answer of --next-up", ""},
	{"main-health", "", "nothing ever supplied it", ""},
	{"record-base", "", "use --base", ""},
	{"history", "", "the history is the records of each brief", ""},
	{"by", "", "dora is per stream", ""},
	{"series", "", "use --weekly or --daily on --verif-backlog", ""},
	{"bottleneck-out", "", "redirect the output", ""},
	{"overflow-threshold", "", "use --span", ""},

	{"base base-log", "", "leave it out: with --fail-first the run finds the commit before the delivery itself and records what each check gave there", "verifyrun"},
	{"open-bracket close-bracket bracket-digest admission-receipt witness credit source source-acceptance acceptance-record kubernetes-observation service-lane", "",
		"leave it out: one call exports the commit, runs the checks in the sandbox and writes the record, so there is nothing to open, close or carry over", "verifyrun"},
	{"git-history history-out history-pack roster-copy", "", "leave it out: the run gives its checks a whole copy of the repository at the commit", "verifyrun"},
	{"register-commit", "", "leave it out: no check cites a decision rule any more; give the Go test of the rule as the command", "verifyrun"},
	{"in-container", "", "use --sandbox container --image", "verifyrun"},
	{"env-file", "", "name each variable a check may have with --grant", "verifyrun"},
	{"rule51", "", "leave it out: a check that asks for a clean lint is a check like any other", "verifyrun"},
	{"emit-schema schema", "", "nothing replaces it; `statusgen rules` lists what is checked", "conform"},
	{"report", "", "leave it out: without --apply it only reports", "reconcile"},
	{"regenerate", "", "leave it out: --apply writes the tables too", "reconcile"},
	{"check-generated", "", "use --dry-run, which names every table that is behind", "regen"},
	{"token-file", "", "leave it out: the forge is read by deskread, with its own login", "regen"},
	{"check", "", "use --dry-run", "verify-gate-close"},
	{"text", "", "leave it out: without --json the answer is text", "brief"},
	{"json", "", "use `statusgen brief --json --check-verified`", "verifyclosure"},
	{"json", "", "this command writes STATUS.md and prints no JSON; use `statusgen export` for every brief with its state, check results and runs, or `statusgen decisions` for what each one waits for", "board record record-only"},

	{"citation-alias-resolution", "", "lint resolves every reference and reports one that names nothing", onRule},

	{"ASSAY_SIBLING_MERGE", "", "lint looks into the registered repositories beside this one, or where DESK_ROOTS puts them; to check several together, repeat --root", onEnv},
	{"ASSAY_VERIFY_ENV_FILE", "", "name each variable a check may have with --grant", onEnv},
	{"ASSAY_VERIFY_SHELL", "", "every check runs in bash", onEnv},
	{"STATUSGEN_REMOTE_TIMEOUT", "", "a read of a remote ends after a fixed time", onEnv},
	{"STATUSGEN_DORA_WORKFLOW", "", "nothing replaces it", onEnv},
	{"ASSAY_COHORT_REPLAY", "", "nothing replaces it", onEnv},
}

// swapped says what replaced a name that was in a place, or "".
func swapped(in, name string) string {
	for _, r := range replaced {
		if (r.in == in || slices.Contains(strings.Fields(r.in), in)) && slices.Contains(strings.Fields(r.names), name) {
			return gone(r.instead).String()
		}
	}
	return ""
}
