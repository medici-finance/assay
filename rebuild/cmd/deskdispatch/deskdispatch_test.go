package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every kit in the binary must yield a text for every lane and kind that a dispatch can ask of it.
func TestKitsCanBeCut(t *testing.T) {
	for _, name := range kitNames {
		text, err := kitText(name)
		if err != nil {
			t.Fatal(err)
		}
		c := reviewKit
		if strings.HasPrefix(name, "worker") {
			c = workerKit
		} else if name != "review" {
			continue
		}
		for _, part := range c.names {
			got, err := c.cut(text, part)
			if err != nil || got == "" || strings.Contains(got, "<!-- "+c.by+":") || strings.Contains(got, copyBegin) {
				t.Errorf("%s cut for %s: %d bytes, %v", name, part, len(got), err)
			}
		}
	}
	for _, bad := range []string{"<!-- lane:security:begin -->\nx", "<!-- lane:security:end -->\nx", "a <!-- lane:security:begin -->",
		"<!-- lane:zz:begin -->\nx\n<!-- lane:zz:end -->", "\n"} {
		if _, err := reviewKit.cut(bad, security); err == nil {
			t.Errorf("%q was cut", bad)
		}
	}
}

func TestItemKeys(t *testing.T) {
	for _, c := range []struct {
		item, brief string
		issue       int
	}{
		{"assay--s--01", "s/01", 0}, {"s--01", "s/01", 0}, {"s/01", "s/01", 0}, {"x:s/01", "s/01", 0},
		{"assay--issue-9", "assay/issue-9", 9}, {"issue-9", "", 9}, {"assay--issue-x", "assay/issue-x", 0}, {"solo", "", 0},
	} {
		if b, n := briefID(c.item), issueOf(c.item); b != c.brief || n != c.issue {
			t.Errorf("%s: brief %q, issue %d", c.item, b, n)
		}
	}
}

func TestBodyLane(t *testing.T) {
	for body, want := range map[string]string{
		"x\nVerdict: approve\n":                     correctness,
		"  security-review: FAIL  ":                 security,
		"Verdict: approve\nSecurity-Review: pass\n": "both",
		"Verdict: maybe":                            "",
		"> Verdict: approve":                        "",
	} {
		if got := bodyLane(body); got != want {
			t.Errorf("bodyLane(%q) = %q", body, got)
		}
	}
}

func TestCells(t *testing.T) {
	for row, want := range map[string][]string{
		"| 1 | `a \\| b` | c |": {"1", "`a \\| b`", "c"},
		"| 1 | | c":             {"1", "", "c"},
		"|":                     nil,
	} {
		if got := cellsOf(row); !slices.Equal(got, want) {
			t.Errorf("cellsOf(%q) = %q", row, got)
		}
	}
}

func TestInstructions(t *testing.T) {
	digest := strings.Repeat("a", 64)
	for v, want := range map[string]string{
		"review=/a@sha256:" + digest:                                 "",
		"review=/a@sha256:" + digest + ",worker=/b@sha256:" + digest: "",
		"review=/a@sha256:" + digest + ",review=/b@sha256:" + digest: "more than once",
		"zz=/a@sha256:" + digest:                                     "is not one of",
		"review=a@sha256:" + digest:                                  "is not absolute",
		"review=/a@sha256:" + strings.ToUpper(digest):                "is not 64 lowercase hex",
		"review=/a":                           "carries no",
		"review=/a@sha256:b@sha256:" + digest: "cannot carry",
		"":                                    "is not <kit>",
	} {
		if _, err := parseInstructions(v); want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("parseInstructions(%q) = %v", v, err)
		}
	}
}

func TestSignalGate(t *testing.T) {
	const pattern = `schema: workflow-pattern-v1
pattern: p
version: 1
`
	root := t.TempDir()
	dir := filepath.Join(root, "spec", "workflow-patterns")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "p-v1.yaml"), []byte(pattern), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(pattern))
	good := hex.EncodeToString(sum[:])
	for _, c := range []struct{ name, digest, reason string }{
		{"p", "", "pattern-revision"}, {"p", strings.Repeat("0", 64), "pattern-revision"},
		{"../p", good, "pattern-invalid"}, {"p", good, "pattern-invalid"},
	} {
		if v := signalGate(root, signalRun{pattern: c.name, digest: c.digest}); v.Verdict != "refuse" || v.Reason != c.reason {
			t.Errorf("%s %.6s: %s (%s)", c.name, c.digest, v.Verdict, v.Reason)
		}
	}
}
