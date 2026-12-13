package main

// recordowed.go — "delivered, record owed" (#8008).
//
// `statusgen reconcile --apply` moves a witnessed todo|in-progress row to
// implemented only when the move adds no lint PROBLEM (reconcilehold.go). A
// delivered brief that is risk-gated with no design record (spec/lifecycle-v1.md
// §4.4), or gate: human with no decision issue or no recorded ruling (§4.5), is
// HELD: the row is not written and stays todo. Before this file the board then
// read the row as plain todo, and Next-up offered it as fresh work.
//
// This file names those rows. It is reporting and routing only: it writes no row,
// changes no gate, and a row it names still needs the record the gate asks for
// before anything moves it.
//
// Where the rows come from. Two witnesses, and neither is trusted alone:
//
//  1. the board-honesty walk (boardhonesty.go) already judges the todo rows a
//     recent merge's `Brief:` trailer names, and asks the reconcile's own hold
//     about each; a row it reads as held is a candidate;
//  2. the scheduled reconcile records its held list in the body of its
//     `chore(board): reconcile <date>` commit. The newest such commit's list
//     reaches rows whose merge is older than the walk's history window.
//
// On the board render every candidate is then re-judged NOW by the same decision
// path the reconcile uses (reconcileFlipVerdicts → planReconcileWrites), against
// the current tree. Only a row that path holds today is named. A clean or
// could-not-check verdict names nothing, so a stale commit body can never show a
// row the gate admits. Witness 2 reads only the reconcile's landing path (a
// first-parent commit, or the second parent of a merged board/reconcile PR).
//
// A dispatch read (--next-up, --roadmap) skips the re-judge for a row only
// witness 2 names (applyRecordOwed): it holds the row out of Next-up and routes
// nothing. A merged PR the scheduled reconcile names delivered that row, so it is
// not fresh work even if its record has landed since; the next reconcile writes it.
//
// Routing. Each named row carries what is missing (a design record, a decision
// issue, a ruling on decision issue #N) and the next act with its owner:
//
//   - a missing ruling is the driver's act;
//   - a missing design record is also the driver's act, even when the decision
//     issue already carries a ruling: a record's `ruling:` link corroborates only
//     when the ruling comment itself names the record's DR-<slug> id
//     (spec/registers-v1.md §7.5, condition 5), so the driver posts that comment
//     and the desk then lands `design:` and `ruling:` in one push;
//   - a missing decision issue is the desk's act (file it; the driver then rules);
//   - a witness in doubt (the delivery PR changed only docs or changelog files)
//     is the brief owner's act: confirm the PR delivered the brief at all.
//
// The design-record backfill is on demand (ruling on #5145, option A): a record is
// written only for a held brief that blocks other work. A held row that no live
// brief depends on, and that declares no live `unblocks:` target, is named but
// not routed: its next act reads "held: not blocking (per #5145)".

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// recordOwed is a held row's board entry (Brief.RecordOwed).
type recordOwed struct {
	PR       string   // the delivery PR, "PR #N"
	Missing  []string // "design record", "decision issue", "ruling on decision issue #N"
	NextAct  string   // the act that clears the hold, or the not-blocking reading
	Owner    string   // driver | desk | brief owner | "—" when not routed
	Doubt    string   // why the delivery witness is in doubt; "" when it is not
	Blocking bool     // a live brief depends on this one (#5145 backfill rule)
	// Unjudged marks a dispatch read's hold on a row only the reconcile commit
	// names: held out of Next-up, not re-judged, not routed (applyRecordOwed).
	Unjudged bool
}

// Owners beside ownerDriver (awaiting_bucket.go), the human who rules: the desk
// transcribes and files; the brief owner answers for its own witness.
const (
	roOwnerDesk  = "desk"
	roOwnerBrief = "brief owner"
	roOwnerNone  = "—"
)

// notBlockingAct is the next-act text of a held row no live brief waits on.
const notBlockingAct = "held: not blocking (per #5145)"

// heldCand is one row a witness says the reconcile holds.
type heldCand struct {
	Stream, Num string // the reconcile's key: stream directory and brief number
	PR          int
	Repo        string // "" for this repository
	SHA         string // the merge commit, when known
	Walk        bool   // witness 1: the walk already judged this row (memoized verdict)
}

// reconcileSubjectRe is the scheduled reconcile commit's exact subject.
var reconcileSubjectRe = regexp.MustCompile(`^chore\(board\): reconcile [0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// reconcileHeldRe is one row of the reconcile's held list, as printed by
// printApplied: `  <id>  <from> -> implemented   [PR #N (merged <sha>)]`.
var reconcileHeldRe = regexp.MustCompile(`^  (\S+)\s+(?:todo|in-progress) -> implemented\s+\[PR #([0-9]+)(?: \(merged ([0-9a-f]{7,64})\))?\]\s*$`)

// roSHARe bounds what is passed to git as a revision.
var roSHARe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// parseReconcileHeld reads the held list out of a reconcile commit body. ok is
// false when the body carries no `reconcile --apply:` report at all (a merge
// commit that repeats the subject, say), so the caller keeps looking.
func parseReconcileHeld(body string) (cands []heldCand, ok bool) {
	inHeld := false
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "reconcile --apply:") {
			ok = true
			inHeld = strings.HasPrefix(line, "reconcile --apply: held ")
			continue
		}
		if !inHeld {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			inHeld = false
			continue
		}
		m := reconcileHeldRe.FindStringSubmatch(line)
		if m == nil {
			continue // a "would add:" line, or a row this reader does not know
		}
		stream, num, good := briefStreamNum(m[1])
		n, err := strconv.Atoi(m[2])
		if !good || err != nil || n <= 0 {
			continue
		}
		cands = append(cands, heldCand{Stream: stream, Num: num, PR: n, SHA: m[3]})
	}
	return cands, ok
}

// reconcileHeldFn reads the newest scheduled reconcile's held list under root. A
// variable so a test can supply the list without a commit.
var reconcileHeldFn = latestReconcileHeld

// heldListMemo holds the reconcile commit's held list per root for the life of
// one verdict memo (beginFlipMemo), so the walk's fold and applyRecordOwed read
// it once. Nil outside a memo: every call reads afresh.
var heldListMemo map[string][]heldCand

// reconcileHeld is reconcileHeldFn through heldListMemo.
func reconcileHeld(root string) []heldCand {
	if heldListMemo == nil {
		return reconcileHeldFn(root)
	}
	if c, ok := heldListMemo[root]; ok {
		return c
	}
	c := reconcileHeldFn(root)
	heldListMemo[root] = c
	return c
}

// recordOwedListed maps the reconcile key of every todo|in-progress row the
// newest reconcile commit lists as held to its delivery PR: the witness-2 rows
// the walk folds into its one verdict batch (phantomFindingsWith).
func recordOwedListed(root string, streams []*Stream) map[string]int {
	listed := reconcileHeld(root)
	if len(listed) == 0 {
		return nil
	}
	open := map[string]bool{}
	for _, s := range streams {
		for _, b := range s.Briefs {
			if b.Status == "todo" || b.Status == "in-progress" {
				open[filepath.Base(s.Dir)+"/"+b.Num] = true
			}
		}
	}
	out := map[string]int{}
	for _, c := range listed {
		if k := c.Stream + "/" + c.Num; open[k] {
			if _, dup := out[k]; !dup {
				out[k] = c.PR
			}
		}
	}
	return out
}

// reconcileBranch is the branch the scheduled reconcile lands its commit from.
const reconcileBranch = "board/reconcile"

// latestReconcileHeld returns the held list of the newest scheduled reconcile
// commit on the board's integration line, read through the same first-parent
// window and length-prefixed message read the merge walk uses (mergedPRsFromGit):
// no Git launch of its own.
//
// Only the reconcile's landing path counts: a first-parent commit whose subject
// is the reconcile's, or the second parent of a first-parent `Merge pull request
// #N from <owner>/board/reconcile` merge whose subject is the reconcile's. A
// commit with that subject anywhere else (inside some other branch, say) is not
// read. No .git, a git error, or no such commit: nil, and nothing is named from
// this witness.
func latestReconcileHeld(root string) []heldCand {
	if hasNoGitDir(root) {
		return nil
	}
	window, parents, err := revListParents(root, []string{"--first-parent", "-n", strconv.Itoa(mergedPRLimit)}, "HEAD")
	if err != nil || len(window) == 0 {
		return nil
	}
	msgs, err := commitMessages(root, window)
	if err != nil {
		return nil
	}
	// Each first-parent commit, newest first, and the commit it lands: itself, or
	// a reconcile-branch merge's second parent.
	landed := make([]string, 0, len(window))
	var tips []string
	for _, sha := range window {
		subject, _ := splitCommitMessage(msgs[sha])
		if m := mergeSubjectRe.FindStringSubmatch(subject); m != nil && m[2] == reconcileBranch && len(parents[sha]) == 2 {
			landed = append(landed, parents[sha][1])
			tips = append(tips, parents[sha][1])
			continue
		}
		landed = append(landed, sha)
	}
	if len(tips) > 0 {
		tipMsgs, err := commitMessages(root, tips)
		if err != nil {
			return nil
		}
		for k, v := range tipMsgs {
			msgs[k] = v
		}
	}
	for _, sha := range landed {
		subject, body := splitCommitMessage(msgs[sha])
		if !reconcileSubjectRe.MatchString(subject) {
			continue
		}
		if cands, ok := parseReconcileHeld(body); ok {
			for i := range cands {
				cands[i].SHA = fullWindowSHA(window, cands[i].SHA)
			}
			return cands
		}
	}
	return nil
}

// fullWindowSHA expands the reconcile body's abbreviated merge id to the one
// first-parent commit it prefixes, or "" when none or more than one does (the
// witness-doubt read then claims nothing).
func fullWindowSHA(window []string, short string) string {
	if !roSHARe.MatchString(short) {
		return ""
	}
	found := ""
	for _, sha := range window {
		if strings.HasPrefix(sha, short) {
			if found != "" {
				return ""
			}
			found = sha
		}
	}
	return found
}

// witnessChangedFn lists the files a merge commit changed against its first
// parent. A variable so a test can stub the diff.
var witnessChangedFn = witnessChangedFiles

// witnessChangedFiles is the typed gitcore read of a full commit id (no Git
// launch). A repository profile or selector gitcore does not read in-process
// (gitCoreForCommits's native reason) is an error here, so no doubt is claimed:
// this witness has no native fallback.
func witnessChangedFiles(root, sha string) ([]string, error) {
	if !mergeSHARe.MatchString(sha) {
		return nil, fmt.Errorf("not a full commit id: %q", sha)
	}
	read := gitCoreForCommits(root, sha)
	if read.err != nil {
		return nil, read.err
	}
	if read.native != "" || read.repo == nil {
		return nil, fmt.Errorf("typed read unavailable: %s", read.native)
	}
	parents, err := read.repo.ParentHashes(sha)
	if err != nil {
		return nil, err
	}
	if len(parents) == 0 {
		return nil, fmt.Errorf("%s has no parent", sha)
	}
	return read.repo.DiffNames(parents[0], sha)
}

// docsOnlyChange reports whether every changed path is documentation or a
// changelog fragment: under docs/ or changelog/, or a top-level *.md file. A
// *.md file deeper in the tree (a SKILL.md, a references/*.md prompt) is not
// documentation: it can change behaviour. An empty list is not docs-only:
// nothing was read.
func docsOnlyChange(files []string) bool {
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		topMD := !strings.Contains(f, "/") && strings.HasSuffix(f, ".md")
		if !strings.HasPrefix(f, "docs/") && !strings.HasPrefix(f, "changelog/") && !topMD {
			return false
		}
	}
	return true
}

// witnessDoubt is why the delivery PR may not be the brief's delivery, or "".
func witnessDoubt(root string, c heldCand) string {
	if c.Repo != "" || c.SHA == "" {
		return ""
	}
	files, err := witnessChangedFn(root, c.SHA)
	if err != nil || !docsOnlyChange(files) {
		return "" // could not read the diff: no doubt is claimed either way
	}
	return fmt.Sprintf("PR #%d changed only docs or changelog files", c.PR)
}

// applyRecordOwed sets Brief.RecordOwed on every todo|in-progress row the
// reconcile would flip but holds. merged/mergedErr are the walk's merge history
// (witness 1); the newest reconcile commit is witness 2. Called from
// applyPhantomHolds, so STATUS.md, --next-up and --roadmap hold the same rows.
//
// dispatchRead (--next-up, --roadmap) does not re-judge a witness-2-only row:
// that re-judge is a whole reconcile hold evaluation, minutes on a large board,
// and a dispatch read needs only the exclusion. The row is still held out of
// Next-up — a merged PR the scheduled reconcile names delivered it, so it is
// not fresh work whatever its record says — and marked Unjudged. The board
// render re-judges it and names only what the gate holds today.
func applyRecordOwed(root string, streams []*Stream, merged []mergedPR, mergedErr error, dispatchRead bool) {
	type rowRef struct {
		s *Stream
		i int
	}
	rows := map[string]rowRef{} // reconcile key "<stream dir>/<num>" → row
	for _, s := range streams {
		for i, b := range s.Briefs {
			if b.Status != "todo" && b.Status != "in-progress" {
				continue
			}
			rows[filepath.Base(s.Dir)+"/"+b.Num] = rowRef{s, i}
		}
	}
	cands := map[string]heldCand{}
	add := func(c heldCand) {
		k := c.Stream + "/" + c.Num
		if _, ok := rows[k]; !ok {
			return
		}
		if _, dup := cands[k]; !dup {
			cands[k] = c
		}
	}
	// Witness 1: rows the walk already reads as held, with the merge it found.
	if mergedErr == nil {
		for k, r := range rows {
			b := r.s.Briefs[r.i]
			if b.PhantomFlip != phantomFlipHeld {
				continue
			}
			id := r.s.Name + "/" + b.Num
			for _, pr := range merged {
				if pr.deliveryOf(id) == mergeDelivered {
					stream, num, _ := strings.Cut(k, "/")
					add(heldCand{Stream: stream, Num: num, PR: pr.Number, Repo: pr.Repo, SHA: pr.SHA, Walk: true})
					break
				}
			}
		}
	}
	// Witness 2: the scheduled reconcile's own held list.
	for _, c := range reconcileHeld(root) {
		add(c)
	}
	if len(cands) == 0 {
		return
	}
	ids, prs := map[string]string{}, map[string]int{}
	for k, c := range cands {
		if dispatchRead && !c.Walk {
			continue
		}
		ids[k], prs[k] = k, c.PR
	}
	verdicts := reconcileFlipVerdicts(root, ids, prs)
	rev, status := buildRevDeps(streams)
	keys := make([]string, 0, len(cands))
	for k := range cands {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c, r := cands[k], rows[k]
		b := &r.s.Briefs[r.i]
		id := r.s.Name + "/" + b.Num
		v, judged := verdicts[k]
		if !judged {
			b.RecordOwed = &recordOwed{PR: fmt.Sprintf("PR #%d", c.PR), Owner: roOwnerNone, Unjudged: true,
				NextAct: "held out of dispatch on the scheduled reconcile's held list; the board render routes it"}
			continue
		}
		if v.State() != phantomFlipHeld {
			continue // admitted now, or could-not-check: no conclusion drawn
		}
		var bf *BriefFile
		if p := briefPathFor(r.s, b.Num); p != "" {
			if parsed, ok, err := parseBriefFile(p); err == nil && ok {
				bf = parsed
			}
		}
		pr := fmt.Sprintf("PR #%d", c.PR)
		if c.Repo != "" {
			pr = fmt.Sprintf("PR %s#%d", c.Repo, c.PR)
		}
		unblocks := b.Unblocks
		if bf != nil {
			unblocks = append(append([]string(nil), unblocks...), bf.Unblocks...)
		}
		b.RecordOwed = classifyRecordOwed(id, pr, v.Problems, bf,
			witnessDoubt(root, c), liveDependents(rev, status, id, unblocks))
	}
}

// briefPathFor is the brief file of row num in s, or "".
func briefPathFor(s *Stream, num string) string {
	for _, p := range briefFilePaths(s) {
		if _, n, ok := expectedBriefID(p); ok && n == num {
			return p
		}
	}
	return ""
}

// liveDependents reports whether a brief that is not done waits on id: one
// whose `depends:` names it, or one its own `unblocks:` names.
func liveDependents(rev map[string][]string, status map[string]string, id string, unblocks []string) bool {
	live := func(dep string) bool {
		st, ok := status[dep]
		return ok && dep != id && st != "done" && !isWithdrawn(st)
	}
	for _, d := range rev[id] {
		if live(d) {
			return true
		}
	}
	for _, u := range unblocks {
		if live(u) {
			return true
		}
	}
	return false
}

// heldMissing reads which records the hold's PROBLEM lines ask for.
func heldMissing(problems []string) (design, issue, ruling bool) {
	for _, p := range problems {
		switch {
		case strings.Contains(p, "has no design: record"),
			strings.Contains(p, "is not a valid design-decision reference"),
			strings.Contains(p, "a dangling design reference"):
			design = true
		case strings.Contains(p, "no decision issue is recorded"):
			issue = true
		case strings.Contains(p, "has no recorded ruling"):
			ruling = true
		}
	}
	return design, issue, ruling
}

// heldIssueRe reads the decision issue a §4.5 PROBLEM names.
var heldIssueRe = regexp.MustCompile(`decision issue #([0-9]+) has no recorded ruling`)

// heldIssueNum is the decision issue the hold's own PROBLEM names, or 0.
func heldIssueNum(problems []string) int {
	for _, p := range problems {
		if m := heldIssueRe.FindStringSubmatch(p); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				return n
			}
		}
	}
	return 0
}

// suggestedDR is the record id the routing text names: the brief's own
// `design:` value when it has one, else DR-<stream>-<NN> when that is a valid
// slug, else the placeholder DR-<slug>.
func suggestedDR(id string, bf *BriefFile) string {
	if bf != nil && designRefRe.MatchString(bf.Design) {
		return bf.Design
	}
	if dr := "DR-" + strings.ReplaceAll(id, "/", "-"); designRefRe.MatchString(dr) {
		return dr
	}
	return "DR-<slug>"
}

// classifyRecordOwed builds a held row's entry from the hold's problems, the
// brief's frontmatter (bf may be nil), the witness doubt and the #5145 blocking
// reading. The order: not blocking (#5145: named, not routed), witness doubt
// (brief owner), no decision issue (desk), unruled decision issue (driver),
// design record only (driver, then desk), anything else (brief owner).
func classifyRecordOwed(id, pr string, problems []string, bf *BriefFile, doubt string, blocking bool) *recordOwed {
	design, noIssue, noRuling := heldMissing(problems)
	issueNum := heldIssueNum(problems)
	if issueNum == 0 && bf != nil {
		issueNum = bf.DecisionIssue
	}
	issueRef := "the decision issue"
	if issueNum > 0 {
		issueRef = fmt.Sprintf("#%d", issueNum)
	}
	ro := &recordOwed{PR: pr, Doubt: doubt, Blocking: blocking}
	if design {
		ro.Missing = append(ro.Missing, "design record")
	}
	if noIssue {
		ro.Missing = append(ro.Missing, "decision issue")
	}
	if noRuling {
		ro.Missing = append(ro.Missing, "ruling on decision issue "+issueRef)
	}
	dr := suggestedDR(id, bf)
	switch {
	case !blocking:
		ro.Owner, ro.NextAct = roOwnerNone, notBlockingAct
	case doubt != "":
		ro.Owner = roOwnerBrief
		ro.NextAct = fmt.Sprintf("confirm %s delivered %s (%s), or record what did", pr, id, doubt)
	case noIssue:
		ro.Owner = roOwnerDesk
		ro.NextAct = fmt.Sprintf("file the decision issue for %s and record it in decision-issue:; the driver then rules", id)
		if design {
			ro.NextAct += fmt.Sprintf(" in a comment naming %s", dr)
		}
	case noRuling && design:
		ro.Owner = ownerDriver
		ro.NextAct = fmt.Sprintf("rule on %s in one comment naming %s and %s; the desk then lands the record, design: and ruling: in one push", issueRef, id, dr)
	case noRuling:
		ro.Owner = ownerDriver
		ro.NextAct = fmt.Sprintf("rule on %s in a comment naming %s; the desk then links it in ruling:", issueRef, id)
	case design && issueNum == 0:
		// No decision issue is on record to comment on: filing one comes first.
		ro.Owner = roOwnerDesk
		ro.NextAct = fmt.Sprintf("file the decision issue for %s and record it in decision-issue:; the driver then rules in a comment naming %s", id, dr)
	case design:
		ro.Owner = ownerDriver
		ro.NextAct = fmt.Sprintf("post a comment on %s naming %s (registers-v1 §7.5 condition 5: a ruling that names only the brief does not corroborate the record); the desk then lands design: and ruling: in one push", issueRef, dr)
	default:
		ro.Owner = roOwnerBrief
		ro.NextAct = "clear the hold's lint PROBLEM: " + strings.Join(problems, "; ")
	}
	return ro
}

// recordOwedRows lists every named row in board order, for the board section.
func recordOwedRows(streams []*Stream) (ids []string, rows []*recordOwed, status []string) {
	for _, s := range streams {
		for _, b := range s.Briefs {
			if b.RecordOwed != nil {
				ids = append(ids, s.Name+"/"+b.Num)
				rows = append(rows, b.RecordOwed)
				status = append(status, b.Status)
			}
		}
	}
	return ids, rows, status
}

// recordOwedSection renders `## Delivered, record owed`, or "" when no row is
// named (a board with none stays byte-identical).
func recordOwedSection(streams []*Stream) string {
	ids, rows, status := recordOwedRows(streams)
	if len(ids) == 0 {
		return ""
	}
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	w("")
	w("## Delivered, record owed (%d)", len(ids))
	w("")
	w("_A merged PR delivered each row, but the reconcile holds it: writing it to `implemented` would add a lint PROBLEM " +
		"(spec/lifecycle-v1.md §4.4 design record, §4.5 decision issue and ruling). The row is not written and is held out of " +
		"Next-up. This section reports and routes; it changes no gate. A row no live brief waits on is named but not routed " +
		"(records are back-filled on demand, per #5145)._")
	w("")
	w("| Brief | Row | Delivery PR | Missing | Next act | Owner |")
	w("|---|---|---|---|---|---|")
	for i, id := range ids {
		r := rows[i]
		pr := r.PR
		if r.Doubt != "" {
			pr += " (witness in doubt: " + r.Doubt + ")"
		}
		missing := strings.Join(r.Missing, "; ")
		if missing == "" {
			missing = "—"
		}
		w("| %s | %s | %s | %s | %s | %s |", id, status[i], tableCell(pr), tableCell(missing), tableCell(r.NextAct), r.Owner)
	}
	return b.String()
}
