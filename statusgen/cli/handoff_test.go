package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// A receipt named the landing and not what stood there before it, nor the pull request and the
// record that say so, and a desk that had not asked the forge could not tell that from any other unknown.
// regression: #8982
func TestConsumerReceiptDerive(t *testing.T) {
	r := newRepo(t)
	jobRoster(t)
	r.write("docs/streams/alpha/brief-01-one.md", brief("01", "version: 2\ndepends: []\nhandoffs:\n  - {consumer: alpha/02, needs: the file, contract: c1}\n"))
	r.commit(worker, "declare the handoff")
	r.git("checkout", "-q", "-b", "work")
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it\n\nBrief: alpha/01")
	r.git("checkout", "-q", "main")
	r.write("docs/other.md", "# Other\n")
	base := r.commit(worker, "something else") // so that the branch did not start from the parent
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #7 from acme/work\n\nBrief: alpha/01", "work")
	landing := r.git("rev-parse", "HEAD")
	r.run("reconcile", "--apply")
	records, err := filepath.Glob(filepath.Join(r.dir, "docs/streams/alpha/records/01/*delivery*.json"))
	if err != nil || len(records) != 1 {
		t.Fatalf("the record of the delivery: %v %v", records, err)
	}
	r.commit(worker, "record the delivery")
	r.passed()

	type receipts struct { // by the names that other tools read
		ID       string
		Handoffs []struct {
			Producer, Needs, Contract, State, Hold, Reason, Next, Result, Digest, Source string

			Landing string `json:"landing_commit"`
			Parent  string `json:"first_parent"`
			PR      int    `json:"pr"`
			Version int    `json:"producer_version"`
			Main    string `json:"main_head"`
		}
	}
	receipt := func(more ...string) (none receipts) {
		t.Helper()
		code, out, errs := r.run(append([]string{"--eligibility", "--json"}, more...)...)
		var all []receipts
		if err := json.Unmarshal([]byte(out), &all); code != Yes || err != nil {
			t.Fatalf("%d %v\n%s%s", code, err, out, errs)
		}
		for _, e := range all {
			if e.ID == "alpha/02" && len(e.Handoffs) == 1 {
				return e
			}
		}
		t.Fatalf("not one handoff to alpha/02: %s", out)
		return none
	}
	forge := []string{"--consumer-receipts", "--forge-snapshot", r.snapshot(r.merged(landing))}
	h := receipt(forge...).Handoffs[0]
	if h.State != "satisfied" || h.Producer != "alpha/01" || h.Needs != "the file" || h.Contract != "c1" || h.Digest == "" {
		t.Fatalf("no receipt: %+v", h)
	}
	if h.Version != 2 || h.Next != "pick up; the first consumer test runs against the landing commit" {
		t.Errorf("version %d of the producer, next act %q", h.Version, h.Next)
	}
	if h.Landing != landing || h.Parent != base {
		t.Errorf("it landed as %s on %s, want %s on %s", h.Landing, h.Parent, landing, base)
	}
	runs, err := filepath.Glob(filepath.Join(r.dir, "docs/streams/alpha/records/01/*run*.json"))
	if err != nil || len(runs) != 1 {
		t.Fatal(runs, err)
	}
	if h.PR != 7 || h.Result != "pass" || h.Source == "" || !strings.HasSuffix(runs[0], "/"+h.Source) {
		t.Errorf("pull request %d, result %q by %q, want 7 and a pass by %s", h.PR, h.Result, h.Source, runs[0])
	}
	if head := r.git("rev-parse", "HEAD"); h.Main != head {
		t.Errorf("worked out against %s, want %s", h.Main, head)
	}
	// Another commit changes what it was worked out against, and not the receipt.
	r.write("docs/other.md", "# Another\n")
	head := r.commit(worker, "something else again")
	if again := receipt("--consumer-receipts", "--forge-snapshot", r.snapshot(r.merged(landing))).Handoffs[0]; again.Main != head || again.Digest != h.Digest {
		t.Errorf("after a commit that has nothing to do with it: %+v, was %+v", again, h)
	}
	// Nobody asked the forge: the word that the desks look for, and nothing to start from.
	if h := receipt().Handoffs[0]; h.State != "could-not-check" || h.Reason != "receipt-unavailable-offline" || h.Next != "derive receipts with --consumer-receipts --forge" || h.Hold+h.Landing+h.Parent+h.Digest+h.Source != "" {
		t.Errorf("without the forge: %+v", h)
	}
	// It was asked and did not answer: nobody knows either, but to ask it is not the advice.
	silent := r.snapshot(&tree.Forge{At: clock, Missing: map[string]string{"prs": "timeout"}})
	if h := receipt("--consumer-receipts", "--forge-snapshot", silent).Handoffs[0]; h.State != "could-not-check" || h.Reason == "receipt-unavailable-offline" ||
		h.Next != "fix the named reason, then derive the receipt again" || h.Hold+h.Landing+h.Digest != "" {
		t.Errorf("without an answer: %+v", h)
	}
}
