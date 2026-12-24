package reviewhome

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeyFits(t *testing.T) {
	for key, want := range map[string]bool{
		"r--pr-7": true, "r--pr-7--deep": true, "r--pr-7--": false, "r--pr-77": false, "r--pr-7x": false, "x--pr-7": false, "a/r--pr-7": false,
	} {
		if got := (Receipt{Repo: "o/r", PR: 7, Key: key}).keyFits(); got != want {
			t.Errorf("keyFits(%q) = %v", key, got)
		}
	}
}

func TestExitIsRecordedOnce(t *testing.T) {
	dir := t.TempDir()
	r := Receipt{Attempt: "a@1"}
	for range 2 {
		if err := r.Acknowledge(dir); err != nil {
			t.Fatal(err)
		}
	}
	r.Attempt = "a@2"
	if r.Acknowledge(dir) == nil {
		t.Error("another attempt's exit replaced the first")
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("%d files left", len(left))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ExitFile)); string(b) != "a@1" {
		t.Errorf("recorded %q", b)
	}
}

func TestIncompleteReceipt(t *testing.T) {
	dir := t.TempDir()
	for _, text := range []string{"", "junk", "{}", `{"review_head":"x","checkout_head":"x","confirmed_review":"r"}`} {
		if err := os.WriteFile(filepath.Join(dir, ReceiptFile), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(dir); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}
