package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

func exerciseProof(t *testing.T, p proofProgram, old, delivered string) (string, proofProgram, proofTrace) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "subject")
	mustWrite(t, path, old)
	mustGitInit(t, root)
	p.Parent = mustGitOut(t, root, "rev-parse", "HEAD")
	mustWrite(t, path, delivered)
	mustWrite(t, filepath.Join(root, "change"), "delivery")
	mustGitCommitAll(t, root, "delivery")
	p.Delivery = mustGitOut(t, root, "rev-parse", "HEAD")
	p.Path = "subject"
	p.CheckDigest = proofHash(p.Row)
	p.Image = "sha256:" + proofHash("image")
	p.Version = 2
	trace, err := p.execute(root, t.TempDir(), "admission", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return root, p, trace
}

func proofPair(p proofProgram, tr proofTrace) (evaluation.ComparisonSubject, evaluation.ComparisonAuthority, []evaluation.ComparisonRun) {
	d := proofDefinition{Program: p, Source: strings.Repeat("c", 40), Ref: proofRef{Merge: strings.Repeat("d", 40)}}
	s := d.subject(tr)
	a := evaluation.ComparisonAuthority{Policy: "1b", Reviewed: s, Approved: s, MergedAt: 10, ApprovedAt: 11, IndependentReview: true, MappedHuman: true, Approval: "human"}
	makeRun := func(id, tier string) evaluation.ComparisonRun {
		return evaluation.ComparisonRun{Subject: s, Approval: a.Approval, Verifier: evaluation.ControlAdmission{Run: id, Issue: id, Source: s.Source, Model: "model-" + id, Tier: tier}, AdmittedAt: 12, Steps: tr.Steps}
	}
	return s, a, []evaluation.ComparisonRun{makeRun("1", "strong"), makeRun("2", "any")}
}

func assertProof(t *testing.T, p proofProgram, tr proofTrace) {
	t.Helper()
	s, a, runs := proofPair(p, tr)
	check := func() string { return evaluation.ComparisonProblem(s, tr.Parent, tr.Delivery, a, runs) }
	if why := check(); why != "" {
		t.Fatal(why)
	}
	runs[1].Steps[1].RetainedOutput = nil
	if check() == "" {
		t.Fatal("missing primary output")
	}
}

func parityProgram() proofProgram {
	return proofProgram{Brief: "desk-containers/26", Row: "9", Kind: "preservation", Assertion: "parity", Fault: "change oracle", Operation: "equals", Operand: "aligned", Good: "aligned", Bad: "different", Before: "aligned", After: "drift"}
}

// regression: #9527
func TestFailFirstCustody(t *testing.T) {
	root, p, tr := exerciseProof(t, parityProgram(), "aligned", "aligned")
	assertProof(t, p, tr)
	for _, mutate := range []func(*proofProgram){
		func(x *proofProgram) { x.Path = "../subject" },
		func(x *proofProgram) { x.Path = "missing" },
		func(x *proofProgram) { x.Operation = "exec" },
		func(x *proofProgram) { x.Good = "" },
		func(x *proofProgram) { x.Bad = x.Good },
		func(x *proofProgram) { x.Before = "inert" },
		func(x *proofProgram) { x.Parent = x.Delivery },
	} {
		x := p
		mutate(&x)
		if _, err := x.execute(root, t.TempDir(), "admission", time.Now().Add(time.Minute)); err == nil {
			t.Fatal("invalid runner accepted")
		}
	}
	if _, err := p.execute(root, t.TempDir(), "admission", time.Now()); err == nil {
		t.Fatal("timed out")
	}
	s, a, runs := proofPair(p, tr)
	runs[1].Subject.RunnerDigest = proofHash("swapped")
	if evaluation.ComparisonProblem(s, tr.Parent, tr.Delivery, a, runs) == "" {
		t.Fatal("swapped runner")
	}
	runs[1].Subject = s
	runs[1].Steps[0].OutputDigest = proofHash("forged")
	if evaluation.ComparisonProblem(s, tr.Parent, tr.Delivery, a, runs) == "" {
		t.Fatal("forged output")
	}
}

// regression: #9527. Exercise synthetic inputs only. No service result or
// row approval is inferred from these model fixtures.
func TestFailFirstDC26(t *testing.T) {
	for _, c := range []struct{ row, assertion, good, bad string }{
		{"3", "Compose refuses missing secrets", "refuse missing secrets", "allow missing secrets"},
		{"5", "no inline credential", "POSTGRES_PASSWORD_FILE=/run/fixture", "POSTGRES_PASSWORD=synthetic"},
		{"7", "deny cross-cell connection", "deny cell B", "allow cell B"},
		{"9", "parity", "aligned", "drift"},
		{"10", "package assertion", "registry consistent", "registry mismatch"},
		{"11", "lint", "valid", "violation"},
		{"12", "selected database", "example-cell", "postgres"},
	} {
		t.Run(c.row, func(t *testing.T) {
			p := parityProgram()
			p.Row, p.Assertion, p.Fault = c.row, c.assertion, c.bad
			p.Good, p.Before, p.Operand, p.After, p.Bad = c.good, c.good, c.good, c.bad, c.bad
			old := c.good
			if c.row != "9" && c.row != "11" {
				p.Kind = "change"
				old = c.bad
			}
			root, p, tr := exerciseProof(t, p, old, c.good)
			assertProof(t, p, tr)
			p.Path = "missing-input"
			if _, err := p.execute(root, t.TempDir(), "admission", time.Now().Add(time.Minute)); err == nil {
				t.Fatal("missing input earned credit")
			}
		})
	}
	t.Run("11a", func(t *testing.T) { exerciseRange(t, false) })
}

func exerciseRange(t *testing.T, marked bool) {
	t.Helper()
	const route = "web/fixed.go: fixed-here"
	root, parent, delivery := deliveryFixture(t, []string{route})
	p := proofProgram{Brief: "alpha/01", Version: 1, Parent: parent, Delivery: delivery, Marked: marked, Row: "11a", CheckDigest: proofHash("consumer"), Kind: "delivery-range", Assertion: "required route", Fault: route, Operation: "remove-route", Operand: route}
	tr, err := p.execute(root, t.TempDir(), "range", time.Now().Add(time.Minute))
	if err != nil || tr.Parent != evaluation.BaseParentRefusal {
		t.Fatalf("range %v %+v", err, tr)
	}
	assertProof(t, p, tr)
	cmd := "statusgen --root . --consumers --brief alpha/01 --delivery " + delivery + " --base " + parent
	if !p.exactRange(cmd) || p.exactRange(cmd+" --base "+parent) || p.exactRange(strings.Replace(cmd, parent, delivery, 1)) {
		t.Fatal("consumer command pin mismatch")
	}
	p.Parent = delivery
	if _, err := p.execute(root, t.TempDir(), "range", time.Now().Add(time.Minute)); err == nil {
		t.Fatal("empty range")
	}
}

// regression: #9527
func TestFailFirstRangeAndPreservation(t *testing.T) {
	for _, marked := range []bool{false, true} {
		program := parityProgram()
		program.Marked = marked
		d := proofDefinition{Program: program, Ref: proofRef{URL: rlURL(adoptRepo, rlIssue, rlComment)}, Issue: rlIssue}
		for _, mode := range []string{"valid", "app", "agent", "unmapped", "edited", "wrong row", "prior"} {
			login, kind, body, created := rlHuman, "User", d.payload(), "2026-01-09T00:00:00Z"
			updated := created
			switch mode {
			case "app":
				kind = "Bot"
			case "agent":
				login = "assay-worker-app[bot]"
			case "unmapped":
				login = "unknown-person"
			case "edited":
				updated = "2026-01-10T00:00:00Z"
			case "wrong row":
				body = strings.Replace(body, "row=9", "row=11", 1)
			case "prior":
				created = "2026-01-01T00:00:00Z"
				updated = created
			}
			replies := map[string]fakeResp{
				fmt.Sprintf("/issues/%d", rlIssue):     {200, rlIssueJSON("ruling")},
				fmt.Sprintf("/comments/%d", rlComment): {200, rlCommentJSONWith(login, kind, adoptRepo, rlIssue, body, created, updated)},
			}
			_, err := d.confirmComment(newFakeClient(&fakeDoer{responses: replies}), d.subject(proofTrace{}), adoptDate(7), rlLogins)
			if (err == nil) != (mode == "valid") {
				t.Fatalf("%s marked=%v: %v", mode, marked, err)
			}
		}
	}

	for _, marked := range []bool{true, false} {
		exerciseRange(t, marked)
		p := parityProgram()
		p.Marked, p.Row, p.Brief = marked, "3", "graph-execution/41"
		p.Operation, p.Operand = "forbid-import", "example.org/sqlite"
		p.Assertion, p.Fault = "embedded engine", "plant import"
		p.Good, p.Bad = "package journal\n", "package journal\nimport _ \"example.org/sqlite\"\n"
		p.Before, p.After = p.Good, p.Bad
		_, p, tr := exerciseProof(t, p, p.Good, p.Good)
		assertProof(t, p, tr)
		s, a, runs := proofPair(p, tr)
		for _, reason := range []string{"app", "agent", "unmapped", "edited", "wrong row", "missing policy", "option 2", "one run", "model", "weak", "prior", "wrong pin", "replay", "stale review", "no restoration"} {
			auth := a
			pair := append([]evaluation.ComparisonRun(nil), runs...)
			switch reason {
			case "app", "agent", "unmapped":
				auth.MappedHuman = false
			case "edited":
				auth.Edited = true
			case "wrong row":
				auth.Approved.Row = "other"
			case "missing policy":
				auth.Policy = ""
			case "option 2":
				auth.Policy = "2"
			case "one run":
				pair = pair[:1]
			case "model":
				pair[1].Verifier.Model = pair[0].Verifier.Model
			case "weak":
				pair[0].Verifier.Tier = "any"
			case "prior":
				pair[0].AdmittedAt = auth.ApprovedAt
			case "wrong pin":
				pair[0].Subject.Parent = s.Source
			case "replay":
				pair[1] = pair[0]
			case "stale review":
				auth.IndependentReview = false
			case "no restoration":
				pair[1].Steps[2] = pair[1].Steps[1]
			}
			if evaluation.ComparisonProblem(s, tr.Parent, tr.Delivery, auth, pair) == "" {
				t.Fatal(reason)
			}
		}
	}
}

// regression: #9527
func TestFailFirstClosureAgreement(t *testing.T) {
	withBase(t, true)
	root, p, tr := exerciseProof(t, parityProgram(), "aligned", "aligned")
	d := proofDefinition{Program: p, Source: p.Delivery}
	logs, err := newBaseOutputLog(root, filepath.Join(canonicalPath(t.TempDir()), "private"))
	if err != nil {
		t.Fatal(err)
	}
	defer logs.close()
	raw, err := json.Marshal(tr.Seal)
	if err != nil {
		t.Fatal(err)
	}
	if err := logs.record("9", raw); err != nil {
		t.Fatal(err)
	}
	name := logs.rows["9"].name
	for _, sandbox := range []string{sandboxUnshare, sandboxContainerNetns} {
		w := witness{Sandbox: sandbox, ID: "9", Command: "check", State: statePass, Exit: 0, OutHash: "0123456789ab", Date: "2026-12-23", Runner: "human:fixture", Tree: d.Source, Base: d.cell(tr, name)}
		att := containerAttestation{source: d.Source}
		row := verifyRow{ID: w.ID, Command: w.Command, Expect: "exit 0"}
		admitted := func(w witness) bool { return currentProofWitness(w.row(), row, att, sandbox, vfRunner) }
		if admitted(w) {
			t.Fatal("credited an unadmitted witness")
		}
		trusted := w
		trusted.Runner, trusted.HostOnBehalfOf = vfRunner, true
		if !admitted(trusted) {
			t.Fatal("rejected a matching verifier record")
		}
		for _, change := range []func(*witness){
			func(v *witness) { v.Tree = "abc123456789" },
			func(v *witness) { v.Sandbox = "unknown" },
			func(v *witness) { v.ID = "10" },
			func(v *witness) { v.Exit = 1 },
		} {
			altered := trusted
			change(&altered)
			if admitted(altered) {
				t.Fatal("credited a mismatched witness")
			}
		}
		if !heldFailFirstBase("Base", w.Base) || heldFailFirstBase("Base", w.Base+" see note") {
			t.Fatal("held reader lost the proof boundary")
		}
		f, ok := failFirstOf(w.row())
		if !ok || f.State != baseUnproven || f.Comparison != proofHash(tr.Seal) {
			t.Fatalf("%s: %+v", sandbox, f)
		}
		if err := baselineLogsIntact(logs, map[string]failFirst{"9": f}, map[string]bool{"9": true}); err != nil {
			t.Fatal(err)
		}
		if evaluation.FailFirstProblem(evaluation.FailFirst{Required: true, Found: true, State: f.State}) != "unproven" {
			t.Fatal("legacy credit")
		}
		w.Base = strings.Replace(w.Base, "historical=green", "historical=red", 1)
		if a, ok := failFirstOf(w.row()); ok && a.State == baseRed {
			t.Fatal("forged red")
		}
		verify := "| # | Command | Expect |\n|---|---|---|\n| 9 | " + string(rune(96)) + "check" + string(rune(96)) + " | exit 0 |\n"
		raw := ffBriefRaw("yes", verify, witnessTable([]witness{w}))
		dir := t.TempDir()
		streams := ffStreamBrief(t, dir, raw)
		stampFFBoard(t, dir)
		code, _, _ := runBriefInfoCapture("--root", dir, "--check-verified", "ff/01")
		flip, _, _ := captureVerifyclosure(t, []string{"--root", dir, "--brief", "ff/01"})
		if code != 1 || flip != 1 {
			t.Fatalf("unadmitted comparison, brief-info=%d closure=%d", code, flip)
		}
		if problems, _ := failFirstGateChecks(dir, streams); len(problems) == 0 {
			t.Fatal("unadmitted comparison closed")
		}
		v, e := briefSectionsOf(raw)
		art := briefArtifacts{Risk: map[string]string{"sensitive-data": "yes"}, Verify: v, Evidence: e, Path: filepath.Join(dir, "docs/streams/ff/brief-01-ff.md")}
		if _, err := checkSelectedClosure(dir, "ff/01", "verified", "2026-12-23 human:fixture", art); err == nil {
			t.Fatal("selected closure accepted an unadmitted proof")
		}
	}
	if err := os.WriteFile(filepath.Join(logs.dir.Name(), name), []byte("swap"), 0600); err != nil {
		t.Fatal(err)
	}
	if baselineLogsIntact(logs, map[string]failFirst{"9": {Comparison: proofHash(tr.Seal), OutputDigest: logs.rows["9"].digest, LogName: name}}, map[string]bool{"9": true}) == nil {
		t.Fatal("changed output")
	}
}

// regression: #9527. Freeze a real program on a second-parent merge, then
// enroll it on the source. Reproduce the sealed output from committed Git
// objects after replacing the checkout's local program and subject.
func TestProofEnrollment(t *testing.T) {
	root, p, _ := exerciseProof(t, parityProgram(), "aligned", "aligned")
	rel := "docs/streams/desk-containers/brief-26-fixture.md"
	target := filepath.Join(root, rel)
	programPath := filepath.Join(root, "docs/acceptance/desk-containers-26-9.proof.json")
	verify := "| # | Command | Expect |\n|---|---|---|\n| 9 | `check` | exit 0 |\n"
	brief := func(e string) string {
		raw := ffBriefRaw("yes", verify, e)
		raw = strings.Replace(raw, "ff/01", "assay:assay:desk-containers:26", 1)
		raw = strings.Replace(raw, "schema: brief-v1", "schema: brief-v2\nversion: 2\ndecision-issue: 2940\noutcome: none", 1)
		return raw
	}
	v, _ := briefSectionsOf(brief(""))
	rows := briefVerifyRows(v)
	p.CheckDigest = proofCheck(rows[0])
	p.Lane = sandboxContainerNetns
	main := mustGitOut(t, root, "symbolic-ref", "--short", "HEAD")
	runGit(t, root, "checkout", "-qb", "reviewed")
	program, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	mustMkdirAll(t, filepath.Dir(programPath))
	putFile(t, programPath, string(program)+"\n")
	mustGitCommitAll(t, root, "reviewed program")
	runGit(t, root, "checkout", "-q", main)
	runGit(t, root, "merge", "--no-ff", "-qm", "review merge", "reviewed")
	merge := mustGitOut(t, root, "rev-parse", "HEAD")
	ref := proofMarker + "9 " + merge + " 14/12 https://github.com/medici-finance/assay/issues/2940#issuecomment-99"
	raw := brief(ref)
	mustMkdirAll(t, filepath.Dir(target))
	putFile(t, target, raw)
	mustGitCommitAll(t, root, "enrollment")
	source := mustGitOut(t, root, "rev-parse", "HEAD")
	v, e := briefSectionsOf(raw)
	if _, ok, err := parseBriefFileBytes(rel, []byte(raw)); err != nil || !ok {
		t.Fatal(err)
	}
	logs, err := newBaseOutputLog(root, filepath.Join(canonicalPath(t.TempDir()), "logs"))
	if err != nil {
		t.Fatal(err)
	}
	defer logs.close()
	line := "Verification-Attestation: " + adoptRepo + "#102 run=run-one source=" + source + " brief=" + rel + " model=model-one tier=strong"
	prepare := func(image string) (map[string]failFirst, error) {
		return prepareProofs(root, v, e, p.Parent, p.Delivery, line, image, t.TempDir(), rows, map[string]bool{"9": true}, logs, time.Minute)
	}
	if _, err := prepare("sha256:" + proofHash("swapped")); err == nil {
		t.Fatal("runner substitute")
	}
	out, err := prepare(p.Image)
	if err != nil || out["9"].Comparison == "" {
		t.Fatalf("prepare: %+v %v", out, err)
	}
	putFile(t, programPath, "swapped")
	putFile(t, filepath.Join(root, p.Path), "untrusted")
	r, err := proofReference(e, "9")
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadProof(root, source, rel, v, rows[0], r)
	if err != nil {
		t.Fatal(err)
	}
	att, ok := parseContainerAttestation(line)
	if !ok {
		t.Fatal("fixture admission")
	}
	tr, err := d.replay(root, t.TempDir(), att, p.Image, time.Minute)
	if err != nil || d.cell(tr, out["9"].LogName) != out["9"].proofCell() {
		t.Fatalf("cannot replay sealed trace: %v", err)
	}
	att.run = "another"
	if tr.Seal.Binding == d.binding(att) {
		t.Fatal("run replay")
	}
	rows[0].Expect = "exit 2"
	if _, err := loadProof(root, source, rel, v, rows[0], r); err == nil {
		t.Fatal("modified expectation")
	}
	if _, err := proofReference(e+"\n"+ref, "9"); err == nil {
		t.Fatal("duplicate")
	}
}
