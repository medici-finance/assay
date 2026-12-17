package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Both the runner and the credit reader need positive evidence of absence.
// The fixture is deliberately not the production delivery.
// regression: #9108
func TestAdoptTreeFacts(t *testing.T) {
	root := t.TempDir()
	vfGit(t, root, vfMailHuman, "init", "-q")
	vfGit(t, root, vfMailHuman, "commit", "--allow-empty", "-qm", "parent")
	base := vfRev(t, root, "HEAD")
	write := func(file, content string) {
		p := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("forgeread/refresh/coordinator.go", "package refresh\n// type Coordinator struct{}\n")
	write("forgeread/refresh/gate.go", "package refresh\ntype Gate interface{}\n")
	vfCommit(t, root, vfMailHuman)
	comment := vfRev(t, root, "HEAD")
	write("forgeread/refresh/coordinator.go", "package refresh\ntype Coordinator struct{}\n")
	vfCommit(t, root, vfMailHuman)
	good := vfRev(t, root, "HEAD")
	write("forgeread/refresh/gate.go", "package refresh\ntype Gate interface{\n")
	vfCommit(t, root, vfMailHuman)
	bad := vfRev(t, root, "HEAD")
	write("forgeread/refresh/gate.go", "package refresh\ntype Gate = interface{}\n")
	vfCommit(t, root, vfMailHuman)
	alias := vfRev(t, root, "HEAD")
	write("forgeread/refresh/gate.go", "package refresh\ntype Gate interface{}\ntype Gate interface{}\n")
	vfCommit(t, root, vfMailHuman)
	duplicate := vfRev(t, root, "HEAD")
	write("forgeread/refresh/coordinator.go", "package refresh\nfunc f(){type Coordinator struct{}}\n")
	write("forgeread/refresh/gate.go", "package refresh\ntype Gate interface{}\n")
	vfCommit(t, root, vfMailHuman)
	local := vfRev(t, root, "HEAD")
	for _, tc := range []struct {
		name, rev      string
		co, gate, fail bool
	}{
		{"absent", base, false, false, false},
		{"comment", comment, false, true, false},
		{"present", good, true, true, false},
		{"malformed", bad, false, false, true},
		{"alias", alias, false, false, true},
		{"duplicate", duplicate, false, false, true},
		{"local", local, false, true, false},
		{"unreadable", strings.Repeat("c", 40), false, false, true},
		{"symbolic", "HEAD", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := adoptTreeFacts(root, tc.rev)
			if (err != nil) != tc.fail || f.coordinator != tc.co || f.gate != tc.gate || f.readable == tc.fail {
				t.Fatalf("facts %+v, error %v", f, err)
			}
		})
	}
	if _, err := coordinatorHistory(root); err == nil {
		t.Fatal("fixture accepted as coordinator history")
	}
}

// The typed walk must select exactly what a path-limited first-parent log
// selects: additions, edits, merges that bring a change, deletions, re-adds.
// regression: #9116
func TestAdoptChangesMatchLog(t *testing.T) {
	root := t.TempDir()
	vfGit(t, root, vfMailHuman, "init", "-q")
	vfGit(t, root, vfMailHuman, "commit", "--allow-empty", "-qm", "base")
	base := vfRev(t, root, "HEAD")
	brief, record := "docs/b.md", "docs/acceptance/r.txt"
	write := func(file, content string) {
		p := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("other.txt", "1")
	vfCommit(t, root, vfMailHuman)
	write(brief, "one\n")
	vfCommit(t, root, vfMailHuman)
	write(record, "rec\n")
	vfCommit(t, root, vfMailHuman)
	vfGit(t, root, vfMailHuman, "checkout", "-q", "-b", "side")
	write(record, "rec2\n")
	vfCommit(t, root, vfMailHuman)
	vfGit(t, root, vfMailHuman, "checkout", "-q", "-")
	write("other.txt", "2")
	vfCommit(t, root, vfMailHuman)
	vfGit(t, root, vfMailHuman, "merge", "--no-ff", "-q", "-m", "bring record", "side")
	vfGit(t, root, vfMailHuman, "checkout", "-q", "-b", "side2")
	write("other.txt", "3")
	vfCommit(t, root, vfMailHuman)
	vfGit(t, root, vfMailHuman, "checkout", "-q", "-")
	vfGit(t, root, vfMailHuman, "merge", "--no-ff", "-q", "-m", "unrelated", "side2")
	vfGit(t, root, vfMailHuman, "rm", "-q", brief)
	vfGit(t, root, vfMailHuman, "commit", "-qm", "delete")
	write(brief, "one\n")
	vfCommit(t, root, vfMailHuman)
	out, err := vfGitCommand(root, "log", "--first-parent", "--reverse", "--format=%H", base+"..HEAD", "--", brief, record).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(string(out))
	if len(want) != 5 {
		t.Fatalf("fixture log selected %d commits, want 5", len(want))
	}
	r := ordinaryGitCore(root)
	if r.err != nil || r.native != "" {
		t.Fatalf("typed reader unavailable: %v %s", r.err, r.native)
	}
	got, err := adoptChanges(root, r, base, brief, record)
	if err != nil || strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("typed walk %v (%v), log %v", got, err, want)
	}
}

func adoptFixture(t *testing.T) (adoptRecord, adoptDefinition) {
	t.Helper()
	a := adoptRecord{record: strings.Repeat("a", 40), control: strings.Repeat("b", 40), review: "12/34", controlReview: "21/43", image: "sha256:" + strings.Repeat("c", 64)}
	for i := range a.approvals {
		a.approvals[i] = rlURL(adoptRepo, rlIssue, rlComment+i)
	}
	var table strings.Builder
	table.WriteString("| # | Class | Command | Expect |\n|---|---|---|---|\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&table, "| %d | check:ci | `echo %d` | exit 0 |\n", i, i)
	}
	d := adoptDefinition{original: table.String()}
	var err error
	d.pinned, err = amendAdoptCommand(d.original, adoptAudit)
	if err != nil {
		t.Fatal(err)
	}
	d.final, err = amendAdoptCommand(d.pinned, adoptControl)
	if err != nil {
		t.Fatal(err)
	}
	return a, d
}

// regression: #9108
func TestAdoptHistory(t *testing.T) {
	a, d := adoptFixture(t)
	if trans, why := acceptanceRecordKind(a.line()); !trans || why != "" {
		t.Fatalf("descriptor not protected: %v %s", trans, why)
	}
	if _, err := parseAdoption(a.line()); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{a.line() + " record=" + a.record, strings.Replace(a.line(), "v1", "v2", 1), strings.Replace(a.line(), a.record, "HEAD", 1), strings.Replace(a.line(), a.approvals[1], a.approvals[0], 1), strings.Replace(a.line(), adoptRepo, "example/repo", 1)} {
		if _, why := acceptanceRecordKind(s); why == "" {
			t.Fatal("malformed descriptor falls through ordinary execution")
		}
		if _, err := parseAdoption(s); err == nil {
			t.Fatalf("accepted %s", s)
		}
	}
	if verifyTableSHA256(d.original) == verifyTableSHA256(d.original+" ") {
		t.Fatal("lost exact table whitespace")
	}
	root, _ := vfFixture(t, vfDefaults())
	old := transitionForge
	transitionForge = true
	t.Cleanup(func() { transitionForge = old })
	if _, why := protectedAcceptanceFor(d.final, "", a.line(), vfBrief(root)); !strings.Contains(why, "wrong coordinator path") {
		t.Fatal(why)
	}
	if _, err := coordinatorHistory(root); err == nil {
		t.Fatal("ordinary fixture supplied production history")
	}
	// Scripted history: each case binds its own coordinates, forge and record,
	// and its cleanups restore them.
	t.Run("complete", testAdoptHistoryComplete)
	t.Run("forged", testAdoptHistoryForged)
}

func adoptForge(a adoptRecord, d adoptDefinition) map[string]fakeResp {
	replies := map[string]fakeResp{fmt.Sprintf("/issues/%d", rlIssue): {200, rlIssueJSON("<!-- acceptance-adoption: " + adoptPath + " -->")}}
	for i, body := range d.payloads(a) {
		when := fmt.Sprintf("2026-01-0%dT00:00:00Z", 2+i*2)
		s := rlCommentJSONWith(rlHuman, "User", adoptRepo, rlIssue, body, when, when)
		replies[fmt.Sprintf("/comments/%d", rlComment+i)] = fakeResp{200, strings.Replace(s, strconv.Itoa(rlComment), strconv.Itoa(rlComment+i), 2)}
	}
	return replies
}

type adoptResponses map[string]string

func (rs adoptResponses) Do(req *http.Request) (*http.Response, error) {
	path := req.URL.Path
	body, ok := rs[path]
	if !ok {
		return nil, fmt.Errorf("unexpected path %s", path)
	}
	return (&fakeDoer{responses: map[string]fakeResp{path: {200, body}}}).Do(req)
}

// regression: #9108
func TestAdoptAuthority(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) { vfGit(t, root, vfMailHuman, args...) }
	git("init", "-q")
	git("commit", "--allow-empty", "-qm", "base")
	git("checkout", "-qb", "record")
	if err := os.WriteFile(filepath.Join(root, "definition"), []byte("reviewed"), 0600); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, root, vfMailHuman)
	head := vfRev(t, root, "HEAD")
	git("checkout", "-q", "main")
	git("merge", "--no-ff", "-qm", "merge", "record")
	merge := vfRev(t, root, "HEAD")
	pr := "/repos/" + adoptRepo + "/pulls/12"
	pull := fmt.Sprintf(`{"merged":true,"merge_commit_sha":%q,"merged_at":"2026-01-02T00:00:00Z","head":{"sha":%q},"user":{"login":"author"}}`, merge, head)
	review := fmt.Sprintf(`{"id":34,"state":"APPROVED","commit_id":%q,"submitted_at":"2026-01-01T00:00:00Z","user":{"login":"reviewer"}}`, head)
	for _, tc := range []struct{ from, to string }{{"", ""}, {"APPROVED", "DISMISSED"}, {"reviewer", "author"}, {head, merge}, {"2026-01-01", "2026-01-03"}} {
		client := &ghClient{doer: adoptResponses{pr: pull, pr + "/reviews/34": strings.Replace(review, tc.from, tc.to, 1)}, base: githubAPIBase, token: "x"}
		_, err := adoptReview(client, root, "12/34", merge, "definition", []string{"reviewer", "author"})
		if (err == nil) != (tc.from == "") {
			t.Fatalf("review %q: %v", tc.from, err)
		}
	}

	a, d := adoptFixture(t)
	for _, change := range []struct{ from, to string }{
		{"User", "Bot"}, {"example-human", "unknown"}, {"2026-01-04T00:00:00Z", "2026-01-01T00:00:00Z"},
		{"updated_at\":\"2026-01-04", "updated_at\":\"2026-01-05"}, {"repos/medici-finance", "repos/unrelated"},
		{"issues/41", "issues/42"}, {"rows=10.Command", "rows=11.Command"}, {"acceptance-adoption:", "other:"},
	} {
		responses := adoptForge(a, d)
		for k, v := range responses {
			if k == "/comments/9002" || k == "/issues/41" {
				v.body = strings.Replace(v.body, change.from, change.to, 1)
				responses[k] = v
			}
		}
		if _, err := adoptRulings(newFakeClient(&fakeDoer{responses: responses}), rlLogins, d, a, adoptDate(1), adoptDate(5)); err == nil {
			t.Fatalf("accepted change %q", change.from)
		}
	}
}

func adoptDate(day int) time.Time { return time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC) }

// regression: #9108
func TestAdoptSequence(t *testing.T) {
	a, d := adoptFixture(t)
	for n := 0; n <= 3; n++ {
		f := adoptForge(a, d)
		for i := n; i < 3; i++ {
			delete(f, fmt.Sprintf("/comments/%d", rlComment+i))
		}
		at, err := adoptRulings(newFakeClient(&fakeDoer{responses: f}), rlLogins, d, a, adoptDate(1), adoptDate(5))
		if n == 3 && (err != nil || !at.Equal(adoptDate(6))) {
			t.Fatalf("valid chain: %v %v", at, err)
		}
		if n < 3 && err == nil {
			t.Fatalf("%d approvals accepted", n)
		}
	}
	f := adoptForge(a, d)
	d.pinned += " "
	if _, err := adoptRulings(newFakeClient(&fakeDoer{responses: f}), rlLogins, d, a, adoptDate(1), adoptDate(5)); err == nil {
		t.Fatal("accepted changed predecessor")
	}
}

// regression: #9108
func TestAdoptControl(t *testing.T) {
	base := adoptFacts{readable: true}
	f := failFirst{State: baseRed, Exit: 42, OutputDigest: "sha256:" + verifyTableSHA256(""), LogName: "row-000010.log"}
	if !adoptBaseFailure("10", f, nil, base) {
		t.Fatal("confirmed absence rejected")
	}
	for _, exit := range []int{2, 1, 0, 127, -1} {
		g := f
		g.Exit = exit
		if adoptBaseFailure("10", g, nil, base) {
			t.Fatalf("credited exit %d", exit)
		}
	}
	if adoptBaseFailure("10", f, nil, adoptFacts{}) || adoptBaseFailure("10", f, nil, adoptFacts{readable: true, gate: true}) {
		t.Fatal("credited ambiguous absence")
	}
	f.Exit = 1
	for _, s := range []string{"", "go: directory not found", "command not found", "--- FAIL: TestRefreshJoinedFlow (0.5s)"} {
		f.OutputDigest = "sha256:" + verifyTableSHA256(s)
		if adoptBaseFailure("1", f, []byte(s), base) != strings.HasPrefix(s, "--- FAIL:") {
			t.Fatal(s)
		}
	}
}

func adoptSpan(t *testing.T, a adoptRecord, d adoptDefinition, mutate func([]witness)) string {
	t.Helper()
	return adoptSpanFor(t, a, d, strings.Repeat("d", 40), "verify[bot]", "test-model", mutate)
}

// adoptSpanFor is one closed adoption span at source, run by runner and
// attested with model on issue 123 of the coordinator's repository.
func adoptSpanFor(t *testing.T, a adoptRecord, d adoptDefinition, source, runner, model string, mutate func([]witness)) string {
	t.Helper()
	run := strings.Repeat("e", 64)
	key := adoptRunKey(a, source, run)
	var rows []witness
	for i, r := range briefVerifyRows(d.final) {
		exit := 1
		if r.ID == "10" {
			exit = 42
		}
		f := failFirstCell(ffShort(adoptParent), baseRed, exit, source) + " · delivering=" + ffShort(adoptDelivery) + " · adoption=" + key + " step=" + adoptStep(r.ID) + fmt.Sprintf(" output=sha256:%064x log=row-%06d.log", i+1, i+1)
		if r.ID == "10" {
			f = strings.Replace(f, fmt.Sprintf("%064x", i+1), verifyTableSHA256(""), 1)
		}
		rows = append(rows, witness{ID: r.ID, Command: r.Command, State: statePass, Exit: 0, Date: "2026-01-08", Tree: source, Runner: runner, HostOnBehalfOf: true, OutHash: "abcdef123456", Sandbox: sandboxContainerNetns, Base: f})
	}
	if mutate != nil {
		mutate(rows)
	}
	tree := "sha256:" + strings.Repeat("f", 64)
	span := witnessTable(rows) + "\nTree-Digest: " + tree + "\nContainer-Image: " + a.image + "\nVerification-Attestation: " + adoptRepo + "#123 run=" + run + " source=" + source + " brief=" + adoptPath + " model=" + model + " tier=strong\n"
	hash, err := bracketDigest(span)
	if err != nil {
		t.Fatal(err)
	}
	return span + "Admission-Bracket: run=" + run + " source=" + source + " tree=" + tree + " witness=" + hash + " opened=2026-01-08T00:00:00Z closed=2026-01-08T00:02:00Z before=receipt after=check-verifier\n"
}

// regression: #9108
func TestAdoptWitness(t *testing.T) {
	a, d := adoptFixture(t)
	base, head := adoptFacts{readable: true}, adoptFacts{true, true, true}
	check := func(span string, at time.Time) error {
		_, err := adoptWitness(span, d, a, at, base, head, "verify[bot]")
		return err
	}
	good := adoptSpan(t, a, d, nil)
	_, line, why := spanOwnLines(strings.Split(good, "\n"))
	if why != "" {
		t.Fatal(why)
	}
	for _, delivery := range []string{adoptDelivery, adoptParent} {
		_, err := adoptExecution(a.line(), line, a.image, adoptParent, delivery)
		if (delivery == adoptDelivery) != (err == nil) {
			t.Fatalf("delivery %s: %v", delivery, err)
		}
	}
	if err := check(good, adoptDate(6)); err != nil {
		t.Fatal(err)
	}
	other := a
	other.image = "sha256:" + strings.Repeat("1", 64)
	if _, err := adoptWitness(good, d, other, adoptDate(6), base, head, "verify[bot]"); err == nil {
		t.Fatal("changed release credited")
	}
	if check(good, adoptDate(8)) == nil || check(good+good, adoptDate(6)) == nil {
		t.Fatal("stale or mixed evidence")
	}
	for i := 0; i < 12; i++ {
		for _, change := range []func(*witness){
			func(w *witness) { w.State = stateSkipped },
			func(w *witness) { w.Base = strings.Replace(w.Base, "red", "green", 1) },
			func(w *witness) { w.Tree = strings.Repeat("f", 40) },
			func(w *witness) { w.Command = "true" },
			func(w *witness) { w.Runner = "other" },
			func(w *witness) { w.Base = strings.Replace(w.Base, "adoption=", "adoption=a", 1) },
			func(w *witness) {
				w.Base = strings.Replace(w.Base, "rc=42", "rc=2", 1)
				w.Base = strings.Replace(w.Base, "rc=1 ", "rc=2 ", 1)
			},
		} {
			s := adoptSpan(t, a, d, func(ws []witness) { change(&ws[i]) })
			if check(s, adoptDate(6)) == nil {
				t.Fatalf("row %d credited", i+1)
			}
		}
	}
	head.gate = false
	if check(good, adoptDate(6)) == nil {
		t.Fatal("missing gate credited")
	}
}

// regression: #9108
func TestAdoptReaders(t *testing.T) {
	t.Run("withdrawn", testAdoptReaderWithdrawal)
	a, d := adoptFixture(t)
	path := filepath.Join(t.TempDir(), adoptPath)
	old := transitionForge
	transitionForge = false
	t.Cleanup(func() { transitionForge = old })
	if _, why := protectedAcceptanceFor(d.final, "", a.line(), path); !strings.Contains(why, "authority") {
		t.Fatal(why)
	}
	for _, raw := range []string{a.line(), a.line() + "\n" + adoptSpan(t, a, d, nil), adoptSpan(t, a, d, nil)} {
		if _, why := closureWitnesses(d.final, raw, path); why == "" {
			t.Fatal("credited without authority")
		}
	}
	// A complete and a forged run on scripted history, through every reader.
	t.Run("complete", testAdoptReadersComplete)
	t.Run("forged row 10", testAdoptReadersForged)
}

// regression: #9108
func TestAdoptPreservation(t *testing.T) {
	if !adoptPreserved("first\nsecond", "first\nsecond\nlater") || adoptPreserved("first\nsecond", "first\nedited\nlater") || adoptPreserved("first", "first-edited") {
		t.Fatal("invalid evidence append policy")
	}
	p, why := protectedAcceptance(vfVerify, "")
	if why != "" || p.Verify != vfVerify || p.Prospective != "" {
		t.Fatal("ordinary table changed")
	}
}

func testAdoptReaderWithdrawal(t *testing.T) {
	a, d := adoptFixture(t)
	old := transitionForge
	transitionForge = false
	t.Cleanup(func() { transitionForge = old })
	for _, forged := range []bool{false, true} {
		root := t.TempDir()
		path := filepath.Join(root, adoptPath)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		span := adoptSpan(t, a, d, func(ws []witness) {
			if forged {
				ws[9].Base = strings.Replace(ws[9].Base, "rc=42", "rc=2", 1)
			}
		})
		raw := a.line() + "\n\n" + span + "\n**VERIFY: PASS**\n"
		const key = "forge-neutral/51"
		source := strings.Repeat("d", 40)
		if _, err := flipLatestPass(raw); err != nil {
			t.Fatal(err)
		}
		report, err := os.CreateTemp(root, "audit")
		if err != nil {
			t.Fatal(err)
		}
		if runVerifyrunCheck(path, d.final, raw, root, report) != verifyrunExitCouldNot {
			t.Fatal("audit credited without authority")
		}
		if err := report.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := flipEvidenceDecision(key, d.final, raw, path, source, "verify[bot]"); err == nil {
			t.Fatal("flip credited without authority")
		}
		art := briefArtifacts{Path: path, Verify: d.final, Evidence: raw}
		if _, err := checkSelectedClosure(root, key, "verified", "2026-01-08 verify[bot]", art); err == nil {
			t.Fatal("selected closure credited without authority")
		}
		if _, why := closureRunWitnesses(d.final, raw, span, path); !strings.Contains(why, "authority") {
			t.Fatalf("lost full-record guard: %s", why)
		}
		bf := &BriefFile{Verify: d.final, Evidence: raw}
		if obs := observeBrief(root, path, key, bf); !strings.Contains(obs.AcceptanceProblem, "authority") {
			t.Fatalf("coverage failed to withhold: %s", obs.AcceptanceProblem)
		}
		text := "---\nbrief: assay:assay:forge-neutral:51\ntitle: Test\nwhy: Fixture\nwave: 1\ndepends: []\nunblocks: []\neffort: M\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}\nissues: []\nauthored: 2026-01-01 by fixture\nsources: [fixture]\ngate-why: Fixture\ngate: human\nversion: 13\nschema: brief-v2\n---\n\n## Verify\n\n" + d.final + "\n## Evidence\n\n" + raw
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		readme := "---\nstream: forge-neutral\nstatus: active\npriority: P1\ntrack: platform\n---\n\n# Coordinator\n\n## Briefs\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 51 | [Coordinator](./" + filepath.Base(path) + ") | 1 | M | implemented | — | — |\n"
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "README.md"), []byte(readme), 0600); err != nil {
			t.Fatal(err)
		}
		vfGit(t, root, vfMailHuman, "init", "-q")
		vfCommit(t, root, vfMailVerifier)
		resetReadMemo()
		data, streams, err := loadReconcileFoldData(root)
		if err != nil || len(data) != 1 || !data[0].parsed {
			t.Fatalf("reader fixture: %d %v", len(data), err)
		}
		if w, ok, _ := foldVerified(data[0], evaluateCoverage(root, streams, coverageOptions{})); ok || w.Passed {
			t.Fatal("foldVerified accepted evidence without approval")
		}
		tree := treeFoldInputs(root, streams, data)
		cell := overlayWitness(data[0].ident, BriefCell{Cell: "implemented"}, LifecycleInput{Witnesses: tree.witnesses})
		if cell.Cell != "implemented" {
			t.Fatal("board advanced without approval")
		}
		revision := vfRev(t, root, "HEAD")
		blob, _, err := readAcceptanceBlob(root, revision, adoptPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := readAcceptanceDefinition(root, acceptanceSource{Repository: adoptRepo, Revision: revision, BriefPath: adoptPath, BriefBlob: blob}); err == nil || !strings.Contains(err.Error(), "authority") {
			t.Fatalf("adjudication did not recheck authority: %v", err)
		}
		stream := &Stream{Root: root, Dir: filepath.Dir(path), Name: "forge-neutral", Briefs: []Brief{{Num: "51", Status: "verified"}}}
		if probs := protectedClosureProblems([]*Stream{stream}); len(probs) != 1 || !strings.Contains(probs[0], "authority") {
			t.Fatalf("lint missed withdrawal: %v", probs)
		}
	}
}
