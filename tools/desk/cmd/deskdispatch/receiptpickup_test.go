package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// receiptpickup_test.go — the consumer-receipt recheck at pickup on the
// real dispatch path: every receipt that admits the consumer is derived again before the
// claim; a stale or wrong-consumer receipt holds with its code and no claim; an admitted one
// is printed, carried into the prompt with the landing commit and recorded by digest.

const (
	rcptDigest  = "cr1-0123456789abcdef01234567"
	rcptLanding = "89abcdef0123456789abcdef0123456789abcdef"
	rcptBrief   = "docs/streams/example-stream/brief-07-consumer.md"
)

// plantReceiptTree writes the consumer brief and, when handoffs is set, a producer brief that
// declares a handoff to it.
func plantReceiptTree(t *testing.T, root string, handoffs bool) {
	t.Helper()
	pickupWrite(t, root, rcptBrief, "---\nbrief: example-stream/07\ntitle: consumer\ngate: model\n"+
		"depends:\n  - example-stream/06\n---\n\n# consumer\n")
	producer := "---\nbrief: example-stream/06\ntitle: producer\ngate: model\n---\n\n# producer\n"
	if handoffs {
		producer = "---\nbrief: example-stream/06\ntitle: producer\ngate: model\nhandoffs:\n" +
			"  - consumer: example-stream/07\n    needs: the record shape\n    contract: \"2\"\n---\n\n# producer\n"
	}
	pickupWrite(t, root, "docs/streams/example-stream/brief-06-producer.md", producer)
}

// useReceiptEligibility replaces the statusgen derivation with a fixed answer and counts calls.
func useReceiptEligibility(t *testing.T, out string, err error) *int {
	t.Helper()
	calls := 0
	old := consumerReceiptEligibility
	consumerReceiptEligibility = func(string) ([]byte, error) {
		calls++
		return []byte(out), err
	}
	t.Cleanup(func() { consumerReceiptEligibility = old })
	return &calls
}

// suppliedReceipt is a receipt the dispatch request carries: the snapshot the board admitted
// on. Pickup never reads it.
const suppliedReceipt = "Consumer receipt " + rcptDigest + ", landing commit " + rcptLanding + ", contract row 2 pass.\n"

func receiptRow(handoff string) string {
	return `[{"id":"example-stream/06","verdict":"eligible"},{"id":"example-stream/07","verdict":"eligible","handoffs":[` + handoff + `]}]`
}

// regression: class consumer-receipt-pickup — pickup derives the receipt again and never trusts a carried one
func TestPickupRechecksReceipt(t *testing.T) {
	admitted := `{"producer":"example-stream/06","consumer":"example-stream/07","contract":"2","state":"satisfied",` +
		`"digest":"` + rcptDigest + `","landing_commit":"` + rcptLanding + `","result":"pass"}`
	cases := []struct {
		name     string
		handoffs bool
		out      string
		err      error
		admit    bool
		want     []string
		request  string // task text the dispatch request carries
	}{
		{"admitted", true, receiptRow(admitted), nil, true, nil, ""},
		{"stale", true, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/07","contract":"2",` +
			`"state":"unsatisfied","hold":"receipt-stale","owner":"producer","next":"land the current delivery"}`),
			nil, false, []string{receiptHeldMarker, "receipt-stale", "owner: producer"}, suppliedReceipt},
		{"wrong consumer", true, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/07","contract":"2",` +
			`"state":"unsatisfied","hold":"receipt-wrong-consumer","owner":"producer's author"}`),
			nil, false, []string{receiptHeldMarker, "receipt-wrong-consumer", "producer's author"}, ""},
		{"names another consumer", true, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/08","contract":"2",` +
			`"state":"satisfied","digest":"` + rcptDigest + `","landing_commit":"` + rcptLanding + `","result":"pass"}`),
			nil, false, []string{receiptHeldMarker, "receipt-wrong-consumer"}, ""},
		{"satisfied without a digest", true, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/07",` +
			`"contract":"2","state":"satisfied","result":"pass"}`), nil, false, []string{receiptHeldMarker, "could-not-check"}, ""},
		{"supplied receipt, none derived", true, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/07",` +
			`"contract":"2","state":"could-not-check","reason":"receipt-unavailable-offline"}`), nil, false,
			[]string{receiptHeldMarker, "receipt-unavailable-offline", "never read"}, suppliedReceipt},
		{"forge unreadable", true, "", errors.New("forge read failed"), false, []string{receiptHeldMarker, "could-not-check", "forge read failed"}, ""},
		{"no handoffs in the tree", false, "", errors.New("must not be called"), true, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &stub{}
			home, root := s.install(t)
			plantScripts(t, root)
			fixEntropy(t)
			plantReceiptTree(t, root, c.handoffs)
			calls := useReceiptEligibility(t, c.out, c.err)
			s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
			pf := filepath.Join(t.TempDir(), "p.md")
			if c.request != "" {
				if err := os.WriteFile(pf, []byte(c.request), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := cmdDispatch([]string{"example-stream/07", "--root", root, "--repo", allowedRepo,
				"--brief", rcptBrief, "--kit", "worker", "--prompt-file", pf, "--quiet"})
			if c.handoffs && *calls != 1 {
				t.Fatalf("the receipt was derived %d times at pickup, want exactly once", *calls)
			}
			if !c.handoffs && *calls != 0 {
				t.Fatalf("a tree without handoffs: ran the forge derivation %d times", *calls)
			}
			if !c.admit {
				if err == nil || deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
					t.Fatalf("the dispatch was not held: err=%v", err)
				}
				for _, w := range c.want {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("the hold does not name %q:\n%s", w, err.Error())
					}
				}
				if len(s.calls) != 0 {
					t.Fatalf("the hold came after %d child process(es); a claim may exist: %v", len(s.calls), s.calls)
				}
				return
			}
			if err != nil {
				t.Fatalf("the dispatch was not admitted: %v", err)
			}
			if !s.ran("dispatch-claim.sh acquire") {
				t.Error("the admitted dispatch took no claim")
			}
			b, _ := os.ReadFile(emittedPathFor(pf))
			prompt := string(b)
			recs := recordLines(t, home)
			if len(recs) != 1 {
				t.Fatalf("got %d record lines, want 1: %s", len(recs), dump(recs))
			}
			if !c.handoffs {
				if strings.Contains(prompt, "## Consumer receipt") || recs[0].ConsumerReceiptDigest != nil {
					t.Error("a tree without handoffs: changed the prompt or the record")
				}
				return
			}
			for _, w := range []string{"## Consumer receipt", rcptDigest, rcptLanding, "contract row 2 pass",
				"first test against the landing commit"} {
				if !strings.Contains(prompt, w) {
					t.Errorf("the prompt does not carry %q", w)
				}
			}
			if n := strings.Count(prompt, rcptDigest); n != 1 {
				t.Errorf("the prompt names the digest %d times, want once", n)
			}
			if recs[0].ConsumerReceiptDigest == nil || *recs[0].ConsumerReceiptDigest != rcptDigest {
				t.Errorf("consumer_receipt_digest = %s, want %q", sv(recs[0].ConsumerReceiptDigest), rcptDigest)
			}
			if err := deskkit.ValidateDispatchRecord(recs[0]); err != nil {
				t.Errorf("the record does not validate: %v", err)
			}
		})
	}
	t.Run("replay", testPickupReceiptReplay)
}

// The record grammar refuses a digest that is not a consumer-receipt-v1 digest, and a
// released line that carries one.
// regression: class consumer-receipt-pickup — the record holds only the derived digest grammar
func TestPickupReceiptRecordGrammar(t *testing.T) {
	for _, bad := range []string{"cr1-xyz", "cr1-0123456789abcdef01234567,", "sha256:00"} {
		if deskkit.ValidDispatchRecordField("consumer_receipt_digest", bad) {
			t.Errorf("consumer_receipt_digest %q was accepted", bad)
		}
	}
	if !deskkit.ValidDispatchRecordField("consumer_receipt_digest", rcptDigest+","+rcptDigest) {
		t.Error("two comma-joined digests were refused")
	}
}

// The replay: the consumer waits on the producer's delivery, the receipt arrives, pickup
// admits on the receipt it derives, and the prompt sends the first test to the landing commit.
// regression: class consumer-receipt-pickup — waiting, receipt, pickup, first test, in that order
func testPickupReceiptReplay(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	plantScripts(t, root)
	fixEntropy(t)
	plantReceiptTree(t, root, true)
	dispatch := func() (error, string) {
		pf := filepath.Join(t.TempDir(), "p.md")
		err := cmdDispatch([]string{"example-stream/07", "--root", root, "--repo", allowedRepo,
			"--brief", rcptBrief, "--kit", "worker", "--prompt-file", pf, "--quiet"})
		b, _ := os.ReadFile(emittedPathFor(pf))
		return err, string(b)
	}
	useReceiptEligibility(t, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/07","contract":"2",`+
		`"state":"unsatisfied","hold":"awaiting-delivery","owner":"producer's worker"}`), nil)
	err, _ := dispatch()
	if err == nil || !strings.Contains(err.Error(), "awaiting-delivery") || len(s.calls) != 0 {
		t.Fatalf("waiting: the consumer was not held before any child process: err=%v calls=%d", err, len(s.calls))
	}
	if recs := recordLines(t, home); len(recs) != 0 {
		t.Fatalf("waiting: a held pickup wrote a record: %s", dump(recs))
	}
	useReceiptEligibility(t, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/07","contract":"2",`+
		`"state":"satisfied","digest":"`+rcptDigest+`","landing_commit":"`+rcptLanding+`","result":"pass"}`), nil)
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	err, prompt := dispatch()
	if err != nil {
		t.Fatalf("receipt: pickup did not admit: %v", err)
	}
	i, j := strings.Index(prompt, "## Consumer receipt"), strings.Index(prompt, "first test against the landing commit")
	if i < 0 || j < i || !strings.Contains(prompt[i:j], rcptLanding) {
		t.Fatalf("first test: the prompt does not send the first test to landing commit %s", rcptLanding)
	}
	recs := recordLines(t, home)
	if len(recs) != 1 || recs[0].ConsumerReceiptDigest == nil || *recs[0].ConsumerReceiptDigest != rcptDigest {
		t.Fatalf("pickup: the record does not carry the derived digest: %s", dump(recs))
	}
}
