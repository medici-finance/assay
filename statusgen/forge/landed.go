package forge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"
)

// Landed is a merged pull request and when its work began.
type Landed struct {
	Number int
	Merge  string    // the commit it landed as
	Began  time.Time // when its first commit was made; zero where the forge does not tell
	Opened time.Time
	Merged time.Time
	Why    string // why its commits could not be read
}

// ReadLanded reads the pull requests that were merged into a branch since a time, oldest merge first,
// except those that skip names. What it could not read is in unread and not in the list.
func ReadLanded(ctx context.Context, n Need, into string, since time.Time, skip func(pr int) bool) (list []Landed, unread []string) {
	if n.Repo == "" {
		return nil, []string{"the repository is not known"}
	}
	r := n.reader(&usage{})
	l, err := r.list(ctx, "merged")
	if err != nil {
		return nil, []string{plain(err.Error())}
	}
	var nums []int
	for _, c := range l.Changes {
		if at, err := time.Parse(time.RFC3339, c.MergedAt); err != nil || c.BaseRef == "" {
			unread = append(unread, fmt.Sprintf("#%d: the list does not say when and into which branch it was merged", c.Number))
		} else if c.BaseRef == into && !at.Before(since) && !skip(c.Number) {
			nums = append(nums, c.Number)
		}
	}
	if l.Incomplete { // the ones that are left out changed before the last one here did
		last := time.Time{}
		if k := len(l.Changes); k > 0 {
			last, _ = time.Parse(time.RFC3339, l.Changes[k-1].UpdatedAt)
		}
		if last.IsZero() || !last.Before(since) {
			unread = append(unread, fmt.Sprintf("only the %d merged pull requests that changed last were read", len(l.Changes)))
		}
	}
	slices.Sort(nums)
	nums = slices.Compact(nums)
	landed := map[int]*Landed{}
	r.items(ctx, "change", "--change", nums, func(it item) error {
		if it.Change == nil {
			return errNoAnswer
		}
		opened, err1 := time.Parse(time.RFC3339, it.Change.CreatedAt)
		merged, err2 := time.Parse(time.RFC3339, it.Change.MergedAt)
		if err1 != nil || err2 != nil {
			return errors.New("the read does not say when it was opened and merged")
		}
		landed[it.Number] = &Landed{Number: it.Number, Merge: it.Change.MergeCommitSHA, Opened: opened.UTC(), Merged: merged.UTC()}
		return nil
	})
	r.items(ctx, "change-commits", "--change", slices.Collect(maps.Keys(landed)), func(it item) (err error) {
		landed[it.Number].Began, err = it.began()
		return err
	})
	if len(r.f.Down) > 0 { // another time it may work, and what is written stays
		return nil, append(unread, r.f.Down...)
	}
	for _, n := range nums {
		num := strconv.Itoa(n)
		if why, bad := r.f.Missing["change change "+num]; bad {
			unread = append(unread, "#"+num+": "+plain(why))
		} else {
			landed[n].Why = plain(r.f.Missing["change-commits change "+num])
			list = append(list, *landed[n])
		}
	}
	slices.SortFunc(list, func(a, b Landed) int { return cmp.Or(a.Merged.Compare(b.Merged), a.Number-b.Number) })
	return list, unread
}

// began is when the first commit was made. One that is not listed or has no date may be the first.
func (it item) began() (first time.Time, err error) {
	c := it.ChangeCommits
	if c == nil || c.Commits == nil {
		return first, errNoAnswer
	} else if !c.Complete {
		return first, nil
	}
	for _, s := range *c.Commits {
		at, err := time.Parse(time.RFC3339, s.AuthoredAt)
		if err != nil {
			return time.Time{}, nil
		}
		if first.IsZero() || at.Before(first) {
			first = at.UTC()
		}
	}
	return first, nil
}
