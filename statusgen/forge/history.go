package forge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// openChanges lists the open pull requests, and the files that each touches when asked.
func (r *reader) openChanges(ctx context.Context) {
	open := r.changes(ctx, "open", "open-prs")
	if !r.Files {
		return
	}
	r.items(ctx, "change-files", "--change", open, func(it item) error {
		if it.ChangeFiles == nil {
			return errNoAnswer
		}
		pr := r.f.PRs[it.Number]
		pr.Files = tree.Read[string]()
		for _, f := range it.ChangeFiles.Files {
			pr.Files.Add(f.Filename)
			if f.PreviousFilename != "" {
				pr.Files.Add(f.PreviousFilename)
			}
		}
		pr.MoreFiles = max(0, it.ChangeFiles.ChangedFiles-len(it.ChangeFiles.Files))
		return nil
	})
}

// labels reads who put which label on each issue and who took it off, and gives those it read to
// the end.
func (r *reader) labels(ctx context.Context, issues []int) map[int]bool {
	labels := map[int]bool{}
	r.items(ctx, "label-events", "--issue", issues, func(it item) error {
		i := r.f.Issues[it.Number]
		switch {
		case i == nil:
			return errors.New("the issue itself was not read")
		case it.LabelEvents == nil:
			return errNoAnswer
		case !it.LabelEvents.Complete:
			return errors.New("there are more label events than one read returns")
		}
		log := tree.Read[tree.LabelEvent]()
		for _, e := range it.LabelEvents.Events {
			if (account{Login: e.ActorLogin, ID: e.ActorID}).half() {
				return errHalf
			}
			at, _ := time.Parse(time.RFC3339, e.CreatedAt) // zero says that it did not read
			log.Add(tree.LabelEvent{Label: e.Label, By: fact.Actor{Login: e.ActorLogin, UID: e.ActorID}, At: at, Removed: e.Removed, Via: e.Via})
		}
		i.LabelLog, labels[it.Number] = log, true
		return nil
	})
	return labels
}

// history reads the edits of each issue. Only one whose comments, edits and labels were all read to
// the end is marked as known.
func (r *reader) history(ctx context.Context, issues []int, labels map[int]bool) {
	r.items(ctx, "trust", "--issue", issues, func(it item) error {
		i := r.f.Issues[it.Number]
		switch {
		case i == nil:
			return errors.New("the issue itself was not read")
		case it.Trust == nil || !it.Trust.BodyHistoryKnown:
			return errors.New("the edit history of the text is not known")
		}
		if at := it.Trust.BodyEditedAt; at != "" {
			var err error
			if i.BodyEdited, err = time.Parse(time.RFC3339, at); err != nil {
				return fmt.Errorf("the time of its last edit does not read: %w", err)
			}
		}
		_, read := i.Comments.All()
		i.History = labels[it.Number] && read
		return nil
	})
}

// cardLabel is on every sign-off card.
const cardLabel = "verify-gate"

const (
	bugLabel      = "bug" // on every issue that reports a fault
	decisionLabel = tree.AsksAPerson
)

// labelled lists every issue with a label, open or closed. What is missing is noted under area.
func (r *reader) labelled(ctx context.Context, label, area, what string) []forgeread.Issue {
	var env struct {
		Schema int `json:"schema"`
		Repos  []struct {
			Repo       string            `json:"repo"`
			Issues     []forgeread.Issue `json:"issues"`
			Incomplete bool              `json:"incomplete"`
		} `json:"repos"`
		Partial []forgeread.Unavailable `json:"partial"`
	}
	raw, err := r.Run(ctx, "deskread", "issue-list", "--repo", r.Repo, "--state", "all", "--label", label)
	if err == nil {
		err = decode(raw, &env, &env.Schema)
	}
	if err != nil {
		r.lost("issue-list", area, err.Error())
		return nil
	}
	why := "the read answered nothing for this repository"
	for _, u := range env.Partial {
		why = u.Reason
	}
	for _, rp := range env.Repos {
		if !strings.EqualFold(rp.Repo, r.Repo) {
			continue
		}
		if rp.Incomplete {
			r.f.Missing[area] = "there are more " + what + " than one read returns"
		}
		return rp.Issues
	}
	r.lost("issue-list", area, why)
	return nil
}

func (r *reader) dated(i forgeread.Issue) *tree.Issue {
	at := r.f.Issues[i.Number]
	if at == nil {
		at = &tree.Issue{Number: i.Number}
		r.f.Issues[i.Number] = at
	}
	at.Created = i.Created()
	at.Closed, _ = time.Parse(time.RFC3339, i.ClosedAt)
	return at
}

// listed are the issues with a label, by number.
func (r *reader) listed(ctx context.Context, label, area, what string) (out tree.List[int]) {
	nums := []int{}
	for _, i := range r.labelled(ctx, label, area, what) {
		at := r.dated(i)
		at.Title, at.State = i.Title, i.State
		nums = append(nums, i.Number)
	}
	if r.f.Missing[area] == "" {
		out = tree.Read(nums...)
	}
	return out
}

// signOffs lists the sign-off cards of the briefs asked about. The title only says which to read;
// what a card is about is in its text.
func (r *reader) signOffs(ctx context.Context) (nums []int) {
	if len(r.Cards) == 0 {
		return nil
	}
	for _, i := range r.labelled(ctx, cardLabel, "cards", "sign-off cards") {
		if slices.ContainsFunc(strings.Fields(i.Title), func(w string) bool { return slices.Contains(r.Cards, w) }) {
			nums = append(nums, i.Number)
			r.dated(i)
		}
	}
	return nums
}

func (r *reader) states(it item) error {
	i := r.f.Issues[it.Number]
	switch {
	case i == nil:
		return errors.New("the issue itself was not read")
	case it.IssueStates == nil:
		return errNoAnswer
	case !it.IssueStates.Complete:
		return errors.New("the read did not return every close and reopen")
	}
	out := []tree.StateEvent{}
	for _, e := range it.IssueStates.Events {
		at, err := time.Parse(time.RFC3339, e.CreatedAt)
		if err != nil || e.Kind != "closed" && e.Kind != "reopened" {
			return fmt.Errorf("a close or reopen does not read: %q at %q", e.Kind, e.CreatedAt)
		}
		ev := tree.StateEvent{Closed: e.Kind == "closed", At: at, Reason: e.Reason, Via: e.Via}
		if e.Actor != nil {
			ev.By = e.Actor.actor()
		}
		out = append(out, ev)
	}
	slices.SortStableFunc(out, func(a, b tree.StateEvent) int { return a.At.Compare(b.At) })
	i.States = tree.Read(out...)
	return nil
}
