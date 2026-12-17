package main

// receiptpickup.go — the consumer-receipt recheck at pickup taken BEFORE
// the claim, beside the context pickup (pickup.go).
//
// A producer brief may declare `handoffs:` naming a consumer that can start from a
// consumer-receipt-v1 for the producer's landed delivery, before the producer is verified.
// The board admits the consumer on that receipt. Pickup does not trust the board's word,
// the caller's word or anything carried in the request: it derives every receipt that
// admits this consumer again, against main as this checkout last fetched it (pickup does
// not fetch), through `statusgen --eligibility
// --consumer-receipts --forge --json`, and
//
//   - admits a consumer whose every handoff edge still holds a current receipt, printing
//     each receipt's digest, landing commit and contract result once, carrying them into
//     the prompt (the first test runs against the landing commit) and recording the
//     digests in the dispatch record;
//   - holds a consumer whose receipt is no longer the current one, names another consumer,
//     or otherwise does not hold now, with the hold code and its owner, before any claim;
//   - holds a consumer whose receipt cannot be derived (statusgen missing, the forge
//     unreadable) as could-not-check. Never an admission by default.
//
// A tree in which no brief declares `handoffs:` never runs statusgen here: the dispatch is
// unchanged. The recheck applies to a fresh implementer dispatch; a resume (--pr) is not a
// pickup.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// receiptHeldMarker opens the refusal a receipt hold returns.
const receiptHeldMarker = "dispatch HELD on consumer receipt"

// receiptHandoff is one handoff edge of statusgen's eligibility JSON.
type receiptHandoff struct {
	Producer string `json:"producer"`
	Consumer string `json:"consumer"`
	Contract string `json:"contract"`
	State    string `json:"state"`
	Hold     string `json:"hold"`
	Owner    string `json:"owner"`
	Reason   string `json:"reason"`
	Digest   string `json:"digest"`
	Landing  string `json:"landing_commit"`
	Result   string `json:"result"`
	Next     string `json:"next"`
}

// receiptDigestRe is a consumer-receipt-v1 digest; anything else is not a receipt.
var receiptDigestRe = regexp.MustCompile(`^cr1-[0-9a-f]{24}$`)

// receiptLandingRe is a full commit id.
var receiptLandingRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// receiptBriefNameRe is a stream brief's file name; its number is the brief's.
var receiptBriefNameRe = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)

// consumerReceiptEligibility is the seam the pickup recheck calls; tests replace it.
var consumerReceiptEligibility = runConsumerReceiptEligibility

// runConsumerReceiptEligibility runs statusgen's eligibility with consumer receipts derived
// from the forge and returns its JSON. It is a read: the inherited environment, no handed-over
// credential, and statusgen writes nothing. Its one subprocess call is the audited guardRelay
// entry ruled in #8627.
func runConsumerReceiptEligibility(repoRoot string) ([]byte, error) {
	bin, err := lookPath(statusgenBinary)
	if err != nil {
		return nil, fmt.Errorf("%s is not on PATH", statusgenBinary)
	}
	res := runCmdEnv(repoRoot, nil, bin, "--root", repoRoot, "--eligibility", "--consumer-receipts", "--forge", "--json")
	if res.err != nil {
		return nil, fmt.Errorf("statusgen --eligibility failed: %s", res.run.Said())
	}
	return []byte(res.stdout), nil
}

// receiptPickupAdmit rechecks every handoff edge that admits this consumer. It returns nil
// when the dispatch is not a fresh implementer dispatch of a stream brief, or when the tree
// declares no handoff.
func receiptPickupAdmit(o dispatchOpts) ([]receiptHandoff, error) {
	if !workerKit(o.kit) || o.pr > 0 || strings.TrimSpace(o.brief) == "" {
		return nil, nil
	}
	brief := o.brief
	if !filepath.IsAbs(brief) {
		brief = filepath.Join(o.root, brief)
	}
	repoRoot, consumer, ok := streamBriefID(brief)
	if !ok || !treeDeclaresHandoffs(filepath.Join(repoRoot, "docs", "streams")) {
		return nil, nil
	}
	raw, err := consumerReceiptEligibility(repoRoot)
	if err != nil {
		return nil, holdReceipt("the receipts for %s could not be derived (%v): could-not-check", consumer, err)
	}
	var rows []struct {
		ID       string           `json:"id"`
		Handoffs []receiptHandoff `json:"handoffs"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, holdReceipt("the eligibility output for %s could not be read (%v): could-not-check", consumer, err)
	}
	found := false
	var admitted []receiptHandoff
	for _, r := range rows {
		if r.ID != consumer {
			continue
		}
		found = true
		for _, h := range r.Handoffs {
			switch {
			case h.Consumer != consumer:
				return nil, holdReceipt("the receipt from %s names consumer %s, not %s: receipt-wrong-consumer (owner: producer's author)",
					h.Producer, h.Consumer, consumer)
			case h.State == "satisfied" && receiptDigestRe.MatchString(h.Digest) && receiptLandingRe.MatchString(h.Landing):
				admitted = append(admitted, h)
			case h.Hold != "":
				return nil, holdReceipt("the receipt from %s is not current: %s (owner: %s; next: %s)", h.Producer, h.Hold, h.Owner, h.Next)
			default:
				why := h.Reason
				if why == "" {
					why = "no receipt"
				}
				return nil, holdReceipt("the receipt from %s cannot be confirmed: %s: could-not-check", h.Producer, why)
			}
		}
	}
	if !found {
		return nil, holdReceipt("statusgen reported no eligibility for %s, so its handoff edges cannot be confirmed: could-not-check", consumer)
	}
	sort.Slice(admitted, func(i, j int) bool { return admitted[i].Producer < admitted[j].Producer })
	return admitted, nil
}

// streamBriefID is the repository root and "<stream>/<NN>" of a brief at
// <root>/docs/streams/<stream>/brief-<NN>-*.md.
func streamBriefID(brief string) (root, id string, ok bool) {
	m := receiptBriefNameRe.FindStringSubmatch(filepath.Base(brief))
	streamDir := filepath.Dir(brief)
	streams := filepath.Dir(streamDir)
	docs := filepath.Dir(streams)
	if m == nil || filepath.Base(streams) != "streams" || filepath.Base(docs) != "docs" {
		return "", "", false
	}
	return filepath.Dir(docs), filepath.Base(streamDir) + "/" + m[1], true
}

// treeDeclaresHandoffs reports whether any stream brief's frontmatter has a top-level
// `handoffs:` key. It is the cheap gate in front of the forge-backed derivation.
func treeDeclaresHandoffs(streams string) bool {
	paths, _ := filepath.Glob(filepath.Join(streams, "*", "brief-*.md"))
	for _, p := range paths {
		if frontmatterHasKey(p, "handoffs:") {
			return true
		}
	}
	return false
}

func frontmatterHasKey(path, key string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // read-only; a close error changes no answer
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for n := 0; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), "\r")
		if n == 0 {
			if line != "---" {
				return false
			}
			continue
		}
		if line == "---" {
			return false
		}
		if strings.HasPrefix(line, key) {
			return true
		}
	}
	return false
}

func holdReceipt(format string, a ...any) error {
	return deskkit.Refused(fmt.Sprintf("%s — step %s: %s. Nothing was claimed and no worktree was created; this is a delay, "+
		"not a verdict. The receipt was derived again against main as this checkout last fetched it; a receipt or "+
		"digest supplied with the request is never read.", receiptHeldMarker, stepClaimAcquire, fmt.Sprintf(format, a...)))
}

// receiptDigests is the dispatch record's consumer_receipt_digest value, "" when none.
func receiptDigests(rs []receiptHandoff) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Digest)
	}
	return strings.Join(out, ",")
}

// receiptSummary is the one line an admitted pickup prints per receipt.
func receiptSummary(r receiptHandoff) string {
	return fmt.Sprintf("consumer receipt %s from %s: landing commit %s, contract row %s %s",
		r.Digest, r.Producer, r.Landing, r.Contract, r.Result)
}

// writeConsumerReceipts carries the admitted receipts into an implementer prompt.
func writeConsumerReceipts(b *strings.Builder, o dispatchOpts, rs []receiptHandoff) {
	if len(rs) == 0 || !workerKit(o.kit) {
		return
	}
	b.WriteString("\n## Consumer receipt\n\n")
	b.WriteString("This brief starts from a producer's landed delivery before that producer is verified. deskdispatch " +
		"derived each receipt again before the claim, against main as its checkout last fetched it, and admitted it.\n\n")
	for _, r := range rs {
		fmt.Fprintf(b, "- `%s`: producer %s, landing commit `%s`, contract row %s %s\n", r.Digest, r.Producer, r.Landing, r.Contract, r.Result)
	}
	b.WriteString("\nRun your first test against the landing commit above, before any other change. The producer is not " +
		"verified: if its verification fails or its delivery is reverted, the receipt goes stale and this work waits.\n")
}
