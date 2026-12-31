package main

import (
	"slices"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// trustahead.go — the trust gate's two questions, asked for many inbound items of a repository at
// once.
//
// A pass presents up to replayCap retained events for every repository, again and again until each
// is discharged, and the gate asked the forge about each of them by itself. What it asks and when
// stay as they were: who wrote the issue, then the thread of those whose author is not trusted, read
// from the forge after the poll and before anything is queued. Nothing here is kept from the poll or
// from an earlier pass.

// aheadRepo is what one repository's shared reads gave.
type aheadRepo struct {
	authors map[int]string
	threads map[int]*deskkit.TrustPayload
	spent   error // the forge's limit is used up, so asking item by item is no use
}

// forgeTrustProbeFor is forgeTrustProbe for the items of one pass. An item that a shared answer does
// not give whole, for whatever reason, is asked for by itself, so its verdict and its reason are those
// of its own read, and one bad item takes no other with it. A repository is read when its first item
// is judged.
func forgeTrustProbeFor(resolve func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error), items []Inbound) TrustProbe {
	if resolve == nil {
		resolve = forgeFor
	}
	alone := forgeTrustProbe(resolve)
	numbers := map[string][]int{}
	for _, it := range items {
		numbers[it.Repo] = append(numbers[it.Repo], it.Number)
	}
	read := map[string]*aheadRepo{}
	return func(repo string, number int) (string, time.Time, []deskkit.ContentEvent, bool, error) {
		r, ok := read[repo]
		if !ok {
			r = readTrustAhead(resolve, repo, numbers[repo])
			read[repo] = r
		}
		if author, ok := r.authors[number]; ok {
			if deskkit.TrustedAuthor(author) {
				return author, time.Time{}, nil, true, nil
			}
			if tp := r.threads[number]; tp != nil {
				return author, tp.BodyEdited, tp.Events, tp.Complete, nil
			}
		}
		if r.spent != nil {
			return r.authors[number], time.Time{}, nil, false, r.spent
		}
		return alone(repo, number)
	}
}

func readTrustAhead(resolve func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error), repo string, numbers []int) *aheadRepo {
	out := &aheadRepo{authors: map[int]string{}, threads: map[int]*deskkit.TrustPayload{}}
	if len(numbers) < 2 {
		return out
	}
	f, fr, err := resolve(repo)
	if err != nil || !deskkit.CanBatchItems(f) {
		return out // each item's own read says why, or reads as before
	}
	var untrusted []int
	out.each(f, fr, deskkit.ItemIssue, numbers, func(n int, r deskkit.ItemRead) {
		if r.Issue == nil || r.Issue.IsPullRequest || r.Issue.Author.Login == "" {
			return
		}
		out.authors[n] = r.Issue.Author.Login
		if !deskkit.TrustedAuthor(r.Issue.Author.Login) {
			untrusted = append(untrusted, n)
		}
	})
	slices.Sort(untrusted)
	out.each(f, fr, deskkit.ItemIssueTrust, untrusted, func(n int, r deskkit.ItemRead) { out.threads[n] = r.Trust })
	return out
}

// each hands on the items that were read, a hundred to a request, one request after the other.
func (a *aheadRepo) each(f deskkit.Forge, fr deskkit.ForgeRepo, kind deskkit.ItemKind, numbers []int, take func(int, deskkit.ItemRead)) {
	for start := 0; start < len(numbers) && a.spent == nil; start += deskkit.BatchSize(kind) {
		group := numbers[start:min(start+deskkit.BatchSize(kind), len(numbers))]
		answered := false
		for n, r := range deskkit.ReadItems(f, fr, kind, group) {
			switch {
			case r.Err == nil:
				answered = true
				take(n, r)
			case deskkit.ForgeLimitSpent(r.Err):
				a.spent = r.Err
			}
		}
		if !answered {
			return
		}
	}
}
