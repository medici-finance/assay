package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
)

// verifyeditguard.go — the pull-request side of the acceptance-transition
// rule (#7870). docs/protected-paths.md makes a delivered brief's Verify table
// immutable unless an approved acceptance transition accompanies the change.
// The post-merge checks judge a transition once it is recorded; nothing
// stopped a pull request from editing a delivered table without declaring one,
// so a sweep-shaped edit could land and only be noticed much later (#7869).
//
// This rule runs only on a pull_request event. For every brief file the pull
// request changes whose board row at the merge-base is delivered
// (implemented, verified or done), it compares the Verify section at the
// merge-base with the section at HEAD. A changed section passes when it is
// either:
//
//   - a byte-identical return to the section as delivered (the round trip
//     docs/protected-paths.md already allows), or
//   - a declared transition: the brief-v2 `version:` goes up by exactly one AND
//     the pull request body carries the same marker a transition's decision
//     issue carries, `<!-- acceptance-transition: <brief path> -->`.
//
// Anything else is a PROBLEM naming the brief and what is missing. The human
// approval itself names the amendment commit, so it can only exist after the
// merge; the post-merge acceptance checks still require it. An unreadable
// event payload or an unreadable history fails closed.

// verifyEditPR is the pull request the guard judges.
type verifyEditPR struct {
	BaseSHA string
	Body    string
}

// verifyEditPRFn is the seam the tests replace; it reads the runner's event.
// on is false outside a pull_request event; why is non-empty when the event
// is a pull request whose payload could not be read.
var verifyEditPRFn = verifyEditPRFromEvent

func verifyEditPRFromEvent() (pr verifyEditPR, on bool, why string) {
	switch os.Getenv("GITHUB_EVENT_NAME") {
	case "pull_request", "pull_request_target":
	default:
		return pr, false, ""
	}
	p := os.Getenv("GITHUB_EVENT_PATH")
	if p == "" {
		return pr, true, "GITHUB_EVENT_PATH is unset"
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return pr, true, fmt.Sprintf("the event payload could not be read (%v)", err)
	}
	var ev struct {
		PullRequest *struct {
			Body *string `json:"body"`
			Base struct {
				SHA string `json:"sha"`
			} `json:"base"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return pr, true, fmt.Sprintf("the event payload is not JSON (%v)", err)
	}
	if ev.PullRequest == nil || ev.PullRequest.Base.SHA == "" {
		return pr, true, "the event payload carries no pull request base commit"
	}
	pr.BaseSHA = ev.PullRequest.Base.SHA
	if ev.PullRequest.Body != nil {
		pr.Body = *ev.PullRequest.Body
	}
	return pr, true, ""
}

// verifyEditBriefRe matches a stream brief file, capturing the stream
// directory and the brief number the board row carries.
var verifyEditBriefRe = regexp.MustCompile(`^docs/streams/([^/]+)/brief-([0-9]+[a-z]?)(?:-[^/]*)?\.md$`)

// verifyEditDelivered reports whether a board status is delivered: the brief's
// Verify table is then the accepted one.
func verifyEditDelivered(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "implemented", "verified", "done":
		return true
	}
	return false
}

// verifyEditMarker reports whether body carries the acceptance-transition
// marker for rel (docs/protected-paths.md vocabulary).
func verifyEditMarker(body, rel string) bool {
	want := "<!-- acceptance-transition: " + rel + " -->"
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// verifyEditGit runs a provenance read and returns its trimmed output.
func verifyEditGit(root string, args ...string) (string, error) {
	out, err := historyGit(root, args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// verifyEditSection reads rel at rev and returns its Verify section (CRLF
// normalized, frontmatter stripped) and its brief-v2 version (0 when absent).
// exists is false when rel is absent at rev.
func verifyEditSection(root, rev, rel string) (section string, version int, exists bool, err error) {
	out, gerr := historyGit(root, "show", rev+":"+rel).Output()
	if gerr != nil {
		if _, terr := verifyEditGit(root, "cat-file", "-e", rev+"^{commit}"); terr != nil {
			return "", 0, false, fmt.Errorf("revision %s is not readable (%v)", rev, terr)
		}
		return "", 0, false, nil
	}
	content := strings.ReplaceAll(string(out), "\r\n", "\n")
	if bf, ok, perr := parseBriefFileBytes(rel, out); perr == nil && ok {
		version = bf.Version
	}
	if _, body, serr := splitFrontmatter(content); serr == nil {
		content = body
	}
	return extractSectionByPrefix(content, "Verify"), version, true, nil
}

// verifyEditRowStatus returns the board status of brief num in the stream
// README at rev; ok is false when no such row exists there.
func verifyEditRowStatus(root, rev, stream, num string) (status string, ok bool) {
	content, found := readmeAtCommit(root, rev, path.Join("docs", "streams", stream, "README.md"))
	if !found {
		return "", false
	}
	_, rows, parsed := parseStreamSnapshot(content, stream)
	if !parsed {
		return "", false
	}
	for _, b := range rows {
		if b.Num == num {
			return b.Status, true
		}
	}
	return "", false
}

// verifyEditDeliveredAt finds the first first-parent commit up to base at
// which the brief's row reads delivered, and returns the Verify section there.
func verifyEditDeliveredAt(root, base, stream, num, rel string) (string, error) {
	readme := path.Join("docs", "streams", stream, "README.md")
	out, err := verifyEditGit(root, "log", "--first-parent", "--reverse", "--format=%H", base, "--", readme)
	if err != nil {
		return "", err
	}
	for _, sha := range strings.Fields(out) {
		if st, ok := verifyEditRowStatus(root, sha, stream, num); ok && verifyEditDelivered(st) {
			section, _, _, serr := verifyEditSection(root, sha, rel)
			return section, serr
		}
	}
	return "", fmt.Errorf("no first-parent commit up to %s shows %s/%s delivered", base, stream, num)
}

// verifyEditGuardProblems is the rule. root is the repository root; HEAD is
// the pull request's checked-out revision.
func verifyEditGuardProblems(root string) []string {
	pr, on, why := verifyEditPRFn()
	if !on {
		return nil
	}
	if why != "" {
		return []string{fmt.Sprintf("verify-edit guard (#7870): %s, so the pull request's edits to delivered Verify tables cannot be judged — failing closed", why)}
	}
	base, err := verifyEditGit(root, "merge-base", pr.BaseSHA, "HEAD")
	if err != nil {
		return []string{fmt.Sprintf("verify-edit guard (#7870): the merge-base of %s and HEAD could not be read (%v) — fetch full history; failing closed", pr.BaseSHA, err)}
	}
	names, err := verifyEditGit(root, "diff", "--name-only", "--no-renames", base, "HEAD", "--", "docs/streams")
	if err != nil {
		return []string{fmt.Sprintf("verify-edit guard (#7870): the changed files could not be listed (%v) — failing closed", err)}
	}
	var problems []string
	for _, rel := range strings.Fields(names) {
		m := verifyEditBriefRe.FindStringSubmatch(rel)
		if m == nil {
			continue
		}
		stream, num := m[1], m[2]
		status, ok := verifyEditRowStatus(root, base, stream, num)
		if !ok || !verifyEditDelivered(status) {
			continue // not delivered at the base: its table is not yet accepted
		}
		was, wasVersion, wasThere, err := verifyEditSection(root, base, rel)
		if err != nil {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: %v — failing closed", rel, err))
			continue
		}
		now, nowVersion, nowThere, err := verifyEditSection(root, "HEAD", rel)
		if err != nil {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: %v — failing closed", rel, err))
			continue
		}
		if !wasThere || !nowThere || was == now {
			continue // added, removed or moved files are judged by the closure checks; unchanged passes
		}
		if delivered, derr := verifyEditDeliveredAt(root, base, stream, num, rel); derr == nil && delivered == now {
			continue // a byte-identical return to the delivered table
		}
		var missing []string
		if wasVersion == 0 || nowVersion != wasVersion+1 {
			missing = append(missing, fmt.Sprintf("a brief-v2 `version:` bump by exactly one (base %d, head %d)", wasVersion, nowVersion))
		}
		if !verifyEditMarker(pr.Body, rel) {
			missing = append(missing, fmt.Sprintf("the pull request body line `<!-- acceptance-transition: %s -->`", rel))
		}
		if len(missing) == 0 {
			continue
		}
		problems = append(problems, fmt.Sprintf("%s: this pull request edits the Verify table of %s/%s, which the board shows %s at the merge-base %s, without an acceptance transition; it needs %s, and the human approval on a decision issue after merge (docs/protected-paths.md#explicit-human-approved-acceptance-transitions). Revert the Verify edit or declare the transition",
			rel, stream, num, strings.ToLower(strings.TrimSpace(status)), shortSHA(base), strings.Join(missing, " and ")))
	}
	sort.Strings(problems)
	return problems
}
