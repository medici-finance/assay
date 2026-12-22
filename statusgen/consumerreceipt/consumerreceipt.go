// Package consumerreceipt derives the consumer-receipt-v1 record
// (graph-execution/45): the fact that lets ONE named consumer start from a
// producer's landed delivery before the producer reaches `verified`.
//
// A receipt names the producer and its `version:`, the consumer and what it
// needs, the delivering PR, the mainline first-parent landing commit and that
// commit's first parent, the contract row and its result, and the main head it
// was derived against, sealed by a digest of those fields.
//
// Derive is read-only. It takes the delivery from the caller's resolver, but it
// never takes a contract result from the caller: the result comes only from the
// producer brief's Evidence row for its `contract:` row, read at the main head,
// whose own lines are every one blamed to the id-pinned verifier and whose
// Runner cell names the landing commit or a later commit on main's
// first-parent chain. A check run, a supplied digest or a supplied result is
// never consulted.
//
// Every outcome is exactly one of: a receipt, a hold with one code, or
// could-not-check with a reason. could-not-check never satisfies an edge.
package consumerreceipt

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/evidenceattr"
)

// Schema is the record's schema name.
const Schema = "consumer-receipt-v1"

// ReasonVerifierNotIDPinned is the could-not-check reason when the verifier
// match would be LOGIN-ONLY: a roster entry without a numeric id, or a GitLab
// verifier whose commit address cannot carry one.
const ReasonVerifierNotIDPinned = "verifier-not-id-pinned"

// Producer, Consumer, Delivery and Contract are the record's parts.
type Producer struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

type Consumer struct {
	ID    string `json:"id"`
	Needs string `json:"needs"`
}

type Delivery struct {
	PR            int    `json:"pr"`
	LandingCommit string `json:"landing_commit"`
	FirstParent   string `json:"first_parent"`
}

type Contract struct {
	Row    string `json:"row"`
	Result string `json:"result"`
	Source string `json:"source"`
	Runner string `json:"runner"`
}

// Receipt is one consumer-receipt-v1 record.
type Receipt struct {
	Schema   string   `json:"schema"`
	Producer Producer `json:"producer"`
	Consumer Consumer `json:"consumer"`
	Delivery Delivery `json:"delivery"`
	Contract Contract `json:"contract"`
	MainHead string   `json:"main_head"`
	Digest   string   `json:"digest"`
}

// ContractSource is the only contract-result source a receipt accepts.
const ContractSource = "evidence-row"

// Seal computes the digest over every field but the digest itself.
func (r Receipt) Seal() string {
	r.Digest = ""
	b, _ := json.Marshal(r)
	sum := sha256.Sum256(b)
	return "cr1-" + hex.EncodeToString(sum[:])[:24]
}

// DigestRe is the digest grammar.
var DigestRe = regexp.MustCompile(`^cr1-[0-9a-f]{24}$`)

// Outcome is the result of one derivation.
type Outcome struct {
	Receipt *Receipt `json:"receipt,omitempty"`
	// Hold is one of the five hold codes when the edge is held.
	Hold string `json:"hold,omitempty"`
	// CouldNotCheck is the reason the question could not be answered.
	CouldNotCheck string `json:"could_not_check,omitempty"`
	Why           string `json:"why,omitempty"`
}

// Observation is the outcome as the pure eligibility evaluator reads it.
func (o Outcome) Observation() evaluation.ReceiptObservation {
	switch {
	case o.Receipt != nil:
		return evaluation.ReceiptObservation{State: evaluation.StateSatisfied, Digest: o.Receipt.Digest,
			Landing: o.Receipt.Delivery.LandingCommit, Result: o.Receipt.Contract.Result, Why: o.Why}
	case o.Hold != "":
		return evaluation.ReceiptObservation{State: evaluation.StateUnsatisfied, Hold: o.Hold, Why: o.Why}
	default:
		return evaluation.ReceiptObservation{State: evaluation.StateCouldNotCheck, Reason: o.CouldNotCheck, Why: o.Why}
	}
}

// Delivery states a resolver reports.
const (
	Delivered  = "delivered"
	NoDelivery = "none"
	Partial    = "partial"
	Unreadable = "unreadable"
)

// Resolved is the delivering-PR resolver's answer for the producer.
type Resolved struct {
	State string
	PR    int
	// Commit is the forge's merge commit for PR, or its head when the forge
	// reported none. The landing commit is derived from it on main's
	// first-parent chain; it is never taken as the landing commit unchecked.
	Commit string
	Why    string
}

// CheckRun is a forge check run a caller may offer. Derive never reads it: a
// check run is not the contract source, whatever App posted it.
type CheckRun struct {
	Name, App, SHA, Conclusion string
}

// Input is one derivation's input.
type Input struct {
	Root       string // the git repository
	MainRef    string // the ref read as main; empty = refs/remotes/origin/main, else main
	ProducerID string
	// ProducerPath is the producer brief's path relative to Root.
	ProducerPath string
	ConsumerID   string
	// Handoffs are the producer's declared handoffs, as parsed at main head.
	Handoffs []evaluation.Handoff
	Delivery Resolved
	Policy   evidenceattr.Policy
	// Repo is the library repository at Root. Every ref, commit, parent,
	// message and file read goes through it; this package launches no process.
	// nil is could-not-check.
	Repo *gitcore.Repo
	// Blame is the caller's blame launch: `git blame --line-porcelain` output
	// for lines start..end of rel as commit rev holds it. nil is could-not-check.
	Blame func(rev, rel string, start, end int) (string, error)
	// Read reads a commit object's author header. nil is could-not-check.
	Read evidenceattr.CommitReader
	// Offered are values a caller supplied. Derive ignores every one: they are
	// carried only so a test can prove they are ignored.
	OfferedChecks []CheckRun
	OfferedResult string
	OfferedDigest string
}

func hold(code, why string) Outcome { return Outcome{Hold: code, Why: why} }
func unchecked(reason, why string) Outcome {
	return Outcome{CouldNotCheck: reason, Why: why}
}

// Derive computes the outcome for one producer→consumer handoff.
func Derive(in Input) Outcome {
	var h *evaluation.Handoff
	for i := range in.Handoffs {
		if in.Handoffs[i].Consumer == in.ConsumerID {
			h = &in.Handoffs[i]
			break
		}
	}
	if h == nil {
		return hold(evaluation.HoldReceiptWrongConsumer, fmt.Sprintf(
			"%s declares no handoff naming %s", in.ProducerID, in.ConsumerID))
	}
	switch in.Delivery.State {
	case Delivered:
	case NoDelivery, Partial:
		why := in.Delivery.Why
		if why == "" {
			why = in.Delivery.State + " delivery"
		}
		return hold(evaluation.HoldAwaitingDelivery, why)
	default:
		why := in.Delivery.Why
		if why == "" {
			why = "the delivering-PR resolver gave no answer"
		}
		return unchecked("delivery-unreadable", why)
	}

	if in.Repo == nil || in.Blame == nil || in.Read == nil {
		return unchecked("main-unreadable", "no repository reader was supplied")
	}
	g := gitReader{repo: in.Repo}
	main, err := g.mainRef(in.MainRef)
	if err != nil {
		return unchecked("main-unreadable", err.Error())
	}
	head, err := g.revParse(main)
	if err != nil {
		return unchecked("main-unreadable", err.Error())
	}
	landing, err := g.landing(in.Delivery.Commit, head)
	if err != nil {
		return unchecked("landing-unresolved", err.Error())
	}
	parent, err := g.firstParent(landing)
	if err != nil {
		return unchecked("landing-unresolved", fmt.Sprintf("landing commit %s has no first parent: %v", short(landing), err))
	}

	atHead, err := g.show(head, in.ProducerPath)
	if err != nil {
		return unchecked("producer-unreadable", err.Error())
	}
	atLanding, err := g.show(landing, in.ProducerPath)
	if err != nil {
		return unchecked("producer-unreadable", err.Error())
	}
	version := frontmatterValue(atHead, "version")
	if lv := frontmatterValue(atLanding, "version"); lv != version {
		return hold(evaluation.HoldReceiptStale, fmt.Sprintf(
			"producer version changed from %q at landing %s to %q on main", lv, short(landing), version))
	}
	if why, err := g.revertAfter(landing, head, in.ProducerPath, in.Delivery.PR); err != nil {
		return unchecked("main-unreadable", err.Error())
	} else if why != "" {
		return hold(evaluation.HoldReceiptStale, why)
	}

	if in.Policy.Unavailable != "" {
		return unchecked("verifier-unavailable", in.Policy.Unavailable)
	}
	if !in.Policy.IDPinned() {
		return unchecked(ReasonVerifierNotIDPinned, in.Policy.MatchStrengthNote())
	}

	row, err := g.contractRow(in, atHead, head, landing, h.Contract)
	if err != nil {
		return unchecked("evidence-unreadable", err.Error())
	}
	switch {
	case row.current == nil && row.stale != "":
		return hold(evaluation.HoldReceiptStale, fmt.Sprintf(
			"the contract row ran at %s, an earlier delivery; a later delivery landed at %s", row.stale, short(landing)))
	case row.current == nil:
		return hold(evaluation.HoldAwaitingContractRun, fmt.Sprintf(
			"no verifier-owned Evidence row %s at landing commit %s or a later mainline commit%s", h.Contract, short(landing), row.note()))
	}
	switch row.current.state {
	case "pass":
	case "fail":
		return hold(evaluation.HoldContractFailed, fmt.Sprintf("Evidence row %s reads %s", h.Contract, row.current.result))
	default:
		return hold(evaluation.HoldAwaitingContractRun, fmt.Sprintf("Evidence row %s reads %s", h.Contract, row.current.result))
	}

	r := Receipt{
		Schema:   Schema,
		Producer: Producer{ID: in.ProducerID, Version: version},
		Consumer: Consumer{ID: in.ConsumerID, Needs: h.Needs},
		Delivery: Delivery{PR: in.Delivery.PR, LandingCommit: landing, FirstParent: parent},
		Contract: Contract{Row: h.Contract, Result: row.current.result, Source: ContractSource, Runner: row.current.runner},
		MainHead: head,
	}
	r.Digest = r.Seal()
	return Outcome{Receipt: &r}
}

// ---- the contract row ------------------------------------------------------------

type rowHit struct {
	state, result, runner string
	// at is the Runner commit's place on main's first-parent chain counted
	// back from the head; exact says that commit is the landing commit.
	at    int
	exact bool
}

type rowScan struct {
	current *rowHit
	stale   string
	skipped []string
}

func (s rowScan) note() string {
	if len(s.skipped) == 0 {
		return ""
	}
	return " (ignored: " + strings.Join(s.skipped, "; ") + ")"
}

var runnerRe = regexp.MustCompile(`^(.+?)\s+@\s+([0-9a-f]{12})(\+dirty|\+unknown)?( .*)?$`)
var runnerSeparatorRe = regexp.MustCompile(`\s+@\s+`)
var runnerAttributionRe = regexp.MustCompile(`^(?: \(on-behalf-of human:[^\s()|]+\))?(?: \((?:forge-identity|ci-env|git-config)\))?$`)

// validRunnerProvenance follows verifyrun's runnerCellWithReads order. A
// could-not-check here describes the read recorder, not the contract result.
// Consume one complete token at the start so stray text cannot disappear.
func validRunnerProvenance(tail string) bool {
	if strings.HasPrefix(tail, " (reads ") {
		digest, reason, ok := evaluation.ReadSetToken(tail)
		if !ok || (digest == "" && strings.TrimSpace(reason) == "") {
			return false
		}
		tail, ok = strings.CutPrefix(tail, " "+evaluation.ReadSetCellToken(digest, reason))
		if !ok {
			return false
		}
	}
	return runnerAttributionRe.MatchString(tail)
}

// contractRow reads every Evidence row for the contract id at the main head and
// picks one of those that qualify. A row qualifies only when every one of its
// own lines is blamed to the id-pinned verifier and its Runner cell is a clean
// 12-character SHA naming a commit on main's first-parent chain from the head
// back to the landing commit, both included. The verifier runs at the head of
// main, so once anything else lands the landing commit itself is no longer a
// commit it can run at. A commit off that chain, such as one on a merged side
// branch, does not qualify. pickRow says which qualifying row stands.
func (g gitReader) contractRow(in Input, raw, head, landing, contract string) (rowScan, error) {
	var scan rowScan
	var chain []string
	var hits []rowHit
	start, end, ok := evidenceattr.EvidenceLineRange(raw)
	if !ok {
		return scan, nil
	}
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	resultIdx, runnerIdx, numIdx := -1, -1, -1
	inComment := false
	for n := start; n <= end && n <= len(lines); n++ {
		line := strings.TrimSpace(lines[n-1])
		if inComment {
			if strings.Contains(line, "-->") {
				inComment = false
			}
			continue
		}
		if strings.HasPrefix(line, "<!--") {
			inComment = !strings.Contains(line, "-->")
			continue
		}
		if !strings.HasPrefix(line, "|") {
			resultIdx, runnerIdx, numIdx = -1, -1, -1
			continue
		}
		cells := briefdoc.SplitRowEscaped(line)
		if isSeparator(cells) {
			continue
		}
		if n < len(lines) && isSeparator(briefdoc.SplitRowEscaped(strings.TrimSpace(lines[n]))) {
			resultIdx, runnerIdx, numIdx = -1, -1, -1
			for j, c := range cells {
				switch strings.ToLower(strings.TrimSpace(c)) {
				case "#", "item", "row":
					numIdx = j
				case "result":
					resultIdx = j
				case "runner":
					runnerIdx = j
				}
			}
			continue
		}
		if numIdx < 0 || resultIdx < 0 || runnerIdx < 0 || runnerIdx >= len(cells) || resultIdx >= len(cells) || numIdx >= len(cells) {
			continue
		}
		if briefdoc.NormalizeRowID(cells[numIdx]) != contract {
			continue
		}
		owned, why, err := g.ownedByVerifier(in, head, n)
		if err != nil {
			return scan, err
		}
		if !owned {
			scan.skipped = append(scan.skipped, fmt.Sprintf("line %d %s", n, why))
			continue
		}
		runner := strings.Trim(strings.TrimSpace(cells[runnerIdx]), "`")
		m := runnerRe.FindStringSubmatch(runner)
		if m == nil || runnerSeparatorRe.MatchString(m[1]) || !validRunnerProvenance(m[4]) {
			scan.skipped = append(scan.skipped, fmt.Sprintf("line %d Runner %q is not `<identity> @ <12-char SHA>`", n, runner))
			continue
		}
		if m[3] != "" {
			scan.skipped = append(scan.skipped, fmt.Sprintf("line %d Runner SHA carries %s", n, m[3]))
			continue
		}
		result := strings.Trim(strings.TrimSpace(cells[resultIdx]), "`")
		state, _, _ := strings.Cut(result, " ")
		if chain == nil {
			if chain, err = g.mainlineSince(head, landing); err != nil {
				return scan, err
			}
		}
		if at := chainIndex(chain, m[2]); at >= 0 {
			hits = append(hits, rowHit{state: state, result: result, runner: runner,
				at: at, exact: strings.HasPrefix(landing, m[2])})
			continue
		}
		if g.earlierDelivery(m[2], landing) {
			scan.stale = m[2]
			continue
		}
		scan.skipped = append(scan.skipped, fmt.Sprintf("line %d Runner names %s, not the landing commit or a later mainline commit", n, m[2]))
	}
	if len(hits) > 0 {
		scan.current = pickRow(hits)
		scan.stale = ""
	}
	return scan, nil
}

// pickRow chooses the row that stands among the qualifying rows, given in
// line order: the last row run at the landing commit when there is one,
// otherwise the row run at the most recent mainline commit, the later line on
// a tie. A failing row on a later line than that choice beats it, the last
// such failing row standing, so a pass never hides a failure recorded after it.
func pickRow(hits []rowHit) *rowHit {
	pick := -1
	for i, h := range hits {
		if h.exact {
			pick = i
		}
	}
	if pick < 0 {
		pick = 0
		for i, h := range hits {
			if h.at <= hits[pick].at {
				pick = i
			}
		}
	}
	for i := pick + 1; i < len(hits); i++ {
		if hits[i].state == "fail" {
			pick = i
		}
	}
	return &hits[pick]
}

// mainlineSince is main's first-parent chain from head back to landing, newest
// first, both included: every commit landing is an ancestor of, or equal to,
// that is itself an ancestor of, or equal to, head, without the commits of
// merged side branches.
func (g gitReader) mainlineSince(head, landing string) ([]string, error) {
	var chain []string
	found := false
	err := g.walkFirstParent(head, func(c string) (bool, error) {
		chain = append(chain, c)
		found = c == landing
		return !found, nil
	})
	if err == nil && !found {
		err = fmt.Errorf("landing commit %s is not on main's first-parent chain from %s", short(landing), short(head))
	}
	return chain, err
}

// chainIndex is the place in chain of the commit sha prefixes, or -1.
func chainIndex(chain []string, sha string) int {
	for i, c := range chain {
		if strings.HasPrefix(c, sha) {
			return i
		}
	}
	return -1
}

// ownedByVerifier blames the row's own line at the main head and requires its
// author to be the id-pinned verifier. The author is the commit object's own
// header (evidenceattr.RawLines), never what blame printed. An ambiguous header
// is an error, so the receipt is could-not-check: only the Evidence-actor lint
// reads one as unbacked.
func (g gitReader) ownedByVerifier(in Input, head string, n int) (bool, string, error) {
	out, err := in.Blame(head, in.ProducerPath, n, n)
	if err != nil {
		return false, "", err
	}
	bl, err := evidenceattr.RawLines(in.Root, out, false, in.Read)
	if err != nil {
		return false, "", err
	}
	if len(bl) == 0 {
		return false, "was not blamed", nil
	}
	for _, l := range bl {
		if l.Boundary {
			return false, "is a boundary line with no attributable commit", nil
		}
		v, why := in.Policy.Classify(l.Author.Name, l.Author.Email)
		if v != evidenceattr.VerifierActor {
			return false, why, nil
		}
	}
	return true, "", nil
}

func isSeparator(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" || strings.Trim(c, ":-") != "" {
			return false
		}
	}
	return true
}

// ---- git reads -------------------------------------------------------------------

// gitReader reads main through the library repository: typed reads only.
type gitReader struct{ repo *gitcore.Repo }

func (g gitReader) mainRef(ref string) (string, error) {
	if ref != "" {
		return ref, nil
	}
	for _, r := range []string{"refs/remotes/origin/main", "refs/heads/main"} {
		if ok, err := g.repo.CommitVerifyQuiet(r); err == nil && ok {
			return r, nil
		}
	}
	return "", fmt.Errorf("neither refs/remotes/origin/main nor refs/heads/main resolves")
}

// revParse resolves rev to its commit's full id.
func (g gitReader) revParse(rev string) (string, error) {
	ok, err := g.repo.CommitVerifyQuiet(rev)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%s does not name a commit", rev)
	}
	h, err := g.repo.Resolve(rev)
	if err != nil {
		return "", err
	}
	return h.String(), nil
}

func (g gitReader) show(rev, path string) (string, error) {
	return g.repo.FileAt(rev, path)
}

// firstParent returns c's first parent; a root commit has none.
func (g gitReader) firstParent(c string) (string, error) {
	ps, err := g.repo.ParentHashes(c)
	if err != nil {
		return "", err
	}
	if len(ps) == 0 {
		return "", fmt.Errorf("%s is a root commit", short(c))
	}
	return ps[0], nil
}

// walkFirstParent visits from, then each first parent in turn, newest first,
// until visit returns false or the root commit has been visited.
func (g gitReader) walkFirstParent(from string, visit func(c string) (bool, error)) error {
	for c := from; c != ""; {
		more, err := visit(c)
		if err != nil || !more {
			return err
		}
		ps, err := g.repo.ParentHashes(c)
		if err != nil {
			return err
		}
		c = ""
		if len(ps) > 0 {
			c = ps[0]
		}
	}
	return nil
}

// landing is the commit on main's FIRST-PARENT chain that brought commit in:
// commit itself when it is on that chain, otherwise the oldest first-parent
// commit whose history contains it. Walking back from head, every chain commit
// that contains commit is newer than the landing, so the walk stops at the
// first one that does not.
func (g gitReader) landing(commit, head string) (string, error) {
	if commit == "" {
		return "", fmt.Errorf("the resolver named no delivery commit")
	}
	full, err := g.revParse(commit)
	if err != nil {
		return "", fmt.Errorf("delivery commit %s is not in this repository: %v", short(commit), err)
	}
	landing := ""
	err = g.walkFirstParent(head, func(c string) (bool, error) {
		if c == full {
			landing = full
			return false, nil
		}
		in, err := g.repo.IsAncestorCached(full, c)
		if err != nil || !in {
			return false, err
		}
		landing = c
		return true, nil
	})
	if err != nil {
		return "", err
	}
	if landing == "" {
		return "", fmt.Errorf("delivery commit %s has not landed on main", short(full))
	}
	return landing, nil
}

// earlierDelivery reports whether sha (a Runner cell's commit prefix) names a
// first-parent mainline commit before landing: the contract row ran against
// main as an earlier delivery left it, and a later delivery has landed since. A
// commit that is not on main's first-parent chain (a branch head, an unrelated
// commit) is not an earlier delivery; its row is ignored.
func (g gitReader) earlierDelivery(sha, landing string) bool {
	if sha == "" || strings.HasPrefix(landing, sha) {
		return false
	}
	before, err := g.firstParent(landing)
	if err != nil {
		return false
	}
	found := false
	if err := g.walkFirstParent(before, func(c string) (bool, error) {
		found = strings.HasPrefix(c, sha)
		return !found, nil
	}); err != nil {
		return false
	}
	return found
}

// revertAfter describes how main undoes the delivery after landing, or returns ""
// when it does not. A revert can land on a pull request's side branch under any
// merge title, so every commit in landing..head is read, side branches included,
// and a revert is recognised three ways:
//   - a commit's message is git's own revert of the landing commit or of the
//     delivering pull request's merge;
//   - a commit's own change (against its first parent) is the inverse of the
//     delivery's change on every path the delivery changed;
//   - main's head holds every one of those paths as it was before the landing.
//
// The compared path set is the delivery's own change without the paths main's
// own process rewrites after landing (deliveryUndo): the producer brief, whose
// Evidence rows grow by design; the stream documents under docs/streams/, which
// a revert pull request routinely keeps and later pull requests edit again; and
// the delivery's changelog fragment, which every release cut deletes.
func (g gitReader) revertAfter(landing, head, producerPath string, pr int) (string, error) {
	before, err := g.firstParent(landing)
	if err != nil {
		return "", err
	}
	commits, err := g.repo.CommitRange(landing, head)
	if err != nil {
		return "", err
	}
	prMerge := fmt.Sprintf("Revert \"Merge pull request #%d ", pr)
	for _, c := range commits {
		if strings.Contains(c.Message, "This reverts commit "+landing) || (pr > 0 && strings.Contains(c.Message, prMerge)) {
			return fmt.Sprintf("commit %s on main reverts the delivery", short(c.ID)), nil
		}
	}
	undo, err := g.deliveryUndo(landing, before, producerPath)
	if err != nil || len(undo) == 0 {
		// empty only when the delivery changed no path at all: nothing to undo.
		return "", err
	}
	for _, c := range commits {
		if len(c.Parents) == 0 {
			continue
		}
		inv, err := g.inverts(c.Parents[0], c.ID, landing, before, undo)
		if err != nil {
			return "", err
		}
		if inv {
			return fmt.Sprintf("commit %s on main undoes the delivery's change", short(c.ID)), nil
		}
	}
	left, err := g.repo.DiffNameStatus(head, before)
	if err != nil {
		return "", err
	}
	for _, ch := range left {
		if _, ok := undo[ch.Path]; ok {
			return "", nil
		}
	}
	return fmt.Sprintf("main at %s holds none of the delivery's changes", short(head)), nil
}

// streamDocs is the repository-relative prefix of the stream documents: the
// board README, sibling briefs and stream registers a delivery may also edit.
const streamDocs = "docs/streams/"

// changelogDir holds the per-pull-request changelog fragments, flat under it.
// The release cut aggregates them and deletes every one, so a delivery's own
// fragment leaves main within days whether or not the delivery is reverted.
const changelogDir = "changelog/"

// isFragment reports whether p is a changelog fragment the release cut deletes:
// a top-level changelog/<slug>.md other than the directory's README.
func isFragment(p string) bool {
	rest, ok := strings.CutPrefix(p, changelogDir)
	return ok && rest != "README.md" && strings.HasSuffix(rest, ".md") && !strings.Contains(rest, "/")
}

// deliveryUndo is the change that would undo the delivery, path by path: the
// change from the landing commit back to its first parent, each path mapped to
// its status in that change. Every delivered path falls in exactly one of four
// sets, and the first non-empty one is compared:
//   - the delivered paths that main's process does not rewrite;
//   - the stream documents under docs/streams/, without the producer brief;
//   - the producer brief;
//   - the changelog fragments.
//
// So a revert that keeps the stream-document edits is judged on the paths it
// does undo, a release cut that deletes the fragment neither hides a later
// revert nor reads as one, and no delivery that changed a path is left with
// nothing to judge.
func (g gitReader) deliveryUndo(landing, before, producerPath string) (map[string]string, error) {
	changes, err := g.repo.DiffNameStatus(landing, before)
	if err != nil {
		return nil, err
	}
	sets := [4]map[string]string{{}, {}, {}, {}}
	for _, ch := range changes {
		i := 0
		switch {
		case ch.Path == producerPath:
			i = 2
		case strings.HasPrefix(ch.Path, streamDocs):
			i = 1
		case isFragment(ch.Path):
			i = 3
		}
		sets[i][ch.Path] = ch.Status
	}
	for _, set := range sets {
		if len(set) > 0 {
			return set, nil
		}
	}
	return sets[0], nil
}

// inverts reports whether commit c's own change against parent undoes the
// delivery on every path in undo: the same status on each path, a re-added
// or renamed-back path restored to its pre-landing content, and a modified
// path either restored exactly or changed by the delivery's patch reversed.
func (g gitReader) inverts(parent, c, landing, before string, undo map[string]string) (bool, error) {
	for p := range undo {
		// cheap skip: a path c leaves as it was rules c out without a tree diff.
		x, errX := g.repo.TreeishID(parent, p)
		y, errY := g.repo.TreeishID(c, p)
		if errX == nil && errY == nil && x == y {
			return false, nil
		}
	}
	changes, err := g.repo.DiffNameStatus(parent, c)
	if err != nil {
		return false, err
	}
	got := make(map[string]string, len(changes))
	for _, ch := range changes {
		got[ch.Path] = ch.Status
	}
	for p, status := range undo {
		if got[p] != status {
			return false, nil
		}
		switch status {
		case "D":
		case "M":
			same, err := g.reversesPatch(parent, c, landing, before, p)
			if err != nil || !same {
				return false, err
			}
		default: // "A", "R": the path comes back with its pre-landing content
			now, err := g.repo.TreeishID(c, p)
			if err != nil {
				return false, err
			}
			was, err := g.repo.TreeishID(before, p)
			if err != nil {
				return false, err
			}
			if now != was {
				return false, nil
			}
		}
	}
	return true, nil
}

// reversesPatch reports whether c's change to path p is the delivery's change
// to p reversed: the file restored exactly, or the same hunks with their line
// numbers moved by unrelated edits elsewhere in the file.
func (g gitReader) reversesPatch(parent, c, landing, before, p string) (bool, error) {
	ids := make([]string, 4)
	for i, rev := range []string{c, before, parent, landing} {
		id, err := g.repo.TreeishID(rev, p)
		if err != nil {
			return false, err
		}
		ids[i] = id
	}
	if ids[0] == ids[1] && ids[2] == ids[3] {
		return true, nil
	}
	theirs, err := g.repo.FileDiff(parent, c, p)
	if err != nil {
		return false, err
	}
	reversed, err := g.repo.FileDiff(landing, before, p)
	if err != nil {
		return false, err
	}
	return hunks(theirs) == hunks(reversed), nil
}

// hunks is a unified patch without its object ids and hunk line numbers.
func hunks(patch string) string {
	var b strings.Builder
	for _, line := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "index "):
			continue
		case strings.HasPrefix(line, "@@"):
			line = "@@"
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// frontmatterValue reads one top-level scalar from a brief's front matter.
func frontmatterValue(raw, key string) string {
	if !strings.HasPrefix(raw, "---\n") {
		return ""
	}
	body, _, ok := strings.Cut(raw[4:], "\n---")
	if !ok {
		return ""
	}
	for _, line := range strings.Split(body, "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}
