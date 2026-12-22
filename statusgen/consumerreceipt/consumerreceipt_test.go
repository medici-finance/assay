package consumerreceipt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/evidenceattr"
)

// consumerreceipt_test.go — consumer-receipt-v1 derivation (graph-execution/45) over real git
// fixture repositories: a merge-commit delivery, an Evidence row committed by the id-pinned
// verifier, and every way the receipt must be refused instead.

const (
	fxProducerPath = "docs/streams/ge/brief-01-producer.md"
	fxProducer     = "ge/01"
	fxConsumer     = "ge/02"
	fxVerifier     = "assay-verifier"
	fxVerifierID   = 4242
)

type fxAuthor struct{ name, email string }

var (
	fxImpl      = fxAuthor{"impl-bot", "impl-bot@example.invalid"}
	fxVerify    = fxAuthor{fxVerifier + "[bot]", "4242+" + fxVerifier + "[bot]@users.noreply.github.com"}
	fxLoginOnly = fxAuthor{fxVerifier + "[bot]", fxVerifier + "[bot]@users.noreply.github.com"}
	fxOtherID   = fxAuthor{fxVerifier + "[bot]", "5151+" + fxVerifier + "[bot]@users.noreply.github.com"}
)

func fxPolicy() evidenceattr.Policy {
	return evidenceattr.Policy{Verifier: evidenceattr.ActorRef{Login: fxVerifier, ID: fxVerifierID}}
}

func fxHandoffs() []evaluation.Handoff {
	return []evaluation.Handoff{{Consumer: fxConsumer, Needs: "the record shape", Contract: "2"}}
}

// fxRepo is a git fixture repository with a main branch.
type fxRepo struct {
	t    *testing.T
	root string
}

func newFxRepo(t *testing.T) *fxRepo {
	t.Helper()
	r := &fxRepo{t: t, root: t.TempDir()}
	r.git(fxImpl, "init", "-q", "-b", "main")
	return r
}

func (r *fxRepo) git(a fxAuthor, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = r.root
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME="+a.name, "GIT_AUTHOR_EMAIL="+a.email,
		"GIT_COMMITTER_NAME="+a.name, "GIT_COMMITTER_EMAIL="+a.email)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *fxRepo) write(rel, body string) {
	r.t.Helper()
	p := filepath.Join(r.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *fxRepo) read(rel string) string {
	r.t.Helper()
	b, err := os.ReadFile(filepath.Join(r.root, rel))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

// commit stages everything and commits it as a; it returns the new commit.
func (r *fxRepo) commit(a fxAuthor, msg string) string {
	r.t.Helper()
	r.git(a, "add", "-A")
	r.git(a, "commit", "-q", "--allow-empty", "-m", msg)
	return r.git(a, "rev-parse", "HEAD")
}

// deliver lands a branch as a merge commit of PR n; touch edits the producer brief on the branch
// when set. It returns the merge commit and the branch head.
func (r *fxRepo) deliver(n int, touch func(string) string) (merge, head string) {
	r.t.Helper()
	br := "feat-" + strings.Repeat("x", n%5+1)
	r.git(fxImpl, "checkout", "-q", "-b", br)
	r.write("code/f"+string(rune('a'+n%26))+".go", "package code\n")
	if touch != nil {
		r.write(fxProducerPath, touch(r.read(fxProducerPath)))
	}
	head = r.commit(fxImpl, "feat: deliver")
	r.git(fxImpl, "checkout", "-q", "main")
	r.git(fxImpl, "merge", "-q", "--no-ff", br, "-m", "Merge pull request #"+itoa(n)+" from example/"+br)
	r.git(fxImpl, "branch", "-q", "-D", br)
	return r.git(fxImpl, "rev-parse", "HEAD"), head
}

// addRow appends an Evidence row line, committed by a.
func (r *fxRepo) addRow(a fxAuthor, row string) string {
	r.t.Helper()
	r.write(fxProducerPath, r.read(fxProducerPath)+row+"\n")
	return r.commit(a, "evidence: row")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

const fxBrief = `---
brief: ge/01
version: 1
handoffs:
  - consumer: ge/02
    needs: the record shape
    contract: "2"
---

# producer

## Verify

| # | Class | Command | Expect |
|---|---|---|---|
| 1 | check | true | exit 0 |
| 2 | check | true | exit 0 |

## Evidence

| # | Result | Runner |
|---|---|---|
`

// fxBase is a repository whose producer brief exists on main and whose delivery, PR #7, has
// landed as a merge commit.
func fxBase(t *testing.T) (r *fxRepo, base, landing, branchHead string) {
	r = newFxRepo(t)
	r.write(fxProducerPath, fxBrief)
	base = r.commit(fxImpl, "brief: producer")
	landing, branchHead = r.deliver(7, nil)
	return r, base, landing, branchHead
}

const (
	fxShared     = "code/shared.txt"
	fxSharedBody = "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\nl11\nl12\n"
)

// fxModifyDelivery lands PR 7 as a delivery that adds code/fh.go and modifies a file
// that existed before it, with the verifier's passing contract row.
func fxModifyDelivery(t *testing.T) (r *fxRepo, landing string) {
	r = newFxRepo(t)
	r.write(fxProducerPath, fxBrief)
	r.write(fxShared, fxSharedBody)
	r.commit(fxImpl, "brief: producer")
	r.git(fxImpl, "checkout", "-q", "-b", "feat")
	r.write("code/fh.go", "package code\n")
	r.write(fxShared, strings.Replace(fxSharedBody, "l9\n", "l9 delivered\n", 1))
	r.commit(fxImpl, "feat: deliver")
	r.git(fxImpl, "checkout", "-q", "main")
	r.git(fxImpl, "merge", "-q", "--no-ff", "feat", "-m", "Merge pull request #7 from example/feat")
	r.git(fxImpl, "branch", "-q", "-D", "feat")
	landing = r.git(fxImpl, "rev-parse", "HEAD")
	r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
	return r, landing
}

// fxRevertViaPR reverts landing on a side branch under a message that names neither the
// landing commit nor its PR, then merges that branch to main as PR 10.
func fxRevertViaPR(r *fxRepo, landing string) {
	r.t.Helper()
	r.git(fxImpl, "checkout", "-q", "-b", "undo")
	r.git(fxImpl, "revert", "--no-commit", "-m", "1", landing)
	r.commit(fxImpl, "Back out the producer change")
	r.git(fxImpl, "checkout", "-q", "main")
	r.write("code/other.txt", "unrelated\n")
	r.commit(fxImpl, "other: unrelated change")
	r.git(fxImpl, "merge", "-q", "--no-ff", "undo", "-m", "Merge pull request #10 from example/undo")
	r.git(fxImpl, "branch", "-q", "-D", "undo")
}

const (
	fxReadme  = "docs/streams/ge/README.md"
	fxSibling = "docs/streams/ge/brief-03-sibling.md"
)

// fxDeliverFiles lands PR 7 as a delivery that sets each path in files to its body, after pre
// is committed on main beside the producer brief, and adds the verifier's passing contract row.
func fxDeliverFiles(t *testing.T, pre, files map[string]string) (r *fxRepo, landing string) {
	r, landing = fxLandFiles(t, pre, files)
	r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
	return r, landing
}

// fxLandFiles is fxDeliverFiles without the contract row.
func fxLandFiles(t *testing.T, pre, files map[string]string) (r *fxRepo, landing string) {
	r = newFxRepo(t)
	r.write(fxProducerPath, fxBrief)
	for p, body := range pre {
		r.write(p, body)
	}
	r.commit(fxImpl, "brief: producer")
	r.git(fxImpl, "checkout", "-q", "-b", "feat")
	for p, body := range files {
		r.write(p, body)
	}
	r.commit(fxImpl, "feat: deliver")
	r.git(fxImpl, "checkout", "-q", "main")
	r.git(fxImpl, "merge", "-q", "--no-ff", "feat", "-m", "Merge pull request #7 from example/feat")
	r.git(fxImpl, "branch", "-q", "-D", "feat")
	landing = r.git(fxImpl, "rev-parse", "HEAD")
	return r, landing
}

// fxUndoViaPR sets each path in files to its body ("" removes the path) on a side branch under a
// message that names neither the landing commit nor its PR, then merges it to main as PR 10.
func fxUndoViaPR(r *fxRepo, files map[string]string) {
	r.t.Helper()
	r.git(fxImpl, "checkout", "-q", "-b", "undo")
	for p, body := range files {
		if body == "" {
			if err := os.Remove(filepath.Join(r.root, p)); err != nil {
				r.t.Fatal(err)
			}
			continue
		}
		r.write(p, body)
	}
	r.commit(fxImpl, "Back out the producer change")
	r.git(fxImpl, "checkout", "-q", "main")
	r.write("code/other.txt", "unrelated\n")
	r.commit(fxImpl, "other: unrelated change")
	r.git(fxImpl, "merge", "-q", "--no-ff", "undo", "-m", "Merge pull request #10 from example/undo")
	r.git(fxImpl, "branch", "-q", "-D", "undo")
}

func fxRow(id, result, sha, suffix string) string {
	return "| " + id + " | " + result + " | " + fxVerifier + " @ " + sha[:12] + suffix + " |"
}

func fxInput(r *fxRepo, commit string) Input {
	repo, err := gitcore.Open(r.root)
	if err != nil {
		r.t.Fatal(err)
	}
	return Input{Root: r.root, ProducerID: fxProducer, ProducerPath: fxProducerPath, ConsumerID: fxConsumer,
		Handoffs: fxHandoffs(), Delivery: Resolved{State: Delivered, PR: 7, Commit: commit}, Policy: fxPolicy(),
		Repo: repo, Blame: r.blame, Read: r.commitAuthor}
}

// blame stands in for statusgen's blame launch (blameEvidenceOutput).
func (r *fxRepo) blame(rev, rel string, start, end int) (string, error) {
	return r.gitOut("blame", "--no-ignore-revs-file", "--line-porcelain", "-L", itoa(start)+","+itoa(end), rev, "--", rel)
}

// commitAuthor stands in for statusgen's commit-object reader (rawCommitAuthor).
func (r *fxRepo) commitAuthor(_, c string) (evidenceattr.Author, error) {
	out, err := r.gitOut("cat-file", "commit", c)
	if err != nil {
		return evidenceattr.Author{}, err
	}
	return evidenceattr.ParseRawAuthor(out)
}

func (r *fxRepo) gitOut(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.root
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.Output()
	return string(out), err
}

const fxFragment = "changelog/feat-producer.md"

// fxReleaseCut commits what a release cut does to changelog/: it aggregates the fragments into
// CHANGELOG.md and deletes them.
func fxReleaseCut(r *fxRepo) {
	r.t.Helper()
	r.write("CHANGELOG.md", "## v1.0.0\n\n- delivered\n")
	r.git(fxImpl, "rm", "-q", fxFragment)
	r.commit(fxImpl, "docs(changelog): aggregate fragments under v1.0.0, clear changelog/")
}

// fxLookalike delivers path beside a stream README edit, then reverts path alone.
func fxLookalike(path string) func(t *testing.T) Input {
	return func(t *testing.T) Input {
		r, landing := fxDeliverFiles(t,
			map[string]string{fxReadme: "| ge/01 | todo |\n"},
			map[string]string{path: "delivered\n", fxReadme: "| ge/01 | implemented |\n"})
		fxUndoViaPR(r, map[string]string{path: ""})
		return fxInput(r, landing)
	}
}

// regression: graph-execution/45 — one receipt names the landing commit and its first parent
func TestConsumerReceiptDerive(t *testing.T) {
	r, base, landing, branchHead := fxBase(t)
	r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
	head := r.git(fxImpl, "rev-parse", "HEAD")

	for _, from := range []struct{ name, commit string }{{"merge commit", landing}, {"branch head", branchHead}} {
		t.Run(from.name, func(t *testing.T) {
			out := Derive(fxInput(r, from.commit))
			if out.Receipt == nil {
				t.Fatalf("no receipt: hold=%q could-not-check=%q why=%s", out.Hold, out.CouldNotCheck, out.Why)
			}
			rc := *out.Receipt
			if rc.Schema != Schema || rc.Producer.ID != fxProducer || rc.Producer.Version != "1" {
				t.Errorf("schema/producer = %s %+v", rc.Schema, rc.Producer)
			}
			if rc.Consumer.ID != fxConsumer || rc.Consumer.Needs != "the record shape" {
				t.Errorf("consumer = %+v", rc.Consumer)
			}
			if rc.Delivery.PR != 7 || rc.Delivery.LandingCommit != landing {
				t.Errorf("delivery = %+v, want PR 7 landing %s", rc.Delivery, landing)
			}
			if rc.Delivery.FirstParent != base {
				t.Errorf("first parent = %s, want the landing commit's first parent %s (not the branch head %s)",
					rc.Delivery.FirstParent, base, branchHead)
			}
			if rc.Contract.Row != "2" || rc.Contract.Result != "pass" || rc.Contract.Source != ContractSource {
				t.Errorf("contract = %+v", rc.Contract)
			}
			if rc.MainHead != head {
				t.Errorf("main head = %s, want %s", rc.MainHead, head)
			}
			if !DigestRe.MatchString(rc.Digest) || rc.Digest != rc.Seal() {
				t.Errorf("digest %q is not the record's seal %q", rc.Digest, rc.Seal())
			}
			obs := out.Observation()
			if obs.State != evaluation.StateSatisfied || obs.Digest != rc.Digest || obs.Landing != landing {
				t.Errorf("observation = %+v", obs)
			}
		})
	}
	t.Run("digest covers every field", func(t *testing.T) {
		rc := *Derive(fxInput(r, landing)).Receipt
		alt := rc
		alt.Delivery.FirstParent = landing
		if alt.Seal() == rc.Seal() {
			t.Error("the digest does not cover the first parent")
		}
	})
}

// regression: graph-execution/45 — every refused receipt is one hold code with its owner
func TestConsumerReceiptHolds(t *testing.T) {
	type tc struct {
		name   string
		build  func(t *testing.T) Input
		hold   string // the hold code, or "" for a receipt
		reason string // the could-not-check reason when no hold and no receipt
	}
	cases := []tc{
		{"no delivery", func(t *testing.T) Input {
			r, _, _, _ := fxBase(t)
			in := fxInput(r, "")
			in.Delivery = Resolved{State: NoDelivery, Why: "no merged pull request"}
			return in
		}, evaluation.HoldAwaitingDelivery, ""},
		{"partial delivery", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			in := fxInput(r, landing)
			in.Delivery.State = Partial
			return in
		}, evaluation.HoldAwaitingDelivery, ""},
		{"no contract row", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"row by a non-verifier identity", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxImpl, fxRow("2", "pass", landing, ""))
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"row against another commit", func(t *testing.T) Input {
			r, _, landing, branchHead := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", branchHead, ""))
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"login claimed without the id", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxLoginOnly, fxRow("2", "pass", landing, ""))
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"login with another id", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxOtherID, fxRow("2", "pass", landing, ""))
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"dirty runner", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, "+dirty"))
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"unknown runner", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, "+unknown"))
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"implementer row in a verifier-owned section", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("1", "pass", landing, ""))
			r.addRow(fxImpl, fxRow("2", "pass", landing, ""))
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"row rewritten to another subject", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "fail", landing, ""))
			r.write(fxProducerPath, strings.Replace(r.read(fxProducerPath), "| 2 | fail |", "| 2 | pass |", 1))
			r.commit(fxImpl, "evidence: fix row")
			return fxInput(r, landing)
		}, evaluation.HoldAwaitingContractRun, ""},
		{"same-name check run from another App", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			in := fxInput(r, landing)
			in.OfferedChecks = []CheckRun{{Name: "Verify row 2", App: "other-app", SHA: landing, Conclusion: "success"}}
			in.OfferedResult, in.OfferedDigest = "pass", "cr1-0123456789abcdef01234567"
			return in
		}, evaluation.HoldAwaitingContractRun, ""},
		{"contract failed", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "fail", landing, ""))
			return fxInput(r, landing)
		}, evaluation.HoldContractFailed, ""},
		{"version bump", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			r.write(fxProducerPath, strings.Replace(r.read(fxProducerPath), "version: 1", "version: 2", 1))
			r.commit(fxImpl, "brief: bump version")
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		{"revert", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			r.git(fxImpl, "revert", "--no-edit", "-m", "1", landing)
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — a revert that lands through a pull request sits on
		// the merged branch, not main's first-parent chain, and neither its message nor the
		// merge title need name the landing commit or the delivering PR (the #5090 shape).
		{"revert through a merged pull request", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			fxRevertViaPR(r, landing)
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — the revert's hunks match the delivery's reversed
		// even after an unrelated edit elsewhere in the same file moved their line numbers.
		{"revert of a modified file after an unrelated edit", func(t *testing.T) Input {
			r, landing := fxModifyDelivery(t)
			r.write(fxShared, "top\n"+r.read(fxShared))
			r.commit(fxImpl, "shared: unrelated edit")
			fxRevertViaPR(r, landing)
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — a revert split over commits, none of which undoes the
		// whole delivery, still leaves main without any of the delivery's changes.
		{"revert split over commits", func(t *testing.T) Input {
			r, landing := fxModifyDelivery(t)
			r.write(fxShared, fxSharedBody)
			r.commit(fxImpl, "shared: back to the old text")
			r.git(fxImpl, "rm", "-q", "code/fh.go")
			r.commit(fxImpl, "code: drop the new file")
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — the producer brief is not part of what a revert must
		// undo: its Evidence rows grow after landing, so it never returns to its old text.
		{"revert of a delivery that also edited the producer brief", func(t *testing.T) Input {
			r := newFxRepo(t)
			r.write(fxProducerPath, fxBrief)
			r.commit(fxImpl, "brief: producer")
			landing, _ := r.deliver(7, func(s string) string { return strings.Replace(s, "# producer", "# producer\n\nDelivered.", 1) })
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			r.git(fxImpl, "rm", "-q", "code/fh.go")
			r.commit(fxImpl, "code: back out the delivery")
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — a revert pull request that backs out the code and keeps
		// the stream README row and sibling-brief edits (the #5090 shape) is still a revert.
		{"revert that keeps the stream-doc edits", func(t *testing.T) Input {
			r, landing := fxDeliverFiles(t,
				map[string]string{fxShared: fxSharedBody, fxReadme: "| ge/01 | todo |\n", fxSibling: "# sibling\n"},
				map[string]string{"code/fh.go": "package code\n", fxShared: strings.Replace(fxSharedBody, "l9\n", "l9 delivered\n", 1),
					fxReadme: "| ge/01 | implemented |\n", fxSibling: "# sibling\n\nUses ge/01.\n"})
			r.write(fxReadme, r.read(fxReadme)+"| ge/02 | todo |\n")
			r.commit(fxImpl, "board: regenerate")
			fxUndoViaPR(r, map[string]string{"code/fh.go": "", fxShared: fxSharedBody})
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — leaving stream documents out of the compared set never
		// makes a stream-document edit alone read as a revert while the code stays delivered.
		{"restoring a stream document alone", func(t *testing.T) Input {
			r, landing := fxDeliverFiles(t,
				map[string]string{fxReadme: "| ge/01 | todo |\n"},
				map[string]string{"code/fh.go": "package code\n", fxReadme: "| ge/01 | implemented |\n"})
			fxUndoViaPR(r, map[string]string{fxReadme: "| ge/01 | todo |\n"})
			return fxInput(r, landing)
		}, "", ""},
		// regression: graph-execution/45 — a delivery that changed only stream documents is judged
		// on those documents, never on an empty set that could not read as reverted.
		{"revert of a stream-docs-only delivery", func(t *testing.T) Input {
			r, landing := fxDeliverFiles(t,
				map[string]string{fxReadme: "| ge/01 | todo |\n"},
				map[string]string{fxReadme: "| ge/01 | implemented |\n"})
			fxUndoViaPR(r, map[string]string{fxReadme: "| ge/01 | todo |\n"})
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — a delivery that changed only the producer brief is
		// judged on that brief, so a revert of it under any message is still seen.
		{"revert of a producer-brief-only delivery", func(t *testing.T) Input {
			r, landing := fxDeliverFiles(t, nil,
				map[string]string{fxProducerPath: strings.Replace(fxBrief, "# producer", "# producer\n\nDelivered.", 1)})
			fxUndoViaPR(r, map[string]string{fxProducerPath: strings.Replace(r.read(fxProducerPath), "# producer\n\nDelivered.", "# producer", 1)})
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — only paths under docs/streams/ leave the compared set: a
		// look-alike prefix stays in it, so its revert is seen while the README edit is kept.
		{"revert of a docs/streams-x path", fxLookalike("docs/streams-x/notes.md"), evaluation.HoldReceiptStale, ""},
		{"revert of a nested docs/streams path", fxLookalike("src/docs/streams/a.go"), evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — a release cut deletes the delivery's changelog fragment, so
		// a later revert pull request of the code cannot restore it; the revert is still seen after
		// a later edit to a delivered file stops main's head matching the pre-landing state.
		{"revert after a release cut", func(t *testing.T) Input {
			r, landing := fxDeliverFiles(t, map[string]string{fxShared: fxSharedBody},
				map[string]string{"code/fh.go": "package code\n", fxShared: strings.Replace(fxSharedBody, "l9\n", "l9 delivered\n", 1),
					fxFragment: "- delivered\n"})
			fxReleaseCut(r)
			fxUndoViaPR(r, map[string]string{"code/fh.go": "", fxShared: fxSharedBody})
			r.write(fxShared, r.read(fxShared)+"more\n")
			r.commit(fxImpl, "shared: extend")
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — a release cut that deletes the fragment of a delivery
		// whose other paths are stream documents does not read as a revert.
		{"release cut after a stream-docs delivery", func(t *testing.T) Input {
			r, landing := fxDeliverFiles(t,
				map[string]string{fxReadme: "| ge/01 | todo |\n"},
				map[string]string{fxReadme: "| ge/01 | implemented |\n", fxFragment: "- delivered\n"})
			fxReleaseCut(r)
			return fxInput(r, landing)
		}, "", ""},
		// regression: graph-execution/45 — a delivery that changed only its fragment is judged on
		// that fragment, never on an empty set that could not read as reverted.
		{"revert of a fragment-only delivery", func(t *testing.T) Input {
			r, landing := fxDeliverFiles(t, nil, map[string]string{fxFragment: "- delivered\n"})
			fxUndoViaPR(r, map[string]string{fxFragment: ""})
			return fxInput(r, landing)
		}, evaluation.HoldReceiptStale, ""},
		// regression: graph-execution/45 — only a top-level changelog/<slug>.md is a fragment: a
		// nested path stays compared, so its revert is seen while the README edit is kept.
		{"revert of a nested changelog path", fxLookalike("changelog/notes/a.md"), evaluation.HoldReceiptStale, ""},
		{"later edit to a delivered file", func(t *testing.T) Input {
			r, landing := fxModifyDelivery(t)
			r.write(fxShared, r.read(fxShared)+"more\n")
			r.commit(fxImpl, "shared: extend")
			return fxInput(r, landing)
		}, "", ""},
		{"later delivery", func(t *testing.T) Input {
			r, _, first, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", first, ""))
			second, _ := r.deliver(9, func(s string) string { return strings.Replace(s, "# producer", "# producer\n\nRevised.", 1) })
			in := fxInput(r, second)
			in.Delivery.PR = 9
			return in
		}, evaluation.HoldReceiptStale, ""},
		{"another consumer", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			in := fxInput(r, landing)
			in.ConsumerID = "ge/03"
			return in
		}, evaluation.HoldReceiptWrongConsumer, ""},
		{"unreadable forge", func(t *testing.T) Input {
			r, _, _, _ := fxBase(t)
			in := fxInput(r, "")
			in.Delivery = Resolved{State: Unreadable, Why: "forge read failed"}
			return in
		}, "", "delivery-unreadable"},
		{"no-id roster entry", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			in := fxInput(r, landing)
			in.Policy.Verifier.ID = 0
			return in
		}, "", ReasonVerifierNotIDPinned},
		{"GitLab verifier", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			in := fxInput(r, landing)
			in.Policy.GitLab = true
			return in
		}, "", ReasonVerifierNotIDPinned},
		// regression: graph-execution/45 — the receipt reads a commit's author header strictly: an
		// ambiguous header is could-not-check, never the lint's unbacked identity, so only the
		// Evidence-actor lint reads one leniently (TestVflipLenientReaderCallers).
		{"row line with an ambiguous author header", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.write(fxProducerPath, r.read(fxProducerPath)+fxRow("2", "pass", landing, "")+"\n")
			r.git(fxVerify, "add", "-A")
			r.git(fxVerify, "-c", "i18n.commitEncoding=ISO-8859-1", "commit", "-q", "-m", "evidence: row")
			return fxInput(r, landing)
		}, "", "evidence-unreadable"},
		// regression: graph-execution/45 — Derive launches nothing; without the caller's readers it
		// is could-not-check, never a fallback read.
		{"no repository reader", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			in := fxInput(r, landing)
			in.Blame = nil
			return in
		}, "", "main-unreadable"},
		{"unrelated pending release check", func(t *testing.T) Input {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			in := fxInput(r, landing)
			in.OfferedChecks = []CheckRun{{Name: "release", App: "release-app", SHA: landing, Conclusion: "pending"}}
			return in
		}, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := Derive(c.build(t))
			obs := out.Observation()
			switch {
			case c.hold != "":
				if out.Receipt != nil || out.Hold != c.hold {
					t.Fatalf("hold = %q (receipt %v, could-not-check %q), want %q; why: %s", out.Hold, out.Receipt != nil, out.CouldNotCheck, c.hold, out.Why)
				}
				if evaluation.HoldOwner(out.Hold) == "" || obs.State != evaluation.StateUnsatisfied {
					t.Errorf("hold %q has no owner or observation %+v is not unsatisfied", out.Hold, obs)
				}
			case c.reason != "":
				if out.Receipt != nil || out.Hold != "" || out.CouldNotCheck != c.reason {
					t.Fatalf("could-not-check = %q (hold %q, receipt %v), want %q; why: %s", out.CouldNotCheck, out.Hold, out.Receipt != nil, c.reason, out.Why)
				}
				if obs.State != evaluation.StateCouldNotCheck || obs.Hold != "" {
					t.Errorf("observation %+v carries a hold code or a state other than could-not-check", obs)
				}
			default:
				if out.Receipt == nil {
					t.Fatalf("no receipt: hold=%q could-not-check=%q why=%s", out.Hold, out.CouldNotCheck, out.Why)
				}
			}
		})
	}
}

// fxRunAt appends the verifier's row 2 naming the current main head, after main has moved past
// landing, and returns the head the verifier ran at.
func fxRunAt(r *fxRepo, result string) string {
	r.t.Helper()
	at := r.git(fxImpl, "rev-parse", "HEAD")
	r.addRow(fxVerify, fxRow("2", result, at, ""))
	return at
}

// fxUnrelated commits a change to a path the delivery did not touch, as main's status
// regeneration does after a delivery lands.
func fxUnrelated(r *fxRepo, n int) {
	r.t.Helper()
	r.write("STATUS.md", "board "+itoa(n)+"\n")
	r.commit(fxImpl, "chore(status): regenerate")
}

// laterCase is one TestConsumerReceiptLaterRun or TestConsumerReceiptRunAfterChange case: build
// returns the input and the commit the standing row should name, or "" for a hold.
type laterCase struct {
	name  string
	build func(t *testing.T) (Input, string)
	hold  string // the hold code, or "" for a receipt
	why   string // a fragment the hold's reason carries
}

func runLaterCases(t *testing.T, cases []laterCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in, at := c.build(t)
			out := Derive(in)
			if c.hold != "" {
				if out.Receipt != nil || out.Hold != c.hold {
					t.Fatalf("hold = %q (receipt %v, could-not-check %q), want %q; why: %s", out.Hold, out.Receipt != nil, out.CouldNotCheck, c.hold, out.Why)
				}
				if !strings.Contains(out.Why, c.why) {
					t.Errorf("why = %q, want it to carry %q", out.Why, c.why)
				}
				return
			}
			if out.Receipt == nil {
				t.Fatalf("no receipt: hold=%q could-not-check=%q why=%s", out.Hold, out.CouldNotCheck, out.Why)
			}
			rc := *out.Receipt
			if rc.Delivery.LandingCommit != in.Delivery.Commit {
				t.Errorf("landing commit = %s, want the delivery's landing %s", rc.Delivery.LandingCommit, in.Delivery.Commit)
			}
			if !strings.HasSuffix(rc.Contract.Runner, "@ "+at[:12]) || rc.Contract.Result != "pass" {
				t.Errorf("contract = %+v, want a pass whose Runner names %s", rc.Contract, at[:12])
			}
		})
	}
}

// regression: #8636 — verify-run records provenance after the tree token.
func TestConsumerReceiptRunnerProvenance(t *testing.T) {
	const provenance = " (reads could-not-check: recorder is Linux-only (darwin)) (on-behalf-of human:driver) (forge-identity)"
	for _, suffix := range []string{
		provenance,
		" (reads sha256:" + strings.Repeat("a", 64) + ") (ci-env)",
		" (git-config)",
	} {
		t.Run(suffix, func(t *testing.T) {
			r, _, landing, _ := fxBase(t)
			fxUnrelated(r, 1)
			at := r.git(fxImpl, "rev-parse", "HEAD")
			r.addRow(fxVerify, fxRow("2", "pass exit=0", at, suffix))
			out := Derive(fxInput(r, landing))
			if out.Receipt == nil {
				t.Fatalf("no receipt: %+v", out)
			}
			if got := out.Receipt.Contract; got.Runner != fxVerifier+" @ "+at[:12]+suffix || got.Result != "pass exit=0" {
				t.Fatalf("lost witness provenance: %+v", got)
			}
		})
	}
	for _, suffix := range []string{
		"+dirty" + provenance, "+unknown" + provenance, " (reads sha256:abc)",
		" (reads could-not-check: )", " (reads could-not-check: unfinished", " (on-behalf-of human:)",
		" (reads sha256:" + strings.Repeat("b", 64) + ")" + provenance,
		" (forge-identity) (ci-env)", " (unknown)", " @ 0123456789ab", provenance + " trailing",
	} {
		t.Run(suffix, func(t *testing.T) {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, suffix))
			out := Derive(fxInput(r, landing))
			if out.Receipt != nil || out.Hold != evaluation.HoldAwaitingContractRun {
				t.Fatalf("invalid runner should hold: %+v", out)
			}
		})
	}
	t.Run("second tree after malformed token", func(t *testing.T) {
		r, _, landing, _ := fxBase(t)
		r.addRow(fxVerify, fxRow("2", "pass", "0123456789ab", "c\t@\t"+landing[:12]+provenance))
		out := Derive(fxInput(r, landing))
		if out.Receipt != nil || out.Hold != evaluation.HoldAwaitingContractRun {
			t.Fatalf("ambiguous runner should hold: %+v", out)
		}
	})
	t.Run("annotated failure supersedes pass", func(t *testing.T) {
		r, _, landing, _ := fxBase(t)
		r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
		at := r.git(fxImpl, "rev-parse", "HEAD")
		r.addRow(fxVerify, fxRow("2", "fail exit=1", at, provenance))
		out := Derive(fxInput(r, landing))
		if out.Receipt != nil || out.Hold != evaluation.HoldContractFailed {
			t.Fatalf("later failure should hold: %+v", out)
		}
	})
}

// regression: #8649 — a contract row run at a commit on main's first-parent chain after the
// landing commit stands for the delivery; one off that chain, or on no commit, does not
func TestConsumerReceiptLaterRun(t *testing.T) {
	runLaterCases(t, []laterCase{
		{"main moved on unrelated paths", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			fxUnrelated(r, 1)
			fxUnrelated(r, 2)
			return fxInput(r, landing), fxRunAt(r, "pass")
		}, "", ""},
		{"a stream document changed beside delivered code", func(t *testing.T) (Input, string) {
			r, landing := fxLandFiles(t, map[string]string{fxReadme: "| ge/01 | todo |\n"},
				map[string]string{"code/fh.go": "package code\n", fxReadme: "| ge/01 | implemented |\n"})
			r.write(fxReadme, r.read(fxReadme)+"| ge/02 | in-progress |\n")
			r.commit(fxImpl, "board: sibling flips")
			return fxInput(r, landing), fxRunAt(r, "pass")
		}, "", ""},
		{"the producer brief changed outside its contract row", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("1", "pass", landing, ""))
			fxUnrelated(r, 1)
			return fxInput(r, landing), fxRunAt(r, "pass")
		}, "", ""},
		{"a failing later run", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			fxUnrelated(r, 1)
			fxRunAt(r, "fail")
			return fxInput(r, landing), ""
		}, evaluation.HoldContractFailed, "reads fail"},
		{"a pass at landing, then a later failing run", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			fxUnrelated(r, 1)
			fxRunAt(r, "fail")
			return fxInput(r, landing), ""
		}, evaluation.HoldContractFailed, "reads fail"},
		{"a pass at landing stands over a later pass", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			r.addRow(fxVerify, fxRow("2", "pass", landing, ""))
			fxUnrelated(r, 1)
			fxRunAt(r, "pass")
			return fxInput(r, landing), landing
		}, "", ""},
		{"the most recent mainline run stands", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			fxUnrelated(r, 1)
			at := r.git(fxImpl, "rev-parse", "HEAD")
			fxUnrelated(r, 2)
			newer := fxRunAt(r, "pass")
			r.addRow(fxVerify, fxRow("2", "pass", at, ""))
			return fxInput(r, landing), newer
		}, "", ""},
		{"an earlier delivery's commit stays stale", func(t *testing.T) (Input, string) {
			r, base, landing, _ := fxBase(t)
			fxUnrelated(r, 1)
			r.addRow(fxVerify, fxRow("2", "pass", base, ""))
			return fxInput(r, landing), ""
		}, evaluation.HoldReceiptStale, "an earlier delivery"},
		{"a later commit on a merged side branch", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			r.git(fxImpl, "checkout", "-q", "-b", "side")
			r.write("code/side.txt", "side\n")
			side := r.commit(fxImpl, "side: work")
			r.git(fxImpl, "checkout", "-q", "main")
			fxUnrelated(r, 1)
			r.git(fxImpl, "merge", "-q", "--no-ff", "side", "-m", "Merge pull request #11 from example/side")
			r.addRow(fxVerify, fxRow("2", "pass", side, ""))
			return fxInput(r, landing), ""
		}, evaluation.HoldAwaitingContractRun, "not the landing commit or a later mainline commit"},
		{"a SHA that resolves to no commit", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			fxUnrelated(r, 1)
			r.addRow(fxVerify, fxRow("2", "pass", "0123456789ab0123456789ab0123456789ab0123", ""))
			return fxInput(r, landing), ""
		}, evaluation.HoldAwaitingContractRun, "Runner names 0123456789ab, not the landing commit or a later mainline commit"},
		{"a later run by a non-verifier identity", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			fxUnrelated(r, 1)
			at := r.git(fxImpl, "rev-parse", "HEAD")
			r.addRow(fxImpl, fxRow("2", "pass", at, ""))
			return fxInput(r, landing), ""
		}, evaluation.HoldAwaitingContractRun, "no verifier-owned Evidence row 2"},
	})
}

// regression: #8649 — a run at a later mainline commit stands even when the delivered paths or
// the contract row changed after landing: the producer may amend its delivery after it lands,
// and a rule that compared those paths would leave every later run stale, with no admitted run
// able to clear the receipt
func TestConsumerReceiptRunAfterChange(t *testing.T) {
	runLaterCases(t, []laterCase{
		{"a delivered path changed before the run", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			r.write("code/fh.go", "package code\n\nvar changed = 1\n")
			r.commit(fxImpl, "code: amend the delivered file")
			return fxInput(r, landing), fxRunAt(r, "pass")
		}, "", ""},
		{"a delivered path renamed before the run", func(t *testing.T) (Input, string) {
			r, landing := fxLandFiles(t, nil, map[string]string{"code/fh.go": "package code\n", "code/fi.go": "package code\n\nvar i = 1\n"})
			r.git(fxImpl, "mv", "code/fh.go", "code/moved.go")
			r.commit(fxImpl, "code: move a delivered file")
			return fxInput(r, landing), fxRunAt(r, "pass")
		}, "", ""},
		{"the contract row's Verify definition changed before the run", func(t *testing.T) (Input, string) {
			r, _, landing, _ := fxBase(t)
			r.write(fxProducerPath, strings.Replace(r.read(fxProducerPath), "| 2 | check | true | exit 0 |", "| 2 | check | false | exit 1 |", 1))
			r.commit(fxImpl, "brief: amend row 2")
			return fxInput(r, landing), fxRunAt(r, "pass")
		}, "", ""},
	})
}
