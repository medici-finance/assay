package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// batch.go — the finished runs of one round in ONE draft change with ONE commit.
//
// Every run passes what a single --run-record landing passes (prepareRunRecord), in its own
// verifier home, and then all of them are judged together. A run that is refused is named and
// left out; the rest land. It is one commit because the verify desk reads the attestation of a
// run that is not merged yet from the message of the change's head commit.

const (
	batchPrefix  = "verify-desk/batch-"
	batchDefault = "15m/10" // window/cap, when the roster sets no ASSAY_EVIDENCE_BATCH
	batchBase    = "main"

	batchUsage = `deskevidence batch — land the finished runs of one round as ONE draft change.

  deskevidence batch <owner/repo> --manifest <file> [--dry-run] [--acceptance-forge]
  deskevidence batch <owner/repo> --drop <stream>/<NN> --branch ` + batchPrefix + `<id> [--dry-run]

The manifest is a JSON list of {"run_record": "<absolute file>", "root": "<verifier home>"}. Each
entry passes every check of --run-record and is then judged with the others. An entry that is
refused, could not be checked or has to wait is printed with its reason and left out; the rest
land in one commit on a new branch ` + batchPrefix + `<window>. A branch that is already there is
never written again: run the same manifest in the next window, and what landed is named as such.
The roster key ASSAY_EVIDENCE_BATCH sets <window>/<cap>; without it, ` + batchDefault + `.

--drop takes one entry out of a batch that is still a draft; the other files stay as they are.
On GitLab it is refused: close the change instead.

Exit: 0 at least one entry landed, or all of them had · 5 every entry refused · 6 none landed and
one could not be checked. Other codes as for deskevidence.`
)

type batchEntry struct {
	RunRecord string `json:"run_record"`
	Root      string `json:"root"`
}

func cmdBatch(args []string, ac *auditCtx) error {
	if len(args) == 0 {
		return deskkit.Refused(batchUsage)
	}
	repoSlug := args[0]
	ac.repo, ac.options.repo, ac.draftRoute = repoSlug, repoSlug, true
	owner, name, ok := splitRepo(repoSlug)
	if !ok || !deskkit.IsAllowedRepo(repoSlug) {
		return deskkit.Refused("refused: " + repoSlug + " is not in the desk-tools repo set")
	}
	fs := flag.NewFlagSet("batch", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	manifest := fs.String("manifest", "", "JSON list of the runs to land")
	drop := fs.String("drop", "", "the <stream>/<NN> whose record leaves the batch")
	branch := fs.String("branch", "", "with --drop: the branch of the batch")
	dryRun := fs.Bool("dry-run", false, "check everything and print the plan; write nothing")
	err := fs.Parse(args[1:])
	if deskkit.IsHelpRequest(err) {
		_, _ = fmt.Fprintln(stderr, batchUsage)
		return deskkit.ErrHelpRequested
	}
	if err != nil || fs.NArg() > 0 || (*manifest == "") == (*drop == "") || (*drop == "") != (*branch == "") {
		return deskkit.Refused(batchUsage)
	}
	cred, err := mintTokenFn(repoSlug)
	if err != nil {
		return err
	}
	if *drop != "" && cred.Resolution.Kind == deskkit.ForgeGitLab {
		return deskkit.Refused("refused: --drop needs a removal that is pinned to the head, which GitLab does not offer; close the change; a run whose home still stands can land in the next window, any other is made again")
	}
	fg, fr, err := forgeForFn(owner, name)
	if err != nil {
		return err
	}
	if *drop != "" {
		return dropFromBatch(fg, fr, repoSlug, *drop, *branch, *dryRun, ac)
	}
	entries, err := readManifest(*manifest)
	if err != nil {
		return err
	}
	return landBatch(fg, fr, repoSlug, owner, name, entries, *dryRun, ac)
}

func readManifest(file string) ([]batchEntry, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read --manifest "+file, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var entries []batchEntry
	if err := dec.Decode(&entries); err != nil || dec.More() || len(entries) == 0 {
		return nil, deskkit.Refused(fmt.Sprintf(`refused: --manifest %s is not a JSON list of {"run_record", "root"} (%v)`, file, err))
	}
	return entries, nil
}

// batchLimits are the length of a window and the most entries of one batch.
func batchLimits() (time.Duration, int, error) {
	set := firstOf(deskkit.EffectiveConfig().EvidenceBatch, batchDefault)
	length, number, _ := strings.Cut(set, "/")
	window, err := time.ParseDuration(length)
	limit, nerr := strconv.Atoi(number)
	if err != nil || nerr != nil || window < time.Minute || limit < 1 {
		return 0, 0, deskkit.Refused("refused: " + deskkit.EnvEvidenceBatch + "=" + set + " is not <window>/<cap>, such as " + batchDefault)
	}
	return window, limit, nil
}

func landBatch(fg deskkit.Forge, fr deskkit.ForgeRepo, repoSlug, owner, name string, entries []batchEntry, dryRun bool, ac *auditCtx) error {
	window, limit, err := batchLimits()
	if err != nil {
		return err
	}
	start := nowFn().UTC().Truncate(window)
	id := start.Format("20060102T1504Z")
	branch, next := batchPrefix+id, start.Add(window).Format("15:04Z")
	if err := batchUnused(fg, fr, branch, next); err != nil {
		return err
	}
	inOpen, err := openRecords(fg, fr)
	if err != nil {
		return err
	}

	var out []string
	refused, unchecked := 0, 0
	leave := func(state, what, why string) {
		out = append(out, state+" "+what+": "+why)
		_, _ = fmt.Fprintln(stdout, out[len(out)-1])
	}
	fail := func(what string, err error) {
		if deskkit.IsRefused(err) {
			refused++
			leave("refused", what, err.Error())
		} else {
			unchecked++
			leave("could-not-check", what, err.Error())
		}
	}
	defer func() {
		if len(out) > 0 {
			ac.detail = strings.TrimSpace(ac.detail + " left out: " + strings.Join(out, "; "))
		}
	}()

	ac.reads = newBoardReads()
	ac.reads.tips = map[string]*deskkit.RepoCommit{}
	var runs []*runLanding
	about := map[fact.ID]bool{}
	for _, e := range entries {
		if len(runs) == limit {
			leave("deferred", e.RunRecord, fmt.Sprintf("the batch holds its %d entries; land it in the window from %s", limit, next))
			continue
		}
		l, what, err := prepareEntry(e, repoSlug, owner, name, ac)
		switch {
		case err != nil:
			fail(what, err)
		case l == nil:
			leave("already landed", what, "it is on "+batchBase)
		case inOpen(l) > 0:
			leave("already landed", what, fmt.Sprintf("open change #%d carries it", inOpen(l)))
		case about[l.event.Brief]:
			leave("deferred", what, "one batch holds one run of a brief; land it in the window from "+next)
		default:
			about[l.event.Brief] = true
			runs = append(runs, l)
		}
		if len(runs) == 0 {
			// Nothing in the batch rests on where the branch stood yet, and it may have moved
			// while this entry was judged: the next one asks again.
			clear(ac.reads.tips)
		}
	}
	ac.reads.tips = nil
	newestLast(runs)
	runs = judgeTogether(runs, func(l *runLanding, err error) {
		fail(l.target, &deskkit.DeskError{Code: deskkit.ExitCodeOf(err), Msg: "it passes alone, but not together with the entries before it", Err: err})
	})
	switch {
	case len(runs) > 0:
	case unchecked > 0:
		return deskkit.Unverifiable("no entry landed, and at least one could not be checked", nil)
	case refused > 0:
		return deskkit.Refused("refused: no entry of the batch landed; nothing was written")
	default:
		ac.successResult = deskkit.ResultNoop
		return nil
	}

	suffix, err := deskkit.OnBehalfOfCommitSuffix("", repoSlug)
	if err != nil {
		return err
	}
	in := deskkit.WriteFileInput{File: runs[0].target, Content: runs[0].raw, Branch: branch, StartBranch: batchBase, ExpectAbsent: true}
	var blocks []string
	for i, l := range runs {
		blocks = append(blocks, fmt.Sprintf("%s — brief %s: %s, %d checks\n%s", l.target, l.event.Brief,
			runWord(l.event.Run.Outcome()), len(l.event.Run.Checks), l.ac.attestationRecord()))
		if i > 0 {
			in.Companions = append(in.Companions, deskkit.CompanionFile{File: l.target, Content: l.raw})
		}
		l.recheckBoard()
	}
	runs[len(runs)-1].recheckGate() // it is judged with all the others beside it
	for _, l := range runs {
		ac.addRecheck(l.recheckAll)
	}
	ac.addRecheck(func() error { return batchUnused(runs[0].ac.freshForge, fr, branch, next) })
	ac.batch = fmt.Sprintf("batch %s (%d runs)", id, len(runs))
	ac.attestation = strings.Join(append(blocks, "Verify-Batch: "+id), "\n\n")
	ac.bodyDig = deskkit.Sha256Hex([]byte(ac.attestation))
	in.Message = "Evidence: " + ac.batch + ac.attestationTrailer() + suffix
	if dryRun {
		ac.successResult = deskkit.ResultNoop
		ac.detail = "dry-run: would land " + ac.batch + " on " + branch + "."
		_, err := fmt.Fprintf(stdout, "dry-run plan: one commit on %s cut from %s, then a draft change:\n%s\n", branch, batchBase, ac.attestation)
		return err
	}
	if err := ac.enterWriteWindow(toolName, repoSlug, 0); err != nil {
		return err
	}
	if err := landAsDraft(runs[0].fg, fr, repoSlug, in, "The records of the runs below, each judged alone and all of them together", "", ac); err != nil {
		return deskkit.Unverifiable("the batch is not confirmed as landed; look at "+branch+" before you run the manifest again in the window from "+next, err)
	}
	for _, l := range runs {
		_, _ = fmt.Fprintln(stdout, "landed "+l.target)
	}
	return nil
}

// batchUnused refuses a window whose branch or change is already there: a reviewer may have
// looked at it, so nothing is added to it.
func batchUnused(fg deskkit.Forge, fr deskkit.ForgeRepo, branch, next string) error {
	changes, err := deskkit.ChangesOnBranch(fg, fr, branch)
	if err != nil {
		return deskkit.Unverifiable("could-not-check: cannot read whether "+branch+" already has a change", err)
	}
	if len(changes) > 0 {
		return deskkit.Refused(fmt.Sprintf("refused: %s is change #%d already, and nothing is added to a batch; run the same manifest in the window from %s",
			branch, changes[0].Number, next))
	}
	there, err := fg.RefExists(fr, "heads/"+branch)
	if err != nil {
		return deskkit.Unverifiable("could-not-check: cannot read whether "+branch+" exists", err)
	}
	if there {
		return deskkit.Refused("refused: " + branch + " exists without a change, left by a landing that broke off; run the same manifest in the window from " + next)
	}
	return nil
}

// openRecords says which open change already carries a run, alone or in a batch; 0 for none.
func openRecords(fg deskkit.Forge, fr deskkit.ForgeRepo) (func(*runLanding) int, error) {
	list, err := fg.ListChanges(fr, deskkit.ChangeStates{Open: true})
	if err != nil || list == nil || list.Incomplete {
		return nil, deskkit.Unverifiable("could-not-check: the open changes were not read to their end, so a run could land twice", err)
	}
	heads, files := map[string]int{}, map[string]int{}
	for _, c := range list.Changes {
		if c.CrossRepo == deskkit.CrossRepoFork || !deskkit.SameActor(c.Author.Login, deskkit.RoleAppLoginOrEmpty("verifier")) {
			continue // only the verifier lands runs, and "already landed" releases a home
		}
		heads[c.HeadRef] = c.Number
		if !strings.HasPrefix(c.HeadRef, batchPrefix) {
			continue
		}
		changed, err := fg.ListChangedFiles(fr, c.Number)
		if err != nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("could-not-check: cannot read what the open batch #%d holds", c.Number), err)
		}
		for _, f := range changed {
			files[f.Filename] = c.Number
		}
	}
	return func(l *runLanding) int { return max(files[l.target], heads[sideBranchFor(l.target, l.raw)]) }, nil
}

// prepareEntry checks one entry as its own landing would be. The locks it takes stay with the
// run of the tool, and what names it is its place in the repository once that is known.
func prepareEntry(e batchEntry, repoSlug, owner, name string, ac *auditCtx) (l *runLanding, what string, err error) {
	own := &auditCtx{verb: ac.verb, repo: repoSlug, options: ac.options, draftRoute: true, prepKeys: ac.prepKeys, lockWaited: ac.lockWaited, reads: ac.reads}
	defer func() {
		ac.prep, ac.prepKeys, ac.lockWaited = append(ac.prep, own.prep...), own.prepKeys, own.lockWaited
	}()
	if e.Root == "" {
		return nil, e.RunRecord, deskkit.Refused("refused: the entry names no root, the verifier home it was run in")
	}
	if err := own.enterRoot(e.Root); err != nil {
		return nil, e.RunRecord, err
	}
	l, err = prepareRunRecord(e.RunRecord, repoSlug, owner, name, batchBase, e.Root, own)
	return l, firstOf(own.file, e.RunRecord), err
}

// newestLast puts the runs in the order of their homes. They are judged together in the home of the
// last one, and an older home takes the commit that a newer run names for one that has not landed.
func newestLast(runs []*runLanding) {
	at := map[*runLanding]int64{}
	for _, l := range runs {
		at[l] = headTime(l.root)
	}
	slices.SortStableFunc(runs, func(a, b *runLanding) int { return cmp.Compare(at[a], at[b]) })
}

// headTime is the committer time of the commit a home stands on; one that cannot be read counts as
// the oldest, so that home does not judge.
func headTime(root string) int64 {
	repo, err := gitcore.Open(root)
	if err != nil {
		return 0
	}
	id, err := repo.HeadID()
	if err != nil {
		return 0
	}
	raw, err := repo.RawCommit(id)
	if err != nil {
		return 0
	}
	header, _, _ := strings.Cut(string(raw), "\n\n")
	_, line, _ := strings.Cut(header, "\ncommitter ")
	line, _, _ = strings.Cut(line, "\n")
	line = line[strings.LastIndex(line, ">")+1:] // "name <mail> seconds zone"; a name may hold a ">" too
	stamp, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	at, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return 0
	}
	return at
}

// judgeTogether judges the runs as the one commit they become. If that fails they are added one
// by one, and one that fails beside those before it is left out.
func judgeTogether(runs []*runLanding, leave func(*runLanding, error)) []*runLanding {
	if len(runs) < 2 || judgeLast(runs) == nil {
		return runs
	}
	kept := runs[:1:1]
	for _, l := range runs[1:] {
		if err := judgeLast(append(kept[:len(kept):len(kept)], l)); err != nil {
			leave(l, err)
			continue
		}
		kept = append(kept, l)
	}
	return kept
}

// judgeLast judges the last run with the others in the same commit.
func judgeLast(runs []*runLanding) error {
	last := runs[len(runs)-1]
	last.ac.options.with = nil
	for _, l := range runs[:len(runs)-1] {
		last.ac.options.with = append(last.ac.options.with, boardEdit{Path: l.target, Content: l.raw})
	}
	return last.judge()
}

// recheckAll makes this run's rechecks in the write window of the batch.
func (l *runLanding) recheckAll() error {
	if err := l.ac.renewCredential(); err != nil {
		return err
	}
	for _, check := range l.ac.rechecks {
		if err := check(); err != nil {
			return &deskkit.DeskError{Code: deskkit.ExitCodeOf(err), Msg: "nothing of the batch was written, because of " + l.target, Err: err}
		}
	}
	return nil
}

// dropFromBatch removes one record from a batch that is still a draft, pinned to the head it
// read. The new head carries the attestations of the entries that stay, and has no review.
func dropFromBatch(fg deskkit.Forge, fr deskkit.ForgeRepo, repoSlug, brief, branch string, dryRun bool, ac *auditCtx) error {
	if !strings.HasPrefix(branch, batchPrefix) {
		return deskkit.Refused("refused: " + branch + " is not the branch of a batch (" + batchPrefix + "…)")
	}
	open, err := fg.OpenChangeForBranch(fr, branch)
	if err != nil {
		return err
	}
	if open == nil {
		return deskkit.Refused("refused: no change is open on " + branch)
	}
	pr, err := fg.GetPullRequest(fr, open.Number)
	if err != nil {
		return err
	}
	if !pr.Draft || !deskkit.SameActor(pr.Author.Login, deskkit.RoleAppLoginOrEmpty("verifier")) {
		return deskkit.Refused(fmt.Sprintf("refused: change #%d is not a draft of the verifier", pr.Number))
	}
	files, err := fg.ListChangedFiles(fr, pr.Number)
	if err != nil {
		return err
	}
	target := ""
	for _, f := range files {
		if id, ok := briefstore.RecordOf(f.Filename); ok && string(id) == brief {
			target = f.Filename
		}
	}
	switch {
	case target == "":
		return deskkit.Refused(fmt.Sprintf("refused: change #%d holds no record of %s", pr.Number, brief))
	case len(files) == 1:
		return deskkit.Refused(fmt.Sprintf("refused: %s is the last entry of change #%d; close the change", brief, pr.Number))
	}
	ac.file = target
	head, err := fg.GetCommit(fr, pr.HeadSHA)
	if err != nil {
		return err
	}
	// The new head repeats what this one says, so only the verifier may have made it.
	if _, err := checkWriteAttribution(fg, fr, &deskkit.WriteFileResult{CommitSHA: deskkit.CommitSHA(pr.HeadSHA)}); err != nil {
		return deskkit.Unverifiable(fmt.Sprintf("the head of change #%d is not known to be a commit of the verifier; close it; a run whose home still stands can land in the next window, any other is made again", pr.Number), err)
	}
	var blocks []string // of the entries that stay
	for _, p := range strings.Split(head.Message, "\n\n") {
		if _, record := briefstore.RecordOf(strings.SplitN(p, " ", 2)[0]); record && !strings.HasPrefix(p, target+" ") {
			blocks = append(blocks, p)
		}
	}
	if len(blocks) != len(files)-1 {
		return deskkit.Unverifiable(fmt.Sprintf("the head of change #%d does not carry the attestation of every entry; close it and land the others again", pr.Number), nil)
	}
	held, err := fg.ReadFile(fr, deskkit.ReadFileInput{File: target, Ref: pr.HeadSHA})
	if err != nil {
		return err
	}
	suffix, err := deskkit.OnBehalfOfCommitSuffix("", repoSlug)
	if err != nil {
		return err
	}
	ac.attestation = strings.Join(append(blocks, "Verify-Batch: "+strings.TrimPrefix(branch, batchPrefix)), "\n\n")
	ac.detail = fmt.Sprintf("dropped %s from change #%d", target, pr.Number)
	if dryRun {
		ac.successResult, ac.detail = deskkit.ResultNoop, "dry-run: would have "+ac.detail
		_, err := fmt.Fprintln(stdout, ac.detail)
		return err
	}
	if err := ac.enterWriteWindow(toolName, repoSlug, pr.Number); err != nil {
		return err
	}
	// The text goes first: if the removal then fails, the same command does the rest.
	var text []string
	for _, p := range strings.Split(strings.ReplaceAll(pr.Body, "\r\n", "\n"), "\n\n") {
		if !strings.HasPrefix(p, target+" ") {
			text = append(text, p)
		}
	}
	if err := fg.EditChange(fr, pr.Number, deskkit.EditChangeInput{Body: strings.Join(text, "\n\n")}); err != nil {
		return err
	}
	res, err := landWrite(fg, fr, deskkit.WriteFileInput{File: target, Branch: branch, Delete: true, ExpectedSHA: held.SHA, ExpectedHead: pr.HeadSHA,
		Message: "Evidence: drop the run of " + brief + ac.attestationTrailer() + suffix})
	if err != nil {
		return err
	}
	if _, err := checkWriteAttribution(fg, fr, res); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stdout, ac.detail+"; it needs a review at its new head")
	return nil
}
