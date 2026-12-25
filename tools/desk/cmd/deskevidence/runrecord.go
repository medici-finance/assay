package main

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// refuseConverted keeps the markdown landing shapes off a stream that keeps records.
func refuseConverted(evidenceRoot string, receipt deskkit.VerifierReceipt) error {
	stream := briefstore.Stream(receipt.Binding.Brief)
	if evidenceRoot == "" {
		evidenceRoot = "."
	}
	if !briefstore.Converted(evidenceRoot, stream) {
		return nil
	}
	return deskkit.Refused("refused: stream " + stream + " keeps records, not Evidence tables: run `statusgen verifyrun <stream>/<NN>` " +
		"and land the file it writes with --run-record")
}

// checkRunRecord returns the path a run record lands at, once the record is the admitted run:
// its brief, its commit, the verifier's identity and the checks the brief has.
func checkRunRecord(raw []byte, evidenceRoot, principal string, receipt deskkit.VerifierReceipt) (fact.Event, string, error) {
	refuse := func(format string, a ...any) (fact.Event, string, error) {
		return fact.Event{}, "", deskkit.Refused("refused: the run record " + fmt.Sprintf(format, a...))
	}
	e, err := fact.DecodeEvent(raw)
	if err != nil {
		return refuse("does not read: %v", err)
	}
	b := receipt.Binding
	stream := briefstore.Stream(b.Brief)
	num, _, _ := strings.Cut(strings.TrimPrefix(path.Base(b.Brief), "brief-"), "-")
	verifier := deskkit.RoleAppLoginOrEmpty("verifier")
	switch {
	case e.Kind != fact.KRun || e.Basis != fact.Recorded:
		return refuse("is a %s %s event; only a recorded run lands here", e.Basis, e.Kind)
	case string(e.Brief) != stream+"/"+num:
		return refuse("is about %s, not the admitted brief %s/%s", e.Brief, stream, num)
	case e.Commit == "" || e.Commit != b.Source:
		return refuse("looked at commit %q, not the admitted source %s; run the checks again in the verifier home", e.Commit, b.Source)
	case deskkit.FutureTS(e.At.Format(tsLayout), nowFn()):
		return refuse("is dated %s, more than %s ahead of now", e.At.Format(tsLayout), deskkit.MaxClockSkew)
	case verifier == "":
		return fact.Event{}, "", deskkit.Unverifiable("the verifier role has no login here, so who ran the checks cannot be compared", nil)
	case !deskkit.SameActor(e.By.Login, verifier):
		return refuse("was made by %q, not by the verifier %s; run the checks with the token of the verifier role", e.By.Login, verifier)
	case !strings.EqualFold(e.By.For, principal):
		return refuse("names %q as the person it was run for, not %q; make it with deskdispatch --run-checks", e.By.For, principal)
	case b.Tier != "" && e.Run.Tier != b.Tier:
		return refuse("names tier %q, and the admitted run has tier %q; make it with deskdispatch --run-checks, which takes the tier from the admission", e.Run.Tier, b.Tier)
	case b.Model != "" && e.Run.Model != "" && e.Run.Model != b.Model:
		return refuse("names model %q, and the admitted run has %q", e.Run.Model, b.Model)
	}
	brief, err := os.ReadFile(filepath.Join(evidenceRoot, filepath.FromSlash(b.Brief)))
	if err != nil {
		return fact.Event{}, "", deskkit.Unverifiable("cannot read the admitted brief "+b.Brief, err)
	}
	checks, native, err := briefstore.Checks(string(brief))
	if err != nil || !native {
		return fact.Event{}, "", deskkit.Unverifiable("the admitted brief "+b.Brief+" has no typed checks that can be read", err)
	}
	hashes := map[string]string{}
	for _, c := range checks {
		hashes[c.ID] = c.Hash()
	}
	for _, c := range e.Run.Checks {
		if c.Hash == "" || hashes[c.ID] != c.Hash {
			return refuse("reports check %s, which is not a check of the admitted brief as it is worded; run the checks again", c.ID)
		}
	}
	return e, path.Join(path.Dir(b.Brief), "records", num, e.FileName()), nil
}

const tsLayout = "2006-01-02T15:04:05Z07:00"

var runVerdictWords = map[fact.Result]string{fact.Pass: "PASS", fact.Fail: "FAIL", fact.Unknown: "BLOCKED"}

// cmdRunRecord lands the record of one run, byte for byte as statusgen wrote it but for the
// names of repositories that the readers of this one may not know. It asks
// statusgen whether the repository may hold it; it decides nothing about the brief itself.
func cmdRunRecord(localFile, repoSlug, owner, name, branch, root string, dryRun bool, ac *auditCtx) error {
	if !filepath.IsAbs(localFile) || pathWithin(firstOf(root, "."), localFile) {
		return deskkit.Refused("refused: --run-record must be an absolute file OUTSIDE --root, because the verifier home must be as it was " +
			"dispatched — move the record out of the home and pass its new path; got " + localFile)
	}
	raw, err := os.ReadFile(localFile)
	if err != nil {
		return deskkit.Unverifiable("cannot read --run-record "+localFile, err)
	}
	if len(raw) > maxBytes {
		return deskkit.Refused(fmt.Sprintf("refused: the run record exceeds %d bytes (%d)", maxBytes, len(raw)))
	}
	clear := raw
	ac.addRecheck(func() error {
		if again, err := os.ReadFile(localFile); err != nil || !bytes.Equal(again, clear) {
			return changedSincePrep("the local --run-record "+localFile, err)
		}
		return nil
	})
	draft, err := fact.DecodeEvent(raw)
	if err != nil {
		return deskkit.Refused("refused: the run record does not read: " + err.Error())
	}
	target := path.Join("docs/streams", draft.Brief.Stream(), "records", draft.Brief.Num(), draft.FileName())
	if _, ok := briefstore.RecordOf(target); !ok {
		return deskkit.Refused("refused: " + target + " is not the place of a record")
	}
	ac.file = target

	fg, fr, receipt, err := admitLanding(root, repoSlug, owner, name, target, branch, ac)
	if err != nil {
		return err
	}
	if err := receipt.CheckEvidenceTarget(target); err != nil {
		return err
	}
	evidenceRoot := firstOf(receipt.EvidenceRoot(root), ".")
	if err := ac.enterPrep(evidenceRoot); err != nil {
		return err
	}
	if stream := draft.Brief.Stream(); !briefstore.Converted(evidenceRoot, stream) {
		return deskkit.Refused("refused: stream " + stream + " does not keep records; land its run with --evidence-file and --outcome-record")
	}
	principal, err := principalSubjectFn(repoSlug)
	if err != nil {
		return err
	}
	ac.addRecheck(func() error {
		if again, err := principalSubjectFn(repoSlug); err != nil || again != principal {
			return changedSincePrep("the on-behalf-of principal", err)
		}
		return nil
	})
	e, bound, err := checkRunRecord(raw, evidenceRoot, principal, receipt)
	if err != nil {
		return err
	}
	if bound != target {
		return deskkit.Refused("refused: the run record belongs at " + bound + ", not at " + target)
	}
	if err := publishEvidenceIdentityGate(root, receipt); err != nil {
		return err
	}
	hidden, file, err := briefstore.HideReferences(raw, repoSlug, fg.RepoVisibility)
	if err != nil {
		return err
	}
	ac.addRecheck(func() error {
		if again, _, err := briefstore.HideReferences(clear, repoSlug, ac.freshForge.RepoVisibility); err != nil || !bytes.Equal(again, hidden) {
			return changedSincePrep("the repositories the run record may name", err)
		}
		return nil
	})
	raw, target = hidden, path.Join(path.Dir(target), file)
	ac.file = target
	if err := receipt.CheckEvidenceTarget(target); err != nil {
		return err
	}

	cur, err := fg.ReadFile(fr, deskkit.ReadFileInput{File: target, Ref: branch})
	if err != nil && !deskkit.IsForgeNotFound(err) {
		return err
	}
	if err == nil {
		if err := plainFileRead(cur, fr, target, branch, "whether the run is already recorded", false); err != nil {
			return err
		}
		if cur.Exists && !bytes.Equal(cur.Content, raw) {
			return deskkit.Refused("refused: " + target + " already exists on " + branch + " with other bytes, and a record is never edited; run the checks again")
		}
		if cur.Exists {
			ac.successResult = deskkit.ResultNoop
			ac.detail = fmt.Sprintf("noop: %s is already on %s (sha %s)", target, branch, shortSHA(cur.SHA))
			_, _ = fmt.Fprintln(stdout, ac.detail)
			return nil
		}
	}
	if err := evidenceOutboundCheck(repoSlug, target, raw, raw); err != nil {
		return err
	}
	if err := publicRepoGateFn(deskkit.ForgeRepoInfoFetcher{Forge: fg}, owner, name); err != nil {
		return err
	}
	addVisibilityRecheck(ac, owner, name)
	ac.bodyDig = deskkit.Sha256Hex(raw)
	if err := judgeRunRecord(fg, fr, evidenceRoot, branch, target, raw, receipt.Binding.Brief, runVerdictWords[e.Run.Verdict], ac); err != nil {
		return err
	}

	suffix, err := deskkit.OnBehalfOfCommitSuffix("", repoSlug)
	if err != nil {
		return err
	}
	if dryRun {
		ac.successResult = deskkit.ResultNoop
		ac.detail = fmt.Sprintf("dry-run: would create %s on %s via conditional forge write for %s (sha256 %s)", target, branch, repoSlug, ac.bodyDig)
		_, err := fmt.Fprintf(stdout, "dry-run plan: conditional forge write to %s — create %s on %s, authenticated as the verifier App (%s); sha256 %s; no local `git commit` in this plan\n",
			repoSlug, target, ac.planBranch(branch, target, raw), deskkit.RoleAppLoginOrEmpty("verifier"), ac.bodyDig)
		return err
	}
	if err := ac.enterWriteWindow(toolName, repoSlug, 0); err != nil {
		return err
	}
	write := deskkit.WriteFileInput{File: target, Branch: branch, Content: raw,
		Message: "Evidence: run of " + string(e.Brief) + ac.attestationTrailer() + suffix}
	asChange := func() error {
		write.Branch, write.StartBranch = sideBranchFor(target, raw), branch
		return landAsDraft(fg, fr, repoSlug, write, "The record of a run of `"+string(e.Brief)+"`", "", ac)
	}
	if ac.draftRoute {
		return asChange()
	}
	res, err := fg.WriteFile(fr, write)
	if err != nil {
		return err
	}
	if res.DefaultBranchNotWritable {
		return asChange()
	}
	if reportWriteNoop(res, target, ac) {
		return nil
	}
	attr, err := checkWriteAttribution(fg, fr, res)
	ac.detail = fmt.Sprintf("committed %s to %s on %s (sha %s) — %s", target, repoSlug, branch, string(res.CommitSHA), attr)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stdout, ac.detail)
	return nil
}

// judgeRunRecord asks statusgen about the repository with the record in it, on the board the
// target branch has now.
func judgeRunRecord(fg deskkit.Forge, fr deskkit.ForgeRepo, root, branch, target string, raw []byte, brief, verdict string, ac *auditCtx) error {
	board, err := decisionGateBranchBoardFn(fg, fr, root, branch, target)
	if err != nil {
		return err
	}
	may, reason, err := evidenceVerdictAtTip(root, board, brief, nil, nil, false, verdict, ac.options)
	if err != nil {
		return err
	}
	if may == closureNotAccepted {
		return deskkit.Refused("refused: " + brief + " is already verified or done, and only a PASS or a FAIL is recorded on it (" + reason +
			"); report this run to the dispatcher and land nothing")
	}
	if err := ac.renewCredential(); err != nil {
		return err
	}
	introduced, err := lintDiffFn(root, target, raw, ac.options)
	if err != nil {
		return err
	}
	if len(introduced) > 0 {
		return deskkit.Refused(fmt.Sprintf("refused: landing %s would introduce %d new statusgen PROBLEM(s):\n%s",
			target, len(introduced), strings.Join(introduced, "\n")))
	}
	if err := ac.renewCredential(); err != nil {
		return err
	}
	held, err := decisionGateDiffFn(root, target, nil, false, raw, board, ac.options)
	if err != nil {
		return err
	}
	if len(held) > 0 {
		return deskkit.Refused("refused: landing " + target + " would move a gate: human brief with no human ruling on its decision issue:\n" + strings.Join(held, "\n"))
	}
	ac.addRecheck(func() error {
		if now, err := decisionGateBranchBoardFn(ac.freshForge, fr, root, branch, target); err != nil || !sameBoard(now, board) {
			return changedSincePrep("the target branch's board", err)
		}
		again, err := decisionGateDiffFn(root, target, nil, false, raw, board, ac.options)
		if err != nil || len(again) > 0 {
			return changedSincePrep("the decision-gate verdict", err)
		}
		return nil
	})
	return nil
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
