package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ids that landed on main only in a legacy single-file register (INTAKE.md /
// FINDINGS.md) are part of the landed set, so a branch that migrates them into
// per-entry files keeps them unchanged and still lints clean. Ids the branch
// mints itself stay subject to every id rule. See issue #8396.

const legacyLongSlug = "I-legacy-slug-well-over-twenty-chars"

// legacyFindingSlug is an over-length slug-form finding heading id.
const legacyFindingSlug = "F-legacy-finding-slug-over-twenty"

// legacyIDs is every entry id the fixture's legacy registers carry: intake
// numeric and over-length slug, findings numeric, collision-suffix and
// over-length slug.
var legacyIDs = []string{"I-07", legacyLongSlug, "F-03", "F-22-a", legacyFindingSlug}

// legacyMigrationRepo builds a repo whose origin/main carries legacy entries
// only in INTAKE.md and FINDINGS.md, then a branch commit that moves them into
// per-entry files and adds the per-entry files named in extra.
func legacyMigrationRepo(t *testing.T, setRemote bool, extra map[string]string) string {
	t.Helper()
	root := t.TempDir()
	gitRun(t, root, "init", "-q")
	sdir := filepath.Join(root, "docs", "streams")
	mustMkdirAll(t, sdir)
	writeTemp(t, sdir, "INTAKE.md", "# Intake\n\n"+
		"## I-07 — 2026-05-01 — Legacy numeric intake\n\nDisposition: new\n\n"+
		"Follow-up tracked as I-55; compare F-77.\n\n"+
		"## "+legacyLongSlug+" — 2026-05-02 — Legacy long slug\n\nDisposition: new\n")
	writeTemp(t, sdir, "FINDINGS.md", "# Findings\n\n"+
		"## F-03 — 2026-05-03 — Legacy numeric finding\n\nAffects: x\nResolved: yes\n\n"+
		"## F-22-a — 2026-05-04 — Legacy suffixed finding\n\nAffects: x\nResolved: yes\n\n"+
		"## "+legacyFindingSlug+" — 2026-05-05 — Legacy slug finding\n\nAffects: x\nResolved: yes\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "main: legacy registers")
	if setRemote {
		gitRun(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	}

	// Branch: migrate every legacy entry to its own file, ids unchanged.
	if err := os.Remove(filepath.Join(sdir, "FINDINGS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(sdir, "INTAKE.md")); err != nil {
		t.Fatal(err)
	}
	idir := filepath.Join(sdir, "intake")
	fdir := filepath.Join(sdir, "findings")
	mustMkdirAll(t, idir)
	mustMkdirAll(t, fdir)
	writeTemp(t, idir, "2026-05-01-legacy-numeric.md",
		"---\nid: I-07\ndate: \"2026-05-01\"\ntitle: Legacy numeric intake\ndisposition: new\n---\n\nBody.")
	writeTemp(t, idir, "2026-05-02-legacy-long.md",
		"---\nid: "+legacyLongSlug+"\ndate: \"2026-05-02\"\ntitle: Legacy long slug\ndisposition: new\n---\n\nBody.")
	writeTemp(t, fdir, "2026-05-03-legacy-finding.md",
		"---\nid: F-03\ndate: \"2026-05-03\"\ntitle: Legacy numeric finding\naffects: [x]\nresolved: true\n---\n\nBody.")
	writeTemp(t, fdir, "2026-05-04-legacy-suffixed.md",
		"---\nid: F-22-a\ndate: \"2026-05-04\"\ntitle: Legacy suffixed finding\naffects: [x]\nresolved: true\n---\n\nBody.")
	writeTemp(t, fdir, "2026-05-05-legacy-slug.md",
		"---\nid: "+legacyFindingSlug+"\ndate: \"2026-05-05\"\ntitle: Legacy slug finding\naffects: [x]\nresolved: true\n---\n\nBody.")
	for name, body := range extra {
		writeTemp(t, idir, name, body)
	}
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "branch: migrate legacy registers")
	return root
}

func problemsNaming(problems []string, id string) []string {
	var out []string
	for _, p := range problems {
		if strings.Contains(p, `"`+id+`"`) {
			out = append(out, p)
		}
	}
	return out
}

// regression: #8396
func TestLegacyRegisterIDsLanded(t *testing.T) {
	root := legacyMigrationRepo(t, true, nil)
	g := grandfatheredIDs(root)
	for _, id := range legacyIDs {
		if !g[id] {
			t.Errorf("%s is on main in a legacy register but is not in the landed set: %v", id, g)
		}
	}
	problems := idFormatProblems(root)
	for _, id := range legacyIDs {
		if hit := problemsNaming(problems, id); len(hit) > 0 {
			t.Errorf("migrated legacy id %s was refused: %v", id, hit)
		}
	}
}

// regression: #8396
func TestLegacyMigrationNewNumeric(t *testing.T) {
	root := legacyMigrationRepo(t, true, map[string]string{
		"2026-06-01-new-numeric.md": "---\nid: I-98\ndate: \"2026-06-01\"\ntitle: New numeric\ndisposition: new\n---\n\nBody.",
	})
	hit := problemsNaming(idFormatProblems(root), "I-98")
	if len(hit) == 0 || !strings.Contains(hit[0], "numeric") {
		t.Errorf("brand-new numeric I-98 must still be refused as numeric; got %v", hit)
	}
}

// regression: #8396
func TestLegacyMigrationNewLongSlug(t *testing.T) {
	const id = "I-new-slug-much-longer-than-twenty"
	root := legacyMigrationRepo(t, true, map[string]string{
		"2026-06-02-new-long.md": "---\nid: " + id + "\ndate: \"2026-06-02\"\ntitle: New long slug\ndisposition: new\n---\n\nBody.",
	})
	hit := problemsNaming(idFormatProblems(root), id)
	if len(hit) == 0 || !strings.Contains(hit[0], "invalid id") {
		t.Errorf("brand-new over-length slug %s must still be refused; got %v", id, hit)
	}
}

// regression: #8396
func TestLegacyMigrationFailClosed(t *testing.T) {
	root := legacyMigrationRepo(t, false, nil)
	if g := grandfatheredIDs(root); len(g) != 0 {
		t.Fatalf("with origin/main unresolvable the landed set must stay empty; got %v", g)
	}
	if hit := problemsNaming(idFormatProblems(root), "I-07"); len(hit) == 0 {
		t.Error("with origin/main unresolvable, I-07 must be treated as new and refused")
	}
}

// regression: #8396
func TestLegacyProseIDNotLanded(t *testing.T) {
	// I-55 appears only in the body prose of a legacy entry, never as an
	// entry heading, so it is not landed; a new per-entry file using it is
	// still refused as a brand-new numeric id.
	root := legacyMigrationRepo(t, true, map[string]string{
		"2026-06-03-prose-id.md": "---\nid: I-55\ndate: \"2026-06-03\"\ntitle: Prose id reused\ndisposition: new\n---\n\nBody.",
	})
	g := grandfatheredIDs(root)
	for _, id := range []string{"I-55", "F-77"} {
		if g[id] {
			t.Errorf("%s is only mentioned in legacy body text but is in the landed set", id)
		}
	}
	hit := problemsNaming(idFormatProblems(root), "I-55")
	if len(hit) == 0 || !strings.Contains(hit[0], "numeric") {
		t.Errorf("prose-only id I-55 on a new entry must still be refused as numeric; got %v", hit)
	}
}
