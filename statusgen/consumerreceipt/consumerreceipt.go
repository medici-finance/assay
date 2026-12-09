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
// Runner cell names the landing commit. A check run, a supplied digest or a
// supplied result is never consulted.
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
	if rv, err := g.revertAfter(landing, head, in.Delivery.PR); err != nil {
		return unchecked("main-unreadable", err.Error())
	} else if rv != "" {
		return hold(evaluation.HoldReceiptStale, fmt.Sprintf("commit %s on main reverts the delivery", short(rv)))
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
			"no verifier-owned Evidence row %s at landing commit %s%s", h.Contract, short(landing), row.note()))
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

var runnerRe = regexp.MustCompile(`^(.+?)\s+@\s+([0-9a-f]{12})(\+dirty|\+unknown)?$`)

// contractRow reads every Evidence row for the contract id at the main head and
// keeps the last that qualifies. A row qualifies only when every one of its own
// lines is blamed to the id-pinned verifier and its Runner cell is a clean
// 12-character SHA naming the landing commit.
func (g gitReader) contractRow(in Input, raw, head, landing, contract string) (rowScan, error) {
	var scan rowScan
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
		if m == nil {
			scan.skipped = append(scan.skipped, fmt.Sprintf("line %d Runner %q is not `<identity> @ <12-char SHA>`", n, runner))
			continue
		}
		if m[3] != "" {
			scan.skipped = append(scan.skipped, fmt.Sprintf("line %d Runner SHA carries %s", n, m[3]))
			continue
		}
		result := strings.Trim(strings.TrimSpace(cells[resultIdx]), "`")
		state, _, _ := strings.Cut(result, " ")
		if strings.HasPrefix(landing, m[2]) {
			scan.current = &rowHit{state: state, result: result, runner: runner}
			continue
		}
		if g.earlierDelivery(m[2], landing) {
			scan.stale = m[2]
			continue
		}
		scan.skipped = append(scan.skipped, fmt.Sprintf("line %d Runner names %s, not the landing commit", n, m[2]))
	}
	if scan.current != nil {
		scan.stale = ""
	}
	return scan, nil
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

// revertAfter returns a first-parent commit after landing that reverts it.
func (g gitReader) revertAfter(landing, head string, pr int) (string, error) {
	prMerge := fmt.Sprintf("Revert \"Merge pull request #%d ", pr)
	rv := ""
	err := g.walkFirstParent(head, func(c string) (bool, error) {
		if c == landing {
			return false, nil
		}
		body, err := g.repo.CommitMessage(c)
		if err != nil {
			return false, err
		}
		if strings.Contains(body, "This reverts commit "+landing) || (pr > 0 && strings.Contains(body, prMerge)) {
			rv = c
			return false, nil
		}
		return true, nil
	})
	return rv, err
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
