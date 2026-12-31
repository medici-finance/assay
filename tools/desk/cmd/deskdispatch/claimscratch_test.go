package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const scratchLine = "This run's own scratch folder is `"

// namedScratch is the scratch folder a prompt names, or "".
func namedScratch(prompt string) string {
	_, rest, ok := strings.Cut(prompt, scratchLine)
	if !ok {
		return ""
	}
	dir, _, _ := strings.Cut(rest, "`")
	return dir
}

// dispatchScratch dispatches key and returns the folder its prompt names, which must exist.
func dispatchScratch(t *testing.T, root, key string) string {
	t.Helper()
	promptFile := filepath.Join(t.TempDir(), "prompt.md")
	if rc := run([]string{key, "--root", root, "--prompt-file", promptFile}); rc != deskkit.ExitOK {
		t.Fatalf("dispatch %s rc = %d, want 0", key, rc)
	}
	body, err := os.ReadFile(emittedPathFor(promptFile))
	if err != nil {
		t.Fatalf("prompt file: %v", err)
	}
	dir := namedScratch(string(body))
	if dir == "" {
		t.Fatalf("the prompt for %s names no scratch folder", key)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("the named folder %s was not made: %v", dir, err)
	}
	return dir
}

// Two claims held at once in one session are told two folders, and writing a fixed name
// in one, later than the other, leaves the other folder holding only its own text.
//
// regression: #9799
func TestDispatchScratchPerWorker(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	s.replies = happyReplies(t.TempDir())

	one := dispatchScratch(t, root, "example-stream--07")
	two := dispatchScratch(t, root, "example-stream--08")
	if one == two {
		t.Fatalf("both workers were told %s", one)
	}
	for _, w := range []struct{ dir, text string }{{one, "one"}, {two, "two"}} {
		if err := os.WriteFile(filepath.Join(w.dir, "pr-body.md"), []byte(w.text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// By fixed name and by newest file alike: the first folder holds the first run's only.
	entries, err := os.ReadDir(one)
	if err != nil || len(entries) != 1 {
		t.Fatalf("first folder holds %d files (%v), want its own one", len(entries), err)
	}
	if got, err := os.ReadFile(filepath.Join(one, entries[0].Name())); err != nil || string(got) != "one" {
		t.Errorf("first folder reads %q (%v), want %q", got, err, "one")
	}
}

// A resumed claim is told its earlier folder; in a session with another TMPDIR it is told
// the new one.
//
// regression: #9799
func TestDispatchScratchOnResume(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	s.replies = happyReplies(t.TempDir())

	first := dispatchScratch(t, root, "example-stream--07")
	if again := dispatchScratch(t, root, "example-stream--07"); again != first {
		t.Errorf("the same claim was told %s then %s", first, again)
	}
	t.Setenv("TMPDIR", t.TempDir())
	if moved := dispatchScratch(t, root, "example-stream--07"); moved == first {
		t.Errorf("a new session's prompt still names the old session's folder %s", first)
	}
}

// A dry run names the folder and creates nothing.
//
// regression: #9799
func TestDispatchScratchDryRun(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	promptFile := filepath.Join(t.TempDir(), "prompt.md")
	if rc := run([]string{"example-stream--07", "--root", root, "--repo", allowedRepo, "--dry-run", "--prompt-file", promptFile}); rc != deskkit.ExitOK {
		t.Fatalf("dry run rc = %d, want 0", rc)
	}
	body, err := os.ReadFile(emittedPathFor(promptFile))
	if err != nil {
		t.Fatalf("prompt file: %v", err)
	}
	dir := namedScratch(string(body))
	if dir == "" {
		t.Fatal("the dry-run prompt names no scratch folder")
	}
	for _, p := range []string{dir, filepath.Dir(dir)} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("the dry run left %s (%v)", p, err)
		}
	}
}

// A folder that cannot be made emits no prompt and releases the claim.
//
// regression: #9799
func TestDispatchScratchFailure(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	s.replies = happyReplies(t.TempDir())
	promptFile := filepath.Join(t.TempDir(), "prompt.md")
	blocked := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", blocked)

	if rc := run([]string{"example-stream--07", "--root", root, "--prompt-file", promptFile}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("dispatch rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if _, err := os.Stat(emittedPathFor(promptFile)); err == nil {
		t.Error("a prompt was emitted with no scratch folder")
	}
	if !s.ran("dispatch-claim.sh release example-stream--07") {
		t.Error("the claim was left held")
	}
}

// Every kit, and both kinds of worker run, are told the folder.
//
// regression: #9799
func TestScratchFolderInEveryKit(t *testing.T) {
	for _, o := range []dispatchOpts{
		{kit: "worker"}, {kit: "worker", pr: 7}, {kit: "worker-objective"}, {kit: "review"}, {kit: "verifier"},
	} {
		o.item, o.tier, o.root = "example-stream--07", "any", t.TempDir()
		dir := filepath.Join(t.TempDir(), "claim")
		prompt, err := assemblePrompt(o, dispatchPlan{repo: allowedRepo, scratchPath: dir}, t.TempDir())
		if err != nil {
			t.Fatalf("kit %s: %v", o.kit, err)
		}
		if got := namedScratch(prompt); got != dir {
			t.Errorf("kit %s (pr %d) names %q, want %q", o.kit, o.pr, got, dir)
		}
	}
}
