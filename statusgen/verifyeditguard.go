package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// verifyeditguard.go — the pull-request side of the acceptance-transition
// rule (#7870). docs/protected-paths.md makes a delivered brief's Verify table
// immutable unless an approved acceptance transition accompanies the change.
// The post-merge checks judge a transition once it is recorded; nothing
// stopped a pull request from editing a delivered table without declaring one,
// so a sweep-shaped edit could land and only be noticed much later (#7869).
//
// This rule runs only on a pull_request event. It is keyed on the board row:
// a pull request that adds, removes or moves the brief file of a row delivered
// at the merge-base is refused. For every brief file the pull request changes
// whose board row at the merge-base is delivered
// (implemented, verified or done), it compares the Verify section at the
// merge-base with the section at HEAD. A changed section passes when it is
// either:
//
//   - a byte-identical return, version equal, to the accepted state: the
//     delivery or the last link, or the state before the latest link so a
//     declined link can be backed out (verifyEditAccepted; the round trip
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

// verifyEditRepo is the rule's history read. It launches no Git of its own:
// every read goes through the coverage reader's existing reads (merge-base,
// -z name diff, -z tree listing, first-parent list, batched object read).
// Paths the rule handles are relative to the stream root; prefix maps them to
// the repository top, so a root below the top is judged like the top (F3).
type verifyEditRepo struct {
	r      coverageRepo
	prefix string
}

func openVerifyEditRepo(root string) (verifyEditRepo, error) {
	r := coverageRepo{root: root}
	prefix, ok := r.RootPrefix()
	if !ok {
		return verifyEditRepo{}, fmt.Errorf("the stream root's place in its repository could not be read")
	}
	return verifyEditRepo{r: r, prefix: prefix}, nil
}

// commit resolves rev to its full commit id.
func (v verifyEditRepo) commit(rev string) (string, error) {
	sha, ok := v.r.ResolveCommit(rev)
	if !ok {
		return "", fmt.Errorf("revision %s is not readable", rev)
	}
	return sha, nil
}

// objects reads rel at each commit in one batch, keyed by commit; a commit
// where rel is absent is absent from the map. Commits must be readable.
func (v verifyEditRepo) objects(commits []string, rel string) (map[string]evaluation.CatObject, error) {
	specs := make([]string, len(commits))
	for i, c := range commits {
		specs[i] = c + ":" + v.prefix + rel
	}
	got, ok := v.r.CatObjects(specs)
	if !ok {
		return nil, fmt.Errorf("%s could not be read", rel)
	}
	out := map[string]evaluation.CatObject{}
	for i, c := range commits {
		if o, found := got[specs[i]]; found {
			out[c] = o
		}
	}
	return out, nil
}

// changed lists the stream-root-relative paths under docs/streams that differ
// between base and head; renames are not detected, so a move lists both ends.
func (v verifyEditRepo) changed(base, head string) ([]string, error) {
	names, ok := v.r.DiffNames(base, head)
	if !ok {
		return nil, fmt.Errorf("git diff failed")
	}
	var out []string
	for _, n := range names {
		if rel, in := strings.CutPrefix(n, v.prefix); in && strings.HasPrefix(rel, "docs/streams/") {
			out = append(out, rel)
		}
	}
	return out, nil
}

// rowFiles lists the brief files bound to row stream/num at commit: every
// docs/streams/<stream>/brief-<num>[-*].md there, sorted.
func (v verifyEditRepo) rowFiles(commit, stream, num string) ([]string, error) {
	all := v.r.TreeFiles(commit)
	if all == nil {
		return nil, fmt.Errorf("the tree of %s could not be listed", shortSHA(commit))
	}
	var files []string
	for _, n := range all {
		rel, in := strings.CutPrefix(n, v.prefix)
		if m := verifyEditBriefRe.FindStringSubmatch(rel); in && m != nil && m[1] == stream && m[2] == num {
			files = append(files, rel)
		}
	}
	sort.Strings(files)
	return files, nil
}

// verifyEditState is one revision of a brief as the guard compares it: the
// Verify section (CRLF normalized, frontmatter stripped) and the brief-v2
// `version:` (0 when absent).
type verifyEditState struct {
	Section string
	Version int
}

// verifyEditParse reads a brief file's bytes as a verifyEditState.
func verifyEditParse(rel string, raw []byte) verifyEditState {
	var st verifyEditState
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if bf, ok, perr := parseBriefFileBytes(rel, raw); perr == nil && ok {
		st.Version = bf.Version
	}
	if _, body, serr := splitFrontmatter(content); serr == nil {
		content = body
	}
	st.Section = extractSectionByPrefix(content, "Verify")
	return st
}

// verifyEditRowStatus returns the board status of brief num in a stream
// README's bytes; ok is false when no such row exists there.
func verifyEditRowStatus(raw []byte, stream, num string) (status string, ok bool) {
	_, rows, parsed := parseStreamSnapshot(string(raw), stream)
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

// verifyEditAccepted is the single notion of the accepted state a
// byte-identical return may reach (docs/protected-paths.md, the #6599 round
// trip): the delivery or the last link, with section AND version equal.
// history is the brief's state at the delivery anchor followed by its state at
// each later first-parent change up to the merge-base. Offline, a link is a
// change that raises `version:` by exactly one over the current accepted
// state; a change that restores the state before the latest link backs that
// link out (a declined approval). Whether a link was approved is a forge
// fact, so the state before the latest link stays reachable too: a declined
// link can be reverted, and a return to anything older does not pass. Any
// other change is an unlinked span and moves nothing. A re-baseline
// descriptor feeds this function a different history[0]; it needs no second
// notion of "accepted".
func verifyEditAccepted(history []verifyEditState) []verifyEditState {
	var links []verifyEditState
	for _, st := range history {
		n := len(links)
		switch {
		case n == 0:
			links = append(links, st)
		case st == links[n-1]:
		case st.Version == links[n-1].Version+1:
			links = append(links, st)
		case n > 1 && st == links[n-2]:
			links = links[:n-1]
		}
	}
	n := len(links)
	if n > 1 {
		return []verifyEditState{links[n-1], links[n-2]}
	}
	return links
}

// history reads what verifyEditAccepted takes: rel at the first first-parent
// commit up to base where row stream/num reads delivered, then rel at each
// later first-parent commit up to base that changed it. One listing of the
// stream directory per first-parent commit and one batch per blob set; the
// walk runs only for a delivered section the pull request changes undeclared.
func (v verifyEditRepo) history(base, stream, num, rel string) ([]verifyEditState, error) {
	fps, ok := v.r.FirstParents(base)
	if !ok || len(fps) == 0 {
		return nil, fmt.Errorf("the first-parent history of %s could not be read", shortSHA(base))
	}
	slices.Reverse(fps)
	trees, err := v.objects(fps, path.Dir(rel))
	if err != nil {
		return nil, err
	}
	type ids struct{ readme, brief string }
	at := make([]ids, len(fps))
	var readmes []string
	seen := map[string]bool{}
	for i, c := range fps {
		o, found := trees[c]
		if !found || o.Type != "tree" {
			continue
		}
		ents, parsed := parseRawTree(o.Content, len(base)/2)
		if !parsed {
			return nil, fmt.Errorf("the stream directory at %s could not be read", shortSHA(c))
		}
		for _, e := range ents {
			switch {
			case e.mode == "40000":
			case e.name == "README.md":
				at[i].readme = e.oid
			case e.name == path.Base(rel):
				at[i].brief = e.oid
			}
		}
		if r := at[i].readme; r != "" && !seen[r] {
			seen[r] = true
			readmes = append(readmes, r)
		}
	}
	boards, ok := v.r.CatObjects(readmes)
	if !ok {
		return nil, fmt.Errorf("the stream README history could not be read")
	}
	delivery := -1
	for i := range fps {
		if o, found := boards[at[i].readme]; found {
			if st, row := verifyEditRowStatus(o.Content, stream, num); row && verifyEditDelivered(st) {
				delivery = i
				break
			}
		}
	}
	if delivery < 0 {
		return nil, fmt.Errorf("no first-parent commit up to %s shows %s/%s delivered", shortSHA(base), stream, num)
	}
	if at[delivery].brief == "" {
		return nil, fmt.Errorf("%s is absent at the delivery %s", rel, shortSHA(fps[delivery]))
	}
	var order, want []string
	prev := ""
	for i := delivery; i < len(fps); i++ {
		if b := at[i].brief; b != prev {
			prev = b
			if b != "" {
				order = append(order, b)
				if !seen[b] {
					seen[b] = true
					want = append(want, b)
				}
			}
		}
	}
	blobs, ok := v.r.CatObjects(want)
	if !ok {
		return nil, fmt.Errorf("the history of %s could not be read", rel)
	}
	history := make([]verifyEditState, 0, len(order))
	for _, b := range order {
		o, found := blobs[b]
		if !found {
			return nil, fmt.Errorf("the history of %s could not be read", rel)
		}
		history = append(history, verifyEditParse(rel, o.Content))
	}
	return history, nil
}

// verifyEditGuardProblems is the rule. root is the stream root (the
// repository top or a directory below it); HEAD is the pull request's
// checked-out revision. The rule is keyed on the board row (stream/NN), never
// on a path, so a move, a removal or a second file for a delivered row is
// judged rather than skipped (F2, S-1).
func verifyEditGuardProblems(root string) []string {
	pr, on, why := verifyEditPRFn()
	if !on {
		return nil
	}
	if why != "" {
		return []string{fmt.Sprintf("verify-edit guard (#7870): %s, so the pull request's edits to delivered Verify tables cannot be judged — failing closed", why)}
	}
	v, err := openVerifyEditRepo(root)
	var head string
	if err == nil {
		head, err = v.commit("HEAD")
	}
	if err != nil {
		return []string{fmt.Sprintf("verify-edit guard (#7870): %v — failing closed", err)}
	}
	bases, ok := v.r.MergeBaseAll(pr.BaseSHA, head)
	if !ok || len(bases) != 1 {
		return []string{fmt.Sprintf("verify-edit guard (#7870): no single merge-base of %s and HEAD could be read (%d found) — fetch full history; failing closed", pr.BaseSHA, len(bases))}
	}
	base := bases[0]
	names, err := v.changed(base, head)
	if err != nil {
		return []string{fmt.Sprintf("verify-edit guard (#7870): the changed files could not be listed (%v) — failing closed", err)}
	}
	type rowKey struct{ stream, num string }
	seen := map[rowKey]bool{}
	var keys []rowKey
	for _, rel := range names {
		if m := verifyEditBriefRe.FindStringSubmatch(rel); m != nil && !seen[rowKey{m[1], m[2]}] {
			seen[rowKey{m[1], m[2]}] = true
			keys = append(keys, rowKey{m[1], m[2]})
		}
	}
	var problems []string
	for _, k := range keys {
		id := k.stream + "/" + k.num
		boards, err := v.objects([]string{base}, path.Join("docs", "streams", k.stream, "README.md"))
		if err != nil {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: %v — failing closed", id, err))
			continue
		}
		status, row := verifyEditRowStatus(boards[base].Content, k.stream, k.num)
		if !row || !verifyEditDelivered(status) {
			continue // not delivered at the base: its table is not yet accepted
		}
		status = strings.ToLower(strings.TrimSpace(status))
		was, err := v.rowFiles(base, k.stream, k.num)
		var now []string
		if err == nil {
			now, err = v.rowFiles(head, k.stream, k.num)
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: the brief files could not be listed (%v) — failing closed", id, err))
			continue
		}
		if !slices.Equal(was, now) {
			problems = append(problems, fmt.Sprintf("docs/streams/%s: this pull request adds, removes or moves the brief file of %s, which the board shows %s at the merge-base %s (merge-base %q, head %q). The accepted Verify table and every acceptance transition are bound to the delivered file's path, so the guard cannot judge a moved table; restore the file at its merge-base path (docs/protected-paths.md#explicit-human-approved-acceptance-transitions)",
				k.stream, id, status, shortSHA(base), was, now))
			continue
		}
		for _, rel := range was {
			if p := v.fileProblem(base, head, pr.Body, k.stream, k.num, rel, status); p != "" {
				problems = append(problems, p)
			}
		}
	}
	sort.Strings(problems)
	return problems
}

// fileProblem judges one delivered brief file present at both base and head;
// "" passes.
func (v verifyEditRepo) fileProblem(base, head, body, stream, num, rel, status string) string {
	got, err := v.objects([]string{base, head}, rel)
	if err != nil {
		return fmt.Sprintf("verify-edit guard (#7870): %s: %v — failing closed", rel, err)
	}
	was, now := verifyEditParse(rel, got[base].Content), verifyEditParse(rel, got[head].Content)
	if was.Section == now.Section {
		return ""
	}
	if history, herr := v.history(base, stream, num, rel); herr == nil {
		for _, accepted := range verifyEditAccepted(history) {
			if accepted == now {
				return "" // a byte-identical return to an accepted state, version equal
			}
		}
	}
	var missing []string
	if was.Version == 0 || now.Version != was.Version+1 {
		missing = append(missing, fmt.Sprintf("a brief-v2 `version:` bump by exactly one (base %d, head %d)", was.Version, now.Version))
	}
	if !verifyEditMarker(body, rel) {
		missing = append(missing, fmt.Sprintf("the pull request body line `<!-- acceptance-transition: %s -->`", rel))
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: this pull request edits the Verify table of %s/%s, which the board shows %s at the merge-base %s, without an acceptance transition; it needs %s, and the human approval on a decision issue after merge (docs/protected-paths.md#explicit-human-approved-acceptance-transitions). Revert the Verify edit or declare the transition",
		rel, stream, num, status, shortSHA(base), strings.Join(missing, " and "))
}
