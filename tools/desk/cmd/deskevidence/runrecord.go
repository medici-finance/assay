package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// refuseConverted keeps the markdown landing shapes off a stream that keeps records.
func refuseConverted(evidenceRoot string, receipt deskkit.VerifierReceipt) error {
	if !briefstore.Converted(firstOf(evidenceRoot, "."), receipt.Binding.Brief) {
		return nil
	}
	return deskkit.Refused("refused: stream " + briefstore.Stream(receipt.Binding.Brief) + " keeps records, not Evidence tables: run `statusgen verifyrun <stream>/<NN>` " +
		"and land the file it writes with --run-record")
}

// runPerson is the roster's short name of the person a run is made for. Statusgen writes that
// name on every target, also where a trailer names the login.
func runPerson(repo string) (string, error) {
	p, err := deskkit.ResolvePrincipal("", repo)
	if err != nil {
		return "", err
	}
	if p.Name == "" {
		return "", deskkit.Refused("refused: the roster has no short name for the person this run is made for; add one to " + deskkit.EnvHumanLoginMap)
	}
	return p.Name, nil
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
		return refuse("is a %s %s event; only a recorded run lands here, and a status flip needs its own change (single-brief PR required)", e.Basis, e.Kind)
	case string(e.Brief) != stream+"/"+num:
		return refuse("is about %s, not the admitted brief %s/%s", e.Brief, stream, num)
	case e.Commit == "" || e.Commit != receipt.BriefSource():
		return refuse("looked at commit %q, not the admitted %s of the brief's repository; run the checks again with deskdispatch --run-checks", e.Commit, receipt.BriefSource())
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
	case e.Run.Dispatcher != "" && !deskkit.SameActor(e.Run.Dispatcher, deskkit.RoleAppLoginOrEmpty(deskkit.DispatcherRole)):
		return refuse("says that %q started the runner, who is not the dispatching desk; make it with deskdispatch --run-checks", e.Run.Dispatcher)
	case b.Model != "" && e.Run.Model != "" && e.Run.Model != b.Model:
		return refuse("names model %q, and the admitted run has %q", e.Run.Model, b.Model)
	}
	brief, err := os.ReadFile(filepath.Join(evidenceRoot, filepath.FromSlash(b.Brief)))
	if err != nil {
		return fact.Event{}, "", deskkit.Unverifiable("cannot read the admitted brief "+b.Brief, err)
	}
	checks, native, err := briefstore.ChecksAt(context.Background(), evidenceRoot, receipt.BriefSource(), string(brief))
	if err != nil || !native {
		return fact.Event{}, "", deskkit.Unverifiable("the admitted brief "+b.Brief+" has no typed checks that can be read", err)
	}
	byID := map[string]fact.Check{}
	for _, c := range checks {
		byID[c.ID] = c
	}
	for _, c := range e.Run.Checks {
		if asked, known := byID[c.ID]; !known || asked.Hash() != c.Hash {
			return refuse("reports check %s, which is not a check of the admitted brief as it is worded, with the script it runs there; run the checks again", c.ID)
		}
	}
	if err := checkWorkRead(e.Run.Checks, byID, receipt); err != nil {
		return fact.Event{}, "", err
	}
	return e, path.Join(path.Dir(b.Brief), "records", num, e.FileName()), nil
}

// checkWorkRead: where the work landed in another repository, the run must have read that one with
// the admitted work in it. Its checkout, the admitted home, says which commit holds which.
// A run in which no check passed or failed claims nothing about the work and need not have read it.
func checkWorkRead(results []fact.CheckResult, checks map[string]fact.Check, receipt deskkit.VerifierReceipt) error {
	b := receipt.Binding
	if b.Version != 2 {
		return nil
	}
	read, claims := false, false
	for _, r := range results {
		claims = claims || r.Result == fact.Pass || r.Result == fact.Fail
		c := checks[r.ID]
		if !c.Reads(b.SourceRepo) || len(r.Repos) == 0 {
			continue
		}
		at, pinned, err := stoodAt(r, c, b.SourceRepo, receipt.SourceHome)
		if err != nil {
			return err
		}
		holds, err := holdsCommit(receipt.SourceHome, at, b.Source)
		switch {
		case err != nil:
			return err
		case holds:
			read = true
		case !pinned: // a check that names its own commit may ask about an older state
			return deskkit.Refused(fmt.Sprintf("refused: check %s read %s at %s, which does not hold the admitted work %s; "+
				"run the checks again with deskdispatch --run-checks", r.ID, b.SourceRepo, at, b.Source))
		}
	}
	if claims && !read {
		return deskkit.Unverifiable(fmt.Sprintf("no check of this run read %s, where the admitted work landed, so the run says nothing about it; "+
			"a check that tests that work names %s under `repos`", b.SourceRepo, path.Base(b.SourceRepo)), nil)
	}
	return nil
}

// stoodAt is the commit of repo at which check c was run, and whether the check itself asks for it.
func stoodAt(r fact.CheckResult, c fact.Check, repo, clone string) (at string, pinned bool, err error) {
	for _, entry := range c.Repos {
		name, asked, _ := fact.ParseRepo(entry)
		if !(fact.Check{Repos: []string{entry}}).Reads(repo) {
			continue
		}
		for _, was := range r.Repos {
			if was.Seal == "" && strings.EqualFold(was.Repo, name) {
				return was.Commit, was.Commit == asked, nil
			}
		}
		out, err := outcomeGit(clone, "rev-list", "--all", "HEAD").Output()
		if err != nil {
			return "", false, deskkit.Unverifiable("cannot read the commits of "+repo+" in "+clone, err)
		}
		for commit := range strings.FieldsSeq(string(out)) {
			if slices.Contains(r.Repos, fact.Beside{Repo: name, Commit: commit}.Sealed()) {
				return commit, commit == asked, nil
			}
		}
	}
	return "", false, deskkit.Unverifiable(fmt.Sprintf("check %s does not say at which commit it read %s, or the checkout %s lacks that commit; "+
		"fetch there and land the record again", r.ID, repo, clone), nil)
}

// holdsCommit reports whether work is at or one of its ancestors, as the clone has them.
func holdsCommit(clone, at, work string) (bool, error) {
	if !deskkit.IsFullSHA(at) {
		return false, deskkit.Refused(fmt.Sprintf("refused: the run record names %q where a full commit belongs", at))
	}
	for _, commit := range []string{at, work} {
		if err := outcomeGit(clone, "cat-file", "-e", commit+"^{commit}").Run(); err != nil {
			return false, deskkit.Unverifiable("the checkout "+clone+" does not hold commit "+commit+"; fetch there and land the record again", err)
		}
	}
	err := outcomeGit(clone, "merge-base", "--is-ancestor", work, at).Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	} else if err != nil {
		return false, deskkit.Unverifiable("cannot compare "+work+" with "+at+" in "+clone, err)
	}
	return true, nil
}

const tsLayout = "2006-01-02T15:04:05Z07:00"

var runVerdictWords = map[fact.Result]string{fact.Pass: "PASS", fact.Fail: "FAIL", fact.Unknown: "BLOCKED"}

// runWord is the verdict for a reader. A held run states none, and says that.
func runWord(v fact.Result) string { return cmp.Or(runVerdictWords[v], "HELD") }

// runLanding is the record of one run that passed every check of its own.
type runLanding struct {
	fg           deskkit.Forge
	fr           deskkit.ForgeRepo
	ac           *auditCtx
	root         string // where the brief is read and the landing is judged
	base, target string
	raw          []byte
	event        fact.Event
	board        []boardEdit
}

// cmdRunRecord lands the record of one run, byte for byte as statusgen wrote it but for the
// names of repositories that the readers of this one may not know. It asks
// statusgen whether the repository may hold it; it decides nothing about the brief itself.
func cmdRunRecord(localFile, repoSlug, owner, name, branch, root string, dryRun bool, ac *auditCtx) error {
	l, err := prepareRunRecord(localFile, repoSlug, owner, name, branch, root, ac)
	if err != nil || l == nil {
		return err
	}
	l.recheckBoard()
	l.recheckGate()
	return l.land(repoSlug, dryRun)
}

// prepareRunRecord makes every check that one run has to pass. It returns nil without an error
// when the branch already holds the record.
func prepareRunRecord(localFile, repoSlug, owner, name, branch, root string, ac *auditCtx) (*runLanding, error) {
	if !filepath.IsAbs(localFile) || pathWithin(firstOf(root, "."), localFile) {
		return nil, deskkit.Refused("refused: --run-record must be an absolute file OUTSIDE --root, because the verifier home must be as it was " +
			"dispatched — move the record out of the home and pass its new path; got " + localFile)
	}
	raw, err := os.ReadFile(localFile)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read --run-record "+localFile, err)
	}
	if len(raw) > maxBytes {
		return nil, deskkit.Refused(fmt.Sprintf("refused: the run record exceeds %d bytes (%d)", maxBytes, len(raw)))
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
		return nil, deskkit.Refused("refused: the run record does not read: " + err.Error())
	}
	target := path.Join("docs/streams", draft.Brief.Stream(), "records", draft.Brief.Num(), draft.FileName())
	if _, ok := briefstore.RecordOf(target); !ok {
		return nil, deskkit.Refused("refused: " + target + " is not the place of a record")
	}
	ac.file = target

	fg, fr, receipt, err := admitLanding(root, repoSlug, owner, name, target, branch, ac)
	if err != nil {
		return nil, err
	}
	if err := receipt.CheckEvidenceTarget(target); err != nil {
		return nil, err
	}
	evidenceRoot := firstOf(receipt.EvidenceRoot(root), ".")
	if err := ac.enterPrep(evidenceRoot); err != nil {
		return nil, err
	}
	if !briefstore.Converted(evidenceRoot, string(draft.Brief)) {
		return nil, deskkit.Refused("refused: stream " + draft.Brief.Stream() + " does not keep records; land its run with --evidence-file and --outcome-record")
	}
	neighbour := ""
	if receipt.Binding.Version == 2 {
		neighbour = receipt.Binding.SourceRepo
	}
	if ac.options.roots, err = deskkit.NeighbourRoots(neighbour, receipt.SourceHome); err != nil {
		return nil, err
	}
	principal, err := runPerson(repoSlug)
	if err != nil {
		return nil, err
	}
	ac.addRecheck(func() error {
		if again, err := runPerson(repoSlug); err != nil || again != principal {
			return changedSincePrep("the on-behalf-of principal", err)
		}
		return nil
	})
	e, bound, err := checkRunRecord(raw, evidenceRoot, principal, receipt)
	if err != nil {
		return nil, err
	}
	if bound != target {
		return nil, deskkit.Refused("refused: the run record belongs at " + bound + ", not at " + target)
	}
	if err := publishEvidenceIdentityGate(root, receipt); err != nil {
		return nil, err
	}
	hidden, file, err := briefstore.HideReferences(raw, repoSlug, fg.RepoVisibility)
	if err != nil {
		return nil, err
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
		return nil, err
	}

	cur, err := fg.ReadFile(fr, deskkit.ReadFileInput{File: target, Ref: branch})
	if err != nil && !deskkit.IsForgeNotFound(err) {
		return nil, err
	}
	if err == nil {
		if err := plainFileRead(cur, fr, target, branch, "whether the run is already recorded", false); err != nil {
			return nil, err
		}
		if cur.Exists && !bytes.Equal(cur.Content, raw) {
			return nil, deskkit.Refused("refused: " + target + " already exists on " + branch + " with other bytes, and a record is never edited; run the checks again")
		}
		if cur.Exists {
			ac.successResult = deskkit.ResultNoop
			ac.detail = fmt.Sprintf("noop: %s is already on %s (sha %s)", target, branch, shortSHA(cur.SHA))
			_, _ = fmt.Fprintln(stdout, ac.detail)
			return nil, nil
		}
	}
	if err := evidenceOutboundCheck(repoSlug, target, raw, raw); err != nil {
		return nil, err
	}
	if err := publicRepoGateFn(deskkit.ForgeRepoInfoFetcher{Forge: fg}, owner, name); err != nil {
		return nil, err
	}
	addVisibilityRecheck(ac, owner, name)
	ac.bodyDig = deskkit.Sha256Hex(raw)
	l := &runLanding{fg: fg, fr: fr, ac: ac, root: evidenceRoot, base: branch, target: target, raw: raw, event: e}
	if err := l.verdictWanted(receipt.Binding.Brief, runVerdictWords[e.Run.Verdict]); err != nil {
		return nil, err
	}
	if err := l.judge(); err != nil {
		return nil, err
	}
	return l, nil
}

// land writes the one record.
func (l *runLanding) land(repoSlug string, dryRun bool) error {
	fg, fr, ac, branch, target, raw, e := l.fg, l.fr, l.ac, l.base, l.target, l.raw, l.event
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
	res, err := landWrite(fg, fr, write)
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

// verdictWanted reads the board of the target branch and asks whether the brief, as it stands
// there, takes this verdict.
func (l *runLanding) verdictWanted(brief, verdict string) (err error) {
	if l.board, err = decisionGateBranchBoardFn(l.fg, l.fr, l.root, l.base, l.target); err != nil {
		return err
	}
	may, reason, err := evidenceVerdictAtTip(l.root, l.board, brief, nil, nil, false, verdict, l.ac.options)
	if err != nil {
		return err
	}
	if may == closureNotAccepted {
		return deskkit.Refused("refused: " + brief + " is already verified or done, and only a PASS or a FAIL is recorded on it (" + reason +
			"); report this run to the dispatcher and land nothing")
	}
	return nil
}

// judge asks statusgen about the repository with the record in it, and with what lands in the
// same commit (options.with).
func (l *runLanding) judge() error {
	if err := l.ac.renewCredential(); err != nil {
		return err
	}
	introduced, err := lintDiffFn(l.root, l.target, l.raw, l.ac.options)
	if err != nil {
		return err
	}
	if len(introduced) > 0 {
		return deskkit.Refused(fmt.Sprintf("refused: landing %s would introduce %d new statusgen PROBLEM(s):\n%s",
			l.target, len(introduced), strings.Join(introduced, "\n")))
	}
	if err := l.ac.renewCredential(); err != nil {
		return err
	}
	l.ac.options.judged = &judgement{} // of this set of runs, and of no earlier one
	held, err := decisionGateDiffFn(l.root, l.target, nil, false, l.raw, l.board, l.ac.options)
	if err != nil {
		return err
	}
	if len(held) > 0 {
		return deskkit.Refused("refused: landing " + l.target + " would move a gate: human brief with no human ruling on its decision issue:\n" + strings.Join(held, "\n"))
	}
	return nil
}

// recheckBoard has the write window read the board again.
func (l *runLanding) recheckBoard() {
	l.ac.addRecheck(func() error {
		if now, err := decisionGateBranchBoardFn(l.ac.freshForge, l.fr, l.root, l.base, l.target); err != nil || !sameBoard(now, l.board) {
			return changedSincePrep("the target branch's board", err)
		}
		return nil
	})
}

// recheckGate has the write window ask whether the decision-gate verdict still rests on what it did.
func (l *runLanding) recheckGate() {
	l.ac.addRecheck(func() error {
		if err := decisionGateSameFn(l.root, l.target, nil, false, l.raw, l.board, l.ac.options); err != nil {
			return changedSincePrep(gateBasis, err)
		}
		return nil
	})
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
