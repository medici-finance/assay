package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The derived-board/12 fixtures: real file lists and real brief `files:` paths, recorded at
// c08f450727 in testdata/docs_only_witness/.
const docsOnlyDir = "testdata/docs_only_witness"

func docsOnlyFiles(t *testing.T, name string) []prFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(docsOnlyDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var files []prFile
	if err := json.Unmarshal(b, &files); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(files) == 0 {
		t.Fatalf("%s: empty fixture", name)
	}
	return files
}

func docsOnlyBrief(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(docsOnlyDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// docsOnlyClassifier is a classifier over cached file lists, with no forge. Any shape read
// answers could-not-check, so a PR that reached one would surface as an error.
func docsOnlyClassifier(t *testing.T, stderr *bytes.Buffer, codeBriefs map[string]bool, lists map[int]string) *authoringClassifier {
	t.Helper()
	cl := newAuthoringClassifier(nil, "o/r", nil)
	if stderr != nil {
		cl.stderr = stderr // a nil *bytes.Buffer must not become a non-nil io.Writer
	}
	cl.codeBriefs = codeBriefs
	for n, name := range lists {
		cl.cache[n] = filesResult{files: docsOnlyFiles(t, name)}
		cl.shapes[n] = shapeResult{err: errors.New("no shape read is expected")}
	}
	return cl
}

// mergedFixturePull is a merged backfill candidate named by its branch.
func mergedFixturePull(n int, ref, at string) ghPull {
	p := ghPull{Number: n, MergedAt: at, MergeCommitSHA: strings.Repeat("c", 40)}
	p.Head.Ref = ref
	return p
}

// #3370 against graph-execution/27 and #4410 against desktools-v2/30 change only documentation
// for code briefs, so each is set aside with the NOTICE; #3155 against desktools-v2/30 changes Go
// code and stays the delivery, and the newer #4410 no longer displaces it.
// regression: #8008
func TestDocsOnlyWitnessFixtures(t *testing.T) {
	for _, b := range []string{"graph-execution-27.brief.txt", "desktools-v2-30.brief.txt"} {
		if !codeBriefBody(docsOnlyBrief(t, b)) {
			t.Fatalf("%s: its files: paths name code, but it is not classified a code brief", b)
		}
	}
	var stderr bytes.Buffer
	cl := docsOnlyClassifier(t, &stderr, map[string]bool{"graph-execution/27": true, "desktools-v2/30": true},
		map[int]string{3370: "pr-3370.files.json", 4410: "pr-4410.files.json", 3155: "pr-3155.files.json"})
	for _, c := range []struct {
		n    int
		id   string
		want bool
	}{{3370, "graph-execution/27", true}, {4410, "desktools-v2/30", true}, {3155, "desktools-v2/30", false}} {
		stderr.Reset()
		got, err := cl.nonDelivery(c.n, c.id)
		if err != nil || got != c.want {
			t.Fatalf("PR #%d for %s: non-delivery=%v err=%v, want %v", c.n, c.id, got, err, c.want)
		}
		notice := strings.Contains(stderr.String(), "NOTICE") && strings.Contains(stderr.String(), "changes only documentation")
		if c.want && (!notice || !strings.Contains(stderr.String(), "PR #"+strconv.Itoa(c.n)) || !strings.Contains(stderr.String(), c.id)) {
			t.Fatalf("PR #%d: no NOTICE naming the PR, %s and the rule: %q", c.n, c.id, stderr.String())
		}
		if !c.want && stderr.Len() != 0 {
			t.Fatalf("PR #%d: a delivery printed a NOTICE: %q", c.n, stderr.String())
		}
	}

	// Both credited to desktools-v2/30: the older real delivery is the witness in both readers.
	prs := []PRRecord{
		{BriefRef: "desktools-v2/30", Number: 3155, State: prMerged, MergeSHA: "fe52a4fa8c"},
		{BriefRef: "desktools-v2/30", Number: 4410, State: prMerged, MergeSHA: "1095a3a"},
	}
	kept, undecided, unread := dropAuthoringPRs(cl, prs, []BriefIdent{{ID: "desktools-v2/30"}}, nil)
	if len(kept) != 1 || kept[0].Number != 3155 || len(undecided) != 0 || len(unread) != 0 {
		t.Fatalf("trailer fold: kept=%+v undecided=%v unread=%v, want only PR #3155", kept, undecided, unread)
	}
	pulls := []ghPull{
		mergedFixturePull(3155, "feat/desktools-v2-30", "2026-10-16T00:00:00Z"),
		mergedFixturePull(4410, "wd1025/desktools-v2-30", "2026-10-25T00:00:00Z"),
	}
	match, ok, why := matchBackfillPRChecked(pulls, "desktools-v2", "30", cl.nonDelivery)
	if !ok || match.Number != 3155 || why != "" {
		t.Fatalf("backfill: match=#%d ok=%v unread=%q, want PR #3155", match.Number, ok, why)
	}
}

// A documentation brief delivered by a documentation-only PR, a code brief delivered by a PR
// that also changes one Go file, an unreadable brief file and an empty file list each keep
// today's answer: the PR stays a witness (and an unreadable file list stays could-not-check).
// regression: #8008
func TestDocsOnlyWitnessKeepsRealDelivery(t *testing.T) {
	if codeBriefBody(docsOnlyBrief(t, "docs-brief.brief.txt")) {
		t.Fatal("a brief naming only documentation paths was classified a code brief")
	}
	if codeBriefBody("## Context\n\nfacts: none\n") {
		t.Fatal("a brief naming no path was classified a code brief")
	}
	if !codeBriefBody("## Deliverables\n\n- The rule in `statusgen/briefevidence.go`.\n") {
		t.Fatal("a Deliverables code span naming a Go file was not read")
	}
	if codeBriefBody("## Deliverables\n\n- `go test ./...` passes; see `docs/x.md` and `notImplementation`.\n") {
		t.Fatal("a command with spaces or a bare identifier was read as a code path")
	}

	dir := t.TempDir()
	broken := filepath.Join(dir, "brief-01-broken.md")
	if err := os.WriteFile(broken, []byte("---\nschema: brief-v2\nbrief: [unclosed\n---\n\n## Context\n\nfiles: `tools/x.go`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dir, "brief-02-missing.md"), broken} {
		if codeBriefFile(p) {
			t.Fatalf("%s: an unreadable or unparseable brief was classified a code brief", p)
		}
	}

	var stderr bytes.Buffer
	cl := docsOnlyClassifier(t, &stderr, map[string]bool{"graph-execution/27": true},
		map[int]string{10: "docs-pr.files.json", 11: "code-pr.files.json", 12: "pr-3370.files.json"})
	cl.cache[13] = filesResult{files: nil}
	cl.cache[14] = filesResult{err: errors.New("HTTP 500")}
	for _, c := range []struct {
		why    string
		n      int
		id     string
		errOut bool
	}{
		{"documentation brief, documentation-only PR", 10, "example-docs/01", false},
		{"code brief, PR with one Go file", 11, "graph-execution/27", false},
		{"unreadable brief file (not classified), documentation-only PR", 12, "example-missing/01", false},
		{"code brief, empty file list", 13, "graph-execution/27", false},
		{"code brief, unreadable file list", 14, "graph-execution/27", true},
	} {
		got, err := cl.nonDelivery(c.n, c.id)
		if got || (err != nil) != c.errOut {
			t.Fatalf("%s: non-delivery=%v err=%v, want a witness (error=%v)", c.why, got, err, c.errOut)
		}
	}
	if strings.Contains(stderr.String(), "changes only documentation") {
		t.Fatalf("a kept witness printed the docs-only NOTICE: %q", stderr.String())
	}
}

// With the rule switched off through its seam, the #3370 fixture is a witness again.
// regression: #8008
func TestDocsOnlyWitnessMutation(t *testing.T) {
	codeBriefs := map[string]bool{"graph-execution/27": true}
	cl := docsOnlyClassifier(t, nil, codeBriefs, map[int]string{3370: "pr-3370.files.json"})
	if got, err := cl.nonDelivery(3370, "graph-execution/27"); err != nil || !got {
		t.Fatalf("rule on: #3370 non-delivery=%v err=%v, want set aside", got, err)
	}
	docsOnlyWitnessRule = false
	t.Cleanup(func() { docsOnlyWitnessRule = true })
	cl = docsOnlyClassifier(t, nil, codeBriefs, map[int]string{3370: "pr-3370.files.json"})
	if got, err := cl.nonDelivery(3370, "graph-execution/27"); err != nil || got {
		t.Fatalf("rule off: #3370 non-delivery=%v err=%v, want a witness again", got, err)
	}
}

// Through applyReconcileBackfillWith and the trailer fold, a documentation-only match for a code
// brief leaves the row at todo; with #3155 and #4410 both credited to desktools-v2/30, both
// readers cite #3155 and the row moves to implemented. A full reconcile run over a board wires
// the code-brief reader in (admitPRWitnesses), and the rule's seam turns the witness back on.
// regression: #8008
func TestDocsOnlyWitnessBackfill(t *testing.T) {
	codeBriefs := map[string]bool{"graph-execution/27": true, "desktools-v2/30": true}
	lists := map[int]string{3370: "pr-3370.files.json", 4410: "pr-4410.files.json", 3155: "pr-3155.files.json"}

	// Backfill: graph-execution/27's only candidate is #3370.
	ge := BriefIdent{ID: "graph-execution/27", Version: 1}
	geIn := LifecycleInput{LookedAt: true, Briefs: []BriefIdent{ge}}
	cl := docsOnlyClassifier(t, nil, codeBriefs, lists)
	cells, unread := applyReconcileBackfillWith(DeriveLifecycle(geIn), geIn,
		[]ghPull{mergedFixturePull(3370, "docs/graph-execution-27", "2026-10-19T00:00:00Z")}, true, nil, cl.nonDelivery)
	if len(unread) != 0 || len(cells) != 1 || cells[0].Cell != "todo" {
		t.Fatalf("backfill: graph-execution/27 = %+v unread=%v, want todo", cells, unread)
	}
	// Trailer fold: the same answer.
	geIn.PRs = []PRRecord{{BriefRef: ge.ID, Number: 3370, State: prMerged, MergeSHA: "207e928"}}
	kept, _, unreadFold := dropAuthoringPRs(cl, geIn.PRs, geIn.Briefs, nil)
	geIn.PRs = kept
	if c := deriveSingle(t, ge, geIn); len(unreadFold) != 0 || c.Cell != "todo" {
		t.Fatalf("trailer fold: graph-execution/27 = %+v unread=%v, want todo", c, unreadFold)
	}

	// desktools-v2/30: an older real delivery and a newer documentation-only PR.
	dt := BriefIdent{ID: "desktools-v2/30", Version: 1}
	dtIn := LifecycleInput{LookedAt: true, Briefs: []BriefIdent{dt}}
	cl = docsOnlyClassifier(t, nil, codeBriefs, lists)
	cells, unread = applyReconcileBackfillWith(DeriveLifecycle(dtIn), dtIn, []ghPull{
		mergedFixturePull(3155, "feat/desktools-v2-30", "2026-10-16T00:00:00Z"),
		mergedFixturePull(4410, "wd1025/desktools-v2-30", "2026-10-25T00:00:00Z"),
	}, true, nil, cl.nonDelivery)
	if len(unread) != 0 || len(cells) != 1 || cells[0].Cell != "implemented" || !strings.Contains(cells[0].Witness, "PR #3155 ") {
		t.Fatalf("backfill: desktools-v2/30 = %+v unread=%v, want implemented on PR #3155", cells, unread)
	}
	dtIn.PRs = []PRRecord{
		{BriefRef: dt.ID, Number: 3155, State: prMerged, MergeSHA: "fe52a4fa8c"},
		{BriefRef: dt.ID, Number: 4410, State: prMerged, MergeSHA: "1095a3a"},
	}
	kept, _, unreadFold = dropAuthoringPRs(cl, dtIn.PRs, dtIn.Briefs, nil)
	dtIn.PRs = kept
	if c := deriveSingle(t, dt, dtIn); len(unreadFold) != 0 || c.Cell != "implemented" || !strings.Contains(c.MergedPR, "PR #3155 ") {
		t.Fatalf("trailer fold: desktools-v2/30 = %+v unread=%v, want implemented on PR #3155", c, unreadFold)
	}

	// The reconcile verb end to end: dg/05 becomes a code brief, and its only trailer PR changes
	// documentation only.
	run := func() BriefCell {
		t.Setenv("GITHUB_TOKEN", "test-token")
		root := copyDesignGateFixture(t)
		p := filepath.Join(root, "docs", "streams", "dg", "brief-05-todo.md")
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, append(b, []byte("\n## Context\n\nfiles: `internal/dg/dg.go`\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		authoringServer(t, []map[string]any{mergedPull(2400, "docs/dg-05", "Brief: dg/05\n")}, map[int][]map[string]any{2400: {
			{"filename": "docs/streams/dg/plan.md", "status": "added"},
			{"filename": "docs/streams/dg/brief-03-model-scoped.md", "status": "modified"},
		}}, nil)
		code, out := runReconcileCaptured(t, "--root", root, "--repo", "o/r", "--json")
		if code != reconcileOK {
			t.Fatalf("reconcile exit %d: %s", code, out)
		}
		return cellOf(t, out, "dg/05")
	}
	if c := run(); c.Cell != "todo" {
		t.Fatalf("reconcile: a documentation-only PR witnessed code brief dg/05: %+v", c)
	}
	docsOnlyWitnessRule = false
	t.Cleanup(func() { docsOnlyWitnessRule = true })
	if c := run(); c.Cell == "todo" || !strings.Contains(c.MergedPR+c.Witness, "PR #2400") {
		t.Fatalf("reconcile with the rule off: dg/05 = %+v, want PR #2400 as its witness (the wiring is what the first run proved)", c)
	}
}
