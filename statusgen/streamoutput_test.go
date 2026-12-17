package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func streamOutputFixture(t *testing.T) (root, streams string) {
	t.Helper()
	root = t.TempDir()
	streams = filepath.Join(root, "docs", "streams")
	for _, dir := range []string{"findings", "intake", "demo"} {
		mustMkdirAll(t, filepath.Join(streams, dir))
	}
	writeTemp(t, filepath.Join(streams, "findings"), "2026-07-08-first.md",
		"---\nid: F-01\ndate: 2026-07-08\ntitle: First finding\nresolved: false\n---\n\nBody.\n")
	writeTemp(t, filepath.Join(streams, "intake"), "2026-07-08-first.md",
		"---\nid: I-01\ndate: 2026-07-08\ntitle: First idea\ndisposition: new\n---\n\nBody.\n")
	return root, streams
}

func TestStreamOutputRefresh(t *testing.T) {
	root, streams := streamOutputFixture(t)
	brief := writeTemp(t, filepath.Join(streams, "demo"), "brief-01.md", "See [F-01](../FINDINGS.md).\n")
	when := time.Date(2026, 7, 8, 1, 0, 0, 0, time.UTC)
	report := driftReportPath(root, when)
	outputs := []string{brief, report, filepath.Join(streams, "INTAKE.md"), filepath.Join(streams, "FINDINGS.md")}
	if err := os.Chmod(brief, 0o600); err != nil {
		t.Fatal(err)
	}
	for pass := range 2 {
		if err := writeRegisterViews(root); err != nil {
			t.Fatal(err)
		}
		if got, err := writeDriftReport(root, "example/repo", nil, when); err != nil || got != report {
			t.Fatalf("report = %q, err = %v", got, err)
		}
		if n, err := backfillRegisterRefs(root); err != nil || n != 1-pass {
			t.Fatalf("backfill = %d, err = %v", n, err)
		}
		for i, path := range outputs {
			raw, err := os.ReadFile(path)
			want := []string{"[F-01](../findings/2026-07-08-first.md)", renderDriftReport("example/repo", when, nil), "First idea", "First finding"}[i]
			if err != nil || !strings.Contains(string(raw), want) {
				t.Fatalf("%s: missing %q, err = %v", path, want, err)
			}
			if pass == 0 && path != brief {
				if err := os.Chmod(path, 0o600); err != nil {
					t.Fatal(err)
				}
			} else if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("mode changed for %s: %v, %v", path, info, err)
			}
		}
		when = when.Add(time.Hour)
	}
}

func TestStreamOutputRefusesLinks(t *testing.T) {
	when := time.Unix(0, 0).UTC()
	for _, name := range []string{"INTAKE.md", "FINDINGS.md", "board-drift-1970-01-01.md", "demo/brief-01.md"} {
		t.Run(name, func(t *testing.T) {
			root, streams := streamOutputFixture(t)
			const original = "See [F-01](../FINDINGS.md).\n"
			target := writeTemp(t, t.TempDir(), "unchanged.md", original)
			if err := os.Symlink(target, filepath.Join(streams, name)); err != nil {
				t.Fatal(err)
			}
			var err error
			switch name {
			case "INTAKE.md", "FINDINGS.md":
				err = writeRegisterViews(root)
			case "demo/brief-01.md":
				_, err = backfillRegisterRefs(root)
			default:
				_, err = writeDriftReport(root, "example/repo", nil, when)
			}
			if err == nil {
				t.Error("expected refusal for linked output")
			}
			if got, err := os.ReadFile(target); err != nil || string(got) != original {
				t.Errorf("target changed, err = %v", err)
			}
		})
	}
}

func TestStreamOutputRefusesLinkedParent(t *testing.T) {
	root := t.TempDir()
	mustMkdirAll(t, filepath.Join(root, "docs"))
	dir := t.TempDir()
	if err := os.Symlink(dir, filepath.Join(root, "docs", "streams")); err != nil {
		t.Fatal(err)
	}
	if _, err := writeDriftReport(root, "example/repo", nil, time.Unix(0, 0)); err == nil {
		t.Error("expected refusal for linked parent")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("unexpected report directory contents: %v, %v", entries, err)
	}
}

func TestStreamOutputReplacesOnlySelectedName(t *testing.T) {
	root, streams := streamOutputFixture(t)
	when := time.Unix(0, 0)
	path := driftReportPath(root, when)
	prior := writeTemp(t, streams, "prior.md", "prior report")
	if err := os.Link(prior, path); err != nil {
		t.Fatal(err)
	}
	if _, err := writeDriftReport(root, "example/repo", nil, when); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(prior); err != nil || string(got) != "prior report" {
		t.Fatalf("refresh also changed the prior report: %q, %v", got, err)
	}
}
