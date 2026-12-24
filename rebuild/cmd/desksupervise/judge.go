package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/loop"
)

// blind names a read that gave no answer. It is no verdict: the run is left alone.
type blind string

func (b blind) Error() string { return "could-not-check: " + string(b) }

// verdict says why a run should stop; the zero verdict lets it go on. A terminal one also frees its claim.
type verdict struct {
	reason   string
	terminal bool
}

// subject is what a verdict needs of a pull request or an issue.
type subject struct {
	state       string // open, merged or closed, in any case
	disposition change.Verdict
	labels      []string
}

// facts are the three reads behind a verdict, cheapest first; each is made only when the one before has settled nothing.
type facts struct {
	holder func() (string, error)
	row    func() (string, error)
	change func() (subject, error)
}

func (c claimRecord) eligible(f facts) (verdict, error) {
	holder, err := f.holder()
	if err != nil {
		return verdict{}, blind("claim")
	}
	if strings.TrimSpace(holder) == "" {
		return verdict{"claim-released", true}, nil
	} else if holder != c.Owner {
		return verdict{"claim-reassigned", false}, nil
	}
	row, err := f.row()
	if err != nil {
		return verdict{}, blind("board-row")
	}
	if row = strings.ToLower(strings.TrimSpace(row)); row != "todo" && row != "in-progress" {
		return verdict{"board-row-" + row, row != "blocked"}, nil
	}
	s, err := f.change()
	if err != nil {
		return verdict{}, blind("pr")
	}
	if state := strings.ToLower(strings.TrimSpace(s.state)); state == "merged" || state == "closed" {
		return verdict{"pr-" + state, true}, nil
	}
	if s.disposition.Settled() {
		return verdict{strings.ToLower(string(s.disposition)), false}, nil
	}
	for _, label := range []string{"needs-decision", "question", "help wanted"} {
		if slices.ContainsFunc(s.labels, func(l string) bool { return strings.EqualFold(strings.TrimSpace(l), label) }) {
			return verdict{strings.ReplaceAll(label, " ", "-"), false}, nil
		}
	}
	return verdict{}, nil
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func fixtureJudge(c claimRecord) (verdict, error) {
	e := c.Eligibility
	if e == nil {
		return verdict{}, nil
	}
	unreadable := func(yes bool) error {
		if yes {
			return errors.New("fixture: read forced could-not-check")
		}
		return nil
	}
	return c.eligible(facts{
		holder: func() (string, error) {
			if e.ClaimReleased {
				return "", unreadable(e.ClaimUnreadable)
			}
			return or(e.ClaimHolder, c.Owner), unreadable(e.ClaimUnreadable)
		},
		row: func() (string, error) { return or(e.BoardStatus, "in-progress"), unreadable(e.BoardUnreadable) },
		change: func() (subject, error) {
			return subject{e.PRState, change.Verdict(e.PRDisposition), e.PRLabels}, unreadable(e.PRUnreadable)
		},
	})
}

// liveJudge reads the claim through the checkout's own script, the board at origin/main and the change or issue on the forge.
func liveJudge(root string) func(claimRecord) (verdict, error) {
	return func(c claimRecord) (verdict, error) {
		w, err := workOf(c.Key, c.Repo)
		if err != nil {
			return verdict{}, blind("claim-item")
		}
		f := facts{
			holder: func() (string, error) { return holderOf(root, c) },
			row:    func() (string, error) { return boardRow(root, w.item) },
			change: func() (subject, error) { return readChange(c.Repo, w.pr) },
		}
		if w.pr > 0 || w.issue > 0 { // neither has a row on a board
			f.row = func() (string, error) { return "in-progress", nil }
		}
		if w.issue > 0 {
			f.change = func() (subject, error) { return readIssue(c.Repo, w.issue) }
		}
		v, err := c.eligible(f)
		if w.issue > 0 && err == blind("pr") {
			return v, blind("issue")
		} else if w.issue > 0 && v.reason == "pr-closed" {
			v.reason = "issue-closed"
		}
		return v, err
	}
}

func holderOf(root string, c claimRecord) (string, error) {
	script := filepath.Join(root, "tools", "dispatch-claim.sh")
	out, err := exec.Command(script, "show", c.Key, "--repo", c.Repo).CombinedOutput()
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.Contains(line, "ALIAS-HELD ") || !strings.Contains(line, "HELD ") {
			continue
		}
		for _, word := range strings.Fields(line) {
			if owner, ok := strings.CutPrefix(word, "owner="); ok {
				return owner, nil
			} else if strings.HasPrefix(word, "note=") {
				break
			}
		}
		break
	}
	return "", nil
}

func boardRow(root, item string) (string, error) {
	stream, _, _ := strings.Cut(item, "/")
	r, err := git.Open(root)
	if err != nil {
		return "", err
	}
	board, err := r.FileAt("refs/remotes/origin/main", "docs/streams/"+stream+"/README.md")
	if err != nil {
		return "", err
	}
	return loop.RowStatus(board, item)
}

var errNoSlug = errors.New("not an owner/name slug")

func openForge(slug string) (forge.Forge, forge.Repo, error) {
	repo := forge.RepoOf(slug)
	if repo.Owner == "" || repo.Name == "" {
		return nil, repo, errNoSlug
	}
	role, _, err := cred.SessionRole("desksupervise")
	if err != nil {
		return nil, repo, err
	}
	f, _, err := forge.Open(repo, role)
	return f, repo, err
}

func readChange(slug string, number int) (subject, error) {
	if number <= 0 {
		return subject{state: "open"}, nil
	}
	f, repo, err := openForge(slug)
	if err != nil {
		return subject{}, err
	}
	pr, err := f.GetPullRequest(repo, number)
	if err != nil {
		return subject{}, err
	}
	return subject{pr.State, change.ReadDispositionLabels(pr.Labels, nil).Record.Verdict, pr.Labels}, nil
}

func readIssue(slug string, number int) (subject, error) {
	f, repo, err := openForge(slug)
	if err != nil {
		return subject{}, err
	}
	is, err := f.GetIssueTyped(repo, number, forge.TargetIssue)
	if err != nil {
		return subject{}, err
	}
	if is == nil || is.Number != number || is.IsPullRequest {
		return subject{}, fmt.Errorf("issue response does not match issue %d", number)
	}
	if is.State != "open" && is.State != "closed" {
		return subject{}, fmt.Errorf("issue %d has unknown state %q", number, is.State)
	}
	return subject{state: is.State, labels: is.Labels}, nil
}

// unusable says why a claim itself cannot be judged, or "".
func (c claimRecord) unusable(now time.Time) string {
	if c.Owner == "unknown" {
		return "claim-owner-unknown"
	}
	if at, err := time.Parse(time.RFC3339, c.DispatchedAt); err == nil && at.After(now) {
		return "claim-future-timestamp"
	}
	return ""
}
