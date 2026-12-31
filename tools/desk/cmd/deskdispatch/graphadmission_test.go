package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/graphtest"
	"github.com/medici-finance/assay/workflow/contract"
)

// The command admits through the binding the loop engine uses. An admitted item's prompt carries its
// role packet; a held or repeated one gets no prompt and gives its claim back; with no binding, and
// for an item outside the cohort, the prompt is what it always was.
//
// regression: F-graph-admission-command
func TestGraphAdmissionDispatch(t *testing.T) {
	dispatchOnce := func(t *testing.T, w *graphtest.World, item string) (s *stub, rc int, stderr, prompt string) {
		t.Helper()
		s = &stub{}
		_, root := s.install(t)
		plantScripts(t, root)
		s.replies = happyReplies(filepath.Join(t.TempDir(), "home"))
		graphBinding = nil
		if w != nil {
			graphBinding = w.Binding
		}
		t.Cleanup(func() { graphBinding = nil })
		file := filepath.Join(t.TempDir(), "p.md")
		rc, stderr = runCapturingStderr(t, []string{item, "--root", root, "--prompt-file", file})
		b, _ := os.ReadFile(emittedPathFor(file))
		return s, rc, stderr, string(b)
	}

	for _, w := range []*graphtest.World{nil, graphtest.New(t)} {
		if _, rc, stderr, prompt := dispatchOnce(t, w, "another--01"); rc != deskkit.ExitOK || prompt == "" || strings.Contains(prompt, "## Role packet") {
			t.Fatalf("outside the cohort: rc %d, prompt %q\n%s", rc, prompt, stderr)
		}
	}

	w := graphtest.New(t)
	s, rc, stderr, prompt := dispatchOnce(t, w, graphtest.Item)
	if rc != deskkit.ExitOK || !strings.Contains(prompt, "## Role packet") || !strings.Contains(prompt, `"disposition":"unresolved"`) {
		t.Fatalf("admitted: rc %d, prompt %q\n%s", rc, prompt, stderr)
	}
	if w.Entry(1).State != deskkit.GraphLaunched || s.ran("dispatch-claim.sh release") {
		t.Fatalf("admitted: entry %q, released %v", w.Entry(1).State, s.ran("dispatch-claim.sh release"))
	}
	if err := w.Perform(w.Entry(1).Receipt, contract.DispatchEffect{Kind: "push", Target: "branch"}); err != nil {
		t.Fatalf("the handed-over run cannot act: %v", err)
	}

	stopped := graphtest.New(t)
	stopped.State.Stopped = true
	for name, c := range map[string]struct {
		w      *graphtest.World
		reason string
	}{"repeated": {w, "already dispatched"}, "stopped": {stopped, "stop-flag"}} {
		before := c.w.Reserved
		s, rc, stderr, prompt := dispatchOnce(t, c.w, graphtest.Item)
		if rc != deskkit.ExitRefused || prompt != "" || !strings.Contains(stderr, c.reason) || c.w.Reserved != before {
			t.Errorf("%s: rc %d, prompt %q\n%s", name, rc, prompt, stderr)
		}
		if !s.ran("dispatch-claim.sh release") {
			t.Errorf("%s: the claim is still held", name)
		}
	}

	// A dispatch that dies after admission leaves its attempt failed, so a new one may be tried.
	w = graphtest.New(t)
	s = &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	s.replies = append([]reply{{match: "deskwt add", stderr: "refused", code: deskkit.ExitRefused}}, happyReplies("")...)
	graphBinding = w.Binding
	if rc, stderr := runCapturingStderr(t, []string{graphtest.Item, "--root", root, "--prompt-file", filepath.Join(t.TempDir(), "p.md")}); rc == deskkit.ExitOK {
		t.Fatalf("a failed worktree dispatched:\n%s", stderr)
	}
	if e := w.Entry(1); e.State != deskkit.GraphFailed {
		t.Errorf("the aborted dispatch is %q", e.State)
	}
}
