package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func pickupWrite(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// pickupDispatch runs one dispatch; it returns the stub, the
// error and the emitted prompt ("" when none was written).
func pickupDispatch(t *testing.T, kit string, extra ...string) (*stub, error, string) {
	t.Helper()
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	pf := filepath.Join(t.TempDir(), "p.md")
	args := append([]string{"example-stream--07", "--root", root, "--repo", allowedRepo,
		"--kit", kit, "--prompt-file", pf, "--quiet"}, extra...)
	err := cmdDispatch(args)
	prompt := ""
	if b, rerr := os.ReadFile(emittedPathFor(pf)); rerr == nil {
		prompt = string(b)
	}
	return s, err, prompt
}

// A dropped flag stops the dispatch before any child process, so no claim exists.
func TestContextReceiptFlagsAreRefused(t *testing.T) {
	for _, flag := range []string{"--context-snapshot", "--context-receipt"} {
		s, err, _ := pickupDispatch(t, "worker", flag, t.TempDir())
		if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || len(s.calls) != 0 {
			t.Errorf("%s: %v after %d calls", flag, err, len(s.calls))
		}
	}
	if _, err, prompt := pickupDispatch(t, "worker"); err != nil || prompt == "" {
		t.Errorf("without the flags: %v", err)
	}
}

// regression: class consumer-receipt-pickup — pickupAdmit, the pickup assessment before the claim, runs the
// consumer-receipt recheck itself: a stale receipt holds there.
func TestPickupAdmitRechecksConsumerReceipt(t *testing.T) {
	root := t.TempDir()
	plantReceiptTree(t, root, true)
	calls := useReceiptEligibility(t, receiptRow(`{"producer":"example-stream/06","consumer":"example-stream/07",`+
		`"contract":"2","state":"unsatisfied","hold":"receipt-stale","owner":"producer"}`), nil)
	o := dispatchOpts{kit: "worker", root: root, brief: rcptBrief}
	receipts, err := pickupAdmit(o, o)
	if err == nil || !strings.Contains(err.Error(), "receipt-stale") {
		t.Fatalf("pickupAdmit did not hold a stale consumer receipt: err=%v", err)
	}
	if *calls != 1 || receipts != nil {
		t.Errorf("derivations=%d receipts=%v, want one derivation and nothing admitted", *calls, receipts)
	}
}
