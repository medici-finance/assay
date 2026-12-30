package main

// dispatch.go — the cross-repo DISPATCH queue (#321).
//
// `deskboard dispatch` (aliases: todo, next, next-up) answers the question the
// misleadingly-named `awaiting`/`nextup` verb does NOT: what work can a dispatcher
// START right now? It runs the PINNED statusgen's `--next-up` emitter once per
// configured root, reading the SAME Next-up selection statusgen's STATUS.md board
// uses — briefs at `todo`/`in-progress`, eligible, UNCLAIMED (no open-branch
// claim), per-stream + span-of-control capped — and merges the rows into one
// repo-attributed queue.
//
// It is the mirror image of cmdAwaiting (nextup.go), and shares its two hard
// constraints:
//
//  1. FAIL-CLOSED. Any root error — unreadable root, missing statusgen, a non-zero
//     statusgen exit, unparseable JSON, or a root whose rows claim a repo it was
//     not configured under — aborts the whole run naming the root. A partial
//     dispatch board is worse than none: a short queue reads as "nothing to
//     start", and a dispatcher acts on that.
//
//  2. The PINNED BINARY, never the frozen in-repo tree — the same `statusgen`
//     resolveStatusgen() finds for `awaiting`. `--next-up` is a newer statusgen
//     flag; against a pinned release that predates it, gateScoresForRoot's sibling
//     nextUpForRoot fails closed with statusgen's own "flag provided but not
//     defined" on stderr, which is the honest signal to cut/​install a newer pin.
//
// The ONE population difference from `awaiting` is the entire point: `awaiting`
// returns FINISHED work (implemented/verified) and `dispatch` returns STARTABLE
// work (todo/in-progress), and the two sets are close to disjoint. Dispatching from
// `awaiting` sends workers at work that is already done (#321).
//
// Honest about caps (brief requirement 3): the report carries the aggregate
// held-back decomposition (N by per-stream caps, M by the span cap) and the
// claim-filtering state per root, so an empty queue is DISTINGUISHABLE from a
// throttled or a degraded one — never a bare "0 / drained".

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// dispatchView is the shape `statusgen --next-up` emits per root (mirrors the
// statusgen-side struct of the same name). The held-back counts travel WITH the
// rows so an empty `rows` is never bare in statusgen's own queue.
type dispatchView struct {
	Handoffs          []dispatchHandoff  `json:"handoffs,omitempty"`
	Repo              string             `json:"repo"`
	Rows              []statusgenDispRow `json:"rows"`
	Eligible          int                `json:"eligible"`
	Shown             int                `json:"shown"`
	Span              int                `json:"span"`
	HeldByStreamCap   int                `json:"heldByStreamCap"`
	HeldBySpan        int                `json:"heldBySpan"`
	HeldByDriveCap    int                `json:"heldByDriveCap"`
	ClaimsKnown       bool               `json:"claimsKnown"`
	ClaimsReason      string             `json:"claimsReason"`
	MergesReason      string             `json:"mergesReason"` // why the merged pull requests were not read
	SerializedUnknown []string           `json:"serializedUnknown"`
	MeasuresGated     []string           `json:"measuresGated"`
	MeasuresUnknown   []string           `json:"measuresUnknown"`
	// Drive worker-pool floor (statusgen drives phase 3). Absent (zero) from a
	// statusgen that predates it, or when no drive is active — the aggregate floor
	// below then does not apply to that root.
	DriveWorkerCap       int    `json:"driveWorkerCap"`
	DriveInFlight        int    `json:"driveInFlight"`
	HeldByDriveWorkerCap int    `json:"heldByDriveWorkerCap"`
	DriveWorkerUnknown   string `json:"driveWorkerUnknown"`
}

// statusgenDispRow is one row of `statusgen --next-up` before repo re-attribution.
type statusgenDispRow struct {
	ReceiptDigest string `json:"receiptDigest,omitempty"`
	Brief         string `json:"brief"`
	Stream        string `json:"stream"`
	Status        string `json:"status"`
	Score         int    `json:"score"`
	BlockedCount  int    `json:"blockedCount"`
	Repo          string `json:"repo"`
	CriticalArm   string `json:"criticalArm"`
	DriveSlug     string `json:"driveSlug"`
}

// dispatchRow is one merged, repo-attributed row of the cross-repo dispatch queue.
type dispatchRow struct {
	ReceiptDigest string `json:"receiptDigest,omitempty"`
	Repo          string `json:"repo"`
	Root          string `json:"root"`
	Brief         string `json:"brief"`
	Stream        string `json:"stream"`
	Status        string `json:"status"`
	Score         int    `json:"score"`
	BlockedCount  int    `json:"blockedCount"`
	CriticalArm   string `json:"criticalArm,omitempty"`
	DriveSlug     string `json:"driveSlug,omitempty"`
	// ExecTier is the brief's `exec-tier:` as the admission filter read it, "" when the
	// brief declares none or was not read (admission.go).
	ExecTier string `json:"execTier,omitempty"`
}

// dispatchDegraded names a root whose claims could not be read. Its rows are left out, because
// somebody may have begun any of them.
type dispatchDegraded struct {
	Repo   string `json:"repo"`
	Root   string `json:"root"`
	Reason string `json:"reason"`
}

const (
	populationDispatch = "dispatch"
	dispatchNote       = "briefs at todo/in-progress that are eligible and UNCLAIMED — the queue a " +
		"dispatcher can START from. This is the mirror of `awaiting`: `awaiting` is the " +
		"implemented/verified verification backlog (finished work), `dispatch` is startable work, " +
		"and the two sets are close to disjoint (#321)."
)

// Handoffs describe dependency edges, including those outside the capped queue.
// Only Rows is a list of work to offer. Pickup rechecks every receipt.
type dispatchHandoff struct {
	Repo     string `json:"repo,omitempty"`
	Producer string `json:"producer"`
	Consumer string `json:"consumer"`
	Needs    string `json:"needs,omitempty"`
	Contract string `json:"contract"`
	State    string `json:"state"`
	Hold     string `json:"hold,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Landing  string `json:"landing_commit,omitempty"`
	Result   string `json:"result,omitempty"`
	Next     string `json:"next,omitempty"`
}

type dispatchReport struct {
	Handoffs []dispatchHandoff `json:"handoffs,omitempty"`
	Header
	// Population / PopulationStatuses / PopulationNote state WHICH set these rows
	// are, in-band, on every run — the same anti-conflation discipline cmdAwaiting
	// carries. VerbUsed records which spelling reached this report.
	Population         string   `json:"population"`
	PopulationStatuses []string `json:"populationStatuses"`
	PopulationNote     string   `json:"populationNote"`
	VerbUsed           string   `json:"verbUsed"`
	// Roots is every root that was READ, carrying the RESOLVED absolute path — so a
	// repo with zero dispatchable briefs and a repo never read are distinguishable.
	Roots []deskkit.RootConfig `json:"roots"`
	// StatusgenPinned / StatusgenVersion / StatusgenSkew mirror the awaiting report:
	// the pin from .assay-versions, the version the binary reports, and whether they
	// differ. StatusgenPinRepo is which root supplied the pin.
	StatusgenPinned  string `json:"statusgenPinned"`
	StatusgenPinRepo string `json:"statusgenPinRepo"`
	StatusgenVersion string `json:"statusgenVersion"`
	StatusgenSkew    bool   `json:"statusgenSkew"`
	// Aggregate held-back decomposition, summed across every root. shown is
	// len(Rows); the three Held* counts explain the eligible briefs NOT shown, so an
	// empty queue is never mistaken for a drained one.
	Eligible        int `json:"eligible"`
	Shown           int `json:"shown"`
	HeldByStreamCap int `json:"heldByStreamCap"`
	HeldBySpan      int `json:"heldBySpan"`
	HeldByDriveCap  int `json:"heldByDriveCap"`
	// Drive worker-pool floor, applied ACROSS roots. statusgen bounds each root's
	// drive rows by its own in-flight drive work; the worker pool is shared, so the
	// merge re-applies the SAME cap (read from statusgen's JSON, never restated
	// here) against the SUM of in-flight drive work over every root. DriveWorkerCap
	// is the tightest cap any root reported (0 = no root had an active drive, floor
	// off); DriveInFlight the summed in-flight drive work; HeldByDriveWorkerCap the
	// drive rows withheld per root plus by this aggregate pass. DriveWorkerUnknown
	// names roots whose in-flight drive work could not be counted — while any is
	// named, NO drive row is offered (could-not-check, fail closed).
	DriveWorkerCap       int                `json:"driveWorkerCap,omitempty"`
	DriveInFlight        int                `json:"driveInFlight,omitempty"`
	HeldByDriveWorkerCap int                `json:"heldByDriveWorkerCap,omitempty"`
	DriveWorkerUnknown   []dispatchDegraded `json:"driveWorkerUnknown,omitempty"`
	// ClaimsDegraded names roots whose claim read did not run — what they
	// offer may have begun, so none of it is in Rows.
	ClaimsDegraded []dispatchDegraded `json:"claimsDegraded"`
	// MergesUnread names roots whose merged pull requests were not read. Any brief there may be
	// delivered already, so statusgen offers none, and the empty queue does not mean no work.
	MergesUnread []dispatchDegraded `json:"mergesUnread,omitempty"`
	// Admission filter (admission.go, medici-finance/assay#2744): the rows deskdispatch
	// would refuse at claim-acquire, dropped from Rows and counted by reason. DispatchTier
	// is the --tier the board was asked for ("" = none, no tier filter). AdmissionUnknown
	// names rows KEPT because their brief or decision could not be read.
	DispatchTier   string                  `json:"dispatchTier,omitempty"`
	HeldByExecTier int                     `json:"heldByExecTier"`
	HeldByIssuePR  int                     `json:"heldByIssuePR,omitempty"`
	IssuePRUnknown int                     `json:"issuePRUnknown,omitempty"`
	HeldByDecision int                     `json:"heldByDecision"`
	AdmissionHeld  []dispatchAdmissionHeld `json:"admissionHeld,omitempty"`
	// Orders is what the driver's standing orders tell the worker desk (orders.go).
	Orders           string             `json:"orders,omitempty"`
	AdmissionUnknown []dispatchDegraded `json:"admissionUnknown,omitempty"`
	Rows             []dispatchRow      `json:"rows"`
}

var installedReceiptTool = deskkit.InstalledTool

// Only a trusted installation may receive the desk's repository credential.
// A diagnostic STATUSGEN_BIN override still works offline. Never substitute a
// stored CLI login for the bound role or send the token to an arbitrary helper.
func boardReceiptEnv(bin, repo string) ([]string, string) {
	trusted, err := installedReceiptTool("statusgen")
	if err != nil || bin != trusted {
		return nil, "installed statusgen unavailable"
	}
	role, _, err := sessionRoleFn("deskboard")
	if err != nil {
		return nil, "no bound desk role"
	}
	token, _, err := mintTokenFn(role, repo)
	if err != nil || strings.TrimSpace(token) == "" {
		return nil, "role credential unavailable"
	}
	env := deskkit.DeskChildEnv(deskkit.StripRoleSecretEnv(os.Environ()))
	out := env[:0]
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "GH_") || strings.HasPrefix(key, "GITHUB_") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "GH_HOST=github.com", "GH_TOKEN="+token), ""
}

var receiptEnvForDispatch = boardReceiptEnv

// nextUpForRoot runs `statusgen --next-up` against ONE root and returns its view.
// Every failure is Unverifiable and names the root — the caller aborts (fail-closed).
func nextUpForRoot(bin, absRoot, repo string) (dispatchView, error) {
	var offline string
	var env []string
	declared := deskkit.TreeDeclaresHandoffs(filepath.Join(absRoot, "docs", "streams"))
	if declared {
		// A cell's PATH resolves a shim. For a normal sweep pass the role
		// credential only to the installed executable, never through the shim.
		if strings.TrimSpace(os.Getenv(statusgenBinEnv)) == "" {
			if installed, err := installedReceiptTool("statusgen"); err == nil {
				bin = installed
			}
		}
		env, offline = receiptEnvForDispatch(bin, repo)
	}
	cmd := exec.Command(bin, "--next-up", "--root", absRoot, "--role-claims")
	if declared && offline == "" {
		cmd.Args = append(cmd.Args, "--consumer-receipts", "--forge")
		cmd.Env = env
		cmd.Dir = absRoot
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := deskkit.OutputProcess(cmd)
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if cmd.Env != nil {
			detail = ""
		}
		if detail != "" {
			detail = ": " + detail
		}
		return dispatchView{}, deskkit.Unverifiable(
			fmt.Sprintf("statusgen --next-up failed for %s (root %s)%s", repo, absRoot, detail), err)
	}
	var v dispatchView
	if err := json.Unmarshal(out, &v); err != nil {
		return dispatchView{}, deskkit.Unverifiable(
			fmt.Sprintf("cannot parse statusgen --next-up output for %s (root %s)", repo, absRoot), err)
	}
	if offline != "" {
		for i, h := range v.Handoffs {
			if h.Reason == "receipt-unavailable-offline" {
				v.Handoffs[i].Next = offline
			}
		}
	}
	return v, nil
}

// mergeDispatch is the PURE half of the dispatch verb: it merges the per-root
// statusgen --next-up views (parallel to `resolved`) into one repo-attributed,
// score-sorted queue with the aggregate held-back decomposition. No IO — so the
// attribution fail-closed rule and the held-back accounting are unit-testable
// without a statusgen binary. `views[i]` MUST be the view read from `resolved[i]`.
func mergeDispatch(hdr Header, verbUsed string, resolved []deskkit.RootConfig, views []dispatchView,
	pinnedTag, pinRepo, running string) (*dispatchReport, error) {
	rep := dispatchReport{
		Header:             hdr,
		Population:         populationDispatch,
		PopulationStatuses: []string{"todo", "in-progress"},
		PopulationNote:     dispatchNote,
		VerbUsed:           verbUsed,
		Roots:              resolved,
		StatusgenPinned:    pinnedTag,
		StatusgenPinRepo:   pinRepo,
		StatusgenVersion:   running,
		StatusgenSkew:      running != pinnedTag,
		ClaimsDegraded:     []dispatchDegraded{},
		Rows:               []dispatchRow{},
	}
	for i, r := range resolved {
		v := views[i]
		// Attribute the whole view to a single repo. Same rule as cmdAwaiting: a
		// root that DECLARED a repo disagreeing with the repo it was CONFIGURED
		// under is a fail-closed misattribution, not a silent re-home.
		repo := v.Repo
		switch {
		case repo == "":
			repo = r.Repo // assay (statusgen's source repo) carries no repo: frontmatter
		case repo != r.Repo:
			return nil, deskkit.Unverifiable(fmt.Sprintf(
				"root %s is configured for %s but statusgen --next-up reports repo %s — "+
					"refusing to attribute briefs to a repo the root was not configured under "+
					"(fix the root path in %s, or the stream's repo: frontmatter)",
				r.Path, r.Repo, repo, deskkit.RootsEnv), nil)
		}
		rep.Eligible += v.Eligible
		rep.HeldByStreamCap += v.HeldByStreamCap
		rep.HeldBySpan += v.HeldBySpan
		rep.HeldByDriveCap += v.HeldByDriveCap
		rep.HeldByDriveWorkerCap += v.HeldByDriveWorkerCap
		if v.DriveWorkerCap > 0 {
			if rep.DriveWorkerCap == 0 || v.DriveWorkerCap < rep.DriveWorkerCap {
				rep.DriveWorkerCap = v.DriveWorkerCap
			}
			rep.DriveInFlight += v.DriveInFlight
			if v.DriveWorkerUnknown != "" {
				rep.DriveWorkerUnknown = append(rep.DriveWorkerUnknown, dispatchDegraded{
					Repo: repo, Root: r.Path, Reason: v.DriveWorkerUnknown,
				})
			}
		}
		if !v.ClaimsKnown {
			rep.ClaimsDegraded = append(rep.ClaimsDegraded, dispatchDegraded{
				Repo: repo, Root: r.Path, Reason: v.ClaimsReason,
			})
			v.Rows = nil // somebody may have begun any of them
		}
		if v.MergesReason != "" {
			rep.MergesUnread = append(rep.MergesUnread, dispatchDegraded{Repo: repo, Root: r.Path, Reason: v.MergesReason})
		}
		for _, h := range v.Handoffs {
			h.Repo = repo
			rep.Handoffs = append(rep.Handoffs, h)
		}
		for _, row := range v.Rows {
			rep.Rows = append(rep.Rows, dispatchRow{
				ReceiptDigest: row.ReceiptDigest,
				Repo:          repo,
				Root:          r.Path,
				Brief:         row.Brief,
				Stream:        row.Stream,
				Status:        row.Status,
				Score:         row.Score,
				BlockedCount:  row.BlockedCount,
				CriticalArm:   row.CriticalArm,
				DriveSlug:     row.DriveSlug,
			})
		}
	}
	// Critical tier first, then score descending, then repo/stream/brief for a
	// deterministic board. The critical key is statusgen's own lexicographic
	// (criticalTier, score) order carried across roots: without it a critical row
	// from one root sorts below higher-scored routine rows from another, and the
	// drive worker floor below — which grants headroom in this order — withholds
	// it. CriticalArm is set only while a drive is active, so a no-drive board
	// keeps the plain score order (same as cmdAwaiting).
	sort.SliceStable(rep.Rows, func(i, j int) bool {
		a, b := rep.Rows[i], rep.Rows[j]
		if ac, bc := a.CriticalArm != "", b.CriticalArm != ""; ac != bc {
			return ac
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Repo != b.Repo {
			return a.Repo < b.Repo
		}
		if a.Stream != b.Stream {
			return a.Stream < b.Stream
		}
		return a.Brief < b.Brief
	})
	rep.Rows = applyDriveWorkerFloor(&rep)
	rep.Shown = len(rep.Rows)
	return &rep, nil
}

// applyDriveWorkerFloor re-applies the drive worker-pool floor across roots: drive
// rows (driveSlug set) in queue order — critical tier first, as mergeDispatch
// sorts it — take the headroom left by the summed
// in-flight drive work; every drive row past it is withheld and counted. With any
// root's in-flight count unknown the headroom is 0. Non-drive rows always pass.
// With no root reporting an active drive (cap 0) the rows are returned unchanged.
func applyDriveWorkerFloor(rep *dispatchReport) []dispatchRow {
	if rep.DriveWorkerCap <= 0 {
		return rep.Rows
	}
	headroom := rep.DriveWorkerCap - rep.DriveInFlight
	if len(rep.DriveWorkerUnknown) > 0 || headroom < 0 {
		headroom = 0
	}
	kept := make([]dispatchRow, 0, len(rep.Rows))
	for _, r := range rep.Rows {
		if r.DriveSlug != "" {
			if headroom <= 0 {
				rep.HeldByDriveWorkerCap++
				continue
			}
			headroom--
		}
		kept = append(kept, r)
	}
	return kept
}

// dispatchFromRoots is the DEPTH-producing half of the dispatch verb: given an
// already-resolved root set it reads each root and merges the views into the report. It is
// split out so `throughput`, which reads one integer out of this report, can obtain it from
// a root set it resolved once for the whole run rather than by re-running the whole verb.
//
// tier is the dispatching --tier ("" = not given): the admission filter (admission.go) then
// drops every row deskdispatch would refuse at claim-acquire, after every cap.
func dispatchFromRoots(hdr Header, verbUsed string, rs rootSet, tier string) (*dispatchReport, error) {
	// IO half: run the pinned statusgen once per root, CONCURRENTLY under the per-root pool
	// (roots.go), fail-closed on any error — the lowest-index root's error wins, so which
	// failure surfaces does not depend on which subprocess finished first. Results come back
	// in configured order, so views[i] is still the view read from rs.roots[i], which is the
	// invariant mergeDispatch requires.
	views, rerr := runPerRoot(rs, func(r deskkit.RootConfig) (dispatchView, error) {
		return nextUpForRoot(rs.bin, r.Path, r.Repo)
	})
	if rerr != nil {
		return nil, rerr // fail-closed
	}

	// Pure half: merge/attribute/sum. Split out so the merge, repo-attribution
	// fail-closed rule, and held-back accounting are unit-testable without a binary.
	rep, err := mergeDispatch(hdr, verbUsed, rs.roots, views, rs.pinnedTag, rs.pinRepo, rs.running)
	if err != nil {
		return nil, err
	}
	applyDispatchIssueAdmission(rep)
	applyBriefAdmission(rep, tier)
	applyOrders(rep)
	rep.Shown = len(rep.Rows)
	return rep, nil
}

// cmdDispatch renders the cross-repo dispatch queue. verbUsed is the spelling the
// caller invoked (dispatch / todo / next / next-up); tier is its --tier, "" when not given.
func cmdDispatch(hdr Header, verbUsed, tier string) (*Report, error) {
	// The root/pin/version preamble is resolved ONCE, by the shared resolver (roots.go),
	// which performs exactly the steps this function used to perform inline and in the same
	// fail-closed order. `throughput` calls that resolver once for the whole run instead of
	// paying for it here and again in cmdAwaiting.
	rs, err := resolveRootsOnce()
	if err != nil {
		return nil, err
	}
	rep, err := dispatchFromRoots(hdr, verbUsed, rs, tier)
	if err != nil {
		return nil, err
	}

	return &Report{value: *rep, unread: len(rep.MergesUnread) > 0, render: func(w io.Writer) {
		fmt.Fprintf(w, "asOf %s  (DISPATCH queue across %d root(s); statusgen %s, pinned %s from %s)\n",
			hdr.AsOf, len(rep.Roots), rep.StatusgenVersion, rep.StatusgenPinned, shortRepo(rep.StatusgenPinRepo))
		fmt.Fprintf(w, "population: %s (todo/in-progress, unclaimed) — the queue to START from; NOT `awaiting` (implemented/verified) (#321)\n",
			rep.Population)
		if rep.StatusgenSkew {
			fmt.Fprintln(w, statusgenSkewLine(rep.StatusgenVersion, rep.StatusgenPinned))
		}
		for _, r := range rep.Roots {
			fmt.Fprintf(w, "  root %-24s %s\n", shortRepo(r.Repo), r.Path)
		}
		// Claim degradation is the loudest line: nothing of such a root is shown.
		for _, d := range rep.ClaimsDegraded {
			_, _ = fmt.Fprintf(w, "DEGRADED %s (%s): the claims could not be read (%s), so its rows are not shown; "+
				"dispatch nothing from this root until a run that reads them\n",
				shortRepo(d.Repo), d.Root, d.Reason)
		}
		for _, d := range rep.MergesUnread {
			_, _ = fmt.Fprintf(w, "COULD-NOT-CHECK %s (%s): could not read the forge (%s); a brief without a proven delivery "+
				"may be merged already, so none is offered from this root\n", shortRepo(d.Repo), d.Root, d.Reason)
		}
		// Drive worker floor could-not-check: in-flight drive work unknown on a
		// root, so no drive row is offered anywhere this run.
		for _, d := range rep.DriveWorkerUnknown {
			fmt.Fprintf(w, "COULD-NOT-CHECK drive worker floor %s (%s): %s — no drive row is offered this run\n",
				shortRepo(d.Repo), d.Root, d.Reason)
		}
		// Admission could-not-check: the row is shown, but whether deskdispatch takes it
		// was not read.
		for _, d := range rep.AdmissionUnknown {
			fmt.Fprintf(w, "COULD-NOT-CHECK admission %s (%s): %s — row kept\n", shortRepo(d.Repo), d.Root, d.Reason)
		}
		_, _ = fmt.Fprint(w, rep.Orders)
		for _, h := range rep.AdmissionHeld {
			fmt.Fprintf(w, "HELD %s %s: %s\n", shortRepo(h.Repo), h.Brief, h.Reason)
		}
		// Held-back decomposition: printed on EVERY run so an empty queue is never a
		// bare "0". heldBackLine names which cap fired.
		for _, h := range rep.Handoffs {
			_, _ = fmt.Fprintf(w, "HANDOFF %s %s -> %s row %s: %s", h.Repo, h.Producer, h.Consumer, h.Contract, h.State)
			for _, detail := range []string{h.Digest, h.Landing, h.Result, h.Hold, h.Reason, h.Owner, h.Next} {
				if detail != "" {
					_, _ = fmt.Fprintf(w, "  %s", detail)
				}
			}
			_, _ = fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "queue: %d shown of %d eligible; %s\n", rep.Shown, rep.Eligible, dispatchHeldBackLine(rep))
		if len(rep.Rows) == 0 {
			if len(rep.MergesUnread) > 0 {
				_, _ = fmt.Fprintln(w, "(nothing shown, but the queue is not known to be empty: see COULD-NOT-CHECK above)")
			} else if rep.Eligible == 0 {
				fmt.Fprintf(w, "(no dispatchable briefs — all %d configured root(s) read successfully; nothing at todo/in-progress is eligible + unclaimed)\n", len(rep.Roots))
			} else {
				_, _ = fmt.Fprintf(w, "(0 shown but %d eligible — rows are held back; the queue is not drained; see the queue line above)\n", rep.Eligible)
			}
			return
		}
		fmt.Fprintf(w, "%-8s %-24s %-6s %-12s %-3s %s\n", "REPO", "STREAM", "SCORE", "STATUS", "UNB", "BRIEF")
		for _, r := range rep.Rows {
			fmt.Fprintf(w, "%-8s %-24s %-6d %-12s %-3d %s%s\n",
				shortRepo(r.Repo), trunc(r.Stream, 24), r.Score, r.Status, r.BlockedCount, r.Brief, driveRowTags(r))
		}
	}}, nil
}

// driveRowTags marks a row the drive machinery touched, so a reader of the text
// board can tell which rows count against the drive worker floor (`drive:<slug>`)
// and which sit in the critical tier (`critical:<arm>`). Both are empty unless a
// drive is active, so a no-drive board renders exactly as before.
func driveRowTags(r dispatchRow) string {
	var s string
	if r.ReceiptDigest != "" {
		s += "  receipt:" + r.ReceiptDigest
	}
	if r.CriticalArm != "" {
		s += "  critical:" + r.CriticalArm
	}
	if r.DriveSlug != "" {
		s += "  drive:" + r.DriveSlug
	}
	return s
}

// dispatchHeldBackLine explains the eligible briefs NOT shown, naming which cap
// fired. It is the dispatch analog of statusgen's heldBackReason and is printed on
// every run so "0 shown" is always accompanied by WHY.
func dispatchHeldBackLine(rep *dispatchReport) string {
	held := rep.HeldByStreamCap + rep.HeldBySpan + rep.HeldByDriveCap + rep.HeldByDriveWorkerCap +
		rep.HeldByExecTier + rep.HeldByDecision + rep.HeldByIssuePR + rep.IssuePRUnknown
	if held == 0 {
		return "0 held back"
	}
	parts := []string{}
	if rep.HeldByStreamCap > 0 {
		parts = append(parts, fmt.Sprintf("%d by per-stream caps", rep.HeldByStreamCap))
	}
	if rep.HeldBySpan > 0 {
		parts = append(parts, fmt.Sprintf("%d by the span-of-control cap", rep.HeldBySpan))
	}
	if rep.HeldByDriveCap > 0 {
		parts = append(parts, fmt.Sprintf("%d by the drive anti-starvation floor", rep.HeldByDriveCap))
	}
	if rep.HeldByDriveWorkerCap > 0 {
		parts = append(parts, fmt.Sprintf("%d by the drive worker floor (%d in flight of %d)",
			rep.HeldByDriveWorkerCap, rep.DriveInFlight, rep.DriveWorkerCap))
	}
	if rep.HeldByExecTier > 0 {
		parts = append(parts, fmt.Sprintf("%d by exec-tier stricter than --tier %s", rep.HeldByExecTier, rep.DispatchTier))
	}
	if rep.HeldByIssuePR > 0 {
		parts = append(parts, fmt.Sprintf("%d represented by issue PRs", rep.HeldByIssuePR))
	}
	if rep.IssuePRUnknown > 0 {
		parts = append(parts, fmt.Sprintf("%d issue PR reads unknown", rep.IssuePRUnknown))
	}
	if rep.HeldByDecision > 0 {
		parts = append(parts, fmt.Sprintf("%d by an unruled human decision", rep.HeldByDecision))
	}
	return fmt.Sprintf("%d held back (%s)", held, strings.Join(parts, ", "))
}
