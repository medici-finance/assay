package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// The machine-read queues: what may be started, what waits for a verdict, what waits for a cluster.

// open loads the active streams for a report, with their brief files joined in when typed is set.
func (v *View) open(typed bool) error {
	if err := v.load(); err != nil {
		return err
	}
	v.checked, v.universe = v.streams, v.streams
	if typed {
		v.attachPlaceholders()
		briefFiles(v)
	}
	return nil
}

func failed(code int, err error) int {
	fmt.Fprintln(os.Stderr, "statusgen:", err)
	return code
}

func emitJSON(value any) int {
	out, err := json.Marshal(value)
	if err != nil {
		return failed(1, err)
	}
	fmt.Println(string(out))
	return 0
}

type dispatchRow struct {
	Receipts     string `json:"receiptDigest,omitempty"`
	Brief        string `json:"brief"`
	Stream       string `json:"stream"`
	Status       string `json:"status"`
	Score        int    `json:"score"`
	BlockedCount int    `json:"blockedCount"`
	Repo         string `json:"repo,omitempty"`
	CriticalArm  string `json:"criticalArm,omitempty"`
	DriveSlug    string `json:"driveSlug,omitempty"`
}

// DispatchList prints Next-up for the program that starts workers.
func (v *View) DispatchList() int {
	const workers = 6 // how many may be on drives at once
	if err := v.open(true); err != nil {
		return failed(1, err)
	}
	v.applyFindings()
	for _, s := range v.streams {
		s.LastTouch = v.lastTouched("docs/streams/" + filepath.Base(s.Dir))
	}
	held := v.claims()
	if !held.known && v.RequireClaims {
		return failed(1, fmt.Errorf("--next-up: claim filtering could not be established and --require-claims is set: %s", held.why()))
	}
	if d := strings.TrimSpace(held.decayed); d != "" {
		fmt.Fprintf(os.Stderr, "statusgen: --next-up: "+"could-not-check: claims not decayed — %s. Branches whose PR/merge request has already merged or closed are still counted as claims, so the briefs they hold may be silently held back (HeldByStreamCap) and the Next-up rows below are a SUBSET, not the full dispatchable set"+"\n", d)
	}
	mergedInSiblings(v)
	v.applyHolds(true)
	n := v.nextUp()
	repo, _ := v.rootRepo()
	out := struct {
		Handoffs             []handoffState `json:"handoffs,omitempty"`
		Repo                 string         `json:"repo,omitempty"`
		Rows                 []dispatchRow  `json:"rows"`
		Eligible             int            `json:"eligible"`
		Shown                int            `json:"shown"`
		Span                 int            `json:"span"`
		HeldByStreamCap      int            `json:"heldByStreamCap"`
		HeldBySpan           int            `json:"heldBySpan"`
		HeldByDriveCap       int            `json:"heldByDriveCap"`
		ClaimsKnown          bool           `json:"claimsKnown"`
		ClaimsReason         string         `json:"claimsReason,omitempty"`
		SerializedUnknown    []string       `json:"serializedUnknown,omitempty"`
		MeasuresGated        []string       `json:"measuresGated,omitempty"`
		MeasuresUnknown      []string       `json:"measuresUnknown,omitempty"`
		DriveWorkerCap       int            `json:"driveWorkerCap,omitempty"`
		DriveInFlight        int            `json:"driveInFlight,omitempty"`
		HeldByDriveWorkerCap int            `json:"heldByDriveWorkerCap,omitempty"`
		DriveWorkerUnknown   string         `json:"driveWorkerUnknown,omitempty"`
		MainHealth           string         `json:"mainHealth,omitempty"`
	}{Handoffs: v.awaited(), Repo: repo, Rows: []dispatchRow{}, Eligible: n.eligible, Span: v.Span, HeldByStreamCap: n.cappedTotal(),
		HeldByDriveCap: n.overDrive, ClaimsKnown: held.known, SerializedUnknown: n.unserialized, MeasuresGated: n.drained, MeasuresUnknown: n.unmeasured}
	out.HeldBySpan = n.heldBack() - out.HeldByStreamCap - n.overDrive
	if !held.known {
		out.ClaimsReason = held.why()
	}
	active := v.drives().active
	if len(active) > 0 && len(v.streams) > 0 {
		out.DriveWorkerCap, out.MainHealth = workers, v.MainHealth.String()
		for id := range held.held {
			stream, _, _ := strings.Cut(id, "/")
			if slices.ContainsFunc(active, func(d *drive) bool { return d.covers(stream, id) }) {
				out.DriveInFlight++
			}
		}
		if !held.known {
			out.DriveWorkerUnknown = "claim filtering did not run (" + held.why() +
				") — in-flight drive work cannot be counted, so no drive pick is offered for dispatch"
		}
	}
	free := max(workers-out.DriveInFlight, 0)
	for _, p := range n.picks {
		if p.boost > 0 {
			if free <= 0 || !held.known {
				out.HeldByDriveWorkerCap++
				continue
			}
			free--
		}
		out.Rows = append(out.Rows, dispatchRow{v.receiptsOf(p.id()), p.id(), p.s.Name, p.b.Status, p.score + p.boost, v.scorer().waiting(v.scorer().needs, p.id()),
			repo, p.critical, p.drive})
	}
	out.Shown = len(out.Rows)
	return emitJSON(out)
}

// handoffState is an edge that a handoff decides: the receipt of the producer's delivery, or what stands in its way.
type handoffState struct {
	Producer string `json:"producer"`
	Consumer string `json:"consumer"`
	Needs    string `json:"needs"`
	Contract string `json:"contract"`
	State    string `json:"state"`
	Hold     string `json:"hold,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Landing  string `json:"landing_commit,omitempty"`
	Result   string `json:"result,omitempty"`
	Next     string `json:"next,omitempty"`
	why      string
}

func (h handoffState) hold() Hold {
	reason := h.Reason
	if h.Hold != "" {
		reason = "handoff: " + h.Hold
	}
	return Hold{Ref: h.Producer, Type: "build-dep", Reason: reason, State: h.State, Hold: h.Hold, Owner: h.Owner, why: h.why}
}

// cells is how the edge reads in a table: what is known, and who acts next.
func (h handoffState) cells() (state, owner string) {
	switch {
	case h.State == satisfied:
		return fmt.Sprintf("receipt `%s` @ `%.7s` (row %s %s)", h.Digest, h.Landing, h.Contract, h.Result), "consumer's worker"
	case h.Hold != "":
		return "`" + h.Hold + "`", h.Owner
	}
	return fmt.Sprintf("could-not-check (`%s`)", h.Reason), "—"
}

var holdNextActs = map[string]string{
	awaitingDelivery:    "land the producer's delivery",
	awaitingContractRun: "record the contract row at the landing commit or a later commit on main's first-parent chain",
	contractFailed:      "repair the producer through the verifier blocker route",
	receiptStale:        "re-derive after the version bump, revert or later delivery",
	wrongConsumer:       "correct the producer's handoffs:",
}

// receipts derives the receipt of every handoff whose producer is still open; it asks the forge, so only when told to.
func (v *View) receipts() map[string]*receiptAnswer {
	return once(v, "receipts", func() map[string]*receiptAnswer {
		all := map[string]*receiptAnswer{}
		if !v.Receipts {
			return all
		}
		for _, s := range v.universe {
			for _, b := range s.Briefs {
				for _, h := range b.Handoffs {
					if !settled(b.Status) {
						all[s.Name+"/"+b.Num+"->"+h.Consumer] = v.receipt(s, b.Num, h.Consumer)
					}
				}
			}
		}
		return all
	})
}

// handoff is the edge from producer to consumer, if the producer declares one.
func (v *View) handoff(producer, consumer string) *handoffState {
	b := v.ownBrief(producer)
	if b == nil {
		return nil
	}
	i := slices.IndexFunc(b.Handoffs, func(h Handoff) bool { return h.Consumer == consumer })
	if i < 0 {
		return nil
	}
	h := &handoffState{Producer: producer, Consumer: consumer, Needs: b.Handoffs[i].Needs, Contract: b.Handoffs[i].Contract, State: couldNotCheck}
	switch a := v.receipts()[producer+"->"+consumer]; {
	case a == nil:
		h.Reason, h.Next = "receipt-unavailable-offline", "derive receipts with --consumer-receipts --forge"
	case a.Receipt != nil:
		h.State, h.Digest, h.Landing, h.Result = satisfied, a.Receipt.Digest, a.Receipt.Delivery.Landing, a.Receipt.Contract.Result
		h.Next = "pick up; the first consumer test runs against the landing commit"
	case a.Hold != "":
		h.State, h.Hold, h.Owner, h.Next, h.why = unsatisfied, a.Hold, holdOwners[a.Hold], holdNextActs[a.Hold], a.Why
	default:
		h.Reason, h.Next, h.why = a.CouldNotCheck, "fix the named reason, then re-derive", a.Why
	}
	return h
}

// receiptsOf names the receipts that let a brief start.
func (v *View) receiptsOf(id string) string {
	var digests []string
	if e := v.eligibility()[id]; e != nil {
		for _, h := range e.handoffs {
			if h.Digest != "" {
				digests = append(digests, h.Digest)
			}
		}
	}
	return strings.Join(digests, ",")
}

// awaited is every handoff a brief not yet started waits for.
func (v *View) awaited() (out []handoffState) {
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			if e := v.eligibility()[s.Name+"/"+b.Num]; b.Status == "todo" && e != nil {
				out = append(out, e.handoffs...)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b handoffState) int {
		if a.Consumer != b.Consumer {
			return strings.Compare(a.Consumer, b.Consumer)
		}
		return strings.Compare(a.Producer, b.Producer)
	})
	return out
}

// startAnswer is whether one brief may start, and what holds it.
type startAnswer struct {
	ID       string         `json:"id"`
	Verdict  string         `json:"verdict"`
	Holds    []Hold         `json:"holds,omitempty"`
	Notices  []Hold         `json:"notices,omitempty"`
	Handoffs []handoffState `json:"handoffs,omitempty"`
}

// mayStart is nil for a brief that is not on the board.
func (v *View) mayStart(id string) *startAnswer {
	e := v.eligibility()[id]
	if e == nil {
		return nil
	}
	a := &startAnswer{id, "eligible", e.Holds, e.Notices, e.handoffs}
	if len(e.Holds) > 0 {
		a.Verdict = "held"
	} else if len(e.Notices) > 0 {
		a.Verdict = "eligible-with-notice"
	}
	return a
}

// EligibilityReport says for every brief what still holds it.
func (v *View) EligibilityReport() int {
	if err := v.open(true); err != nil {
		return failed(2, err)
	}
	list := func(lead string, holds []Hold) string {
		if len(holds) == 0 {
			return ""
		}
		names := []string{}
		for _, h := range holds {
			names = append(names, h.Ref+"("+h.State+")")
		}
		return lead + strings.Join(names, ", ")
	}
	rows := []*startAnswer{}
	for _, id := range slices.Sorted(maps.Keys(v.eligibility())) {
		rows = append(rows, v.mayStart(id))
	}
	if v.JSON {
		return emitJSON(rows)
	}
	for _, a := range rows {
		fmt.Printf("%s  %s%s%s\n", a.ID, a.Verdict, list("  held by ", a.Holds), list("  feather ", a.Notices))
	}
	for _, h := range v.awaited() {
		state, owner := h.cells()
		fmt.Printf("waiting-on-delivery  %s <- %s  %s  owner: %s  next: %s\n", h.Consumer, h.Producer, state, owner, h.Next)
	}
	return 0
}

// gateRows is every brief waiting for a verdict, by score.
func (v *View) gateRows() (rows []gateRow) {
	for _, s := range v.streams {
		for i := range s.Briefs {
			if b := &s.Briefs[i]; in(b.Status, "implemented", "verified") {
				g := gateRow{pick: pick{s: s, b: b}, place: v.placed(s, b)}
				g.score, g.blocked = v.scorer().score(s, b)
				rows = append(rows, g)
			}
		}
	}
	slices.SortFunc(rows, func(a, b gateRow) int {
		if d := b.score - a.score; d != 0 {
			return d
		}
		return strings.Compare(a.s.Name+"\x00"+a.b.Num, b.s.Name+"\x00"+b.b.Num)
	})
	return rows
}

// waitNames are the queues as the verify desk's reader knows them, by the wait constants.
var waitNames = []string{"could-not-check", "human gate", "implementer rework", "environment-blocked", "runner-pending", "desk-actionable"}

func (p placement) class(act string) string {
	switch p.queue {
	case waitPaused:
		return "paused"
	case waitParked:
		return "parked"
	case waitDesk:
		if strings.HasPrefix(act, "gather the close-gate witnesses before sign-off: run ") {
			return "dispatch-for-evidence"
		}
		return "judgment-dispatch"
	case waitRunner:
		if p.owner == "verify runner" {
			return "runnable-offline"
		}
		return "continuation"
	case waitRework:
		return "continuation"
	case waitHuman, waitEnv:
		return "human-action"
	}
	return "unreadable"
}

// GateScores prints the verification queue for the verify desk.
func (v *View) GateScores() int {
	if err := v.open(true); err != nil {
		return failed(1, err)
	}
	type row struct {
		Brief             string `json:"brief"`
		Score             int    `json:"score"`
		BlockedCount      int    `json:"blockedCount"`
		Stream            string `json:"stream"`
		Status            string `json:"status"`
		Repo              string `json:"repo,omitempty"`
		QueueVersion      int    `json:"queueVersion"`
		QueueClass        string `json:"queueClass"`
		QueueBucket       string `json:"queueBucket,omitempty"`
		QueueOwner        string `json:"queueOwner,omitempty"`
		QueueNextAct      string `json:"queueNextAct,omitempty"`
		QueueGate         string `json:"queueGate,omitempty"`
		QueueRisk         bool   `json:"queueRisk"`
		QueueIrreversible bool   `json:"queueIrreversible"`
		QueueValid        bool   `json:"queueValid"`
		QueueWhy          string `json:"queueWhy,omitempty"`
	}
	repo, _ := v.rootRepo()
	rows := []row{}
	for _, g := range v.gateRows() {
		p := g.place
		r := row{Brief: g.id(), Score: g.score, BlockedCount: g.blocked, Stream: g.s.Name, Status: g.b.Status, Repo: repo, QueueVersion: 1,
			QueueGate: p.gate, QueueRisk: p.risky, QueueIrreversible: p.irreversible, QueueValid: p.queue != waitUnchecked}
		if p.queue < waitPaused {
			r.QueueBucket, r.QueueOwner, r.QueueNextAct = waitNames[p.queue], p.owner, p.act()
		}
		if r.QueueClass = p.class(r.QueueNextAct); !r.QueueValid {
			r.QueueWhy = strings.TrimPrefix(r.QueueNextAct, "could-not-check: ")
		}
		rows = append(rows, r)
	}
	return emitJSON(rows)
}

// ClusterQueue prints the implemented briefs whose only open rows need the cluster.
func (v *View) ClusterQueue() int {
	if err := v.open(false); err != nil {
		return failed(1, err)
	}
	type entry struct {
		Brief      string   `json:"brief"`
		Stream     string   `json:"stream"`
		Status     string   `json:"status"`
		Repo       string   `json:"repo,omitempty"`
		Probes     []string `json:"probes"`
		Gate       string   `json:"gate"`
		Completion string   `json:"completion"`
	}
	out := []entry{}
	for _, s := range v.streams {
		for _, path := range v.briefPaths(s) {
			bf, err := v.brief(path)
			num, _ := briefNum(path)
			row := s.row(num)
			if err != nil || bf == nil || row == nil || row.Status != "implemented" {
				continue
			}
			probes, parked := map[string]bool{}, map[string]bool{}
			briefdoc.VerifyTable(bf.Verify, func(r briefdoc.RowCells) {
				found := probeScriptRe.FindAllString(strings.TrimSpace(r.Command), -1)
				if rowClass(r.Classed, r.Class) == classCluster && len(found) > 0 {
					probes[filepath.Base(found[len(found)-1])] = true
				}
			})
			for _, m := range clusterMarkRe.FindAllStringSubmatch(bf.Evidence, -1) {
				parked[strings.TrimSpace(m[1])] = true
			}
			names := slices.Sorted(maps.Keys(probes))
			if len(names) == 0 || briefdoc.LastVerdict(bf.Evidence, false) == briefdoc.VerdictFail ||
				slices.ContainsFunc(names, func(p string) bool { return !parked[p] }) {
				continue
			}
			repo := ""
			if repoSlugRe.MatchString(s.Repo) {
				repo = s.Repo
			}
			e := entry{s.Name + "/" + num, s.Name, "implemented", repo, names, bf.Gate, "evidence-only"}
			if bf.Gate == "model" && len(bf.Risk) > 0 && !bf.anyRisk() {
				e.Completion = "flip"
			}
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b entry) int { return strings.Compare(a.Brief, b.Brief) })
	return emitJSON(out)
}
