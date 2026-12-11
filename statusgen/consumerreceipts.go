package main

// consumerreceipts.go — the caller side of the consumer receipt
// (graph-execution/45). The pure derivation lives in statusgen/consumerreceipt;
// this file resolves the producer's delivering PR with the existing resolver
// (decideModelFlip), reads the producer brief at the main head, and hands the
// eligibility evaluator one observation per declared handoff.
//
// Offline is the default: with no observer wired, no receipt is derived and
// every handoff edge is could-not-check `receipt-unavailable-offline`, so the
// consumer waits exactly as it did before handoffs existed.

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/statusgen/consumerreceipt"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

// receiptDeriver derives one producer→consumer outcome. nil means offline.
type receiptDeriver func(s *Stream, producerNum, consumer string) consumerreceipt.Outcome

// receiptDeriverForRun is set only by `--consumer-receipts --forge` (or the
// `receipt` verb). Tests substitute a fake.
var receiptDeriverForRun receiptDeriver

// observeReceipts derives every receipt a declared handoff could need: one per
// handoff on a producer that is not yet done/verified. nil when offline.
func observeReceipts(streams []*Stream) map[string]evaluation.ReceiptObservation {
	if receiptDeriverForRun == nil {
		return nil
	}
	var out map[string]evaluation.ReceiptObservation
	for _, s := range streams {
		for i := range s.Briefs {
			b := &s.Briefs[i]
			if len(b.Handoffs) == 0 || b.Status == "done" || b.Status == "verified" {
				continue
			}
			id := s.Name + "/" + b.Num
			for _, h := range b.Handoffs {
				if out == nil {
					out = map[string]evaluation.ReceiptObservation{}
				}
				out[evaluation.ReceiptKey(id, h.Consumer)] = receiptDeriverForRun(s, b.Num, h.Consumer).Observation()
			}
		}
	}
	return out
}

// liveReceiptDeriver resolves the delivery through the forge and derives the
// receipt against the repository's main.
func liveReceiptDeriver(s *Stream, producerNum, consumer string) consumerreceipt.Outcome {
	in, out := liveReceiptInput(s, producerNum, consumer)
	if out != nil {
		return *out
	}
	return consumerreceipt.Derive(in)
}

func liveReceiptInput(s *Stream, producerNum, consumer string) (consumerreceipt.Input, *consumerreceipt.Outcome) {
	id := s.Name + "/" + producerNum
	fail := func(reason, why string) (consumerreceipt.Input, *consumerreceipt.Outcome) {
		return consumerreceipt.Input{}, &consumerreceipt.Outcome{CouldNotCheck: reason, Why: why}
	}
	path := findBriefFile(s.Dir, producerNum)
	if path == "" {
		return fail("producer-unreadable", fmt.Sprintf("no brief file for %s under %s", id, s.Dir))
	}
	read := gitCoreFor(s.Root)
	switch {
	case read.err != nil:
		return fail("main-unreadable", fmt.Sprintf("%s is not a readable git repository: %v", s.Root, read.err))
	case read.native != "":
		// No native fallback: the receipt's reads are typed library reads only.
		return fail("main-unreadable", "the repository profile is outside the library's qualified reads: "+read.native)
	}
	top := read.top
	rel, err := relUnder(top, path)
	if err != nil {
		return fail("producer-unreadable", err.Error())
	}
	// Every read below pairs path with top, which is absolute and
	// symlink-resolved. Under a relative --root (the default `.` included)
	// path is relative to the working directory, so re-anchor it at top
	// (#8647).
	path = filepath.Join(top, filepath.FromSlash(rel))
	mainRef := ""
	for _, r := range []string{"refs/remotes/origin/main", "refs/heads/main"} {
		if ok, err := read.repo.CommitVerifyQuiet(r); err == nil && ok {
			mainRef = r
			break
		}
	}
	if mainRef == "" {
		return fail("main-unreadable", "neither refs/remotes/origin/main nor refs/heads/main resolves")
	}
	raw, err := read.repo.FileAt(mainRef, rel)
	if err != nil {
		return fail("producer-unreadable", fmt.Sprintf("%s is not on main: %v", rel, err))
	}
	bf, ok, err := parseBriefFileBytes(path, []byte(raw))
	if err != nil || !ok || bf == nil {
		return fail("producer-unreadable", fmt.Sprintf("the producer brief at main does not parse: %v", err))
	}
	rev := modelReviewer()
	src := liveModelFlipSource(rev.Forge, "")
	return consumerreceipt.Input{
		Root:         top,
		MainRef:      mainRef,
		ProducerID:   id,
		ProducerPath: rel,
		ConsumerID:   consumer,
		Handoffs:     evaluationHandoffs(bf.Handoffs),
		Delivery:     resolveProducerDelivery(top, s, path, id, bf, src, rev),
		Policy:       evidenceActorPolicyFromRoster().attr(),
		Repo:         read.repo,
		Blame: func(rev, rel string, start, end int) (string, error) {
			return blameEvidenceOutput(top, rev, rel, start, end)
		},
		Read: rawCommitAuthor,
	}, nil
}

// resolveProducerDelivery asks the existing delivering-PR resolver which merged
// PR delivered the producer. Evidence is passed empty: the receipt reads its
// contract result from one row on its own, and a held row elsewhere in the
// section is not a delivery question.
func resolveProducerDelivery(root string, s *Stream, path, id string, bf *BriefFile, src modelFlipSource, rev reviewerIdentity) consumerreceipt.Resolved {
	res := decideModelFlip(root, s, path, id, "", briefFilesOf(bf), src, rev)
	switch res.Outcome {
	case flipDone:
	case flipRefused:
		return consumerreceipt.Resolved{State: consumerreceipt.NoDelivery, Why: "no approved delivery: " + res.Reason}
	default:
		if strings.HasPrefix(res.Reason, "no merged pull request") || strings.HasPrefix(res.Reason, "no PR touches") {
			return consumerreceipt.Resolved{State: consumerreceipt.NoDelivery, Why: res.Reason}
		}
		return consumerreceipt.Resolved{State: consumerreceipt.Unreadable, Why: res.Reason}
	}
	repo := s.Repo
	if repo == "" {
		repo = scanEffectiveConfig().HomeRepo
	}
	if readDeclaredPartials(s.Root, repo).partial(res.PR, id) {
		return consumerreceipt.Resolved{State: consumerreceipt.Partial, PR: res.PR,
			Why: fmt.Sprintf("PR #%d is declared a partial delivery of %s", res.PR, id)}
	}
	commit := res.SHA
	if shape, err := src.PRShape(repo, res.PR); err == nil && shape.MergeCommit != "" {
		commit = shape.MergeCommit
	}
	return consumerreceipt.Resolved{State: consumerreceipt.Delivered, PR: res.PR, Commit: commit}
}

// relUnder returns path relative to top, slash-separated, or an error when
// path is outside top. Either argument may be relative to the working
// directory: both are made absolute and symlink-resolved before they are
// compared, so a relative --root inside the tree is not refused (#8647).
// filepath.Abs cleans ".." lexically before symlinks are resolved, so a
// relative path whose ".." crosses a symlink can still be refused; that
// fails closed as producer-unreadable.
func relUnder(top, path string) (string, error) {
	a, err := absReal(top)
	if err != nil {
		return "", err
	}
	b, err := absReal(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(a, b)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("%s is outside %s", path, top)
	}
	return filepath.ToSlash(rel), nil
}

// absReal is p made absolute against the working directory, then
// symlink-resolved.
func absReal(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// absOrSelf is p made absolute against the working directory, or p unchanged
// when the working directory cannot be read.
func absOrSelf(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// runReceipt is `statusgen receipt --producer <id> --consumer <id> [--json]`:
// read-only; it prints the receipt or the hold or could-not-check. Exit 0 for a
// receipt, 1 for a hold, 2 for could-not-check or a usage error.
func runReceipt(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("receipt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	producer := fs.String("producer", "", "producer brief as <stream>/<NN>")
	consumer := fs.String("consumer", "", "consumer brief as <stream>/<NN>")
	jsonOut := fs.Bool("json", false, "print the outcome as JSON")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *producer == "" || *consumer == "" || fs.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "receipt: usage: statusgen receipt --producer <stream>/<NN> --consumer <stream>/<NN> [--json]")
		return 2
	}
	streams, _, err := loadHydratedStreams(*root)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "receipt: could-not-check:", err)
		return 2
	}
	stream, num, _ := strings.Cut(*producer, "/")
	var s *Stream
	for _, c := range streams {
		if c.Name == stream {
			s = c
			break
		}
	}
	if s == nil || num == "" {
		_, _ = fmt.Fprintf(stderr, "receipt: could-not-check: no stream %q in %s\n", stream, *root)
		return 2
	}
	deriver := receiptDeriverForRun
	if deriver == nil {
		deriver = liveReceiptDeriver
	}
	o := deriver(s, num, *consumer)
	return printReceiptOutcome(out, o, *jsonOut)
}

func printReceiptOutcome(out io.Writer, o consumerreceipt.Outcome, jsonOut bool) int {
	code := 2
	switch {
	case o.Receipt != nil:
		code = 0
	case o.Hold != "":
		code = 1
	}
	var line string
	switch {
	case jsonOut:
		b, _ := json.MarshalIndent(o, "", "  ")
		line = string(b) + "\n"
	case o.Receipt != nil:
		r := o.Receipt
		line = fmt.Sprintf("%s %s -> %s  digest=%s  landing=%s  first-parent=%s  pr=#%d  contract=row %s %s (%s)\n",
			r.Schema, r.Producer.ID, r.Consumer.ID, r.Digest, r.Delivery.LandingCommit, r.Delivery.FirstParent,
			r.Delivery.PR, r.Contract.Row, r.Contract.Result, r.Contract.Source)
	case o.Hold != "":
		line = fmt.Sprintf("hold %s (owner: %s) — %s\n", o.Hold, evaluation.HoldOwner(o.Hold), o.Why)
	default:
		line = fmt.Sprintf("could-not-check %s — %s\n", o.CouldNotCheck, o.Why)
	}
	if _, err := io.WriteString(out, line); err != nil {
		// An outcome that never reached the reader is no receipt.
		return 2
	}
	return code
}

// enableConsumerReceipts wires the live deriver for this run.
func enableConsumerReceipts() { receiptDeriverForRun = liveReceiptDeriver }

// armConsumerReceipts wires --consumer-receipts for the run. main calls it before
// the first sub-command that reads the evaluator, so --flow, --next-up,
// --eligibility and the board read the same observations. It arms only with
// --forge, because a receipt reads the forge. --drive-snapshot is offline by
// contract, so it refuses the flag instead of silently deriving nothing.
func armConsumerReceipts(receipts, forge, driveSnapshot bool) error {
	if !receipts {
		return nil
	}
	if driveSnapshot {
		return fmt.Errorf("--consumer-receipts reads the forge; --drive-snapshot is offline and does not take it")
	}
	if forge {
		enableConsumerReceipts()
	}
	return nil
}
