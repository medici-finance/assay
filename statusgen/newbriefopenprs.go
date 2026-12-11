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
// whether the PR adds, edits or deletes it. A rename is listed under its new
// path only, so a PR that renumbers a brief holds the new number; the old one
// is still held by the file on main, which the local scan sees once the
// checkout is current.
//
// WHAT IT TRUSTS. Only pull requests whose head is in this repository count. A
// fork's pull request is anyone's, so it may neither steer the default number
// nor block an explicit one; a fork that reuses an ID is caught by the tree gate
// when it is linted against main. A brief number past newBriefMaxNum is not a
// brief number here: it is neither counted from a pull request nor allotted, so
// no listing can push the allotment to an absurd value or overflow it.
//
// THREE-STATE. The read is a forge call, and it can fail: no gh, no credential,
// no network, a repository that is not on GitHub, or a stream README with no
// `repo:`. A failed read is could-not-check. newbrief says so on stderr and
// allots from the local tree alone, as it did before this file existed; it never
// reports the unread forge as clean. A read that is incomplete (the PR list
// reached its limit, or a PR has more changed files than the listing returns
// and its per-PR file read failed or was capped too) is reported as partial,
// naming what it could not see.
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
	"slices"
	"sort"
	"strconv"
	"strings"
)

// newBriefOpenPRLimit bounds the open-PR listing. A listing that returns this
// many PRs may have been cut short, and is reported as partial.
const newBriefOpenPRLimit = 1000

// newBriefMaxNum bounds a brief number's numeric part. The corpus uses two
// digits; four leave room for any real stream. A number past it is neither
// counted from an open PR nor allotted, and --number past it is refused.
const newBriefMaxNum = 9999

// openPRBriefNums is what one read of the open pull requests found for a stream.
type openPRBriefNums struct {
	held    map[string][]int // brief-number key (briefNumKey) -> open PR numbers touching brief-<NN>-*.md in the stream
	prs     int              // open PRs read
	forks   int              // PRs whose head is in another repository; not counted
	ignored []string         // brief numbers past newBriefMaxNum, with their PRs; not counted
	partial []string         // what the read could not see in full; empty (with cut) means the read was complete
	cut     []openPRCut      // PRs whose file list is shorter than their changed-file count
}

// openPRCut is a PR whose file listing omitted some of its changed files. err
// is why its per-PR file read failed, when it did.
type openPRCut struct {
	number, listed, changed int
	err                     string
}

// notes is everything the read could not see: the partial notes plus any PR
// whose file list is still cut short.
func (r openPRBriefNums) notes() []string {
	out := append([]string(nil), r.partial...)
	if len(r.cut) > 0 {
		parts := make([]string, len(r.cut))
		for i, c := range r.cut {
			parts[i] = fmt.Sprintf("#%d (%d of %d files listed", c.number, c.listed, c.changed)
			if c.err != "" {
				parts[i] += "; its file read failed: " + c.err
			}
			parts[i] += ")"
		}
		out = append(out, "PRs with more changed files than the listing returns: "+strings.Join(parts, ", "))
	}
	return out
}

// addFiles records the brief numbers pr's changed files touch in stream. A
// number past newBriefMaxNum is noted as ignored, never counted.
func (r *openPRBriefNums) addFiles(stream string, pr int, files []string) {
	dir := "docs/streams/" + stream
	for _, f := range files {
		if path.Dir(f) != dir {
			continue
		}
		m := newBriefNumRe.FindStringSubmatch(path.Base(f))
		if m == nil {
			continue
		}
		k := briefNumKey(m[1])
		if _, ok := briefNumValue(k); !ok {
			r.ignored = append(r.ignored, fmt.Sprintf("%s (#%d)", k, pr))
			continue
		}
		if !slices.Contains(r.held[k], pr) {
			r.held[k] = append(r.held[k], pr)
			sort.Ints(r.held[k])
		}
	}
}

// newBriefOpenPRs performs the open-PR read. It is a package-level var so tests
// substitute a fake without a forge call (the same seam as newBriefFreshness).
var newBriefOpenPRs = defaultNewBriefOpenPRs

// defaultNewBriefOpenPRs lists the open PRs of repo with their changed files and
// returns the brief numbers they touch in stream. A non-nil error means the read
// did not happen; the caller must then report could-not-check.
func defaultNewBriefOpenPRs(repo, stream string) (openPRBriefNums, error) {
	out, err := newBriefGH(fmt.Sprintf("gh pr list -R %s", repo), "pr", "list", "-R", repo, "--state", "open",
		"--limit", strconv.Itoa(newBriefOpenPRLimit), "--json", "number,changedFiles,files,isCrossRepository")
	if err != nil {
		return openPRBriefNums{}, err
	}
	res, err := parseOpenPRBriefs(out, stream, newBriefOpenPRLimit)
	if err != nil {
		return res, err
	}
	res.completeCut(stream, func(pr int) ([]string, error) {
		out, err := newBriefGH(fmt.Sprintf("gh api pulls/%d/files", pr), "api", "--paginate",
			fmt.Sprintf("repos/%s/pulls/%d/files", repo, pr), "--jq", ".[].filename")
		if err != nil {
			return nil, err
		}
		var paths []string
		for _, ln := range strings.Split(string(out), "\n") {
			if ln = strings.TrimSpace(ln); ln != "" {
				paths = append(paths, ln)
			}
		}
		return paths, nil
	})
	return res, nil
}

// newBriefGH runs one gh read through ghGuard and returns its stdout. what
// names the call in an error.
func newBriefGH(what string, args ...string) ([]byte, error) {
	out, err := ghGuard(exec.Command("gh", args...)).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("`%s` failed: %s", what, firstLine(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("`%s` failed: %v", what, err)
	}
	return out, nil
}

// completeCut reads the full file list of each PR the listing cut short (the
// listing returns at most 100 files a PR) and counts what it finds. A PR whose
// read fails, or returns fewer files than it changes (the REST cap), stays cut.
func (r *openPRBriefNums) completeCut(stream string, files func(pr int) ([]string, error)) {
	var still []openPRCut
	for _, c := range r.cut {
		got, err := files(c.number)
		if err != nil {
			c.err = err.Error()
			still = append(still, c)
			continue
		}
		r.addFiles(stream, c.number, got)
		if len(got) < c.changed {
			c.listed = len(got)
			still = append(still, c)
		}
	}
	r.cut = still
}

// parseOpenPRBriefs reads a `gh pr list --json number,changedFiles,files`
// document and returns the brief numbers its PRs touch in stream.
func parseOpenPRBriefs(data []byte, stream string, limit int) (openPRBriefNums, error) {
	var raw []struct {
		Number            int  `json:"number"`
		IsCrossRepository bool `json:"isCrossRepository"`
		ChangedFiles      int  `json:"changedFiles"`
		Files             []struct {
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
	for _, pr := range raw {
		if pr.IsCrossRepository {
			res.forks++
			continue
		}
		if len(pr.Files) < pr.ChangedFiles {
			res.cut = append(res.cut, openPRCut{number: pr.Number, listed: len(pr.Files), changed: pr.ChangedFiles})
		}
		paths := make([]string, len(pr.Files))
		for i, f := range pr.Files {
			paths[i] = f.Path
		}
		res.addFiles(stream, pr.Number, paths)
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
// arithmetic. ok is false when the part does not parse or is past
// newBriefMaxNum: such a number is never counted or allotted.
func briefNumValue(key string) (n int, ok bool) {
	digits := strings.TrimRightFunc(key, func(r rune) bool { return r < '0' || r > '9' })
	n, err := strconv.Atoi(digits)
	if err != nil || n > newBriefMaxNum {
		return 0, false
	}
	return n, true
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
	forks := ""
	if res.forks > 0 {
		forks = fmt.Sprintf(" (%d from forks not counted; the --lint tree gate catches a fork that reuses an ID)", res.forks)
	}
	if notes := res.notes(); len(notes) > 0 {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: could-not-check (partial): read %d open PR(s) in %s for brief numbers in stream %s%s, but not in full — %s; a number held only there may be missed\n",
			res.prs, repo, stream, forks, strings.Join(notes, "; "))
	} else {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: checked %d open PR(s) in %s for brief numbers in stream %s%s\n", res.prs, repo, stream, forks)
	}
	if len(res.ignored) > 0 {
		_, _ = fmt.Fprintf(stderr, "statusgen newbrief: ignored brief number(s) past %d in open PRs: %s\n", newBriefMaxNum, strings.Join(res.ignored, ", "))
	}
	if res.held == nil {
		return map[string][]int{}
	}
	return res.held
}
