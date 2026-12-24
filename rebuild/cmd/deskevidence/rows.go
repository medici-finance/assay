package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/evidence"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
	"github.com/medici-finance/assay/rebuild/internal/scan"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// evidence lands a file of a stream: a brief with new Evidence, a fragment for one, or a row of the stream's README.
func (l *landing) evidence(f *flags) error {
	if f.evidence == "" {
		return kit.Refused("--evidence-file is required")
	}
	for _, p := range []string{f.evidence, f.brief} {
		if p != "" && path.Base(p) == "STATUS.md" {
			return kit.Refused("refused: " + p + " is generated — main's CI is its single writer; regenerate locally, never commit it")
		}
		if clean := path.Clean(p); path.Dir(clean) == "docs/streams" && strings.HasSuffix(clean, ".jsonl") {
			return kit.Refused("refused: " + p + " is a shared appended docs/streams/*.jsonl log — #882 retired that class (concurrent writers must " +
				"not reopen it); verify outcomes now land one file per record under " + outcome.Dir + "/, via --outcome-record")
		}
	}
	c, fragment := update{path: f.evidence}, f.brief != ""
	if fragment {
		c.path = f.brief
	}
	if strings.HasPrefix(path.Clean(c.path), outcome.Dir+"/") {
		return kit.Refused("refused: " + c.path + " is under " + outcome.Dir + "/, which --evidence-file does not write — land a verify-outcome record " +
			"with --outcome-record <local-file>, which checks the record and derives its path")
	}
	if err := l.admit(c.path); err != nil {
		return err
	}
	root := l.receipt.EvidenceRoot(l.root)
	if l.receipt.Binding.Version == 2 && trim(root) == "" {
		return kit.Unverifiable("admission supplied no Evidence read root", nil)
	}
	if err := l.prepare(root); err != nil {
		return err
	}
	local, err := l.readEvidence(f, root)
	if err != nil {
		return err
	}
	if len(local) > maxEvidence {
		return kit.Refusedf("refused: evidence file exceeds %d bytes (%d)", maxEvidence, len(local))
	}
	if !strings.HasPrefix(path.Clean(c.path), "docs/streams/") {
		return kit.Refused("refused: target path " + c.path + " resolves outside docs/streams/ — deskevidence only writes under that tree")
	}
	home := orHere(root)
	reads := captureReads(local, home)
	if err := l.checkIdentity(); err != nil {
		return err
	}
	sha, err := l.readTarget(&c, fragment)
	if err != nil {
		return err
	}
	stamped, present, err := l.compose(&c, local, fragment)
	if err != nil {
		return err
	}
	rows, err := scopeRows(&c, f, fragment)
	if err != nil {
		return err
	}
	if present {
		l.noop = true
		return l.say(fmt.Sprintf("noop: Evidence block already present in %s on %s (sha %s)", c.path, l.branch, short(sha)))
	}
	if own := isBrief(c.path) || path.Clean(c.path) == l.receipt.Binding.Brief; !fragment && c.exists && own && !verifier.SameOutsideEvidence(c.old, c.new) {
		return kit.Refused("refused: the local copy of " + c.path + " differs from the target branch's outside ## Evidence, so landing the whole file " +
			"would overwrite that text — land only the new rows with --brief-path " + c.path + " --evidence-file <fragment>; if the brief changed " +
			"after this run was admitted, the run needs a new admission")
	}
	if err := l.receipt.CheckContent(c.path, c.new, rows); err != nil {
		return err
	}
	if err := l.scanAdded(c, local); err != nil {
		return err
	}
	if err := l.checkVisibility(); err != nil {
		return err
	}
	l.digest = kit.Sha256Hex(c.new)
	if c.exists && bytes.Equal(c.old, c.new) {
		l.noop = true
		return l.say("noop: " + c.path + " already has this content on " + l.branch)
	}
	if was, is := rowCount(c.old), rowCount(c.new); (f.appendOnly || strings.HasSuffix(c.path, ".jsonl")) && !f.shrink && c.exists && is < was {
		return kit.Refusedf("refused: %s is append-only and this commit would SHRINK it from %d to %d rows (%d fewer) — almost always a stale-cwd or "+
			"wrong-file mistake, not an intended edit; pass --root <checkout> so --evidence-file resolves against the right worktree, or "+
			"--allow-shrink to override when the reduction is intended", c.path, was, is, was-is)
	}
	companions, err := reads.pair(c)
	if err != nil {
		return err
	}
	tree, err := l.landed(root, c)
	if err != nil {
		return err
	}
	defer tree.remove()
	if err := l.judge(home, tree, c); err != nil {
		return err
	}
	delta := rowDelta(c.old, c.new)
	if l.dry {
		return l.planEvidence(c, delta, stamped, companions)
	}
	if err := l.open(); err != nil {
		return err
	}
	signed, err := onBehalfOf(l.slug)
	if err != nil {
		return err
	}
	in := forge.WriteFileInput{File: c.path, Branch: l.branch, ExpectedHead: tree.head, Content: c.new, Companions: companions, AllowShrink: f.shrink,
		AppendOnly: f.appendOnly || strings.HasSuffix(c.path, ".jsonl"), Message: "Evidence: verification row for " + c.path + l.trailer() + signed}
	if len(rows) > 0 {
		if in.ExpectedSHA, err = l.at.sameRows(l.branch, c, rows); err != nil {
			return err
		}
	}
	if err := capableOf(c.new, c.path); err != nil {
		return err
	}
	return l.deliver(delivery{in: in, what: "Verification Evidence row for `" + c.path + "`", delta: delta})
}

// readEvidence reads the local file: below the root, or a fragment outside it.
func (l *landing) readEvidence(f *flags, root string) ([]byte, error) {
	file, abs := f.evidence, filepath.IsAbs(f.evidence)
	if l.root != "" {
		if fi, err := os.Stat(l.root); err != nil || !fi.IsDir() {
			return nil, kit.Unverifiable("--root "+l.root+" is not a readable directory", err)
		}
		if abs && (f.brief == "" || within(l.root, file)) {
			return nil, kit.Refused("refused: --evidence-file must be a repo-relative path when --root is set, or a --brief-path fragment outside --root; " +
				"got absolute " + file)
		}
	}
	if abs && root != "" && within(root, file) {
		return nil, kit.Refused("refused: an absolute fragment must be outside the admitted Evidence root")
	}
	if !abs && root != "" {
		file = filepath.Join(root, file)
	}
	read := func() ([]byte, error) {
		if !abs {
			content, r := readercaps.ReadRecord(root, f.evidence, readercaps.ForTool(tool))
			return content, capable(r)
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, kit.Unverifiable("cannot read --evidence-file "+file, err)
		}
		return content, capableOf(content, file)
	}
	local, err := read()
	if err != nil {
		return nil, err
	}
	l.recheck("the local --evidence-file "+file, func() error {
		again, err := read()
		if err == nil && !bytes.Equal(again, local) {
			return errMoved
		}
		return err
	})
	return local, nil
}

func (l *landing) readTarget(c *update, fragment bool) (sha string, err error) {
	held, err := l.at.read(c.path, l.branch, "the landing's target", false, "")
	if err != nil {
		if fragment || !forge.NotFound(err) {
			return "", err
		}
	} else {
		c.old, c.exists, sha = held.Content, held.Exists, held.SHA
	}
	return sha, capableOf(c.old, c.path+" on "+l.branch)
}

// compose makes the file as it is to land, with each App-run row naming the human it ran for.
func (l *landing) compose(c *update, local []byte, fragment bool) (stamped map[string]string, present bool, err error) {
	c.new = local
	if fragment {
		c.new, present = evidence.Merge(c.old, local)
	}
	whole, stamped, err := evidence.Stamp(c.new, c.old, l.principal())
	if err != nil {
		return nil, false, err
	}
	if fragment && len(stamped) > 0 {
		c.new, present = evidence.Merge(c.old, evidence.StampFragment(local, stamped))
		if !bytes.Equal(c.new, whole) {
			return nil, false, kit.Unverifiable("on-behalf-of stamp: the stamped fragment did not merge to the stamped brief — refusing rather than land "+
				"a row whose Runner cell this tool cannot account for", nil)
		}
	}
	if !fragment {
		c.new = whole
	}
	return stamped, present, evidence.CheckAttribution(c.new, c.old)
}

// principal names the human, who must still be the same in the write window.
func (l *landing) principal() func() (string, error) {
	first := ""
	name := func() (string, error) {
		who, err := change.Principal(l.slug)
		if err != nil {
			return "", kit.Refused("refused: an App-run Evidence row in this landing needs its on-behalf-of principal stamped or checked and the tool " +
				"cannot stamp one — nothing was written: " + err.Error())
		}
		return who, nil
	}
	return func() (string, error) {
		who, err := name()
		if err == nil && first == "" {
			first = who
			l.recheck("the on-behalf-of principal", func() error {
				again, err := name()
				if err == nil && again != first {
					return errMoved
				}
				return err
			})
		}
		return who, err
	}
}

// scopeRows reduces the change of a stream's README to the lifecycle cells of the named rows.
func scopeRows(c *update, f *flags, fragment bool) ([]string, error) {
	if fragment || !c.exists {
		return nil, nil
	}
	_, marked, table := evidence.ReadBriefs(c.old)
	if marked && !table && path.Base(c.path) == "README.md" {
		return nil, kit.Refused("refused: " + c.path + " carries a statusgen briefs-table marker but no complete, line-anchored " + evidence.Region +
			" region — refusing a whole-file write that would bypass the row-scope guard; repair the markers first")
	}
	if !table {
		return nil, nil
	}
	if len(f.rows) == 0 {
		return nil, kit.Refused("refused: " + c.path + " carries the generated-table markers — --row <NN> is required (repeatable) naming which row(s) " +
			"this landing may touch")
	}
	out, stale, restated, err := evidence.RebaseRows(c.old, c.new, f.rows)
	if err != nil {
		return nil, err
	}
	for _, key := range stale {
		fmt.Fprintln(os.Stderr, "stale-local: row "+key+" differed and was NOT written")
	}
	for _, key := range restated {
		fmt.Fprintln(os.Stderr, "stale-local: row "+key+" authoring cell(s) differed and were NOT written (only its lifecycle cells land)")
	}
	c.new = out
	return f.rows, nil
}

// sameRows reads the README again and refuses the write when it changed outside the named rows' lifecycle cells.
func (s site) sameRows(branch string, c update, rows []string) (sha string, err error) {
	const again = "the table changed under this landing; re-fetch and retry"
	now, err := s.read(c.path, branch, "the row-scope write-time re-check", false, "row-scope write-time re-check: cannot re-fetch "+c.path+"@"+branch)
	if forge.NotFound(err) {
		return "", kit.Refused("refused: " + c.path + " no longer exists as of the write-time re-fetch — " + again)
	}
	if err != nil {
		return "", err
	}
	theirs, _, ok := evidence.ReadBriefs(now.Content)
	if !ok {
		return "", kit.Refused("refused: " + c.path + " no longer carries a complete generated-table region as of the write-time re-fetch — " + again)
	}
	expected, _, _, err := evidence.RebaseRows(now.Content, c.new, rows)
	if err != nil {
		return "", err
	}
	if bytes.Equal(expected, c.new) {
		return now.SHA, nil
	}
	named := make([]string, len(rows))
	for i, r := range rows {
		named[i] = trim(r)
	}
	ours, _, _ := evidence.ReadBriefs(c.new)
	what := "content outside the named row(s)' lifecycle cells differs"
	if moved := evidence.OtherRows(theirs, ours, named); len(moved) > 0 {
		what = "foreign row(s) " + strings.Join(moved, ", ") + " differ"
	}
	return "", kit.Refused("refused: " + c.path + " changed under this landing — " + what + " from the content fetched at write time; re-fetch and retry")
}

// scanAdded checks the lines a landing adds, and says where in the local file a finding is.
func (l *landing) scanAdded(c update, local []byte) error {
	added := local
	if c.exists {
		added = addedLines(c.old, c.new)
	}
	err := l.scanned(c.path, added, c.new)
	var refusal *kit.DeskError
	if errors.As(err, &refusal) && refusal.Finding != nil {
		return &kit.DeskError{Code: refusal.Code, Msg: refusal.Msg + " — " + origin(added, local, refusal.Finding.Line), Err: refusal.Err, Finding: refusal.Finding}
	}
	if err != nil || !c.exists {
		return err
	}
	if errors.As(scan.SurfaceSecrets("target", c.old), &refusal) && refusal.Finding != nil {
		f := refusal.Finding
		fmt.Fprintf(os.Stderr, "deskevidence: notice: the branch copy of %s already carries a secret-shaped run (rule %s) — pre-existing in %s:%d; it was "+
			"merged before this landing and is outside its scope, so only the bytes this landing adds were scanned\n", c.path, f.Rule, c.path, f.Line)
	}
	return nil
}

func origin(added, local []byte, line int) string {
	lines, file := strings.Split(string(added), "\n"), strings.Split(string(local), "\n")
	if line >= 1 && line <= len(lines) {
		want := lines[line-1]
		at := slices.Index(file, want)
		if at < 0 && trim(want) != "" {
			at = slices.IndexFunc(file, func(l string) bool { return trim(l) == trim(want) })
		}
		if at >= 0 {
			return fmt.Sprintf("added by --evidence-file:%d", at+1)
		}
	}
	return fmt.Sprintf("added by this landing (line %d of the added bytes; not found in --evidence-file)", line)
}

// addedLines blanks each line that was there before, so that the others keep their numbers.
func addedLines(before, after []byte) []byte {
	had := map[string]bool{}
	for l := range strings.SplitSeq(string(before), "\n") {
		had[l] = true
	}
	lines := strings.Split(string(after), "\n")
	for i, l := range lines {
		if had[l] {
			lines[i] = ""
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

func countRows(b []byte) (rows map[string]int, n int) {
	rows = map[string]int{}
	for l, times := range countLines(b) {
		if l = trim(l); l != "" {
			rows[l] += times
			n += times
		}
	}
	return rows, n
}

func countLines(b []byte) map[string]int {
	lines := map[string]int{}
	for l := range strings.SplitSeq(string(b), "\n") {
		lines[l]++
	}
	return lines
}

func rowCount(b []byte) int {
	_, n := countRows(b)
	return n
}

func rowDelta(before, after []byte) string {
	was, _ := countRows(before)
	is, _ := countRows(after)
	added, removed := 0, 0
	for l, n := range is {
		added += max(n-was[l], 0)
	}
	for l, n := range was {
		removed += max(n-is[l], 0)
	}
	return fmt.Sprintf("+%d/-%d rows", added, removed)
}

// judge runs the audits of the tree as it would be, and repeats in the write window those that the forge has a part in.
func (l *landing) judge(home string, tree landedTree, c update) error {
	if err := l.guardVerified(home, tree, c); err != nil {
		return err
	}
	var board []edit
	var err error
	at := tree.root
	read := func(from site) ([]edit, error) { return from.branchBoard(at, tree.ref(l.branch), c.path) }
	brief := isBrief(c.path)
	if brief {
		if board, err = read(l.at); err != nil {
			return err
		}
		if err := l.admitVerdict(at, c, board); err != nil {
			return err
		}
	}
	if err := l.renew(); err != nil {
		return err
	}
	added, err := l.child.lintChange(at, c)
	if err != nil {
		return err
	}
	if err := l.renew(); err != nil {
		return err
	}
	if err := refuseAdded(c, home, added); err != nil {
		return err
	}
	if !brief {
		if board, err = read(l.at); err != nil {
			return err
		}
	}
	gated, err := newlyGated(&l.child, at, c, board)
	if err != nil {
		return err
	}
	if len(gated) > 0 {
		return kit.Refusedf("refused: landing %s would move, relabel or drop a gate: human brief with no human ruling on its decision issue "+
			"(decision-gate hold, lifecycle-v1 §4.5):\n%s", c.path, strings.Join(gated, "\n"))
	}
	if err := l.at.checkSubjects(at, c); err != nil {
		return err
	}
	var again []edit
	l.recheck("the target branch's board", func() (err error) {
		if again, err = read(l.fresh); err == nil && !sameBoard(again, board) {
			return errMoved
		}
		return err
	})
	l.recheck("the decision-gate verdict", func() error {
		gated, err := newlyGated(&l.child, at, c, again)
		if err == nil && len(gated) > 0 {
			return kit.Refused(strings.Join(gated, "\n"))
		}
		return err
	})
	l.recheck("the ruling-subject verdict", func() error { return l.fresh.checkSubjects(at, c) })
	return l.child.gateVerified(at, c)
}

// verdictAt asks for the verdict on the checkout with the branch's board.
func (l *landing) verdictAt(home, brief, word string, c update, board []edit) (bool, string, error) {
	s := &stage{root: home}
	defer s.restore()
	if err := s.board(board); err != nil {
		return false, "", err
	}
	return l.child.admitsVerdict(home, brief, word, c)
}

func (l *landing) admitVerdict(home string, c update, board []edit) error {
	yes, why, err := l.verdictAt(home, c.path, "", c, board)
	if err != nil || yes {
		return err
	}
	if why != "" {
		why = " — " + why
	}
	return kit.Refused("refused: landing " + c.path + " would append a verdict other than PASS or FAIL to a brief that is already verified or done" + why +
		". Only a reproducing FAIL or a fresh PASS earns an Evidence append; record this run in the outcome record only (deskevidence --outcome-record " +
		"<file> --outcome-only), with no Evidence PR.")
}

func (l *landing) planEvidence(c update, delta string, stamped map[string]string, companions []forge.CompanionFile) error {
	does := "create"
	if c.exists {
		does = "update"
	}
	l.noop = true
	l.detail = fmt.Sprintf("dry-run: would %s %s on %s via conditional forge write for %s (sha256 %s, %s)", does, c.path, l.branch, l.slug, l.digest, delta)
	l.plan(does+" "+c.path, l.destination(c.path, c.new), "; sha256 "+l.digest)
	rows := make([]string, 0, len(stamped))
	for _, row := range stamped {
		rows = append(rows, row)
	}
	slices.Sort(rows)
	for _, row := range rows {
		fmt.Println("dry-run: on-behalf-of principal stamped by this tool (lands as): " + row)
	}
	for _, f := range companions {
		fmt.Println("dry-run: read-set file in the same commit: " + f.File)
	}
	return nil
}

func (l *landing) plan(does, on, rest string) {
	fmt.Printf("dry-run plan: conditional forge write to %s — %s on %s, authenticated as the verifier App (%s)%s; no local `git commit` in this plan\n",
		l.slug, does, on, kit.RoleAppLoginOrEmpty(role), rest)
}
