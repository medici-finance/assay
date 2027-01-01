package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	batchNow    = "verify-desk/batch-20260907T0200Z" // the window of the test clock, 02:07
	batchSource = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

// batchFake is the forge of a batch landing: what fakeForge serves, and the change it opened.
type batchFake struct {
	*fakeForge
	refs    map[string]bool
	refRead func() // runs at each RefExists
	pr      *deskkit.PullRequest
	message string // of the change's head commit
	headBy  string // who made it, when that is not the verifier
	held    map[int][]string
	edits   []deskkit.EditChangeInput
	order   []string
}

func (f *batchFake) RefExists(_ deskkit.ForgeRepo, ref string) (bool, error) {
	if f.refRead != nil {
		f.refRead()
	}
	return f.refs[ref], nil
}

func (f *batchFake) ListChangedFiles(_ deskkit.ForgeRepo, number int) (out []deskkit.ChangedFile, err error) {
	for _, name := range f.held[number] {
		out = append(out, deskkit.ChangedFile{Filename: name, Status: "added"})
	}
	return out, nil
}

func (f *batchFake) OpenChangeForBranch(deskkit.ForgeRepo, string) (*deskkit.PullRequest, error) {
	return f.pr, nil
}

func (f *batchFake) GetPullRequest(deskkit.ForgeRepo, int) (*deskkit.PullRequest, error) {
	return f.pr, nil
}

func (f *batchFake) EditChange(_ deskkit.ForgeRepo, _ int, in deskkit.EditChangeInput) error {
	f.edits, f.order = append(f.edits, in), append(f.order, "edit")
	return nil
}

func (f *batchFake) WriteFile(r deskkit.ForgeRepo, in deskkit.WriteFileInput) (*deskkit.WriteFileResult, error) {
	f.order = append(f.order, "write")
	return f.fakeForge.WriteFile(r, in)
}

func (f *batchFake) GetCommit(r deskkit.ForgeRepo, sha string) (*deskkit.RepoCommit, error) {
	c, err := f.fakeForge.GetCommit(r, sha)
	if c != nil {
		c.Message = f.message
		if f.pr != nil && sha == f.pr.HeadSHA && f.headBy != "" {
			c.AuthorLogin = f.headBy
		}
	}
	return c, err
}

// round is a verify desk's round: homes, records and what each entry's lint and gate say.
type round struct {
	t       *testing.T
	f       *batchFake
	out     *bytes.Buffer // stdout
	err     *bytes.Buffer
	entries []batchEntry
	targets []string
	lint    func(target string, with []string) []string
}

func newRound(t *testing.T, briefs ...string) *round {
	t.Helper()
	fake, errBuf := setupFake(t)
	r := &round{t: t, f: &batchFake{fakeForge: fake, refs: map[string]bool{}, held: map[int][]string{}}, out: &bytes.Buffer{}, err: errBuf}
	forgeForFn = func(owner, name string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		return deskkit.OutboundChecked(r.f, "verifier"), deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	stdout = r.out
	oldNow, oldVerdict := nowFn, evidenceVerdictCheckFn
	t.Cleanup(func() { nowFn, evidenceVerdictCheckFn = oldNow, oldVerdict })
	nowFn = func() time.Time { return time.Date(2026, 9, 7, 2, 7, 0, 0, time.UTC) }
	evidenceVerdictCheckFn = func(string, string, []byte, []byte, bool, string, childOptions) (closureVerdict, string, error) {
		return closureAccepted, "", nil
	}
	homes := map[string]string{} // home -> brief path
	verifierEvidenceAdmissionFn = func(root, _, _ string, _ deskkit.Forge) (deskkit.VerifierReceipt, error) {
		if homes[root] == "" {
			return deskkit.VerifierReceipt{}, deskkit.Refused("refused: no pre-work verifier attestation")
		}
		return deskkit.VerifierReceipt{Issue: 7, Binding: deskkit.VerifierBinding{Repo: "example-org/tracker", Run: "run-" + homes[root][34:36], Source: batchSource, Brief: homes[root]}}, nil
	}
	lintDiffFn = func(_, target string, _ []byte, o childOptions) ([]string, error) {
		var with []string
		for _, e := range o.with {
			with = append(with, e.Path)
		}
		if r.lint == nil {
			return nil, nil
		}
		return r.lint(target, with), nil
	}
	for _, num := range briefs {
		home := t.TempDir()
		homes[home] = "docs/streams/example-stream/brief-" + num + "-stub.md"
		r.write(filepath.Join(home, homes[home]), typedBrief)
		r.write(filepath.Join(home, "docs/streams/example-stream/records", num, "import.jsonl"), "")
		r.add(home, num, nil)
	}
	return r
}

func (r *round) write(p, text string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// add writes the record of a run of brief num made in home, changed as change says.
func (r *round) add(home, num string, change func(*fact.Event)) {
	r.t.Helper()
	principal, err := runPerson("example-org/tracker")
	if err != nil {
		r.t.Fatal(err)
	}
	check := fact.Check{ID: "1", Class: "ci", Run: "true", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	e := fact.Event{V: 1, Kind: fact.KRun, Brief: fact.ID("example-stream/" + num), At: time.Date(2026, 9, 7, 2, 0, 0, 0, time.UTC), Commit: batchSource, Basis: fact.Recorded,
		By:  fact.Actor{Login: deskkit.RoleAppLoginOrEmpty("verifier"), For: principal},
		Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: check.Hash(), Result: fact.Pass}}}}
	if change != nil {
		change(&e)
	}
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		r.t.Fatal(err)
	}
	file := filepath.Join(r.t.TempDir(), num+".json")
	r.write(file, string(raw)+"\n")
	r.entries = append(r.entries, batchEntry{RunRecord: file, Root: home})
	r.targets = append(r.targets, "docs/streams/example-stream/records/"+num+"/"+e.FileName())
}

func (r *round) land(want int, flags ...string) {
	r.t.Helper()
	raw, err := json.Marshal(r.entries)
	if err != nil {
		r.t.Fatal(err)
	}
	manifest := filepath.Join(r.t.TempDir(), "round.json")
	r.write(manifest, string(raw))
	r.run(want, append([]string{"--manifest", manifest}, flags...)...)
}

func (r *round) run(want int, flags ...string) {
	r.t.Helper()
	r.out.Reset()
	r.err.Reset()
	if got := run(append([]string{"batch", "example-org/tracker"}, flags...)); got != want {
		r.t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", got, want, r.out, r.err)
	}
}

// landed asserts one commit with exactly these files on the batch branch, and one draft change.
func (r *round) landed(targets ...string) deskkit.WriteFileInput {
	r.t.Helper()
	if len(r.f.writes) != 1 || len(r.f.changes) != 1 {
		r.t.Fatalf("%d commits and %d changes, want one of each\n%s", len(r.f.writes), len(r.f.changes), r.out)
	}
	w := r.f.writes[0]
	got := []string{w.File}
	for _, c := range w.Companions {
		got = append(got, c.File)
	}
	if !slices.Equal(got, targets) || w.Branch != batchNow || w.StartBranch != "main" || !w.ExpectAbsent {
		r.t.Fatalf("landed %v on %s from %s, want %v", got, w.Branch, w.StartBranch, targets)
	}
	return w
}

func (r *round) nothing() {
	r.t.Helper()
	if len(r.f.writes)+len(r.f.changes)+len(r.f.edits) != 0 {
		r.t.Fatalf("wrote %d commits, %d changes and %d edits, want nothing", len(r.f.writes), len(r.f.changes), len(r.f.edits))
	}
}

func (r *round) says(text ...string) {
	r.t.Helper()
	for _, s := range text {
		if !strings.Contains(r.out.String()+r.err.String(), s) {
			r.t.Errorf("the result does not say %q:\n%s%s", s, r.out, r.err)
		}
	}
}

func auditText(t *testing.T) string {
	t.Helper()
	dir, err := deskDir()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestBatchIsolatesRefusedEntry(t *testing.T) {
	r := newRound(t, "14", "15", "16")
	r.lint = func(target string, _ []string) []string {
		if target == r.targets[1] {
			return []string{"PROBLEM: planted"}
		}
		return nil
	}
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0], r.targets[2])
	r.says("refused "+r.targets[1], "PROBLEM: planted", "landed "+r.targets[0], "landed "+r.targets[2])
	if log := auditText(t); !strings.Contains(log, "left out: refused "+r.targets[1]) {
		t.Errorf("the audit line does not name the refused entry: %s", log)
	}

	r = newRound(t, "14", "15")
	r.lint = func(string, []string) []string { return []string{"PROBLEM: planted"} }
	r.land(deskkit.ExitRefused)
	r.nothing()
	r.says("refused "+r.targets[0], "refused "+r.targets[1])

	r = newRound(t, "14", "15", "16")
	if err := os.Remove(filepath.Join(r.entries[1].Root, "docs/streams/example-stream/brief-15-stub.md")); err != nil {
		t.Fatal(err)
	}
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0], r.targets[2])
	r.says("could-not-check "+r.targets[1], "cannot read the admitted brief")

	r.entries, r.targets = r.entries[1:2], r.targets[1:2]
	r.f.writes, r.f.changes = nil, nil
	r.land(deskkit.ExitUnverifiable)
	r.nothing()

	// The home of the second was released: its admission is gone, and it says so.
	r = newRound(t, "14", "15")
	r.entries[1].Root = t.TempDir()
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0])
	r.says("no pre-work verifier attestation")

	r = newRound(t, "14", "15")
	r.entries[1].Root = ""
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0])
	r.says("names no root")
}

func TestBatchSingleAtomicCommit(t *testing.T) {
	r := newRound(t, "14", "15", "16")
	r.land(deskkit.ExitOK)
	w := r.landed(r.targets...)
	// The verify desk reads the attestations of open runs from the message of the head commit.
	bound := deskkit.VerifierEvidenceBindings([]byte("## Evidence\n" + w.Message))
	if len(bound) != 3 {
		t.Fatalf("the commit message binds %d runs, want 3:\n%s", len(bound), w.Message)
	}
	for i, line := range bound {
		if !strings.Contains(line, "run=run-"+r.targets[i][36:38]+" ") {
			t.Errorf("attestation %d is %s", i, line)
		}
	}
	log := auditText(t)
	for _, line := range bound {
		if !strings.Contains(log, line) {
			t.Errorf("the audit line lacks %s", line)
		}
	}

	r = newRound(t, "14", "15")
	r.f.writeErr = deskkit.Refused("the branch moved")
	r.land(deskkit.ExitUnverifiable)
	r.nothing()
	r.says("not confirmed as landed", "the branch moved")

	r = newRound(t, "14", "15")
	onGitLab()
	r.land(deskkit.ExitOK)
	r.landed(r.targets...)
}

// onGitLab makes the credential one for GitLab, until the next round.
func onGitLab() {
	mintTokenFn = func(string) (deskkit.RoleCredential, error) {
		return deskkit.RoleCredential{Resolution: deskkit.ForgeResolution{Kind: deskkit.ForgeGitLab}}, nil
	}
}

func TestBatchCombinedGate(t *testing.T) {
	r := newRound(t, "14", "15", "16")
	r.lint = func(target string, with []string) []string {
		both := append([]string{target}, with...)
		if slices.Contains(both, r.targets[0]) && slices.Contains(both, r.targets[1]) {
			return []string{"PROBLEM: only the two together"}
		}
		return nil
	}
	var judged, compared []*judgement
	final := func(target string, o childOptions) bool {
		return target == r.targets[2] && len(o.with) == 1 && o.with[0].Path == r.targets[0]
	}
	decisionGateDiffFn = func(_, target string, _ []byte, _ bool, _ []byte, _ []boardEdit, o childOptions) ([]string, error) {
		if final(target, o) {
			judged = append(judged, o.judged)
		}
		return nil, nil
	}
	decisionGateSameFn = func(_, target string, _ []byte, _ bool, _ []byte, _ []boardEdit, o childOptions) error {
		if !final(target, o) {
			t.Errorf("the write window asks about %s with %d others", target, len(o.with))
		}
		compared = append(compared, o.judged)
		return nil
	}
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0], r.targets[2])
	r.says("refused "+r.targets[1], "passes alone, but not together with the entries before it", "only the two together")
	if len(judged) != 1 || judged[0] == nil || !slices.Equal(judged, compared) {
		t.Errorf("the final set was judged as %v and compared as %v, want one judgement and the same one in the write window", judged, compared)
	}
}

// The home of the last run judges all of them, so it is the newest, in whatever order they are listed.
func TestBatchIsJudgedInTheNewestHome(t *testing.T) {
	r := newRound(t, "14", "15", "16")
	for i, day := range []string{"03", "01", "02"} {
		t.Setenv("GIT_COMMITTER_DATE", "2026-09-"+day+"T00:00:00Z")
		crossLandGit(t, r.entries[i].Root, "init", "-q")
		crossLandGit(t, r.entries[i].Root, "-c", "user.name=x", "-c", "user.email=x@example.invalid", "commit", "-q", "--allow-empty", "-m", "x")
	}
	r.lint = func(target string, with []string) []string {
		if len(with) > 0 && target != r.targets[0] {
			return []string{"PROBLEM: the run passed on code that has not landed"}
		}
		return nil
	}
	r.land(deskkit.ExitOK)
	r.landed(r.targets[1], r.targets[2], r.targets[0])
}

// The write window asks whether the judgement of the whole set still stands.
func TestBatchGateHoldsInTheWriteWindow(t *testing.T) {
	r := newRound(t, "14", "15")
	decisionGateSameFn = func(_, _ string, _ []byte, _ bool, _ []byte, _ []boardEdit, o childOptions) error {
		if len(o.with) == 1 {
			return deskkit.Refused("CHANGED")
		}
		return nil
	}
	r.land(deskkit.ExitRefused)
	r.nothing()
	r.says("decision-gate verdict", r.targets[1])
}

func TestBatchNoAppendUnderReview(t *testing.T) {
	for _, state := range []string{"OPEN", "CLOSED", "MERGED"} {
		r := newRound(t, "14")
		scriptChanges(r.f.fakeForge, false, deskkit.ChangeRef{Number: 31, State: state, HeadRef: batchNow})
		r.land(deskkit.ExitRefused)
		r.nothing()
		r.says("#31", "02:15Z")
	}

	r := newRound(t, "14")
	r.f.refs["heads/"+batchNow] = true // a landing that broke off between its commit and its change
	r.land(deskkit.ExitRefused)
	r.nothing()
	r.says("exists without a change", "02:15Z")

	// Another desk was faster while this one prepared.
	r = newRound(t, "14")
	reads := 0
	r.f.refRead = func() {
		if reads++; reads == 2 {
			r.f.refs["heads/"+batchNow] = true
		}
	}
	r.land(deskkit.ExitRefused)
	r.nothing()

	// Even later: the branch then holds the first record, and what else it holds is not known.
	r = newRound(t, "14", "15")
	first, err := os.ReadFile(r.entries[0].RunRecord)
	if err != nil {
		t.Fatal(err)
	}
	r.f.refFiles = map[string]string{batchNow: string(first)}
	r.f.writeErr = deskkit.Refused("the file is already there")
	r.land(deskkit.ExitUnverifiable)
	r.nothing()
}

func TestBatchRefusesFlipEntry(t *testing.T) {
	r := newRound(t, "14", "15")
	r.add(r.entries[1].Root, "15", func(e *fact.Event) {
		e.Kind, e.Run, e.State = fact.KState, nil, &fact.StateChange{To: fact.Verified}
	})
	r.entries[1], r.targets[1] = r.entries[2], r.targets[2]
	r.entries = r.entries[:2]
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0])
	r.says("refused "+r.targets[1], "single-brief PR required")
}

func TestBatchDropEntry(t *testing.T) {
	dropping := func() *round {
		r := newRound(t, "14", "15", "16")
		r.land(deskkit.ExitOK)
		w := r.landed(r.targets...)
		r.f.message = w.Message
		r.f.held[31] = r.targets
		r.f.pr = &deskkit.PullRequest{Number: 31, State: "open", Draft: true, HeadSHA: strings.Repeat("c", 40), Body: r.f.changes[0].Body,
			Author: deskkit.Account{Login: deskkit.RoleAppLoginOrEmpty("verifier")}}
		r.f.writes, r.f.changes, r.f.order = nil, nil, nil
		return r
	}
	args := []string{"--drop", "example-stream/15", "--branch", batchNow}

	r := dropping()
	r.run(deskkit.ExitOK, args...)
	if len(r.f.writes) != 1 || len(r.f.edits) != 1 || !slices.Equal(r.f.order, []string{"edit", "write"}) {
		t.Fatalf("%d commits and %d edits, in order %v", len(r.f.writes), len(r.f.edits), r.f.order)
	}
	w, body := r.f.writes[0], r.f.edits[0].Body
	if w.File != r.targets[1] || !w.Delete || w.Branch != batchNow || w.ExpectedHead != r.f.pr.HeadSHA || w.ExpectedSHA != "sha-"+r.targets[1] || len(w.Companions) != 0 {
		t.Fatalf("the drop is not the pinned removal of one file: %+v", w)
	}
	for _, text := range []string{w.Message, body} {
		if strings.Contains(text, r.targets[1]) || strings.Contains(text, "run=run-15") ||
			!strings.Contains(text, r.targets[0]) || !strings.Contains(text, r.targets[2]) || !strings.Contains(text, "Verify-Batch: 20260907T0200Z") {
			t.Errorf("not exactly the dropped entry is gone:\n%s", text)
		}
	}
	if n := len(deskkit.VerifierEvidenceBindings([]byte("## Evidence\n" + w.Message))); n != 2 {
		t.Errorf("the new head binds %d runs, want 2", n)
	}
	r.says("dropped "+r.targets[1], "needs a review")

	for name, c := range map[string]struct {
		change func(*round)
		args   []string
		want   int
	}{
		"dry run":           {args: append(slices.Clone(args), "--dry-run"), want: deskkit.ExitOK},
		"another branch":    {args: []string{"--drop", "example-stream/15", "--branch", "evidence/x"}, want: deskkit.ExitRefused},
		"not in it":         {args: []string{"--drop", "example-stream/19", "--branch", batchNow}, want: deskkit.ExitRefused},
		"no open change":    {change: func(r *round) { r.f.pr = nil }, want: deskkit.ExitRefused},
		"out of draft":      {change: func(r *round) { r.f.pr.Draft = false }, want: deskkit.ExitRefused},
		"someone else's":    {change: func(r *round) { r.f.pr.Author.Login = "app-worker[bot]" }, want: deskkit.ExitRefused},
		"the last entry":    {change: func(r *round) { r.f.held[31] = r.targets[1:2] }, want: deskkit.ExitRefused},
		"someone's push":    {change: func(r *round) { r.f.headBy = "app-worker[bot]" }, want: deskkit.ExitUnverifiable},
		"on GitLab":         {change: func(*round) { onGitLab() }, want: deskkit.ExitRefused},
		"unnamed companion": {change: func(r *round) { r.f.message = "Merge main" }, want: deskkit.ExitUnverifiable},
	} {
		t.Run(name, func(t *testing.T) {
			r := dropping()
			if c.change != nil {
				c.change(r)
			}
			if c.args == nil {
				c.args = args
			}
			r.t = t
			r.run(c.want, c.args...)
			r.nothing()
		})
	}
}

func TestBatchWindowConfig(t *testing.T) {
	configure := func(t *testing.T, value string) {
		p := filepath.Join(os.Getenv("HOME"), ".config/assay/roster.env")
		if err := os.WriteFile(p, []byte(fixtureRoster+"\nASSAY_EVIDENCE_BATCH="+value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		deskkit.ReloadConfig()
	}
	r := newRound(t, "14", "15", "16")
	configure(t, "1h/2")
	nowFn = func() time.Time { return time.Date(2026, 9, 7, 2, 47, 0, 0, time.UTC) }
	r.land(deskkit.ExitOK)
	r.landed(r.targets[:2]...)
	r.says("deferred "+r.entries[2].RunRecord, "holds its 2 entries", "03:00Z")

	r = newRound(t, "14") // the default is a quarter of an hour
	nowFn = func() time.Time { return time.Date(2026, 9, 7, 2, 14, 59, 0, time.UTC) }
	r.land(deskkit.ExitOK)
	r.landed(r.targets...)

	for _, bad := range []string{"15m", "15m/0", "10s/5", "x/5", "15m/x"} {
		r = newRound(t, "14")
		configure(t, bad)
		r.land(deskkit.ExitRefused)
		r.nothing()
		r.says("ASSAY_EVIDENCE_BATCH=" + bad)
	}
}

func TestBatchBody(t *testing.T) {
	r := newRound(t, "14", "15", "16")
	r.land(deskkit.ExitOK)
	r.landed(r.targets...)
	c := r.f.changes[0]
	if c.Head != batchNow || c.Base != "main" || c.Title != "Evidence: batch 20260907T0200Z (3 runs)" {
		t.Errorf("change %q from %s onto %s", c.Title, c.Head, c.Base)
	}
	lines := strings.Split(c.Body, "\n")
	if !slices.Contains(lines, "Verify-Batch: 20260907T0200Z") {
		t.Errorf("no Verify-Batch line:\n%s", c.Body)
	}
	for i, target := range r.targets {
		if !slices.Contains(lines, fmt.Sprintf("%s — brief example-stream/%d: PASS, 1 checks", target, 14+i)) {
			t.Errorf("the body does not list %s:\n%s", target, c.Body)
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "Brief:") {
			t.Errorf("a batch is not the change of one brief: %s", l)
		}
	}
	if strings.Contains(r.out.String(), "further rows") {
		t.Error("the result invites a second landing on the batch")
	}
}

// Every input of every entry is read again in the write window; one that changed stops the batch.
func TestBatchRechecksEveryEntry(t *testing.T) {
	for i := range 2 {
		r := newRound(t, "14", "15")
		r.lint = func(_ string, with []string) []string {
			if len(with) == 1 { // the last judgement of the preparation
				r.write(r.entries[i].RunRecord, "{}")
			}
			return nil
		}
		r.land(deskkit.ExitRefused)
		r.nothing()
		r.says("nothing of the batch was written, because of "+r.targets[i], "changed between preparation and the write window")
	}
	r := newRound(t, "14", "15")
	reads := map[string]int{}
	decisionGateBranchBoardFn = func(_ deskkit.Forge, _ deskkit.ForgeRepo, _, _, target string) ([]boardEdit, error) {
		if reads[target]++; target == r.targets[0] && reads[target] == 2 {
			return []boardEdit{{Path: "docs/streams/example-stream/README.md"}}, nil
		}
		return nil, nil
	}
	r.land(deskkit.ExitRefused)
	r.nothing()
	r.says("board", r.targets[0])
}

// What is landed or on its way is named, and does not land a second time.
func TestBatchKnowsWhatLanded(t *testing.T) {
	r := newRound(t, "14", "15", "16", "17")
	raw := func(i int) string {
		b, err := os.ReadFile(r.entries[i].RunRecord)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	r.f.setFile(r.targets[0], raw(0))
	r.f.held[31] = r.targets[1:2]
	verifier := deskkit.Account{Login: deskkit.RoleAppLoginOrEmpty("verifier")}
	open := []deskkit.ChangeRef{
		{Number: 31, State: "OPEN", HeadRef: "verify-desk/batch-20260907T0145Z", Author: verifier},
		{Number: 32, State: "OPEN", HeadRef: sideBranchFor(r.targets[2], []byte(raw(2))), Author: verifier},
		{Number: 33, State: "OPEN", HeadRef: "verify-desk/batch-20260907T0130Z", CrossRepo: deskkit.CrossRepoFork, Author: verifier},
		{Number: 34, State: "OPEN", HeadRef: "verify-desk/batch-20260907T0115Z", Author: deskkit.Account{Login: "app-worker[bot]"}},
	}
	r.f.held[33], r.f.held[34] = r.targets[3:4], r.targets[3:4]
	scriptChanges(r.f.fakeForge, false, open...)
	r.land(deskkit.ExitOK)
	r.landed(r.targets[3])
	r.says("already landed "+r.targets[0], "it is on main", "already landed "+r.targets[1], "#31", "already landed "+r.targets[2], "#32")

	r.entries, r.f.writes, r.f.changes = r.entries[:3], nil, nil
	r.land(deskkit.ExitOK)
	r.nothing()

	r.f.beyondWindow = []deskkit.ChangeRef{{Number: 30, State: "OPEN", HeadRef: "x"}} // the list of open changes does not end
	r.land(deskkit.ExitUnverifiable)
	r.nothing()
}

func TestBatchHoldsOneRunOfABrief(t *testing.T) {
	r := newRound(t, "14")
	r.add(r.entries[0].Root, "14", func(e *fact.Event) { e.At = e.At.Add(time.Minute) })
	r.land(deskkit.ExitOK)
	r.landed(r.targets[0])
	r.says("deferred "+r.targets[1], "one run of a brief")
}

func TestBatchCommandLine(t *testing.T) {
	r := newRound(t, "14")
	r.land(deskkit.ExitOK, "--dry-run")
	r.nothing()
	r.says("dry-run plan", r.targets[0], batchNow)

	before := auditText(t)
	r.run(deskkit.ExitOK, "--dry-run", "--help")
	r.says("The manifest is a JSON list")
	if auditText(t) != before {
		t.Error("a help screen left an audit row")
	}

	for _, args := range [][]string{
		{"batch"}, {"batch", "example-org/tracker"},
		{"batch", "example-org/tracker", "--drop", "example-stream/14"},
		{"batch", "example-org/tracker", "--manifest", "x", "--drop", "example-stream/14", "--branch", batchNow},
		{"batch", "example-org/tracker", "--manifest", "x", "--branch", batchNow},
		{"batch", "somebody/else", "--manifest", "x"},
	} {
		if got := run(args); got != deskkit.ExitRefused {
			t.Errorf("%v: exit %d", args, got)
		}
	}
	for text, want := range map[string]int{
		`[]`: deskkit.ExitRefused, `{}`: deskkit.ExitRefused, `[{"record": "x"}]`: deskkit.ExitRefused, `[{"root": "x"}] []`: deskkit.ExitRefused,
	} {
		file := filepath.Join(t.TempDir(), "m.json")
		r.write(file, text)
		r.run(want, "--manifest", file)
		r.says("is not a JSON list")
	}
	r.run(deskkit.ExitUnverifiable, "--manifest", filepath.Join(t.TempDir(), "none.json"))
	r.nothing()
}

// The lint sees the commit with every record in it, and what it could not check about any of
// their briefs counts, also when the brief is a companion's.
func TestBatchLintSeesEveryRecord(t *testing.T) {
	setupFake(t)
	root := crossLandRepo(t, "example-org/tracker", map[string]string{"a.txt": "a\n"})
	const one, two = "docs/streams/a/records/01/x.json", "docs/streams/b/records/02/y.json"
	unread := func(brief string) string {
		return "PROBLEM: " + brief + " (checks): could-not-check: the read stopped [gate-forge-unread]"
	}
	oldLint, runs := statusgenLintFn, 0
	t.Cleanup(func() { statusgenLintFn = oldLint })
	statusgenLintFn = func(_ string, o childOptions) ([]string, error) {
		if runs++; runs == 1 {
			return nil, nil
		}
		if files := crossLandGit(t, root, "ls-tree", "-r", "--name-only", o.rev); !strings.Contains(files, one) || !strings.Contains(files, two) {
			t.Errorf("the judged commit holds only %s", files)
		}
		return []string{unread("b/02"), unread("c/03")}, nil
	}
	got, err := lintDiffAt(root, one, []byte("{}\n"), childOptions{with: []boardEdit{{Path: two, Content: []byte("{}\n")}}})
	if err != nil || !slices.Equal(got, []string{unread("b/02")}) {
		t.Fatalf("introduced %q (%v), want what is about b/02 and not what is about c/03", got, err)
	}
}

// tokenForge is the forge under the credential it was resolved with.
type tokenForge struct {
	*batchFake
	token string
	wrote *string
}

func (f *tokenForge) WriteFile(r deskkit.ForgeRepo, in deskkit.WriteFileInput) (*deskkit.WriteFileResult, error) {
	*f.wrote = f.token
	return f.batchFake.WriteFile(r, in)
}

// The preparation of ten runs can outlast the credential it began with: the write is made under
// the one that is valid in the write window (#9484).
func TestBatchWritesUnderALiveCredential(t *testing.T) {
	r := newRound(t, "14", "15")
	live, wrote := "first", ""
	mintTokenFn = func(string) (deskkit.RoleCredential, error) {
		ghToken = live
		return deskkit.RoleCredential{Token: live, Resolution: deskkit.ForgeResolution{Kind: deskkit.ForgeGitHub}}, nil
	}
	forgeForFn = func(owner, name string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		return deskkit.OutboundChecked(&tokenForge{r.f, ghToken, &wrote}, "verifier"), deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	r.lint = func(_ string, with []string) []string {
		if len(with) == 1 {
			live = "second"
		}
		return nil
	}
	r.land(deskkit.ExitOK)
	r.landed(r.targets...)
	if wrote != "second" {
		t.Fatalf("the batch was written under the %s credential", wrote)
	}
}
