package main

import (
	"encoding/json"
	"regexp"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The answers of GitHub as this command reads them. The decoder's errors name these types and their fields, and the errors are printed.

type prLabel struct {
	Name string `json:"name"`
}

type prInfo struct {
	Number       int    `json:"number"`
	State        string `json:"state"`
	Draft        bool   `json:"draft"`
	NodeID       string `json:"node_id"`
	Body         string `json:"body"`
	ChangedFiles int    `json:"changed_files"`
	User         struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
	Head struct {
		SHA string `json:"sha"`
		Ref string `json:"ref"`
	} `json:"head"`
	MergedAt       string    `json:"merged_at"`
	Merged         bool      `json:"merged"`
	MergeCommitSHA string    `json:"merge_commit_sha"`
	Labels         []prLabel `json:"labels"`
	MergeableState string    `json:"mergeable_state"`
}

type reviewInfo struct {
	ID   int64 `json:"id"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	State       string `json:"state"`
	CommitID    string `json:"commit_id"`
	Body        string `json:"body"`
	SubmittedAt string `json:"submitted_at"`
	HTMLURL     string `json:"html_url,omitempty"`
}

type prFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
}

type issueInfo struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	User   struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest *struct {
		URL string `json:"url"`
	} `json:"pull_request"`
}

type combinedStatus struct {
	State      string `json:"state"`
	TotalCount int    `json:"total_count"`
	Statuses   []struct {
		State   string `json:"state"`
		Context string `json:"context"`
	} `json:"statuses"`
}

type checkRunsResp struct {
	TotalCount int `json:"total_count"`
	CheckRuns  []struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	} `json:"check_runs"`
}

type checkSuitesWire struct {
	TotalCount  int `json:"total_count"`
	CheckSuites []struct {
		ID         int64  `json:"id"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		App        struct {
			Slug string `json:"slug"`
		} `json:"app"`
		LatestCheckRunsCount int    `json:"latest_check_runs_count"`
		CreatedAt            string `json:"created_at"`
	} `json:"check_suites"`
}

type commitInfo struct {
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	Commit struct {
		Committer struct {
			Date string `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

type timelineEvent struct {
	Event string `json:"event"`
	Label struct {
		Name string `json:"name"`
	} `json:"label"`
	Actor struct {
		Login string `json:"login"`
	} `json:"actor"`
}

type contentFile struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

type issueCommentBody struct {
	Body string `json:"body"`
}

type issueCommentRow struct {
	ID      int64  `json:"id"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
	User    struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
}

func decode(path string, raw []byte, out any) error {
	if err := json.Unmarshal(raw, out); err != nil {
		return kit.Unverifiable("cannot parse GET "+path+" response", err)
	}
	return nil
}

// inherited are the reads that the shared client decodes: an answer it would misread is refused before it gets there.
var inherited = []struct {
	path *regexp.Regexp
	into func() any
}{
	{regexp.MustCompile(`/pulls/\d+$`), func() any { return new(prInfo) }},
	{regexp.MustCompile(`/pulls/\d+/reviews\?`), func() any { return new([]reviewInfo) }},
	{regexp.MustCompile(`/pulls/\d+/files\?`), func() any { return new([]prFile) }},
	{regexp.MustCompile(`/issues/\d+$`), func() any { return new(issueInfo) }},
	{regexp.MustCompile(`/status\?`), func() any { return new(combinedStatus) }},
	{regexp.MustCompile(`/check-runs\?`), func() any { return new(checkRunsResp) }},
	{regexp.MustCompile(`/check-suites\?`), func() any { return new(checkSuitesWire) }},
}

func checkInherited(path string, raw []byte) error {
	for _, r := range inherited {
		if r.path.MatchString(path) {
			return decode(path, raw, r.into())
		}
	}
	return nil
}
