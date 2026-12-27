package main

import (
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A rename can have two consecutive brief entries in the evaluation.
type pendingBrief struct {
	first          int
	path, previous string
}

// Copy the IDs by value, independent of any later refresh of the forge object.
type changeRevisions struct{ base, head string }

// readRevisions also returns how many files the forge counts in the change, -1 when that is unread.
func readRevisions(fg deskkit.Forge, repo deskkit.ForgeRepo, number int) (at changeRevisions, files int) {
	pr, err := fg.GetPullRequest(repo, number)
	if err != nil || pr == nil {
		return at, -1
	}
	if deskkit.IsFullSHA(pr.BaseSHA) && deskkit.IsFullSHA(pr.HeadSHA) {
		at = changeRevisions{pr.BaseSHA, pr.HeadSHA}
	}
	return at, pr.ChangedFiles
}

// typedChecks reports whether a brief at the head keeps its checks in its frontmatter, where a
// diff names no section around an edit. A brief that cannot be read counts as one that does.
// Without a known head the default branch answers: moving the checks shows in the diff itself.
func typedChecks(fg deskkit.Forge, repo deskkit.ForgeRepo, path, head string) bool {
	if head == "" {
		head, _ = fg.RepoDefaultBranch(repo)
	}
	f, err := fg.ReadFile(repo, deskkit.ReadFileInput{File: path, Ref: head})
	if err != nil || f == nil || !f.Exists || f.Kind != deskkit.FileKindRegular {
		return true
	}
	_, native, err := briefstore.Checks(string(f.Content))
	return native || err != nil
}

// Only an identical Verify section at both revisions can clear a pending brief.
// The executors read every cell of every row, Shell and Env included, so the
// whole section text is compared, never a subset of parsed cells. A table that
// does not parse stays protected. All pending briefs share a
// single checked base and head pair. On GitHub the base revision is the
// base branch tip rather than the merge-base: a later main edit to the same
// section then labels the change, which fails safe.
// Each pending brief gets one outcome line naming why it cleared or stayed.
func resolveBriefs(fg deskkit.Forge, repo deskkit.ForgeRepo, number int, before changeRevisions, entries []FileEntry, pending []pendingBrief) []string {
	var outcomes []string
	note := func(b pendingBrief, outcome string) {
		outcomes = append(outcomes, "verify-comparison: "+b.path+" "+outcome)
	}
	after, _ := readRevisions(fg, repo, number)
	if before == (changeRevisions{}) || before != after {
		reason := "could-not-compare (change revisions unavailable)"
		if before.base != "" && after.base != "" {
			reason = "could-not-compare (base or head moved)"
		}
		for _, b := range pending {
			note(b, reason)
		}
		return outcomes
	}
	section := func(path, ref string) (string, bool) {
		f, err := fg.ReadFile(repo, deskkit.ReadFileInput{File: path, Ref: ref})
		if err != nil || f == nil || !f.Exists || f.Kind != deskkit.FileKindRegular {
			return "", false
		}
		rows, text, err := readChecks(string(f.Content))
		return text, err == nil && len(rows) > 0
	}
	for _, b := range pending {
		from := b.path
		if b.previous != "" {
			from = b.previous
		}
		base, ok := section(from, before.base)
		if !ok {
			note(b, "could-not-compare (base Verify table unreadable)")
			continue
		}
		head, ok := section(b.path, before.head)
		if !ok {
			note(b, "could-not-compare (head Verify table unreadable)")
			continue
		}
		if base != head {
			note(b, "changed")
			continue
		}
		note(b, "unchanged")
		entries[b.first].VerifySectionTouched = false
		if from != b.path && isBriefPath(from) {
			entries[b.first+1].VerifySectionTouched = false
		}
	}
	return outcomes
}
