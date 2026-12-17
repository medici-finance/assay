package main

// End-to-end adoption (statusgen/51 Verify rows 1 and 6). A scripted
// repository holds the coordinator's delivery, the pinned audit, the reviewed
// record merge and the reviewed control merge, then a verifier-committed
// admitted run. A fake forge serves the two reviews and three approvals, and
// the fake deskread serves the verifier record. The coordinates are rebound to
// the scripted commits through adoptBindCoords. Nothing reaches a network.
// The cases run as subtests of the tests the Verify rows name: history success
// and the forged histories under TestAdoptHistory (row 1), the complete and
// forged-row-10 runs through every reader under TestAdoptReaders (row 6).

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskcore/attestation"
)

// adoptBindCoords rebinds the delivered coordinates for one test.
func adoptBindCoords(t *testing.T, delivery, parent, blob, pin string) {
	t.Helper()
	old := [6]string{adoptDelivery, adoptParent, adoptBlob, adoptPin, adoptAudit, adoptControl}
	adoptDelivery, adoptParent, adoptBlob, adoptPin = delivery, parent, blob, pin
	adoptAudit = adoptAuditFor(delivery, parent)
	adoptControl = adoptControlFor(adoptAudit)
	t.Cleanup(func() {
		adoptDelivery, adoptParent, adoptBlob, adoptPin, adoptAudit, adoptControl = old[0], old[1], old[2], old[3], old[4], old[5]
	})
}

// The seam must stay a test seam: no production statement assigns the
// coordinates, so only their declarations bind them outside tests.
func TestAdoptCoordsFixed(t *testing.T) {
	bound := map[string]bool{"adoptDelivery": true, "adoptParent": true, "adoptBlob": true, "adoptPin": true, "adoptAudit": true, "adoptControl": true}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var lhs []ast.Expr
			switch s := n.(type) {
			case *ast.AssignStmt:
				lhs = s.Lhs
			case *ast.IncDecStmt:
				lhs = []ast.Expr{s.X}
			case *ast.UnaryExpr:
				if s.Op == token.AND {
					lhs = []ast.Expr{s.X}
				}
			}
			for _, e := range lhs {
				if id, ok := e.(*ast.Ident); ok && bound[id.Name] {
					t.Errorf("%s assigns or aliases %s", name, id.Name)
				}
			}
			return true
		})
	}
	want := [4]string{
		"8d7308e4f8db3c042f29898113694f7a79264511",
		"2f2fa9f4bfc475463212e2d8ca2e754432b508c6",
		"a9fc906c787d12b9f5d8f3c4d0819481a8300702",
		"9799b72920467e655bffa481b4b09cead435e604",
	}
	if got := [4]string{adoptDelivery, adoptParent, adoptBlob, adoptPin}; got != want {
		t.Fatalf("production coordinates changed: %v", got)
	}
	if adoptAudit != adoptAuditFor(adoptDelivery, adoptParent) || adoptControl != adoptControlFor(adoptAudit) || !strings.Contains(adoptControl, "--delivery "+want[0]+" --base "+want[1]) {
		t.Fatal("production row 10 commands changed")
	}
}

// regression: #9116
func TestAdoptRelativeRoot(t *testing.T) {
	_, d := adoptFixture(t)
	root := t.TempDir()
	t.Chdir(root)
	ordinary := fmt.Sprintf("Verification-Table: delivery=%s base=%s original=%s\n", strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40))
	// --root . joins exactly adoptPath; the other spellings are its twins.
	for _, p := range []string{adoptPath, "./" + adoptPath, "docs/streams/../streams/forge-neutral/" + filepath.Base(adoptPath), filepath.Join(root, adoptPath)} {
		if _, why := protectedAcceptance(d.final, "**VERIFY: PASS**\n", p); !strings.Contains(why, "coordinator requires its reviewed adoption") {
			t.Fatalf("%s: unmarked PASS: %q", p, why)
		}
		if _, why := closureWitnesses(d.final, ordinary, p); !strings.Contains(why, "cannot substitute ordinary provenance for coordinator adoption") {
			t.Fatalf("%s: ordinary marker: %q", p, why)
		}
	}
	for _, p := range []string{"forge-neutral/" + filepath.Base(adoptPath), "other/" + adoptPath + ".bak"} {
		if adoptIsCoordinator(p) {
			t.Fatalf("%s matched the coordinator", p)
		}
	}
	// One lint reader over loadStreams(".") sees the same relative path CI does.
	dir := filepath.Dir(adoptPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	putFile(t, adoptPath, adoptBriefText(d.final, ordinary))
	putFile(t, filepath.Join(dir, "README.md"), strings.Replace(adoptReadme, "implemented", "verified", 1))
	streams, _, err := loadStreams(".")
	if err != nil || len(streams) != 1 {
		t.Fatalf("streams: %d %v", len(streams), err)
	}
	if probs := protectedClosureProblems(streams); len(probs) != 1 || !strings.Contains(probs[0], "cannot substitute ordinary provenance") {
		t.Fatalf("lint with --root .: %v", probs)
	}
}

const adoptReadme = "---\nstream: forge-neutral\nstatus: active\npriority: P1\ntrack: platform\n---\n\n# Coordinator\n\n## Briefs\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 51 | [Coordinator](./brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md) | 1 | M | implemented | — | — |\n"

func adoptBriefText(verify, evidence string) string {
	return "---\nbrief: assay:assay:forge-neutral:51\ntitle: Test\nwhy: Fixture\nwave: 1\ndepends: []\nunblocks: []\neffort: M\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}\nissues: []\nauthored: 2026-01-01 by fixture\nsources: [fixture]\ngate-why: Fixture\ngate: human\nversion: 13\nschema: brief-v2\n---\n\n## Verify\n\n" + verify + "\n## Evidence\n\n" + evidence
}

// adoptVariant forges one step of the scripted history or run.
type adoptVariant struct {
	recordFirst, editEvidence, driftRecord bool
	forge                                  func([]witness)
}

type adoptE2E struct {
	root, path, source string
	a                  adoptRecord
	d                  adoptDefinition
	full, run          string
}

const adoptVerifierBot = "assay-verifier-app[bot]"

// adoptScripted builds the complete history, or a forged variant of it.
func adoptScripted(t *testing.T, v adoptVariant) adoptE2E {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) { vfGit(t, root, vfMailHuman, args...) }
	put := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		putFile(t, p, body)
	}
	get := func(rel string) string { return getFile(t, filepath.Join(root, filepath.FromSlash(rel))) }
	merge := func(branch string) (string, string) {
		vfCommit(t, root, vfMailHuman)
		head := vfRev(t, root, "HEAD")
		git("checkout", "-q", "main")
		git("merge", "--no-ff", "-qm", "merge "+branch, branch)
		return vfRev(t, root, "HEAD"), head
	}
	git("init", "-q")
	git("remote", "add", "origin", "https://github.com/"+adoptRepo+".git")
	put("README.md", "fixture\n")
	vfCommit(t, root, vfMailHuman)
	parent := vfRev(t, root, "HEAD")

	var table strings.Builder
	table.WriteString("| # | Class | Command | Expect |\n|---|---|---|---|\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&table, "| %d | check:ci | `echo %d` | exit 0 |\n", i, i)
	}
	git("checkout", "-qb", "deliver")
	put(adoptPath, adoptBriefText(table.String(), "Delivered without acceptance credit.\n"))
	put(filepath.ToSlash(filepath.Join(filepath.Dir(adoptPath), "README.md")), adoptReadme)
	delivery, _ := merge("deliver")
	adoptBindCoords(t, delivery, parent, vfRev(t, root, "HEAD:"+adoptPath), "")

	resetReadMemo()
	original, err := coordinatorHistory(root)
	if err != nil {
		t.Fatalf("scripted delivery: %v", err)
	}
	e := adoptE2E{root: root, path: filepath.Join(root, filepath.FromSlash(adoptPath)), d: adoptDefinition{original: original}}
	if e.d.pinned, err = amendAdoptCommand(original, adoptAudit); err != nil {
		t.Fatal(err)
	}
	if e.d.final, err = amendAdoptCommand(e.d.pinned, adoptControl); err != nil {
		t.Fatal(err)
	}
	e.a = adoptRecord{review: "12/34", controlReview: "21/43", image: "sha256:" + strings.Repeat("c", 64)}
	for i := range e.a.approvals {
		e.a.approvals[i] = rlURL(adoptRepo, rlIssue, rlComment+i)
	}
	pin := func() {
		put(adoptPath, strings.Replace(get(adoptPath), original, e.d.pinned, 1))
		vfCommit(t, root, vfMailHuman)
		adoptBindCoords(t, adoptDelivery, adoptParent, adoptBlob, vfRev(t, root, "HEAD"))
	}
	var recordHead, controlHead string
	record := func() {
		git("checkout", "-qb", "record")
		put(adoptRecordPath, e.d.recordText(e.a.image))
		e.a.record, recordHead = merge("record")
	}
	if v.recordFirst {
		record()
		pin()
	} else {
		pin()
		record()
	}
	if v.editEvidence {
		put(adoptPath, strings.Replace(get(adoptPath), "Delivered without", "Delivered, edited, without", 1))
		vfCommit(t, root, vfMailHuman)
	}
	git("checkout", "-qb", "control")
	put(adoptPath, strings.Replace(get(adoptPath), e.d.pinned, e.d.final, 1))
	put("forgeread/refresh/coordinator.go", "package refresh\n\ntype Coordinator struct {\n}\n")
	put("forgeread/refresh/gate.go", "package refresh\n\ntype Gate interface {\n}\n")
	e.a.control, controlHead = merge("control")
	if v.driftRecord {
		put(adoptRecordPath, e.d.recordText(e.a.image)+"drift\n")
		vfCommit(t, root, vfMailHuman)
	}
	e.source = vfRev(t, root, "HEAD")

	span := adoptSpanFor(t, e.a, e.d, e.source, adoptVerifierBot, "claude-opus-4", v.forge)
	e.run = e.a.line() + "\n\n" + span + "\n**VERIFY: PASS**\n"
	put(adoptPath, get(adoptPath)+"\n"+e.run) // Evidence is the last section
	vfCommit(t, root, vfMailVerifier)
	_, e.full = briefSectionsOf(get(adoptPath))

	adoptForgeFake(t, e, recordHead, controlHead)
	adoptRecordFake(t, e)
	resetReadMemo()
	return e
}

// adoptE2EDoer answers the reviews by exact path and the rulings by fragment.
type adoptE2EDoer struct {
	exact adoptResponses
	frag  *fakeDoer
}

func (d adoptE2EDoer) Do(req *http.Request) (*http.Response, error) {
	if _, ok := d.exact[req.URL.Path]; ok {
		return d.exact.Do(req)
	}
	return d.frag.Do(req)
}

func adoptForgeFake(t *testing.T, e adoptE2E, recordHead, controlHead string) {
	t.Helper()
	exact := adoptResponses{}
	for _, pr := range []struct{ ref, merge, head, at string }{{e.a.review, e.a.record, recordHead, "01"}, {e.a.controlReview, e.a.control, controlHead, "05"}} {
		n, id, _ := strings.Cut(pr.ref, "/")
		base := "/repos/" + adoptRepo + "/pulls/" + n
		exact[base] = fmt.Sprintf(`{"merged":true,"merge_commit_sha":%q,"merged_at":"2026-01-%sT12:00:00Z","head":{"sha":%q},"user":{"login":"assay-worker-app[bot]"}}`, pr.merge, pr.at, pr.head)
		exact[base+"/reviews/"+id] = fmt.Sprintf(`{"id":%s,"state":"APPROVED","commit_id":%q,"submitted_at":"2026-01-%sT00:00:00Z","user":{"login":"assay-reviewer-app[bot]"}}`, id, pr.head, pr.at)
	}
	rulings := adoptForge(e.a, e.d)
	for k, r := range rulings {
		// The approvals come from a human the fixture roster maps.
		r.body = strings.Replace(r.body, `"login":"`+rlHuman+`"`, `"login":"ada"`, 1)
		rulings[k] = r
	}
	client := &ghClient{doer: adoptE2EDoer{exact: exact, frag: &fakeDoer{responses: rulings}}, base: githubAPIBase, token: "x"}
	oldClient, oldForge := transitionClient, transitionForge
	transitionClient, transitionForge = func() *ghClient { return client }, true
	t.Cleanup(func() { transitionClient, transitionForge = oldClient, oldForge })
}

// adoptRecordFake serves the dispatcher's record for the run on issue 123,
// rendered from the admitted base fixture with this run's binding.
func adoptRecordFake(t *testing.T, e adoptE2E) {
	t.Helper()
	creditFakeDeskread(t)
	f := loadCreditRecordFixtures(t)["41-admitted"]
	var issue map[string]any
	if err := json.Unmarshal(f.Issue, &issue); err != nil {
		t.Fatal(err)
	}
	b, err := attestation.ParseBody(issue["body"].(string))
	if err != nil {
		t.Fatal(err)
	}
	_, line, _ := spanOwnLines(strings.Split(e.run, "\n"))
	att, ok := parseContainerAttestation(line)
	if !ok {
		t.Fatalf("run attestation: %q", line)
	}
	b.Run, b.Repo, b.Source, b.Brief = att.run, adoptRepo, att.source, adoptPath
	issue["body"], issue["title"] = attestation.Body(b), attestation.Title+att.run
	issue["url"] = "https://github.com/" + adoptRepo + "/issues/123"
	dir := os.Getenv("CREDIT_FAKE_DIR")
	for kind, payload := range map[string][2]any{"issue": {"issue", issue}, "trust": {"trust", f.Trust}, "label-events": {"labelEvents", f.LabelEvents}} {
		item := map[string]any{"repo": adoptRepo, "number": 123, payload[0].(string): payload[1]}
		env, err := json.Marshal(map[string]any{"schema": deskreadSchema, "kind": kind, "items": []any{item}, "partial": []any{}})
		if err != nil {
			t.Fatal(err)
		}
		putFile(t, filepath.Join(dir, kind+"-123.json"), string(env))
	}
}

// adoptReaders is each named reader's decision on the committed Evidence.
func adoptReaders(t *testing.T, e adoptE2E) map[string]string {
	t.Helper()
	const key = "forge-neutral/51"
	out := map[string]string{}
	errText := func(err error) string {
		if err == nil {
			return ""
		}
		return err.Error()
	}
	resetReadMemo()
	p, why := protectedAcceptance(e.d.final, e.full, e.path)
	if why == "" && p.Prospective != e.a.record {
		why = "planner lost the prospective record"
	}
	out["planner"] = why
	findings, why := closureWitnesses(e.d.final, e.full, e.path)
	if why == "" && len(findings) != 12 {
		why = fmt.Sprintf("closure found %d rows", len(findings))
	}
	for _, f := range findings {
		if why == "" && !closureSatisfied(f) {
			why = "closure row " + f.ID + ": " + f.State
		}
	}
	out["closure"] = why
	resetReadMemo()
	bf := &BriefFile{Verify: e.d.final, Evidence: e.full}
	out["coverage"] = observeBrief(e.root, e.path, key, bf).AcceptanceProblem
	resetReadMemo()
	_, err := flipEvidenceDecision(key, e.d.final, e.full, e.path, e.source, adoptVerifierBot)
	out["flip"] = errText(err)
	resetReadMemo()
	stream := &Stream{Root: e.root, Dir: filepath.Dir(e.path), Name: "forge-neutral", Briefs: []Brief{{Num: "51", Status: "verified"}}}
	out["lint"] = strings.Join(protectedClosureProblems([]*Stream{stream}), "; ")
	return out
}

// testAdoptReadersComplete: a complete scripted adoption is credited by every
// named reader, and through the relative path CI uses.
func testAdoptReadersComplete(t *testing.T) {
	e := adoptScripted(t, adoptVariant{})
	for reader, why := range adoptReaders(t, e) {
		if why != "" {
			t.Errorf("%s withheld the complete adoption: %s", reader, why)
		}
	}
	t.Chdir(e.root)
	resetReadMemo()
	if _, why := protectedAcceptance(e.d.final, e.full, adoptPath); why != "" {
		t.Errorf("relative path withheld the complete adoption: %s", why)
	}
}

// testAdoptReadersForged: the same history with row 10's substantive failure
// forged is refused by every named reader.
func testAdoptReadersForged(t *testing.T) {
	e := adoptScripted(t, adoptVariant{forge: func(ws []witness) {
		ws[9].Base = strings.Replace(ws[9].Base, "rc=42", "rc=2", 1)
	}})
	for reader, why := range adoptReaders(t, e) {
		if !strings.Contains(why, "row 10 has no bound substantive failure") {
			t.Errorf("%s on forged row 10: %q", reader, why)
		}
	}
}

// testAdoptHistoryComplete: the scripted delivery, pin, record and control
// replay to the exact original, pinned and final definitions.
func testAdoptHistoryComplete(t *testing.T) {
	e := adoptScripted(t, adoptVariant{})
	original, err := coordinatorHistory(e.root)
	if err != nil || original != e.d.original {
		t.Fatalf("coordinatorHistory at head: %v", err)
	}
	d, err := adoptHistory(e.root, e.d.final, e.full, e.a)
	if err != nil {
		t.Fatalf("adoptHistory: %v", err)
	}
	if d.original != e.d.original || d.pinned != e.d.pinned || d.final != e.d.final {
		t.Fatal("adoptHistory misclassified the definitions")
	}
}

// testAdoptHistoryForged: each out-of-order or edited history is refused by
// adoptHistory itself and by every named reader.
func testAdoptHistoryForged(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    adoptVariant
		want string
	}{
		{"record before pin", adoptVariant{recordFirst: true}, "record precedes pinned audit"},
		{"drifting record", adoptVariant{driftRecord: true}, "adoption record drift at"},
		{"edited prior evidence", adoptVariant{editEvidence: true}, "historical Evidence changed at"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := adoptScripted(t, tc.v)
			if _, err := adoptHistory(e.root, e.d.final, e.full, e.a); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("adoptHistory: %v", err)
			}
			for reader, why := range adoptReaders(t, e) {
				if !strings.Contains(why, tc.want) {
					t.Errorf("%s: %q", reader, why)
				}
			}
		})
	}
}
