package main

// newbriefopenprs.go — the open-pull-request half of newbrief's number allotment
// (issue #8622).
//
// THE DEFECT. newbrief picked "the next free number in the stream" from the
// stream directory alone, so a brief that existed only in an open pull request
// was invisible to it, and an explicit --number was checked for shape only. Two
// briefs could then carry one ID: graph-execution/44 landed on main while an
// open draft PR already held a different brief under that number.
//
// WHAT THIS FILE DOES. Once per run it lists the repository's open pull
// requests and records which brief numbers their changed files touch under
// docs/streams/<stream>/. The default path numbers past them; an explicit
// --number one of them holds is refused, naming the PR. A touched file counts
// whether the PR adds, edits or deletes it, so a PR that renumbers a brief away
// still holds the old number while it is open. That errs toward skipping a
// number, which costs nothing; it never errs toward reuse.
//
// THREE-STATE. The read is a forge call, and it can fail: no gh, no credential,
// no network, a repository that is not on GitHub, or a stream README with no
// `repo:`. A failed read is could-not-check. newbrief says so on stderr and
// allots from the local tree alone, as it did before this file existed; it never
// reports the unread forge as clean. A read that is incomplete (the PR list
// reached its limit, or a PR has more changed files than the listing returns)
// is reported as partial, naming what it could not see.
//
// WHAT THIS IS NOT. It is the authoring-time check, not a gate. A brief written
// by hand, or two newbrief runs that race before either PR opens, is not caught
// here. The gate is `statusgen --lint` (brieffile.go, rule brief-id-duplicate):
// CI lints each pull request merged with main, so a PR whose brief ID main
// already carries goes red. It reads no forge. Two open PRs that pick one ID
// both pass until the first merges; the second then goes red on its next run.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"sort"
	"strconv"
	"strings"
)

// newBriefOpenPRLimit bounds the open-PR listing. A listing that returns this
// many PRs may have been cut short, and is reported as partial.
const newBriefOpenPRLimit = 1000

// openPRBriefNums is what one read of the open pull requests found for a stream.
type openPRBriefNums struct {
	held    map[string][]int // brief-number key (briefNumKey) -> open PR numbers touching brief-<NN>-*.md in the stream
	prs     int              // open PRs read
	partial []string         // what the read could not see in full; empty means the read was complete
}

// newBriefOpenPRs performs the open-PR read. It is a package-level var so tests
// substitute a fake without a forge call (the same seam as newBriefFreshness).
var newBriefOpenPRs = defaultNewBriefOpenPRs

// defaultNewBriefOpenPRs lists the open PRs of repo with their changed files and
// returns the brief numbers they touch in stream. A non-nil error means the read
// did not happen; the caller must then report could-not-check.
func defaultNewBriefOpenPRs(repo, stream string) (openPRBriefNums, error) {
	out, err := ghGuard(exec.Command("gh", "pr", "list", "-R", repo, "--state", "open",
		"--limit", strconv.Itoa(newBriefOpenPRLimit), "--json", "number,changedFiles,files")).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return openPRBriefNums{}, fmt.Errorf("`gh pr list -R %s` failed: %s", repo, firstLine(string(ee.Stderr)))
		}
		return openPRBriefNums{}, fmt.Errorf("`gh pr list -R %s` failed: %v", repo, err)
	}
	return parseOpenPRBriefs(out, stream, newBriefOpenPRLimit)
}

// parseOpenPRBriefs reads a `gh pr list --json number,changedFiles,files`
// document and returns the brief numbers its PRs touch in stream.
func parseOpenPRBriefs(data []byte, stream string, limit int) (openPRBriefNums, error) {
	var raw []struct {
		Number       int `json:"number"`
		ChangedFiles int `json:"changedFiles"`
		Files        []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return openPRBriefNums{}, fmt.Errorf("the open-PR listing is not the expected JSON: %v", err)
	}
	res := openPRBriefNums{held: map[string][]int{}, prs: len(raw)}
	if limit > 0 && len(raw) >= limit {
		res.partial = append(res.partial, fmt.Sprintf("the listing returned %d PRs, its limit, so older open PRs were not read", len(raw)))
	}
	dir := "docs/streams/" + stream
	var cut []string
	for _, pr := range raw {
		if len(pr.Files) < pr.ChangedFiles {
			cut = append(cut, fmt.Sprintf("#%d (%d of %d files listed)", pr.Number, len(pr.Files), pr.ChangedFiles))
		}
		seen := map[string]bool{}
		for _, f := range pr.Files {
			if path.Dir(f.Path) != dir {
				continue
			}
			m := newBriefNumRe.FindStringSubmatch(path.Base(f.Path))
			if m == nil {
				continue
			}
			k := briefNumKey(m[1])
			if !seen[k] {
				seen[k] = true
				res.held[k] = append(res.held[k], pr.Number)
			}
		}
	}
	if len(cut) > 0 {
		res.partial = append(res.partial, "PRs with more changed files than the listing returns: "+strings.Join(cut, ", "))
	}
	for k := range res.held {
		sort.Ints(res.held[k])
	}
	return res, nil
}

// briefNumKey normalises a brief number for comparison: leading zeros of the
// numeric part are dropped and a letter suffix is kept, so "07", "7" and "007"
// are one number and "12a" stays distinct from "12".
func briefNumKey(n string) string {
	n = strings.TrimSpace(n)
	digits := strings.TrimRightFunc(n, func(r rune) bool { return r < '0' || r > '9' })
	suffix := n[len(digits):]
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		digits = "0"
	}
	return digits + suffix
}

// briefNumValue is the numeric part of a brief number key, for "next free"
// arithmetic; a key with no digits reads as 0.
func briefNumValue(key string) int {
	digits := strings.TrimRightFunc(key, func(r rune) bool { return r < '0' || r > '9' })
	n, _ := strconv.Atoi(digits)
	return n
}

// prRefs renders PR numbers as "#1, #2".
func prRefs(prs []int) string {
	parts := make([]string, len(prs))
	for i, p := range prs {
		parts[i] = "#" + strconv.Itoa(p)
	}
	return strings.Join(parts, ", ")
}

// newBriefHeldNumbers runs the open-PR read for the stream and reports its
// three-state outcome on stderr. It returns nil when the read did not happen
// (offline, no repo, or a failed read): the caller then allots from the local
// tree alone, and the could-not-check line has already been printed.
func newBriefHeldNumbers(offline bool, repo, stream string, stderr io.Writer) map[string][]int {
	const localOnly = "the number is allotted from the local tree only, and a brief in an open PR may already hold it"
	if offline {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: could-not-check: --offline — open pull requests not read; %s\n", localOnly)
		return nil
	}
	repo = strings.TrimSpace(repo)
	if repo == "" {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: could-not-check: the stream README carries no `repo:` — open pull requests not read; %s\n", localOnly)
		return nil
	}
	res, err := newBriefOpenPRs(repo, stream)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: could-not-check: open pull requests in %s not read (%v); %s\n", repo, err, localOnly)
		return nil
	}
	if len(res.partial) > 0 {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: could-not-check (partial): read %d open PR(s) in %s for brief numbers in stream %s, but not in full — %s; a number held only there may be missed\n",
			res.prs, repo, stream, strings.Join(res.partial, "; "))
	} else {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: checked %d open PR(s) in %s for brief numbers in stream %s\n", res.prs, repo, stream)
	}
	if res.held == nil {
		return map[string][]int{}
	}
	return res.held
}
