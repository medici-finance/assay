package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Brief numbers that open pull requests already use, so that two authors do not take the same one.

const openChangeLimit = 1000

func changeRefs(prs []int) string {
	out := make([]string, len(prs))
	for i, n := range prs {
		out[i] = "#" + strconv.Itoa(n)
	}
	return strings.Join(out, ", ")
}

func askGH(what string, args ...string) ([]byte, error) {
	out, err := gh(args...).Output()
	if err == nil {
		return out, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return nil, fmt.Errorf("`%s` failed: %s", what, firstLine(string(exit.Stderr)))
	}
	return nil, fmt.Errorf("`%s` failed: %v", what, err)
}

// numberClaims are the numbers held in one stream, by the pull requests that hold them.
type numberClaims struct {
	stream  string
	held    map[string][]int
	ignored []string // past the largest number given out
}

func (c *numberClaims) add(pr int, files []string) {
	for _, f := range files {
		num, ok := briefNum(path.Base(f))
		if !ok || path.Dir(f) != "docs/streams/"+c.stream {
			continue
		}
		key := briefNumKey(num)
		if _, ok := briefNumValue(key); !ok {
			c.ignored = append(c.ignored, fmt.Sprintf("%s (#%d)", key, pr))
		} else if !slices.Contains(c.held[key], pr) {
			c.held[key] = append(c.held[key], pr)
			slices.Sort(c.held[key])
		}
	}
}

// heldNumbers asks the forge; what it could not see in full it says on stderr.
func (d *draft) heldNumbers() map[string][]int {
	const localOnly = "the number is allotted from the local tree only, and a brief in an open PR may already hold it"
	repo := d.home.Repo
	switch {
	case d.offline:
		d.say("could-not-check: --offline — open pull requests not read; %s", localOnly)
		return nil
	case repo == "":
		d.say("could-not-check: the stream README carries no `repo:` — open pull requests not read; %s", localOnly)
		return nil
	}
	out, err := askGH("gh pr list -R "+repo, "pr", "list", "-R", repo, "--state", "open",
		"--limit", strconv.Itoa(openChangeLimit), "--json", "number,changedFiles,files,isCrossRepository")
	var prs []struct {
		Number            int  `json:"number"`
		IsCrossRepository bool `json:"isCrossRepository"`
		ChangedFiles      int  `json:"changedFiles"`
		Files             []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err == nil {
		if err = json.Unmarshal(out, &prs); err != nil {
			err = fmt.Errorf("the open-PR listing is not the expected JSON: %v", err)
		}
	}
	if err != nil {
		d.say("could-not-check: open pull requests in %s not read (%v); %s", repo, err, localOnly)
		return nil
	}
	claims := numberClaims{stream: d.stream, held: map[string][]int{}}
	forks, notes, cut := 0, []string{}, []int{}
	if len(prs) >= openChangeLimit {
		notes = append(notes, fmt.Sprintf("the listing returned %d PRs, its limit, so older open PRs were not read", len(prs)))
	}
	for i, pr := range prs {
		if pr.IsCrossRepository {
			forks++
			continue
		}
		if len(pr.Files) < pr.ChangedFiles {
			cut = append(cut, i)
		}
		files := make([]string, len(pr.Files))
		for i, f := range pr.Files {
			files[i] = f.Path
		}
		claims.add(pr.Number, files)
	}
	// The listing names at most a hundred files of a pull request; its own endpoint names more.
	var short []string
	for _, i := range cut {
		pr := prs[i]
		listed, why := len(pr.Files), ""
		out, err := askGH(fmt.Sprintf("gh api pulls/%d/files", pr.Number), "api", "--paginate",
			fmt.Sprintf("repos/%s/pulls/%d/files", repo, pr.Number), "--jq", ".[].filename")
		if err != nil {
			why = "; its file read failed: " + err.Error()
		} else {
			files := strings.Split(string(out), "\n")
			for i := range files {
				files[i] = strings.TrimSpace(files[i])
			}
			files = slices.DeleteFunc(files, func(f string) bool { return f == "" })
			claims.add(pr.Number, files)
			listed = len(files)
		}
		if why != "" || listed < pr.ChangedFiles {
			short = append(short, fmt.Sprintf("#%d (%d of %d files listed%s)", pr.Number, listed, pr.ChangedFiles, why))
		}
	}
	if len(short) > 0 {
		notes = append(notes, "PRs with more changed files than the listing returns: "+strings.Join(short, ", "))
	}
	inStream := fmt.Sprintf("%d open PR(s) in %s for brief numbers in stream %s", len(prs), repo, d.stream)
	if forks > 0 {
		inStream += fmt.Sprintf(" (%d from forks not counted; the --lint tree gate catches a fork that reuses an ID)", forks)
	}
	if len(notes) > 0 {
		d.say("could-not-check (partial): read %s, but not in full — %s; a number held only there may be missed", inStream, strings.Join(notes, "; "))
	} else {
		d.say("checked %s", inStream)
	}
	if len(claims.ignored) > 0 {
		d.say("ignored brief number(s) past %d in open PRs: %s", maxBriefNumber, strings.Join(claims.ignored, ", "))
	}
	return claims.held
}
