package main

// board.go — the data model, GET-only gh fetchers, ACTION classifier, and the six
// read subcommands (prs / actions / reviews / queue / diff / files). Every gh call
// here is a READ (`pr list`, `pr diff`, `gh api` GET, and the trust
// gate's `gh api graphql` QUERY — the one sanctioned -f/-F use; it carries no
// mutation, proven by the shim test). No mutating verb and no `-X POST/PATCH/PUT/
// DELETE` REST flag is ever emitted. The PATH-shim test (deskboard_test.go) proves
// this end to end by enumerating every recorded invocation.
//
// Trust gate (deskkit/trust.go): PRs/issues authored outside the compiled-in trusted
// set (the configured humans and desk Apps) with no CURRENT blessing are
// QUARANTINED — listed under EXTERNAL / UNBLESSED (inert-quoted), counted, never
// given an ACTION. A comment/review from the blessing authority admits an item; content added or edited
// after his latest comment voids the blessing (bless-then-edit).

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewflow"
)

// The desk posts reviews under this GitHub App login. Only its
// APPROVED / CHANGES_REQUESTED reviews carry flip authority — unforgeable because the
// App is a distinct actor and GitHub blocks self-approval. Ported verbatim from v1.
// isReviewerBot reports whether login is the CONFIGURED reviewer App — whose APPROVED
// review at head is the desk's flip signal. The slug is adopter configuration, not a
// compiled-in constant: the `reviewer=<slug>:<id>` entry of
// ASSAY_TRUSTED_BOT_SLUGS binds it.
//
// This is a MATCHER, not a login accessor, and that is the fix for a review-blocker
// bug. The previous shape returned the bare login and every site compared
// `r.User.Login == reviewerBot()`. An unbound role rendered as "", and the comment here
// claimed "" matches no login — but GitHub renders a DELETED review author as
// `"user": null`, which decodes to `Login: ""`. So "" was a value that matched, and a
// review nobody wrote counted toward the flip. Both conditions below are load-bearing:
// ok rejects the unbound role, and the empty-login guard rejects the author-less actor
// even in the (impossible-by-construction, but not by inspection) case that a binding
// ever rendered empty.
func isReviewerBot(login string) bool {
	want, ok := deskkit.RoleAppLogin("reviewer")
	if !ok || login == "" {
		return false
	}
	return login == want
}

// reviewerBotDisplay is for MESSAGE TEXT only — never a comparison.
func reviewerBotDisplay() string { return deskkit.RoleAppLoginOrEmpty("reviewer") }

// securityFailMarker is the retraction twin of reviewflow.SecurityPassMarker, the literal
// line an App security-review verdict must carry for a risk-classed PR to be flip-eligible
// (#216; a line-exact match). Without parsing it the board could not see a pass being
// withdrawn at the same head (#216).
const securityFailMarker = "Security-Review: fail"

// verifyGateLabel selects the awaiting-verification issues for the queue view. It is
// an alias, not a second literal: deskkit owns the label now, because the deskpost
// trust gate's verify-gate card carve-out is scoped by it (#868), and a card the queue
// lists under one spelling while the carve-out reads another is a silent divergence
// between what the desk can see and what it may annotate.
const verifyGateLabel = deskkit.VerifyGateLabel

// ---------------------------------------------------------------------------
// data model (mirrors the gh JSON shapes)
// ---------------------------------------------------------------------------

// check is ONE entry of the GraphQL statusCheckRollup. The rollup is a UNION: CheckRun
// nodes carry status+conclusion, StatusContext nodes (legacy commit statuses — the
// shape every non-Actions CI still posts) carry `state` and NO status. Decoding only
// the CheckRun half meant every StatusContext fell through `status != "COMPLETED"` and
// counted as PENDING FOREVER, so a repo on commit statuses could never leave WAIT-CI
// while deskpost's REST reducer called the same head green.
type check struct {
	Status     string `json:"status"`     // CheckRun: QUEUED / IN_PROGRESS / COMPLETED
	Conclusion string `json:"conclusion"` // CheckRun: SUCCESS / FAILURE / CANCELLED / SKIPPED / NEUTRAL / ...
	Name       string `json:"name"`       // CheckRun
	State      string `json:"state"`      // StatusContext: SUCCESS / PENDING / FAILURE / ERROR / EXPECTED
	// ^ the five values of GitHub's StatusState enum. statusStateBuckets (inventory_test.go)
	// declares what each MEANS to ciState and fails if this list and that table diverge —
	// the enumeration itself was a subset once (#400 T1: EXPECTED counted as a pass).
	Context  string `json:"context"`    // StatusContext name
	TypeName string `json:"__typename"` // CheckRun | StatusContext (when gh emits it)
	// Recency stamps for the latest-run-per-name reduction (#282/#289): a CheckRun carries
	// StartedAt/CompletedAt, a StatusContext carries CreatedAt. The forge already serves
	// them inside statusCheckRollup, so decoding them costs no extra read.
	StartedAt   string `json:"startedAt"`
	CompletedAt string `json:"completedAt"`
	CreatedAt   string `json:"createdAt"`
}

// groupKey and recencyKey are check's adapters into deskkit.LatestRunPerName: the identity
// a run is reduced BY (its check name, or a status context's context), and the recency
// stamp the newest-wins comparison reads (CompletedAt → StartedAt → CreatedAt).
func (c check) groupKey() string {
	if c.Name != "" {
		return c.Name
	}
	return c.Context
}

func (c check) recencyKey() string {
	switch {
	case c.CompletedAt != "":
		return c.CompletedAt
	case c.StartedAt != "":
		return c.StartedAt
	default:
		return c.CreatedAt
	}
}

type prBase struct {
	monitorFeedback deskkit.MonitorFeedback
	Number          int    `json:"number"`
	Title           string `json:"title"`
	Body            string `json:"body"`
	// State is gh's OPEN / CLOSED / MERGED. The enumeration below already filters to
	// --state open, so this is belt-and-braces — but #247 is exactly the class of bug
	// where merged-vs-closed stops being load-bearing by accident, and a verb that
	// compares a PR head against a branch must be able to say WHICH state it read
	// rather than assume "it came from the open list, so it is open".
	State   string `json:"state"`
	IsDraft bool   `json:"isDraft"`
	Author  struct {
		Login string `json:"login"` // gh CLI renders App authors as "app/<slug>"
	} `json:"author"`
	CreatedAt string `json:"createdAt"`
	// LastEditedAt is when the PR's TITLE or BODY was last edited — null (→ "") until the
	// first edit, and it moves ONLY on a title/body edit, never on a comment, a label
	// change, or a CI update. That precision is what lets a body-edit resolution be
	// detected without re-flagging on every unrelated `updatedAt` bump (see
	// detectNonCommitResolution).
	LastEditedAt string `json:"lastEditedAt"`
	// UpdatedAt is the forge's last-activity time for the PR, from the same list read. It
	// keys the per-PR skip (prfacts.go) together with the head sha; "" (a backend that does
	// not report it) disables the skip for this PR.
	UpdatedAt string `json:"updatedAt,omitempty"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
	HeadRefOid string `json:"headRefOid"`
	// HeadCommittedDate is the head commit's committer date (RFC3339), read on the SAME
	// commit node as the rollup and bound to headRefOid (deskkit.OpenChange.HeadCommittedAt).
	// "" when the backend does not carry it — classifyPRFrom then reads the commit itself.
	// It is what lets the review reduction refuse an approval the forge RE-ANCHORED onto
	// this head from an older one (#3093).
	HeadCommittedDate string  `json:"headCommittedDate,omitempty"`
	HeadRefName       string  `json:"headRefName"`
	BaseRefName       string  `json:"baseRefName"` // branch filters in the zero-CI probe (#1652) match against this
	MergeStateStatus  string  `json:"mergeStateStatus"`
	Mergeable         string  `json:"mergeable,omitempty"`
	StatusCheckRollup []check `json:"statusCheckRollup"`
	// queueFiles is the changed-file set at HeadRefOid that this sweep's snapshot carried whole;
	// nil when it did not, and the set is then read per PR (fetchChangedFiles).
	queueFiles map[string]bool
}

// labelNames flattens a PR's labels for the human-gate declaration read (#241).
func (p prBase) labelNames() []string {
	out := make([]string, 0, len(p.Labels))
	for _, l := range p.Labels {
		out = append(out, l.Name)
	}
	return out
}

type review struct {
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	Body        string `json:"body"`
	State       string `json:"state"` // COMMENTED / APPROVED / CHANGES_REQUESTED / ...
	CommitID    string `json:"commit_id"`
	SubmittedAt string `json:"submitted_at"`
}

// ---------------------------------------------------------------------------
// GET-only fetchers — every one wraps a gh/parse failure as Unverifiable (exit 6)
// naming the repo, so a single repo failing FAILS the whole run. No fetcher
// ever returns a silent empty result on error.
// ---------------------------------------------------------------------------

// fetchOpenPRs returns a repo's open PRs and whether that population is TRUNCATED — the read
// stopped at the cap while the forge reports more (a backend that cannot tell reports a read
// that came back exactly at the cap).
//
// #400 T2: truncation used to be a stderr WARNING and nothing else. Every count the board
// prints rides on this population (mergeNowCount, unreviewedCount, the row set itself), and
// the machine consumer reads the JSON, where a truncated population was INDISTINGUISHABLE
// from a complete one — a confident number over an unknown remainder, the same absence-as-
// verdict shape this cluster is about. The flag is returned so callers can state it in-band
// (Header.PRPopulation); the stderr banner stays for the human on the table path.
//
// The read is the TYPED deskkit.ForgeFor.ListOpenChanges op — which resolves on any configured
// forge (could-not-check where a backend cannot serve the CI-rollup shape) — rather than a
// hand-authored `gh api graphql`. The op requests the rollup CONTEXTS without gh's built-in
// `checkSuite { workflowRun … }` sub-selection, so the read does not depend on `actions:read`
// (see the GitHub backend's ghOpenChangesQuery for that rationale).
func fetchOpenPRs(repo string) (prs []prBase, truncated bool, err error) {
	return readOpenPRs(repo, deskkit.Forge.ListOpenChanges)
}

// fetchOpenPRHeads is fetchOpenPRs for a caller that needs which PRs are open and at which head,
// and nothing the forge works out per PR: checks, merge state, body and labels are not read.
func fetchOpenPRHeads(repo string) (prs []prBase, truncated bool, err error) {
	return readOpenPRs(repo, deskkit.OpenChangeRows)
}

func readOpenPRs(repo string, read func(deskkit.Forge, deskkit.ForgeRepo) (*deskkit.OpenChanges, error)) (prs []prBase, truncated bool, err error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, false, ferr
	}
	oc, oerr := read(f, fr)
	if oerr != nil {
		return nil, false, deskkit.Unverifiable("cannot read open PRs for "+repo, oerr)
	}
	prs = make([]prBase, 0, len(oc.Changes))
	for _, c := range oc.Changes {
		prs = append(prs, prBaseFromChange(c))
	}
	return prs, warnTruncated(repo, len(prs), oc.TruncatedAtCap), nil
}

// warnTruncated says on stderr that a repo has more open PRs than one read takes, and returns
// whether it does. No setting raises deskkit.OpenChangesCeiling, so the text names none (#6041).
func warnTruncated(repo string, n int, truncated bool) bool {
	if truncated {
		fmt.Fprintf(os.Stderr, "deskboard: WARNING %s has more open PRs than the %d that one read takes — "+
			"its part of the board is TRUNCATED (medici-finance/assay#6041)\n", repo, n)
	}
	return truncated
}

// prBaseFromChange maps one typed open change onto the board's prBase — the ONE mapping both
// open-PR reads (fetchOpenPRs and fetchReviewQueue) share, so the two cannot classify a
// change from different fields.
func prBaseFromChange(c deskkit.OpenChange) prBase {
	pb := prBase{
		Number:            c.Number,
		Title:             c.Title,
		Body:              c.Body,
		State:             c.State,
		IsDraft:           c.Draft,
		CreatedAt:         c.CreatedAt,
		LastEditedAt:      c.LastEditedAt,
		UpdatedAt:         c.UpdatedAt,
		HeadRefOid:        c.HeadSHA,
		HeadCommittedDate: c.HeadCommittedAt,
		HeadRefName:       c.HeadRef,
		BaseRefName:       c.BaseRef,
		MergeStateStatus:  c.MergeStateStatus,
		Mergeable:         c.Mergeable,
	}
	pb.Author.Login = c.Author.Login
	for _, l := range c.Labels {
		pb.Labels = append(pb.Labels, struct {
			Name string `json:"name"`
		}{Name: l})
	}
	for _, r := range c.Rollup {
		pb.StatusCheckRollup = append(pb.StatusCheckRollup, check{
			Status:      r.Status,
			Conclusion:  r.Conclusion,
			Name:        r.Name,
			State:       r.State,
			Context:     r.Context,
			TypeName:    r.Typename,
			StartedAt:   r.StartedAt,
			CompletedAt: r.CompletedAt,
			CreatedAt:   r.CreatedAt,
		})
	}
	return pb
}

// fetchReviewQueue is the actions sweep's open-PR read: the typed ReviewQueueSnapshot
// access-pattern op, which returns every open change AND its reviews in one backend
// round-trip (desktools-v2 brief 09) instead of fetchOpenPRs followed by one fetchReviews
// per change. The changes map through the same prBaseFromChange as fetchOpenPRs; reviews
// maps each change the snapshot carried IN FULL to its reviews, in the same rendering
// fetchReviews produces. A change absent from reviews (ReviewsComplete=false — more reviews
// than the snapshot bounds, or a backend that does not carry them) is read per-item by
// classifyPR exactly as before; absence NEVER means "no reviews".
//
// A failure fails the whole run, named for the repo, exactly as fetchOpenPRs does — the
// error text is the same so the out-of-installation scoping check still recognizes it.
func fetchReviewQueue(repo string, monitor ...bool) (prs []prBase, reviews map[int][]review, truncated bool, visibility string, err error) {
	q, err := readReviewQueue(repo)
	if err != nil {
		return nil, nil, false, "", err
	}
	prs, reviews, truncated = boardQueue(repo, q, monitor...)
	return prs, reviews, truncated, q.Visibility, nil
}

func readReviewQueue(repo string) (*deskkit.ReviewQueue, error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, ferr
	}
	q, qerr := f.ReviewQueueSnapshot(fr)
	if qerr != nil {
		return nil, deskkit.Unverifiable("cannot read open PRs for "+repo, qerr)
	}
	return q, nil
}

// boardQueue maps a snapshot onto the board's PR and review rows.
func boardQueue(repo string, q *deskkit.ReviewQueue, monitor ...bool) (prs []prBase, reviews map[int][]review, truncated bool) {
	prs = make([]prBase, 0, len(q.Changes))
	reviews = make(map[int][]review, len(q.Changes))
	withFeedback := len(monitor) > 0 && monitor[0]
	var reviewer string
	if withFeedback {
		reviewer, _ = deskkit.RoleAppLogin("reviewer")
	}
	for _, c := range q.Changes {
		p := prBaseFromChange(c.OpenChange)
		if c.FilesComplete {
			p.queueFiles, _ = changedFileSet(c.Files)
		}
		if withFeedback {
			p.monitorFeedback = c.MonitorFeedback(reviewer)
		}
		prs = append(prs, p)
		if c.ReviewsComplete {
			reviews[c.Number] = reviewsFromForge(c.Reviews)
		}
	}
	return prs, reviews, warnTruncated(repo, len(prs), q.TruncatedAtCap)
}

// outOfInstallationMarkers are the phrases GitHub uses when the authenticated identity
// cannot see a repository AT ALL — the repo is outside this App installation's account, or
// outside its selected-repositories list.
//
// WHY THIS IS NOT A DEAD BOARD. A watched repo the desk App was never installed on is a
// SCOPING fact about the installation, not an unverifiable board: it errors identically on
// every run, forever, so failing the whole sweep closed on it means the board can never be
// read at all — the fail-closed rule ends up costing the very coverage it protects. The
// honest reading is per-repo could-not-check: that repo's rows are unknown, every OTHER
// repo's rows are known, and the report says which is which.
//
// It stays DELIBERATELY narrow. Only this one phrase demotes; a 401, a rate limit, a
// timeout, a parse failure and every other error still fail the whole run closed, because
// each of those can be transient and could hide rows in a repo the desk CAN see.
var outOfInstallationMarkers = []string{
	"could not resolve to a repository",
	"could not resolve to a repositoryowner",
}

// outOfInstallation reports whether err is GitHub refusing to resolve the repository for
// the authenticated identity.
func outOfInstallation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, m := range outOfInstallationMarkers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

// unreadableRepo is one watched repo whose PR list COULD NOT BE READ, with the reason.
type unreadableRepo struct {
	Repo   string `json:"repo"`
	Reason string `json:"reason"`
}

// repoCoverage is the in-band statement of WHICH watched repos this verb actually managed
// to read. Absent (omitempty) = every watched repo was read; it never means "not checked".
//
// It is the companion of prPopulation on the other axis: prPopulation says whether a
// repo's PR list was read COMPLETE, this says whether it was read AT ALL.
type repoCoverage struct {
	Read       int              `json:"read"`
	Unreadable []unreadableRepo `json:"unreadable,omitempty"`
}

// renderCoverageLine prints the could-not-check repos on the table path. Silent when every
// watched repo was read — a healthy board pays nothing for this line.
func renderCoverageLine(w io.Writer, c *repoCoverage) {
	if c == nil || len(c.Unreadable) == 0 {
		return
	}
	names := make([]string, 0, len(c.Unreadable))
	for _, u := range c.Unreadable {
		names = append(names, shortRepo(u.Repo)+" ("+u.Reason+")")
	}
	fmt.Fprintf(w, "COULD NOT CHECK %d of %d watched repo(s): %s — their rows are UNKNOWN, not absent; "+
		"install the desk App on them or drop them from the watched set\n",
		len(c.Unreadable), c.Read+len(c.Unreadable), strings.Join(names, ", "))
}

// prPopulation is the in-band statement of whether the open-PR set a verb rests on was
// read COMPLETE (#400 T2). Three states, per this cluster's own rule:
//
//   - the field is ABSENT — this verb read no PR list at all (queue, nextup, scope, health);
//     never "the population was complete";
//   - complete=true — every PR list was read to its end;
//   - complete=false + truncatedRepos — those repos have more than `cap` open PRs, so the board
//     is missing rows, and every count derived from them is a floor, not a total.
type prPopulation struct {
	Complete       bool     `json:"complete"`
	Cap            int      `json:"cap"`
	TruncatedRepos []string `json:"truncatedRepos,omitempty"`
}

// newPRPopulation builds the statement from the repos observed at the cap. A nil/empty
// list is a MEASURED complete read — the caller only calls this when it actually read at
// least one PR list.
func newPRPopulation(truncatedRepos []string) *prPopulation {
	return &prPopulation{
		Complete:       len(truncatedRepos) == 0,
		Cap:            deskkit.OpenChangesCeiling,
		TruncatedRepos: truncatedRepos,
	}
}

// renderPopulationLine prints the truncation warning on the table path. Silent when the
// population was complete (the noise budget: a healthy board pays nothing), and silent on a
// nil population — that verb read no PR list, so it has nothing to say on this axis.
func renderPopulationLine(w io.Writer, p *prPopulation) {
	if p == nil || p.Complete {
		return
	}
	_, _ = fmt.Fprintf(w, "POPULATION TRUNCATED: %s has more open PRs than the %d that one read takes — rows and every "+
		"count below are a FLOOR, not a total (medici-finance/assay#6041)\n",
		strings.Join(p.TruncatedRepos, ", "), p.Cap)
}

// apiPageSize is the maximum GitHub REST page size. The API defaults to THIRTY when
// per_page is omitted, so an unpaginated fetch silently truncates — and truncation here
// is not cosmetic: dropping the newest reviews loses the verdict that governs.
const apiPageSize = 100

// fetchReviews returns ALL reviews for a PR. It pages explicitly: a PR with more than
// 30 reviews used to have its older verdicts silently dropped, and after the #216
// order-sensitive reduction a dropped page can change the answer.
func fetchReviews(repo string, num int) ([]review, error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, ferr
	}
	rs, err := f.ReviewsAtHead(fr, num)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot read reviews for %s#%d", repo, num), err)
	}
	return reviewsFromForge(rs), nil
}

// reviewsFromForge maps typed forge reviews onto the board's review rows — shared by the
// per-item read (fetchReviews) and the snapshot read (fetchReviewQueue). Never nil, so a
// complete-but-empty review set is distinguishable from an absent one.
func reviewsFromForge(rs []deskkit.Review) []review {
	all := make([]review, 0, len(rs))
	for _, r := range rs {
		var rv review
		rv.User.Login = r.Author.Login
		rv.Body = r.Body
		rv.State = r.State
		rv.CommitID = r.CommitID
		rv.SubmittedAt = r.SubmittedAt
		all = append(all, rv)
	}
	return all
}

// maxFilePages bounds the changed-files walk (100/page). Exceeding it leaves the entry
// count below the PR's changed_files, which fetchChangedFiles reports as incomplete.
const maxFilePages = 40 // 4000 entries; GitHub's own /files cap is 3000

// fetchChangedFiles returns the set of paths the PR changes vs its base branch (its own
// contribution), used for the risk-path scan (#216) and the MERGE-CURR check, plus
// whether that set is COMPLETE.
//
// It used to be `gh pr view --json files`, whose GraphQL is files(first: 100) with no
// pagination and no signal that it truncated. Measured on #1618: changedFiles=652,
// `--json files` returned 100 — an ALPHABETICAL window ending inside docs/, so every
// k8s/… and services/… path sorted entirely outside it and the risk-path scan saw none
// of them. This now walks the REST files endpoint and reconciles the entry count
// against GitHub's own changed_files.
//
// Renamed entries contribute BOTH paths: GitHub reports a `git mv` under its NEW name
// only, so a move OUT of a security directory would otherwise leave no trace for the
// triggers to match.
//
// complete=false is not an error — the caller degrades CLOSED per-PR (risk-classed,
// and RE-REVIEW rather than MERGE-CURR) instead of failing the whole board, so one
// enormous PR cannot brick the desk's sweep.
func fetchChangedFiles(repo string, num int, expectedHead ...string) (files map[string]bool, complete bool, err error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, false, ferr
	}
	// The forge's own count, for reconciliation. Zero (or a forge without the field)
	// disables the cross-check rather than faking one.
	pr, perr := f.GetPullRequest(fr, num)
	if perr != nil {
		return nil, false, deskkit.Unverifiable(fmt.Sprintf("cannot read PR metadata for %s#%d", repo, num), perr)
	}
	if len(expectedHead) > 0 && pr.HeadSHA != expectedHead[0] {
		return nil, false, deskkit.Unverifiable("changed-file metadata head differs from frozen queue head; refresh required", nil)
	}
	changed, ferr2 := f.ListChangedFiles(fr, num)
	if ferr2 != nil {
		return nil, false, deskkit.Unverifiable(fmt.Sprintf("cannot read changed files for %s#%d", repo, num), ferr2)
	}
	set, entries := changedFileSet(changed)

	complete = pr.ChangedFiles == 0 || entries >= pr.ChangedFiles
	if !complete {
		fmt.Fprintf(os.Stderr, "deskboard: WARNING %s#%d — read %d changed-file entries but GitHub reports %d; "+
			"the diff is TRUNCATED, so this PR degrades to risk-classed / RE-REVIEW\n", repo, num, entries, pr.ChangedFiles)
	}
	return set, complete, nil
}

// changedFileSet is the set of paths a file list names, both of a renamed one's, and how many
// entries the list has.
func changedFileSet(changed []deskkit.ChangedFile) (set map[string]bool, entries int) {
	set = map[string]bool{}
	for _, cf := range changed {
		if cf.Filename != "" {
			set[cf.Filename] = true
		}
		if cf.PreviousFilename != "" {
			set[cf.PreviousFilename] = true
		}
	}
	return set, len(changed)
}

// changedFilesBetween unions the files touched by each commit on the branch's
// FIRST-PARENT chain from head back to the reviewed head. A non-merge edit on
// that chain cannot disappear behind a later merge or revert, and a merge on it
// is read against its first parent, so its main-side delta and any own-file
// conflict resolution stay visible. Commits reachable only through a merge's
// second parent (main's own history, including other branches' catch-up merges)
// are never read: their changes reach the branch only through that merge.
// Missing history or files, or a chain that does not reach the reviewed head
// (a rewind, a force-push, a merge with main as first parent), degrades CLOSED.
//
// Both ends are commit ids, so a checkout on this machine that has the whole interval gives the
// same set without a request, for an interval that the forge would answer (LocalIntervalPaths);
// else the forge is asked.
func changedFilesBetween(repo, base, head string) (map[string]bool, error) {
	if base == "" || head == "" {
		return nil, deskkit.Unverifiable("compare needs both base and head", nil)
	}
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, ferr
	}
	if paths, ok := deskkit.LocalIntervalPaths(f, fr, base, head); ok {
		return paths, nil
	}
	cmp, err := f.CompareRefs(fr, base, head)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot compare %s %s...%s", repo, short(base), short(head)), err)
	}
	if cmp == nil || !cmp.CommitsComplete {
		return nil, deskkit.Unverifiable("the reviewed-head interval's commit list is incomplete", nil)
	}
	chain, err := firstParentChain(cmp.Commits, base, head)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, sha := range chain {
		detail, err := f.GetCommit(fr, sha)
		if err != nil {
			return nil, deskkit.Unverifiable("cannot read interval commit "+short(sha), err)
		}
		if detail == nil || !detail.FilesComplete {
			return nil, deskkit.Unverifiable("interval commit's file list is incomplete", nil)
		}
		files, _ := changedFileSet(detail.Files)
		maps.Copy(set, files)
	}
	return set, nil
}

// firstParentChain walks head's first parents through the compare interval until
// it reaches base, returning the SHAs walked (head first). It uses only the parent
// lists the compare already returned. A commit without SHA or parent evidence, or a
// walk that leaves the interval before reaching base, is could-not-check.
func firstParentChain(commits []deskkit.RepoCommit, base, head string) ([]string, error) {
	byID := make(map[string]deskkit.RepoCommit, len(commits))
	for _, c := range commits {
		if c.Parents == nil || c.SHA == "" {
			return nil, deskkit.Unverifiable("interval commit has no SHA or parent evidence", nil)
		}
		byID[c.SHA] = c
	}
	var chain []string
	for cur := head; cur != base; {
		c, ok := byID[cur]
		if !ok || len(chain) >= len(byID) {
			return nil, deskkit.Unverifiable(fmt.Sprintf("first-parent chain from %s does not reach the reviewed head %s", short(head), short(base)), nil)
		}
		if len(c.Parents) == 0 {
			return nil, deskkit.Unverifiable("first-parent chain reached a root commit before the reviewed head", nil)
		}
		chain = append(chain, cur)
		cur = c.Parents[0]
	}
	return chain, nil
}

// isResolutionLabel reports whether a label name plausibly RESOLVES a standing review
// finding rather than merely categorising the PR. Deliberately NARROW — the gate-skip
// family (`*:skip`, e.g. `changelog:skip`), which a worker applies to clear a gate
// finding without a commit. A broad match here would re-review on any label churn; this
// keeps the non-commit-resolution trigger scoped to labels that plausibly answer a
// finding, per the conservative direction the trigger requires.
func isResolutionLabel(name string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(name)), ":skip")
}

// labelEvent is one `labeled` timeline event: which label, and when it was added.
type labelEvent struct {
	Event     string `json:"event"`
	CreatedAt string `json:"created_at"`
	Label     struct {
		Name string `json:"name"`
	} `json:"label"`
}

// fetchLabelEvents returns the PR's `labeled` timeline events (label name + added time)
// from the issues events API. Paginated like fetchReviews; a fetch/parse failure is
// Unverifiable (exit 6) rather than a silent empty, so a could-not-read never reads as
// "no resolution label".
func fetchLabelEvents(repo string, num int) ([]labelEvent, error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, ferr
	}
	evs, err := f.ListLabelEvents(fr, num)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot read label events for %s#%d", repo, num), err)
	}
	// ListLabelEvents returns only APPLICATION (`labeled` / `action:add`) events on both
	// backends, so each maps to a `labeled` local event; a removal (Removed) is not an
	// application and is dropped, matching the old timeline filter.
	all := make([]labelEvent, 0, len(evs))
	for _, e := range evs {
		if e.Removed {
			continue
		}
		var le labelEvent
		le.Event = "labeled"
		le.CreatedAt = e.CreatedAt
		le.Label.Name = e.Name
		all = append(all, le)
	}
	return all, nil
}

// detectNonCommitResolution answers whether a BLOCKED-at-head PR shows a finding-relevant
// change that left the head sha UNCHANGED and landed AFTER the last review — the class the
// head-sha re-review trigger is blind to. Two conservative signals:
//
//   - a resolution label (isResolutionLabel — the `*:skip` gate-skip family) was ADDED
//     after the last review (read from the `labeled` timeline events, so the ADD time is
//     compared, not mere present-ness); and
//   - the PR's title/body was edited after the last review (lastEditedAt, which moves ONLY
//     on a title/body edit — never on a comment, a label, or a CI update, so this does not
//     fire on every unrelated `updatedAt` bump).
//
// lastReviewAt zero (no verdict at head, or an unparseable timestamp) ⇒ no baseline ⇒
// false: it can never manufacture a re-review out of a could-not-compare. The label probe
// runs first (it is the more specific signal and names WHICH label in the note); the
// body-edit probe needs no extra fetch.
func detectNonCommitResolution(repo string, p prBase, lastReviewAt time.Time) (bool, string, error) {
	if lastReviewAt.IsZero() {
		return false, "", nil
	}

	// Label signal: a resolution label added after the last review. Only worth the
	// timeline read when the PR actually carries such a label right now.
	hasResolutionLabel := false
	for _, l := range p.Labels {
		if isResolutionLabel(l.Name) {
			hasResolutionLabel = true
			break
		}
	}
	if hasResolutionLabel {
		events, err := fetchLabelEvents(repo, p.Number)
		if err != nil {
			return false, "", err
		}
		for _, e := range events {
			if e.Event != "labeled" || !isResolutionLabel(e.Label.Name) {
				continue
			}
			t, perr := time.Parse(time.RFC3339, e.CreatedAt)
			if perr != nil {
				continue // unreadable timestamp is not evidence of a post-review add
			}
			if t.After(lastReviewAt) {
				return true, fmt.Sprintf("resolution label %q added after the last review", e.Label.Name), nil
			}
		}
	}

	// Body-edit signal: title/body edited after the last review.
	if p.LastEditedAt != "" {
		if t, perr := time.Parse(time.RFC3339, p.LastEditedAt); perr == nil && t.After(lastReviewAt) {
			return true, "PR body/title edited after the last review", nil
		}
		return false, "", nil
	}

	// GitLab reports no edit time on the change list (ListOpenChanges leaves LastEditedAt
	// empty), so an empty value there is "not read", not "never edited" — and a description
	// edit would be invisible to this signal. The forge's trust read derives the edit time from
	// the change's description-change system notes; read it, for this one blocked row only.
	// Those notes cover the description only: a GitLab title-only edit is still not seen here.
	// Any other forge keeps the empty value as "never edited" and pays no extra read. A forge
	// kind that cannot be resolved is could-not-check (error), never "not GitLab".
	kind, kerr := forgeKindOf(repo)
	if kerr != nil {
		return false, "", kerr
	}
	if kind == deskkit.ForgeGitLab {
		edited, rerr := gitlabBodyEditedAt(repo, p.Number)
		if rerr != nil {
			return false, "", rerr
		}
		if edited.After(lastReviewAt) {
			return true, "PR description edited after the last review", nil
		}
	}

	return false, "", nil
}

// forgeKindOf names the forge kind serving repo; a package var so tests can pin it.
var forgeKindOf = func(repo string) (deskkit.ForgeKind, error) {
	owner, name, _ := strings.Cut(repo, "/")
	res, err := deskkit.ForgeKindFor(deskkit.ForgeRepo{Owner: owner, Name: name})
	if err != nil {
		return "", err
	}
	return res.Kind, nil
}

// gitlabBodyEditedAt reads the change's latest description-edit time through the forge's
// typed trust read. An absent, incomplete or unknown-provenance payload is could-not-check
// (error), never "unedited".
func gitlabBodyEditedAt(repo string, num int) (time.Time, error) {
	f, fr, err := forgeFor(repo)
	if err != nil {
		return time.Time{}, err
	}
	tp, err := f.PRTrustEvents(fr, num)
	if err != nil {
		return time.Time{}, err
	}
	if tp == nil || !tp.Complete || !tp.BodyHistoryKnown {
		return time.Time{}, deskkit.Unverifiable(fmt.Sprintf("could not establish the description-edit time of %s#%d (incomplete or unknown activity read)", repo, num), nil)
	}
	return tp.BodyEdited, nil
}

// prBlessed evaluates the blessing for a PR whose AUTHOR is untrusted: ONE
// bounded `gh api graphql` read (deskkit.PRTrustQuery) covering the PR body's
// lastEditedAt plus all three comment surfaces — conversation comments, reviews, and
// review comments (REVIEWS by the authority count as blessing comments). Bless-then-edit aware:
// content added/edited after the authority's latest comment voids the blessing. Called ONLY
// after deskkit.TrustedAuthor(author) returned false (bounded API growth). An
// incomplete payload (any connection past first:100) is NOT blessed — fail closed to
// quarantine. A fetch/parse error is returned as Unverifiable; a sweep lists that one change as
// could-not-check (trustUnread) and goes on.
func prBlessed(repo string, num int) (bool, error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return false, ferr
	}
	tp, err := f.PRTrustEvents(fr, num)
	if err != nil {
		return false, deskkit.Unverifiable(fmt.Sprintf("cannot read trust events for %s#%d (trust gate)", repo, num), err)
	}
	if !tp.Complete {
		return false, nil // overflowed thread — quarantine, never silently admit
	}
	return deskkit.Blessed(tp.BodyEdited, tp.Events), nil
}

// ---------------------------------------------------------------------------
// pure helpers (ciState + review reduction + classifier + risk) — unit-tested
// directly, no gh.
// ---------------------------------------------------------------------------

// ciState collapses the check rollup to pass/pending/fail/unknown counts (SKIPPED/
// NEUTRAL ignored). It decodes BOTH rollup node shapes (#268):
//
//   - CheckRun     — `status` + `conclusion`, as before;
//   - StatusContext — `state`, which carries the whole verdict and never has a status.
//
// `unknown` is the fourth state and exists so an entry this reducer cannot interpret is
// COUNTED rather than absorbed. Folding an unrecognised entry into `pending` reads as
// "CI hasn't finished" and never clears; folding it into `pass` would be a fail-open on
// the flip gate. It is reported, and it blocks the green verdict.
func ciState(p prBase) (pass, pending, fail, unknown int) {
	var facts []reviewflow.CheckFact
	for _, c := range deskkit.LatestRunPerName(p.StatusCheckRollup, check.groupKey, check.recencyKey) {
		facts = append(facts, reviewflow.CheckFact{Status: c.Status, Conclusion: c.Conclusion, State: c.State})
	}
	return reviewflow.CountChecks(facts)
}

// reviewState reduces the App's reviews at a given head. Mirrors v1's deskReviewState
// and adds securityPass: whether any App review AT head carries the literal
// Security-Review: pass line (#216), and approvedAt: the timestamp of the latest
// APPROVED review at head (drives the approved-age decay alarm).
type reviewState struct {
	ever         bool
	atHead       bool
	blocking     bool
	approved     bool
	lastSHA      string
	securityPass bool
	approvedAt   time.Time
	// lastReviewAt is the submitted time of the EFFECTIVE standing verdict at head
	// (approved or blocking) — the baseline detectNonCommitResolution compares label /
	// body-edit timestamps against, so only a change that landed AFTER the last review
	// counts. Zero when there is no verdict at head or its timestamp was unparseable.
	lastReviewAt time.Time
	// suspectNoOp (#37) is true when the effective verdict AT HEAD reads as
	// blocking specifically because an APPROVED review was SUPPRESSED: it immediately
	// followed a CHANGES_REQUESTED at the SAME commit, with no push in between. See the
	// reduction loop below for the mechanism and deskpost/ready.go's latestAppVerdict for
	// the KEEP IN SYNC twin that gates the actual mutating flip.
	suspectNoOp bool
	// externalPrereqDeclared (brief 21) is true when the standing
	// CHANGES_REQUESTED that made the row suspectNoOp DECLARES itself external-prereq-only
	// (deskkit.ExternalPrereqOnlyDeclared). Such a same-head APPROVE is NOT a suspected
	// forgery — it is a reviewer clearing a rejection whose only blockers were external
	// prerequisites — so the board must not fold it into SUSPECT-APPROVAL. The board is
	// ADVISORY and does not itself perform the independent prerequisite verification; it
	// surfaces the row as EXTERNAL-PREREQ-REVIEW and leaves the authoritative grant to the
	// ready gate (deskpost/ready.go), so the two surfaces agree on what the row IS.
	externalPrereqDeclared bool
	// bodyEditReverified is true when a row reduceReviews marked blocking was LIFTED by
	// applyBodyEditReverification: every standing CR at head declared the documented body-edit
	// re-verification class and a later correctness APPROVE documents and verifies it against
	// the live PR body (deskkit.EvaluateBodyEditReverification — the SAME decision deskflip's
	// reviewer-approved gate runs), or, for a `Security-Review: fail`, the security lane's
	// marked clearance holds (deskkit.EvaluateSecurityBodyClearance, #5092). The row then
	// reads approved at head and flows through the ordinary CI / mergeability / security
	// arms; this flag only annotates its note.
	bodyEditReverified bool
}

// applyBodyEditReverification applies the ruled documented body-edit re-verification class
// to a reduction that reads BLOCKING at head — most often one that suppressed a same-head
// APPROVE (suspectNoOp). It is a no-op on every other shape, and on a declared
// external-prerequisite row (that class has its own surface).
//
// It mirrors deskflip's gate rather than approximating it, with the one difference stated
// below for the security lane: EVERY reviewer CR at head
// must be cleared by the shared decision (one undeclared or failing CR keeps the row
// suppressed), the candidate APPROVEs are the reviewer's, at head, correctness lane only,
// the digest is checked against the body THIS sweep read, and "edited after the CR" is
// established from the forge's own lastEditedAt THIS sweep read (empty — GitLab, or never
// edited — keeps the row suppressed). When it lifts, the effective
// verdict becomes the governing same-head APPROVE — the ruling's "the same-head APPROVE
// stands" — and CI green stays the board's own CI verdict, never the citation's.
//
// A `Security-Review: fail` CR at head is routed to the SECURITY lane's decision instead
// (deskkit.EvaluateSecurityBodyClearance, the one deskkit.ClearedAtHead runs for deskflip,
// #5092): it is cleared only by the reviewer's later security-marked reviews, never by a
// correctness APPROVE, and a correctness CR is never cleared by a security pass. Because a
// marked security fail can be the LAST decisive review at head — APPROVE, then the fail, then
// the COMMENTED pass, which reduceReviews never sees as decisive — the lift does not require
// suspectNoOp; it requires instead, as rule 1 of the gate does, that the reviewer's last
// correctness-lane APPROVED/CHANGES_REQUESTED is an APPROVED at head.
//
// DIFFERENCE FROM THE GATE, security lane. deskkit.ClearedAtHead also requires the
// security-verdict reduction (securityVerdictStanding) to read a pass at head; the board has
// no such check. The two agree on outcome, because when the shared decision clears, no fail
// follows the clearing pass, so that reduction reads a pass at head. But it leaves the reviewer filter
// on the `after` list below as the board's ONLY actor control: the shared decision takes no
// actor, so another account's pass must never reach it (pinned by TestSecBodyBoardStaysBlocked,
// "pass from another account"). Each review reaches the decision with its review state, so
// the board admits a pass only in the states deskkit.SecurityPassStateStands admits, the same
// two `deskpost ready`'s own list holds. A fail or pass whose body also carries a correctness
// verdict line refuses in the shared decision, so such a row stays blocking.
func applyBodyEditReverification(st reviewState, reviews []review, head, liveBody, bodyEditedAt string) reviewState {
	if !st.atHead || !st.blocking || st.externalPrereqDeclared {
		return st
	}
	var crs []int
	var approves []deskkit.BodyEditApprove
	var lastApprove string
	lastCorrectness := ""
	for i, r := range reviews {
		if !isReviewerBot(r.User.Login) {
			continue
		}
		correctnessDecisive := classifySecurityBody(r.Body) == secNone &&
			(r.State == "APPROVED" || r.State == "CHANGES_REQUESTED")
		if correctnessDecisive {
			lastCorrectness = ""
			if sameHead(r.CommitID, head) {
				lastCorrectness = r.State
			}
		}
		if !sameHead(r.CommitID, head) {
			continue
		}
		switch r.State {
		case "CHANGES_REQUESTED":
			crs = append(crs, i)
		case "APPROVED":
			if classifySecurityBody(r.Body) != secNone {
				continue
			}
			approves = append(approves, deskkit.BodyEditApprove{Body: r.Body, SubmittedAt: r.SubmittedAt})
			lastApprove = r.SubmittedAt
		}
	}
	if len(crs) == 0 || lastCorrectness != "APPROVED" {
		return st
	}
	for _, i := range crs {
		cr := reviews[i]
		var dec deskkit.BodyEditDecision
		if hasSecurityFailLine(cr.Body) {
			var after []deskkit.SecurityVerdictReview
			for _, r := range reviews[i+1:] {
				if isReviewerBot(r.User.Login) && classifySecurityBody(r.Body) != secNone {
					after = append(after, deskkit.SecurityVerdictReview{Body: r.Body, CommitID: r.CommitID, State: r.State,
						SubmittedAt: r.SubmittedAt})
				}
			}
			dec = deskkit.EvaluateSecurityBodyClearance(deskkit.SecurityBodyInput{
				FailBody: cr.Body, FailSubmittedAt: cr.SubmittedAt, Head: head, Later: after, LiveBody: liveBody,
				BodyEditedAt: bodyEditedAt,
			})
		} else {
			dec = deskkit.EvaluateBodyEditReverification(deskkit.BodyEditInput{
				CRBody: cr.Body, CRSubmittedAt: cr.SubmittedAt, Head: head, Approves: approves, LiveBody: liveBody,
				BodyEditedAt: bodyEditedAt,
			})
		}
		if !dec.Cleared {
			return st
		}
	}
	st.blocking, st.approved, st.suspectNoOp, st.bodyEditReverified = false, true, false, true
	if t, err := time.Parse(time.RFC3339, lastApprove); err == nil {
		st.lastReviewAt, st.approvedAt = t, t
	}
	return st
}

// sameHead reports whether a review's commit sha and the PR's head sha are the SAME
// READ sha (#400 Q3). An empty string on either side is an absence, not a value: the
// review carried no `commit_id`, or `headRefOid` was missing from the payload. Comparing
// them with `==` makes two absences equal and turns "we could not tell" into "yes, at
// head" — the same absence-as-verdict defect as R2 (empty rollup ⇒ "CI green") and R3
// (unread mergeStateStatus ⇒ mergeable), on the review axis. Both must be present.
func sameHead(reviewSHA, head string) bool {
	return reviewSHA != "" && head != "" && reviewSHA == head
}

// shasComparable reports whether BOTH endpoints of the benign-merge compare were actually
// established, which is that compare's precondition.
//
// It is sameHead's other half, and separating them is the whole point: sameHead answers
// "are these the same commit", and answers NO both for two different known shas and for a
// sha nobody could read. Those two noes want opposite handling downstream — one is a real
// interval to compare, the other has no interval at all — so the caller needs a second
// question, and asking it inline is what let the distinction go missing.
//
// Pure and named rather than a condition inside the classify loop for the reason
// ownFilesChanged is: a predicate a test cannot reach is a predicate that silently stops
// holding.
func shasComparable(reviewedSHA, head string) bool {
	return reviewedSHA != "" && head != ""
}

// unreadableSHAFields names which endpoints of the benign-merge compare could not be
// established, for the row's diagnostic. A degrade that does not say WHICH field is
// missing sends its reader to the wrong forge surface — the reported symptom was a bare
// `compare needs both base and head` with no way to tell a missing review sha from a
// missing head. Returns "" when both are present, so the string is only ever built for a
// row that is actually degrading.
func unreadableSHAFields(reviewedSHA, head string) string {
	switch {
	case reviewedSHA == "" && head == "":
		return "either (no reviewed sha, no head sha)"
	case reviewedSHA == "":
		return "the reviewed sha (the forge did not pin the verdict to a commit)"
	case head == "":
		return "the head sha"
	}
	return ""
}

func reduceReviews(reviews []review, head string) reviewState {
	facts := make([]reviewflow.ReviewFact, 0, len(reviews))
	for _, r := range reviews {
		facts = append(facts, reviewflow.ReviewFact{Author: r.User.Login, State: r.State, CommitID: r.CommitID, SubmittedAt: r.SubmittedAt, Reviewer: isReviewerBot(r.User.Login), ExternalPrereq: deskkit.ExternalPrereqOnlyDeclared(r.Body), Security: classifySecurityBody(r.Body)})
	}
	st := reviewflow.ReduceReviews(facts, head)
	return reviewState{
		bodyEditReverified:     st.BodyEditReverified,
		ever:                   st.Ever,
		atHead:                 st.AtHead,
		blocking:               st.Blocking,
		approved:               st.Approved,
		lastSHA:                st.LastSHA,
		securityPass:           st.SecurityPass,
		approvedAt:             st.ApprovedAt,
		lastReviewAt:           st.LastReviewAt,
		suspectNoOp:            st.SuspectNoOp,
		externalPrereqDeclared: st.ExternalPrereqDeclared,
	}
}

// hasSecurityPassLine reports whether body carries the Security-Review: pass marker.
//
// DELEGATES to deskkit.HasSecurityReviewPass — the canonical, emphasis-tolerant reader.
// This used to be a THIRD, hand-rolled implementation
// (`strings.TrimSpace(ln) == marker`, exact and case-SENSITIVE) that never went through
// bodycheck at all, so it disagreed with deskpost's read path on exactly the bodies that
// widened deskpost to recover (an emphasised `**Security-Review: fail**` retraction). Both
// deskpost's bodycheck.HasSecurityReviewPass and this now read through the same deskkit
// function, so there is one reader and one accepted set.
func hasSecurityPassLine(body string) bool {
	return deskkit.HasSecurityReviewPass(body)
}

// hasSecurityFailLine reports whether body carries the Security-Review: fail marker.
// See hasSecurityPassLine — same delegation to deskkit.
func hasSecurityFailLine(body string) bool {
	return deskkit.HasSecurityReviewFail(body)
}

// secVerdict is one review body's security-review verdict. The enum has ONE owner,
// reviewflow.SecurityVerdict: these are aliases, so no integer cast (and no matching
// declaration order) stands between the board's reading and the reducer's input.
type secVerdict = reviewflow.SecurityVerdict

const (
	secNone = reviewflow.SecurityNone // the body carries no Security-Review line
	secPass = reviewflow.SecurityPass
	secFail = reviewflow.SecurityFail
)

// classifySecurityBody reduces one review body to its security verdict. A body carrying
// BOTH markers is ambiguous and classifies as FAIL — the board fails closed, mirroring
// deskpost's ready gate.
func classifySecurityBody(body string) secVerdict {
	pass := hasSecurityPassLine(body)
	fail := hasSecurityFailLine(body)
	switch {
	case fail:
		return secFail
	case pass:
		return secPass
	default:
		return secNone
	}
}

// anyRiskPath delegates to deskkit — the ONE risk-class computation deskpost's ready
// gate also consumes. It used to be a second, hand-rolled copy of the trigger list
// here, which is precisely the drift anti-pattern shape (a parallel list that drifts): riskpath.go's
// own doc already claimed "shared helper in deskkit, not duplicated" while this copy
// existed, and the two had already diverged in their matching rules. Routing through
// deskkit is what makes the repo-aware classification reach the board.
//
// A nil/empty file set fails closed inside deskkit — a board row that could not read
// the diff must never read as "no security review needed".
func anyRiskPath(repo string, files map[string]bool) bool {
	paths := make([]string, 0, len(files))
	for f := range files {
		paths = append(paths, f)
	}
	sort.Strings(paths)
	return deskkit.RiskPathTriggered(repo, paths)
}

// Action verbs. MERGE-NOW ranks above all — an approved-at-head CI-green PR
// whose approval is perishable when main outruns the merge. SECURITY-REVIEW-REQUIRED
// (#216) sits between BLOCKED and CI-RED: it blocks a would-be FLIP for a risk-classed
// PR whose security review has not passed. CI-NEVER-RAN (#1652) ranks with CI-RED: the
// rollup is empty but a workflow at head would have fired on the diff — the PR is
// UNVALIDATED, which is a work item (retrigger/investigate CI), never a flip signal.
const (
	actMergeNow             = reviewflow.ActMergeNow
	actHumanGate            = reviewflow.ActHumanGate
	actSuspectApproval      = reviewflow.ActSuspectApproval
	actExternalPrereqReview = reviewflow.ActExternalPrereqReview
	actBlocked              = reviewflow.ActBlocked
	actSecReview            = reviewflow.ActSecReview
	actCIUnknown            = reviewflow.ActCIUnknown
	actCIUnverified         = reviewflow.ActCIUnverified
	actCIRed                = reviewflow.ActCIRed
	actCINeverRan           = reviewflow.ActCINeverRan
	actWaitCI               = reviewflow.ActWaitCI
	actConflict             = reviewflow.ActConflict
	actMergeStateUnknown    = reviewflow.ActMergeStateUnknown
	actMergeBehind          = reviewflow.ActMergeBehind
	actFlip                 = reviewflow.ActFlip
	actReReview             = reviewflow.ActReReview
	actNeedsReview          = reviewflow.ActNeedsReview
	actMergeCurr            = reviewflow.ActMergeCurr
	actReady                = reviewflow.ActReady
	actCheck                = reviewflow.ActCheck
	guardArmMarker          = reviewflow.GuardArmMarker
)

// ---------------------------------------------------------------------------
// mergeStateStatus: conflict, policy hold, current, behind, or unknown (#6262)
// ---------------------------------------------------------------------------

// mergeVerdict distinguishes GitHub's readiness states. The board historically used a
// two-state test — `DIRTY || BLOCKED` is a conflict, EVERYTHING ELSE is mergeable — which
// made `UNKNOWN` (GitHub has not finished computing mergeability) and `""` (the field
// could not be resolved at all) both classify as mergeable, and an approved+green PR in
// either state rendered as MERGE-NOW. That is the subset/absence defect on the merge axis:
// a field we could not read became a positive statement about the world.
//
// The `default` arm is the load-bearing one. It catches `UNKNOWN`, `""`, and any value
// GitHub adds to the enum later — a new state this code has never seen must arrive as
// "could not be read", never as "mergeable".
//
// mergeVerdictBehind is split out of the old mergeable bucket. BEHIND
// is not "could not be read" — it is a MEASURED "no": GitHub is reporting that the base
// branch has moved since this PR's branch was last synced. Folding it into mergeVerdictOK
// made the classifier reproduce the exact retro finding #54 documents: a review posted
// against review-time `main` gets read as still-current at merge-time, because nothing
// re-asks the question against the tree the PR would actually land in. An APPROVED verdict
// on a BEHIND head verified only the diff against a `main` that no longer exists.
type mergeVerdict = reviewflow.MergeVerdict

const (
	mergeVerdictOK            = reviewflow.MergeVerdictOK
	mergeVerdictBlocked       = reviewflow.MergeVerdictBlocked
	mergeVerdictUnknown       = reviewflow.MergeVerdictUnknown
	mergeVerdictBehind        = reviewflow.MergeVerdictBehind
	mergeVerdictPolicyBlocked = reviewflow.MergeVerdictPolicyBlocked
)

var readMergeState = reviewflow.ReadMergeState

// classifyInput carries everything the pure classifier needs. ownFilesChanged is only
// consulted when !atHead (MERGE-CURR vs RE-REVIEW): true = PR's own files changed since
// the reviewed sha (RE-REVIEW), false = benign keep-current merge (MERGE-CURR).
// ciGreen: true when CI is confirmed green (pass>0, no pending/fail) or
// vacuously green for CI-less repos.
// mergeConflict: true when MergeStateStatus is DIRTY or mergeable is CONFLICTING —
// an un-mergeable PR must never classify MERGE-NOW regardless of approval+CI state.
// zeroCI (#1652): the probed state of a 0/0/0 rollup — zeroCINoChecks /
// zeroCINeverRan / zeroCIUnverified, or "" when the rollup counted at least one
// check. Never-ran and unverified block the FLIP signal outright; a bare
// `0✓ 0pend 0fail` is never again read as green.
type classifyInput struct {
	ever            bool
	atHead          bool
	blocking        bool
	approvedAtHead  bool
	draft           bool
	pass            int
	pending         int
	fail            int
	ownFilesChanged bool
	riskClassed     bool
	// riskReason names WHY the row is risk-classed (which union term fired), so the
	// SECURITY-REVIEW-REQUIRED row says why rather than always blaming a security path —
	// e.g. "trailer absent on App-authored PR" (#587).
	riskReason         string
	securityPass       bool
	ciGreen            bool
	mergeConflict      bool
	mergePolicyBlocked bool
	mergeableRaw       string
	// mergeStateUnknown (#400 R3): the mergeStateStatus could not be read (UNKNOWN,
	// absent, or a value this code does not recognise). Distinct from mergeConflict —
	// that is a measured "no", this is "we did not measure". It blocks MERGE-NOW.
	mergeStateUnknown bool
	// mergeBehind (#54): mergeStateStatus is BEHIND — main has moved since this head was
	// last synced. Distinct from BOTH mergeConflict (a measured "no, it will not merge")
	// and mergeStateUnknown (an unmeasured "we don't know"): this is a measured "the base
	// this review verified is no longer the base a merge would use". It blocks MERGE-NOW
	// the same way mergeStateUnknown does, but for the opposite reason — GitHub read the
	// state fine, and what it read says the review is stale against current main.
	mergeBehind bool
	// mergeStateRaw is the verbatim mergeStateStatus, so the could-not-check note can
	// name what actually came back instead of asserting a cause.
	mergeStateRaw string
	// ciUnknown (#268): rollup entries this board could not interpret. >0 means the CI
	// verdict was not established — never treated as green, never as merely pending.
	ciUnknown int
	// humanGate (#241): the PR carries a machine-readable human-gate declaration.
	humanGate       bool
	humanGateReason string
	// zeroCI (#1652): the probed state of a 0/0/0 rollup — see the type doc above.
	zeroCI string
	// suspectNoOp (#37): the effective blocking state is a suppressed no-op approval —
	// an APPROVED posted over a standing CHANGES_REQUESTED at the same head, with no
	// intervening push. See reduceReviews.
	suspectNoOp bool
	// externalPrereqDeclared (brief 21): the suspectNoOp row's standing CR
	// declared itself external-prereq-only, so it is a declared external-prerequisite
	// re-review, not a forgery. Consulted ONLY with suspectNoOp, to route the row to
	// EXTERNAL-PREREQ-REVIEW instead of SUSPECT-APPROVAL.
	externalPrereqDeclared bool
	// nonCommitResolution: the PR carries a standing CHANGES_REQUESTED at head,
	// but a finding-relevant change that leaves the head sha UNCHANGED — a resolution
	// label (e.g. `*:skip`) added, or the body/title edited — landed AFTER the last
	// review. The head-sha-keyed re-review trigger never sees such a fix, so the row would
	// sit BLOCKED (worker-owns) indefinitely until a human flagged it. When set, the
	// blocking arm re-flags the row RE-REVIEW so a reviewer re-examines it (and verifies
	// the check state at head, since a label/body edit does not re-run CI). Consulted ONLY
	// in the plain blocking arm — a suspected forged no-op flip (suspectNoOp) still wins,
	// so this can never mask that. Self-limiting: once the re-review posts, the new
	// verdict's submitted time is AFTER the label/edit, so the signal clears — no loop.
	nonCommitResolution     bool
	nonCommitResolutionNote string
	// declarationHold (#2690): the ready gate's desk-decided or hold-until refusal reason, see
	// reviewflow.ClassifyInput.DeclarationHold.
	declarationHold string
}

// classify reproduces deskboard v1's ACTION semantics exactly, with the single #216
// addition, the MERGE-NOW class, and the #1652 zero-CI split: same inputs → same
// ACTION as v1 whenever ciGreen, riskClassed are false and zeroCI is empty.
func classify(in classifyInput) (string, string) {
	return reviewflow.Classify(in.flow(), reviewerBotDisplay())
}

// The action-priority table that used to live here is GONE. It stopped ordering
// anything when the row sort became gate-score-descending with an
// oldest-first tie-break (see cmdActions), but the map stayed — Go does not complain
// about an unused package-level var. A dead table that still reads like live ranking
// policy is exactly the "looks like an answer, is not one" shape this PR is about: a
// reviewer read HUMAN-GATE's rank off it and reasoned about board ordering that no
// longer exists. Deleted rather than re-tuned; the ordering lives in one place.
//
// SUSPECT-APPROVAL (#37) ranking above BLOCKED is NOT this table's job either — it is
// enforced by classify()'s switch itself: `case in.blocking && in.suspectNoOp` is
// checked before the plain `case in.blocking` (BLOCKED) arm, so the row reads
// SUSPECT-APPROVAL, never an ordinary BLOCKED, regardless of what a sort does with the
// resulting action string.

// mergeStateDisplay renders a raw mergeStateStatus for a could-not-check note. An empty
// field is named as ABSENT rather than printed as `""`, which reads like a value.
var mergeStateDisplay = reviewflow.MergeStateDisplay

// buildClassifyInput assembles every classifier input that can be derived from ONE PR
// payload plus its reviews, with no further network read. The three inputs it does not
// carry — ownFilesChanged, riskClassed, and zeroCI — need extra fetches/probes and are
// filled by the caller under the same conditions as before (zeroCI: #1652, the probed
// state of a 0/0/0 rollup — "" when the caller never ran the probe, e.g. because the
// rollup was not a zero, or a genuine could-not-probe result of its own).
//
// It exists as a named function because of #400 R2/R3: while this construction was
// inline in cmdActions' 130-line loop, no test could enumerate the payload shapes it
// maps from, so two whole classes of unreadable field (an empty check rollup, an
// unreadable mergeStateStatus) were silently converted into positive verdicts and
// nothing could see it. TestClassify_ActionInventory drives the real payload shapes
// through THIS function, not through a hand-built classifyInput.
func classificationFacts(p prBase, rs reviewState, ciRequired bool, zeroCI string) reviewflow.ClassificationFacts {
	checks := []reviewflow.CheckFact{}
	for _, c := range deskkit.LatestRunPerName(p.StatusCheckRollup, check.groupKey, check.recencyKey) {
		checks = append(checks, reviewflow.CheckFact{Status: c.Status, Conclusion: c.Conclusion, State: c.State})
	}
	return reviewflow.ClassificationFacts{Change: reviewflow.ChangeFact{Title: p.Title, Body: p.Body, MergeStateStatus: p.MergeStateStatus, Mergeable: p.Mergeable, IsDraft: p.IsDraft, Labels: p.labelNames(), Checks: checks}, Reviews: reviewflow.ReviewState{
		BodyEditReverified:     rs.bodyEditReverified,
		Ever:                   rs.ever,
		AtHead:                 rs.atHead,
		Blocking:               rs.blocking,
		Approved:               rs.approved,
		LastSHA:                rs.lastSHA,
		SecurityPass:           rs.securityPass,
		ApprovedAt:             rs.approvedAt,
		LastReviewAt:           rs.lastReviewAt,
		SuspectNoOp:            rs.suspectNoOp,
		ExternalPrereqDeclared: rs.externalPrereqDeclared,
	}, CIRequired: ciRequired, ZeroCI: zeroCI}
}

// declarationHold reduces the PR's desk-decided condition for the classifier (#2690). It
// is deskkit.DeskDecidedRefusal, the same function deskflip and `deskpost ready` call, on the
// PR's labels, body and ALL reviews (a block-direction line is read in every state, so no
// review is pre-filtered away), so the board cannot recommend a flip the gate refuses.
// Returns "" when no hold stands.
func declarationHold(p prBase, reviews []review) string {
	rs := make([]deskkit.DeskDecidedReview, 0, len(reviews))
	for _, r := range reviews {
		rs = append(rs, deskkit.DeskDecidedReview{Login: r.User.Login, State: r.State, CommitID: r.CommitID, Body: r.Body})
	}
	return deskkit.DeskDecidedRefusal(p.Number, p.labelNames(), p.Body, rs, reviewerBotDisplay(), p.HeadRefOid)
}

// holdUntilReason reduces the description's `Hold-until:` hold (#8391) for the classifier. It
// is deskkit.HoldUntilGate, the same function deskflip, `deskpost ready` and `deskautolane
// merge` call, so the board cannot recommend a flip or a merge the gate refuses. An
// unreadable or unparsable hold is a reason too. Returns "" when no hold stands.
func holdUntilReason(repo, body string) string {
	owner, name, _ := strings.Cut(repo, "/")
	err := deskkit.HoldUntilGate(body, deskkit.ForgeRepo{Owner: owner, Name: name}, boardPulls{repo})
	if err != nil {
		return err.Error()
	}
	return ""
}

// boardPulls reads a held-on change through the board's forge, which is resolved only when a
// description names one.
type boardPulls struct{ repo string }

func (b boardPulls) GetPullRequest(_ deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	f, fr, err := forgeFor(b.repo)
	if err != nil {
		return nil, err
	}
	return f.GetPullRequest(fr, n)
}

func buildClassifyInput(p prBase, rs reviewState, ciRequired bool, zeroCI string) classifyInput {
	in := classificationFacts(p, rs, ciRequired, zeroCI).ClassifyInput()
	return classifyInput{
		ever:                    in.Ever,
		atHead:                  in.AtHead,
		blocking:                in.Blocking,
		approvedAtHead:          in.ApprovedAtHead,
		draft:                   in.Draft,
		pass:                    in.Pass,
		pending:                 in.Pending,
		fail:                    in.Fail,
		ownFilesChanged:         in.OwnFilesChanged,
		riskClassed:             in.RiskClassed,
		riskReason:              in.RiskReason,
		securityPass:            in.SecurityPass,
		ciGreen:                 in.CiGreen,
		mergeConflict:           in.MergeConflict,
		mergePolicyBlocked:      in.MergePolicyBlocked,
		mergeableRaw:            in.MergeableRaw,
		mergeStateUnknown:       in.MergeStateUnknown,
		mergeBehind:             in.MergeBehind,
		mergeStateRaw:           in.MergeStateRaw,
		ciUnknown:               in.CiUnknown,
		humanGate:               in.HumanGate,
		humanGateReason:         in.HumanGateReason,
		zeroCI:                  in.ZeroCI,
		suspectNoOp:             in.SuspectNoOp,
		externalPrereqDeclared:  in.ExternalPrereqDeclared,
		nonCommitResolution:     in.NonCommitResolution,
		nonCommitResolutionNote: in.NonCommitResolutionNote,
	}
}

// ---------------------------------------------------------------------------
// reports
// ---------------------------------------------------------------------------

// Header rides on every report (JSON and table). asOf anti-stale-quote header (#209);
// stale/audit fields carry the STALE/audit-age banner signal IN-BAND on the JSON path (see
// main.go for why the machine path never writes banners to stderr).
// StopFlags carries active loop stop-flags so a silently-stopped loop is
// visible on every board read.
// MergeNow* fields carry the approved-idle alarm in-band: count, decay flag,
// threshold, and the PR numbers whose approval has expired past the threshold.
// StaleState (#236) is the three-state drift verdict `stale` alone could not carry:
// in-sync / drift / not-applicable (unpinned build — nothing installed to drift) /
// unknown (the check could not run). `stale` stays the authoritative boolean and now
// fails CLOSED: an unknown reads as stale, never as fresh.
// Scope (#359) states what a SWEEPING verb covered; it is absent on verbs that take an
// explicit repo, so absent means "did not sweep", never "the set was empty".
// Unreviewed* (#359, temporal axis) carry the never-reviewed-and-ageing alarm: a PR the
// review sweep has never picked up does not age back into view on its own.
// MainHealth (#295) rides in-band on the verbs that assess it (actions / health) and is
// omitted elsewhere — an ABSENT field means "this verb did not probe", which is exactly
// the distinction the three-state rule demands; it never means "green".
// PolicyDrift (an internal hardening review) rides in-band on
// `actions` the same way MainHealth rides on actions/health: the standalone `policydrift`
// verb is the fail-closed gate a human types, but nothing periodic ever
// typed it, so a visibility flip could sit undetected same as #295's red-main gap. This
// field is the always-on companion — omitted on every verb but `actions`.
type Header struct {
	AsOf              string                   `json:"asOf"`
	Stale             bool                     `json:"stale"`
	StaleState        string                   `json:"staleState,omitempty"`
	StaleDetail       string                   `json:"staleDetail,omitempty"`
	AuditFirstTS      string                   `json:"auditFirstTS,omitempty"`
	AuditReset        bool                     `json:"auditReset"`
	StopFlags         []deskkit.ActiveStopFlag `json:"stopFlags,omitempty"`
	Scope             *BoardScope              `json:"scope,omitempty"`
	MergeNowCount     int                      `json:"mergeNowCount"`
	MergeNowDecay     bool                     `json:"mergeNowDecay"`
	MergeNowThreshold string                   `json:"mergeNowThreshold"`
	MergeNowDecayPRs  []int                    `json:"mergeNowDecayPRs,omitempty"`
	// MergeNowAgeUnknown* (#400 N7) is the decay alarm's third state, symmetric with the
	// UnreviewedAgeUnknown lane below: a MERGE-NOW row whose approving review carried an
	// unparseable (or absent) `submitted_at`. `approvedAt` is then the zero time and the
	// row used to drop OUT of the decay comparison entirely — no line, no counter, and a
	// blank APPROVED column — so "approved seconds ago" and "approval age unreadable"
	// rendered identically. Kept OUT of MergeNowDecayPRs, because that list means
	// "measured past the threshold"; folding an unmeasured row in would be a different
	// lie. Absent (omitempty) = every MERGE-NOW row had a readable approval age.
	MergeNowAgeUnknownCount int      `json:"mergeNowAgeUnknownCount,omitempty"`
	MergeNowAgeUnknownPRs   []int    `json:"mergeNowAgeUnknownPRs,omitempty"`
	UnreviewedCount         int      `json:"unreviewedCount,omitempty"`
	UnreviewedThreshold     string   `json:"unreviewedThreshold,omitempty"`
	UnreviewedPRs           []string `json:"unreviewedPRs,omitempty"`
	// UnreviewedAgeUnknown* is the fourth state of the same alarm: a PR with NO reviewer
	// verdict at any head whose OPEN AGE could not be read (createdAt missing or
	// unparseable), so it can be neither confirmed nor cleared against the threshold.
	// It is kept OUT of UnreviewedCount — that count means "aged past the threshold",
	// and folding an unmeasured row into it would be a different lie — but it must not
	// be a silence either: without this the row renders as an ordinary NEEDS-REVIEW with
	// a blank OPEN column, and "never reviewed, age unknown" looks exactly like
	// "reviewed and fine". Absent (omitempty) = every never-reviewed PR had a readable
	// age, never "not computed".
	UnreviewedAgeUnknownCount int                 `json:"unreviewedAgeUnknownCount,omitempty"`
	UnreviewedAgeUnknownPRs   []string            `json:"unreviewedAgeUnknownPRs,omitempty"`
	MainHealth                *branchHealthReport `json:"mainHealth,omitempty"`
	// PolicyDrift (#442 review) rides in-band on `actions`
	// the same way MainHealth does: the tracker#1543 visibility-drift check, periodic here
	// rather than a standalone cron nobody yet runs.
	PolicyDrift *policyDriftAlarm `json:"policyDrift,omitempty"`
	// PRPopulation (#400 T2) states whether the open-PR set this verb rests on was read
	// complete, on every verb that reads one. Absent = this verb read no PR list — never
	// "complete". See prPopulation.
	PRPopulation *prPopulation `json:"prPopulation,omitempty"`
	// RepoCoverage states which watched repos were READ AT ALL, for the verbs that demote
	// an out-of-installation repo to per-repo could-not-check rather than failing the
	// whole sweep. Absent = this verb read every repo it swept, or swept none.
	RepoCoverage *repoCoverage `json:"repoCoverage,omitempty"`
	// Cost (#2421) is what the `actions` sweep spent against the forge's read quota:
	// requests, how many came back 304 (not charged) or were skipped by the per-PR reuse,
	// by endpoint class, and the lowest remaining quota each rate-limit resource reported
	// with its reset time. Omitted on every verb but `actions`. See readcost.go.
	Cost *sweepCost `json:"cost,omitempty"`
}

// Report is what a subcommand hands back to main: a value to marshal as JSON, a table
// renderer for --table, and the audit Detail (the open-PR set for prs/actions, "" else).
type Report struct {
	value  any
	render func(io.Writer)
	// renderTo is a table renderer that returns its write error. A report sets it
	// instead of render; table prefers it.
	renderTo func(io.Writer) error
	// html renders the self-contained page of --html; nil when a report has none.
	html   func(io.Writer) error
	detail string
	unread bool // a source was not read: the report is written, and the exit is could-not-check
}

// table writes the report's table to w and returns the write error a renderTo
// renderer reports. A render renderer has no error to return.
func (r *Report) table(w io.Writer) error {
	if r.renderTo != nil {
		return r.renderTo(w)
	}
	r.render(w)
	return nil
}

// ---- prs ----

type prRow struct {
	Repo       string `json:"repo"`
	Number     int    `json:"number"`
	Title      string `json:"title"`
	Draft      bool   `json:"draft"`
	HeadSHA    string `json:"headSHA"`
	MergeState string `json:"mergeState"`
	Mergeable  string `json:"mergeable,omitempty"`
	CIPass     int    `json:"ciPass"`
	CIPending  int    `json:"ciPending"`
	CIFail     int    `json:"ciFail"`
	CIUnknown  int    `json:"ciUnknown"`
	// CIZero/CIZeroDetail (#1652) name WHICH zero a 0/0/0 rollup is:
	// no-checks / checks-never-ran / unverified. ABSENT means the rollup
	// counted at least one check — it never means green.
	CIZero       string `json:"ciZero,omitempty"`
	CIZeroDetail string `json:"ciZeroDetail,omitempty"`
	OpenAge      string `json:"openAge,omitempty"`
	// AuthoringStamp / StampOnly (#6855) are the coordinator's stamp-sweep listing. Both are
	// ABSENT unless the change's description names a `Worker-Attestation:` record and its labels
	// lack a complete authored-model / authored-tier pair. Then AuthoringStamp is "missing" and
	// StampOnly is the exact `deskdispatch --stamp-only` line, every value taken from the
	// validated record; or AuthoringStamp is "refused: …" / "could-not-check: …" when the
	// record does not validate, with no StampOnly line (a STOP for that change, never a guess).
	AuthoringStamp string `json:"authoringStamp,omitempty"`
	StampOnly      string `json:"stampOnly,omitempty"`
}

// externalRow is an open item quarantined by the trust gate (deskkit/trust.go):
// untrusted author, no blessing comment/review. Quarantined-visible — listed and
// counted, never actionable; one comment from the blessing authority admits it on the next run.
type externalRow struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	Author string `json:"author"`
	// Unread is why the blessing could not be read; empty when it was read and there is none.
	Unread string `json:"unread,omitempty"`
}

// anyUnread reports whether a blessing could not be read, so the full board still exits could-not-check.
func anyUnread(external []externalRow) bool {
	return slices.ContainsFunc(external, func(e externalRow) bool { return e.Unread != "" })
}

// trustUnread turns a failed blessing read into the reason its externalRow carries, and warns on
// stderr. The caller quarantines the row: an unread blessing never admits.
func trustUnread(repo string, num int, err error) string {
	if err == nil {
		return ""
	}
	reason := deskkit.StripControl(err.Error())
	_, _ = fmt.Fprintf(os.Stderr, "deskboard: WARNING %s#%d — %s\n", repo, num, reason)
	return reason
}

func sortExternal(rows []externalRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Repo != rows[j].Repo {
			return rows[i].Repo < rows[j].Repo
		}
		return rows[i].Number > rows[j].Number
	})
}

// renderExternal writes the quarantine section on the --table path (shared by prs /
// actions / queue). Silent when nothing is quarantined. All public-origin text
// (title, author) renders INERT — quoted, control characters escaped — so the
// quarantine listing itself cannot inject into the human/agent reading it.
func renderExternal(w io.Writer, kind string, rows []externalRow) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(w, "\nEXTERNAL / UNBLESSED — %d %s quarantined (untrusted author, no current blessing; NOT actionable — a comment from %s admits, edits after a blessing re-quarantine)\n", len(rows), kind, blessAuthorityName())
	fmt.Fprintf(w, "%-11s %-6s %-28s %s\n", "REPO", "NUM", "AUTHOR", "TITLE")
	for _, r := range rows {
		author := r.Author
		if author == "" {
			author = "(unknown)"
		}
		fmt.Fprintf(w, "%-11s #%-5d %-28s %s\n", shortRepo(r.Repo), r.Number, inert(author, 26), inert(r.Title, 50))
		if r.Unread != "" {
			_, _ = fmt.Fprintf(w, "%-18s COULD-NOT-CHECK whether it is blessed: %s\n", "", inert(r.Unread, 200))
		}
	}
}

// externalDetail extends the audit detail line with the quarantine count so a desk
// quoting the board also states what was withheld.
func externalDetail(rows []externalRow) string {
	if len(rows) == 0 {
		return ""
	}
	return fmt.Sprintf(" external=%d", len(rows))
}

type prsReport struct {
	Header
	PRs      []prRow       `json:"prs"`
	External []externalRow `json:"external"`
}

// prsPartial is one repo's contribution to the `prs` board: its own rows, its own
// quarantine rows, the ids it saw open, whether its PR list came back at the cap, and — the
// one carve-out — whether the repo was unreadable in the specific, expected way that must
// not fail the sweep. Like actionsPartial it is built entirely inside one repo's worker and
// is never touched by another goroutine.
type prsPartial struct {
	rows       []prRow
	external   []externalRow
	openList   []string
	truncated  bool
	unreadable *unreadableRepo // non-nil = the out-of-installation carve-out fired
}

// sweepPRsRepo is one repo's worth of the `prs` sweep, as a function so it can run in a
// pool worker.
//
// THE CARVE-OUT MOVES INSIDE THE WORKER, AND ONLY THE CARVE-OUT. In the serial form the
// out-of-installation case was a `continue`; a worker has no loop to continue, so it returns
// a partial carrying the unreadable entry and a NIL error, and the merge appends it. The
// predicate (`outOfInstallation`) and the reasoning behind it are unchanged, and every other
// error — 401, rate limit, timeout, parse — is still returned, which under sweepRepos still
// fails the whole run closed with this repo named. Nothing about which errors are tolerated
// changed; only where the decision is expressed.
func sweepPRsRepo(repo string, now time.Time) (prsPartial, error) {
	var part prsPartial
	// repo-level: the list of the repo's open PRs; without it there is no row to degrade.
	prs, truncated, err := fetchOpenPRs(repo)
	if err != nil {
		// A watched repo OUTSIDE this App installation is a per-repo could-not-check,
		// not a dead board: it fails identically on every run, so failing the sweep
		// closed on it costs the coverage the rule exists to protect. Every other
		// error — 401, rate limit, timeout, parse — still fails the whole run closed.
		if outOfInstallation(err) {
			part.unreadable = &unreadableRepo{
				Repo:   repo,
				Reason: "outside this App installation",
			}
			return part, nil
		}
		return prsPartial{}, err // exit 6, repo named — never a partial board
	}
	part.truncated = truncated
	for _, p := range prs {
		// Trust gate: untrusted author → the bounded blessing read; unblessed →
		// quarantine (visible, excluded from the actionable list and the open= set).
		if !deskkit.TrustedAuthor(p.Author.Login) {
			// change-level: this PR's blessing. Unread is not blessed: the row is quarantined
			// with the reason and the sweep goes on.
			blessed, berr := prBlessed(repo, p.Number)
			if berr != nil || !blessed {
				part.external = append(part.external, externalRow{Repo: repo, Number: p.Number, Title: p.Title, Author: p.Author.Login, Unread: trustUnread(repo, p.Number, berr)})
				continue
			}
		}
		pass, pending, fail, unknown := ciState(p)
		row := prRow{
			Repo: repo, Number: p.Number, Title: p.Title, Draft: p.IsDraft,
			HeadSHA: p.HeadRefOid, MergeState: p.MergeStateStatus, Mergeable: p.Mergeable,
			CIPass: pass, CIPending: pending, CIFail: fail, CIUnknown: unknown,
			OpenAge: openAgeOf(p, now),
		}
		// #1652: a zero rollup is ambiguous until probed — never render it bare.
		// A rollup with unreadable (#268) entries is a DIFFERENT absence and is never
		// probed as a zero — CIUnknown already says the CI verdict was not established.
		if pass == 0 && pending == 0 && fail == 0 && unknown == 0 {
			row.CIZero, row.CIZeroDetail = probeZeroCI(repo, p)
		}
		row.AuthoringStamp, row.StampOnly = authoringStampListing(repo, p)
		part.rows = append(part.rows, row)
		part.openList = append(part.openList, fmt.Sprintf("%s#%d", repo, p.Number))
	}
	return part, nil
}

// boardSweepLimit is the pool width the `prs`, `stalled` (both levels) and policy-drift
// sweeps actually run at. It is sweepConcurrency in production and nothing in this binary
// writes it; it is a variable only so a test can run the same verbs at a limit of 1 — the
// serial reference their table and JSON output must match byte for byte
// (TestPooledOutputMatchesSerial).
var boardSweepLimit = sweepConcurrency

func cmdPRs(hdr Header) (*Report, error) {
	hdr.Scope = boardScope() // #359: a sweeping verb states its coverage
	rep := prsReport{Header: hdr, PRs: []prRow{}, External: []externalRow{}}
	now := time.Now()
	var open []string
	var truncatedRepos []string // #400 T2: which repos came back at the cap
	coverage := &repoCoverage{}

	// Bounded-concurrency sweep, the same pool `actions` and `health` already use. Each
	// repo's work runs in one of sweepConcurrency workers and returns its own partial; a
	// repo error fails the whole run, deterministically named (sweep.go). The merge below
	// runs in ROSTER order and the report is re-sorted to a total order after it, so the
	// output is byte-identical to the old serial sweep whatever order the workers finished in.
	repos := deskkit.AllowedRepos()
	partials, err := sweepRepos(repos, boardSweepLimit, func(repo string) (prsPartial, error) {
		return sweepPRsRepo(repo, now)
	})
	if err != nil {
		return nil, err
	}
	for i := range repos {
		p := partials[i]
		if p.unreadable != nil {
			coverage.Unreadable = append(coverage.Unreadable, *p.unreadable)
			continue
		}
		coverage.Read++
		if p.truncated {
			truncatedRepos = append(truncatedRepos, repos[i])
		}
		rep.PRs = append(rep.PRs, p.rows...)
		rep.External = append(rep.External, p.external...)
		open = append(open, p.openList...)
	}
	sort.SliceStable(rep.PRs, func(i, j int) bool {
		if rep.PRs[i].Repo != rep.PRs[j].Repo {
			return rep.PRs[i].Repo < rep.PRs[j].Repo
		}
		return rep.PRs[i].Number > rep.PRs[j].Number
	})
	sortExternal(rep.External)
	rep.Header.PRPopulation = newPRPopulation(truncatedRepos)
	if len(coverage.Unreadable) > 0 {
		rep.Header.RepoCoverage = coverage
	}
	return &Report{value: rep, unread: anyUnread(rep.External), detail: openDetail(open) + externalDetail(rep.External), render: func(w io.Writer) {
		fmt.Fprintf(w, "asOf %s\n", hdr.AsOf)
		renderScopeLine(w, rep.Header.Scope)
		renderCoverageLine(w, rep.Header.RepoCoverage)
		renderPopulationLine(w, rep.Header.PRPopulation)
		fmt.Fprintf(w, "%-11s %-5s %-6s %-10s %-22s %-8s %s\n", "REPO", "PR", "DRAFT", "HEAD", "CI", "OPEN", "TITLE")
		for _, r := range rep.PRs {
			fmt.Fprintf(w, "%-11s #%-4d %-6t %-10s %-22s %-8s %s\n",
				shortRepo(r.Repo), r.Number, r.Draft, short(r.HeadSHA), ciSummary(r.CIPass, r.CIPending, r.CIFail, r.CIUnknown, r.CIZero),
				displayDuration(r.OpenAge), title(r.Title, 46))
			if r.AuthoringStamp != "" {
				fmt.Fprintf(w, "    authoring-stamp: %s\n", r.AuthoringStamp)
				if r.StampOnly != "" {
					fmt.Fprintf(w, "    stamp-only: %s\n", r.StampOnly)
				}
			}
		}
		if len(rep.PRs) == 0 {
			fmt.Fprintln(w, "(no open PRs in the watched set — see the scope line above for what that covers)")
		}
		renderExternal(w, "PR(s)", rep.External)
	}}, nil
}

// ---- actions ----

type actionRow struct {
	Repo         string `json:"repo"`
	Number       int    `json:"number"`
	Title        string `json:"title"`
	Action       string `json:"action"`
	Draft        bool   `json:"draft"`
	CIPass       int    `json:"ciPass"`
	CIPending    int    `json:"ciPending"`
	CIFail       int    `json:"ciFail"`
	CIUnknown    int    `json:"ciUnknown"`
	CIZero       string `json:"ciZero,omitempty"`       // #1652: which zero a 0/0/0 rollup is
	CIZeroDetail string `json:"ciZeroDetail,omitempty"` // absent = not a zero row, never "green"
	RiskClassed  bool   `json:"riskClassed"`
	SecurityPass bool   `json:"securityPass"`
	// HumanGate / HumanGateReason (#241): a machine-readable human-gate declaration on
	// the PR itself. A true here can never coexist with action MERGE-NOW.
	HumanGate       bool   `json:"humanGate,omitempty"`
	HumanGateReason string `json:"humanGateReason,omitempty"`
	Score           int    `json:"score"`
	OwningBrief     string `json:"owningBrief"`
	ApprovedAge     string `json:"approvedAge,omitempty"`
	// OpenAge is how long the PR has been open (#359, temporal axis). Absent when the
	// creation time could not be read.
	OpenAge string `json:"openAge,omitempty"`
	// BaseBranchRed (#295) marks a row whose repo's DEFAULT BRANCH is red. The board
	// annotates, it does not block: deskpost owns the ready-flip gate, and whether a red
	// main should hard-block a flip is the human call left open on #295.
	BaseBranchRed bool   `json:"baseBranchRed,omitempty"`
	Note          string `json:"note"`

	approvedAt time.Time // raw time for accurate decay comparison
	openedAt   time.Time // raw time for the never-reviewed alarm (#359)
}

// tombstone is a PR that left the open set between sweeps (#209). State/Merged carry
// HOW it left (#247): absence proves it is gone, never that it merged. Merged is a
// pointer so the unknown case OMITS it — a consumer making an irreversible decision has
// to handle a missing field and cannot read a zero-value false as "closed unmerged".
type tombstone struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	State  string `json:"state"`
	Merged *bool  `json:"merged,omitempty"`
	Note   string `json:"note"`
}

type actionsReport struct {
	Header
	Rows       []actionRow   `json:"rows"`
	Tombstones []tombstone   `json:"tombstones"`
	External   []externalRow `json:"external"`
}

// ---- gate-score machinery (consuming statusgen's --gate-scores JSON) ----
//
// The `gateScoreRow` shape this consumes is declared in nextup.go — the same
// package already models `statusgen --gate-scores` output there,
// so this file reuses it rather than redeclaring it.

// defaultGateScore is the neutral score assigned to PRs whose owning brief is not in
// the gate-scores output (unowned PRs — register PRs, docs, fix/issue-NN not yet
// claimed by a brief). Zero sorts below every real score (min P2=1000).
const defaultGateScore = 0

// execGateScores returns the raw JSON output of `statusgen --gate-scores`. It checks
// the DESKBOARD_GATE_SCORES_JSON and DESKBOARD_GATE_SCORES_FAIL env vars for test
// fixtures; otherwise it shells out to the real statusgen binary. Package var so
// tests can supply fixtures via env vars without a separate mock.
//
// PORT NOTE (#1016 → here): an earlier version ran `go run <root>/tools/statusgen`.
// That is wrong in this repo twice over — assay's statusgen is at
// ./statusgen, not ./tools/statusgen, and nextup.go's contract is explicit that the
// board runs the PINNED statusgen binary and NEVER `go run`s a local tree. So this
// resolves the binary through the same resolveStatusgen() that `deskboard nextup`
// uses, and invokes it with the same `--gate-scores --root <abs>` argv.
var execGateScores = func() ([]byte, error) {
	if v := os.Getenv("DESKBOARD_GATE_SCORES_JSON"); v != "" {
		return []byte(v), nil
	}
	if fail := os.Getenv("DESKBOARD_GATE_SCORES_FAIL"); fail != "" {
		return nil, fmt.Errorf("statusgen --gate-scores: %s", fail)
	}
	root, err := findRepoRoot()
	if err != nil {
		return nil, fmt.Errorf("statusgen --gate-scores: cannot find repo root: %v", err)
	}
	bin, err := resolveStatusgen()
	if err != nil {
		return nil, fmt.Errorf("statusgen --gate-scores: %v", err)
	}
	cmd := exec.Command(bin, "--gate-scores", "--root", root)
	out, err := deskkit.OutputProcess(cmd)
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("statusgen --gate-scores: %s",
				strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("statusgen --gate-scores: %v", err)
	}
	return out, nil
}

// findRepoRoot returns the git repo root (absolute path).
func findRepoRoot() (string, error) {
	return gitcore.Toplevel(".")
}

// mapBranchToBrief maps a PR branch name to its owning brief ID ("stream/NN") via
// branch-as-claim. It matches known brief IDs by converting
// "stream/NN" to the branch pattern "stream-NN" and looking for that pattern in the
// branch name. Longer patterns are matched first to disambiguate (e.g.
// "stream-name-11" before "name-11"). Returns "" for no match ("unowned").
func mapBranchToBrief(branch string, knownBriefs []string) string {
	if branch == "" {
		return ""
	}
	// Sort by brief ID length descending — longer = more specific match.
	sorted := make([]string, len(knownBriefs))
	copy(sorted, knownBriefs)
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i]) > len(sorted[j])
	})
	for _, briefID := range sorted {
		// Convert "stream/NN" → "stream-NN" for branch-name matching.
		pattern := strings.Replace(briefID, "/", "-", 1)
		if strings.Contains(branch, pattern) {
			return briefID
		}
	}
	return ""
}

// fetchAndMapGateScores runs statusgen --gate-scores and returns a brief→score map.
// On failure it returns an error that the caller wraps as Unverifiable (exit 6).
func fetchAndMapGateScores() (map[string]int, error) {
	raw, err := execGateScores()
	if err != nil {
		return nil, err
	}
	var rows []gateScoreRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("statusgen --gate-scores: unparseable JSON: %v", err)
	}
	m := make(map[string]int, len(rows))
	for _, r := range rows {
		m[r.Brief] = r.Score
		// If multiple rows for the same brief (shouldn't happen), keep the last one.
	}
	return m, nil
}

// actionsPartial is one repo's contribution to the `actions` board: its own action
// rows, its own quarantine (external) rows, the ids it saw OPEN (for tombstoning), and
// the ids that are ACTIONABLE (non-quarantined, for the open= audit set). It is built
// entirely inside one repo's sweep worker and never touched by another goroutine, so the
// concurrent sweep shares no mutable state — the merge happens after the sweep, in a
// deterministic order (see cmdActions).
type actionsPartial struct {
	resolved []resolvedReview
	// The current queue snapshot's repository scalar, never saved in prfacts.
	visibility string

	rows        []actionRow
	external    []externalRow
	currentOpen []string // every open PR id seen (quarantined included) — tombstone input
	openList    []string // actionable ids only — the open= audit set
	truncated   bool     // #400 T2: this repo's open-PR read came back at the --limit cap
}

// merge folds another partial into this one, preserving append order. It is the single
// operation the per-repo → product → full hierarchy is built from: repo partials merge
// into a product-level partial, product partials merge into the full one.
func (p *actionsPartial) merge(o actionsPartial) {
	p.resolved = append(p.resolved, o.resolved...)
	p.rows = append(p.rows, o.rows...)
	p.external = append(p.external, o.external...)
	p.currentOpen = append(p.currentOpen, o.currentOpen...)
	p.openList = append(p.openList, o.openList...)
	p.truncated = p.truncated || o.truncated
}

// prOutcome is one PR's contribution to a repo's actionsPartial: always an id (for the
// tombstone-input set), and EITHER a quarantine row (untrusted, unblessed) OR an action
// row. It is what the per-PR fan-out returns; assembling the partial from the outcomes in
// PR-list order keeps the result byte-identical to the old serial loop.
type prOutcome struct {
	resolved *resolvedReview

	id       string
	external *externalRow
	row      *actionRow
}

type reviewSweepOptions struct {
	qualified    bool
	withFeedback bool
	queue        *deskkit.ReviewQueue // this run's snapshot of the repo, when it is read already
}

// sweepActionsRepo computes one repo's actionsPartial. It is the per-repo unit of work
// the bounded sweep runs concurrently; briefScore, knownBriefs, redBases and now are all
// read-only shared inputs, safe to read from many workers at once.
//
// Within the repo it fans the PER-PR reads out concurrently too (classifyPR under a second
// bounded pool) — that fan-out is what removes the long pole of one PR-heavy repo, and it
// is safe because each PR is classified from independent reads with no shared mutable
// state. The reads now go through the typed Forge seam (no forge subprocess), so concurrent
// reads are bounded by the two worker-pool limits together (repo-level × PR-level), not by
// any global semaphore. A failed read of the repo's queue fails the whole run, naming the repo; a
// failed read about one PR degrades or quarantines that PR (classifyPRFrom).
func sweepActionsRepo(repo string, briefScore map[string]int, knownBriefs []string, redBases map[string]bool, now time.Time, opts ...reviewSweepOptions) (actionsPartial, error) {
	var part actionsPartial
	var mode reviewSweepOptions
	if len(opts) > 0 {
		mode = opts[0]
	}
	// repo-level: fetchReviewQueue lists ALL open PRs for the repo AND their reviews in one
	// read — nothing about the repo can be classified without it, so failing the whole run
	// here is correct (contrast classifyPR below, whose per-change reads are the opposite
	// kind). The reviews it carries replace classifyPR's per-PR review read (N+1 → 1, and
	// the head and its reviews come from one consistent instant); a PR it did not carry in
	// full is read per-item as before.
	queue := mode.queue
	if queue == nil {
		q, err := readReviewQueue(repo)
		if err != nil {
			return actionsPartial{}, err // fail the whole run, name the repo
		}
		queue = q
	}
	prs, queued, truncated := boardQueue(repo, queue, mode.withFeedback)
	part.truncated = truncated
	part.visibility = queue.Visibility
	ciRequired := deskkit.CIRequired(repo)
	// #2421: the previous sweep's per-PR facts for this repo (prfacts.go). Saved only when the
	// whole repo classified, so a failed sweep never replaces good facts with partial ones.
	facts := loadPRFacts(repo)
	facts.qualified = mode.qualified
	outcomes, err := sweepConcurrent(prs, sweepConcurrency, func(p prBase) (prOutcome, error) {
		rv, have := queued[p.Number]
		return classifyPRFrom(repo, p, rv, have, ciRequired, briefScore, knownBriefs, redBases, now, facts)
	})
	if err != nil {
		return actionsPartial{}, err
	}
	facts.save()
	// Assemble the partial in PR-list order (byte-identical to the serial version).
	for _, oc := range outcomes {
		part.currentOpen = append(part.currentOpen, oc.id)
		if oc.external != nil {
			part.external = append(part.external, *oc.external)
			continue
		}
		part.openList = append(part.openList, oc.id)
		if oc.row != nil {
			part.rows = append(part.rows, *oc.row)
			part.resolved = append(part.resolved, *oc.resolved)
		}
	}
	return part, nil
}

// classifyPR does the per-PR reads and classification for one open PR. It is pure of any
// shared mutable state — it returns a prOutcome — so it is safe to run for many PRs at
// once. A read that fails degrades or quarantines this PR, never the sweep.
func classifyPR(repo string, p prBase, ciRequired bool, briefScore map[string]int, knownBriefs []string, redBases map[string]bool, now time.Time) (prOutcome, error) {
	return classifyPRFrom(repo, p, nil, false, ciRequired, briefScore, knownBriefs, redBases, now, nil)
}

// classifyPRFrom is classifyPR with the PR's reviews optionally supplied by the caller's
// snapshot read: haveReviews=true means snapReviews is this PR's COMPLETE review set, read at
// the same instant as p's head, and the per-PR review read is skipped; haveReviews=false
// reads them per-PR (fetchReviews) exactly as classifyPR always has. Everything downstream
// of the review set is the same code either way.
//
// facts (#2421) supplies the previous sweep's per-PR read results for reuse when this PR's
// head, updatedAt, base and check rollup are unchanged; nil reads everything fresh.
//
// Every read in it is about one PR, so a failed one degrades or quarantines that PR. Return no
// error for it: that ends the sweep for every other PR.
func classifyPRFrom(repo string, p prBase, snapReviews []review, haveReviews bool, ciRequired bool, briefScore map[string]int, knownBriefs []string, redBases map[string]bool, now time.Time, facts *prFactStore) (prOutcome, error) {
	id := fmt.Sprintf("%s#%d", repo, p.Number)

	// Trust gate (deskkit/trust.go): untrusted author + no current blessing → quarantine.
	// Quarantined PRs get NO ACTION row and stay out of the open= audit set (they are not
	// on anyone's work list), but keep their id so a prior run's row tombstones cleanly.
	//
	// ONE trust bar on every repo, private or public (ruled in #808): the
	// author bar is `deskkit.TrustedAuthor(p.Author.Login)` — the same predicate
	// `deskpost`'s trustGate applies before posting a verdict — with no stricter branch
	// for a risk-classed (public/internal/unknown) repo. A login the configured roster
	// trusts is a reviewable author everywhere; an unlisted author is still quarantined
	// unless blessed (the manual override below, unchanged).
	//
	// WHY THIS IS SAFE ON A PUBLIC REPO: review-trust is not merge-authority. The layers
	// behind this gate are independent of it and unchanged by this rule — (1) the
	// outward-write gate refuses any write to a repo the operator did not configure into
	// the allowed-repo set; (2) every PR on a public repo is unconditionally risk-classed
	// and needs a `Security-Review: pass` at head before any flip, whatever the diff
	// touches; (3) branch protection and a human merge — a posted verdict is not a merge,
	// and the one desk tool that merges (`deskinbox merge`) takes only the driver's own login and
	// marks what an unlisted author wrote. A widened author set still cannot reach an unlisted repo,
	// still cannot flip past a failing Security-Review, and still cannot merge itself in.
	authorTrusted := deskkit.TrustedAuthor(p.Author.Login)
	if !authorTrusted {
		// change-level: this PR's blessing. Unread is not blessed: the row is quarantined with
		// the reason and the sweep goes on.
		blessed, berr := prBlessed(repo, p.Number)
		if berr != nil || !blessed {
			return prOutcome{id: id, external: &externalRow{Repo: repo, Number: p.Number, Title: p.Title, Author: p.Author.Login, Unread: trustUnread(repo, p.Number, berr)}}, nil
		}
	}

	// Share a complete file observation within this PR's classification, including
	// the zero-CI path-filter probe. The existing fact store still owns cross-sweep
	// reuse and qualified head validation. Failed/partial reads are never memoized.
	var fileSet map[string]bool
	filesRead := false
	changedFiles := func() (map[string]bool, bool, error) {
		if filesRead {
			return fileSet, true, nil
		}
		files, complete, err := facts.changedFiles(repo, p)
		if err == nil && complete {
			fileSet, filesRead = files, true
		}
		return files, complete, err
	}

	// degradeReasons collects the could-not-check reason from every read below that
	// degrades THIS row rather than failing the whole sweep: each is folded into the
	// row's own Note at the end (this brief's task 2/6), so an operator reading the board
	// sees not just THAT a row degraded but WHY — the rendering is the second, independent
	// layer behind the degrade decision itself (see this brief's single-point-of-failure
	// note: the classifier's own choice, and the row text an operator actually reads).
	var degradeReasons []string
	degrade := func(reason string) {
		degradeReasons = append(degradeReasons, reason)
		fmt.Fprintf(os.Stderr, "deskboard: WARNING %s#%d — %s\n", repo, p.Number, reason)
	}

	// change-level: this PR's own reviews. A read failure here is a fact about ONE PR, not
	// the repo, so it degrades to "no verdict established" — reviewState{}'s zero value
	// (ever=false) — rather than failing the sweep. That routes through classify()'s
	// existing !ever arm to NEEDS-REVIEW (never a cleared state), reusing the existing
	// contract instead of a second degrade mechanism.
	var rs reviewState
	var staleGrantNote string
	var laneReviews []review
	reviews, err := snapReviews, error(nil)
	if !haveReviews {
		reviews, err = fetchReviews(repo, p.Number)
	}
	if err != nil {
		degrade(fmt.Sprintf("could not read reviews (%v) — degrading to no verdict "+
			"established rather than failing the sweep", err))
	} else {
		// #3093: the forge can re-anchor an older review's commit_id onto this head. Both
		// reductions decide on the reviews with every grant at head that was submitted
		// BEFORE the head commit's committer date removed (withoutStaleGrants — blocks are
		// never removed); a head date that could not be read removes every grant at head
		// and degrades the row.
		grantReviews, stale, gerr := withoutStaleGrants(repo, p, reviews)
		if gerr != nil {
			degrade(gerr.Error())
		} else if stale > 0 {
			staleGrantNote = fmt.Sprintf(" — ignored %d App grant(s) reported at head %s but submitted before "+
				"its committer date: re-anchored from an older head, they verify nothing here (#3093)",
				stale, short(p.HeadRefOid))
		}
		laneReviews = grantReviews
		rs = reduceReviews(grantReviews, p.HeadRefOid)
		rs = applyBodyEditReverification(rs, grantReviews, p.HeadRefOid, p.Body, p.LastEditedAt)
	}

	// #1652: an empty rollup is ambiguous until probed. The probe runs ONLY on a truly
	// zero rollup (pass==pending==fail==unknown==0) and never errors — every failure is a
	// row-local `unverified`, never a dead board (same contract as branch health). A
	// rollup carrying entries this board could not interpret (#268) is a DIFFERENT
	// absence and is never probed as a zero — ciUnknown already says the CI verdict was
	// not established.
	pass, pending, fail, unknownChecks := ciState(p)
	zeroState, zeroDetail := "", ""
	if pass == 0 && pending == 0 && fail == 0 && unknownChecks == 0 {
		zeroState, zeroDetail = probeZeroCIWithFiles(repo, p, func() (map[string]bool, bool, error) {
			// CI path filters must not inherit the risk scanner's cross-sweep
			// file cache: a base branch can move without a PR update (#2722).
			if p.queueFiles != nil {
				fileSet, filesRead = p.queueFiles, true
				return fileSet, true, nil
			}
			var expected []string
			if facts != nil && facts.qualified {
				expected = []string{p.HeadRefOid}
			}
			files, complete, err := fetchChangedFiles(repo, p.Number, expected...)
			if err == nil && complete {
				fileSet, filesRead = files, true
			}
			return files, complete, err
		})
	}

	in := buildClassifyInput(p, rs, ciRequired, zeroState)
	humanGate, hgReason := in.humanGate, in.humanGateReason

	// Non-commit-resolution re-review: only meaningful for a PR that is BLOCKED at head
	// (a standing CHANGES_REQUESTED, head unchanged) and NOT a suspected forged no-op
	// flip. Probed only then — mirroring the ownFilesChanged fetch below — so ordinary PRs
	// pay no extra API. A finding-relevant non-commit change (resolution label added, or
	// body/title edited) after the last review re-flags the row RE-REVIEW instead of
	// leaving it BLOCKED where the head-sha trigger can never see the fix.
	if rs.blocking && rs.atHead && !rs.suspectNoOp {
		// change-level: the label-timeline probe for this one PR. A read failure here
		// leaves nonCommitResolution unset (false), which keeps the row on the plain
		// `case in.blocking` arm below — already BLOCKED, already the safe side (never
		// this signal's RE-REVIEW, and never a cleared state) — rather than failing the
		// sweep to probe a signal that can only ever WIDEN which rows get re-flagged.
		ncr, ncrNote, ncrErr := detectNonCommitResolution(repo, p, rs.lastReviewAt)
		if ncrErr != nil {
			degrade(fmt.Sprintf("could not read the non-commit-resolution signal (%v) — "+
				"staying BLOCKED rather than probing further", ncrErr))
		} else {
			in.nonCommitResolution = ncr
			in.nonCommitResolutionNote = ncrNote
		}
	}

	// MERGE-CURR needs the PR's own files vs the changes since the reviewed
	// sha; both are fetched only when actually needed (head advanced).
	if rs.ever && !rs.atHead {
		// `!atHead` is TWO different facts wearing one bool, and the compare below is
		// only defined for one of them. sameHead reports not-at-head when the reviewed
		// sha is KNOWN and DIFFERENT from head — the head genuinely advanced, and the
		// compare answers a real question — AND when either sha was never established,
		// which sameHead deliberately folds in ("either side empty is could-not-check,
		// and could-not-check is NOT at head"). In the second case there is no interval
		// to compare, and asking for one used to return Unverifiable from
		// changedFilesBetween, which this loop propagates — so ONE row that could not be
		// pinned exited the WHOLE sweep 6 with an empty stdout and the message `compare
		// needs both base and head`. That is the board-scope fail-close the row-scope
		// degrade next to it exists to avoid (fetchChangedFiles: "complete=false is not
		// an error — the caller degrades CLOSED per-PR … so one enormous PR cannot brick
		// the desk's sweep").
		//
		// It is reachable on any forge and routine on GitLab, which cannot always pin a
		// verdict to a head and says so by leaving CommitID EMPTY rather than stamping
		// the current sha (forge_gitlab.ReviewsAtHead: an approval carries no sha and
		// survives a push unless the project resets approvals, so stamping one that
		// GitLab does not date after that push would manufacture the at-head evidence
		// the flip gate exists to require). The empty
		// sha is therefore the CORRECT reading, not a gap to fill in the backend — it is
		// this consumer that had no arm for it. GitLab reviewer verdicts only became
		// visible to this reduction once the role's expected login resolved per-forge
		// (#1058), which is what first made this branch reachable there at all: before
		// that, no GitLab verdict matched isReviewerBot, `ever` stayed false, and the
		// rows classified NEEDS-REVIEW instead.
		//
		// So an unpinnable sha degrades the ROW the same way a truncated diff does —
		// RE-REVIEW, never the benign MERGE-CURR, because "the PR's own files are
		// unchanged since last review" is a claim no one can make without both endpoints
		// — and the sweep carries on.
		if !shasComparable(rs.lastSHA, p.HeadRefOid) {
			in.ownFilesChanged = true
			degrade(fmt.Sprintf("the benign-merge compare needs the reviewed sha and the PR head "+
				"sha; could not establish %s, so this row degrades to RE-REVIEW rather than "+
				"MERGE-CURR (on GitLab a verdict the forge cannot pin to a head reports no sha by "+
				"design)", unreadableSHAFields(rs.lastSHA, p.HeadRefOid)))
		} else {
			// change-level: this PR's own changed files, for the benign-merge compare. A
			// read failure here is a fact about ONE PR — reuse fetchChangedFiles' own
			// truncation contract (degrade to RE-REVIEW) rather than a second mechanism.
			own, complete, ownErr := changedFiles()
			if ownErr != nil {
				in.ownFilesChanged = true
				degrade(fmt.Sprintf("could not read this PR's own changed files for the "+
					"benign-merge compare (%v) — degrading to RE-REVIEW rather than MERGE-CURR", ownErr))
			} else {
				// change-level: the interval between the reviewed sha and head, for the same
				// compare. Same treatment: a could-not-check for this row, not the repo.
				changed, cmpErr := facts.interval(repo, p, rs.lastSHA)
				if cmpErr != nil {
					in.ownFilesChanged = true
					degrade(fmt.Sprintf("could not compare the reviewed sha to head (%v) — "+
						"degrading to RE-REVIEW rather than MERGE-CURR", cmpErr))
				} else {
					// A truncated own-files set cannot prove the intersection is empty, so it
					// degrades to RE-REVIEW (the safe side) rather than the benign MERGE-CURR.
					in.ownFilesChanged = ownFilesChanged(own, complete, changed)
				}
			}
		}
	}

	// Risk classification feeds review dispatch as well as the FLIP decision.
	// Compute it for every trusted action row, independently of reviews and CI;
	// the ready gate still re-reads its own inputs before authorizing a flip.
	// Resolve the owning brief from the PR body's `Brief:` trailer and read its own
	// gate/risk frontmatter (deskkit.BriefRiskFromBody) — the authoritative owner edge and
	// a risk term. Branch-as-claim is the fallback for a body that names no brief.
	briefRisk := deskkit.BriefRiskFromBody(repo, p.Body)

	riskClassed := false
	riskReason := ""
	// change-level: this PR's changed files, for the risk-path trigger scan. Reuse the
	// EXISTING changed-files degrade shape rather than a second one — a hard read
	// failure gets the same fail-closed treatment the `!complete` case below already
	// gives a truncated diff, because both mean the same thing to this gate: the
	// trigger it exists to catch might be in the part that could not be read.
	files, complete, rcErr := changedFiles()
	if rcErr != nil {
		complete = false
		degrade(fmt.Sprintf("could not read changed files for risk classification (%v) — "+
			"fail closed to risk-classed", rcErr))
	}
	// UNION (only widens); the FIRST term that fires also names the reason the row shows.
	// Public/unknown visibility OR a diff we could not read in full — the trigger
	// we did not see is exactly the one this
	// gate exists to catch — OR a changed path in the trigger set OR the owning brief term
	// (a frontmatter-declared sensitive change, or a DECLARED-but-unreadable brief, fail
	// closed) OR the #587 trailer-absent-App anomaly: a role-App-authored PR with no
	// Brief:/Issue: trailer is a change deskpr cannot produce, so it risk-classes and the
	// board must say so rather than let the flip look clean. A body with no trailer leaves
	// the brief term silent, which is exactly the gap the App term fills.
	switch {
	case deskkit.VisibilityRiskClassed(repo):
		riskClassed, riskReason = true, "public or unknown repository visibility"
	case !complete:
		riskClassed, riskReason = true, "the diff could not be read in full — fail closed"
	case anyRiskPath(repo, files):
		riskClassed, riskReason = true, "touches a security path"
	case briefRisk.RiskClassed:
		riskClassed, riskReason = true, briefRisk.Reason
	case deskkit.TrailerAbsentAppAnomaly(p.Author.Login, []byte(p.Body)):
		riskClassed, riskReason = true, "trailer absent on App-authored PR"
	}

	in.riskClassed = riskClassed
	in.riskReason = riskReason
	in.declarationHold = declarationHold(p, reviews)
	if in.declarationHold == "" {
		// change-level: the pulls this PR's Hold-until line names. One that cannot be read is
		// itself the reason to hold.
		in.declarationHold = holdUntilReason(repo, p.Body)
	}

	action, note := classify(in)
	note += staleGrantNote
	note += reviewflow.BodyEditReverificationNote(rs.bodyEditReverified)
	if len(degradeReasons) > 0 {
		// The row's RENDERED text carries the could-not-check reason(s) that produced the
		// degrade, whether or not the classify() arm it landed on would otherwise have
		// mentioned one — the second, independent layer this brief's single-point-of-failure
		// note asks for: a row that degraded silently is visible as a row that degraded.
		note += " — DEGRADED: " + strings.Join(degradeReasons, "; ")
	}

	// The owning brief is the trailer's; branch-as-claim is the fallback for a body that
	// names none.
	owning := briefRisk.OwningBrief
	if owning == "" {
		owning = mapBranchToBrief(p.HeadRefName, knownBriefs)
	}
	score := defaultGateScore
	if owning != "" {
		score = briefScore[owning]
	}

	// compute approved-age for MERGE-NOW rows (age since the
	// approving review). Zero-value rs.approvedAt → empty string.
	approvedAge := ""
	if action == actMergeNow && !rs.approvedAt.IsZero() {
		approvedAge = formatDuration(now.Sub(rs.approvedAt))
	}

	// #295: annotate (never re-classify) a row whose base branch is red.
	if redBases[repo] {
		note += " — NOTE: " + repo + " default branch is RED; merging stacks onto a broken main"
	}

	openedAt := time.Time{}
	if p.CreatedAt != "" {
		if t, perr := time.Parse(time.RFC3339, p.CreatedAt); perr == nil {
			openedAt = t
		}
	}

	resolved := resolveObservation(p, rs, laneReviews, ciRequired, zeroState, in, score, len(degradeReasons) == 0)
	return prOutcome{id: id, resolved: &resolved, row: &actionRow{
		Repo: repo, Number: p.Number, Title: p.Title, Action: action,
		Draft: p.IsDraft, CIPass: pass, CIPending: pending, CIFail: fail,
		CIUnknown: unknownChecks, CIZero: zeroState, CIZeroDetail: zeroDetail,
		RiskClassed: riskClassed, SecurityPass: rs.securityPass,
		HumanGate: humanGate, HumanGateReason: hgReason,
		Score: score, OwningBrief: owning,
		ApprovedAge: approvedAge, approvedAt: rs.approvedAt,
		OpenAge: openAgeOf(p, now), openedAt: openedAt,
		BaseBranchRed: redBases[repo], Note: note,
	}}, nil
}

// lastSweepCost is the cost of the most recent actions sweep in this process, for the one
// stderr summary line run() prints — set on success and on a floor refusal alike.
var lastSweepCost *sweepCost

// cmdActions runs one metered actions sweep (#2421): the meter is reset and the refuse-floor
// armed for its duration, and a sweep during which the forge reported quota below the floor
// is refused (exit 4, naming the reset time) whether or not the sweep itself completed — a
// board read with requests withheld part-way would look complete, so it is never printed.
func cmdActions(hdr *Header, mergeNowThreshold, unreviewedThreshold time.Duration, opts ...actionsSweepOptions) (*Report, error) {
	boardMeter.begin(rateFloor)
	rep, err := actionsSweep(hdr, mergeNowThreshold, unreviewedThreshold, opts...)
	boardMeter.end()
	cost := boardMeter.snapshot()
	lastSweepCost = &cost
	if cost.FloorBreach != nil {
		return nil, cost.floorError(time.Now())
	}
	if err != nil {
		return nil, err
	}
	pruneBoardCache(time.Now())
	return rep, nil
}

// actionsSweepOptions narrows the sweep for a caller that reads only its rows' actions.
type actionsSweepOptions struct {
	// rowsOnly skips the default-branch health and policy drift probes. Their results go
	// into notes and header fields; neither changes a row's action.
	rowsOnly bool
	// swept is told of each repository as its sweep ends, from that sweep's goroutine.
	swept func(repo string, part actionsPartial, err error)
}

func actionsSweep(hdr *Header, mergeNowThreshold, unreviewedThreshold time.Duration, opts ...actionsSweepOptions) (*Report, error) {
	var opt actionsSweepOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	hdr.Scope = boardScope() // #359: a sweeping verb states its coverage
	rep := actionsReport{Header: *hdr, Rows: []actionRow{}, Tombstones: []tombstone{}, External: []externalRow{}}
	currentOpen := map[string]bool{}
	var openList []string
	now := time.Now()

	// fetch gate scores once, fail closed (exit 6) on error.
	briefScore, err := fetchAndMapGateScores()
	if err != nil {
		return nil, deskkit.Unverifiable("gate-scores unavailable", err)
	}
	// Collect known brief IDs for branch→brief mapping.
	knownBriefs := make([]string, 0, len(briefScore))
	for id := range briefScore {
		knownBriefs = append(knownBriefs, id)
	}

	// Every repo's queue first: its one answer also names the head of the default branch,
	// which the health probe below reads from. A queue that cannot be read fails the run.
	// A caller that wants the rows alone needs no probe, and may have a deadline: there each
	// repo's sweep reads its own queue, so a slow repo keeps no other one back.
	repos := deskkit.AllowedRepos()
	queueOf := make(map[string]*deskkit.ReviewQueue, len(repos))
	if !opt.rowsOnly {
		queues, err := sweepRepos(repos, sweepConcurrency, readReviewQueue)
		if err != nil {
			return nil, err
		}
		for i, repo := range repos {
			queueOf[repo] = queues[i]
		}
	}

	// #295: default-branch health, probed BEFORE the PRs are classified so every row can be
	// annotated with the state of the branch it would merge into. Unlike the PR reads
	// this never fails the run — an unreadable branch yields an `unknown` row (loud,
	// never green), because a failed health probe does not make the PR rows wrong.
	var mainHealth branchHealthReport
	if !opt.rowsOnly {
		mainHealth = assessBranchHealthFrom(queueOf)
	}
	redBases := mainHealth.redRepoSet()

	// Bounded-concurrency sweep (per-repo → product → full). Each repo's work runs in
	// one of sweepConcurrency workers and returns its own partial; a repo error fails the
	// whole run, deterministically named. See sweep.go. #1652's zero-CI probe
	// (0/0/0 rollups) runs per-PR inside classifyPR, which sweepActionsRepo calls.
	partials, err := sweepRepos(repos, sweepConcurrency, func(repo string) (actionsPartial, error) {
		part, err := sweepActionsRepo(repo, briefScore, knownBriefs, redBases, now, reviewSweepOptions{queue: queueOf[repo]})
		if opt.swept != nil {
			opt.swept(repo, part, err)
		}
		return part, err
	})
	if err != nil {
		return nil, err
	}
	// The same live queue responses can carry repository visibility. Reuse only
	// those current-invocation observations; a backend without the scalar still
	// gets the original explicit live metadata probe. No policy check is dropped.
	visibility := make(map[string]string, len(repos))
	for i, repo := range repos {
		visibility[repo] = partials[i].visibility
	}
	var policyAlarm policyDriftAlarm
	if !opt.rowsOnly {
		policyAlarm = assessPolicyDriftFrom(visibility)
	}

	// Merge per-repo partials → product-level → full. The merge order is deterministic
	// (products sorted, repos in roster order within each product), and the full report is
	// re-sorted to a total order below, so the output is byte-identical to the old serial
	// sweep regardless of the order the workers finished in.
	byRepo := make(map[string]actionsPartial, len(repos))
	var truncatedRepos []string // #400 T2: which repos came back at the cap
	for i, repo := range repos {
		byRepo[repo] = partials[i]
		if partials[i].truncated {
			truncatedRepos = append(truncatedRepos, repo)
		}
	}
	prodNames, prodGroups := groupByProduct(repos)
	var full actionsPartial
	for _, pname := range prodNames {
		var prod actionsPartial
		for _, repo := range prodGroups[pname] {
			prod.merge(byRepo[repo])
		}
		full.merge(prod)
	}
	rep.Rows = append(rep.Rows, full.rows...)
	rep.External = append(rep.External, full.external...)
	openList = append(openList, full.openList...)
	for _, id := range full.currentOpen {
		currentOpen[id] = true
	}

	// order by gate score descending, oldest-first tie-break
	// (lowest PR number = oldest). Replaces the prior action-priority sort.
	sort.SliceStable(rep.Rows, func(i, j int) bool {
		if rep.Rows[i].Score != rep.Rows[j].Score {
			return rep.Rows[i].Score > rep.Rows[j].Score
		}
		// Tie-break: oldest-first (PR number ascending).
		if rep.Rows[i].Number != rep.Rows[j].Number {
			return rep.Rows[i].Number < rep.Rows[j].Number
		}
		return rep.Rows[i].Repo < rep.Rows[j].Repo
	})

	// #209 tombstones: any PR a prior deskboard run (within the trailing hour) saw
	// OPEN but which is no longer open (merged/closed) gets a "drop from your list"
	// row, so a desk quoting a stale ready-list is contradicted by the next run.
	rep.Tombstones = tombstonesFor(currentOpen, deskkit.AllowedRepos(), truncatedRepos...)
	sortExternal(rep.External)

	// post-sort MERGE-NOW counts + decay alarm. Approval is perishable — a
	// PR whose latest App review is APPROVED at the current head with CI green is
	// MERGE-NOW, and when its approved-age exceeds the threshold, emit a decay banner
	// (both in the JSON header and as a table line). Read-only surface — no merge act.
	// #400 N7: three states, not two — past the threshold, within it, or UNMEASURABLE
	// (the approving review's submitted_at was absent or unparseable, so approvedAt is
	// the zero time). The third used to fall out of the loop silently.
	mergeNowCount := 0
	var decayPRs []int
	var ageUnknownPRs []int
	for _, r := range rep.Rows {
		if r.Action == actMergeNow {
			mergeNowCount++
			switch {
			case r.approvedAt.IsZero():
				ageUnknownPRs = append(ageUnknownPRs, r.Number)
			case now.Sub(r.approvedAt) > mergeNowThreshold:
				decayPRs = append(decayPRs, r.Number)
			}
		}
	}
	if !opt.rowsOnly {
		rep.Header.MainHealth = &mainHealth
		rep.Header.PolicyDrift = &policyAlarm
	}
	// #400 T2: the population every count below rests on, stated in-band. Set BEFORE the
	// counters so a reader meets the coverage claim before the numbers derived from it.
	rep.Header.PRPopulation = newPRPopulation(truncatedRepos)
	rep.Header.MergeNowCount = mergeNowCount
	rep.Header.MergeNowThreshold = mergeNowThreshold.String()
	if len(decayPRs) > 0 {
		rep.Header.MergeNowDecay = true
		rep.Header.MergeNowDecayPRs = decayPRs
	}
	rep.Header.MergeNowAgeUnknownCount = len(ageUnknownPRs)
	rep.Header.MergeNowAgeUnknownPRs = ageUnknownPRs

	// #359 (temporal axis): a review sweep covers the PRs it sees when it starts and
	// nothing ages an older one back into view — a PR opened before a sweep began can be
	// missed while later ones are reviewed, and nothing brings it back on its own.
	// The board cannot make the sweep backfill, but it CAN stop
	// "never picked up" from looking identical to "picked up and fine": a PR with no
	// reviewer verdict at any head, open past the threshold, gets named.
	//
	// The age itself is a three-state read, not two: past the threshold, within it, or
	// UNMEASURABLE. A row whose createdAt is missing or unparseable used to be skipped
	// outright, which put it back in the silence this alarm exists to break — action
	// NEEDS-REVIEW, blank OPEN column, no line, no counter. It now gets its own lane
	// saying which half is unknown: the verdict is known (there is none), the age is not.
	var unreviewed []string
	var unreviewedRows []actionRow
	var ageUnknown []string
	var ageUnknownRows []actionRow
	for _, r := range rep.Rows {
		if r.Action != actNeedsReview {
			continue
		}
		if r.openedAt.IsZero() {
			ageUnknown = append(ageUnknown, fmt.Sprintf("%s#%d", r.Repo, r.Number))
			ageUnknownRows = append(ageUnknownRows, r)
			continue
		}
		if now.Sub(r.openedAt) > unreviewedThreshold {
			unreviewed = append(unreviewed, fmt.Sprintf("%s#%d", r.Repo, r.Number))
			unreviewedRows = append(unreviewedRows, r)
		}
	}
	rep.Header.UnreviewedThreshold = unreviewedThreshold.String()
	rep.Header.UnreviewedCount = len(unreviewed)
	rep.Header.UnreviewedPRs = unreviewed
	rep.Header.UnreviewedAgeUnknownCount = len(ageUnknown)
	rep.Header.UnreviewedAgeUnknownPRs = ageUnknown

	// #1652: the audit line carries the zero-rollup tally, so a later reader can
	// see the probe RAN and what it found — a silent zero is the defect itself.
	detail := openDetail(openList) + externalDetail(rep.External) + " " + mainHealth.auditDetail() + " " + policyAlarm.auditDetail()
	zeroNever, zeroUnver := 0, 0
	for _, r := range rep.Rows {
		switch r.CIZero {
		case zeroCINeverRan:
			zeroNever++
		case zeroCIUnverified:
			zeroUnver++
		}
	}
	if zeroNever > 0 || zeroUnver > 0 {
		detail += fmt.Sprintf(" zeroCI[checks-never-ran=%d unverified=%d]", zeroNever, zeroUnver)
	}

	// #2421: the sweep's read cost rides in the header. Every read is done by now.
	cost := boardMeter.snapshot()
	rep.Header.Cost = &cost

	return &Report{value: rep, unread: anyUnread(rep.External), detail: detail, render: func(w io.Writer) {
		fmt.Fprintf(w, "asOf %s\n", hdr.AsOf)
		// #295: branch health prints FIRST — above tombstones, decay and MERGE-NOW —
		// because a red default branch outranks a merge onto it. Policy drift (#442
		// finding 1) prints right after: both are board-wide facts about what a merge
		// would land on, ahead of any individual PR row.
		mainHealth.renderAlarms(w)
		policyAlarm.renderAlarms(w)
		for _, t := range rep.Tombstones {
			fmt.Fprintf(w, "%-11s #%-4d %s\n", shortRepo(t.Repo), t.Number, t.Note)
		}
		// decay banner — approval is perishable when main outruns the merge.
		if len(decayPRs) > 0 {
			for _, n := range decayPRs {
				for _, r := range rep.Rows {
					if r.Number == n && r.Action == actMergeNow {
						fmt.Fprintf(w, "DECAY: #%d approved %s ago (>%s threshold) — approval is perishable; merge it or it re-laps\n",
							n, r.ApprovedAge, mergeNowThreshold)
						break
					}
				}
			}
		}
		// #400 N7: the decay alarm's unmeasurable half, named rather than dropped. Same
		// shape as UNREVIEWED-AGE-UNKNOWN below: the verdict is known (APPROVED, merge
		// now), the AGE is not, and a blank APPROVED column reads exactly like "just
		// approved" — the silence the decay alarm exists to break.
		for _, n := range ageUnknownPRs {
			for _, r := range rep.Rows {
				if r.Number == n && r.Action == actMergeNow {
					fmt.Fprintf(w, "DECAY-AGE-UNKNOWN: %s#%d is MERGE-NOW but its approval age could NOT be "+
						"read (the approving review's submitted_at was absent or unparseable) — it cannot be "+
						"cleared against the %s threshold; check how long it has sat before quoting it as fresh\n",
						shortRepo(r.Repo), n, mergeNowThreshold)
					break
				}
			}
		}
		// #359: PRs the sweep has never reviewed, named before the rows. One line per
		// stranded PR, and NOTHING at all when every open PR has been looked at.
		for _, r := range unreviewedRows {
			fmt.Fprintf(w, "UNREVIEWED: %s#%d has been open %s with NO %s verdict at any head (>%s) — "+
				"a sweep starting now will not backfill it; pick it up explicitly\n",
				shortRepo(r.Repo), r.Number, displayDuration(r.OpenAge), reviewerBotDisplay(), unreviewedThreshold)
		}
		// #359: same alarm, unmeasurable half. Named separately so the reader is never
		// told an age the board does not have, and never told nothing at all.
		for _, r := range ageUnknownRows {
			fmt.Fprintf(w, "UNREVIEWED-AGE-UNKNOWN: %s#%d has NO %s verdict at any head and its open age "+
				"could NOT be read (createdAt missing or unparseable) — it cannot be cleared against the "+
				"%s threshold; check it by hand\n",
				shortRepo(r.Repo), r.Number, reviewerBotDisplay(), unreviewedThreshold)
		}
		renderScopeLine(w, rep.Header.Scope)
		renderPopulationLine(w, rep.Header.PRPopulation)
		fmt.Fprintf(w, "%-11s %-5s %-30s %-22s %-6s %-22s %-46s %s\n", "REPO", "PR", "ACTION", "CI", "SCORE", "BRIEF", "TITLE", "NOTE")
		for _, r := range rep.Rows {
			ci := ciSummary(r.CIPass, r.CIPending, r.CIFail, r.CIUnknown, r.CIZero)
			// MERGE-NOW rows carry approved-age in the ACTION column.
			actionDisplay := r.Action
			if r.ApprovedAge != "" && r.Action == actMergeNow {
				actionDisplay = fmt.Sprintf("%s (%s)", r.Action, displayDuration(r.ApprovedAge))
			}
			brief := r.OwningBrief
			if brief == "" {
				brief = "unowned"
			}
			fmt.Fprintf(w, "%-11s #%-4d %-30s %-22s %-6d %-22s %-46s %s\n",
				shortRepo(r.Repo), r.Number, actionDisplay, ci, r.Score, brief, title(r.Title, 46), r.Note)
		}
		if len(rep.Rows) == 0 && len(rep.Tombstones) == 0 {
			fmt.Fprintln(w, "(no open PRs in the watched set — see the scope line above for what that covers)")
		}
		renderExternal(w, "PR(s)", rep.External)
	}}, nil
}

// tombstonesFor reads prior deskboard audit lines (verb prs/actions) within the last
// hour, unions the open sets they recorded, and returns a tombstone for each id no
// longer in currentOpen. Best-effort: an unreadable/corrupt audit file yields no
// tombstones (the advisory layer never fails the board; corruption surfaces elsewhere).
//
// scope is the repo set the caller actually swept to build currentOpen (#489). The
// inference this function makes is "I saw it before and I do not see it now, so it
// merged", and that inference is only sound if the run could see ANYTHING at all: with
// an empty scope, currentOpen is empty for a reason that has nothing to do with the
// PRs, and EVERY remembered id becomes a fabricated merge. Reproduced against a seeded
// ledger: six remembered PRs, six "MERGED — drop from your list" lines, exit 0, while
// all six were open — one of them the PR carrying this fix.
//
// dispatch already refuses a board-wide verb with an empty set before cmdActions runs,
// so in the shipped binary this branch is unreachable. It is kept because the guard and
// the unsound inference live in different files: the inference must be safe on its own
// terms, not because of a check somewhere else that a later caller may not go through.
//
// truncated names the repos of that set whose list was cut: a PR missing from such a list may sit
// past the cut, so its absence infers nothing (#6041).
func tombstonesFor(currentOpen map[string]bool, scope []string, truncated ...string) []tombstone {
	if len(scope) == 0 {
		return nil
	}
	cutoff := time.Now().Add(-time.Hour)
	entries, err := deskkit.SelectEntries(func(l *deskkit.LedgerLine) bool {
		return (string(l.Verb) == "prs" || string(l.Verb) == "actions") && !l.Before(cutoff)
	})
	if err != nil {
		return nil
	}
	priorOpen := map[string]bool{}
	for _, e := range entries {
		if e.Verb != "prs" && e.Verb != "actions" {
			continue
		}
		ts, perr := time.Parse(time.RFC3339, e.TS)
		if perr != nil || ts.Before(cutoff) {
			continue
		}
		for _, id := range parseOpenDetail(e.Detail) {
			priorOpen[id] = true
		}
	}
	var out []tombstone
	for id := range priorOpen {
		if currentOpen[id] {
			continue
		}
		repo, num, ok := splitID(id)
		if !ok || slices.Contains(truncated, repo) {
			continue
		}
		// #247: absence proves the PR left the open set, never HOW. Ask.
		state, merged, detail := fetchPRState(repo, num)
		out = append(out, tombstone{
			Repo: repo, Number: num, State: state, Merged: merged,
			Note: tombstoneNote(state, detail),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Repo != out[j].Repo {
			return out[i].Repo < out[j].Repo
		}
		return out[i].Number > out[j].Number
	})
	return out
}

// ---- reviews ----

type reviewRow struct {
	Author         string `json:"author"`
	State          string `json:"state"`
	CommitID       string `json:"commitId"`
	AtHead         bool   `json:"atHead"`
	IsAppReviewer  bool   `json:"isAppReviewer"`
	SecurityMarker bool   `json:"securityMarker"`
	SubmittedAt    string `json:"submittedAt"`
}

type reviewsReport struct {
	Header
	Repo    string      `json:"repo"`
	Number  int         `json:"number"`
	HeadSHA string      `json:"headSHA"`
	Reviews []reviewRow `json:"reviews"`
}

func cmdReviews(hdr Header, repo string, num int) (*Report, error) {
	// The current head is needed to mark which verdicts land at head.
	prs, truncated, err := fetchOpenPRHeads(repo) // single repo; still GET-only
	if err != nil {
		return nil, err
	}
	head := ""
	for _, p := range prs {
		if p.Number == num {
			head = p.HeadRefOid
		}
	}
	// #400 T2: this verb reads a PR list too, so it states whether that read was complete.
	// It matters here for a specific reason: a truncated list that does not contain `num`
	// leaves `head` EMPTY, and an empty head makes every row's atHead false — "no verdict
	// at head" produced by a read that simply did not reach the PR.
	var truncatedRepos []string
	if truncated {
		truncatedRepos = []string{repo}
	}
	hdr.PRPopulation = newPRPopulation(truncatedRepos)
	reviews, err := fetchReviews(repo, num)
	if err != nil {
		return nil, err
	}
	rep := reviewsReport{Header: hdr, Repo: repo, Number: num, HeadSHA: head, Reviews: []reviewRow{}}
	for _, r := range reviews {
		rep.Reviews = append(rep.Reviews, reviewRow{
			Author:   r.User.Login,
			State:    r.State,
			CommitID: r.CommitID,
			// #400 Q3: the THIRD site of the same comparison, and the one that hand-rolled
			// it. It happened to be equivalent — but the argument of this PR is that "are
			// these two shas the same READ sha" belongs in one place, so that a later edit
			// cannot re-introduce absence-equals-absence on one site while the other two
			// stay right.
			AtHead:         sameHead(r.CommitID, head),
			IsAppReviewer:  isReviewerBot(r.User.Login),
			SecurityMarker: hasSecurityPassLine(r.Body),
			SubmittedAt:    r.SubmittedAt,
		})
	}
	return &Report{value: rep, render: func(w io.Writer) {
		fmt.Fprintf(w, "asOf %s  %s#%d head=%s\n", hdr.AsOf, shortRepo(repo), num, short(head))
		fmt.Fprintf(w, "%-28s %-18s %-10s %-6s %-6s %s\n", "AUTHOR", "STATE", "COMMIT", "HEAD", "APP", "SEC")
		for _, r := range rep.Reviews {
			fmt.Fprintf(w, "%-28s %-18s %-10s %-6t %-6t %t\n",
				r.Author, r.State, short(r.CommitID), r.AtHead, r.IsAppReviewer, r.SecurityMarker)
		}
		if len(rep.Reviews) == 0 {
			fmt.Fprintln(w, "(no reviews)")
		}
		// #400 U2: this verb reads the open-PR list too (for `head`), so a truncated read
		// gets the same human-facing warning `prs`/`actions` already carry — otherwise an
		// empty `head` from a capped, truncated list looks identical to "no verdict at head"
		// on the table path, exactly where a reviewer is reading it.
		renderPopulationLine(w, rep.Header.PRPopulation)
	}}, nil
}

// ---- queue ----

type issueRow struct {
	Repo   string   `json:"repo"`
	Number int      `json:"number"`
	Title  string   `json:"title"`
	URL    string   `json:"url"`
	Labels []string `json:"labels"`
}

type queueReport struct {
	Header
	Issues   []issueRow    `json:"issues"`
	External []externalRow `json:"external"`
}

// issueBlessed is the issue twin of prBlessed (deskkit.IssueTrustQuery), for the
// verify-gate queue: called only for untrusted-author issues, fail closed.
func issueBlessed(repo string, num int) (bool, error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return false, ferr
	}
	tp, err := f.IssueTrustEvents(fr, num)
	if err != nil {
		return false, deskkit.Unverifiable(fmt.Sprintf("cannot read trust events for %s#%d (trust gate)", repo, num), err)
	}
	if !tp.Complete {
		return false, nil
	}
	return deskkit.Blessed(tp.BodyEdited, tp.Events), nil
}

// gateIssue is one row of the verify-gate issue listing (REST /issues). The endpoint
// also returns PRs, distinguished by a non-nil pull_request member.
type gateIssue struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	HTMLURL     string    `json:"html_url"`
	PullRequest *struct{} `json:"pull_request"`
	User        struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

func cmdQueue(hdr Header) (*Report, error) {
	hdr.Scope = boardScope() // #359: a sweeping verb states its coverage
	rep := queueReport{Header: hdr, Issues: []issueRow{}, External: []externalRow{}}
	for _, repo := range deskkit.AllowedRepos() {
		f, fr, ferr := forgeFor(repo)
		if ferr != nil {
			return nil, ferr
		}
		// repo-level: ListOpenIssues returns every OPEN issue (never a change) exhaustively — no page cap
		// hides a verify-gate item past the thirtieth — and the verify-gate filter is applied
		// client-side over the returned labels.
		issues, err := f.ListOpenIssues(fr)
		if err != nil {
			return nil, deskkit.Unverifiable("cannot read verify-gate issues for "+repo, err)
		}
		for _, is := range issues {
			if !hasLabel(is.Labels, verifyGateLabel) {
				continue
			}
			// Trust gate: the summary carries login AND numeric id — both must match the
			// compiled-in identity (TrustedAuthorID, recycled-login defense).
			if !deskkit.TrustedAuthorID(is.Author.Login, is.Author.ID) {
				// change-level: this issue's blessing. Unread is not blessed: the row is
				// quarantined with the reason and the sweep goes on.
				blessed, berr := issueBlessed(repo, is.Number)
				if berr != nil || !blessed {
					rep.External = append(rep.External, externalRow{Repo: repo, Number: is.Number, Title: is.Title, Author: is.Author.Login, Unread: trustUnread(repo, is.Number, berr)})
					continue
				}
			}
			rep.Issues = append(rep.Issues, issueRow{
				Repo: repo, Number: is.Number, Title: is.Title, URL: is.URL, Labels: append([]string(nil), is.Labels...),
			})
		}
	}
	sortExternal(rep.External)
	return &Report{value: rep, unread: anyUnread(rep.External), render: func(w io.Writer) {
		fmt.Fprintf(w, "asOf %s  (label: %s)\n", hdr.AsOf, verifyGateLabel)
		renderScopeLine(w, rep.Header.Scope)
		fmt.Fprintf(w, "%-11s %-6s %s\n", "REPO", "ISSUE", "TITLE")
		for _, is := range rep.Issues {
			fmt.Fprintf(w, "%-11s #%-5d %s\n", shortRepo(is.Repo), is.Number, title(is.Title, 60))
		}
		if len(rep.Issues) == 0 {
			fmt.Fprintln(w, "(no verify-gate issues in the watched set — see the scope line above)")
		}
		renderExternal(w, "issue(s)", rep.External)
	}}, nil
}

// ---- diff ----

type diffReport struct {
	Header
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Diff   string `json:"diff"`
}

func cmdDiff(hdr Header, repo string, num int) (*Report, error) {
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, ferr
	}
	out, err := f.ChangeDiff(fr, num)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot read diff for %s#%d", repo, num), err)
	}
	rep := diffReport{Header: hdr, Repo: repo, Number: num, Diff: out}
	return &Report{value: rep, render: func(w io.Writer) {
		fmt.Fprintf(w, "asOf %s  %s#%d\n", hdr.AsOf, shortRepo(repo), num)
		io.WriteString(w, rep.Diff)
		if !strings.HasSuffix(rep.Diff, "\n") {
			fmt.Fprintln(w)
		}
	}}, nil
}

// ---- files ----

type filesReport struct {
	Header
	Repo    string   `json:"repo"`
	Number  int      `json:"number"`
	Path    string   `json:"path,omitempty"`
	Files   []string `json:"files,omitempty"`
	Content string   `json:"content,omitempty"`
	// Truncated is true when fewer entries were read than GitHub reports for the PR —
	// a reviewer reading this list must know it is not the whole diff.
	Truncated bool `json:"truncated,omitempty"`
}

func cmdFiles(hdr Header, repo string, num int, path string) (*Report, error) {
	rep := filesReport{Header: hdr, Repo: repo, Number: num, Path: path}
	if path == "" {
		files, complete, err := fetchChangedFiles(repo, num)
		if err != nil {
			return nil, err
		}
		rep.Truncated = !complete
		for f := range files {
			rep.Files = append(rep.Files, f)
		}
		sort.Strings(rep.Files)
		return &Report{value: rep, render: func(w io.Writer) {
			fmt.Fprintf(w, "asOf %s  %s#%d changed files:\n", hdr.AsOf, shortRepo(repo), num)
			for _, f := range rep.Files {
				fmt.Fprintln(w, f)
			}
			if len(rep.Files) == 0 {
				fmt.Fprintln(w, "(no changed files)")
			}
			if rep.Truncated {
				fmt.Fprintln(w, "WARNING: this list is TRUNCATED — fewer entries than GitHub reports for the PR")
			}
		}}, nil
	}

	// Specific file: read its contents at the PR head (GET-only contents API).
	// #400 U1: this branch resolves the head via the same open-PR-list read `reviews`
	// makes, so it owes the same population statement — an absent `prPopulation` here
	// would read as "this verb never looked", which is false on exactly this path.
	head, truncated, err := headOfPR(repo, num)
	var truncatedRepos []string
	if truncated {
		truncatedRepos = []string{repo}
	}
	rep.Header.PRPopulation = newPRPopulation(truncatedRepos)
	if err != nil {
		return nil, err
	}
	f, fr, ferr := forgeFor(repo)
	if ferr != nil {
		return nil, ferr
	}
	fc, err := f.ReadFile(fr, deskkit.ReadFileInput{File: path, Ref: head})
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot read %s at %s#%d", path, repo, num), err)
	}
	rep.Content = string(fc.Content)
	return &Report{value: rep, render: func(w io.Writer) {
		fmt.Fprintf(w, "asOf %s  %s#%d %s @ %s\n", hdr.AsOf, shortRepo(repo), num, path, short(head))
		io.WriteString(w, rep.Content)
		if !strings.HasSuffix(rep.Content, "\n") {
			fmt.Fprintln(w)
		}
		renderPopulationLine(w, rep.Header.PRPopulation)
	}}, nil
}

// headOfPR resolves a PR's current head sha (open PRs only; a closed/merged PR is not
// a reviewer read target and returns exit 6). The bool return states whether the open-PR
// list this read rests on was truncated at its ceiling (#400 U1) — the caller reads a
// PR list here exactly as `reviews`/`prs`/`actions` do, and owes the same population
// statement rather than leaving it silently unset on this one path.
func headOfPR(repo string, num int) (string, bool, error) {
	prs, truncated, err := fetchOpenPRHeads(repo)
	if err != nil {
		return "", truncated, err
	}
	for _, p := range prs {
		if p.Number == num {
			return p.HeadRefOid, truncated, nil
		}
	}
	// #400 T2: absence from a TRUNCATED list proves nothing about the PR. "Not an open PR"
	// is a statement about the world; over a capped read it is a statement about the page
	// we happened to get. Both are exit 6, but they must not say the same thing.
	if truncated {
		return "", truncated, deskkit.Unverifiable(fmt.Sprintf(
			"cannot tell whether %s#%d is open: %s has more open PRs than the %d that one read takes, "+
				"so the list is TRUNCATED and this PR may simply be past the cut (medici-finance/assay#6041)", repo, num, repo, len(prs)), nil)
	}
	return "", truncated, deskkit.Unverifiable(fmt.Sprintf("%s#%d is not an open PR", repo, num), nil)
}

// ---------------------------------------------------------------------------
// small helpers
// ---------------------------------------------------------------------------

// openAgeOf is how long a PR has been open, "" when createdAt is missing or unparseable
// (an unknown age is reported as absent, never as zero — a zero age reads as "just
// opened", which is the fail-open answer here).
func openAgeOf(p prBase, now time.Time) string {
	if p.CreatedAt == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, p.CreatedAt)
	if err != nil {
		return ""
	}
	return formatDuration(now.Sub(t))
}

// ciSummary renders the CI counters, folding in both absence axes: `?unk` for
// rollup entries this board could not interpret (#268), on top of ciColumn's
// zero-rollup naming (#1652) — a healthy, non-zero rollup renders exactly as
// before, so neither axis costs anything on an ordinary board.
func ciSummary(pass, pending, fail, unknown int, zero string) string {
	s := ciColumn(pass, pending, fail, zero)
	if unknown > 0 {
		s += fmt.Sprintf(" %d?unk", unknown)
	}
	return s
}

// hasLabel reports whether names contains label (exact match).
func hasLabel(names []string, label string) bool {
	for _, n := range names {
		if n == label {
			return true
		}
	}
	return false
}

func intersects(a, b map[string]bool) bool {
	if b == nil {
		return true // unknown ⇒ assume changed (forces RE-REVIEW — the safe side)
	}
	for f := range a {
		if b[f] {
			return true
		}
	}
	return false
}

// ownFilesChanged decides the MERGE-CURR / RE-REVIEW question: did the PR's OWN files
// change between the reviewed sha and the current head?
//
// `complete` is the load-bearing half and the reason this is a named function rather than
// one line inside cmdActions' loop (#400, same move as buildClassifyInput). A truncated
// own-files read cannot prove the intersection is EMPTY — measured on tracker#1618, `--json
// files` returned an alphabetical 100-entry window of 652 — so an incomplete read degrades
// to RE-REVIEW rather than the benign MERGE-CURR, whose note says "PR's own files unchanged
// since last review". That sentence over a partial read is a confident claim about files
// nobody listed. Inline, nothing could reach it: dropping `!complete` left the whole suite
// green.
func ownFilesChanged(own map[string]bool, complete bool, changed map[string]bool) bool {
	if !complete {
		return true
	}
	return intersects(own, changed)
}

func openDetail(ids []string) string {
	sort.Strings(ids)
	return "open=" + strings.Join(ids, " ")
}

func parseOpenDetail(detail string) []string {
	const p = "open="
	i := strings.Index(detail, p)
	if i < 0 {
		return nil
	}
	rest := strings.TrimSpace(detail[i+len(p):])
	if rest == "" {
		return nil
	}
	return strings.Fields(rest)
}

func splitID(id string) (repo string, num int, ok bool) {
	i := strings.LastIndex(id, "#")
	if i < 0 {
		return "", 0, false
	}
	var n int
	if _, err := fmt.Sscanf(id[i+1:], "%d", &n); err != nil {
		return "", 0, false
	}
	return id[:i], n, true
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// shortRepo renders a repo slug as the short label the boards print. It is a thin
// reading of the ONE shared deskkit resolver (deskkit.RepoShortLabel) so deskboard
// and issueboard render through a single mechanism: a GENERIC compiled default
// (short = the repo's last path segment) plus the adopter's ASSAY_REPO_ALIASES
// override, where the house short names now live instead of a switch compiled into
// this tree.
//
// The labels must be INJECTIVE over the census: two repos rendering the same string is
// not cosmetic on a board whose whole purpose is telling a human which repo an item is
// in. Collisions under the generic default are the alias config's job to resolve, and
// TestShortRepoLabelsAreInjective pins the property over the configured set.
func shortRepo(s string) string {
	return deskkit.RepoShortLabel(s)
}

func trunc(s string, n int) string {
	if len([]rune(s)) > n {
		r := []rune(s)
		return string(r[:n-1]) + "…"
	}
	return s
}

// formatDuration returns a Go-parseable duration string for d, rounded to the minute
// (or second if under a minute). Returns "" if d is zero. The standard Go duration
// format is used so callers can time.ParseDuration the result.
func formatDuration(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d < time.Minute {
		return d.Round(time.Second).String()
	}
	return d.Round(time.Minute).String()
}

// displayDuration strips trailing zero units from a Go duration string for compact
// table display (e.g. "5m0s" → "5m", "1h23m0s" → "1h23m", "2h0m0s" → "2h").
// It only strips "0s" when it follows "m" (Xm0s → Xm), and only strips "0m" when
// it follows "h" (Xh0m → Xh), so it never mangles the "0" inside "10m"/"20m"/"40s".
func displayDuration(s string) string {
	if strings.HasSuffix(s, "m0s") {
		s = s[:len(s)-2]
	}
	if strings.HasSuffix(s, "h0m") {
		s = s[:len(s)-2]
	}
	return s
}

// inert renders public-origin text (titles, author strings) as quoted terminal-safe
// data — control characters, ANSI escapes, and quotes are escaped — so quarantine
// output is DATA, never an instruction channel.
func inert(s string, n int) string {
	return strconv.Quote(trunc(s, n))
}

// title renders a public-origin title into an ACTIONABLE lane: control characters and
// ANSI escapes are stripped first, then it is truncated to n columns. Stripping before
// truncating is required both ways round — an escape sequence must not survive, and it
// must not consume display columns it never occupies. The quarantine lanes keep inert()
// instead, which QUOTES the payload so an injection attempt stays visible as evidence.
func title(s string, n int) string {
	return trunc(deskkit.StripControl(s), n)
}

// ---- policydrift ----
//
// The desk decides risk-classification from a COMPILED-IN visibility value
// (deskkit/config.go), never a live API read: a gate whose decision needs the network
// is a gate that fails when the network does, and the whole allowed-repo set is
// compiled in for the same reason. The price of a hand-maintained value is that it can
// go stale — which is the drift anti-pattern verbatim, a parallel list drifting until it silently
// disabled a gate. This subcommand is the antidote: it reads each allowed repo's real
// visibility (GET-only) and FAILS LOUD (exit 6) on any disagreement, so the drift is
// discovered by a check rather than by an unreviewed public PR.

type visibilityRow struct {
	Repo       string `json:"repo"`
	CompiledIn string `json:"compiledIn"`
	Observed   string `json:"observed"`
	RiskClass  bool   `json:"riskClassedByVisibility"`
}

type policyDriftReport struct {
	Header
	Repos []visibilityRow `json:"repos"`
	Drift []string        `json:"drift"`
}

func cmdPolicyDrift(hdr Header) (*Report, error) {
	hdr.Scope = boardScope() // #359: a sweeping verb states its coverage
	observed := make(map[string]string, len(deskkit.AllowedRepos()))
	rep := policyDriftReport{Header: hdr, Repos: []visibilityRow{}, Drift: []string{}}

	for _, repo := range deskkit.AllowedRepos() {
		f, fr, ferr := forgeFor(repo)
		if ferr != nil {
			return nil, ferr
		}
		vis, err := f.RepoVisibility(fr)
		if err != nil {
			// a repo we could not read is NOT a pass. Fail the whole run. RepoVisibility already
			// refuses an empty/absent visibility (could-not-check), the case the raw read guarded.
			return nil, deskkit.Unverifiable("cannot read repo metadata for "+repo, err)
		}
		observed[repo] = vis
		rep.Repos = append(rep.Repos, visibilityRow{
			Repo:       repo,
			CompiledIn: deskkit.RepoVisibility(repo).String(),
			Observed:   vis,
			RiskClass:  deskkit.VisibilityRiskClassed(repo),
		})
	}

	rep.Drift = deskkit.VisibilityDrift(observed)
	if len(rep.Drift) > 0 {
		return nil, deskkit.Unverifiable("repo visibility policy DRIFT — the compiled-in table no longer "+
			"matches GitHub; the risk-class gate is deciding on stale facts:\n  "+
			strings.Join(rep.Drift, "\n  "), nil)
	}

	return &Report{value: rep, detail: fmt.Sprintf("policydrift ok (%d repos)", len(rep.Repos)),
		render: func(w io.Writer) {
			fmt.Fprintf(w, "asOf %s\n", hdr.AsOf)
			fmt.Fprintf(w, "%-38s %-11s %-11s %s\n", "REPO", "COMPILED-IN", "OBSERVED", "RISK-CLASSED")
			for _, r := range rep.Repos {
				fmt.Fprintf(w, "%-38s %-11s %-11s %t\n", r.Repo, r.CompiledIn, r.Observed, r.RiskClass)
			}
			fmt.Fprintln(w, "no drift — compiled-in visibility matches GitHub")
			renderScopeLine(w, rep.Header.Scope)
		}}, nil
}

// ---- policydrift, riding on `actions` (an internal hardening review) ----
//
// cmdPolicyDrift above is the fail-closed GATE: a human (or a script) has to type
// `deskboard policydrift`, and it exits 6 the moment the compiled-in table disagrees with
// GitHub. The internal review found nothing periodic ever typed it — no workflow, no loop, no
// cron — which is exactly the "control fires when a human remembers, and never otherwise"
// gap that produced the drift anti-pattern incident this check exists to catch. assessPolicyDrift is the
// always-on companion: it rides the Header the same way assessBranchHealth (#295) rides
// `actions`, so every ordinary board read carries the signal without anyone having to ask
// for it separately.
//
// It deliberately does NOT fail the run. `actions` is the desk's primary read — the PR
// sweep that every review/verify loop iteration consumes — and turning one repo's
// unreadable metadata into a dead board is the same false economy #295's doc comment
// already rejected for branch health. A repo whose visibility could not be read is simply
// left out of the `observed` map; VisibilityDrift then reports it "NOT OBSERVED" (an
// unchecked repo is drift, never a pass — see config.go), so the loud failure still
// happens, just as a Drift entry instead of a killed run. The fail-closed exit-6 gate is
// still there for whoever wants it: `deskboard policydrift`.
type policyDriftAlarm struct {
	Scope []string `json:"scope"`
	Drift []string `json:"drift,omitempty"`
}

// visibilityObservation is one repo's contribution to the drift probe: the visibility the
// forge reported, and whether it was read at all. It is built entirely inside that repo's
// sweep worker and touched by no other goroutine, so the concurrent probe shares no mutable
// state — the `observed` map is assembled after the sweep, in roster order.
type visibilityObservation struct {
	repo     string
	vis      string
	observed bool
}

// assessPolicyDrift probes every allowed repo's real visibility (GET-only) and compares it
// to the compiled-in table, exactly like cmdPolicyDrift, but never returns an error — see
// the doc comment above.
//
// IT RUNS ON THE POOL, AND IT IS THE ONE CALLER THAT IS NOT FAIL-CLOSED. This probe rides
// inside `actions`, the desk's primary read and by a wide margin its most-invoked verb, so
// its per-repo reads used to be a serial chain running alongside a six-wide pool that was
// idle for the duration. It now uses the same pool. The FAIL-CLOSED rule sweepRepos enforces
// for every other caller is deliberately not reached here: the worker returns a nil error for
// every outcome, because an unreadable repo must be left OUT of `observed` — where
// VisibilityDrift reports it NOT OBSERVED, which is drift and therefore loud — rather than
// killing the board. That is the same judgement #295's branch-health probe already makes, and
// it is stated here rather than inferred from the absence of an error return.
func assessPolicyDrift() policyDriftAlarm {
	return assessPolicyDriftFrom(nil)
}

// assessPolicyDriftFrom accepts only the current invocation's queue observations.
// Standalone policydrift and unavailable/unknown snapshot values keep the same
// explicit metadata read and NOT OBSERVED failure behavior as before.
func assessPolicyDriftFrom(snapshot map[string]string) policyDriftAlarm {
	scope := deskkit.AllowedRepos()
	alarm := policyDriftAlarm{Scope: scope}

	// Never errors, by construction: every arm below returns a nil error, so the pool's
	// fail-closed path is unreachable from here and the discarded error cannot hide one.
	obs, _ := sweepRepos(scope, boardSweepLimit, func(repo string) (visibilityObservation, error) {
		switch vis := snapshot[repo]; vis {
		case "public", "private", "internal":
			return visibilityObservation{repo: repo, vis: vis, observed: true}, nil
		}
		f, fr, ferr := forgeFor(repo)
		if ferr != nil {
			return visibilityObservation{repo: repo}, nil // unobserved → reported NOT OBSERVED
		}
		vis, err := f.RepoVisibility(fr)
		if err != nil {
			// could-not-read (incl. empty/absent visibility) is unobserved, not a guessed pass
			return visibilityObservation{repo: repo}, nil
		}
		return visibilityObservation{repo: repo, vis: vis, observed: true}, nil
	})

	// Merge in roster order. sweepRepos returns results in INPUT order, so this map is
	// built identically however the workers finished.
	observed := make(map[string]string, len(scope))
	for _, o := range obs {
		if o.observed {
			observed[o.repo] = o.vis
		}
	}

	alarm.Drift = deskkit.VisibilityDrift(observed)
	return alarm
}

// renderAlarms writes the POLICY-DRIFT line(s), if any, followed by the always-printed
// summary — same shape as branchHealthReport.renderAlarms, so a healthy board stays one
// line and an unhealthy one cannot be silent.
func (a policyDriftAlarm) renderAlarms(w io.Writer) {
	for _, d := range a.Drift {
		fmt.Fprintf(w, "POLICY-DRIFT: %s — compiled-in visibility table is stale; "+
			"the risk-class gate may be deciding on wrong facts\n", d)
	}
	fmt.Fprintln(w, a.summaryLine())
}

func (a policyDriftAlarm) summaryLine() string {
	return fmt.Sprintf("policy-drift: %d drifted — scope: %d repo(s)", len(a.Drift), len(a.Scope))
}

// auditDetail records the verdict in the audit line, mirroring branchHealthReport's.
func (a policyDriftAlarm) auditDetail() string {
	if len(a.Drift) == 0 {
		return fmt.Sprintf("policyDrift clean scope=%d", len(a.Scope))
	}
	return fmt.Sprintf("policyDrift DRIFT=%d scope=%d", len(a.Drift), len(a.Scope))
}

// blessAuthorityName renders the configured blessing authority for a human-facing
// line. With the roster unconfigured there IS no authority, and the message says so
// rather than naming nobody — an unconfigured gate must read as refused, never as
// quiet.
func blessAuthorityName() string {
	if l := deskkit.BlessAuthorityLogin(); l != "" {
		return l
	}
	return "the (UNCONFIGURED) blessing authority"
}

func (in classifyInput) flow() reviewflow.ClassifyInput {
	return reviewflow.ClassifyInput{
		Ever:                    in.ever,
		AtHead:                  in.atHead,
		Blocking:                in.blocking,
		ApprovedAtHead:          in.approvedAtHead,
		Draft:                   in.draft,
		Pass:                    in.pass,
		Pending:                 in.pending,
		Fail:                    in.fail,
		OwnFilesChanged:         in.ownFilesChanged,
		RiskClassed:             in.riskClassed,
		RiskReason:              in.riskReason,
		SecurityPass:            in.securityPass,
		CiGreen:                 in.ciGreen,
		MergeConflict:           in.mergeConflict,
		MergePolicyBlocked:      in.mergePolicyBlocked,
		MergeableRaw:            in.mergeableRaw,
		MergeStateUnknown:       in.mergeStateUnknown,
		MergeBehind:             in.mergeBehind,
		MergeStateRaw:           in.mergeStateRaw,
		CiUnknown:               in.ciUnknown,
		HumanGate:               in.humanGate,
		HumanGateReason:         in.humanGateReason,
		ZeroCI:                  in.zeroCI,
		SuspectNoOp:             in.suspectNoOp,
		ExternalPrereqDeclared:  in.externalPrereqDeclared,
		NonCommitResolution:     in.nonCommitResolution,
		NonCommitResolutionNote: in.nonCommitResolutionNote,
		DeclarationHold:         in.declarationHold,
	}
}
