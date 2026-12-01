package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A verifier home is cut into its own per-run parent, with a read-only merged-main
// snapshot of each sibling repository the brief declares (#7972); the prompt names them.
// regression: #7972
func TestVerifierSnapshotsSiblings(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	home := filepath.Join(t.TempDir(), "verify-example-stream-07-deskdispatch-test", "tracker-verify-example-stream-07-deskdispatch-test")
	s.replies = happyReplies(home)
	brief := "# Brief\n\n## Context\n\nfiles:\n- `tools/a.go`\n- `../zeta/docs/x.md`\n- `../alpha/lib/`\n- `../zeta/y.go`\n"
	if err := os.WriteFile(filepath.Join(root, "spec.md"), []byte(brief), 0o600); err != nil {
		t.Fatal(err)
	}
	prompt := filepath.Join(t.TempDir(), "p.md")
	rc := run([]string{"example-stream/07", "--root", root, "--kit", "verifier", "--model", "gpt-6-astra", "--brief", "spec.md",
		"--prompt-file", prompt})
	if rc != deskkit.ExitOK {
		t.Fatalf("verifier dispatch rc = %d, want 0", rc)
	}
	if !s.ran("--verify-parent --sibling alpha --sibling zeta --role verifier") {
		t.Fatalf("the verifier home was not given a per-run parent with its sorted, unique siblings: %v", s.deskwtCalls())
	}
	body, err := os.ReadFile(emittedPathFor(prompt))
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(home)
	for _, want := range []string{"`../alpha` → `" + filepath.Join(parent, "alpha") + "`", filepath.Join(parent, ".modcache")} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("prompt does not name %q", want)
		}
	}
}

// A worker home gets no per-run parent.
func TestWorkerHasNoVerifyParent(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	if rc := run([]string{"example-stream/07", "--root", root, "--model", "gpt-6-astra",
		"--prompt-file", filepath.Join(t.TempDir(), "p.md")}); rc != deskkit.ExitOK {
		t.Fatalf("worker dispatch rc = %d, want 0", rc)
	}
	if s.ran("--verify-parent") {
		t.Fatalf("a worker home was given a verifier parent: %v", s.deskwtCalls())
	}
}
