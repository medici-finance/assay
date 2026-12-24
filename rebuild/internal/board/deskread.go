package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// The forge is only ever read through the deskread command, which holds the credentials and the limits.

type deskAnswer[E any] struct {
	Schema  int    `json:"schema"`
	Kind    string `json:"kind"`
	Items   []E    `json:"items"`
	Repos   []E    `json:"repos"`
	Partial []struct {
		Repo   string `json:"repo"`
		Number int    `json:"number"`
		Reason string `json:"reason"`
	} `json:"partial"`
}

func (a deskAnswer[E]) oldNames(err error, envelope, entry string) error {
	return oldAnswer[E](err, envelope, entry)
}

// deskread asks one question of the forge about one repository, or one item of it, and returns the entry that answers it.
func deskread[E any](repo string, number int, is func(E) bool, kind string, args ...string) (none E, err error) {
	what := strings.Join(append([]string{"deskread", kind}, args...), " ")
	out, runErr := runDeskread(kind, args...)
	var a deskAnswer[E]
	jsonErr := json.Unmarshal(out, &a)
	unread := func(format string, x ...any) error { return fmt.Errorf(what+": could-not-check: "+format, x...) }
	if jsonErr == nil {
		switch {
		case a.Schema != 1:
			return none, fmt.Errorf("deskread answered envelope schema %d, this build understands 1 — "+
				"upgrade statusgen rather than reading a contract it was not built against", a.Schema)
		case number == 0 && a.Kind != kind:
			return none, unread("the envelope is kind %q, not %q", a.Kind, kind)
		}
		for _, p := range a.Partial {
			if p.Repo == repo && p.Number == number {
				return none, unread("%s", p.Reason)
			}
		}
		for _, e := range append(a.Items, a.Repos...) {
			if is(e) {
				return e, nil
			}
		}
	}
	switch {
	case runErr != nil:
		detail := ""
		if exit := (*exec.ExitError)(nil); errors.As(runErr, &exit) {
			detail = firstLine(string(exit.Stderr))
		}
		return none, unread("%v %s", runErr, detail)
	case jsonErr != nil && number != 0:
		return none, fmt.Errorf("parsing the deskread %s envelope for %s: %w", kind, args[len(args)-1], a.oldNames(jsonErr, "deskreadItemEnvelope", ""))
	case jsonErr != nil:
		envelope, entry := "deskreadRepoEnvelope", "deskreadRepoEntry"
		if kind == "changes" {
			envelope, entry = "deskreadChangesEnvelope", ""
		} else if kind == "issue-list" {
			envelope, entry = "deskreadListEnvelope", ""
		}
		return none, fmt.Errorf("parsing the %s envelope: %w", what, a.oldNames(jsonErr, envelope, entry))
	case number != 0:
		return none, unread("the envelope returned no result and no reason for this item")
	}
	return none, unread("the envelope returned no result and no reason for this repo")
}

func firstLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

type forgeIssue struct {
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	State       string   `json:"state"`
	AuthorLogin string   `json:"authorLogin"`
	AuthorType  string   `json:"authorType"`
	Labels      []string `json:"labels"`
	CreatedAt   string   `json:"createdAt"`
	ClosedAt    string   `json:"closedAt"`
	URL         string   `json:"url"`
	Body        string   `json:"body"`
}

// forgeIssues lists every issue of a repository in one state, and refuses a list that was cut short.
func forgeIssues(repo, state, label string) ([]forgeIssue, error) {
	type entry struct {
		Repo       string        `json:"repo"`
		Issues     *[]forgeIssue `json:"issues"`
		Incomplete *bool         `json:"incomplete"`
		PageCap    int           `json:"pageCap"`
	}
	args := []string{"--repo", repo, "--state", state}
	if label != "" {
		args = append(args, "--label", label)
	}
	e, err := deskread(repo, 0, func(e entry) bool { return e.Repo == repo }, "issue-list", args...)
	what := "deskread issue-list " + strings.Join(args, " ") + ": could-not-check: "
	switch {
	case err != nil:
		return nil, err
	case e.Issues == nil:
		return nil, errors.New(what + "the entry carries no issue list")
	case e.Incomplete == nil:
		return nil, errors.New(what + "the entry carries no completeness field")
	case *e.Incomplete:
		return nil, fmt.Errorf("%sthe list stopped at its %d-page bound with the forge still paginating, so it is not provably complete", what, e.PageCap)
	}
	return *e.Issues, nil
}

type forgeChange struct {
	Number    int    `json:"number"`
	Body      string `json:"body"`
	BaseRef   string `json:"baseRef"`
	MergedAt  string `json:"mergedAt"`
	UpdatedAt string `json:"updatedAt"`
}

// mergedSince lists the changes merged into main, and refuses a list that does not provably reach back to since.
func mergedSince(repo string, since time.Time) (merged []forgeChange, err error) {
	type entry struct {
		Repo       string         `json:"repo"`
		Changes    *[]forgeChange `json:"changes"`
		Incomplete *bool          `json:"incomplete"`
		PageCap    int            `json:"pageCap"`
	}
	e, err := deskread(repo, 0, func(e entry) bool { return e.Repo == repo }, "changes", "--repo", repo, "--state", "merged")
	what := "deskread changes --repo " + repo + " --state merged: could-not-check: "
	switch {
	case err != nil:
		return nil, err
	case e.Changes == nil:
		return nil, errors.New(what + "the entry carries no change list")
	case e.Incomplete == nil:
		return nil, errors.New(what + "the entry carries no completeness field")
	}
	covered := !*e.Incomplete
	for _, c := range *e.Changes {
		if c.MergedAt == "" || c.BaseRef == "" {
			return nil, fmt.Errorf("%schange #%d is listed merged with no merge time or base branch", what, c.Number)
		}
		if *e.Incomplete {
			at, err := time.Parse(time.RFC3339, c.UpdatedAt)
			if err != nil {
				return nil, fmt.Errorf("%sthe list stopped at its %d-page bound and change #%d carries no readable updatedAt (%q), "+
					"so the window cannot be shown covered", what, e.PageCap, c.Number, c.UpdatedAt)
			}
			covered = covered || at.Before(since)
		}
	}
	if !covered {
		return nil, fmt.Errorf("%sthe list stopped at its %d-page bound with the forge still paginating before it reached changes "+
			"last updated before %s, so the window is not provably covered", what, e.PageCap, since.Format(time.RFC3339))
	}
	for _, c := range *e.Changes {
		if c.BaseRef != "main" {
			continue
		}
		at, err := time.Parse(time.RFC3339, c.MergedAt)
		if err != nil {
			return nil, fmt.Errorf("change #%d has an unreadable mergedAt %q: %w", c.Number, c.MergedAt, err)
		}
		if !at.Before(since) {
			merged = append(merged, c)
		}
	}
	return merged, nil
}

// changesRequested counts the reviews of a change that sent it back.
func changesRequested(repo string, number int) (n int, err error) {
	type entry struct {
		Repo    string `json:"repo"`
		Number  int    `json:"number"`
		Reviews *[]struct {
			State string `json:"state"`
		} `json:"reviews"`
	}
	target := fmt.Sprintf("%s#%d", repo, number)
	e, err := deskread(repo, number, func(e entry) bool { return e.Repo == repo && e.Number == number }, "reviews", "--change", target)
	if err != nil {
		return 0, err
	}
	if e.Reviews == nil {
		return 0, fmt.Errorf("deskread reviews --change %s: could-not-check: the item carries no review list", target)
	}
	for _, r := range *e.Reviews {
		if r.State == "CHANGES_REQUESTED" {
			n++
		}
	}
	return n, nil
}

var (
	scpHostRe    = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+@)?([A-Za-z0-9._-]+)$`)
	originPathRe = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)+$`)
)

// repoOn is the project a remote address names on host, or "" when the address is not plainly one there.
func repoOn(remote, host string) string {
	remote = strings.TrimSpace(remote)
	var path, got string
	if scheme, rest, isURL := strings.Cut(remote, "://"); isURL {
		var authority string
		authority, path, _ = strings.Cut(rest, "/")
		port := map[string]string{"https": "443", "ssh": "22"}[scheme]
		u, err := url.Parse(remote)
		if port == "" || strings.ContainsAny(authority, "?#") || err != nil || u.Port() != "" && u.Port() != port ||
			scheme == "ssh" && (strings.Contains(authority, "%") || strings.Count(authority, "@") > 1) {
			return ""
		}
		got = u.Hostname()
	} else {
		var authority string
		authority, path, _ = strings.Cut(remote, ":")
		m := scpHostRe.FindStringSubmatch(authority)
		if m == nil {
			return ""
		}
		got = m[1]
	}
	path = strings.TrimSuffix(path, ".git")
	if !strings.EqualFold(got, host) || !originPathRe.MatchString(path) || strings.Contains("/"+path+"/", "/./") || strings.Contains("/"+path+"/", "/../") {
		return ""
	}
	return path
}

// targetRepo is what CI says the repository is, else what the origin remote names on GitHub.
func (v *View) targetRepo() string {
	if repo := strings.TrimSpace(os.Getenv("GITHUB_REPOSITORY")); repo != "" {
		return repo
	}
	if repo := repoOn(v.git.line("remote", "get-url", "origin"), "github.com"); repoSlugRe.MatchString(repo) {
		return repo
	}
	return ""
}

// forgeRepo is the GitHub repository the numbers are about, announced under the name of the report; "" when unknown.
func (v *View) forgeRepo(report string) string {
	repo := v.targetRepo()
	if repo == "" {
		fmt.Fprintf(os.Stderr, "%s: no target repo resolved ($GITHUB_REPOSITORY, git remote origin both unset) — could-not-check\n"+"\n", report)
	} else {
		fmt.Fprintf(os.Stderr, "%s: querying %s\n", report, repo)
	}
	return repo
}
