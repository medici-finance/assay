package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// offline answers every forge question of a plan that may not read the forge.
type offline struct{}

func (offline) state(outcome.Blocker) (blockerState, string) {
	return unreadBlocker, "forge reads disabled"
}

// reads asks the forge as the verifier App, each question once.
type reads struct {
	session *perfrec.Session
	watch   forge.Observer
	forges  map[forge.Repo]opened
	states  map[outcome.Blocker]seen
	changes map[forge.Repo]*changes
	targets map[string][]*item // the items of each repository that could wait for a change
}

type opened struct {
	forge forge.Forge
	err   error
}

type seen struct {
	state blockerState
	why   string
}

func (r *reads) open(repo forge.Repo) (forge.Forge, error) {
	slug := repo.Slug()
	if !kit.IsAllowedRepo(slug) {
		return nil, fmt.Errorf("repository %s is outside the configured repository set — not read", slug)
	}
	o, ok := r.forges[repo]
	if !ok {
		fmt.Fprintf(os.Stderr, "verify-desk plan: reading verification scheduling state from %s as the verifier App\n", slug)
		if o.forge, _, o.err = forge.Open(repo, role, r.watch); o.err != nil {
			o.err = fmt.Errorf("no forge read for %s: %w", slug, o.err)
		}
		r.forges[repo] = o
	}
	return o.forge, o.err
}

func (r *reads) state(ref outcome.Blocker) (blockerState, string) {
	defer r.session.Phase("blocker")()
	f, err := r.open(ref.Repo)
	if err != nil {
		return unreadBlocker, firstLine(err)
	}
	key := ref
	key.Raw = ""
	got, ok := r.states[key]
	if !ok {
		var issue *forge.Issue
		switch ref.Kind {
		case "change":
			issue, err = f.GetIssueTyped(ref.Repo, ref.Number, kit.TargetChange)
		case "issue":
			issue, err = f.GetIssueTyped(ref.Repo, ref.Number, kit.TargetIssue)
		default:
			issue, err = f.GetIssue(ref.Repo, ref.Number)
		}
		got = judge(issue, err)
		r.states[key] = got
		if ref.Kind == "numbered" && err == nil && issue != nil && !issue.IsPullRequest {
			key.Kind = "issue"
			if _, ok := r.states[key]; !ok {
				r.states[key] = got
			}
		}
	}
	if got.state == unreadBlocker {
		return unreadBlocker, "reading " + ref.Raw + ": " + got.why
	}
	return got.state, ""
}

func judge(issue *forge.Issue, err error) seen {
	switch {
	case err != nil:
		return seen{why: firstLine(err)}
	case issue == nil:
		return seen{why: "empty issue read"}
	}
	switch strings.ToLower(strings.TrimSpace(issue.State)) {
	case "open", "opened":
		return seen{state: openBlocker}
	case "closed", "merged":
		return seen{state: closedBlocker}
	}
	return seen{why: "unknown state " + issue.State}
}

// changes is what was read of the open changes of one repository.
type changes struct {
	forge    forge.Forge
	repo     forge.Repo
	base     string
	list     *forge.ChangeList
	err      error
	pulls    map[int]pull
	files    map[[2]string]file // by commit and path
	receipts map[int]receipt
	prepared bool
}

type pull = forge.Pending

type file struct {
	content []byte
	lines   []string // that name the runs its Evidence came from
	err     error
}

type receipt struct {
	verifier.Receipt
	err error
}

// changesOf lists a repository's open changes.
func (r *reads) changesOf(repo forge.Repo) (*changes, error) {
	f, err := r.open(repo)
	if err != nil {
		return nil, err
	}
	if c, ok := r.changes[repo]; ok {
		return c, c.err
	}
	stop := r.session.Phase("pending-discovery")
	c := &changes{forge: f, repo: repo, pulls: map[int]pull{}, files: map[[2]string]file{}, receipts: map[int]receipt{}}
	r.changes[repo] = c
	if c.base, c.err = f.RepoDefaultBranch(repo); c.err == nil && c.base == "" {
		c.err = errors.New("default branch is unreadable")
	}
	if c.err == nil {
		c.list, c.err = f.ListChanges(repo, forge.ChangeStates{Open: true})
	}
	stop()
	if c.err == nil && c.list == nil {
		c.err = errors.New("empty open-change read")
	}
	return c, c.err
}

func (c *changes) by(who string) []forge.ChangeRef {
	return slices.DeleteFunc(slices.Clone(c.list.Changes), func(ch forge.ChangeRef) bool { return !forge.SameActor(ch.Author.Login, who) })
}

func (c *changes) pull(number int) pull {
	p, ok := c.pulls[number]
	if !ok {
		p.PR, p.Files, p.Err = forge.CompleteFiles(c.forge, c.repo, number)
		c.pulls[number] = p
	}
	return p
}

func (c *changes) file(name, commit string) (file, error) {
	if !kit.IsFullSHA(commit) {
		return file{}, errors.New("pending file requires an exact commit")
	}
	key := [2]string{commit, name}
	f, ok := c.files[key]
	if !ok {
		got, err := c.forge.ReadFile(c.repo, forge.ReadFileInput{File: name, Ref: commit})
		switch {
		case err != nil:
			f.err = err
		case got == nil || !got.Exists || got.Kind != forge.FileRegular:
			f.err = fmt.Errorf("Evidence file %s at %s is absent or not a proven regular file", name, commit)
		default:
			f.content, f.lines = got.Content, verifier.EvidenceLines(got.Content)
		}
		c.files[key] = f
	}
	return f, f.err
}
