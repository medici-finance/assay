package main

// plan.go — ONE plan value for `verifyloop plan` (brief 45).
//
// cmdPlan used to print as it decided, so the text WAS the plan and nothing else could read
// it. It now builds a planDoc first and renders from it: the text renderer (renderPlanText) and
// the opt-in JSON renderer (--json) are two views of the SAME value, so they cannot disagree
// about a root's state, an item's disposition, or whether the plan is the whole queue.
//
// ROOT COVERAGE is explicit per root: healthy (read and preflight green), skipped (the
// envelope preflight was red) or unreadable (the root path could not be resolved). A skipped or
// unreadable root contributes no items and is NEVER a zero: it is named in the doc, rendered in
// the text, and turns the exit code to 6.
//
// CANONICAL BASE (--base-queue, opt-in). The verification queue's classification is
// statusgen's (exported on `--gate-scores` rows as
// queueVersion/queueClass/...). verifyloop's own overlays (receipts, blocked-until, risk, stuck
// flips, online lane) read signals statusgen does not see; the two compose with ONE precedence,
// documented on applyBase in this file. With --base-queue off the plan is exactly the overlay
// plan it has always been.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"github.com/medici-finance/assay/statusgen/verifyqueue"
	"github.com/medici-finance/assay/tools/desk/internal/verifyflow"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// planVersion is the version of the JSON plan document. Fields are only ever added.
const planVersion = 1

// Root states in the plan document.
const (
	rootHealthy    = "healthy"
	rootSkipped    = "skipped"    // the per-root envelope preflight was red
	rootUnreadable = "unreadable" // the configured root path could not be resolved
)

// Item kinds in the plan document.
const (
	kindRefused     = "refused"
	kindTierError   = "tier-error"
	kindDispatch    = "dispatch"
	kindForEvidence = "dispatch-for-evidence"
	kindBucketed    = "bucketed"
)

// Authority says what a model may do with an item once dispatched. Evidence-only human work is
// a different authority from flip: the Evidence rows may be written, the status never.
const (
	authFlip         = "flip"
	authEvidenceOnly = "evidence-only"
	authNone         = "none"
)

// Base coverage states (per root, and per item) of the canonical queue reading.
const (
	baseOff         = "off"
	baseCanonical   = "canonical"   // every item found a supported classification
	basePartial     = "partial"     // some items found none
	baseUnsupported = "unsupported" // the statusgen on PATH predates the queue contract
	baseUnreadable  = "unreadable"  // statusgen could not be run or its output not parsed
)

// planRoot is one configured (or the single) root's reading.
type planRoot struct {
	Repo   string `json:"repo,omitempty"`
	Path   string `json:"path,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Queue is the canonical-queue coverage for this root ("off" unless --base-queue).
	Queue       string `json:"queue"`
	QueueReason string `json:"queueReason,omitempty"`
}

// planBase is the canonical classification an item was composed with.
type planBase struct {
	Class   string `json:"class"`
	Bucket  string `json:"bucket,omitempty"`
	Owner   string `json:"owner,omitempty"`
	NextAct string `json:"nextAct,omitempty"`
	Note    string `json:"note,omitempty"`
}

// planItem is one queue item's outcome.
type planItem struct {
	ID          string `json:"id"`
	Repo        string `json:"repo,omitempty"`
	Root        string `json:"root,omitempty"`
	Kind        string `json:"kind"`
	Disposition string `json:"disposition,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Tier        string `json:"tier,omitempty"`
	Authority   string `json:"authority"`
	Wake        string `json:"wake,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	// Invocation is the ONE deskdispatch command line for a cross-repository item (#5999): it
	// claims and lands in the tracking repo (Repo/Root) and verifies the deliverable. Empty for a
	// same-repository item, whose dispatch shape is the verify-desk skill's ordinary one.
	Invocation string `json:"invocation,omitempty"`
	// Overlay is the disposition the verifyloop overlays gave BEFORE the canonical base was
	// composed in; it differs from Disposition only when the base demoted the item.
	Overlay string    `json:"overlay,omitempty"`
	Base    *planBase `json:"base,omitempty"`

	disp disposition
	// Only set when interpolated fields need a different spelling in text.
	textPrompt string
}

// planCounts is the summary the text's last lines print.
type planCounts struct {
	Awaiting      int `json:"awaiting"`
	Dispatchable  int `json:"dispatchable"`
	ForEvidence   int `json:"forEvidence"`
	Bucketed      int `json:"bucketed"`
	Wait          int `json:"wait"`
	CouldNotCheck int `json:"couldNotCheck"`
}

// planDoc is the plan value. Everything either renderer prints is read off it.
type planDoc struct {
	CandidateObservation *verifyflow.Observation `json:"candidateObservation,omitempty"`
	Version              int                     `json:"version"`
	Multi                bool                    `json:"multiRoot"`
	BaseQueue            string                  `json:"baseQueue"` // "off" | "on"
	Roots                []planRoot              `json:"roots"`
	Items                []planItem              `json:"items"`
	Counts               planCounts              `json:"counts"`
	// Skipped counts roots that contributed nothing (skipped + unreadable).
	Skipped int `json:"skippedRoots"`
	// Complete is false when the plan is not the whole queue: a root was skipped or unreadable,
	// or the canonical base was requested and some root's reading was not canonical.
	Complete bool `json:"complete"`
	// Gaps names every reason Complete is false.
	Gaps []string `json:"gaps"`
	// Orders is what the driver's standing orders tell this desk, "" when they say nothing.
	Orders string `json:"orders,omitempty"`

	configured int
	bucketed   map[disposition][]bucketMember
}

// standingOrders reads the driver's standing orders. main() sets it; nil in tests.
var standingOrders func(tool string) *orders.List

// --- canonical base ---------------------------------------------------------------------

// baseRow is the subset of a `statusgen --gate-scores` row the plan composes with.
type baseRow = verifyqueue.Row

// baseQueueRows reads one root's canonical rows. It is a package var ONLY as the test seam
// (the fixture tests serve the shared statusgen golden through it); production runs the
// statusgen binary named by STATUSGEN_BIN, else the one on PATH, read-only.
var baseQueueRows = func(root string) ([]baseRow, error) {
	bin := strings.TrimSpace(os.Getenv("STATUSGEN_BIN"))
	if bin == "" {
		bin = "statusgen"
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return nil, fmt.Errorf("statusgen is not available (%v)", err)
	}
	cmd := exec.Command(path, "--gate-scores", "--root", root)
	cmd.Env = deskkit.VerifierGitEnv(os.Environ())
	out, err := deskkit.OutputProcess(cmd)
	if err != nil {
		return nil, fmt.Errorf("statusgen --gate-scores failed for %s: %v", root, err)
	}
	var rows []baseRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, fmt.Errorf("cannot parse statusgen --gate-scores output for %s: %v", root, err)
	}
	return rows, nil
}

// rootRevision reads one root's merged-main snapshot: the exact commit its canonical rows
// describe, for a same-repository candidate the plan carries no --sha for (multi-root mode
// refuses --sha). It is a package var ONLY as the test seam; production uses the existing
// read-only verifier snapshot, which refuses a checkout that is not at fetched origin/main.
var rootRevision = func(root string) (repo, sha string, err error) {
	return deskkit.VerifierRepositorySnapshot(root)
}

// queueContractVersion is the statusgen queue contract this binary composes with.
const queueContractVersion = verifyqueue.Version

// baseLookup is one root's canonical reading, keyed <stream>/<NN>.
type baseLookup struct {
	state  string
	reason string
	rows   map[string]baseRow
}

func readBase(root string) baseLookup {
	rows, err := baseQueueRows(root)
	if err != nil {
		return baseLookup{state: baseUnreadable, reason: err.Error()}
	}
	b := baseLookup{state: baseCanonical, rows: map[string]baseRow{}}
	unsupported := 0
	for _, r := range rows {
		if !verifyqueue.Supported(r.QueueVersion, r.QueueClass) {
			unsupported++
			continue
		}
		b.rows[r.Brief] = r
	}
	if unsupported > 0 && len(b.rows) == 0 {
		b.state = baseUnsupported
		b.reason = fmt.Sprintf("%d row(s) carry no supported queueVersion (statusgen predates the queue contract v%d)",
			unsupported, queueContractVersion)
	} else if unsupported > 0 {
		b.state = basePartial
		b.reason = fmt.Sprintf("%d row(s) carry no supported queueVersion", unsupported)
	}
	return b
}

// itemKey is the statusgen row key (<stream>/<NN>) of a queue item: its ID minus the
// multi-root "<owner>/<repo>:" prefix.
func itemKey(it loopengine.Item) string {
	if repo := payloadValue(it, "repo"); repo != "" {
		return strings.TrimPrefix(it.ID, repo+":")
	}
	return it.ID
}

// applyBase composes the canonical base class under an item's overlay disposition.
//
// PRECEDENCE (documented once, here):
//
//  1. The verifyloop overlays decide first, exactly as classifyItem always has: could-not-check,
//     blocked-until, human gate / risk, stuck-flip, wake receipt, in-repair, online lane. Each
//     reads a signal the canonical base cannot see, and an item the overlays HOLD stays held
//     whatever the base says. The base never promotes anything.
//  2. The base is applied last and may only DEMOTE an item the overlays would hand to a model:
//     - a DISPATCH item must be judgment-dispatch. runnable-offline, continuation, human-action,
//     paused and parked are not work for a model judge: it is held as queue-held, with the
//     base's own bucket, owner and next act as the reason. An unreadable class, or no
//     supported classification at all (row missing, statusgen older than the contract, root
//     unread), is could-not-check: an instrument that did not look has cleared nothing.
//     - a DISPATCH-FOR-EVIDENCE item is Evidence-only human work. The base's human-action class
//     is exactly what it should read (the flip belongs to a person), so human-action and
//     judgment-dispatch keep it; the other classes demote it as above, and unreadable or
//     missing is could-not-check. It never gains flip authority from the base.
//  3. An item both layers agree on keeps its overlay reason; the base is recorded beside it.
func applyBase(it loopengine.Item, disp disposition, reason string, b *baseLookup) (disposition, string, *planBase) {
	if b == nil {
		return disp, reason, nil
	}
	if disp != dispDispatch && disp != dispDispatchForEvidence {
		// Held by an overlay: record what the base thinks when it has a reading, change nothing.
		if row, ok := b.rows[itemKey(it)]; ok {
			return disp, reason, baseOf(row)
		}
		return disp, reason, nil
	}
	row, ok := b.rows[itemKey(it)]
	if !ok {
		why := "no supported canonical classification for " + itemKey(it)
		if b.reason != "" {
			why += " (" + b.reason + ")"
		}
		return dispCouldNotCheck, "canonical queue: " + why, &planBase{Class: "unclassified", Note: b.reason}
	}
	pb := baseOf(row)
	joined, why := verifyflow.Compose(disp.String(), reason, &row)
	return dispositionOf(joined), why, pb
}

func baseOf(r baseRow) *planBase {
	return &planBase{Class: r.QueueClass, Bucket: r.QueueBucket, Owner: r.QueueOwner, NextAct: r.QueueNextAct, Note: r.QueueWhy}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// --- build ------------------------------------------------------------------------------

// planOpts are the cmdPlan inputs that shape the plan value.
type planOpts struct {
	root      string
	sha       string
	runner    string
	multi     bool
	baseQueue bool
}

// buildPlan reads the roots, the queue and (optionally) the canonical base, and returns the
// plan value. It prints nothing: every diagnostic is in the value.
func buildPlan(v *VerifyLoop, o planOpts) (*planDoc, error) {
	doc := &planDoc{Version: planVersion, Multi: o.multi, BaseQueue: "off", Complete: true,
		Gaps: []string{}, bucketed: map[disposition][]bucketMember{}}
	if o.baseQueue {
		doc.BaseQueue = "on"
	}
	bases := map[string]*baseLookup{} // by root path
	revisions := map[string]string{}  // by root path; absent = no exact revision observed

	if o.multi {
		if strings.TrimSpace(o.sha) != "" {
			return nil, deskkit.Refused("refused: --sha names ONE merged-main SHA but the plan spans every " +
				deskkit.RootsEnv + " root, each with its own main — pass --root to narrow to one")
		}
		roots, rerr := deskkit.ConfiguredRoots()
		if rerr != nil {
			return nil, rerr
		}
		doc.configured = len(roots)
		// A reused loop cannot carry an earlier pass's admitted roots forward.
		v.Roots = nil
		for _, rc := range roots {
			pr := planRoot{Repo: rc.Repo, Queue: baseOff}
			abs, err := deskkit.ResolveRoot(rc)
			if err != nil {
				pr.State, pr.Reason = rootUnreadable, err.Error()
				doc.Skipped++
				doc.Roots = append(doc.Roots, pr)
				continue
			}
			pr.Path = abs
			stop := v.performance.phase("preflight")
			err = preflightRoot(abs)
			stop()
			if err != nil {
				pr.State, pr.Reason = rootSkipped, err.Error()
				doc.Skipped++
				doc.Roots = append(doc.Roots, pr)
				continue
			}
			pr.State = rootHealthy
			doc.Roots = append(doc.Roots, pr)
			v.Roots = append(v.Roots, deskkit.RootConfig{Repo: rc.Repo, Path: abs})
		}
	} else {
		doc.Roots = []planRoot{{Repo: v.RootRepo, Path: o.root, State: rootHealthy, Queue: baseOff}}
	}
	if o.baseQueue {
		for i := range doc.Roots {
			r := &doc.Roots[i]
			if r.State != rootHealthy {
				r.Queue, r.QueueReason = baseUnreadable, "root not read: "+r.State
				continue
			}
			stop := v.performance.phase("base-queue")
			b := readBase(r.Path)
			stop()
			bases[r.Path] = &b
			r.Queue, r.QueueReason = b.state, b.reason
			// A root whose snapshot cannot be read, or whose origin is not the configured
			// repository, carries no revision: its candidates stay could-not-check.
			if repo, sha, err := rootRevision(r.Path); err == nil && sha != "" &&
				(r.Repo == "" || strings.EqualFold(repo, r.Repo)) {
				revisions[r.Path] = sha
			}
		}
	}

	var items []loopengine.Item
	// An empty admitted multi-root set is not the legacy single-root mode.
	// Keep its coverage gaps, but do no queue/source/provider work for it.
	if !o.multi || len(v.Roots) > 0 {
		var err error
		items, err = v.SelectQueue()
		if err != nil {
			return nil, deskkit.Unverifiable("cannot read the Awaiting queue", err)
		}
	}
	doc.Counts.Awaiting = len(items)

	baseFor := func(it loopengine.Item) *baseLookup {
		if !o.baseQueue {
			return nil
		}
		path := payloadValue(it, "root")
		if path == "" {
			path = o.root
		}
		if b, ok := bases[path]; ok {
			return b
		}
		return &baseLookup{state: baseUnreadable, reason: "root not read"}
	}

	var list *orders.List
	if standingOrders != nil {
		list = standingOrders("verifyloop")
		doc.Orders = list.Text("verify-desk")
		rank := func(it loopengine.Item) int {
			return list.Rank("verify-desk", orders.Items(firstNonEmpty(payloadValue(it, "repo"), v.RootRepo), itemKey(it))...)
		}
		slices.SortStableFunc(items, func(a, b loopengine.Item) int { return cmp.Compare(rank(a), rank(b)) })
	}

	stopClassify := v.performance.phase("classify")
	defer stopClassify()
	for _, it := range items {
		pi := planItem{ID: it.ID, Repo: payloadValue(it, "repo"), Root: payloadValue(it, "root"), Authority: authNone}
		// author != runner is a STRUCTURAL engine guard, shown here for transparency.
		if err := loopengine.CheckAuthorRunner(it, o.runner); err != nil {
			pi.Kind, pi.Reason = kindRefused, err.Error()
			doc.Items = append(doc.Items, pi)
			continue
		}
		tier, terr := v.TierPolicy(it)
		if terr != nil {
			pi.Kind, pi.Reason = kindTierError, terr.Error()
			doc.Items = append(doc.Items, pi)
			continue
		}
		pi.Tier = tier.String()
		disp, reason := classifyItem(it, tier)
		overlay := disp
		var pb *planBase
		disp, reason, pb = applyBase(it, disp, reason, baseFor(it))
		pi.Base = pb
		if disp != overlay {
			pi.Overlay = overlay.String()
		}
		if list != nil && (disp == dispDispatch || disp == dispDispatchForEvidence) {
			repo := firstNonEmpty(pi.Repo, v.RootRepo)
			err := list.Start("verify-desk", []string{repo}, orders.Items(repo, itemKey(it))...)
			if deskkit.ExitCodeOf(err) == deskkit.ExitRefused {
				disp, reason = dispBaseHeld, err.Error()
			} else if err != nil {
				disp, reason = dispCouldNotCheck, err.Error()
			}
		}
		pi.Disposition, pi.Reason, pi.disp = disp.String(), reason, disp

		switch disp {
		case dispDispatchForEvidence:
			prompt := renderEvidenceOnlyPrompt(it, reason)
			if err := assertNoSharedCheckout(prompt); err != nil {
				return nil, deskkit.Refused(err.Error())
			}
			pi.Kind, pi.Prompt, pi.Authority = kindForEvidence, prompt, authEvidenceOnly
			pi.Invocation = crossRepoInvocation(it)
			pi.Tier = loopengine.TierLocal.String()
			if display, changed := it.ForPlanText("verify_table"); changed || loopengine.PlanField(reason) != reason {
				pi.textPrompt = renderEvidenceOnlyPrompt(display, loopengine.PlanField(reason))
			}
			doc.Counts.ForEvidence++
		case dispDispatch:
			prompt := renderDispatchPrompt(it, tier)
			if err := assertNoSharedCheckout(prompt); err != nil {
				return nil, deskkit.Refused(err.Error())
			}
			pi.Kind, pi.Prompt, pi.Authority = kindDispatch, prompt, authFlip
			pi.Invocation = crossRepoInvocation(it)
			pi.Wake = payloadValue(it, "wake_reason")
			if display, changed := it.ForPlanText("verify_table"); changed {
				pi.textPrompt = renderDispatchPrompt(display, tier)
			}
			doc.Counts.Dispatchable++
		default:
			pi.Kind = kindBucketed
			doc.bucketed[disp] = append(doc.bucketed[disp], bucketMember{ID: it.ID, Reason: reason})
			doc.Counts.Bucketed++
		}
		doc.Items = append(doc.Items, pi)
	}
	doc.Counts.Wait = len(doc.bucketed[dispWaitReceipt])
	doc.Counts.CouldNotCheck = len(doc.bucketed[dispCouldNotCheck])

	for _, r := range doc.Roots {
		if r.State != rootHealthy {
			doc.Complete = false
			doc.Gaps = append(doc.Gaps, fmt.Sprintf("root %s %s: %s — its queue is NOT in this plan",
				firstNonEmpty(r.Repo, r.Path), r.State, r.Reason))
		}
	}
	if o.baseQueue {
		for _, r := range doc.Roots {
			if r.State == rootHealthy && r.Queue != baseCanonical {
				doc.Complete = false
				doc.Gaps = append(doc.Gaps, fmt.Sprintf("canonical queue for %s is %s: %s",
					firstNonEmpty(r.Repo, r.Path), r.Queue, r.QueueReason))
			}
		}
	}
	if o.baseQueue {
		doc.CandidateObservation = observeCandidates(doc, items, bases, revisions, o.root, v.RootRepo, v.wakeNow())
	}
	return doc, nil
}

// --- render -----------------------------------------------------------------------------

func (it planItem) forText() planItem {
	it.ID = loopengine.PlanField(it.ID)
	it.Repo = loopengine.PlanField(it.Repo)
	it.Root = loopengine.PlanField(it.Root)
	it.Reason = loopengine.PlanField(it.Reason)
	it.Wake = loopengine.PlanField(it.Wake)
	it.Invocation = loopengine.PlanField(it.Invocation)
	it.Prompt = firstNonEmpty(it.textPrompt, it.Prompt)
	return it
}

// renderPlanText prints the plan value as the text `verifyloop plan` has always printed (plus,
// only under --base-queue, one coverage line per root that was not canonical).
func renderPlanText(p *planDoc) {
	fmt.Print(p.Orders)
	if p.Multi {
		fmt.Printf("verify-desk plan: %d configured root(s) (%s)\n", p.configured, deskkit.RootsEnv)
		for _, r := range p.Roots {
			r.Repo, r.Path = loopengine.PlanField(r.Repo), loopengine.PlanField(r.Path)
			r.Reason = loopengine.PlanField(r.Reason)
			switch r.State {
			case rootUnreadable:
				fmt.Printf("-- root %s: could-not-check — skipped: %s\n", r.Repo, r.Reason)
			case rootSkipped:
				fmt.Printf("-- root %s (%s): PREFLIGHT RED — skipped: %s\n", r.Repo, r.Path, r.Reason)
			default:
				fmt.Printf("-- root %s (%s): preflight green\n", r.Repo, r.Path)
			}
		}
	}
	if p.BaseQueue == "on" {
		for _, r := range p.Roots {
			if r.State == rootHealthy && r.Queue != baseCanonical {
				fmt.Printf("-- canonical queue %s (%s): %s — %s\n",
					loopengine.PlanField(firstNonEmpty(r.Repo, r.Path)), loopengine.PlanField(r.Path), r.Queue, loopengine.PlanField(r.QueueReason))
			}
		}
	}
	nroots := 0
	for _, r := range p.Roots {
		if r.State == rootHealthy {
			nroots++
		}
	}
	if p.Multi && nroots > 0 {
		fmt.Printf("verify-desk plan: %d brief(s) awaiting across %d root(s) (tier-1 first, oldest-first within class)\n",
			p.Counts.Awaiting, nroots)
	} else {
		fmt.Printf("verify-desk plan: %d brief(s) awaiting (tier-1 first, oldest-first within class)\n", p.Counts.Awaiting)
	}

	for _, it := range p.Items {
		it = it.forText()
		switch it.Kind {
		case kindRefused:
			fmt.Printf("\n-- %s: REFUSED (%s) — needs a different runner\n", it.ID, it.Reason)
		case kindTierError:
			fmt.Printf("\n-- %s: tier error: %s\n", it.ID, it.Reason)
		case kindDispatch:
			fmt.Printf("\n=== DISPATCH %s (tier=%s)%s ===\n%s%s\n", it.ID, it.Tier, rootSuffix(it), invocationLine(it), it.Prompt)
			if it.Wake != "" {
				fmt.Printf("wake: %s\n", it.Wake)
			}
		}
	}
	forEvidence := 0
	for _, it := range p.Items {
		if it.Kind != kindForEvidence {
			continue
		}
		it = it.forText()
		forEvidence++
		fmt.Printf("\n=== DISPATCH-FOR-EVIDENCE %s (tier=%s)%s — ROUTE-HUMAN: %s — %s ===\n%s%s\n",
			it.ID, it.Tier, rootSuffix(it), it.Reason, evidenceOnlyMarker, invocationLine(it), it.Prompt)
	}
	if forEvidence > 0 {
		fmt.Printf("\nverify-desk plan: %d dispatch-for-evidence (Evidence rows + outcome sidecar only; flip never)\n", forEvidence)
	}
	printBuckets(p.Counts.Dispatchable, p.bucketed)
}

// crossRepoInvocation is the single deskdispatch command a cross-repository item is dispatched
// with (#5999). The association pass (association.go) set the tracking side (repo, root) and the
// deliverable side (source_repo, source_root); deskdispatch claims in the tracking repo, cuts the
// verifier's home from the deliverable checkout, and lands Evidence and the outcome record back in
// the tracking repo. "" for a same-repository item. The model and tier stay placeholders: the
// dispatcher selects them, exactly as in the skill's ordinary dispatch shape.
func crossRepoInvocation(it loopengine.Item) string {
	source, sourceRoot := payloadValue(it, "source_repo"), payloadValue(it, "source_root")
	tracking := payloadValue(it, "root")
	if source == "" || sourceRoot == "" || tracking == "" || strings.TrimSpace(it.BriefPath) == "" {
		return ""
	}
	return fmt.Sprintf("deskdispatch %s --kit verifier --repo %s --root %s --claim-root %s --brief %s "+
		"--model <actual-model> --tier <selected-tier>",
		shellWord(itemKey(it)), shellWord(source), shellWord(sourceRoot), shellWord(tracking),
		shellWord(filepath.Join(tracking, it.BriefPath)))
}

// shellWord quotes a word for the printed command only when it needs it.
func shellWord(w string) string {
	if w != "" && strings.IndexFunc(w, func(r rune) bool {
		return !(r == '/' || r == '-' || r == '_' || r == '.' || r == ':' || r == '+' || r == '@' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	}) < 0 {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

func invocationLine(it planItem) string {
	if it.Invocation == "" {
		return ""
	}
	return "cross-repository dispatch (claims and lands in " + it.Repo + "; verifies the deliverable): " + it.Invocation + "\n"
}

func rootSuffix(it planItem) string {
	if it.Root != "" {
		return " root=" + it.Root
	}
	return ""
}

// renderPlanJSON writes the plan value as one JSON document on stdout and nothing else.
func renderPlanJSON(p *planDoc) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "%s\n", b)
	return err
}

// observeCandidates is the collection adapter, not another classifier. It records
// the existing overlays and canonical rows for the pure shared planner. The repair
// lane is explicitly unknown until /51 supplies its complete discovery result.
// A candidate's revision is its item's exact target (--sha, or a cross-repository
// deliverable's source snapshot), else its own root's merged-main snapshot.
func observeCandidates(doc *planDoc, items []loopengine.Item, bases map[string]*baseLookup, revisions map[string]string, root, repo string, now time.Time) *verifyflow.Observation {
	o := &verifyflow.Observation{Schema: verifyflow.Schema, Evaluator: verifyflow.Evaluator,
		Provenance: "verifyloop canonical queue and overlay observation", Collected: now,
		WholeScope: doc.Multi, Requested: []string{}, Coverage: []verifyflow.Coverage{}, Candidates: []verifyflow.Candidate{}}
	rootRepos := map[string]string{}
	for i, r := range doc.Roots {
		// An unresolved root is numbered by position so two never share one id.
		id := firstNonEmpty(r.Repo, r.Path, fmt.Sprintf("unresolved-root-%d", i+1))
		o.Requested = append(o.Requested, id)
		rootRepos[r.Path] = id
		state := "complete"
		if r.State != rootHealthy || r.Queue != baseCanonical {
			state = "unknown"
		}
		o.Coverage = append(o.Coverage, verifyflow.Coverage{Repository: id, Lane: verifyflow.Awaiting, State: state, Reason: r.Reason + r.QueueReason},
			verifyflow.Coverage{Repository: id, Lane: verifyflow.Repair, State: "unknown", Reason: "Evidence repair discovery has not been collected"})
	}
	for i, it := range items {
		path := firstNonEmpty(payloadValue(it, "root"), root)
		id := firstNonEmpty(payloadValue(it, "repo"), repo, rootRepos[path])
		c := verifyflow.Candidate{Subject: verifyflow.Subject{Repository: id, Brief: itemKey(it), Revision: firstNonEmpty(it.TargetSHA, revisions[path])},
			Aliases: []string{it.ID}, Sources: []string{verifyflow.Awaiting}, Order: i}
		if b := bases[path]; b != nil {
			c.Base = b.rows[itemKey(it)]
		}
		// Use the outcome already computed by buildPlan. An explicit refusal or tier
		// error is a hard hold; no second TierPolicy or mutable input read is performed.
		for _, pi := range doc.Items {
			if pi.ID == it.ID {
				c.Overlay = firstNonEmpty(pi.Overlay, pi.Disposition, pi.Kind)
				c.Reason = pi.Reason
				break
			}
		}
		o.Candidates = append(o.Candidates, c)
	}
	// Bind the exact collected content, including coverage. The collection time is
	// excluded, so identical content collected twice has one revision.
	o.Revision = verifyflow.ContentRevision(*o)
	return o
}
