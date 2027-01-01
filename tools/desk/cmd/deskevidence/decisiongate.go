package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// decisiongate.go — the decision-gate hold's network layer on an evidence landing
// (spec/lifecycle-v1.md §4.5).
//
// A gate: human brief moves to implemented, verified or done only once a human has
// ruled on its decision issue. The offline layer of that hold is part of
// `statusgen --lint`, so the PROBLEM-diff guard (lintdiff.go) already refuses a
// landing that adds a status move with no well-formed ruling: link. It cannot tell
// who wrote the linked comment. An evidence landing rides the Contents API straight
// to the default branch, with no pull request, so the pull-request check that reads
// the comment's author never sees it. This file runs that check here instead:
// `statusgen --decision-gate` on a commit that holds the write. Any REFUSED line refuses.
//
// The write is judged as a commit of its own (landingCommits), because the judge asks who
// committed a run. No ref, index or working tree changes. statusgen not on PATH, or one
// too old to know the flags, is could-not-check, never a silent pass.

// decisionGateDiffFn is the seam cmdEvidence calls. setupFake stubs it to
// "introduces nothing"; decisiongate_test.go drives decisionGateDiffAt directly.
var decisionGateDiffFn = decisionGateDiffAt

// statusgenDecisionGateFn is ONE `statusgen --decision-gate` shell: it judges the commit
// options.rev against base and returns the REFUSED lines. Production: statusgenDecisionGateAt.
var statusgenDecisionGateFn = statusgenDecisionGateAt

// landingCommitsFn builds the two commits a landing is judged by. A seam so a test can pin
// what the gate is given; production: landingCommits.
var landingCommitsFn = landingCommits

// decisionGateDiffAt judges one pending write against the content it REPLACES on the target
// branch, never against what the landing worktree happens to hold: that worktree may already
// carry the edit, uncommitted or committed, and would cancel it out.
//
// board is the target branch's version of every board file it changed since the home's
// commit (decisionGateBranchBoard), so the judge reads the board the write lands on.
//
// A clean answer leaves in options.judged what it rests on, for the write window (gateinputs.go).
func decisionGateDiffAt(root, targetRepoPath string, replaced []byte, replacedExists bool, newContent []byte, board []boardEdit, options childOptions) (introduced []string, err error) {
	if err := refuseLinkedHomePath(root, targetRepoPath); err != nil {
		return nil, err
	}
	for _, e := range board {
		if err := refuseLinkedHomePath(root, e.Path); err != nil {
			return nil, err
		}
	}
	var pin string
	if options.judged != nil {
		*options.judged = judgement{}
		if pin, err = gatePin(root, targetRepoPath, replaced, replacedExists, newContent, board, options.with); err != nil {
			return nil, err
		}
		dir, err := os.MkdirTemp("", "deskevidence-gate-inputs-")
		if err != nil {
			return nil, deskkit.Unverifiable("cannot keep what the decision gate is judged on", err)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		options.inputs = filepath.Join(dir, "inputs")
	}
	base, head, err := landingCommitsFn(root, targetRepoPath, replaced, replacedExists, newContent, board, options.with)
	if err != nil {
		return nil, err
	}
	options.rev = head
	lines, err := statusgenDecisionGateFn(root, base, options)
	if err != nil {
		return nil, err
	}
	if options.judged != nil && len(lines) == 0 {
		receipt, err := os.ReadFile(options.inputs)
		if err != nil {
			return nil, deskkit.Unverifiable("statusgen did not say what the decision gate at "+root+" was judged on", err)
		}
		*options.judged = judgement{pin: pin, receipt: receipt}
	}
	seen := map[string]bool{}
	for _, l := range lines {
		if !seen[l] {
			introduced = append(introduced, l)
		}
		seen[l] = true
	}
	return introduced, nil
}

// landingCommits returns base, the home's HEAD with the target and the board as the branch
// has them, and head, the write on top of it as the account that lands it.
func landingCommits(root, targetRepoPath string, replaced []byte, replacedExists bool, newContent []byte, board, with []boardEdit) (base, head string, err error) {
	was := append([]boardEdit{{Path: targetRepoPath, Content: replaced, Delete: !replacedExists}}, board...)
	parent, err := landingHead(root)
	if err != nil || parent == "" {
		return "", "", deskkit.Unverifiable("cannot build the decision-gate base (HEAD does not resolve) in "+root, err)
	}
	if base, err = danglingCommit(root, parent, "deskevidence", "deskevidence@invalid", was); err != nil {
		return "", "", err
	}
	head, err = landingCommit(root, base, append([]boardEdit{{Path: targetRepoPath, Content: newContent}}, with...))
	return base, head, err
}

// landingCommit commits edits on top of parent as the verifier, the only role that lands
// evidence. Without a commit identity for it, nobody is named: the address then belongs to
// no account, and what depends on who committed stays could-not-check.
func landingCommit(root, parent string, edits []boardEdit) (string, error) {
	name, email, err := deskkit.RoleWorktreeCommitIdentity("verifier")
	if err != nil {
		name, email = "deskevidence", "deskevidence@invalid"
	}
	return danglingCommit(root, parent, name, email, edits)
}

// danglingCommit writes (without touching any ref, the index or the worktree) a commit on
// top of parent that holds edits, and returns its id. It uses a throwaway index file.
func danglingCommit(root, parent, name, email string, edits []boardEdit) (string, error) {
	fail := func(what string, err error) (string, error) {
		return "", deskkit.Unverifiable("cannot build the commit to judge ("+what+") in "+root, err)
	}
	tmp, err := os.MkdirTemp("", "deskevidence-gate-index-")
	if err != nil {
		return fail("temp dir", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	env := append(os.Environ(),
		"GIT_INDEX_FILE="+filepath.Join(tmp, "index"),
		"GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email,
		"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email,
	)
	git := func(stdin []byte, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = env
		cmd.Dir = os.TempDir()
		if stdin != nil {
			cmd.Stdin = bytes.NewReader(stdin)
		}
		out, cerr := cmd.Output()
		return strings.TrimSpace(string(out)), cerr
	}
	if _, err := git(nil, "read-tree", parent); err != nil {
		return fail("read-tree", err)
	}
	for _, e := range edits {
		// Each path becomes a plain blob: refuse when the parent holds it, or a directory
		// above it, as anything else, which the board would not read as a record.
		if err := headEntriesPlain(git, parent, e.Path); err != nil {
			return fail(err.Error(), nil)
		}
	}
	for _, e := range edits {
		if e.Delete {
			if _, err := git(nil, "update-index", "--force-remove", "--", e.Path); err != nil {
				return fail("update-index --force-remove "+e.Path, err)
			}
			continue
		}
		content := e.Content
		if content == nil {
			content = []byte{} // nil would leave the child without standard input
		}
		blob, err := git(content, "hash-object", "-w", "--stdin")
		if err != nil || blob == "" {
			return fail("hash-object "+e.Path, err)
		}
		if _, err := git(nil, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+e.Path); err != nil {
			return fail("update-index "+e.Path, err)
		}
	}
	tree, err := git(nil, "write-tree")
	if err != nil || tree == "" {
		return fail("write-tree", err)
	}
	commit, err := git([]byte("deskevidence: a write to judge\n"), "commit-tree", tree, "-p", parent)
	if err != nil || commit == "" {
		return fail("commit-tree", err)
	}
	return commit, nil
}

// boardEdit is one board file the target branch holds differently from the landing
// home: Content is the branch's bytes, or Delete is true when the branch has no such
// file. The judge is run on the home's tree with these applied, so it reads the board
// the write lands on (S-2266-6).
type boardEdit struct {
	Path    string
	Content []byte
	Delete  bool
}

// decisionGateBranchBoardFn is the seam cmdEvidence calls before the judge. setupFake
// stubs it to "no difference"; decisiongate_test.go drives decisionGateBranchBoard
// directly and the whole-verb tests restore the production binding.
var decisionGateBranchBoardFn = decisionGateBranchBoard

// decisionGateCompareFileCap is the number of files the forge's compare read serves
// before it stops listing (GitHub: 300). A listing that reaches it may be truncated.
const decisionGateCompareFileCap = 300

// decisionGateBoardDirs are the board's directories: the paths decisionGateBoardRe
// selects, and the directories read whole at both commits when the forge's compare cannot
// list every changed file (decisionGateBoardTreeDiff). The selector is built from this list,
// so a board directory cannot be selected from the compare and missed by the listing.
var decisionGateBoardDirs = []string{"docs/streams", "docs/archive"}

// decisionGateBoardRe selects the paths whose change on the target branch the judge
// would not see from a stale landing home: the board's files under docs/streams and
// docs/archive, less the registers the board never reads (findings, intake,
// verify-outcomes), which change on most days and bear on no brief's gate.
var (
	decisionGateBoardRe    = regexp.MustCompile(`^` + boardDirsAlt() + `/`)
	decisionGateRegisterRe = regexp.MustCompile(`^` + boardDirsAlt() + `/(findings|intake|verify-outcomes)/`)
)

// boardDirsAlt is decisionGateBoardDirs as one quoted regexp alternation.
func boardDirsAlt() string {
	q := make([]string, len(decisionGateBoardDirs))
	for i, d := range decisionGateBoardDirs {
		q[i] = regexp.QuoteMeta(d)
	}
	return "(?:" + strings.Join(q, "|") + ")"
}

// decisionGateTreeFn lists every non-directory entry under one directory at one commit,
// complete or could-not-check. A seam so the branch-board tests can serve a listing from the
// fake forge; production: deskkit.ReadTreeListing.
var decisionGateTreeFn = deskkit.ReadTreeListing

// decisionGateBoardTreeDiff is the board read that does not depend on the compare's capped
// file list: each board directory is listed at the home's HEAD and at the tip, and every
// path whose entry differs (added, removed, or a different object or mode) is returned as a
// changed file. A rename is a removal plus an addition, which the board read stages the same
// way. Any listing that cannot be shown complete is could-not-check.
func decisionGateBoardTreeDiff(reads *boardReads, fg deskkit.Forge, fr deskkit.ForgeRepo, head, tip string) ([]deskkit.ChangedFile, error) {
	var files []deskkit.ChangedFile
	for _, dir := range decisionGateBoardDirs {
		was, err := reads.tree(fg, fr, head, dir)
		if err != nil {
			return nil, err
		}
		now, err := reads.tree(fg, fr, tip, dir)
		if err != nil {
			return nil, err
		}
		before := make(map[string]deskkit.TreeEntry, len(was))
		for _, e := range was {
			before[e.Path] = e
		}
		after := make(map[string]bool, len(now))
		for _, e := range now {
			after[e.Path] = true
			old, ok := before[e.Path]
			switch {
			case !ok:
				files = append(files, deskkit.ChangedFile{Filename: e.Path, Status: "added"})
			case old.OID != e.OID || old.Mode != e.Mode:
				files = append(files, deskkit.ChangedFile{Filename: e.Path, Status: "modified"})
			}
		}
		for _, e := range was {
			if !after[e.Path] {
				files = append(files, deskkit.ChangedFile{Filename: e.Path, Status: "removed"})
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Filename < files[j].Filename })
	return files, nil
}

// sameCommit reports whether a and b are one commit by exact equality of two full,
// lowercase object ids. A prefix never matches: an abbreviated id could name another
// commit, so anything but two full ids is left to the forge's compare.
func sameCommit(a, b string) bool {
	return deskkit.IsFullSHA(a) && deskkit.IsFullSHA(b) && a == b
}

// decisionGateBranchBoard returns the board files the target branch holds differently
// from the landing home, so the judge can read the board the write lands on.
//
// decisionGateDiffAt reads every board record except the write's own target from the
// landing home: its HEAD for the base, its working tree for the after side. The home
// is bound to the commit fixed at verifier dispatch, which sits behind the target
// branch once anything lands there (including this verb's own earlier landing of the
// same brief). A brief relabelled gate: human on the branch after dispatch is then
// invisible to the judge, and an unruled move of it would land. The write lands on the
// branch (lifecycle-v1 §4.5), so the branch is what it must be judged against: every
// board file the branch changed since the home's HEAD, other than the target the write
// replaces, is read at the branch tip and applied to both sides of the judge. The home
// is never moved.
//
// A compare whose file or commit list cannot be shown complete (the forge's file cap) is
// not itself a hold: the board's directories are then read at both commits and diffed
// (decisionGateBoardTreeDiff), and only that read failing holds.
//
// Fail closed throughout: a home HEAD the forge does not know, a compare that cannot be
// made (or a forge that serves no compare), a truncated compare whose board cannot be
// read at both commits instead, or a changed board file that cannot be read at the branch
// tip is could-not-check, never a pass.
func decisionGateBranchBoard(fg deskkit.Forge, fr deskkit.ForgeRepo, root, branch, targetRepoPath string) ([]boardEdit, error) {
	head, err := landingHead(root)
	if err != nil || head == "" {
		return nil, deskkit.Unverifiable("cannot resolve the landing home's HEAD in "+root+" to compare it with "+branch+" (decision-gate hold, lifecycle-v1 §4.5)", err)
	}
	branch = strings.TrimPrefix(branch, "refs/heads/")
	fg = readsOf(fg)
	reads := boardReadsOf(fg) // what this run already read at a full commit id (boardread.go)
	// The branch tip is resolved ONCE, and both the compare and every read below are made
	// at that commit, so a push to the branch between them cannot pair one tip's file list
	// with another tip's bytes.
	tipCommit, err := reads.tip(fg, fr, branch)
	if err != nil || tipCommit == nil || strings.TrimSpace(tipCommit.SHA) == "" {
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot resolve the tip of %s on %s, so the board the write lands on cannot be judged (decision-gate hold, lifecycle-v1 §4.5)", branch, fr.Slug()), err)
	}
	tip := tipCommit.SHA
	// A home whose HEAD is the tip itself judged the board the write lands on: there is no
	// difference to read, which is what an "identical" compare with no changed files says,
	// so no compare is asked for (a forge that serves none, GitLab, lands here). The test is
	// equality of two FULL object ids, never a prefix: an abbreviated or otherwise
	// non-canonical id on either side still goes to the compare.
	if sameCommit(head, tip) {
		return nil, nil
	}
	var files []deskkit.ChangedFile
	cmp, err := reads.compare(fg, fr, head, tip)
	switch {
	case err != nil && deskkit.DescendantDiffServed(fg):
		// GitLab serves no CompareRefs (#6610): the branch lane is judged by the narrow,
		// exact read instead, and only an Evidence-only branch is admitted.
		files, err = gitlabEvidenceOnlyBranch(fg, fr, head, branch, tip, targetRepoPath)
		if err != nil {
			return nil, err
		}
	case err != nil:
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot compare the landing home's HEAD %s with %s (%s) on %s, so the board the write lands on cannot be shown to match the one judged (decision-gate hold, lifecycle-v1 §4.5)", head, branch, tip, fr.Slug()), err)
	default:
		if cmp == nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the forge's compare of the landing home's HEAD %s with %s (%s) on %s cannot be shown complete, so a board change on the branch cannot be ruled out (decision-gate hold, lifecycle-v1 §4.5)", head, branch, tip, fr.Slug()), nil)
		}
		// The compare lists what the branch changed since the commits' merge base. Only when
		// the home's HEAD is an ancestor of the tip is that every difference between the board
		// judged and the board landed on; a home carrying commits the branch lacks would keep
		// its own board edits in the judge. The status word and the behind count come with
		// the compare's first page, so they stand whether or not its lists are complete.
		if cmp.BehindBy != 0 || (cmp.Status != "ahead" && cmp.Status != "identical") {
			return nil, deskkit.Unverifiable(fmt.Sprintf("the landing home's HEAD %s is not an ancestor of %s (%s) on %s (compare status %q, behind by %d), so the board judged cannot be shown to be the board the write lands on (decision-gate hold, lifecycle-v1 §4.5)", head, branch, tip, fr.Slug(), cmp.Status, cmp.BehindBy), nil)
		}
		files = cmp.Files
		if !cmp.CommitsComplete || len(cmp.Files) >= decisionGateCompareFileCap {
			// The compare's file list stops at the forge's cap (GitHub: 300), and a long
			// interval leaves its commit list unread, so neither can rule a board change out.
			// That is a fact about the forge's paging, not about the board: read the board's
			// own directories at both commits and diff them entry by entry instead (#5913).
			// Only a read that is itself incomplete holds.
			files, err = decisionGateBoardTreeDiff(reads, fg, fr, head, tip)
			if err != nil {
				return nil, deskkit.Unverifiable(fmt.Sprintf("the forge's compare of the landing home's HEAD %s with %s (%s) on %s cannot be shown complete, and the board could not be read at both commits instead, so a board change on the branch cannot be ruled out (decision-gate hold, lifecycle-v1 §4.5)", head, branch, tip, fr.Slug()), err)
			}
		}
	}
	isBoard := func(p string) bool {
		return p != "" && p != targetRepoPath && decisionGateBoardRe.MatchString(p) && !decisionGateRegisterRe.MatchString(p)
	}
	var names []string
	for _, f := range files {
		if isBoard(f.Filename) && f.Status != "removed" {
			names = append(names, f.Filename)
		}
	}
	reads.fromHome(fg, fr, root, tip, names)
	var edits []boardEdit
	seen := map[string]bool{}
	for _, f := range files {
		// A previous name is gone from the branch only when the file was renamed; a copy
		// keeps it.
		if f.Status == "renamed" && isBoard(f.PreviousFilename) && !seen[f.PreviousFilename] {
			seen[f.PreviousFilename] = true
			edits = append(edits, boardEdit{Path: f.PreviousFilename, Delete: true})
		}
		if !isBoard(f.Filename) || seen[f.Filename] {
			continue
		}
		seen[f.Filename] = true
		if f.Status == "removed" {
			edits = append(edits, boardEdit{Path: f.Filename, Delete: true})
			continue
		}
		fc, rerr := reads.file(fg, fr, tip, f.Filename)
		if rerr != nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("cannot read %s at %s (%s) on %s, so the board the write lands on cannot be judged (decision-gate hold, lifecycle-v1 §4.5)", f.Filename, branch, tip, fr.Slug()), rerr)
		}
		if fc == nil || !fc.Exists {
			return nil, deskkit.Unverifiable(fmt.Sprintf("%s is listed as changed on %s but is absent at its tip, so the board the write lands on cannot be judged (decision-gate hold, lifecycle-v1 §4.5)", f.Filename, branch), nil)
		}
		// The board reads a record only from a plain file. A link (served as its target's
		// bytes, or as nothing) or a submodule is an unreadable record to the board, so
		// staging it as a plain file would judge a board the write does not land on.
		if fc.Kind != deskkit.FileKindRegular {
			kind := fc.Kind
			switch kind {
			case "":
				kind = "an entry the forge did not type"
			case deskkit.FileKindUnproven:
				kind = "an entry whose served bytes are not shown to be its own blob (a link served as its target, or content the forge left out)"
			}
			return nil, deskkit.Unverifiable(fmt.Sprintf("%s at %s (%s) on %s is %s, not a plain file, so the board the write lands on cannot be judged (decision-gate hold, lifecycle-v1 §4.5)", f.Filename, branch, tip, fr.Slug(), kind), nil)
		}
		edits = append(edits, boardEdit{Path: f.Filename, Content: fc.Content})
	}
	return edits, nil
}

// gitlabEvidenceOnlyBranch is the GitLab branch lane of the board-match hold (#6610). GitLab
// serves no CompareRefs, so no divergence count or status word is read or guessed. The one
// shape admitted is the benign one the Evidence-branch lane produces: the branch tip
// DESCENDS from the landing home's HEAD (an exact ancestry fact, deskkit.ReadDescendantDiff)
// AND every file the tip differs in from that HEAD is an Evidence path, added or modified
// (this landing's target, or evidenceLandingPath). Anything else — unrelated or diverged history, a timed-out compare, a
// listing at the cap, a non-Evidence path, a removal or a rename — stays could-not-check
// (exit 6). The admitted files still go through the same board read as a GitHub compare's: a
// changed brief is read at the tip and applied to the judge, never skipped.
func gitlabEvidenceOnlyBranch(fg deskkit.Forge, fr deskkit.ForgeRepo, head, branch, tip, target string) ([]deskkit.ChangedFile, error) {
	hold := fmt.Sprintf("the landing home's HEAD %s and %s (%s) on %s", head, branch, tip, fr.Slug())
	files, err := deskkit.ReadDescendantDiff(fg, fr, head, tip)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot compare "+hold+" on the GitLab branch lane, so the board the write lands on cannot be shown to match the one judged (decision-gate hold, lifecycle-v1 §4.5)", err)
	}
	if len(files) >= decisionGateCompareFileCap {
		return nil, deskkit.Unverifiable("the GitLab compare of "+hold+" cannot be shown complete, so a board change on the branch cannot be ruled out (decision-gate hold, lifecycle-v1 §4.5)", nil)
	}
	for _, f := range files {
		if (f.Status != "added" && f.Status != "modified") || (f.Filename != target && !evidenceLandingPath(f.Filename)) {
			return nil, deskkit.Unverifiable(fmt.Sprintf("could-not-check: %s differs between %s as %s, which is not an Evidence path added or modified; on GitLab only an Evidence-only branch descending from the home is admitted (decision-gate hold, lifecycle-v1 §4.5)", f.Filename, hold, f.Status), nil)
		}
	}
	return files, nil
}

// evidenceLandingPath reports whether p is a path an Evidence landing writes: a brief file
// under docs/streams (isBriefFile, the Evidence section's home) or a per-file verify-outcome
// record under docs/streams/verify-outcomes/. The test is on the cleaned, slash-separated path
// and refuses any path that cleaning would change (a "..", "." or doubled separator).
func evidenceLandingPath(p string) bool {
	if p == "" || path.Clean(p) != p || strings.HasPrefix(p, "/") {
		return false
	}
	if isBriefFile(p) {
		return true
	}
	return strings.HasPrefix(p, "docs/streams/verify-outcomes/") && strings.HasSuffix(p, ".json")
}

// stageBoardEdits applies edits to the working tree at root and returns the function
// that puts every touched file back as it was.
func stageBoardEdits(root string, edits []boardEdit) (restore func(), err error) {
	type saved struct {
		abs     string
		content []byte
		existed bool
	}
	var undo []saved
	var dirs [][]string
	restore = func() {
		for i := len(undo) - 1; i >= 0; i-- {
			u := undo[i]
			if u.existed {
				_ = os.WriteFile(u.abs, u.content, 0o644)
			} else {
				_ = os.Remove(u.abs)
			}
		}
		for i := len(dirs) - 1; i >= 0; i-- {
			removeCreatedDirs(dirs[i])
		}
	}
	for _, e := range edits {
		if lerr := refuseLinkedHomePath(root, e.Path); lerr != nil {
			restore()
			return func() {}, lerr
		}
		abs := filepath.Join(root, filepath.FromSlash(e.Path))
		orig, rerr := os.ReadFile(abs)
		if rerr != nil && !os.IsNotExist(rerr) {
			restore()
			return func() {}, deskkit.Unverifiable("cannot read local "+abs+" to stage the branch's board for the decision-gate check", rerr)
		}
		undo = append(undo, saved{abs: abs, content: orig, existed: rerr == nil})
		if e.Delete {
			if rmerr := os.Remove(abs); rmerr != nil && !os.IsNotExist(rmerr) {
				restore()
				return func() {}, deskkit.Unverifiable("cannot clear "+abs+" to stage the branch's board for the decision-gate check", rmerr)
			}
			continue
		}
		created, merr := mkdirTracked(root, filepath.Dir(abs))
		dirs = append(dirs, created)
		if merr != nil {
			restore()
			return func() {}, deskkit.Unverifiable("cannot create local directories under "+root+" to stage the branch's board for the decision-gate check", merr)
		}
		if werr := os.WriteFile(abs, e.Content, 0o644); werr != nil {
			restore()
			return func() {}, deskkit.Unverifiable("cannot stage the branch's board at "+abs+" for the decision-gate check", werr)
		}
	}
	return restore, nil
}

// refuseLinkedHomePath is could-not-check unless rel names, under root, a plain file or
// nothing, reached through real directories only: no component is a symbolic link, no
// directory position holds a file, and the path itself is not a directory, device or
// other non-file. rel must be a local, slash-separated repo path.
func refuseLinkedHomePath(root, rel string) error {
	local := filepath.FromSlash(rel)
	if rel == "" || !filepath.IsLocal(local) {
		return deskkit.Unverifiable(fmt.Sprintf("%q is not a path inside the landing home, so the decision-gate check cannot stage it (lifecycle-v1 §4.5)", rel), nil)
	}
	parts := strings.Split(filepath.Clean(local), string(filepath.Separator))
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return deskkit.Unverifiable("cannot inspect local "+cur+" to stage the decision-gate check", err)
		}
		last := i == len(parts)-1
		switch {
		case fi.Mode()&os.ModeSymlink != 0:
			return deskkit.Unverifiable(fmt.Sprintf("local %s is a symbolic link; the decision-gate check stages %s only through real directories onto a plain file (lifecycle-v1 §4.5)", cur, rel), nil)
		case !last && !fi.IsDir():
			return deskkit.Unverifiable(fmt.Sprintf("local %s is not a directory, so %s cannot be staged for the decision-gate check (lifecycle-v1 §4.5)", cur, rel), nil)
		case last && !fi.Mode().IsRegular():
			return deskkit.Unverifiable(fmt.Sprintf("local %s is not a plain file, so the decision-gate check cannot stage it (lifecycle-v1 §4.5)", cur), nil)
		}
	}
	return nil
}

// headEntriesPlain checks the home HEAD's entries along rel: each directory above it is a
// tree (040000) and rel itself a plain blob (100644 or 100755), where present. git runs
// one git command in the home (danglingCommit's runner).
//
// `ls-tree -r -t` on rel lists the trees on the way down and rel itself, stopping at the
// first component that is not a tree; that component, when present, is then listed on its
// own, so a link or submodule standing where a directory belongs is seen too.
func headEntriesPlain(git func([]byte, ...string) (string, error), head, rel string) error {
	entries := func(args ...string) (map[string]string, error) {
		out, err := git(nil, append([]string{"ls-tree", "-z"}, args...)...)
		if err != nil {
			return nil, fmt.Errorf("cannot list %s in the home's HEAD: %v", rel, err)
		}
		modes := map[string]string{}
		for _, rec := range strings.Split(out, "\x00") {
			if rec == "" {
				continue
			}
			meta, name, ok := strings.Cut(rec, "\t")
			f := strings.Fields(meta)
			if !ok || len(f) != 3 {
				return nil, fmt.Errorf("cannot read the home's HEAD entry %q", rec)
			}
			modes[name] = f[0]
		}
		return modes, nil
	}
	chain, err := entries("-r", "-t", head, "--", rel)
	if err != nil {
		return err
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		last := i == len(parts)-1
		mode, ok := chain[p]
		if !ok {
			// Absent from the chain: either nothing is there (a new path) or something that
			// is not a tree stands where a directory belongs.
			own, err := entries(head, "--", p)
			if err != nil {
				return err
			}
			if m, there := own[p]; there {
				return fmt.Errorf("the home's HEAD holds %s as mode %s, not a directory", p, m)
			}
			return nil
		}
		switch {
		case !last && mode != "040000":
			return fmt.Errorf("the home's HEAD holds %s as mode %s, not a directory", p, mode)
		case last && mode != "100644" && mode != "100755":
			return fmt.Errorf("the home's HEAD holds %s as mode %s, not a plain file", p, mode)
		}
	}
	return nil
}

// mkdirTracked creates dir (under root) and every missing directory above it, returning
// the ones it created, deepest first, so removeCreatedDirs can take them away again.
func mkdirTracked(root, dir string) ([]string, error) {
	var missing []string
	for d := dir; d != root && len(d) > len(root); d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		missing = append(missing, d)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return missing, err
	}
	return missing, nil
}

// removeCreatedDirs removes the directories mkdirTracked created, deepest first; a
// directory something else has since written into is left in place.
func removeCreatedDirs(created []string) {
	for _, d := range created {
		_ = os.Remove(d)
	}
}

// decisionGateRefusedMark is the separator statusgen prints between a board id and
// the reason on a refused line ("<board> REFUSED — <reason>").
const decisionGateRefusedMark = " REFUSED — "

// decisionGateWholeChange is the board label statusgen uses when it fails closed on
// the change as a whole rather than on one brief.
const decisionGateWholeChange = "(board)" + decisionGateRefusedMark

// statusgenDecisionGateAt shells `statusgen --root <root> --decision-gate
// --decision-gate-base <base> --rev <commit>` from a neutral working directory, for at most
// decisionGateLimit. With options.inputs, a clean run also writes there what it was judged on.
//
//   - exit 0                     → nothing refused.
//   - exit 1 with ≥1 REFUSED line → those lines.
//   - anything else (exit 1 with no REFUSED line, exit 2, an unknown flag from a
//     statusgen that predates the hold) → could-not-check.
func statusgenDecisionGateAt(root, base string, options childOptions) ([]string, error) {
	args := []string{"--decision-gate-base", base}
	if options.inputs != "" {
		args = append(args, "--inputs", options.inputs)
	}
	out, cerr := runGate(decisionGateLimit, auditDecision, root, options, args...)
	if deskkit.IsUnverifiable(cerr) {
		return nil, cerr
	}
	refused, err := parseDecisionGateRun(root, out, cerr)
	if e, ok := cerr.(*exec.ExitError); ok && e.ExitCode() == 2 && err != nil && !options.acceptanceForge {
		err = deskkit.Unverifiable(err.Error()+options.unasked(), err)
	}
	return refused, err
}

// parseDecisionGateRun reads one `statusgen --decision-gate` run (split out so the
// exit/line reading is testable without a statusgen binary).
func parseDecisionGateRun(root, out string, cerr error) ([]string, error) {
	var refused []string
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if strings.Contains(t, decisionGateRefusedMark) {
			refused = append(refused, t)
		}
	}
	if cerr == nil {
		return nil, nil
	}
	ee, ok := cerr.(*exec.ExitError)
	if !ok {
		return nil, deskkit.Unverifiable("could not run statusgen --decision-gate at "+root, cerr)
	}
	if strings.Contains(out, "flag provided but not defined") {
		return nil, deskkit.Unverifiable("the statusgen on PATH predates this deskevidence (no --decision-gate or no --inputs flag) — upgrade statusgen to the release that ships this deskevidence; a landing is never let through unchecked", cerr)
	}
	if ee.ExitCode() == 1 && len(refused) > 0 {
		// A "(board)" refusal is statusgen failing closed on the whole change (the base
		// does not resolve, or the board cannot be read at one end): no brief was judged.
		// Diffing it before/after would cancel it out and let the landing through, so it
		// is could-not-check here, never a pass.
		for _, l := range refused {
			if strings.HasPrefix(l, decisionGateWholeChange) {
				return nil, deskkit.Unverifiable("statusgen --decision-gate could not judge "+root+": "+l, cerr)
			}
		}
		return refused, nil
	}
	msg := "statusgen --decision-gate could not evaluate " + root + " (exit nonzero with no REFUSED line)"
	if t := strings.TrimSpace(out); t != "" {
		if i := strings.LastIndex(t, "\n"); i >= 0 {
			t = t[i+1:]
		}
		msg += ": " + t
	}
	return nil, deskkit.Unverifiable(msg, cerr)
}

// withLimit is context.WithTimeout, but for a test that has its own clock.
var withLimit = context.WithTimeout

// runGate runs one statusgen child for at most limit. A child that is killed has no answer, whatever it
// printed before.
func runGate(limit time.Duration, kind closureAudit, root string, options childOptions, args ...string) (string, error) {
	if _, err := exec.LookPath("statusgen"); err != nil {
		return "", deskkit.Unverifiable("statusgen is not on PATH — cannot run the decision-gate check (lifecycle-v1 §4.5) on this landing", err)
	}
	ctx, cancel := withLimit(context.Background(), limit)
	defer cancel()
	cmd := statusgenAudit(ctx, kind, root, options, args...)
	cmd.WaitDelay = decisionGateWaitDelay() // a grandchild may still hold the output pipes open
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf("statusgen %s at %s did not finish within %s and was killed — could-not-check", kind, root, limit), ctx.Err())
	}
	return string(out), err
}
