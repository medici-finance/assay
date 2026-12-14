package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func residentFrag(ver, body string) string {
	return "## Assay resident operating rules\n\nRESIDENT OPERATING RULES (assay plugin v" + ver + ")\n\n" +
		body + "\n\nSee the assay skill bodies for the full operating manual.\n"
}

// installResidentFrag writes a fragment into a Codex home's plugin cache at version ver.
func installResidentFrag(t *testing.T, codexHome, ver, body string) string {
	t.Helper()
	p := filepath.Join(codexHome, "plugins", "cache", "assay", "assay", ver, "codex", "AGENTS-assay.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(residentFrag(ver, body)), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// adopterCell is a host cell whose checkout carries no plugins/ and whose Codex home is codexHome.
func adopterCell(t *testing.T, codexHome string) (*Cell, string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("adopter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &Env{vals: map[string]string{}, set: map[string]bool{}, src: map[string]string{}}
	env.Put("HOME", t.TempDir())
	env.Put("CODEX_HOME", codexHome)
	return &Cell{Name: "adopter", Kind: "house", Repo: repo, Env: env}, t.TempDir()
}

// regression: #8116
func TestCodexRulesAdopterCell(t *testing.T) {
	codexHome := t.TempDir()
	frag := installResidentFrag(t, codexHome, "2.3.4", "ADOPTER-RULE")
	c, wt := adopterCell(t, codexHome)
	if _, err := os.Stat(filepath.Join(c.Repo, "plugins")); !os.IsNotExist(err) {
		t.Fatalf("fixture repo must lack plugins/: %v", err)
	}
	var stdout string
	stderr := captureStderr(t, func() { stdout = captureStdout(t, func() { c.ensureCodexResidentRules(wt) }) })
	got, err := os.ReadFile(filepath.Join(wt, "AGENTS.md"))
	if err != nil {
		t.Fatalf("AGENTS.md not written (stderr %q): %v", stderr, err)
	}
	if !strings.Contains(string(got), "ADOPTER-RULE") || !strings.Contains(string(got), "<!-- assay:bindings:begin -->") {
		t.Fatalf("AGENTS.md lacks the delimited fragment:\n%s", got)
	}
	if !strings.Contains(stdout, "appended") || !strings.Contains(stdout, frag) {
		t.Fatalf("stdout %q should name the append and %s", stdout, frag)
	}
	// A second boot is a no-op.
	stdout = captureStdout(t, func() { c.ensureCodexResidentRules(wt) })
	again, _ := os.ReadFile(filepath.Join(wt, "AGENTS.md"))
	if stdout != "" || string(again) != string(got) {
		t.Fatalf("second boot changed AGENTS.md or printed %q", stdout)
	}
}

// regression: #8116
func TestCodexRulesStaleBlock(t *testing.T) {
	codexHome := t.TempDir()
	installResidentFrag(t, codexHome, "2.0.0", "NEW-RULE")
	c, wt := adopterCell(t, codexHome)
	stale := "# Notes\n\nKEEP-BEFORE\n\n<!-- assay:bindings:begin -->\n" +
		strings.TrimRight(residentFrag("1.9.9", "OLD-RULE"), "\n") +
		"\n\n**Desk transport for this repo:** github\n<!-- assay:bindings:end -->\n\nKEEP-AFTER\n"
	target := filepath.Join(wt, "AGENTS.md")
	if err := os.WriteFile(target, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout := captureStdout(t, func() { c.ensureCodexResidentRules(wt) })
	got, _ := os.ReadFile(target)
	s := string(got)
	if strings.Contains(s, "OLD-RULE") || !strings.Contains(s, "NEW-RULE") {
		t.Fatalf("stale block not replaced:\n%s", s)
	}
	if !strings.HasPrefix(s, "# Notes\n\nKEEP-BEFORE\n\n") || !strings.HasSuffix(s, "<!-- assay:bindings:end -->\n\nKEEP-AFTER\n") {
		t.Fatalf("content outside the markers changed:\n%s", s)
	}
	if !strings.Contains(s, "**Desk transport for this repo:** github") {
		t.Fatalf("forge line inside the block was dropped:\n%s", s)
	}
	if !strings.Contains(stdout, "refreshed v1.9.9 -> v2.0.0") {
		t.Fatalf("stdout %q should name the version step", stdout)
	}
}

// regression: #8116
func TestCodexRulesUnmarkedBlock(t *testing.T) {
	old := "# Top\n\n" + residentFrag("1.0.0", "OLD-RULE") + "\nTAIL-KEPT\n"
	out, action, err := mergeResidentRules([]byte(old), []byte(residentFrag("1.1.0", "NEW-RULE")))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if action != "refreshed v1.0.0 -> v1.1.0" || strings.Contains(s, "OLD-RULE") || !strings.Contains(s, "NEW-RULE") {
		t.Fatalf("action %q, got:\n%s", action, s)
	}
	if !strings.HasPrefix(s, "# Top\n\n<!-- assay:bindings:begin -->\n") || !strings.HasSuffix(s, "<!-- assay:bindings:end -->\n\nTAIL-KEPT\n") {
		t.Fatalf("outside content or delimiters wrong:\n%s", s)
	}
}

func TestCodexRulesNewerKept(t *testing.T) {
	cur := "<!-- assay:bindings:begin -->\n" + strings.TrimRight(residentFrag("3.0.0", "NEWER"), "\n") + "\n<!-- assay:bindings:end -->\n"
	out, action, err := mergeResidentRules([]byte(cur), []byte(residentFrag("2.0.0", "OLDER")))
	if err != nil || action != "" || out != nil {
		t.Fatalf("a newer block must be kept: action %q err %v", action, err)
	}
}

func TestCodexRulesUnstampedFrag(t *testing.T) {
	cur := "<!-- assay:bindings:begin -->\n## Assay resident operating rules\n<!-- assay:bindings:end -->\n"
	if _, _, err := mergeResidentRules([]byte(cur), []byte("## Assay resident operating rules\n\nno stamp\n")); err == nil {
		t.Fatal("an unstamped fragment must not overwrite an existing block")
	}
}

// regression: #8116
func TestCodexRulesMissingNotice(t *testing.T) {
	codexHome := t.TempDir()
	c, wt := adopterCell(t, codexHome)
	stderr := captureStderr(t, func() { c.ensureCodexResidentRules(wt) })
	want := "NOTICE: no resident-rules fragment in the installed Assay plugin at " +
		filepath.Join(codexHome, "plugins", "cache", "assay", "assay")
	if !strings.Contains(stderr, want) {
		t.Fatalf("stderr %q should contain %q", stderr, want)
	}
	if _, err := os.Stat(filepath.Join(wt, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("AGENTS.md must not be written: %v", err)
	}
}

func TestCodexRulesNewestBundle(t *testing.T) {
	codexHome := t.TempDir()
	installResidentFrag(t, codexHome, "1.10.0", "A")
	want := installResidentFrag(t, codexHome, "1.10.2", "B")
	installResidentFrag(t, codexHome, "1.9.99", "C")
	if err := os.MkdirAll(filepath.Join(codexHome, "plugins", "cache", "assay", "assay", "9.9.9-rc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := codexResidentFragment(codexHome); got != want {
		t.Fatalf("picked %s, want %s", got, want)
	}
}

func TestCodexRulesScrubbedHome(t *testing.T) {
	c := &Cell{Kind: "scrubbed", Home: "/cells/x/home", Env: &Env{vals: map[string]string{"CODEX_HOME": "/host/.codex"}}}
	if got, _ := c.codexLaunchHome(); got != filepath.Join("/cells/x/home", ".codex") {
		t.Fatalf("scrubbed cell codex home %s", got)
	}
}
