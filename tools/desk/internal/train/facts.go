package train

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	// ReleaseWorkflow is the workflow that the train starts.
	ReleaseWorkflow = "release.yml"
	// mainCheck is the check that stands for all cheap ones on main.
	mainCheck = "build-test"
	stampFile = "plugins/assay/.claude-plugin/plugin.json"
	// maxLine bounds the walk back to the last release.
	maxLine = 3000
)

var mergedPull = regexp.MustCompile(`^Merge pull request #(\d+) from |\(#(\d+)\)$`)

// Read collects the facts. repo is a clone whose HEAD is main and that has the tags; last is
// the tag of the latest release.
func Read(repo *gitcore.Repo, f deskkit.TrainForge, home deskkit.ForgeRepo, last string, now time.Time) (Facts, error) {
	facts := Facts{Now: now, Checks: map[string]string{}}
	none := func(err error) (Facts, error) { return Facts{}, err }

	raw, err := repo.FileAt("HEAD", stampFile)
	if err != nil {
		return none(err)
	}
	var stamp struct{ Version string }
	if err := json.Unmarshal([]byte(raw), &stamp); err != nil || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(stamp.Version) {
		return none(fmt.Errorf("%s gives no version (%v)", stampFile, err))
	}
	facts.Version = "v" + stamp.Version
	refs, err := repo.Refs()
	if err != nil {
		return none(err)
	}
	if _, facts.Tagged = refs["refs/tags/"+facts.Version]; !facts.Tagged {
		facts.Tagged = facts.Version == last
	}

	runs, err := f.WorkflowRuns(home, ReleaseWorkflow)
	if err != nil {
		return none(err)
	}
	for _, r := range runs {
		facts.Runs = append(facts.Runs, Run{Number: strconv.Itoa(r.Number), SHA: r.SHA, Status: r.Status, Conclusion: r.Conclusion, Created: r.Created})
	}
	urgent, err := f.MergedWithLabel(home, NowLabel)
	if err != nil {
		return none(err)
	}
	if facts.Line, err = line(repo, last, urgent); err != nil {
		return none(err)
	}
	for _, m := range facts.Line {
		is, err := checkOf(f, home, m.SHA)
		if err != nil {
			return none(err)
		}
		facts.Checks[m.SHA] = is
		if is != "" || m.Ships() {
			break
		}
	}
	return facts, nil
}

// line walks main's own line from HEAD back to the commit of the last release.
func line(repo *gitcore.Repo, last string, urgent []int) ([]Merge, error) {
	end, err := repo.Resolve("refs/tags/" + last + "^{commit}")
	if err != nil {
		return nil, fmt.Errorf("the commit of %s: %w", last, err)
	}
	at, err := repo.HeadID()
	if err != nil {
		return nil, err
	}
	var out []Merge
	for at != end.String() {
		parents, err := repo.CommitParents(at)
		if err != nil {
			return nil, err
		}
		if len(parents) == 0 || len(out) == maxLine {
			return nil, fmt.Errorf("main does not lead back to %s", last)
		}
		m := Merge{SHA: at}
		if m.When, err = committed(repo, at); err != nil {
			return nil, err
		}
		if m.Files, err = repo.DiffNames(parents[0], at); err != nil {
			return nil, err
		}
		if m.Ships() {
			subject, err := repo.CommitSubject(at)
			if err != nil {
				return nil, err
			}
			if g := mergedPull.FindStringSubmatch(subject); g != nil {
				n, _ := strconv.Atoi(g[1] + g[2])
				m.Now = slices.Contains(urgent, n)
			}
			for _, p := range m.Files {
				if !IsEntry(p) {
					continue
				}
				if id, err := repo.EntryID(at, p); err != nil {
					return nil, err
				} else if id == "" {
					continue // this commit took it away
				}
				text, err := repo.FileAt(at, p)
				if err != nil {
					return nil, err
				}
				m.Fixes = m.Fixes || Fixes(text)
			}
		}
		out = append(out, m)
		at = parents[0]
	}
	return out, nil
}

func committed(repo *gitcore.Repo, id string) (time.Time, error) {
	raw, err := repo.RawCommit(id)
	if err != nil {
		return time.Time{}, err
	}
	for _, l := range strings.Split(string(raw), "\n") {
		if l == "" {
			break
		}
		if f := strings.Fields(l); f[0] == "committer" && len(f) > 2 {
			sec, err := strconv.ParseInt(f[len(f)-2], 10, 64)
			return time.Unix(sec, 0), err
		}
	}
	return time.Time{}, fmt.Errorf("%s does not say when it was made", id)
}

// checkOf says what the cheap checks say for a commit. A cancelled run says nothing: the
// push that came after it has its own.
func checkOf(f deskkit.TrainForge, home deskkit.ForgeRepo, sha string) (string, error) {
	all, err := f.ChecksAtHead(home, sha)
	if err != nil {
		return "", err
	}
	is, newest := "", ""
	for _, c := range all.CheckRuns {
		if c.Name != mainCheck || c.AppSlug != "github-actions" || c.StartedAt < newest {
			continue
		}
		newest = c.StartedAt
		switch {
		case c.Status != "completed":
			is = "running"
		case c.Conclusion == "success":
			is = "passed"
		case c.Conclusion == "cancelled" || c.Conclusion == "skipped":
			is = ""
		default:
			is = "failed"
		}
	}
	return is, nil
}
