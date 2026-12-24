package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// The pull requests of a repository, their files and the open issues' labels: from GitHub's REST interface, or through
// deskread where the reviewer reviews on GitLab.

type listedPull struct {
	Number   int    `json:"number"`
	State    string `json:"state"`
	Draft    bool   `json:"draft"`
	Body     string `json:"body"`
	MergedAt string `json:"merged_at"`
	Merge    string `json:"merge_commit_sha"`
	Head     struct {
		SHA string `json:"sha"`
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref  string `json:"ref"`
		Repo struct {
			Trunk string `json:"default_branch"`
		} `json:"repo"`
	} `json:"base"`
}

func (p *listedPull) landed() bool { return p.MergedAt != "" && p.Base.Ref == p.Base.Repo.Trunk }

type changedFile struct {
	Name   string `json:"filename"`
	Status string `json:"status"`
	Was    string `json:"previous_filename"`
}

type pullForge interface {
	pulls(repo string) ([]listedPull, error)
	pullFiles(repo string, n int) ([]changedFile, error)
	openLabels(repo string) (map[int][]string, error)
}

// onTrunk leaves out what was merged into another branch, and refuses a list that does not tell.
func onTrunk(pulls []listedPull) ([]listedPull, error) {
	kept := make([]listedPull, 0, len(pulls))
	for _, p := range pulls {
		if p.MergedAt != "" && (p.Base.Ref == "" || p.Base.Repo.Trunk == "") {
			return nil, fmt.Errorf("PR #%d is reported merged with no base branch (%q) or default branch (%q), so whether its merge reached the default branch is unknown", p.Number, p.Base.Ref, p.Base.Repo.Trunk)
		}
		if p.MergedAt == "" || p.landed() {
			kept = append(kept, p)
		}
	}
	return kept, nil
}

// singleBrief is the brief a pull request's body names, when it names exactly one.
func singleBrief(body string) (ref string, ok bool) {
	n := 0
	for _, t := range workref.ScanTrailers(body) {
		if t.Kind == workref.TrailerBrief {
			ref = t.Value
			n++
		}
	}
	return ref, n == 1
}

func namingPulls(pulls []listedPull) (out []namingPull) {
	for _, p := range pulls {
		ref, ok := singleBrief(p.Body)
		if !ok {
			continue
		}
		n := namingPull{brief: ref, number: p.Number, head: p.Head.SHA, state: pullClosed}
		if p.MergedAt != "" {
			n.state, n.merge = pullMerged, p.Merge
		} else if p.State == "open" {
			n.state, n.draft = pullOpen, p.Draft
		}
		out = append(out, n)
	}
	return out
}

// paged reads a list to its first short page; ended says what to answer when the last page allowed is still full.
func paged[E any](c *restClient, path string, last int, bad func(status, page int, body []byte, err error) error, ended func(all []E) error) (all []E, err error) {
	const size = 100
	join := "?"
	if strings.Contains(path, "?") {
		join = "&"
	}
	for page := 1; page <= last; page++ {
		body, status, err := c.get(fmt.Sprintf("%s%sper_page=%d&page=%d", path, join, size, page))
		if err != nil {
			return nil, err
		}
		var batch []E
		if status == http.StatusOK {
			err = json.Unmarshal(body, &batch)
		}
		if status != http.StatusOK || err != nil {
			return nil, bad(status, page, body, renamed(err))
		}
		if all = append(all, batch...); len(batch) < size {
			return all, nil
		}
	}
	return nil, ended(all)
}

// renamed is a decoding error with the type names it always had.
func renamed(err error) error {
	if err == nil {
		return nil
	}
	said := answerTypeRe.ReplaceAllString(err.Error(), "deskreadChangesEnvelope")
	return errors.New(strings.NewReplacer("board.", "main.", "listedPull", "ghPull", "changedFile", "prFile", "openIssue", "ghIssueListEntry").Replace(said))
}

var answerTypeRe = regexp.MustCompile(`(?:board\.)?deskAnswer\[.*\]`)

func badList(what string) func(status, page int, body []byte, err error) error {
	return func(status, _ int, body []byte, err error) error {
		if status != http.StatusOK {
			return errors.New(httpReason(status, body))
		}
		return fmt.Errorf("HTTP 200 but response did not parse as a %s list: %v", what, err)
	}
}

const (
	pullPages = 1000
	filePages = 30 // GitHub lists 3000 files at most
	openPages = 20
)

func (c *restClient) pulls(repo string) ([]listedPull, error) {
	all, err := paged(c, "/repos/"+repo+"/pulls?state=all", pullPages, badList("pulls"), func(all []listedPull) error {
		return fmt.Errorf("the pull list was still returning full pages after %d pages (%d pulls), so it is not provably complete", pullPages, len(all))
	})
	if err != nil {
		return nil, err
	}
	return onTrunk(all)
}

func (c *restClient) pullFiles(repo string, n int) ([]changedFile, error) {
	return paged(c, fmt.Sprintf("/repos/%s/pulls/%d/files", repo, n), filePages, badList("files"), func([]changedFile) error {
		return fmt.Errorf("the file list reached the forge's %d-file cap, so it is not provably complete", filePages*100)
	})
}

func (c *restClient) openLabels(repo string) (map[int][]string, error) {
	type openIssue struct {
		Number int `json:"number"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		Pull json.RawMessage `json:"pull_request"`
	}
	issues, err := paged(c, "/repos/"+repo+"/issues?state=open", openPages, func(status, page int, _ []byte, err error) error {
		if status != http.StatusOK {
			return fmt.Errorf("HTTP %d listing open issues (page %d)", status, page)
		}
		return fmt.Errorf("decoding open issues (page %d): %v", page, err)
	}, func([]openIssue) error {
		return fmt.Errorf("open-issues read hit the %d-page cap — later pages were not looked at", openPages)
	})
	if err != nil {
		return nil, err
	}
	labels := map[int][]string{}
	for _, i := range issues {
		if len(i.Pull) > 0 && string(i.Pull) != "null" {
			continue
		}
		var names []string
		for _, l := range i.Labels {
			names = append(names, l.Name)
		}
		addLabels(labels, i.Number, names)
	}
	return labels, nil
}

func addLabels(to map[int][]string, n int, names []string) {
	var kept []string
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			kept = append(kept, name)
		}
	}
	if len(kept) > 0 {
		to[n] = kept
	}
}

type gitlabPulls struct{}

type gitlabListed struct {
	Number   int    `json:"number"`
	State    string `json:"state"`
	Body     string `json:"body"`
	HeadRef  string `json:"headRef"`
	HeadSHA  string `json:"headSha"`
	BaseRef  string `json:"baseRef"`
	MergedAt string `json:"mergedAt"`
}

func (gitlabPulls) pulls(repo string) ([]listedPull, error) {
	what := "deskread changes --repo " + repo + " --state all"
	bad := func(format string, a ...any) ([]listedPull, error) {
		return nil, fmt.Errorf(what+": could-not-check: "+format, a...)
	}
	out, runErr := exec.Command("deskread", "changes", "--repo", repo, "--state", "all").Output()
	var a deskAnswer[struct {
		Repo       string          `json:"repo"`
		Changes    *[]gitlabListed `json:"changes"`
		Incomplete *bool           `json:"incomplete"`
		PageCap    int             `json:"pageCap"`
	}]
	jsonErr := json.Unmarshal(out, &a)
	if jsonErr == nil {
		switch {
		case a.Schema != 1:
			return nil, fmt.Errorf("deskread answered envelope schema %d, this build understands 1", a.Schema)
		case a.Kind != "changes":
			return bad("the envelope is kind %q, not \"changes\"", a.Kind)
		}
		for _, p := range a.Partial {
			if p.Repo == repo {
				return bad("%s", p.Reason)
			}
		}
		for _, e := range a.Repos {
			switch {
			case e.Repo != repo:
				continue
			case e.Changes == nil:
				return bad("the entry carries no change list")
			case e.Incomplete == nil:
				return bad("the entry carries no completeness field")
			case *e.Incomplete:
				return bad("the list stopped at its %d-page bound, so it is not provably complete", e.PageCap)
			}
			return readListed(repo, what, *e.Changes)
		}
	}
	switch {
	case runErr != nil:
		return bad("%v", runErr)
	case jsonErr != nil:
		return nil, fmt.Errorf("parsing the %s envelope: %v", what, renamed(jsonErr))
	}
	return bad("the envelope returned no result and no reason for this repo")
}

// readListed completes the merge requests that name a brief with what only their own record tells.
func readListed(repo, what string, listed []gitlabListed) ([]listedPull, error) {
	trunk := ""
	if slices.ContainsFunc(listed, func(c gitlabListed) bool { return c.State == "MERGED" }) {
		e, err := deskread(repo, 0, func(e gitlabRepo) bool { return e.Repo == repo }, "default-branch", "--repo", repo)
		if err != nil {
			return nil, err
		}
		trunk = e.Trunk
	}
	pulls := make([]listedPull, 0, len(listed))
	for _, c := range listed {
		p := listedPull{Number: c.Number, Body: c.Body, State: "closed"}
		p.Head.SHA, p.Head.Ref, p.Base.Ref, p.Base.Repo.Trunk = c.HeadSHA, c.HeadRef, c.BaseRef, trunk
		switch c.State {
		case "MERGED":
			if p.MergedAt = c.MergedAt; c.MergedAt == "" {
				return nil, fmt.Errorf("%s: could-not-check: MR !%d is listed merged with no merge time", what, c.Number)
			}
		case "OPEN":
			p.State = "open"
		case "CLOSED":
		default:
			return nil, fmt.Errorf("%s: could-not-check: MR !%d has state %q", what, c.Number, c.State)
		}
		if _, names := singleBrief(c.Body); names && c.State != "CLOSED" {
			i, err := gitlabClosing{}.change(repo, c.Number)
			if err != nil {
				return nil, err
			}
			p.Draft, p.Merge = i.Change.Draft, i.Change.Merge
		}
		pulls = append(pulls, p)
	}
	kept, err := onTrunk(pulls)
	if err != nil {
		return nil, fmt.Errorf("%s: could-not-check: %v", what, err)
	}
	return kept, nil
}

func (gitlabPulls) pullFiles(repo string, n int) (files []changedFile, err error) {
	i, err := gitlabClosing{}.item("change-files", repo, n, func(gitlabItem) bool { return true }, "")
	if err != nil {
		return nil, err
	}
	if i.Files == nil || i.Files.Complete == nil || !*i.Files.Complete {
		return nil, fmt.Errorf("deskread change-files --change %s#%d: could-not-check: the file list is absent or not complete", repo, n)
	}
	for _, f := range i.Files.Files {
		files = append(files, changedFile{Name: f.Name, Status: f.Status, Was: f.Was})
	}
	return files, nil
}

func (gitlabPulls) openLabels(repo string) (map[int][]string, error) {
	issues, err := forgeIssues(repo, "open", "")
	if err != nil {
		return nil, err
	}
	labels := map[int][]string{}
	for _, i := range issues {
		addLabels(labels, i.Number, i.Labels)
	}
	return labels, nil
}
