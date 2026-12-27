package convert

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Delivered is a merge that carried the work of a brief, which history alone does not tie to it.
type Delivered struct {
	Repo     string        `json:"repo"` // the name of the repository the brief is in
	Brief    fact.ID       `json:"brief"`
	At       time.Time     `json:"at"` // of a merge in another repository; what landed here has its own
	Delivery fact.Delivery `json:"delivery"`
	Evidence string        `json:"evidence"`
}

// ReadDelivered reads LIST=REVIEW. A delivery that no second reader let through is not taken.
func ReadDelivered(arg string) (out []Delivered, err error) {
	file, review, _ := strings.Cut(arg, "=")
	if _, err = readJSON(file, &out, true); err != nil {
		return nil, err
	}
	var said []struct {
		Repo    string  `json:"repo"`
		Brief   fact.ID `json:"brief"`
		Merge   string  `json:"merge"`
		Verdict string  `json:"verdict"`

		Entry Delivered `json:"entry"` // all that he read
	}
	if review != "" {
		if _, err = readJSON(review, &said, false); err != nil {
			return nil, err
		}
	}
	for _, d := range out {
		ok := 0
		for _, v := range said {
			if v.Repo == d.Repo && v.Brief == d.Brief && v.Merge == d.Delivery.Merge {
				if v.Verdict != "ok" {
					return nil, fmt.Errorf("%s: its reader does not let the delivery of %s through (%s)", file, d.Brief, v.Verdict)
				}
				if !reflect.DeepEqual(v.Entry, d) {
					return nil, fmt.Errorf("%s: the delivery of %s is another one than its reader saw; have it read again, with the whole entry in the review", file, d.Brief)
				}
				ok++
			}
		}
		if ok == 0 {
			return nil, fmt.Errorf("%s: nobody reviewed the delivery of %s by %s", file, d.Brief, d.Delivery.Merge)
		}
	}
	return out, nil
}

// deliver puts them on record before anything asks what changed since the work came. What a sentence
// alone had named for such a brief was a guess and goes.
func deliver(t *tree.Tree, list []Delivered, rep *Report) error {
	if len(list) > 0 && (t.Assumed || t.Repo == "") {
		return errors.New("nothing in this checkout names its repository, so it is not known which deliveries are in it: add the remote origin")
	}
	for _, d := range list {
		if !strings.EqualFold(d.Repo, path.Base(t.Repo)) {
			continue
		}
		b := t.ByID[d.Brief]
		if why := carries(t, b, d); why != "" {
			return fmt.Errorf("the delivery of %s by %s: %s", d.Brief, d.Delivery.Merge, why)
		}
		if i := onRecord(b, d); i >= 0 {
			b.Events = slices.Clone(b.Events)
			now := *b.Events[i].Delivery
			now.Pushed = d.Delivery.Pushed
			b.Events[i].Delivery = &now
			rep.Delivered = append(rep.Delivered, fmt.Sprintf("%s by %s#%d (%s) was on record; new is who pushed %d of its commits: %s", b.ID, d.Delivery.Repo, d.Delivery.PR, d.Delivery.Merge, len(now.Pushed), d.Evidence))
			continue
		}
		e := fact.Event{V: 1, Kind: fact.KDelivery, Brief: b.ID, At: d.At.UTC(), By: d.Delivery.Author, Basis: fact.Imported, Note: d.Evidence, Delivery: &d.Delivery}
		if strings.EqualFold(d.Delivery.Repo, t.Repo) {
			c := t.Git.ByHash[d.Delivery.Merge]
			e.Commit, e.At = c.Hash, c.At.UTC()
		}
		b.Events = append(slices.DeleteFunc(slices.Clone(b.Events), func(x fact.Event) bool {
			return x.Kind == fact.KDelivery && x.Basis == fact.Inferred && x.Note == "named"
		}), e)
		slices.SortStableFunc(b.Events, func(x, y fact.Event) int { return x.At.Compare(y.At) })
		b.State = fact.Reduce(b.Checks, b.Events)
		rep.Delivered = append(rep.Delivered, fmt.Sprintf("%s by %s#%d (%s): %s", b.ID, d.Delivery.Repo, d.Delivery.PR, d.Delivery.Merge, d.Evidence))
	}
	return nil
}

var hash = regexp.MustCompile(`^[0-9a-f]{40}$`)

func carries(t *tree.Tree, b *tree.Brief, d Delivered) string {
	switch {
	case b == nil || b.Stream == nil || b.Stream.Native || b.State.Status.Rank() < fact.Implemented.Rank():
		return "there is no delivered brief of this name to convert"
	case !hash.MatchString(d.Delivery.Merge) || d.Delivery.Repo == "" || d.Delivery.PR == 0 || d.Delivery.Author.UID <= 0 || d.At.IsZero() || strings.TrimSpace(d.Evidence) == "":
		return "give the repository, the pull request, the whole hash, the time, the author with his number, and the evidence"
	case len(d.Delivery.Pushed) == 0 && onRecord(b, d) >= 0:
		return "it is on record"
	case onRecord(b, d) >= 0:
		if on := b.Events[onRecord(b, d)].Delivery; len(on.Pushed) > 0 {
			return "the record says already who pushed its commits"
		} else if on.Author.UID != 0 && on.Author.UID != d.Delivery.Author.UID || on.PR != 0 && on.PR != d.Delivery.PR {
			return "the record names another author or another pull request"
		}
	case !strings.EqualFold(d.Delivery.Repo, t.Repo):
		if len(d.Delivery.Pushed) > 0 {
			return "who pushed its commits can only be said of a merge in this repository"
		}
		return ""
	}
	for _, c := range t.Git.Chain() {
		if c.Hash == d.Delivery.Merge {
			if c.PR != 0 && c.PR != d.Delivery.PR {
				return "history has another pull request for it"
			}
			return pushed(t.Git, c, d.Delivery.Pushed)
		}
	}
	return "it is not a landing on this branch"
}

func onRecord(b *tree.Brief, d Delivered) int {
	return slices.IndexFunc(b.Events, func(e fact.Event) bool {
		return e.Kind == fact.KDelivery && e.Delivery != nil && e.Basis != fact.Inferred && e.Delivery.Merge == d.Delivery.Merge
	})
}

// pushed refuses what the gate would not count. An id in the commit itself always wins, and a
// name or an address in it is only typed, so somebody has to look into the commit.
func pushed(g *tree.Git, merge *tree.Commit, list []fact.Pushed) string {
	for i, p := range list {
		c := g.ByHash[p.Commit]
		squashed := c == nil && len(merge.Parents) < 2 // only the forge still has the commits it was made of
		switch {
		case !hash.MatchString(p.Commit) || !squashed && (c == nil || g.Landing[c] != merge):
			return "it did not bring in the commit " + p.Commit
		case slices.ContainsFunc(list[:i], func(o fact.Pushed) bool { return o.Commit == p.Commit }):
			return "it names twice who pushed " + p.Commit
		case !squashed && c.Author.UID != 0:
			return "the commit " + p.Commit + " names its author itself"
		case p.By.UID <= 0 || p.By.Login == "":
			return "give the account that pushed " + p.Commit + " with its number"
		case strings.TrimSpace(p.Seen) == "":
			return "say under seen what a reader found in the commit " + p.Commit
		}
	}
	return ""
}
