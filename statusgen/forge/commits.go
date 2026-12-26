package forge

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
)

type signed struct {
	Repo       string   `json:"repo"`
	SHA        string   `json:"sha"`
	AuthoredAt string   `json:"authoredAt"`
	Verified   word     `json:"verified"`
	Author     *account `json:"author"`
	Committer  *account `json:"committer"`
	Changes    *[]struct {
		Number int      `json:"number"`
		Merge  string   `json:"mergeCommitSha"`
		Author *account `json:"author"`
	} `json:"changes"`
	Reason string `json:"reason"`
}

// word is what the forge says of a signature. Null is an answer too: the read of GitLab
// says nothing of signatures, and then nothing is confirmed. A read that leaves it out answered nothing.
type word struct{ said, yes, mute bool }

func (w *word) UnmarshalJSON(raw []byte) error {
	w.said, w.mute = true, string(raw) == "null"
	return json.Unmarshal(raw, &w.yes) // null leaves it false
}

var errNoWord = errors.New("the read does not say whether a signature was checked")

func (s signed) commit() (*tree.Signed, error) {
	if !s.Verified.said {
		return nil, errNoWord
	}
	c := &tree.Signed{SHA: s.SHA, Verified: s.Verified.yes, Mute: s.Verified.mute}
	if s.Author != nil {
		c.Author = s.Author.actor()
	}
	if s.Committer != nil {
		c.Committer = s.Committer.actor()
	}
	return c, nil
}

// commits reads who made a commit, and for one that a squash merge wrote who made its parts and
// which pull requests held them: a part may be the squash of another pull request again.
func (r *reader) commits(ctx context.Context) {
	r.f.Commits = map[string]*tree.Signed{}
	for next := r.Commits; len(next) > 0; {
		next = r.commitsAndParts(ctx, next)
	}
}

func (r *reader) commitsAndParts(ctx context.Context, shas []string) (inside []string) {
	left := map[string]string{}
	args := []string{"commit", "--repo", r.Repo}
	for _, h := range slices.Compact(slices.Sorted(slices.Values(shas))) {
		args = append(args, "--sha", h)
		left[h] = "the read answered nothing for it"
	}
	all := len(left)
	var env struct {
		Schema  int      `json:"schema"`
		Commits []signed `json:"commits"`
		Partial []signed `json:"partial"`
	}
	raw, err := r.Run(ctx, "deskread", args...)
	if err == nil {
		err = decode(raw, &env, &env.Schema)
	}
	if err != nil {
		for h := range left {
			left[h] = err.Error()
		}
		env.Commits, env.Partial = nil, nil
	}
	for _, p := range env.Partial {
		if _, asked := left[p.SHA]; asked && strings.EqualFold(p.Repo, r.Repo) {
			left[p.SHA] = cmp.Or(p.Reason, "the read gave no reason")
		}
	}
	squashed := map[int]*tree.Signed{}
	for _, s := range env.Commits {
		if _, asked := left[s.SHA]; !asked || !strings.EqualFold(s.Repo, r.Repo) {
			continue
		}
		if s.Changes == nil {
			left[s.SHA] = "the read does not say which pull requests hold it"
			continue
		}
		c, err := s.commit()
		if err != nil {
			left[s.SHA] = err.Error()
			continue
		}
		c.Changes = tree.Read[tree.Change]()
		for _, x := range *s.Changes {
			ch := tree.Change{Number: x.Number, Merge: x.Merge}
			if x.Author != nil {
				ch.Opener = x.Author.actor()
			}
			c.Changes.Add(ch)
			if x.Merge == s.SHA {
				squashed[x.Number] = c
			}
		}
		r.f.Commits[s.SHA] = c
		delete(left, s.SHA)
	}
	if len(left) == all && (err != nil || all > 1) {
		r.lost("commit", "", left[args[len(args)-1]])
	}
	for h, why := range left {
		if strings.Contains(why, limitSpent) && len(r.f.Down) == 0 {
			r.lost("commit", "", why)
		}
		r.f.Missing["commit "+h] = why
	}
	var nums []int
	for n := range squashed {
		nums = append(nums, n)
	}
	r.items(ctx, "change-commits", "--change", nums, func(it item) error {
		c := it.ChangeCommits
		switch {
		case c == nil || c.Commits == nil:
			return errNoAnswer
		case !c.Complete:
			return errors.New("#" + strconv.Itoa(it.Number) + " has more commits than one read returns")
		}
		parts := tree.Read[tree.Signed]()
		for _, s := range *c.Commits {
			p, err := s.commit()
			if err != nil {
				return err
			}
			parts.Add(*p)
			if r.f.Commits[p.SHA] == nil && r.f.Missing["commit "+p.SHA] == "" {
				inside = append(inside, p.SHA)
			}
		}
		squashed[it.Number].Parts = parts
		return nil
	})
	return inside
}
