package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// recordBoard reads the converted streams of one root: once, and only when there is one.
type recordBoard struct {
	root string
	t    *tree.Tree
	git  *gitcore.Repo
	err  error
}

func (rb *recordBoard) rows(stream string) ([]briefRow, error) {
	if rb.t == nil && rb.err == nil {
		rb.t, rb.err = briefstore.Load(context.Background(), rb.root, "")
		rb.git, _ = gitcore.Open(rb.root)
	}
	if rb.err != nil {
		return nil, rb.err
	}
	var out []briefRow
	for _, s := range rb.t.Streams {
		if filepath.Base(s.Path) != stream {
			continue
		}
		for _, b := range s.Briefs {
			if st := b.State.Status; !b.Placeholder && (st == fact.Implemented || st == fact.Verified) {
				out = append(out, rb.row(b))
			}
		}
	}
	return out, nil
}

// row is a brief as the scheduler sees it. The run is what Evidence was: none means nobody looked.
func (rb *recordBoard) row(b *tree.Brief) briefRow {
	row := briefRow{Stream: b.ID.Stream(), Num: b.ID.Num(), Status: string(b.State.Status), BriefPath: b.Path,
		run: b.State.LastRun, evidenceEmpty: b.State.LastRun == nil, record: true,
		checks: b.Checks, git: rb.git}
	held := func(why string) briefRow { row.couldNotCheck = why; return row }
	if _, err := briefstore.Brief(rb.t, b.ID); err != nil {
		return held("records unreadable: " + err.Error())
	}
	raw, err := os.ReadFile(filepath.Join(rb.root, filepath.FromSlash(b.Path)))
	if err != nil {
		return held("brief file unreadable: " + err.Error())
	}
	if row.fm = parseFrontmatter(string(raw)); row.fm.ParseError != "" {
		return held("brief frontmatter unreadable: " + row.fm.ParseError)
	}
	checks, err := scheduledRows(string(raw))
	if err != nil {
		return held("checks unreadable: " + err.Error())
	}
	deriveContentSignalsRows(&row.fm, checks)
	for _, c := range checks {
		row.verifyRows = append(row.verifyRows, c.ID)
	}
	if r := b.State.Review; r != nil {
		row.Reviewed = eventMark(r)
	}
	if row.run == nil {
		return row
	}
	if b.State.Status == fact.Verified {
		row.Verified = eventMark(row.run)
	}
	row.fm.EvidenceVerdict = string(briefstore.Verdict(row.run.Run))
	covered, _ := b.State.Covered(b.Checks)
	row.covered = covered == fact.Pass
	return row
}

func eventMark(e *fact.Event) string {
	return strings.TrimSpace(e.At.UTC().Format(time.DateOnly) + " " + e.By.Login)
}

// deriveRunPayload says what the last run of a converted brief means for the next one.
// A run that did not pass is repeated only once something it looked at has changed, or the
// issue it named as its blocker is closed.
func deriveRunPayload(payload map[string]string, br briefRow, root, repo string, reader deskkit.WakeInputs, issues deskkit.IssueStateSource, now time.Time) {
	e := br.run
	if e == nil {
		return
	}
	set := func(state, why string) { payload["wake_state"], payload["wake_reason"] = state, why }
	payload["sidecar_ts"], payload["sidecar_sha"] = e.At.UTC().Format(time.RFC3339), e.Commit
	switch {
	case e.At.After(now.Add(deskkit.MaxClockSkew)):
		payload["could_not_check"] = "the last run of " + string(e.Brief) + " is dated in the future"
		return
	case br.covered:
		payload["sidecar_outcome"] = evaluation.OutcomeWordVerified
		return
	}
	verdict := briefstore.Verdict(e.Run)
	if verdict != briefdoc.VerdictFail && verdict != briefdoc.VerdictBlocked {
		return // a pass of older checks, or an old run nobody gave a verdict: run it again
	}
	b := e.Run.Blocker
	if b == nil {
		b = &fact.Blocker{Kind: deskkit.BlockerImplementation}
	}
	rec := deskkit.WakeReceipt{Brief: string(e.Brief), BlockerKind: b.Kind}
	payload["sidecar_outcome"] = map[briefdoc.Verdict]string{
		briefdoc.VerdictFail: evaluation.OutcomeWordVerifyFail, briefdoc.VerdictBlocked: evaluation.OutcomeWordBlocked}[verdict]
	if !pendingSHA(e.Commit) {
		if e.Basis != fact.Recorded {
			set("fire", "the last run is older than the records and names no commit")
			return
		}
		set("could-not-check", "the last run did not pass and does not say which commit it looked at")
		return
	}
	src := runTree{pendingTree{root: root, sha: e.Commit}, br.git}
	brief, err := src.ReadFile(br.BriefPath)
	if err == nil {
		rec.Inputs, err = deskkit.OutcomeInputs(e.Commit, deskkit.OutcomeReceiptInput{
			BriefPath: br.BriefPath, LandedBrief: brief, ToolVersion: deskkit.ReleaseTagOrDev(), Repo: repo}, src)
	}
	if err != nil {
		set("could-not-check", "what the last run looked at could not be read: "+oneLine(err))
		return
	}
	if e.Basis != fact.Recorded {
		// The conversion rewrote the brief's file, so for an older run its checks are compared.
		if id := rewordedCheck(e.Run.Checks, br.checks); id != "" {
			set("fire", "inputs changed: check "+id)
			return
		}
		now, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(br.BriefPath)))
		if err != nil {
			set("could-not-check", "the brief could not be read: "+oneLine(err))
			return
		}
		deskkit.SetBriefInputs(rec.Inputs, br.BriefPath, now)
	}
	state, why := deskkit.Unchanged(rec, reader)
	switch state {
	case deskkit.InputsChanged:
		set("fire", "inputs changed: "+strings.TrimPrefix(why, "changed "))
		return
	case deskkit.InputsCouldNotCheck:
		set("could-not-check", "inputs "+why+" — held, never rounded to unchanged")
		return
	}
	next := "; next: " + rec.NextActor() + "; wakes when a declared input changes"
	if _, err := deskkit.ParseBlockerRef(b.Ref, "", ""); err != nil {
		set("hold", fmt.Sprintf("the last run did not pass (%s) and nothing it looked at has changed%s", b.Kind, next))
		return
	}
	switch blocker, why := deskkit.ReadBlocker(b.Ref, repo, issues); blocker {
	case deskkit.BlockerClosed:
		set("fire", "blocker closed: "+b.Ref)
	case deskkit.BlockerCouldNotCheck:
		set("could-not-check", "blocker "+b.Ref+" could-not-check: "+why+next)
	default:
		set("hold", "blocker "+b.Ref+" open ("+b.Kind+")"+next+" or "+b.Ref+" closes")
	}
}

// rewordedCheck names a check that an earlier run saw in other words than now, or "".
func rewordedCheck(ran []fact.CheckResult, now []fact.Check) string {
	hash := map[string]string{}
	for _, r := range ran {
		hash[r.ID] = r.Hash
	}
	for _, c := range now {
		if h := hash[c.ID]; h != "" && h != c.Hash() {
			return c.ID
		}
	}
	return ""
}

// runTree is pendingTree that starts no git process for each file.
type runTree struct {
	pendingTree
	git *gitcore.Repo
}

func (t runTree) ReadFile(rel string) ([]byte, error) {
	if t.git == nil || !pendingSHA(t.sha) {
		return t.pendingTree.ReadFile(rel)
	}
	text, err := t.git.FileAt(t.sha, rel)
	return []byte(text), err
}

// pendingSubject is what a changed file belongs to: the record of a run belongs to its brief's
// records, any other file only to itself.
func pendingSubject(file string) string {
	if _, ok := briefstore.RecordOf(file); ok && strings.Contains(path.Base(file), "-"+string(fact.KRun)+"-") {
		return path.Dir(file)
	}
	return file
}

func pendingItemSubject(it loopengine.Item) string {
	if payloadValue(it, recordsKey) != "yes" {
		return it.BriefPath
	}
	num, _, _ := strings.Cut(strings.TrimPrefix(path.Base(it.BriefPath), "brief-"), "-")
	return path.Join(path.Dir(it.BriefPath), "records", num)
}

// pendingBindings lists the admitted runs a file claims to report. The record of a run is
// never edited, so its binding is in the message of the commit that landed it.
func pendingBindings(f deskkit.Forge, repo deskkit.ForgeRepo, file, sha string, content []byte) ([]string, error) {
	if _, ok := briefstore.RecordOf(file); !ok {
		return deskkit.VerifierEvidenceBindings(content), nil
	}
	if e, err := pendingEvent(file, content); err != nil || e.Kind != fact.KRun {
		return nil, err
	}
	c, err := f.GetCommit(repo, sha)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, fmt.Errorf("the commit %s that carries a run was not read", sha)
	}
	return deskkit.VerifierEvidenceBindings([]byte("## Evidence\n" + c.Message)), nil
}

func pendingEvent(file string, content []byte) (fact.Event, error) {
	id, _ := briefstore.RecordOf(file)
	e, err := fact.DecodeEvent(content)
	if err == nil && (e.Brief != id || e.FileName() != path.Base(file) || e.Basis != fact.Recorded) {
		err = fmt.Errorf("the content does not belong to its name")
	}
	if err != nil {
		return e, fmt.Errorf("record %s: %w", file, err)
	}
	return e, nil
}

func pendingRunOf(f deskkit.Forge, repo deskkit.ForgeRepo, root string, it loopengine.Item, receipt deskkit.VerifierReceipt, file string, content []byte,
	files []deskkit.ChangedFile, head string, now time.Time, inputs deskkit.WakeInputs, issues deskkit.IssueStateSource, observations *pendingChanges) (bool, error) {
	if _, ok := briefstore.RecordOf(file); !ok {
		return pendingRun(f, repo, root, it, receipt, content, files, head, now, inputs, issues, observations)
	}
	e, err := pendingEvent(file, content)
	if err != nil {
		return false, err
	}
	return pendingRecordRun(repo, root, it, receipt, e, now, inputs, issues)
}

// pendingRecordRun decides whether a run waiting in an open change still answers for the brief
// as it is now, so that nobody runs it a second time.
func pendingRecordRun(repo deskkit.ForgeRepo, root string, it loopengine.Item, receipt deskkit.VerifierReceipt, e fact.Event,
	now time.Time, inputs deskkit.WakeInputs, issues deskkit.IssueStateSource) (bool, error) {
	b := receipt.Binding
	verifier, _ := deskkit.RoleAppLogin("verifier")
	if !deskkit.SameActor(e.By.Login, verifier) || e.Commit != b.Source {
		return false, fmt.Errorf("pending record is not the admitted run of the verifier")
	}
	raw, err := os.ReadFile(filepath.Join(root, it.BriefPath))
	if err != nil {
		return false, err
	}
	if receipt.CheckEvidenceContent(b.Brief, raw, nil) != nil {
		return false, nil
	}
	_, exactSource, err := pendingExactSource(root, it, b)
	if err != nil {
		return false, err
	}
	if landed, err := time.Parse(time.RFC3339, payloadValue(it, "sidecar_ts")); err == nil && !e.At.After(landed) {
		return false, nil
	}
	if e.Run.Verdict == fact.Pass {
		return exactSource()
	}
	if b.Version == 2 {
		return exactSource() // the run looked at another repository, whose files are not here
	}
	if inputs == nil {
		inputs = deskkit.NewRootRevisionReader(root, deskkit.ReleaseTagOrDev())
	}
	p := map[string]string{}
	deriveRunPayload(p, briefRow{BriefPath: it.BriefPath, run: &e}, root, repo.Slug(), inputs, issues, now)
	if why := firstNonEmpty(p["could_not_check"], map[bool]string{true: p["wake_reason"]}[p["wake_state"] == "could-not-check"]); why != "" {
		return false, fmt.Errorf("%s", why)
	}
	return p["wake_state"] == "hold", nil
}

// recordContract says how the run of a brief that keeps records is made and landed.
func recordContract(it loopengine.Item) string {
	text := "This stream keeps records. Write no Evidence table, no outcome record and no status by hand.\n" +
		"1. In the admitted home, at the target SHA, with nothing changed, run `deskdispatch --run-checks --root <home> --brief " + it.BriefPath +
		"`. It runs `statusgen verifyrun` with the model, the tier and the person of the admission, so set none of them yourself; the record names the forge account of the token in use, which must be the verifier's. " +
		"Add `--rows <ids>` to run only some checks. Where the host has no working sandbox, add `--sandbox container --image " +
		"<repository>@sha256:<digest>`; never `--sandbox none` for a check of class ci.\n" +
		"2. It prints `record: <path>` and `VERIFY: PASS|FAIL|UNKNOWN`. UNKNOWN is a BLOCKED run: a check that could not run, or that no command answers, is never a pass.\n" +
		"3. Move the record file out of the home, unchanged, so that the home is as it was dispatched. " +
		"Land it with `deskevidence <owner/repo> <branch> --run-record <absolute path> --root <home>`. A record is never edited: if it is refused, repair the cause and run the checks again.\n"
	if payloadValue(it, nonDecisiveKey) == nonDecisiveOutcomeOnly {
		text += "This brief is already " + firstNonEmpty(payloadValue(it, "status"), "verified") +
			". Only a PASS or a FAIL is recorded on it; report an UNKNOWN run to the dispatcher and land nothing.\n"
	}
	return text
}

// verifyTableText is what a prompt says a brief must be checked by.
func verifyTableText(brief string) string {
	rows, native, err := briefstore.Rows(brief)
	if !native {
		return extractVerify(brief)
	}
	if err != nil {
		return "(the checks of the brief do not read, so nothing may be run: " + oneLine(err) + ")"
	}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "- %s (%s): %s\n  expects: %s\n", r.ID, r.Class, strings.ReplaceAll(strings.TrimSpace(r.Cell), "\n", "\n    "), r.Expect)
	}
	return b.String()
}
