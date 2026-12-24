package cli

// ownTool: the workflow records left statusgen for a command of their own.
const ownTool = "; no release carries it, so build it: `cd workflow && go build -o DIR/assay-workflow ./cmd/assay-workflow`"

// replaced is every command and flag of the last release that this one does not run, and what to
// do instead. It is here for one release. An old call must hear why it did nothing: silence would
// read as a pass.
var replaced = []struct {
	names   string // each is refused as a command and as a flag
	takes   string // flags that went with it
	instead string
}{
	{"acceptance-route", "", "its open remarks are on the brief's sign-off card, which --verify-issues raises; closing the card rules on them"},
	{"export-evidence", "", "a brief's records, in docs/streams/<stream>/records/<NN>, are its evidence; `statusgen export` prints them all"},
	{"export-audit-pack", "release o generated", "nothing replaces the pack; the records under docs/streams are the evidence, and `statusgen export` prints them all"},
	{"requirements-rollup", "", "nothing replaces the summary; the requirements themselves stay in docs/streams/requirements"},
	{"telemetry", "telemetry-dry-run", "nothing replaces it; statusgen sends no data"},
	{"context", "", "nothing replaces the receipt; read the brief and what its sources name"},
	{"flow", "ci-hours-per-day", "use --leadtime and --flow-efficiency"},
	{"lifecycle-preflight", "", "lint and --decision-gate judge a change against its base"},
	{"owed-issues", "owed-markers", "nothing opens these issues; STATUS.md names every row that has no brief file"},
	{"sibling-merge", "sibling-root", "repeat --root to check several repositories together"},
	{"patterns", "", "use `assay-workflow patterns` with the same flags" + ownTool},
	{"instance", "", "use `assay-workflow instance` with the same flags" + ownTool},
	{"runtime-resource", "", "use `assay-workflow runtime-resource` with the same flags" + ownTool},

	{"coverage", "coverage-replay-at", "use verifyclosure"},
	{"receipt", "", "use eligibility --json"},
	{"phantoms", "", "lint reports them"},
	{"witnessdigest", "", "a record names its checks by hash"},
	{"delivery-bind", "", "reconcile records deliveries"},
	{"backfill-history backfill outcomes", "", "use migrate records-v1"},
	{"drive-issues", "drive-markers", "use --drive-snapshot"},
	{"transcribe-scan-delta", "scan-delta-pubkey", "use --transcribe-scan"},
	{"register-links", "", "lint reports what does not link"},
	{"instrument-audit", "roots", "`statusgen rules` lists every rule"},
	{"lint-audit", "", "lint --json counts every rule"},
	{"issues", "stale-issue-days team-logins", "ask the forge for its issues"},
	{"self-improvement", "", "ask the forge for its issues"},
	{"ladder", "", "use --autonomy"},
	{"cluster-pending-queue", "", "--gate-scores names the class of every brief"},
	{"__verifyrun-netns __verifyrun-contract-stage", "", "use verifyrun, which starts its own sandbox"},

	{"changed changed-only scope", "", "lint reads the whole repository in seconds"},
	{"require-claims", "", "read claimsKnown in the answer of --next-up"},
	{"main-health", "", "nothing ever supplied it"},
	{"record-base", "", "use --base"},
	{"history", "", "the history is the records of each brief"},
	{"by", "", "dora is per stream"},
	{"series", "", "use --weekly or --daily on --verif-backlog"},
	{"bottleneck-out", "", "redirect the output"},
	{"overflow-threshold", "", "use --span"},
}
