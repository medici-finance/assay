// deskread — the read verb statusgen reaches a forge through (the statusgen-off-the-forge-CLI
// brief, slice 1).
//
// WHY THIS EXISTS. statusgen is a separate Go module that does not import deskkit, and it
// carried its own forge-CLI shell-outs, so none of the guarantees the seam gives the desk verbs
// — the enumerated operation set, the refusal instead of a fallback, the per-forge backend —
// reached it. This verb is the seam's read half packaged as a process: statusgen runs it and
// parses JSON, rather than linking a package or shelling a forge CLI. The module boundary stays;
// the forge dependency leaves.
//
// ITS MIGRATIONS ADD NO OPERATION TO Forge. The kinds statusgen's first migrations consume map
// onto operations the interface already enumerated with both backends: `issues` is
// deskkit.Forge.ListOpenIssues, `trust` is deskkit.Forge.IssueTrustEvents, and `comments` is
// deskkit.Forge.ListCommentsTyped on the issue or change target its address flag names. The
// reads statusgen's remaining sites needed and the frozen surface lacked were added SEPARATELY,
// under the freeze rule, by forge-neutral brief 33: ops 55-58 (ListIssues, IssueStateEvents,
// ListChangeCommits, RepoDefaultBranch) and their result fields, with this verb's kinds as their
// consuming call sites — `issue-list` (op 55), `issue-states` (op 56), `change-commits` (op 57),
// `default-branch` (op 58), plus `issue`, `changes`, `change` and `change-files`, which carry the
// new result fields of existing operations. Each new kind is waiting on statusgen's migration
// (forge-neutral brief 18). forge-neutral brief 35 consumes `issue` and the new `comments` fields
// in the ruling resolver, the new `comments` fields and change target in the transcribe lanes'
// sign-off resolver, and `issue` with `trust` in the verdict-issue read. Every kind is TRANSPORT:
// it carries the forge's answer, absent values stay absent, and no kind maps an author type or an
// edit time to an accept-or-refuse outcome — that mapping belongs to the consumer.
//
// THREE ADDRESSING SHAPES. Per-REPO kinds (`issues`, `issue-list`, `changes`, `default-branch`)
// take --repo. Per-ISSUE kinds (`trust`, `issue`, `issue-states`) take --issue owner/name#N, and
// per-CHANGE kinds (`change`, `change-commits`, `change-files`) take --change owner/name#N.
// `comments` takes EXACTLY ONE of --issue and --change: the caller names the target, the verb
// never guesses it from the number and never retries under the other target, because on a forge
// with separate issue and change number sequences (GitLab) the same number names two different
// threads. `trust` and `comments --issue` are what statusgen's --scan-issues trust gate and
// un-block lane consume, one issue at a time, in place of the `gh api graphql` / `gh api
// --paginate` shell-outs that 401'd under a replaced HOME. Each kind accepts exactly its own
// address flag and refuses the others, so a caller can never ask a per-issue kind for a whole
// repo or the other way round; --state and --label are accepted only by the kinds that define them.
//
// WHY A NEW VERB RATHER THAN A deskboard SUBCOMMAND. deskboard's subcommands all COMPOSE a desk
// view (prs, queue, health, next-up, throughput, stalled …) under the roster's scope and
// staleness semantics; a raw read is the only one whose output would not be a board, and the
// caller would have to opt out of every board-shaped default to use it. deskboard's permit
// register row was also deliberately narrowed by the read-verbs brief and spent by the
// non-board-reads brief — a new consumer inside it re-widens a row the stream just closed. And
// the JSON contract below is pinned by a consumer across a module boundary and a pinned release,
// so it must not move whenever a board schema does.
//
// ONE INVOCATION SERVES A REPO SET. --repo is repeatable and the reads run concurrently under a
// bounded worker count. This is the performance half of the verb and the reason it is not one
// call per repo in a loop: the shape it replaces was N serial process starts, N token
// resolutions and N sequential round trips.
//
// PARTIAL IS A RESULT, NOT AN ERROR. A repo that could not be read appears in "partial" with its
// reason and does NOT appear in "repos"; the exit code stays 0. A caller that treats "some repos
// unreadable" as "nothing found anywhere" is exactly the could-not-check-as-a-clean failure this
// shape exists to prevent — the envelope makes the distinction unmissable. Only when NO repo
// could be read is the run unverifiable (exit 6).
//
// Exit codes (deskkit contract): 0 ok (including a partial read) · 3 disabled · 5 refused (bad
// flags or an unknown kind) · 6 unverifiable (no repo — or, for a per-issue kind, no issue —
// could be read).
package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/perfrec"
	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// envelopeSchema is the version of the JSON contract below. A consumer checks it and REFUSES an
// unrecognised value rather than best-effort parsing — the same fail-closed direction statusgen's
// own brief parser already takes on an unknown brief schema. Bump it only for a change a pinned
// consumer could not read correctly; adding an omitempty field is not such a change.
const envelopeSchema = 1

// readKinds is the CLOSED set of reads this verb serves. It is a set of KINDS, never an address:
// there is no --query, --endpoint or --path flag, and adding one would reopen exactly the
// passthrough the forge-surface control forbids. Slice 1 landed `issues`; each further kind is
// added with the call site that consumes it (`trust` and `comments`: statusgen --scan-issues'
// trust gate and un-block lane; the forge-neutral brief 33 kinds: statusgen's remaining sites,
// per forge-neutral briefs 18 and 35).
var readKinds = map[string]string{
	"issues":         "open issues per repo (deskkit.Forge.ListOpenIssues)",
	"trust":          "an issue's trust-gate content events, one bounded page (deskkit.Forge.IssueTrustEvents)",
	"comments":       "an issue's or a change's whole comment thread, oldest first (deskkit.Forge.ListCommentsTyped, on the target the address flag names)",
	"issue-list":     "issues of a stated state, optionally one label, with Incomplete on overflow (deskkit.Forge.ListIssues)",
	"issue":          "one issue: state, body, author with type, closer (deskkit.Forge.GetIssueTyped, issue kind)",
	"issue-states":   "an issue's close/reopen events and closing changes (deskkit.Forge.IssueStateEvents)",
	"label-events":   "an issue's whole label history, unnamed events kept, with Complete (deskkit.Forge.IssueLabelHistory)",
	"changes":        "changes of a stated state with author, base, fork facts (deskkit.Forge.ListChanges)",
	"change":         "one change, with its merge-commit SHA (deskkit.Forge.GetPullRequest)",
	"change-commits": "a change's own commits and who the forge says made each, with Complete (deskkit.Forge.ListChangeCommits)",
	"change-files":   "a change's file list with patches, reconciled against its file count (deskkit.Forge.ListChangedFiles + GetPullRequest)",
	"reviews":        "a change's whole review array, oldest first, one row per submission (deskkit.Forge.ReviewsAtHead)",
	"default-branch": "a repository's default branch (deskkit.Forge.RepoDefaultBranch)",
	"self":           "the account that deskread reads as, as the forge names it (deskkit.SelfAccount)",
	"commit":         "who the forge says made a commit, whether it verified the signature, and the changes that carry it (deskkit.ReadCommits)",
	"commit-changes": "the numbers of the changes the forge associates with one commit, any state (deskkit.Forge.ListCommitChanges)",
	"change-trust":   "a change's trust-gate content events, its body-edit time included (deskkit.Forge.PRTrustEvents)",
	"issue-record":   "issue, comments, issue-states, label-events and when the text was edited, in one answer (deskkit.ReadItems)",
	"change-record":  "change, comments, reviews and when the text was edited, in one answer (deskkit.ReadItems)",
}

// repoKinds are addressed by --repo; issueKinds by --issue; changeKinds by --change. `comments`
// is in BOTH issueKinds and changeKinds and must be given exactly one of the two.
var (
	repoKinds   = map[string]bool{"issues": true, "issue-list": true, "changes": true, "default-branch": true, "commit": true, "commit-changes": true, "self": true}
	issueKinds  = map[string]bool{"trust": true, "comments": true, "issue": true, "issue-states": true, "label-events": true, "issue-record": true}
	changeKinds = map[string]bool{"comments": true, "change": true, "change-commits": true, "change-files": true, "reviews": true, "change-trust": true, "change-record": true}
)

// stateWords is the CLOSED --state vocabulary per kind that takes one. A kind absent from this
// map refuses --state; a word absent from its kind's set is refused (exit 5), never defaulted.
var stateWords = map[string][]string{
	"issue-list": {deskkit.IssueStateOpen, deskkit.IssueStateClosed, deskkit.IssueStateAll},
	"changes":    {"open", "merged", "closed", "all"},
}

// helpLong is the root help's prose. The kinds and flags are generated from the command tree
// (desktools-v2/45); this is what the tree cannot say on its own.
var helpLong = `deskread — read-only forge reads on the seam, as JSON

addressing: per-repo kinds (issues, issue-list, changes, default-branch, commit, commit-changes, self) take --repo
<owner/repo>; per-issue kinds (trust, issue, issue-states, label-events) take --issue <owner/repo#N>;
per-change kinds (change, change-commits, change-files, reviews, change-trust) take --change
<owner/repo#N>; comments takes exactly one of --issue and --change. commit-changes also takes
exactly one --sha <40-hex commit SHA>; commit takes one --repo and any number of --sha. Each address flag repeats, and ONE
invocation serves the whole set, read concurrently (--max-parallel, default 6).
--state: issue-list (open|closed|all, default open) and changes (open|merged|closed|all,
required); any other word, or --state on another kind, is refused. --label: issue-list
only; ONE label (a comma is refused — the forge reads it as a list).

output: a versioned JSON envelope on stdout

  {"schema": 1, "kind": "issues",
   "repos":   [{"repo": "o/n", "issues": [{"number": …, "state": "open", …}]}],
   "partial": [{"repo": "o/n", "reason": "…"}]}

  per-repo kinds answer under "repos": issue-list adds "incomplete" and "pageCap" beside
  "issues" (each issue also carries "closedAt" once closed); changes answers "changes" with
  "incomplete" and "pageCap" (each change also carries "updatedAt", the forge's last-modified
  time, and the walk is most-recently-updated first, so a window older than every listed
  "updatedAt" is fully covered even when "incomplete" is true); default-branch answers
  "defaultBranch"; commit-changes answers "commitChanges", the change numbers in any state (an
  empty list is the answer "no change is behind this commit"); self answers "self", the account
  {"login": …, "id": …, "type": "User|Bot"} whose credential this run reads the repository with.
  No flag or variable supplies it, and a job's workflow token has no such answer.

  {"schema": 1, "kind": "commit",
   "commits": [{"repo": "o/n", "sha": "…", "verified": true, "author": {"login": …, "id": …, "type": …},
                "committer": {…}, "changes": [{"number": 7, "mergeCommitSha": "…", "author": {…}}]}],
   "partial": [{"repo": "o/n", "sha": "…", "reason": "…"}]}

  author and committer are the accounts the forge links to the addresses typed in the commit, null
  where it links none. Anybody can type an address: only "verified" says that the forge checked the
  signature, and then the committer is the account that signed (the forge signs its own commits as
  committer web-flow, id 19864447 on github.com). "reason" is the forge's word when it did not verify.
  On GitLab "verified" is null and "reason" says why; the changes and who opened them are its word.
  "mergeCommitSha" stands only on a merged change, and [] says that no change carries the commit.
  The forge also answers for a commit that only a fork of the repository has: an answer does not say
  that the commit is on any branch here. Take the SHA from the repository's own history.
  change-commits gives the first fields per commit under "commits", beside "shas" and "complete".

  every envelope carries "usage": {"requests": …, "remaining": …, "alone": …}, the requests this run
  sent and how many the forge says are left this hour; "remaining" is absent when it did not say.
  "alone" counts what a shared request did not give whole, so that it was read by itself.

  {"schema": 1, "kind": "trust",
   "items":   [{"repo": "o/n", "number": 7, "trust": {"bodyEditedAt": "…", "complete": true,
               "bodyHistoryKnown": true,
               "events": [{"authorLogin": …, "authorId": …, "createdAt": …, "editedAt": …}]}}],
   "partial": [{"repo": "o/n", "number": 7, "reason": "…"}]}

  {"schema": 1, "kind": "comments",
   "items":   [{"repo": "o/n", "number": 7, "comments": [{"authorLogin": …, "authorId": …,
               "createdAt": …, "body": …, "databaseId": …, "authorType": …, "url": …,
               "updatedAt": …, "internal": …}]}],
   "partial": [{"repo": "o/n", "number": 7, "reason": "…"}]}

  per-issue and per-change kinds answer under "items", one key per kind: "issue",
  "issueStates", "labelEvents", "change", "changeCommits", "changeFiles", "reviews"; change-trust
  answers "trust", the trust kind's shape read on the change.

  reviews answers a list, [{"authorLogin": …, "authorId": …, "submissionId": …, "url": …, "state": "APPROVED|CHANGES_REQUESTED|
  COMMENTED|DISMISSED|PENDING", "commitId": …, "submittedAt": …, "body": …}], every submission oldest first
  (an empty list is a real answer: nobody has reviewed). It is transport: it carries no verdict.

  label-events answers {"complete": …, "events": [{"label": …, "removed": …, "createdAt": …,
  "actorLogin": …, "actorId": …, "via": …}]}: the whole history oldest first, an event whose label the
  forge no longer names kept with an empty "label", an absent actor kept as an empty login and
  id 0. "via" is "hand", or "app" when an App acted under the actor's account; absent = the forge did
  not say. "complete": false means a page bound was hit and the history is partial. The kind is
  transport: it carries no verdict about the events.

  issue-record and change-record answer several kinds at once, each under its own key. "failed" names
  each kind that could not be read, by its name, with the reason; its key is absent then. "trust" holds
  no events there, and says so with "complete": false. "labelEvents" has no "via", and is absent where
  the shared request can't tell the history, as after a change of a label, or where its events do not
  lead to the labels of the issue: ask label-events then. One line on stderr says how many and why.

A repo (or issue, or change) that could not be read lands in "partial" with its reason and is
ABSENT from "repos" ("items"); the exit code is still 0. That is deliberate: a caller must be
able to tell "no open issues" / "no comments" from "could not look". Exit 6 only when NOTHING in
the set could be read. A trust read's "complete": false means the thread overflowed the single
bounded page — the caller fails that issue closed; it is an answer, not a partial. The same holds
for every "complete": false and "incomplete": true the other kinds carry.

issues, changes, issue-list --label and label-events use what earlier reads kept on this machine, where
the forge's answer to this read confirms it. --live reads all of it from the forge. Without it, a new
label or title in a list that the forge served more than 20 minutes late can be missing for up to 12
hours, so a caller that decides by a label in a list what is dispatched or trusted gives --live.

Absent is never a value: an empty "authorType", "updatedAt", "closedBy", "mergeCommitSha",
"crossRepo" or "headRepo" is could-not-check for the consumer, never "User", "unedited", "no
closer", "no merge commit" or "same repository". A file with "patchAbsent": true has a patch
the forge did not serve, never an empty one. No kind maps any of these to an outcome.

identity: two transports, named in the envelope's "identity" object and on one stderr line.
  app-custody (the default): reads authenticate as this session's minted App role via the deskkit
  resolver. There is no ambient-credential fallback: a session with no resolvable role is
  refused, never silently degraded onto whatever the local forge CLI happens to hold.
  ci-workflow-token (opt-in): --ci-workflow-token alone selects it. It is CI-only (refused
  outside a CI job and on pull_request_target), read-only (every write method is refused),
  same-repository (only the job's own GITHUB_REPOSITORY is read; another --repo lands in
  "partial" and a --issue/--change in another repository is refused), and limited to these kinds:
  ` + strings.Join(sortedCIKinds(), ", ") + `.
  The token is read from DESKREAD_CI_WORKFLOW_TOKEN only and must be
  an installation token (ghs_); without the flag that variable is ignored. A refusal reads
  "deskread: refused [ci-transport:<layer>]: <reason>" and exits 5. The identity object's
  repository and runId are copied from the environment and are NOT verified: CI detection is a
  guard against misuse, not proof of a CI job.
`

func main() {
	selected := perfrec.ResolveContext(perfrec.ContextInput{})
	os.Exit(deskkit.PerfRunMeasured("deskread", nil, os.Args[1:], func(a []string, measurement *perfrec.Session) (int, perfrec.Context) {
		sink := func(c perfrec.Context) {
			selected = c
			if measurement != nil {
				measurement.SelectContext(c)
			}
		}
		code := execute(a, os.Stdout, os.Stderr, startup, sink)
		return code, selected
	}))
}

// startup is what every real run does first, after its command line parsed and its values
// passed their checks, and never for help or version (desktools-v2/45: help reads nothing).
// The custody path reads the roster to resolve its acting role, so its class is
// ciEligible=false: config-home file only, never the environment, in CI as well as locally.
// Only the explicit --ci-workflow-token opt-in changes that (toolClassFor).
func startup(stderr io.Writer, ci bool) int {
	deskkit.SetToolClass(toolClassFor(ci))
	deskkit.EchoEffectiveConfig(stderr)
	if !deskkit.CheckVerbActivation(stderr) {
		return deskkit.ExitUnverifiable
	}
	return deskkit.ExitOK
}

// run is execute without the process startup: the in-package tests' entry, as before.
func run(args []string, stdout, stderr io.Writer) int {
	return execute(args, stdout, stderr, nil)
}

// ciTransportKinds is the CLOSED set of read kinds the CI workflow-token transport serves. It is
// separate from readKinds on purpose: a kind added to readKinds is NOT served under the CI
// transport until a reviewed diff adds it here, with the job that needs it and what it returns.
// "board jobs" are lint, regen, model-autoflip and reconcile in the statusgen workflow;
// "card jobs" are verify-gate-open and verify-gate-close. change-files is left out: the one job
// that would ask for it, the auto-flip's preview, prints no file of an open change.
// TestCITransportKindsAreReads pins the whole list.
var ciTransportKinds = map[string]bool{
	"issues":         true, // board jobs: the open issues, with labels and author
	"trust":          true, // board and card jobs: when an issue's text and comments were written and edited
	"comments":       true, // board and card jobs: a thread, where approvals and rulings are given
	"issue":          true, // board and card jobs: one issue's state, text and author
	"label-events":   true, // board jobs: who put which label on an issue, and who took it off
	"issue-list":     true, // board and card jobs: the sign-off cards, closed ones too, by label
	"issue-states":   true, // board and card jobs: who closed or reopened a sign-off card, and when
	"changes":        true, // board and card jobs: the merged changes, which say what was delivered
	"change":         true, // board and card jobs: one delivering change's text, author and merge commit
	"reviews":        true, // board and card jobs: who approved a delivering change, at which commit
	"change-trust":   true, // board and card jobs: whether a delivering change's text was edited later
	"change-commits": true, // the lint of a change: which accounts made the commits behind a squash that brought a run
	"commit":         true, // board and card jobs: which account made the commit that recorded a check's run
	"issue-record":   true, // board and card jobs: issue, comments, issue-states, trust and label-events in one read
	"change-record":  true, // board and card jobs: change, comments, reviews and change-trust in one read
}

// toolClassFor is the one place deskread picks its roster class. The CI class (ClassForTool(true),
// which is ClassCI only inside CI) is chosen ONLY when the command line parsed cleanly and carried
// the --ci-workflow-token opt-in as a flag of its own — the command tree hands startup that parsed
// value, so the opt-in written as another flag's value, or on a line the parser refused, never
// reaches here. Everything else is today's ClassForTool(false): config-home file only. Under the
// CI transport deskread resolves no acting role, so this does not loosen the rule that acting
// tools stay file-only.
func toolClassFor(ci bool) deskkit.ToolClass {
	return deskkit.ClassForTool(ci)
}

// readFn is the typed handler the command tree calls; the contract tests replace it to observe
// the values that reach it.
var readFn = readKind

// onResolve, when set, sees every invocation's resolved settings (the contract tests' window on
// which source won).
var onResolve func(*cli.Values)

// exitErr is a handler's exit code carried as an error, so cli.Run keeps it.
type exitErr int

func (e exitErr) Error() string { return "exit " + strconv.Itoa(int(e)) }
func (e exitErr) ExitCode() int { return int(e) }

func codeErr(code int) error {
	if code == deskkit.ExitOK {
		return nil
	}
	return exitErr(code)
}

// versionLine is what --version and the legacy `version` word print.
func versionLine() string {
	s, b := deskkit.Version()
	return fmt.Sprintf("deskread sourceSHA=%s builtAt=%s releaseTag=%s", s, b, deskkit.ReleaseTagOrDev())
}

// bindings are the settings every read kind declares: flags and defaults only, no environment
// variable and no configuration file (DESKREAD_CI_WORKFLOW_TOKEN is the CI transport's credential,
// read by its gate, never a setting and never on argv). Every kind takes every flag, as the
// hand-rolled parser did; which flags a kind accepts is checkAddressing's to refuse, in its own
// words, against the kind.
func bindings() []cli.Binding {
	return []cli.Binding{
		{Key: "repo", Kind: cli.StringArray, Flag: "repo", Usage: "`owner/repo` to read (repeatable; per-repo kinds)"},
		{Key: "issue", Kind: cli.StringArray, Flag: "issue", Usage: "`owner/repo#N` issue to read (repeatable; trust, issue, issue-states, label-events, comments)"},
		{Key: "change", Kind: cli.StringArray, Flag: "change", Usage: "`owner/repo#N` change to read (repeatable; change, change-commits, change-files, comments)"},
		{Key: "state", Kind: cli.StringArray, Flag: "state", Usage: "the state `word` (issue-list, changes; exactly one)"},
		{Key: "label", Kind: cli.StringArray, Flag: "label", Usage: "ONE label `name` (issue-list only; exactly one)"},
		{Key: "sha", Kind: cli.StringArray, Flag: "sha", Usage: "a full commit `sha` (commit: repeatable; commit-changes: exactly one)"},
		{Key: "ci-workflow-token", Kind: cli.Bool, Flag: strings.TrimPrefix(ciWorkflowTokenFlag, "--"),
			Usage: "read as the CI job's own workflow token instead of an App role (CI only)"},
		{Key: "live", Kind: cli.Bool, Flag: "live", Usage: "read every list and history from the forge, and nothing kept on this machine"},
		{Key: "max-parallel", Kind: cli.String, Flag: "max-parallel", Default: "6", Usage: "read at most `N` of the set concurrently"},
	}
}

// execute runs one invocation against a fresh command tree. pre is the process startup (nil in
// the in-package tests, as run never did it).
func execute(args []string, stdout, stderr io.Writer, pre func(io.Writer, bool) int, sinks ...func(perfrec.Context)) int {
	var sink func(perfrec.Context)
	if len(sinks) > 0 {
		sink = sinks[0]
	}
	build := func() *cobra.Command {
		root := cli.NewRoot("deskread <kind> [flags]", "read-only forge reads on the seam, as JSON")
		root.Long = helpLong
		// A word that names no kind is refused before anything runs: the kind set is closed.
		root.Args = func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("refused: unknown read kind %q — the kind set is closed (%s)",
					args[0], strings.Join(sortedKinds(), ", "))
			}
			return nil
		}
		// A bare deskread still prints its usage to stderr and refuses (exit 5): a caller that ran
		// it with no kind asked for no read.
		root.RunE = func(cmd *cobra.Command, _ []string) error {
			cmd.SetOut(stderr)
			_ = cmd.Usage()
			return exitErr(deskkit.ExitRefused)
		}
		for _, kind := range sortedKinds() {
			kind := kind
			c := &cobra.Command{Use: kind, Short: readKinds[kind], Args: cobra.NoArgs}
			set := cli.Declare(c, bindings()...)
			c.RunE = func(*cobra.Command, []string) error {
				return codeErr(kindCommand(kind, set, stdout, stderr, pre))
			}
			root.AddCommand(c)
		}
		root.AddCommand(&cobra.Command{Use: "version", Short: "print the version", Hidden: true, Args: cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error {
				fmt.Fprintln(stdout, versionLine())
				return nil
			}})
		return root
	}
	return cli.Run(build, args, cli.Options{
		Performance:     sink,
		IO:              cli.IO{Out: stdout, Err: stderr},
		Version:         versionLine(),
		VersionTemplate: "{{.Version}}\n",
		// A parse error keeps the legacy refusal code (5), not the adapter's default.
		UsageExit: deskkit.ExitRefused,
	})
}

// kindCommand turns the parsed values into readOpts, refusing a bad value in the hand-rolled
// parser's own words, then runs the process startup and the read.
func kindCommand(kind string, set *cli.Set, stdout, stderr io.Writer, pre func(io.Writer, bool) int) int {
	v, err := set.Resolve(cli.Inputs{})
	if err != nil {
		fmt.Fprintf(stderr, "deskread: refused: %v\n", err)
		return deskkit.ExitRefused
	}
	if onResolve != nil {
		onResolve(v)
	}
	o, ferr := optsFrom(v)
	if ferr != nil {
		fmt.Fprintf(stderr, "deskread: refused: %v\n", ferr)
		return deskkit.ExitRefused
	}
	if pre != nil {
		if code := pre(stderr, o.ci); code != deskkit.ExitOK {
			return code
		}
	}
	return readFn(kind, o, stdout, stderr)
}

// readKind is the read itself, from parsed options: the CI gate, addressing, then the reads.
func readKind(kind string, o readOpts, stdout, stderr io.Writer) int {
	// Every refusal below happens BEFORE any forge is resolved, so a refused run makes zero
	// forge calls.
	ce := readCIEnv()
	if o.ci {
		tr, layer, reason := ciGate(kind, ce)
		if tr == nil {
			return ciRefuse(stderr, layer, reason)
		}
		o.ciT = tr
	} else if ce.token != "" {
		// The opt-in is the flag alone: a token that is merely present is never used.
		fmt.Fprintf(stderr, "deskread: %s is set but ignored: --ci-workflow-token was not given, so the App custody path runs\n", ciTokenEnv)
	}
	if rerr := checkAddressing(kind, &o); rerr != nil {
		fmt.Fprintf(stderr, "deskread: refused: %v\n", rerr)
		return deskkit.ExitRefused
	}
	if o.ciT != nil {
		if layer, reason := ciGateTargets(kind, o); layer != "" {
			return ciRefuse(stderr, layer, reason)
		}
	}
	resetCustodyRole()
	deskkit.ResetForgeUse()
	if kind == "commit" {
		return runCommits(o, stdout, stderr)
	}
	if !repoKinds[kind] {
		return runPerItem(kind, o, stdout, stderr)
	}

	env := readSet(kind, o)
	env.Identity, env.Usage = identityFor(o), usage()
	writeIdentityLine(stderr, env.Identity)
	enc, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "deskread: could-not-check: rendering the envelope failed: %v\n", err)
		return deskkit.ExitUnverifiable
	}
	fmt.Fprintln(stdout, string(enc))

	// EVERY repo unreadable is the one case that is not a partial result: there is nothing to
	// be partial ABOUT, and a consumer handed an all-empty envelope with exit 0 would have no
	// signal left. The reasons are still in the envelope, so the caller can report them.
	if len(env.Repos) == 0 {
		fmt.Fprintf(stderr, "deskread: could-not-check: no repo in the set of %d could be read\n", len(o.repos))
		return deskkit.ExitUnverifiable
	}
	return deskkit.ExitOK
}

// checkAddressing refuses every flag the kind does not define, and an empty address set. For the
// per-item kinds it settles the ONE target the run reads (o.target, o.items): `comments` with both
// --issue and --change, or with neither, is refused — the caller names the target.
func checkAddressing(kind string, o *readOpts) error {
	if words, takes := stateWords[kind]; takes {
		if o.state == "" && kind == "issue-list" {
			o.state = deskkit.IssueStateOpen
		}
		if o.state == "" {
			return fmt.Errorf("the %q kind needs --state (%s) — the state set is stated, never defaulted", kind, strings.Join(words, "|"))
		}
		if !contains(words, o.state) {
			return fmt.Errorf("unknown --state %q for the %q kind (want %s)", o.state, kind, strings.Join(words, "|"))
		}
	} else if o.stateSet {
		return fmt.Errorf("--state does not apply to the %q kind", kind)
	}
	if o.labelSet && kind != "issue-list" {
		return fmt.Errorf("--label does not apply to the %q kind", kind)
	}
	if o.labelSet {
		if strings.TrimSpace(o.label) == "" {
			return fmt.Errorf("--label needs a non-empty value")
		}
		if strings.Contains(o.label, ",") {
			return fmt.Errorf("--label %q contains a comma, which the forge reads as a list of labels — one label only", o.label)
		}
	}

	byCommit := kind == "commit" || kind == "commit-changes"
	switch {
	case !byCommit && len(o.shas) > 0:
		return fmt.Errorf("--sha does not apply to the %q kind", kind)
	case byCommit && len(o.shas) == 0:
		return fmt.Errorf("the %q kind needs --sha <commit SHA> — the commit is stated, never defaulted", kind)
	case kind == "commit-changes" && len(o.shas) > 1:
		return fmt.Errorf("--sha needs exactly one value for the %q kind", kind)
	case kind == "commit" && len(o.repos) > 1:
		return fmt.Errorf("the %q kind reads one repository at a time (--repo)", kind)
	}
	for _, sha := range o.shas {
		if !fullCommitSHA(sha) {
			return fmt.Errorf("bad --sha %q — expected a full 40-character hex commit SHA", sha)
		}
	}
	var shas []string
	for _, sha := range o.shas {
		if !contains(shas, sha) {
			shas = append(shas, sha)
		}
	}
	o.shas = shas

	if repoKinds[kind] {
		if len(o.issues) > 0 || len(o.changes) > 0 {
			return fmt.Errorf("--issue/--change do not address the %q kind — it reads whole repos (--repo)", kind)
		}
		if len(o.repos) == 0 {
			return fmt.Errorf("no --repo given — an empty set is never reported as an empty result")
		}
		return nil
	}
	if len(o.repos) > 0 {
		return fmt.Errorf("--repo does not address the %q kind — it reads one item at a time (%s)", kind, addrFlags(kind))
	}
	switch {
	case len(o.issues) > 0 && len(o.changes) > 0:
		return fmt.Errorf("the %q kind takes exactly one of --issue and --change, never both — the caller names the target", kind)
	case len(o.issues) > 0:
		if !issueKinds[kind] {
			return fmt.Errorf("--issue does not address the %q kind — it reads changes (--change owner/name#N)", kind)
		}
		o.target, o.items = deskkit.TargetIssue, o.issues
	case len(o.changes) > 0:
		if !changeKinds[kind] {
			return fmt.Errorf("--change does not address the %q kind — it reads issues (--issue owner/name#N)", kind)
		}
		o.target, o.items = deskkit.TargetChange, o.changes
	default:
		return fmt.Errorf("no %s given — an empty set is never reported as an empty result", addrFlags(kind))
	}
	return nil
}

// fullCommitSHA is a full 40-character hex commit SHA. An abbreviated SHA is refused: the forge
// may resolve it to a different commit than the caller holds.
func fullCommitSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

func addrFlags(kind string) string {
	switch {
	case issueKinds[kind] && changeKinds[kind]:
		return "--issue or --change owner/name#N"
	case changeKinds[kind]:
		return "--change owner/name#N"
	}
	return "--issue owner/name#N"
}

func contains(set []string, w string) bool {
	for _, s := range set {
		if s == w {
			return true
		}
	}
	return false
}

func sortedKinds() []string {
	out := make([]string, 0, len(readKinds))
	for k := range readKinds {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// issueTarget is one --issue or --change address: a repo coordinate plus a number.
type issueTarget struct {
	Repo   string
	Number int
}

// readOpts is everything optsFrom read. target/items are settled by checkAddressing.
type readOpts struct {
	repos       []string
	issues      []issueTarget
	changes     []issueTarget
	state       string
	stateSet    bool
	label       string
	labelSet    bool
	shas        []string
	maxParallel int
	live        bool // use nothing that is kept on this machine

	target deskkit.TargetKind
	items  []issueTarget

	// ci is the --ci-workflow-token opt-in as parsed; ciT is the transport the gate settled (nil
	// on the custody path). The token lives only inside ciT and is never rendered.
	ci  bool
	ciT *ciTransport
}

// optsFrom reads the repeatable --repo, --issue and --change sets, the --state and --label
// filters and the concurrency bound from the parsed values, with the checks the hand-rolled
// parser made: a malformed address is refused rather than half-read, --state and --label take
// exactly one value, and a repeated address is read once. An unknown flag never gets here — the
// command tree refuses it (a typo'd flag that silently does nothing is how a caller ends up
// reading a narrower set than it asked for and never finds out). Which flags a kind accepts is
// checked afterwards, against the kind (checkAddressing).
func optsFrom(v *cli.Values) (readOpts, error) {
	o := readOpts{maxParallel: 6}
	seen := map[string]bool{}
	for _, raw := range v.Strings("repo") {
		r := strings.TrimSpace(raw)
		if !validRepoSlug(r) {
			return o, fmt.Errorf("bad --repo %q — expected owner/name", r)
		}
		if !seen[r] {
			seen[r] = true
			o.repos = append(o.repos, r)
		}
	}
	for _, f := range []struct {
		flag string
		dst  *[]issueTarget
	}{{"--issue", &o.issues}, {"--change", &o.changes}} {
		seenT := map[issueTarget]bool{}
		for _, raw := range v.Strings(strings.TrimPrefix(f.flag, "--")) {
			tgt, terr := parseItemTarget(f.flag, raw)
			if terr != nil {
				return o, terr
			}
			if !seenT[tgt] {
				seenT[tgt] = true
				*f.dst = append(*f.dst, tgt)
			}
		}
	}
	if st := v.Strings("state"); len(st) > 1 {
		return o, fmt.Errorf("--state needs exactly one value")
	} else if len(st) == 1 {
		o.state, o.stateSet = strings.TrimSpace(st[0]), true
	}
	if lb := v.Strings("label"); len(lb) > 1 {
		return o, fmt.Errorf("--label needs exactly one value")
	} else if len(lb) == 1 {
		o.label, o.labelSet = lb[0], true
	}
	for _, raw := range v.Strings("sha") {
		o.shas = append(o.shas, strings.ToLower(strings.TrimSpace(raw)))
	}
	o.ci, o.live = v.Bool("ci-workflow-token"), v.Bool("live")
	raw := v.String("max-parallel")
	n := 0
	if _, serr := fmt.Sscanf(raw, "%d", &n); serr != nil || n < 1 {
		return o, fmt.Errorf("bad --max-parallel %q — expected a positive integer", raw)
	}
	o.maxParallel = n
	return o, nil
}

// validRepoSlug is deskkit.ValidRepoSlug, the same check the CI-token constructor re-runs, so the
// verb's argument check and the constructor's cannot drift apart.
func validRepoSlug(r string) bool { return deskkit.ValidRepoSlug(r) }

// parseItemTarget reads `owner/name#N` for --issue or --change. N must be a positive decimal
// integer and the repo a well-formed slug; anything else is refused, never half-parsed into a
// different address.
func parseItemTarget(flag, v string) (issueTarget, error) {
	v = strings.TrimSpace(v)
	repo, num, ok := strings.Cut(v, "#")
	if !ok || !validRepoSlug(repo) {
		return issueTarget{}, fmt.Errorf("bad %s %q — expected owner/name#N", flag, v)
	}
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 || strconv.Itoa(n) != num {
		return issueTarget{}, fmt.Errorf("bad %s %q — the number must be a positive integer", flag, v)
	}
	return issueTarget{Repo: repo, Number: n}, nil
}

// --- the JSON contract -------------------------------------------------------------------

// Envelope is what a consumer parses. Schema is checked FIRST by the consumer; everything else
// is data. Repos and Partial are disjoint by construction.
type Envelope struct {
	Schema  int           `json:"schema"`
	Kind    string        `json:"kind"`
	Repos   []RepoResult  `json:"repos"`
	Partial []PartialRepo `json:"partial"`
	// Identity says which transport authenticated the reads (omitempty and additive: schema
	// stays 1, and a consumer that declares only the fields it reads never sees it). It never
	// carries a credential.
	Identity *IdentityJSON `json:"identity,omitempty"`
	Usage    UsageJSON     `json:"usage"`
}

// UsageJSON is what the run cost, also when it could read only a part. Remaining is absent when the
// forge did not say what is left.
type UsageJSON struct {
	Requests  int64  `json:"requests"`
	Remaining *int64 `json:"remaining,omitempty"`
	Alone     int64  `json:"alone,omitempty"` // read by themselves, since a shared request did not give them whole
}

func usage() UsageJSON {
	n, left, said := deskkit.ForgeUse()
	if !said {
		return UsageJSON{Requests: n, Alone: deskkit.ForgeAlone()}
	}
	return UsageJSON{n, &left, deskkit.ForgeAlone()}
}

// RepoResult is one repo that WAS read. An empty Issues slice is a real answer — "this repo has
// no open issues" — which is precisely the answer a PartialRepo entry does NOT make. Exactly one
// payload is set per kind: Issues (issues, issue-list), Changes (changes), DefaultBranch
// (default-branch). Incomplete and PageCap are set by the bounded list kinds (issue-list,
// changes) and absent on the others.
type RepoResult struct {
	Repo          string       `json:"repo"`
	Issues        []IssueJSON  `json:"issues"`
	Incomplete    *bool        `json:"incomplete,omitempty"`
	PageCap       int          `json:"pageCap,omitempty"`
	Changes       []ChangeJSON `json:"changes,omitempty"`
	DefaultBranch string       `json:"defaultBranch,omitempty"`
	// CommitChanges is set by commit-changes only: non-nil there (an empty list is an answer),
	// nil — and absent on the wire — on every other kind.
	CommitChanges []int        `json:"commitChanges,omitempty"`
	Self          *AccountJSON `json:"self,omitempty"`
}

// MarshalJSON keeps the `issues` kind's pinned output byte-identical — "issues" is ALWAYS present
// on it, as [] when empty — while a kind that carries no issue list omits the key rather than
// rendering a misleading `"issues": null`. Issues is nil exactly when the kind has no issue list;
// the issue-listing kinds always set a non-nil slice.
func (r RepoResult) MarshalJSON() ([]byte, error) {
	type wire struct {
		Repo          string        `json:"repo"`
		Issues        *[]IssueJSON  `json:"issues,omitempty"`
		Incomplete    *bool         `json:"incomplete,omitempty"`
		PageCap       int           `json:"pageCap,omitempty"`
		Changes       *[]ChangeJSON `json:"changes,omitempty"`
		DefaultBranch string        `json:"defaultBranch,omitempty"`
		CommitChanges *[]int        `json:"commitChanges,omitempty"`
		Self          *AccountJSON  `json:"self,omitempty"`
	}
	w := wire{Repo: r.Repo, Incomplete: r.Incomplete, PageCap: r.PageCap, DefaultBranch: r.DefaultBranch, Self: r.Self}
	if r.Issues != nil {
		w.Issues = &r.Issues
	}
	if r.Changes != nil {
		w.Changes = &r.Changes
	}
	if r.CommitChanges != nil {
		w.CommitChanges = &r.CommitChanges
	}
	return json.Marshal(w)
}

// PartialRepo is one repo that was NOT read, and why. It never carries a data field: there is no
// shape in which an unread repo also has a (possibly empty) result. It is the shared forgeread
// Unavailable, so the verb and every consumer of the envelope agree on one shape; Class is omitted
// on the wire unless the read established a more specific reason (a truncated walk).
type PartialRepo = forgeread.Unavailable

// IssueJSON is the shared forgeread.Issue: the backend-independent open-issue fields the interface
// already serves, with the verb's pinned JSON names. ClosedAt and AuthorType are set by
// `issue-list` only (op 55), and only where the forge reported them.
type IssueJSON = forgeread.Issue

// AccountJSON is one deskkit.Account. An empty Type is could-not-check, never "User". An account
// that came without its ID is null: a name alone may belong to somebody else tomorrow.
type AccountJSON struct {
	Login string `json:"login,omitempty"`
	ID    int64  `json:"id"`
	Type  string `json:"type,omitempty"`
}

func accountJSON(a deskkit.Account) *AccountJSON {
	if a.ID <= 0 {
		return nil
	}
	return &AccountJSON{Login: a.Login, ID: a.ID, Type: a.Type}
}

// ChangeJSON is one deskkit.ChangeRef (the `changes` kind). Every forge-neutral brief 33 field is
// omitempty and empty where the forge did not establish it.
type ChangeJSON struct {
	Number    int          `json:"number"`
	State     string       `json:"state"`
	HeadSHA   string       `json:"headSha,omitempty"`
	HeadRef   string       `json:"headRef,omitempty"`
	Title     string       `json:"title,omitempty"`
	Body      string       `json:"body,omitempty"`
	MergedAt  string       `json:"mergedAt,omitempty"`
	UpdatedAt string       `json:"updatedAt,omitempty"`
	Author    *AccountJSON `json:"author,omitempty"`
	BaseRef   string       `json:"baseRef,omitempty"`
	CrossRepo string       `json:"crossRepo,omitempty"`
	HeadRepo  string       `json:"headRepo,omitempty"`
	// MergeCommitSHA is set only for a merged change whose merge made a commit the forge reports.
	MergeCommitSHA string `json:"mergeCommitSha,omitempty"`
}

// readSet performs one per-repo kind across the whole repo set concurrently, bounded by
// maxParallel. Results are re-sorted into the caller's repo ORDER afterwards so the envelope is
// deterministic — a JSON contract whose element order depends on which goroutine finished first
// is a contract no test can pin.
func readSet(kind string, o readOpts) Envelope {
	type slot struct {
		res  *RepoResult
		part *PartialRepo
	}
	slots := make([]slot, len(o.repos))
	sem := make(chan struct{}, o.maxParallel)
	var wg sync.WaitGroup
	for i, r := range o.repos {
		wg.Add(1)
		go func(i int, repo string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res, err := readRepo(kind, repo, o)
			if err != nil {
				slots[i].part = &PartialRepo{Repo: repo, Reason: err.Error(), Class: partialClass(err)}
				return
			}
			slots[i].res = res
		}(i, r)
	}
	wg.Wait()

	env := Envelope{Schema: envelopeSchema, Kind: kind, Repos: []RepoResult{}, Partial: []PartialRepo{}}
	for _, s := range slots {
		switch {
		case s.res != nil:
			env.Repos = append(env.Repos, *s.res)
		case s.part != nil:
			env.Partial = append(env.Partial, *s.part)
		}
	}
	return env
}

// partialClass names why a repo was not read, when the read established more than "it failed": a
// shared-read walk that hit its page ceiling is classed truncated. Everything else keeps the
// default (empty on the wire, unreadable in the SDK).
func partialClass(err error) forgeread.Class {
	if deskkit.ReadClassOf(err) == string(forgeread.ClassTruncated) {
		return forgeread.ClassTruncated
	}
	return ""
}

// readRepo is ONE enumerated operation per per-repo kind, no client-side filtering that could
// turn a read failure into an empty answer.
func readRepo(kind, repo string, o readOpts) (*RepoResult, error) {
	f, fr, err := forgeForRun(repo, o)
	if err != nil {
		return nil, err
	}
	res := &RepoResult{Repo: repo}
	switch kind {
	case "issues":
		list := deskkit.KeptOpenIssues
		if o.live {
			list = deskkit.Forge.ListOpenIssues
		}
		sums, lerr := list(f, fr)
		if lerr != nil {
			return nil, lerr
		}
		res.Issues = make([]IssueJSON, 0, len(sums))
		for _, s := range sums {
			res.Issues = append(res.Issues, IssueJSON{
				Number:      s.Number,
				Title:       s.Title,
				State:       "open", // ListOpenIssues serves open issues by definition.
				AuthorLogin: s.Author.Login,
				AuthorID:    s.Author.ID,
				Labels:      s.Labels,
				CreatedAt:   s.CreatedAt,
				URL:         s.URL,
			})
		}
	case "issue-list":
		list := deskkit.KeptIssueList
		if o.live {
			list = deskkit.Forge.ListIssues
		}
		l, lerr := list(f, fr, deskkit.IssueListQuery{State: o.state, Label: o.label})
		if lerr != nil {
			return nil, lerr
		}
		if l == nil {
			return nil, deskkit.Unverifiable("the forge returned no issue list for "+repo, nil)
		}
		res.Issues = make([]IssueJSON, 0, len(l.Issues))
		for _, s := range l.Issues {
			res.Issues = append(res.Issues, IssueJSON{
				Number: s.Number, Title: s.Title, State: s.State,
				AuthorLogin: s.Author.Login, AuthorID: s.Author.ID, AuthorType: s.Author.Type,
				Labels: s.Labels, CreatedAt: s.CreatedAt, ClosedAt: s.ClosedAt, URL: s.URL,
			})
		}
		inc := l.Incomplete
		res.Incomplete, res.PageCap = &inc, l.PageCap
	case "changes":
		states := changeStates(o.state)
		states.LargePages = o.ci // the jobs of a repository share one budget of requests
		list := deskkit.KeptChanges
		if o.live {
			list = deskkit.Forge.ListChanges
		}
		cl, lerr := list(f, fr, states)
		if lerr != nil {
			return nil, lerr
		}
		if cl == nil {
			return nil, deskkit.Unverifiable("the forge returned no change list for "+repo, nil)
		}
		res.Changes = make([]ChangeJSON, 0, len(cl.Changes))
		for _, c := range cl.Changes {
			res.Changes = append(res.Changes, ChangeJSON{
				Number: c.Number, State: c.State, HeadSHA: c.HeadSHA, HeadRef: c.HeadRef,
				Title: c.Title, Body: c.Body, MergedAt: c.MergedAt, UpdatedAt: c.UpdatedAt, Author: accountJSON(c.Author),
				BaseRef: c.BaseRef, CrossRepo: c.CrossRepo, HeadRepo: c.HeadRepo, MergeCommitSHA: c.MergeCommitSHA,
			})
		}
		inc := cl.Incomplete
		res.Incomplete, res.PageCap = &inc, cl.PageCap
	case "default-branch":
		b, berr := f.RepoDefaultBranch(fr)
		if berr != nil {
			return nil, berr
		}
		if b == "" {
			// The seam already refuses an empty branch; this is the verb's own floor, so an
			// empty answer can never render as a repo with no default branch.
			return nil, deskkit.Unverifiable("the forge reported no default branch for "+repo, nil)
		}
		res.DefaultBranch = b
	case "self":
		a, serr := deskkit.SelfAccount(f)
		if serr != nil {
			return nil, serr
		}
		res.Self = accountJSON(a)
	case "commit-changes":
		ns, nerr := f.ListCommitChanges(fr, o.shas[0])
		if nerr != nil {
			return nil, nerr
		}
		res.CommitChanges = append(make([]int, 0, len(ns)), ns...)
	default:
		return nil, deskkit.Refused("unknown per-repo kind " + kind)
	}
	return res, nil
}

// changeStates maps the `changes` kind's closed --state vocabulary onto the seam's state set.
// `closed` is closed-UNMERGED (the seam keeps MERGED distinct from CLOSED); `all` is all three.
func changeStates(word string) deskkit.ChangeStates {
	switch word {
	case "open":
		return deskkit.ChangeStates{Open: true}
	case "merged":
		return deskkit.ChangeStates{Merged: true}
	case "closed":
		return deskkit.ChangeStates{Closed: true}
	case "all":
		return deskkit.ChangeStates{Open: true, Merged: true, Closed: true}
	}
	return deskkit.ChangeStates{} // unreachable: checkAddressing refused the word; the seam refuses an empty set
}

// --- the per-item kinds ----------------------------------------------------------------------

// ItemEnvelope is the per-item kinds' contract. It is a SEPARATE shape from Envelope so the
// `issues` kind's pinned output does not move: a per-item read answers under "items", keyed by
// repo AND number, and its "partial" entries carry the number too. Items and Partial are
// disjoint by construction, exactly as Repos and Partial are.
type ItemEnvelope struct {
	Schema  int           `json:"schema"`
	Kind    string        `json:"kind"`
	Items   []ItemResult  `json:"items"`
	Partial []PartialItem `json:"partial"`
	// Identity is the same additive record Envelope carries.
	Identity *IdentityJSON `json:"identity,omitempty"`
	Usage    UsageJSON     `json:"usage"`
}

// ItemResult is one issue or change that WAS read. Exactly one payload is set, by kind; a record
// sets one per kind it holds, or says in Failed why it could not. An
// empty Comments list is a real answer — "nobody has commented" — which is why it is a pointer:
// it renders as [] when read, and is absent only on the other kinds.
type ItemResult struct {
	Repo          string             `json:"repo"`
	Number        int                `json:"number"`
	Trust         *TrustJSON         `json:"trust,omitempty"`
	Comments      *[]CommentJSON     `json:"comments,omitempty"`
	Issue         *IssueDetailJSON   `json:"issue,omitempty"`
	IssueStates   *IssueStatesJSON   `json:"issueStates,omitempty"`
	LabelEvents   *LabelEventsJSON   `json:"labelEvents,omitempty"`
	Change        *ChangeDetailJSON  `json:"change,omitempty"`
	ChangeCommits *ChangeCommitsJSON `json:"changeCommits,omitempty"`
	ChangeFiles   *ChangeFilesJSON   `json:"changeFiles,omitempty"`
	Reviews       *[]ReviewJSON      `json:"reviews,omitempty"`
	Failed        map[string]string  `json:"failed,omitempty"`
}

// PartialItem is one issue or change that was NOT read, and why. It never carries a data field.
type PartialItem struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Reason string `json:"reason"`
}

// TrustJSON is deskkit.TrustPayload rendered for the wire. Times are RFC3339 with sub-second
// precision kept (the blessing rule voids a blessing on a same-instant tie, so rounding here
// could turn a void into a pass); a zero time renders as "".
//
// BodyHistoryKnown is TrustPayload.BodyHistoryKnown as the forge gave it: whether the forge
// reported body-edit history at all. An absent bodyEditedAt cannot otherwise be told apart
// from an unreported one, so a reader that needs "never edited" requires this true
// (desktools-v2/71). It is additive and always rendered.
type TrustJSON struct {
	BodyEditedAt     string      `json:"bodyEditedAt,omitempty"`
	Complete         bool        `json:"complete"`
	BodyHistoryKnown bool        `json:"bodyHistoryKnown"`
	Events           []EventJSON `json:"events"`
}

// EventJSON is one deskkit.ContentEvent. AuthorLogin is the rendered form the trust set expects
// (an App re-suffixed "<slug>[bot]"); an empty login is a deleted account and stays empty.
// AuthorBot is ContentEvent.ForgeBot — the forge's own bot flag, rendered only when true, so
// an envelope for an author the forge does not mark is byte-identical to its earlier shape.
// A reader uses it only to REFUSE a human-name assertion (ASSAY_ASSERTED_HUMANS); an older
// envelope without it carries no flag, and the pinned id is then the control.
type EventJSON struct {
	AuthorLogin string `json:"authorLogin,omitempty"`
	AuthorID    int64  `json:"authorId,omitempty"`
	AuthorBot   bool   `json:"authorBot,omitempty"`
	CreatedAt   string `json:"createdAt"`
	EditedAt    string `json:"editedAt,omitempty"`
}

// CommentJSON is one deskkit.Comment in the fields a thread consumer reads: who, when, and the
// body (the un-block lane checks it for the desk-automation marker). DatabaseID, AuthorType, URL
// and UpdatedAt (forge-neutral brief 33) are the fields the sign-off and ruling resolvers select
// and pin on; each is omitempty, so a comment that carries none of them renders byte-identical to
// the output before they existed. An empty AuthorType or UpdatedAt is could-not-check, never
// "User" or "unedited". Internal is true on a note that GitLab shows to members of the project only.
type CommentJSON struct {
	AuthorLogin string `json:"authorLogin,omitempty"`
	AuthorID    int64  `json:"authorId,omitempty"`
	CreatedAt   string `json:"createdAt"`
	Body        string `json:"body"`
	DatabaseID  int64  `json:"databaseId,omitempty"`
	AuthorType  string `json:"authorType,omitempty"`
	URL         string `json:"url,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
	Internal    bool   `json:"internal,omitempty"`
}

// ReviewJSON is one deskkit.Review (the `reviews` kind), in the fields a review-history consumer
// reads: who, the state word as the seam renders it, the commit the review was submitted against
// and when, and the body as the seam served it (omitempty: a body-less review renders as it did
// before the field). statusgen's GitLab auto-flip reads it to tell a GitLab approval (the
// approvals endpoint carries no body) from a reviewer's verdict note (a note is never empty),
// which ReviewsAtHead also renders APPROVED. An empty CommitID or SubmittedAt is could-not-check,
// never "at the current head" or "just now".
type ReviewJSON struct {
	SubmissionID int64  `json:"submissionId,omitempty"`
	URL          string `json:"url,omitempty"`
	AuthorLogin  string `json:"authorLogin,omitempty"`
	AuthorID     int64  `json:"authorId,omitempty"`
	State        string `json:"state"`
	CommitID     string `json:"commitId,omitempty"`
	SubmittedAt  string `json:"submittedAt,omitempty"`
	Body         string `json:"body,omitempty"`
}

// IssueDetailJSON is one deskkit.Issue read through GetIssueTyped(issue kind). ClosedBy is set
// only while the issue is closed and the forge named the closer; absent is could-not-check.
type IssueDetailJSON struct {
	State    string       `json:"state"`
	Title    string       `json:"title,omitempty"`
	Body     string       `json:"body,omitempty"`
	URL      string       `json:"url,omitempty"`
	Labels   []string     `json:"labels,omitempty"`
	Author   *AccountJSON `json:"author,omitempty"`
	ClosedBy *AccountJSON `json:"closedBy,omitempty"`
}

// IssueStatesJSON is deskkit.IssueStateHistory. Complete=false: a connection still paginated or
// a closing change's merged state was unreadable, so every "merged" below is could-not-check.
type IssueStatesJSON struct {
	Complete       bool                `json:"complete"`
	Events         []StateEventJSON    `json:"events"`
	ClosingChanges []ClosingChangeJSON `json:"closingChanges"`
}

// LabelEventsJSON is deskkit.LabelHistory (the label-removal hold). Complete=false: a page bound was hit,
// so the events below are a prefix of the history, never all of it.
type LabelEventsJSON struct {
	Complete bool             `json:"complete"`
	Events   []LabelEventJSON `json:"events"`
}

// LabelEventJSON is one label application or removal. Label is empty for an event whose label the
// forge no longer names (a deleted label); ActorLogin is empty and ActorID 0 where the forge
// reported no actor. Nothing here is a verdict about who the actor is.
type LabelEventJSON struct {
	Label      string `json:"label"`
	Removed    bool   `json:"removed"`
	CreatedAt  string `json:"createdAt,omitempty"`
	ActorLogin string `json:"actorLogin,omitempty"`
	ActorID    int64  `json:"actorId,omitempty"`
	Via        string `json:"via,omitempty"` // "hand", or "app" when an App acted under the account; absent = not said
}

// StateEventJSON is one close or reopen. Reason and Via are absent where the forge does not say.
type StateEventJSON struct {
	Kind      string       `json:"kind"`
	Actor     *AccountJSON `json:"actor,omitempty"`
	CreatedAt string       `json:"createdAt,omitempty"`
	Reason    string       `json:"reason,omitempty"`
	Via       string       `json:"via,omitempty"`
}

// ClosingChangeJSON is one change the forge records as closing the issue. Repo is the change's
// own owner/name, empty where unresolvable.
type ClosingChangeJSON struct {
	Repo   string       `json:"repo,omitempty"`
	Number int          `json:"number"`
	Merged bool         `json:"merged"`
	Author *AccountJSON `json:"author,omitempty"`
}

// ChangeDetailJSON is one deskkit.PullRequest. MergeCommitSHA is set only for a merged change.
type ChangeDetailJSON struct {
	State          string       `json:"state"`
	Draft          bool         `json:"draft,omitempty"`
	Merged         bool         `json:"merged,omitempty"`
	CreatedAt      string       `json:"createdAt,omitempty"`
	MergedAt       string       `json:"mergedAt,omitempty"`
	MergeCommitSHA string       `json:"mergeCommitSha,omitempty"`
	HeadSHA        string       `json:"headSha,omitempty"`
	HeadRef        string       `json:"headRef,omitempty"`
	BaseRef        string       `json:"baseRef,omitempty"`
	CrossRepo      string       `json:"crossRepo,omitempty"`
	ChangedFiles   int          `json:"changedFiles"`
	Title          string       `json:"title,omitempty"`
	Body           string       `json:"body,omitempty"`
	URL            string       `json:"url,omitempty"`
	Author         *AccountJSON `json:"author,omitempty"`
}

// ChangeCommitsJSON is deskkit.ChangeCommits. Complete=false: a SHA missing from the list is
// could-not-check. Commits names the accounts of the same commits.
type ChangeCommitsJSON struct {
	Complete bool         `json:"complete"`
	SHAs     []string     `json:"shas"`
	Commits  []CommitJSON `json:"commits,omitempty"`
}

// ChangeFilesJSON is ListChangedFiles reconciled against the change's OWN file count, as the
// seam's ListChangedFiles contract asks of its caller: Complete is true only when the listed
// count equals ChangedFiles, so a list cut short by a page ceiling never reads as the whole.
type ChangeFilesJSON struct {
	Complete     bool       `json:"complete"`
	ChangedFiles int        `json:"changedFiles"`
	Files        []FileJSON `json:"files"`
}

// FileJSON is one deskkit.ChangedFile. PatchAbsent is always rendered: true means the forge
// served no patch (binary, oversized, collapsed), never an empty one.
type FileJSON struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previousFilename,omitempty"`
	Status           string `json:"status,omitempty"`
	Patch            string `json:"patch,omitempty"`
	PatchAbsent      bool   `json:"patchAbsent"`
}

func runPerItem(kind string, o readOpts, stdout, stderr io.Writer) int {
	defer func() {
		switch n, alone := deskkit.LabelsAlone(); {
		case n == 1:
			_, _ = fmt.Fprintln(stderr, "deskread: "+alone+". The record leaves it out: ask label-events.")
		case n > 1:
			_, _ = fmt.Fprintln(stderr, "deskread: "+alone+". The records leave them out: ask label-events.")
		}
	}()
	env := readItems(kind, o)
	env.Identity, env.Usage = identityFor(o), usage()
	writeIdentityLine(stderr, env.Identity)
	enc, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "deskread: could-not-check: rendering the envelope failed: %v\n", err)
		return deskkit.ExitUnverifiable
	}
	fmt.Fprintln(stdout, string(enc))
	if len(env.Items) == 0 {
		fmt.Fprintf(stderr, "deskread: could-not-check: no item in the set of %d could be read\n", len(o.items))
		return deskkit.ExitUnverifiable
	}
	return deskkit.ExitOK
}

// readItems performs one per-item kind across the set concurrently, bounded by maxParallel, and
// re-sorts into the caller's order — the same determinism readSet keeps.
func readItems(kind string, o readOpts) ItemEnvelope {
	type slot struct {
		res  *ItemResult
		part *PartialItem
	}
	slots := make([]slot, len(o.items))
	put := func(i int, res *ItemResult, err error) {
		if err != nil {
			slots[i].part = &PartialItem{Repo: o.items[i].Repo, Number: o.items[i].Number, Reason: reasonOf(err)}
			return
		}
		slots[i].res = res
	}
	kept := keptHistories(kind, o)
	// Once the forge says to wait, no other read of that repository is sent.
	var mu sync.Mutex
	waits := map[string]error{}
	told := func(repo string, err error) {
		if deskkit.ForgeSaysWait(err) {
			mu.Lock()
			defer mu.Unlock()
			waits[repo] = err
		}
	}
	sem := make(chan struct{}, o.maxParallel)
	var wg sync.WaitGroup
	for _, batch := range itemBatches(kind, o) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			mu.Lock()
			wait := waits[o.items[batch[0]].Repo]
			mu.Unlock()
			if wait != nil {
				for _, i := range batch {
					put(i, nil, deskkit.Unverifiable(fmt.Sprintf("could-not-check: %s of %s#%d: %s", kind, o.items[i].Repo, o.items[i].Number, deskkit.ForgeLimitSpentText), wait))
				}
				return
			}
			shared, ok := sharedKinds[itemRoute{kind, o.target}]
			if !ok {
				i := batch[0]
				res, err := readItem(kind, o.items[i], o, kept[o.items[i].Repo])
				told(o.items[i].Repo, err)
				put(i, res, err)
				return
			}
			nums := make([]int, len(batch))
			for k, i := range batch {
				nums[k] = o.items[i].Number
			}
			f, fr, err := forgeForRun(o.items[batch[0]].Repo, o)
			if err != nil {
				for _, i := range batch {
					put(i, nil, err)
				}
				return
			}
			read := deskkit.ReadItems(f, fr, shared, nums)
			for _, i := range batch {
				one := read[o.items[i].Number]
				told(o.items[i].Repo, one.Limit())
				res, err := renderItem(kind, o.items[i], one)
				put(i, res, err)
			}
		}()
	}
	wg.Wait()
	for _, k := range kept {
		k.Save()
	}

	env := ItemEnvelope{Schema: envelopeSchema, Kind: kind, Items: []ItemResult{}, Partial: []PartialItem{}}
	for _, s := range slots {
		switch {
		case s.res != nil:
			env.Items = append(env.Items, *s.res)
		case s.part != nil:
			env.Partial = append(env.Partial, *s.part)
		}
	}
	return env
}

// keptHistories asks, by repository, which of the label histories are still as they were read before.
// Every other one is read by itself.
func keptHistories(kind string, o readOpts) map[string]*deskkit.KeptLabels {
	if kind != "label-events" || o.live {
		return nil
	}
	numbers := map[string][]int{}
	for _, it := range o.items {
		numbers[it.Repo] = append(numbers[it.Repo], it.Number)
	}
	out := map[string]*deskkit.KeptLabels{}
	for _, repo := range slices.Sorted(maps.Keys(numbers)) {
		if f, fr, err := forgeForRun(repo, o); err == nil { // else each item says why
			out[repo] = deskkit.KeptLabelHistories(f, fr, numbers[repo])
		}
	}
	return out
}

type itemRoute struct {
	kind   string
	target deskkit.TargetKind
}

// sharedKinds are the per-item kinds that many items can share one request for. label-events is
// left out: a shared query doesn't say whether an app acted for the account, and the rule on removed
// labels asks that.
var sharedKinds = map[itemRoute]deskkit.ItemKind{
	{"issue", deskkit.TargetIssue}:         deskkit.ItemIssue,
	{"comments", deskkit.TargetIssue}:      deskkit.ItemIssueComments,
	{"comments", deskkit.TargetChange}:     deskkit.ItemChangeComments,
	{"trust", deskkit.TargetIssue}:         deskkit.ItemIssueTrust,
	{"change-trust", deskkit.TargetChange}: deskkit.ItemChangeTrust,
	{"issue-states", deskkit.TargetIssue}:  deskkit.ItemIssueStates,
	{"change", deskkit.TargetChange}:       deskkit.ItemChange,
	{"reviews", deskkit.TargetChange}:      deskkit.ItemReviews,

	{"change-commits", deskkit.TargetChange}: deskkit.ItemChangeCommits,
	{"issue-record", deskkit.TargetIssue}:    deskkit.ItemIssueRecord,
	{"change-record", deskkit.TargetChange}:  deskkit.ItemChangeRecord,
}

// partKinds names the kind that answers each part of a record.
var partKinds = map[deskkit.ItemKind]string{
	deskkit.ItemIssue: "issue", deskkit.ItemIssueComments: "comments", deskkit.ItemIssueStates: "issue-states",
	deskkit.ItemIssueEdit: "trust", deskkit.ItemLabelMarks: "label-events",
	deskkit.ItemChange: "change", deskkit.ItemChangeComments: "comments", deskkit.ItemReviews: "reviews", deskkit.ItemChangeEdit: "change-trust",
}

// itemBatches groups the items, by their place in the list, into the reads to make. A group names
// one repository, spelled in one way.
func itemBatches(kind string, o readOpts) (out [][]int) {
	size := 1
	if shared, ok := sharedKinds[itemRoute{kind, o.target}]; ok {
		size = deskkit.BatchSize(shared)
	}
	open := map[string]int{}
	for i, it := range o.items {
		at, ok := open[it.Repo]
		if !ok || len(out[at]) == size {
			at = len(out)
			open[it.Repo], out = at, append(out, nil)
		}
		out[at] = append(out[at], i)
	}
	return out
}

// readItem is ONE enumerated operation per kind (change-files: the file list plus the change's
// own count it is reconciled against). No client-side filtering: a read failure is an error (→
// partial), never an empty answer — and never a retry under another target.
func readItem(kind string, tgt issueTarget, o readOpts, kept *deskkit.KeptLabels) (*ItemResult, error) {
	f, fr, err := forgeForRun(tgt.Repo, o)
	if err != nil {
		return nil, err
	}
	res := &ItemResult{Repo: tgt.Repo, Number: tgt.Number}
	switch kind {
	case "label-events":
		if kept != nil {
			if err := kept.Limit(); err != nil {
				return nil, err
			}
			if lh := kept.Of(tgt.Number); lh != nil {
				res.LabelEvents = labelEventsJSON(lh)
				return res, nil
			}
		}
		lh, lerr := f.IssueLabelHistory(fr, tgt.Number)
		if lerr != nil {
			return nil, lerr
		}
		if kept != nil {
			kept.Keep(tgt.Number, lh)
		}
		if lh == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge returned no label history for %s#%d", tgt.Repo, tgt.Number), nil)
		}
		res.LabelEvents = labelEventsJSON(lh)
	case "change-files":
		pr, perr := f.GetPullRequest(fr, tgt.Number)
		if perr != nil {
			return nil, perr
		}
		if pr == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge returned no change for %s#%d", tgt.Repo, tgt.Number), nil)
		}
		files, ferr := f.ListChangedFiles(fr, tgt.Number)
		if ferr != nil {
			return nil, ferr
		}
		fj := &ChangeFilesJSON{
			Complete:     len(files) == pr.ChangedFiles,
			ChangedFiles: pr.ChangedFiles,
			Files:        make([]FileJSON, 0, len(files)),
		}
		for _, cf := range files {
			fj.Files = append(fj.Files, FileJSON{
				Filename: cf.Filename, PreviousFilename: cf.PreviousFilename, Status: cf.Status,
				Patch: cf.Patch, PatchAbsent: cf.PatchAbsent,
			})
		}
		res.ChangeFiles = fj
	default:
		return nil, deskkit.Refused("unknown per-item kind " + kind)
	}
	return res, nil
}

func labelEventsJSON(lh *deskkit.LabelHistory) *LabelEventsJSON {
	lj := &LabelEventsJSON{Complete: lh.Complete, Events: []LabelEventJSON{}}
	for _, e := range lh.Events {
		lj.Events = append(lj.Events, LabelEventJSON{
			Label: e.Name, Removed: e.Removed, CreatedAt: e.CreatedAt,
			ActorLogin: e.AppliedBy, ActorID: e.AppliedByID, Via: e.Via,
		})
	}
	return lj
}

// renderRecord writes a record: the payload of every part that was read, and why the others were not.
func renderRecord(kind deskkit.ItemKind, tgt issueTarget, read deskkit.ItemRead) (*ItemResult, error) {
	var first error
	some := false
	res := &ItemResult{Repo: tgt.Repo, Number: tgt.Number, Failed: map[string]string{}}
	for _, part := range kind.Parts() {
		name := partKinds[part]
		read.Err = read.Failed[part]
		if part == deskkit.ItemLabelMarks {
			if read.Err != nil {
				res.Failed[name] = reasonOf(read.Err)
			} else if read.Labels != nil {
				res.LabelEvents = labelEventsJSON(read.Labels)
			}
			continue
		}
		one, err := (*ItemResult)(nil), read.Err
		if err == nil {
			one, err = renderItem(name, tgt, read)
		}
		if err != nil {
			res.Failed[name], first = reasonOf(err), cmp.Or(first, err)
			continue
		}
		some = true
		res.Trust, res.Comments, res.Issue = cmp.Or(res.Trust, one.Trust), cmp.Or(res.Comments, one.Comments), cmp.Or(res.Issue, one.Issue)
		res.IssueStates, res.Change, res.Reviews = cmp.Or(res.IssueStates, one.IssueStates), cmp.Or(res.Change, one.Change), cmp.Or(res.Reviews, one.Reviews)
	}
	if !some {
		return nil, first
	}
	return res, nil
}

// reasonOf is why a read failed, and says it first when the forge's limit is used up.
func reasonOf(err error) string {
	why := err.Error()
	if deskkit.ForgeLimitSpent(err) && !strings.Contains(why, deskkit.ForgeLimitSpentText) {
		why = deskkit.ForgeLimitSpentText + ": " + why
	}
	return why
}

// renderItem writes one answer of a shared kind.
func renderItem(kind string, tgt issueTarget, read deskkit.ItemRead) (*ItemResult, error) {
	if read.Err != nil {
		return nil, read.Err
	}
	switch kind {
	case "issue-record":
		return renderRecord(deskkit.ItemIssueRecord, tgt, read)
	case "change-record":
		return renderRecord(deskkit.ItemChangeRecord, tgt, read)
	}
	res := &ItemResult{Repo: tgt.Repo, Number: tgt.Number}
	switch kind {
	case "change-commits":
		cc := read.Commits
		if cc == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge returned no commit list for %s#%d", tgt.Repo, tgt.Number), nil)
		}
		shas := cc.SHAs
		if shas == nil {
			shas = []string{}
		}
		res.ChangeCommits = &ChangeCommitsJSON{Complete: cc.Complete, SHAs: shas}
		for _, c := range cc.Commits {
			res.ChangeCommits.Commits = append(res.ChangeCommits.Commits, commitJSON(c))
		}
	case "trust", "change-trust":
		tp := read.Trust
		if tp == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge returned no trust payload for %s#%d", tgt.Repo, tgt.Number), nil)
		}
		tj := &TrustJSON{BodyEditedAt: wireTime(tp.BodyEdited), Complete: tp.Complete, BodyHistoryKnown: tp.BodyHistoryKnown, Events: []EventJSON{}}
		for _, e := range tp.Events {
			tj.Events = append(tj.Events, EventJSON{
				AuthorLogin: e.Author, AuthorID: e.AuthorID, AuthorBot: e.ForgeBot,
				CreatedAt: wireTime(e.CreatedAt), EditedAt: wireTime(e.EditedAt),
			})
		}
		res.Trust = tj
	case "comments":
		out := make([]CommentJSON, 0, len(read.Comments))
		for _, c := range read.Comments {
			out = append(out, CommentJSON{
				AuthorLogin: c.Author.Login, AuthorID: c.Author.ID,
				CreatedAt: c.CreatedAt, Body: c.Body,
				DatabaseID: c.DatabaseID, AuthorType: c.Author.Type, URL: c.URL, UpdatedAt: c.UpdatedAt, Internal: c.Internal,
			})
		}
		res.Comments = &out
	case "issue":
		iss := read.Issue
		if iss == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge returned no issue for %s#%d", tgt.Repo, tgt.Number), nil)
		}
		if iss.IsPullRequest {
			// A change answered under the issue kind is a kind mismatch, never an item.
			return nil, deskkit.Unverifiable(fmt.Sprintf("could-not-check: %s#%d is a change, not an issue", tgt.Repo, tgt.Number), nil)
		}
		res.Issue = &IssueDetailJSON{
			State: iss.State, Title: iss.Title, Body: iss.Body, URL: iss.URL, Labels: iss.Labels,
			Author: accountJSON(iss.Author), ClosedBy: accountJSON(iss.ClosedBy),
		}
	case "issue-states":
		h := read.States
		if h == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge returned no state history for %s#%d", tgt.Repo, tgt.Number), nil)
		}
		sj := &IssueStatesJSON{Complete: h.Complete, Events: []StateEventJSON{}, ClosingChanges: []ClosingChangeJSON{}}
		for _, e := range h.Events {
			sj.Events = append(sj.Events, StateEventJSON{Kind: e.Kind, Actor: accountJSON(e.Actor), CreatedAt: e.CreatedAt, Reason: e.Reason, Via: e.Via})
		}
		for _, c := range h.ClosingChanges {
			sj.ClosingChanges = append(sj.ClosingChanges, ClosingChangeJSON{
				Repo: c.Repo, Number: c.Number, Merged: c.Merged, Author: accountJSON(c.Author),
			})
		}
		res.IssueStates = sj
	case "change":
		pr := read.Change
		if pr == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge returned no change for %s#%d", tgt.Repo, tgt.Number), nil)
		}
		res.Change = &ChangeDetailJSON{
			State: pr.State, Draft: pr.Draft, Merged: pr.Merged, CreatedAt: pr.CreatedAt, MergedAt: pr.MergedAt,
			MergeCommitSHA: pr.MergeCommitSHA, HeadSHA: pr.HeadSHA, HeadRef: pr.HeadRef,
			BaseRef: pr.BaseRef, CrossRepo: pr.CrossRepo, ChangedFiles: pr.ChangedFiles,
			Title: pr.Title, Body: pr.Body, URL: pr.URL, Author: accountJSON(pr.Author),
		}
	case "reviews":
		// The read pages to exhaustion or errors, so a nil slice is "no reviews", a real
		// answer, and renders as [] below.
		out := make([]ReviewJSON, 0, len(read.Reviews))
		for _, r := range read.Reviews {
			out = append(out, ReviewJSON{
				AuthorLogin: r.Author.Login, AuthorID: r.Author.ID, State: r.State,
				CommitID: r.CommitID, SubmittedAt: r.SubmittedAt, Body: r.Body, SubmissionID: r.SubmissionID(), URL: r.URL,
			})
		}
		res.Reviews = &out
	default:
		return nil, deskkit.Refused("unknown per-item kind " + kind)
	}
	return res, nil
}

func wireTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
