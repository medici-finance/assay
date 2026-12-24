package main

import (
	"encoding/json"
	"errors"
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
// at the merge-base is refused, except an approved archive move of an
// unchanged file (verifyEditArchives). A delivered row's brief file that is
// not a regular file fails closed. For every brief file the pull request changes
// whose board row at the merge-base is delivered
// (implemented, verified or done), it compares the Verify section at the
// merge-base with the section at HEAD. A changed section passes when it is
// either:
//
//   - a byte-identical return, version equal, to the accepted state: the
//     latest delivery or the last link, or the state before the latest link so a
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
//
// The merge-base is taken against the base branch as it is in the checkout,
// never against the event's base commit: that commit stays where the branch
// was when the pull request was opened or last pushed, so a comparison from it
// charges the pull request with every later edit on the base branch (#9756).

// verifyEditPR is the pull request the guard judges.
type verifyEditPR struct {
	BaseRef string // the event's base branch name
	BaseSHA string // the event's base commit
	HeadSHA string // the event's head commit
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
				Ref string `json:"ref"`
				SHA string `json:"sha"`
			} `json:"base"`
			Head struct {
				SHA string `json:"sha"`
			} `json:"head"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return pr, true, fmt.Sprintf("the event payload is not JSON (%v)", err)
	}
	if ev.PullRequest == nil || ev.PullRequest.Base.SHA == "" {
		return pr, true, "the event payload carries no pull request base commit"
	}
	if ev.PullRequest.Base.Ref == "" || ev.PullRequest.Head.SHA == "" {
		return pr, true, "the event payload carries no pull request base branch or head commit"
	}
	pr.BaseRef = ev.PullRequest.Base.Ref
	pr.BaseSHA = ev.PullRequest.Base.SHA
	pr.HeadSHA = ev.PullRequest.Head.SHA
	if ev.PullRequest.Body != nil {
		pr.Body = *ev.PullRequest.Body
	}
	return pr, true, ""
}

// verifyEditBriefRe matches a brief file in each place a board row's brief
// may live (spec/reader-capabilities-v1.md): docs/streams/<stream>/, its
// done/ archive, and the whole-stream archive docs/archive/<stream>/ (with its
// own done/). It captures the area, the stream, the done/ level and the brief
// number the board row carries.
var verifyEditBriefRe = regexp.MustCompile(`^docs/(streams|archive)/([^/]+)/(done/)?brief-([0-9]+[a-z]?)(?:-[^/]*)?\.md$`)

// verifyEditPlace is where a brief file lives: its row and its archive level
// (0 the stream, 1 the stream's done/, 2 the archived stream, 3 its done/).
type verifyEditPlace struct {
	stream, num string
	level       int
}

// verifyEditWhere parses rel as a brief file; ok is false for any other path.
func verifyEditWhere(rel string) (p verifyEditPlace, ok bool) {
	m := verifyEditBriefRe.FindStringSubmatch(rel)
	if m == nil {
		return p, false
	}
	p = verifyEditPlace{stream: m[2], num: m[4]}
	if m[1] == "archive" {
		p.level += 2
	}
	if m[3] != "" {
		p.level++
	}
	return p, true
}

// verifyEditArchives reports whether moving src to dst is an approved archive
// move (spec/reader-capabilities-v1.md; precedent #827): the same row and the
// same file name, one or more levels further archived — the stream's done/,
// or docs/archive/<stream>/ (with the whole stream or alone).
func verifyEditArchives(src, dst string) bool {
	a, okA := verifyEditWhere(src)
	b, okB := verifyEditWhere(dst)
	return okA && okB && a.stream == b.stream && a.num == b.num &&
		path.Base(src) == path.Base(dst) && b.level > a.level && (a.level != 1 || b.level != 2)
}

// verifyEditRegular reports whether a tree mode is a regular file's.
func verifyEditRegular(mode string) bool { return mode == "100644" || mode == "100755" }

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

// contains reports whether commit old is tip or an ancestor of it; ok is false
// when that could not be read. Both are full commit ids.
func (v verifyEditRepo) contains(tip, old string) (in, ok bool) {
	switch v.r.MergeBase(old, tip) {
	case evaluation.HistoryRelated:
	case evaluation.HistoryUnrelated:
		return false, true
	default:
		return false, false
	}
	bases, ok := v.r.MergeBaseAll(old, tip)
	return ok && slices.Contains(bases, old), ok
}

// parents returns the parent ids commit records, in order, from the commit
// object itself, so a shallow boundary does not hide them; ok is false when the
// object cannot be read as a commit. A parent need not be in the repository.
func (v verifyEditRepo) parents(commit string) (parents []string, ok bool) {
	got, ok := v.r.CatObjects([]string{commit})
	o, found := got[commit]
	if !ok || !found || o.Type != "commit" || o.OID != commit {
		return nil, false
	}
	return evaluation.CommitParents(o.Content)
}

// judgedBase returns the base-branch commit the pull request's own changes are
// measured from (#9756). When head is the forge's merge of the pull request
// (two parents, the second the event's head commit), that is its first parent.
// Otherwise it is the single merge-base of head and the base branch's
// remote-tracking tip. A pull request that merged the base branch into itself is
// judged the same way: what it took over unchanged is not in the comparison,
// what it changed is.
//
// The parents are read from the commit under judgement, so they are not
// trusted alone: the first parent must be on the base branch and must hold the
// event's base commit. Anything unreadable, and anything that fails either
// test, is an error: the caller fails closed and nothing falls back to another
// comparison.
func (v verifyEditRepo) judgedBase(pr verifyEditPR, head string) (string, error) {
	ref := "refs/remotes/origin/" + pr.BaseRef
	tip, err := v.commit(ref)
	if err != nil {
		return "", fmt.Errorf("%w; fetch the base branch with full history", err)
	}
	parents, ok := v.parents(head)
	if !ok {
		return "", errors.New("the parents of HEAD could not be read")
	}
	merge := len(parents) == 2 && parents[1] == pr.HeadSHA
	from := tip
	if merge {
		from = parents[0]
		if in, ok := v.contains(tip, from); !ok || !in {
			return "", fmt.Errorf("the first parent %s of the merge commit HEAD could not be shown to be on %s", shortSHA(from), ref)
		}
	}
	old, err := v.commit(pr.BaseSHA)
	if err != nil {
		return "", err
	}
	if in, ok := v.contains(from, old); !ok || !in {
		return "", fmt.Errorf("the event's base commit %s could not be shown to be in the base branch at %s", shortSHA(old), shortSHA(from))
	}
	if merge {
		return from, nil
	}
	bases, ok := v.r.MergeBaseAll(tip, head)
	if !ok || len(bases) != 1 {
		return "", fmt.Errorf("no single merge-base of %s and HEAD could be read (%d found); fetch full history", ref, len(bases))
	}
	return bases[0], nil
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

// changed lists the stream-root-relative paths under docs/streams and
// docs/archive that differ between base and head; renames are not detected,
// so a move lists both ends.
func (v verifyEditRepo) changed(base, head string) ([]string, error) {
	names, ok := v.r.DiffNames(base, head)
	if !ok {
		return nil, fmt.Errorf("git diff failed")
	}
	var out []string
	for _, n := range names {
		if rel, in := strings.CutPrefix(n, v.prefix); in && (strings.HasPrefix(rel, "docs/streams/") || strings.HasPrefix(rel, "docs/archive/")) {
			out = append(out, rel)
		}
	}
	return out, nil
}

// rowFiles lists the brief files bound to row stream/num at commit, in every
// place verifyEditBriefRe names, sorted.
func (v verifyEditRepo) rowFiles(commit, stream, num string) ([]string, error) {
	all := v.r.TreeFiles(commit)
	if all == nil {
		return nil, fmt.Errorf("the tree of %s could not be listed", shortSHA(commit))
	}
	var files []string
	for _, n := range all {
		rel, in := strings.CutPrefix(n, v.prefix)
		if p, ok := verifyEditWhere(rel); in && ok && p.stream == stream && p.num == num {
			files = append(files, rel)
		}
	}
	sort.Strings(files)
	return files, nil
}

// irregular returns the first of files that is not a regular file at commit
// (a symbolic link or a submodule), "" when every one is regular.
func (v verifyEditRepo) irregular(commit string, files []string) (string, error) {
	entries, ok := v.r.TreeModes(commit)
	if !ok {
		return "", fmt.Errorf("the tree of %s could not be listed", shortSHA(commit))
	}
	modes := make(map[string]string, len(entries))
	for _, e := range entries {
		modes[e.Path] = e.Mode
	}
	for _, f := range files {
		if !verifyEditRegular(modes[v.prefix+f]) {
			return f, nil
		}
	}
	return "", nil
}

// verifyEditBoards are the READMEs that may carry row stream/num: the live
// stream's and the archived stream's.
func verifyEditBoards(stream string) []string {
	return []string{path.Join("docs", "streams", stream), path.Join("docs", "archive", stream)}
}

// verifyEditBoardStatus reads row stream/num from each README's bytes: a
// delivered status on either wins, so a live stream that reuses an archived
// stream's name cannot unguard the archived row (F6).
func verifyEditBoardStatus(raws [][]byte, stream, num string) (string, bool) {
	status, found := "", false
	for _, raw := range raws {
		st, row := verifyEditRowStatus(raw, stream, num)
		if row && verifyEditDelivered(st) {
			return st, true
		}
		if row && !found {
			status, found = st, true
		}
	}
	return status, found
}

// rowStatus reads row stream/num's board status at commit from the live and
// the archived stream README (verifyEditBoardStatus).
func (v verifyEditRepo) rowStatus(commit, stream, num string) (string, bool, error) {
	var raws [][]byte
	for _, dir := range verifyEditBoards(stream) {
		got, err := v.objects([]string{commit}, path.Join(dir, "README.md"))
		if err != nil {
			return "", false, err
		}
		if o, found := got[commit]; found {
			raws = append(raws, o.Content)
		}
	}
	st, row := verifyEditBoardStatus(raws, stream, num)
	return st, row, nil
}

// archived reports whether head holds every base file of a row only at an
// approved archive place (verifyEditArchives), each byte-identical: the same
// blob id. Any edit, extra file or other destination does not pass.
func (v verifyEditRepo) archived(base, head string, was, now []string) (bool, error) {
	if len(was) == 0 || len(was) != len(now) {
		return false, nil
	}
	var specs []string
	for i := range was {
		if !verifyEditArchives(was[i], now[i]) {
			return false, nil
		}
		specs = append(specs, base+":"+v.prefix+was[i], head+":"+v.prefix+now[i])
	}
	got, ok := v.r.CatObjects(specs)
	if !ok {
		return false, fmt.Errorf("the moved brief files could not be read")
	}
	for i := 0; i < len(specs); i += 2 {
		a, okA := got[specs[i]]
		b, okB := got[specs[i+1]]
		if !okA || !okB || a.Type != "blob" || a.OID != b.OID {
			return false, nil
		}
	}
	return true, nil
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
// link can be reverted, and a return two or more links back does not pass.
// After a single link the state before it is the delivery, so offline the
// delivered table stays reachable; the post-merge checks judge it. Any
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

// history reads what verifyEditAccepted takes: rel at the latest delivery —
// the first commit of the run of first-parent commits ending at base where
// row stream/num reads delivered, so a demote and re-delivery re-anchors
// (F1b) — then rel at each later first-parent commit up to base that changed
// it. The board is read where rowStatus reads it, not beside the brief, so a
// brief under done/ or archived alone keeps its round trip (F5); for such a
// brief the anchor moves forward to its archive move, which the guard only
// passes byte-identical. When the brief at base carries a Re-Baseline line
// (#8881) the anchor moves forward to the re-baselining commit
// (rebaselineHistoryStart). One listing per directory and first-parent commit
// and one batch per blob set; the walk runs only for a delivered section the
// pull request changes undeclared.
func (v verifyEditRepo) history(base, stream, num, rel string) ([]verifyEditState, error) {
	fps, ok := v.r.FirstParents(base)
	if !ok || len(fps) == 0 {
		return nil, fmt.Errorf("the first-parent history of %s could not be read", shortSHA(base))
	}
	slices.Reverse(fps)
	briefDir := path.Dir(rel)
	dirs := verifyEditBoards(stream)
	if !slices.Contains(dirs, briefDir) {
		dirs = append(dirs, briefDir)
	}
	type ids struct {
		readmes []string
		brief   string
	}
	at := make([]ids, len(fps))
	var readmes []string
	seen := map[string]bool{}
	for d, dir := range dirs {
		trees, err := v.objects(fps, dir)
		if err != nil {
			return nil, err
		}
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
				case e.name == "README.md" && d < 2:
					at[i].readmes = append(at[i].readmes, e.oid)
					if !seen[e.oid] {
						seen[e.oid] = true
						readmes = append(readmes, e.oid)
					}
				case e.name == path.Base(rel) && dir == briefDir:
					at[i].brief = e.oid
				}
			}
		}
	}
	boards, ok := v.r.CatObjects(readmes)
	if !ok {
		return nil, fmt.Errorf("the stream README history could not be read")
	}
	delivered := func(i int) bool {
		var raws [][]byte
		for _, r := range at[i].readmes {
			if o, found := boards[r]; found {
				raws = append(raws, o.Content)
			}
		}
		st, row := verifyEditBoardStatus(raws, stream, num)
		return row && verifyEditDelivered(st)
	}
	delivery := len(fps)
	for delivery > 0 && delivered(delivery-1) {
		delivery--
	}
	if delivery == len(fps) {
		return nil, fmt.Errorf("no first-parent commit up to %s shows %s/%s delivered", shortSHA(base), stream, num)
	}
	delivered0 := delivery
	if place, _ := verifyEditWhere(rel); place.level > 0 {
		for delivery < len(fps)-1 && at[delivery].brief == "" {
			delivery++ // an archived brief anchors on its archive move
		}
	}
	// A re-baselined delivery (#8881) starts the walk at its re-baselining
	// commit, so the table before the re-baseline is no longer accepted. The
	// descriptor is read from the brief at base; a malformed line, or a
	// commit off the first-parent history after the delivery, fails closed.
	// The commit is searched from the delivery itself, not the archive move:
	// a brief re-baselined and then archived starts at the later of the two.
	var atBase []byte
	if b := at[len(fps)-1].brief; b != "" {
		got, ok := v.r.CatObjects([]string{b})
		o, found := got[b]
		if !ok || !found {
			return nil, fmt.Errorf("%s could not be read at %s", rel, shortSHA(base))
		}
		atBase = o.Content
	}
	start, why := rebaselineHistoryStart(fps, delivered0, atBase)
	if why != "" {
		return nil, errors.New(why)
	}
	delivery = max(delivery, start)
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
	base, err := v.judgedBase(pr, head)
	if err != nil {
		return []string{fmt.Sprintf("verify-edit guard (#7870): %v — failing closed", err)}
	}
	names, err := v.changed(base, head)
	if err != nil {
		return []string{fmt.Sprintf("verify-edit guard (#7870): the changed files could not be listed (%v) — failing closed", err)}
	}
	type rowKey struct{ stream, num string }
	seen := map[rowKey]bool{}
	var keys []rowKey
	for _, rel := range names {
		if p, ok := verifyEditWhere(rel); ok && !seen[rowKey{p.stream, p.num}] {
			seen[rowKey{p.stream, p.num}] = true
			keys = append(keys, rowKey{p.stream, p.num})
		}
	}
	var problems []string
	for _, k := range keys {
		id := k.stream + "/" + k.num
		status, row, err := v.rowStatus(base, k.stream, k.num)
		if err != nil {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: %v — failing closed", id, err))
			continue
		}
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
		odd, err := v.irregular(base, was)
		if err == nil && odd == "" {
			odd, err = v.irregular(head, now)
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: %v — failing closed", id, err))
			continue
		}
		if odd != "" {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: the brief file %s of a row the board shows %s is not a regular file, so its Verify table cannot be judged — failing closed", id, odd, status))
			continue
		}
		if slices.Equal(was, now) {
			for _, rel := range was {
				if p := v.fileProblem(base, head, pr.Body, k.stream, k.num, rel, status); p != "" {
					problems = append(problems, p)
				}
			}
			continue
		}
		moved, err := v.archived(base, head, was, now)
		if err != nil {
			problems = append(problems, fmt.Sprintf("verify-edit guard (#7870): %s: %v — failing closed", id, err))
			continue
		}
		if !moved {
			problems = append(problems, fmt.Sprintf("%s: this pull request adds, removes or moves the brief file of row %s, which the board shows %s at the merge-base %s (merge-base %q, head %q). The accepted Verify table and every acceptance transition are bound to the delivered file's path, so the guard cannot judge a moved table; restore the file at its merge-base path, or archive it unchanged (docs/protected-paths.md#explicit-human-approved-acceptance-transitions)",
				verifyEditRowDir(was, now), id, status, shortSHA(base), was, now))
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

// verifyEditRowDir is the directory of a row's first brief file, at the
// merge-base when it has one, so a PROBLEM names where the row's file lives.
func verifyEditRowDir(was, now []string) string {
	if len(was) > 0 {
		return path.Dir(was[0])
	}
	if len(now) > 0 {
		return path.Dir(now[0])
	}
	return "docs/streams"
}
