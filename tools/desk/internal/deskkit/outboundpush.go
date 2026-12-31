package deskkit

// outboundpush.go — the push path of the outbound-write check.
//
// Text that leaves by `git push` never crosses a Forge, so the decorator cannot see it. The
// two places a push is already inspected — deskpr's scanWrite, before deskpr pushes, and
// the deskpushguard pre-push hook, for every push — call OutboundCheckPush, which runs the
// SAME OutboundCheck over:
//
//   - kind `ref`    the branch name being pushed;
//   - kind `commit` the FULL message of every commit in base..head (subject, body,
//     trailers) — a commit message on a public repository is as published as a PR body;
//   - kind `file`   the ADDED lines of the base...head diff, per file, placed at their real
//     line numbers in the new file so a refusal's :line points at the line to fix. A
//     removed line cannot introduce a disclosure, and scanning removals would refuse the
//     very branch that deletes one. A file that is binary now, as git decides it,
//     has no lines to check; one that was binary and is text now is new as a whole. The path
//     of every file that the range adds, renames or
//     gives another mode is checked too, whether or not a line changed in it. Paths come from
//     git's data, never from the text of a diff.
//
// Where the public layers run, the `file` pass also reads every commit in base..head on its own:
// a push publishes each of them, so a line or a path that a later commit takes out again is
// published too, and the base...head diff does not show it. A commit merged in from the base is
// not in base..head. A merge commit is read for what differs from ALL of its parents: that is
// what the merge itself wrote, and not what either side brought.
//
// deskpr's existing whole-diff credential arms keep their breadth (removed and context lines
// included); this pass is additional, never a replacement.

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// EnvPushGuardScanOverride carries an audited override reason into the deskpushguard
// pre-push hook. deskpr sets it on its own push child to exactly the reason its
// --force-scan-override took (and CLEARS it when none was given, so an ambient value can
// never override a push deskpr refused nothing on): the hook re-runs the same check, and
// without it would refuse the override deskpr already recorded. A hand-run push may set it
// too; either way the check validates the reason and writes the audit row itself, and a
// withheld-identifier or ruling-claim finding stays refused.
const EnvPushGuardScanOverride = "DESKPUSHGUARD_SCAN_OVERRIDE"

// SetPushGuardOutboundContext is the ONE read of EnvPushGuardScanOverride. It validates a
// supplied reason, refusing in the variable's own spelling, then records the process's
// OutboundContext with OverrideByEnv, so every refusal the hook prints names the form a push
// takes the override in — never the flag `git push` does not accept (#6059). A malformed
// reason returns its refusal and records no context.
func SetPushGuardOutboundContext(tool, verb string) (reason string, err error) {
	reason = strings.TrimSpace(os.Getenv(EnvPushGuardScanOverride))
	if reason != "" {
		if err := validateScanOverrideAs(OverrideByEnv, reason); err != nil {
			return reason, err
		}
	}
	SetOutboundContext(OutboundContext{Tool: tool, Verb: verb, OverrideReason: reason, OverrideForm: OverrideByEnv})
	return reason, nil
}

// OutboundPush names one push to check.
type OutboundPush struct {
	// Dir is any directory inside the checkout.
	Dir string
	// Repo is the push target, owner/name ("" when it cannot be derived: the public layers
	// then run, as for any target whose visibility is not stated).
	Repo string
	// Base is the revision the pushed range is measured from (the remote's main).
	Base string
	// Head is the revision being pushed.
	Head string
	// Branch is the destination branch name ("" skips the ref check).
	Branch string
	// Role is the custody the push goes out under.
	Role string
}

// OutboundCheckPush runs OutboundCheck over the ref, every commit message in the pushed range,
// the range's added lines and, on a target that is not known-private, the added lines of each
// commit in it. A failure to READ any of them is Unverifiable (exit 6), never a pass:
// could-not-check is not clean. Nor does it hide a finding in the rest: the branch, the
// messages and every changed file whose two sides could be read are checked first, and a
// finding there is a refusal.
func OutboundCheckPush(p OutboundPush) error {
	if p.Branch != "" {
		if err := OutboundCheck(OutboundWrite{Role: p.Role, Repo: p.Repo, Kind: OutboundKindRef,
			Fields: []OutboundField{{Name: "branch", Text: p.Branch}}}); err != nil {
			return err
		}
	}
	top, err := gitcore.Toplevel(p.Dir)
	if err != nil {
		return Unverifiable("outbound check: cannot locate the checkout to read the pushed range", err)
	}
	repo, err := gitcore.Open(top)
	if err != nil {
		return Unverifiable("outbound check: cannot open the checkout to read the pushed range", err)
	}
	var unread error // the first of what could not be read
	verdict := func(err error) error {
		if err == nil || unread == nil {
			return cmp.Or(err, unread)
		}
		return errors.Join(err, unread) // a refusal, and that it did not see everything
	}
	hashes, err := pushRangeHashes(repo, p.Base, p.Head)
	if err != nil {
		unread = Unverifiable(fmt.Sprintf("outbound check: cannot list the commits in %s..%s", p.Base, p.Head), err)
	}
	if outboundPublicLayers(p.Repo) {
		var brought []OutboundWrite
		for _, h := range hashes { // read them all first, so that a refusal can say what was not read
			fields, sources, ferr := commitFields(repo, h)
			if ferr != nil {
				unread = cmp.Or(unread, error(Unverifiable("outbound check: cannot read what commit "+shortHash(h)+" changes", ferr)))
			}
			if len(fields) > 0 {
				brought = append(brought, OutboundWrite{Role: p.Role, Repo: p.Repo, Kind: OutboundKindFile, Fields: fields,
					FileSources: sources, Commit: shortHash(h)})
			}
		}
		for _, w := range brought {
			if err := OutboundCheck(w); err != nil {
				return verdict(err)
			}
		}
	}
	for _, h := range hashes {
		msg, merr := repo.CommitMessage(h)
		if merr != nil {
			unread = cmp.Or(unread, error(Unverifiable("outbound check: cannot read commit "+shortHash(h)+"'s message", merr)))
			continue
		}
		if err := OutboundCheck(OutboundWrite{Role: p.Role, Repo: p.Repo, Kind: OutboundKindCommit,
			Fields: []OutboundField{{Name: "commit " + shortHash(h), Text: msg}}}); err != nil {
			return verdict(err)
		}
	}
	if len(hashes) == 0 && unread == nil {
		return nil // nothing new: the diff is empty by definition
	}
	var files []gitcore.ChangedFile
	base, err := repo.MergeBase(p.Base, p.Head)
	if err == nil {
		files, err = repo.ChangedFiles(base, p.Head, 0)
	}
	if err != nil {
		unread = cmp.Or(unread, error(Unverifiable(fmt.Sprintf("outbound check: cannot diff %s...%s", p.Base, p.Head), err)))
		files = gitcore.PartRead(files, err)
	}
	fields, sources := pushedFields(repo, p.Head, files)
	return verdict(OutboundCheck(OutboundWrite{Role: p.Role, Repo: p.Repo, Kind: OutboundKindFile, Fields: fields,
		FileSources: sources}))
}

// commitFields is pushedFields for what one commit itself brings. With an error it holds what
// could be read.
func commitFields(repo *gitcore.Repo, commit string) ([]OutboundField, map[string]string, error) {
	parents, err := repo.ParentHashes(commit)
	if err != nil {
		return nil, nil, err
	}
	if len(parents) == 0 {
		parents = []string{""} // a root commit brings its whole tree
	}
	var sides [][]gitcore.ChangedFile
	for _, parent := range parents {
		files, ferr := repo.ChangedFiles(parent, commit, 0)
		err = cmp.Or(err, ferr)
		sides = append(sides, gitcore.PartRead(files, ferr))
	}
	fields, sources := pushedFields(repo, commit, sides[0], sides[1:]...)
	return fields, sources, err
}

// pushedFields is the paths and the added lines that head brings, given what changed in it since
// a base. With more bases it is what head brings to all of them: a file that is the same in one
// of them is left out, and so is a line that is not an added one everywhere. Lines are compared by
// their text, so where that is unsure a line is read rather than skipped.
func pushedFields(repo *gitcore.Repo, head string, files []gitcore.ChangedFile, others ...[]gitcore.ChangedFile) ([]OutboundField, map[string]string) {
	var fields []OutboundField
	sources := map[string]string{}
	type side struct {
		file  gitcore.ChangedFile
		added map[string]bool
	}
	byPath := make([]map[string]side, len(others))
	for i, other := range others {
		byPath[i] = map[string]side{}
		for _, f := range other {
			added := map[string]bool{}
			for _, ln := range strings.Split(addedText(f.Hunks), "\n") {
				added[ln] = true
			}
			byPath[i][f.Path] = side{f, added}
		}
	}
nextFile:
	for _, f := range files {
		if f.Status == "D" {
			continue
		}
		text := addedText(f.Hunks)
		for _, other := range byPath {
			o, ok := other[f.Path]
			if !ok {
				continue nextFile
			}
			if o.file.Status == "M" {
				f.Status = "M"
			}
			f.ModeChanged = f.ModeChanged && o.file.ModeChanged
			lines := strings.Split(text, "\n")
			for i, ln := range lines {
				if !o.added[ln] {
					lines[i] = "" // blank, so that the others keep their line numbers
				}
			}
			if text = strings.Join(lines, "\n"); strings.Trim(text, "\n") == "" {
				text = ""
			}
		}
		if f.Status != "M" {
			fields = append(fields, OutboundField{Name: "path", Text: f.Path})
		} else if f.ModeChanged {
			fields = append(fields, OutboundField{Name: "path of a mode change", Text: f.Path})
		}
		fa := FileAdditions{Path: gitcore.ShownPath(f.Path), Text: text}
		if fa.Text == "" {
			continue
		}
		fields = append(fields, OutboundField{Name: fa.Path, Text: fa.Text})
		// Brief IDs need their original frontmatter (#2022). A known release
		// checksum needs its adjacent URL in the head blob (#4284). Missing
		// original bytes leave either admission closed.
		if isBriefPath(fa.Path) || mayContainReleasePin(fa.Text) {
			if src, rerr := repo.FileAt(head, fa.Path); rerr == nil {
				sources[fa.Path] = src
			}
		}
	}
	return fields, sources
}

// pushRangeHashes is `git rev-list base..head`: every commit reachable from head and not
// from base.
func pushRangeHashes(repo *gitcore.Repo, base, head string) ([]string, error) {
	baseAnc, err := repo.Log(base)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(baseAnc))
	for _, h := range baseAnc {
		seen[h] = true
	}
	headAnc, err := repo.Log(head)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, h := range headAnc {
		if !seen[h] {
			out = append(out, h)
		}
	}
	return out, nil
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// FileAdditions is one file's added lines from a unified diff.
type FileAdditions struct {
	// Path is the new-side path.
	Path string
	// New is true when the diff adds the file (or renames it to Path).
	New bool
	// Text holds the added lines at their new-file line numbers; every other line is blank.
	Text string
}

// maxPlacedLine bounds how far down a file added lines are placed at their real line
// numbers; an addition beyond it is appended after the placed ones (still checked, with an
// approximate :line) rather than allocating an arbitrarily long blank prefix.
const maxPlacedLine = 200000

// AddedLinesByFile parses a unified diff (any context width) into each file's ADDED lines.
// A removed or context line never appears in the result.
func AddedLinesByFile(diff string) []FileAdditions {
	var out []FileAdditions
	var cur *FileAdditions
	var lines []string
	var overflow []string
	inHunk := false
	newLine := 0
	flush := func() {
		if cur != nil {
			cur.Text = strings.Join(append(lines, overflow...), "\n")
			if strings.TrimSpace(cur.Text) != "" || cur.New {
				out = append(out, *cur)
			}
		}
		cur, lines, overflow, inHunk = nil, nil, nil, false
	}
	for _, ln := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(ln, "diff --git "):
			flush()
			cur = &FileAdditions{}
		case cur == nil:
			continue
		case !inHunk && strings.HasPrefix(ln, "+++ "):
			p := strings.TrimPrefix(ln, "+++ ")
			if p == "/dev/null" {
				cur.Path = ""
			} else {
				cur.Path = strings.TrimPrefix(p, "b/")
			}
		case !inHunk && (strings.HasPrefix(ln, "new file mode") || strings.HasPrefix(ln, "rename to ")):
			cur.New = true
		case strings.HasPrefix(ln, "@@"):
			inHunk = true
			newLine = hunkNewStart(ln)
		case inHunk && strings.HasPrefix(ln, "+"):
			if cur.Path == "" {
				continue
			}
			if newLine >= 1 && newLine <= maxPlacedLine {
				for len(lines) < newLine-1 {
					lines = append(lines, "")
				}
				if len(lines) == newLine-1 {
					lines = append(lines, ln[1:])
				} else {
					overflow = append(overflow, ln[1:])
				}
			} else {
				overflow = append(overflow, ln[1:])
			}
			newLine++
		case inHunk && strings.HasPrefix(ln, " "):
			newLine++
		}
	}
	flush()
	// A deleted file (new side /dev/null) has no path and nothing added.
	kept := out[:0]
	for _, f := range out {
		if f.Path != "" {
			kept = append(kept, f)
		}
	}
	return kept
}

// addedText is what AddedLinesByFile finds in the hunks of one file.
func addedText(hunks string) string {
	for _, f := range AddedLinesByFile("diff --git -\n+++ b/-\n" + hunks) {
		return f.Text
	}
	return ""
}

// hunkNewStart reads c from "@@ -a,b +c,d @@".
func hunkNewStart(h string) int {
	i := strings.Index(h, " +")
	if i < 0 {
		return 0
	}
	rest := h[i+2:]
	end := strings.IndexAny(rest, ", ")
	if end < 0 {
		end = len(rest)
	}
	n, err := strconv.Atoi(rest[:end])
	if err != nil {
		return 0
	}
	return n
}

// hunkOldStart reads a from "@@ -a,b +c,d @@".
func hunkOldStart(h string) int {
	i := strings.Index(h, " -")
	if i < 0 {
		return 0
	}
	rest := h[i+2:]
	end := strings.IndexAny(rest, ", ")
	if end < 0 {
		end = len(rest)
	}
	n, err := strconv.Atoi(rest[:end])
	if err != nil {
		return 0
	}
	return n
}

// DiffSide says which version of a file a diff line belongs to: an added or context line
// lives in the new (head) file, a removed line in the old (base) file.
type DiffSide string

const (
	DiffSideAdded   DiffSide = "added"
	DiffSideRemoved DiffSide = "removed"
	DiffSideContext DiffSide = "context"
)

// DiffLineRef locates one line of DiffLineIndex's stripped text in the file it came from.
// Path is the new-side path for added and context lines and the old-side path for removed
// lines (so a deleted file's lines name the file that was deleted). FileLine is the 1-based
// line in that side's file, or 0 when it is not known: a hunk header, a line under a
// malformed hunk header, a line past maxPlacedLine, a "\ No newline" marker, or text outside
// any file. A 0 is reported as unknown and never guessed. Side is empty for a line that is
// not file content.
type DiffLineRef struct {
	Path     string
	Side     DiffSide
	FileLine int
	// Only on the first hunk header of an actual Git addition. The range
	// alone could also describe an insertion at the top of an existing file.
	newFile bool
}

// reHunkHeader matches the deterministic RANGE part of a unified-diff hunk header —
// `@@ -27,5 +27,5 @@` — and nothing after it. Group 1 is the part that is kept; whatever
// follows on the line is git's funcname. Written to be strict: if a line does not match,
// it is kept WHOLE and scanned, so a malformed or unfamiliar header can only ever cause
// MORE scanning, never less.
var reHunkHeader = regexp.MustCompile(`^(@@ -[0-9]+(?:,[0-9]+)? \+[0-9]+(?:,[0-9]+)? @@)`)

// DiffLineIndex strips git-GENERATED text from a unified diff and, in the same pass, records
// where every kept line came from. refs[i] describes line i+1 of stripped, so a scan finding
// on stripped text maps to a file, a line in it and a side by one lookup.
//
// The strip is deskpr's branch-diff surface: header mode (entered at `^diff --git `) drops
// every line until the first `^@@ `; a well-formed hunk header keeps only its range (the
// funcname tail is a truncated copy of a file line, #328); every content line keeps its
// text with the one-character unified-diff marker removed (#781). Text that never presents
// a `diff --git ` line is not git output and passes through whole.
func DiffLineIndex(diff string) (stripped string, refs []DiffLineRef) {
	lines := strings.Split(diff, "\n")
	kept := make([]string, 0, len(lines))
	refs = make([]DiffLineRef, 0, len(lines))
	inHeader, isGitOutput := false, false
	var addedFile, nullBase bool
	oldPath, newPath := "", ""
	oldLine, newLine := 0, 0 // 0: not known (no well-formed hunk header for this file yet)
	mk := func(side DiffSide, path string, n int) DiffLineRef {
		if n < 1 || n > maxPlacedLine {
			n = 0
		}
		return DiffLineRef{Path: path, Side: side, FileLine: n}
	}
	for _, ln := range lines {
		if strings.HasPrefix(ln, "diff --git ") {
			inHeader, isGitOutput = true, true
			oldPath, newPath, oldLine, newLine = "", "", 0, 0
			addedFile, nullBase = false, false
			continue
		}
		if inHeader && strings.HasPrefix(ln, "@@ ") {
			inHeader = false
		}
		if inHeader {
			switch {
			case strings.HasPrefix(ln, "new file mode "):
				addedFile = true
			case strings.HasPrefix(ln, "--- "):
				nullBase = ln == "--- /dev/null"
				oldPath = diffSidePath(strings.TrimPrefix(ln, "--- "), "a/")
			case strings.HasPrefix(ln, "+++ "):
				newPath = diffSidePath(strings.TrimPrefix(ln, "+++ "), "b/")
			}
			continue
		}
		ref := DiffLineRef{}
		if isGitOutput {
			if m := reHunkHeader.FindStringSubmatch(ln); m != nil {
				ln = m[1]
				// A side that starts at 0 ("-0,0" for a new file, "+0,0" for a deleted one)
				// has no lines, and a 0 counter never numbers one.
				oldLine, newLine = hunkOldStart(ln), hunkNewStart(ln)
				ref = DiffLineRef{Path: newPath, newFile: addedFile && nullBase && newPath != ""}
				addedFile = false
			} else if strings.HasPrefix(ln, "@@ ") {
				addedFile = false
				// A malformed hunk header: kept whole, and nothing after it is numbered.
				oldLine, newLine = 0, 0
				ref = DiffLineRef{Path: newPath}
			} else if len(ln) > 0 && (ln[0] == '+' || ln[0] == '-' || ln[0] == ' ') {
				removedPath := oldPath
				if removedPath == "" {
					removedPath = newPath
				}
				addedPath := newPath
				if addedPath == "" {
					addedPath = oldPath
				}
				switch ln[0] {
				case '+':
					ref = mk(DiffSideAdded, addedPath, newLine)
					newLine = advanceDiffLine(newLine)
				case '-':
					ref = mk(DiffSideRemoved, removedPath, oldLine)
					oldLine = advanceDiffLine(oldLine)
				default:
					ref = mk(DiffSideContext, addedPath, newLine)
					oldLine, newLine = advanceDiffLine(oldLine), advanceDiffLine(newLine)
				}
				ln = ln[1:]
			} else if newPath != "" || oldPath != "" {
				p := newPath
				if p == "" {
					p = oldPath
				}
				ref = DiffLineRef{Path: p}
			}
		}
		kept = append(kept, ln)
		refs = append(refs, ref)
	}
	return strings.Join(kept, "\n"), refs
}

// advanceDiffLine moves a hunk line counter past one line; a counter that is not known (0)
// stays 0, so no line under it is ever numbered.
func advanceDiffLine(n int) int {
	if n > 0 {
		return n + 1
	}
	return n
}

// diffSidePath reads the path from a `--- ` / `+++ ` header value: "/dev/null" is no path,
// and git's a/ or b/ prefix is dropped (the same reading AddedLinesByFile makes of +++).
// It assumes the in-process (go-git) encoder's output, which writes paths raw: the git
// CLI's C-style quoted form (the path in double quotes, with backslash escapes) is not
// unquoted, so such a path would be reported with its quotes and escapes as they appear
// in the header.
func diffSidePath(v, prefix string) string {
	if v == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(v, prefix)
}
