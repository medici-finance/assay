package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskcore/attestation"
)

func controlAdmissionFixture(t *testing.T, a containerAttestation) {
	t.Helper()
	f := loadCreditRecordFixtures(t)["41-admitted"]
	var issue map[string]any
	if err := json.Unmarshal(f.Issue, &issue); err != nil {
		t.Fatal(err)
	}
	b, err := attestation.ParseBody(issue["body"].(string))
	if err != nil {
		t.Fatal(err)
	}
	b.Run, b.Repo, b.Source, b.Brief, b.Model, b.Tier = a.run, a.repo, a.source, a.brief, a.model, a.tier
	issue["body"], issue["title"] = attestation.Body(b), attestation.Title+b.Run
	issue["url"] = "https://github.com/" + adoptRepo + "/issues/" + a.issue
	issue["number"] = json.Number(a.issue)
	for kind, payload := range map[string][2]any{"issue": {"issue", issue}, "trust": {"trust", f.Trust}, "label-events": {"labelEvents", f.LabelEvents}} {
		item := map[string]any{"repo": adoptRepo, "number": json.Number(a.issue), payload[0].(string): payload[1]}
		raw, err := json.Marshal(map[string]any{"schema": deskreadSchema, "kind": kind, "items": []any{item}, "partial": []any{}})
		if err != nil {
			t.Fatal(err)
		}
		stamps := strings.NewReplacer("dispatched-model:claude-opus-4", "dispatched-model:"+a.model,
			"dispatched-tier:strong", "dispatched-tier:"+a.tier)
		putFile(t, filepath.Join(os.Getenv("CREDIT_FAKE_DIR"), kind+"-"+a.issue+".json"), stamps.Replace(string(raw)))
	}
}

func controlsSpan(t *testing.T, c controlAuthority, n int) string {
	t.Helper()
	a, p := sampleControls(t, c, n)
	controlAdmissionFixture(t, a)
	var ws []witness
	for i, row := range briefVerifyRows(c.definition.final) {
		ws = append(ws, witness{ID: row.ID, Command: row.Command, State: statePass, Exit: 0, Date: "2026-01-10", Tree: a.source, Runner: adoptVerifierBot, HostOnBehalfOf: true, OutHash: hashOutput(p.Logs[len(p.Logs)-12+i].Stdout), Sandbox: sandboxContainerNetns, Base: controlsCell(i+1, p.Binding, a.source)})
	}
	packed, err := p.packed()
	if err != nil {
		t.Fatal(err)
	}
	tree := "sha256:" + strings.Repeat("f", 64)
	line := fmt.Sprintf("Verification-Attestation: %s#%s run=%s source=%s brief=%s model=%s tier=%s", a.repo, a.issue, a.run, a.source, a.brief, a.model, a.tier)
	block := c.record.line() + "\n\n" + witnessTable(ws) + "\n" + packed + "\n" + containerWitnessLines(c.record.image, tree, "", p.Cache, line)
	parsed, err := findContainerBlock(block)
	if err != nil {
		t.Fatal(err)
	}
	_, header := witnessSpanDigest(parsed.lines, len(parsed.lines))
	if header < 0 {
		t.Fatal("no span")
	}
	if _, err := c.inspect(parsed.lines[header:], adoptDate(10), adoptVerifierBot); err != nil {
		t.Fatal(err)
	}
	if _, err := c.inspect(parsed.lines[header:], adoptDate(8), adoptVerifierBot); err == nil {
		t.Fatal("stale admission")
	}
	digest, err := bracketDigest(block)
	if err != nil {
		t.Fatal(err)
	}
	return block + "Admission-Bracket: run=" + a.run + " source=" + a.source + " tree=" + tree + " witness=" + digest + " opened=2026-01-10T00:00:00Z closed=2026-01-10T00:02:00Z before=receipt after=check-verifier\n\n**VERIFY: PASS**\n"
}

func TestAdoptControlsReaders(t *testing.T) {
	e, pins := scriptedControls(t, true)
	old := controlsPrefix
	controlsPrefix = pins
	t.Cleanup(func() { controlsPrefix = old })
	a, _ := controlsFixture(t)
	a.record = e.a.record
	a.control = e.a.control
	a.image = e.a.image
	git := func(args ...string) { vfGit(t, e.root, vfMailHuman, args...) }
	merge := func(branch, path, body string) string {
		git("checkout", "-qb", branch)
		file := filepath.Join(e.root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		putFile(t, file, body)
		vfCommit(t, e.root, vfMailHuman)
		git("checkout", "-q", "main")
		git("merge", "--no-ff", "-qm", branch, branch)
		resetReadMemo()
		return vfRev(t, e.root, "HEAD")
	}
	a.contract = merge("contract", controlsContract, "reviewed version 2\n")
	delivery, err := controlDelivery(e.root)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(delivery.manifest)
	if err != nil {
		t.Fatal(err)
	}
	a.manifest = "sha256:" + verifyTableSHA256(string(raw))
	a.head = merge("manifest", controlsPath, string(raw))
	a.mapping, err = controlMapping(e.root, a.head)
	if err != nil {
		t.Fatal(err)
	}
	e.source = a.head
	e.a = a.adoptRecord
	blob := vfRev(t, e.root, a.contract+":"+controlsContract)
	fake := controlsForge(a, e.d, blob)
	for key, r := range fake {
		r.body = strings.Replace(r.body, `"login":"`+rlHuman+`"`, `"login":"ada"`, 1)
		fake[key] = r
	}
	exact := adoptResponses{}
	for _, v := range [][3]string{{a.review, a.record, "01"}, {a.controlReview, a.control, "05"}, {a.contractReview, a.contract, "04"}, {a.manifestReview, a.head, "07"}} {
		ref, id, _ := strings.Cut(v[0], "/")
		head := vfRev(t, e.root, v[1]+"^2")
		base := "/repos/" + adoptRepo + "/pulls/" + ref
		exact[base] = fmt.Sprintf(`{"merged":true,"merge_commit_sha":%q,"merged_at":"2026-01-%sT12:00:00Z","head":{"sha":%q},"user":{"login":"assay-worker-app[bot]"}}`, v[1], v[2], head)
		exact[base+"/reviews/"+id] = fmt.Sprintf(`{"id":%s,"state":"APPROVED","commit_id":%q,"submitted_at":"2026-01-%sT00:00:00Z","user":{"login":"assay-reviewer-app[bot]"}}`, id, head, v[2])
	}
	oldClient, oldForge := transitionClient, transitionForge
	transitionClient = func() *ghClient {
		return &ghClient{doer: adoptE2EDoer{exact: exact, frag: &fakeDoer{responses: fake}}, base: githubAPIBase, token: "x"}
	}
	transitionForge = true
	t.Cleanup(func() { transitionClient, transitionForge = oldClient, oldForge })
	creditFakeDeskread(t)
	c, err := controlsAuthority(e.path, e.d.final, e.full, a.line())
	if err != nil {
		t.Fatal(err)
	}
	if _, why := protectedAcceptanceFor(e.d.final, e.full, a.line(), e.path); why != "" {
		t.Fatal(why)
	}
	for _, v := range []struct {
		ref string
		idx int
	}{{a.review, 0}, {a.controlReview, 1}, {a.contractReview, 2}, {a.manifestReview, 3}} {
		pr, id, _ := strings.Cut(v.ref, "/")
		key := "/repos/" + adoptRepo + "/pulls/" + pr + "/reviews/" + id
		before := exact[key]
		exact[key] = strings.ReplaceAll(before, "APPROVED", "DISMISSED")
		if _, err := controlsAuthority(e.path, e.d.final, e.full, a.line()); err == nil {
			t.Fatalf("withdrawn review %d", v.idx)
		}
		exact[key] = before
	}
	first, second := controlsSpan(t, c, 0), controlsSpan(t, c, 1)
	putFile(t, e.path, getFile(t, e.path)+"\n"+first+"\n"+second)
	vfCommit(t, e.root, vfMailVerifier)
	_, e.full = briefSectionsOf(getFile(t, e.path))
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	resetReadMemo()
	plan, why := protectedAcceptance(e.d.final, e.full, e.path)
	if why != "" {
		t.Fatal(why)
	}
	art := briefArtifacts{Risk: map[string]string{"customer": "yes"}, Verify: e.d.final, Evidence: e.full, Path: e.path}
	const key = "forge-neutral/51"
	checkGate := func(p protectedPlan, input briefArtifacts, allowed bool) {
		t.Helper()
		blocked, _ := failFirstClosureChecks(e.root, key, "verified", input, p)
		if (len(blocked) == 0) != allowed {
			t.Fatalf("final closure allowed=%v, problems=%v", allowed, blocked)
		}
	}
	checkGate(plan, art, true)
	// A dispatcher record changed to strong still disagrees with the
	// sealed any-tier admission. Recheck the binding on every read.
	secondAdmission, _ := sampleControls(t, c, 1)
	mismatch := secondAdmission
	mismatch.tier = "strong"
	controlAdmissionFixture(t, mismatch)
	resetReadMemo()
	checkGate(plan, art, false)
	controlAdmissionFixture(t, secondAdmission)
	resetReadMemo()
	if _, err := checkSelectedClosure(e.root, key, "verified", "2026-01-10 "+adoptVerifierBot, art); err != nil {
		t.Fatal(err)
	}
	rows := parseEvidenceRows(plan.Evidence)
	for _, row := range briefVerifyRows(plan.Verify) {
		ff, found, stale := latestFailFirst(rows[row.ID], row.Command)
		want := baseUnproven
		if row.ID == "10" {
			want = baseRed
		}
		if !found || stale || ff.State != want {
			t.Fatal("historical state changed", row.ID)
		}
	}
	forged := plan
	forged.Controls = adoptParent
	checkGate(forged, art, false)
	forged = plan
	forged.Evidence = strings.Replace(plan.Evidence, "rc=42", "rc=2", 1)
	checkGate(forged, art, false)
	forged = plan
	forged.Verify = ""
	checkGate(forged, art, false)
	// Even a complete proof cannot replace row 10's default-branch ancestry.
	git("update-ref", "refs/remotes/origin/main", adoptParent)
	resetReadMemo()
	if blocked, _ := failFirstClosureChecks(e.root, key, "verified", art, plan); len(blocked) != 1 || !strings.Contains(blocked[0], "row #10:") {
		t.Fatalf("missing row 10 ancestry did not hold: %v", blocked)
	}
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	resetReadMemo()
	for name, why := range adoptReaders(t, e) {
		if why != "" {
			t.Errorf("%s: %s", name, why)
		}
	}
	// A forged read with unchanged committed history still reaches the
	// final credit boundary. The prefix and all four approvals remain valid.
	uncommitted := e.full + "\n" + strings.Replace(second, "rc=42", "rc=2", 1)
	if _, why := protectedAcceptance(e.d.final, uncommitted, e.path); !strings.Contains(why, "committed Evidence") {
		t.Fatalf("detached reader evidence: %q", why)
	}
	// Re-read the live authority even if a previous call qualified both runs.
	fourth := fmt.Sprintf("/comments/%d", rlComment+3)
	before := fake[fourth]
	delete(fake, fourth)
	checkGate(plan, art, false)
	for name, why := range adoptReaders(t, e) {
		if why == "" {
			t.Errorf("%s reused stale approval", name)
		}
	}
	fake[fourth] = before
	putFile(t, e.path, strings.Replace(getFile(t, e.path), "rc=42", "rc=2", 1))
	vfCommit(t, e.root, vfMailVerifier)
	_, e.full = briefSectionsOf(getFile(t, e.path))
	resetReadMemo()
	art.Evidence = e.full
	checkGate(plan, art, false)
	for name, why := range adoptReaders(t, e) {
		if why == "" {
			t.Errorf("%s accepted forged parent", name)
		}
	}
}
