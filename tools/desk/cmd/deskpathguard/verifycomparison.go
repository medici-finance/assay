package main

import (
	"slices"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A rename can have two consecutive brief entries in the evaluation.
type pendingBrief struct {
	first          int
	path, previous string
}

// Only a complete comparison of the same rows can clear a pending brief.
// Resolve both revisions once for the change, never from mutable branch names.
func resolveBriefs(fg deskkit.Forge, repo deskkit.ForgeRepo, number int, entries []FileEntry, pending []pendingBrief) {
	pr, err := fg.GetPullRequest(repo, number)
	if err != nil || pr == nil || !deskkit.IsFullSHA(pr.BaseSHA) || !deskkit.IsFullSHA(pr.HeadSHA) {
		return
	}
	table := func(path, ref string) ([]verifyRow, bool) {
		f, err := fg.ReadFile(repo, deskkit.ReadFileInput{File: path, Ref: ref})
		if err != nil || f == nil || !f.Exists || f.Kind != deskkit.FileKindRegular {
			return nil, false
		}
		rows, err := parseVerifyTable(extractVerifySection(string(f.Content)))
		return rows, err == nil
	}
	for _, b := range pending {
		from := b.path
		if b.previous != "" {
			from = b.previous
		}
		base, ok := table(from, pr.BaseSHA)
		if !ok {
			continue
		}
		head, ok := table(b.path, pr.HeadSHA)
		if !ok || !slices.Equal(base, head) {
			continue
		}
		entries[b.first].VerifySectionTouched = false
		if from != b.path && isBriefPath(from) {
			entries[b.first+1].VerifySectionTouched = false
		}
	}
}
