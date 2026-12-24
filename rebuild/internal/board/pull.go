package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What a pull-request job must also judge: the rows its merge will move, its edits to delivered Verify tables, and
// what a run from a fork cannot know.

type pullEvent struct {
	PullRequest *struct {
		Number int      `json:"number"`
		Body   *string  `json:"body"`
		Head   pullSide `json:"head"`
		Base   pullSide `json:"base"`
	} `json:"pull_request"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

type pullSide struct {
	SHA  string `json:"sha"`
	Repo *struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}

func (e *pullEvent) body() string {
	if e.PullRequest.Body == nil {
		return ""
	}
	return *e.PullRequest.Body
}

func inPullRequest() bool {
	return in(os.Getenv("GITHUB_EVENT_NAME"), "pull_request", "pull_request_target")
}

func readPullEvent() (e pullEvent, why string) {
	at := os.Getenv("GITHUB_EVENT_PATH")
	if at == "" {
		return e, "GITHUB_EVENT_PATH is unset"
	}
	raw, err := os.ReadFile(at)
	if err != nil {
		return e, fmt.Sprintf("the event payload could not be read (%v)", err)
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, fmt.Sprintf("the event payload is not JSON (%v)", err)
	}
	return e, ""
}

// delivery is what the pull request's body says its merge will deliver.
type delivery struct {
	pr        int
	key       string // the one brief of its Brief: trailer
	undecided string
}

type deliveryRead struct {
	delivery
	why string
}

func (v *View) delivering() (delivery, string) {
	r := once(v, "delivering", func() deliveryRead {
		if !inPullRequest() {
			return deliveryRead{}
		}
		d, why := v.readDelivery()
		return deliveryRead{d, why}
	})
	return r.delivery, r.why
}

func (v *View) readDelivery() (d delivery, why string) {
	e, why := readPullEvent()
	if why != "" {
		return d, why
	}
	if e.PullRequest == nil || e.PullRequest.Number <= 0 {
		return d, "the event payload carries no pull request number"
	}
	d.pr = e.PullRequest.Number
	var body landedPR
	body.readTrailers(e.body())
	if len(body.delivers) != 1 {
		return d, ""
	}
	if e.Repository.FullName == "" {
		return d, "the event payload names no repository, so the brief's partial delivery: claims cannot be resolved"
	}
	partial, undecided := v.partOf(body.delivers[0], d.pr, e.Repository.FullName)
	switch {
	case partial:
	case undecided != "":
		d.undecided = undecided
	default:
		d.key = body.delivers[0]
	}
	return d, ""
}

// partOf is whether a brief declares that this pull request delivers only a part of it.
func (v *View) partOf(key string, pr int, repo string) (partial bool, undecided string) {
	reg, regErr := v.aliases()
	full, doubts, seen := false, map[string]string{}, map[string]bool{}
	for _, s := range v.streams {
		for _, at := range v.briefPaths(s) {
			bf, err := v.brief(at)
			if err != nil || bf == nil || bf.Brief == "" || seen[bf.Brief] {
				continue
			}
			seen[bf.Brief] = true
			if canonicalKey(bf.Brief) != key {
				continue
			}
			for _, c := range bf.Delivery {
				covers := strings.TrimSpace(c.Covers)
				if !in(covers, "full", "partial") {
					continue
				}
				n, here, why := claimedPull(c.In, repo, reg, regErr)
				if why != "" && covers == "partial" && doubts[bf.Brief] == "" {
					doubts[bf.Brief] = fmt.Sprintf("could-not-check the delivery: claim %q of %s: %s — %s derives unknown, not a witnessed implemented", c.In, bf.Brief, why, bf.Brief)
				}
				if why == "" && here && n == pr {
					full, partial = full || covers == "full", partial || covers == "partial"
				}
			}
		}
	}
	if partial && !full {
		return true, ""
	}
	for _, id := range slices.Sorted(maps.Keys(doubts)) {
		return false, doubts[id]
	}
	return false, ""
}

func claimedPull(ref, repo string, reg *aliasRegistry, regErr error) (n int, here bool, why string) {
	alias, num, _ := strings.Cut(strings.TrimSpace(ref), "#")
	n, err := strconv.Atoi(num)
	switch {
	case alias == "" || err != nil || n <= 0:
		return 0, false, "it is not an <alias>#<N> ref"
	case regErr != nil:
		return 0, false, fmt.Sprintf("the alias registry could not be read (%v)", regErr)
	case reg == nil:
		return 0, false, "the tree has no docs/streams/graph-repos.yaml to resolve the alias against"
	}
	e, known := reg.Repos[alias]
	switch {
	case !known:
		return 0, false, fmt.Sprintf("alias %q is not in the registry", alias)
	case e.Unpublished || e.Repo == "":
		return 0, false, fmt.Sprintf("alias %q is withheld in this tree's registry", alias)
	}
	return n, strings.EqualFold(e.Repo, repo), ""
}

func canonicalKey(id string) string {
	if stream, num, ok := briefKey(id); ok {
		return lower(stream) + "/" + num
	}
	return lower(strings.TrimSpace(id))
}

func openStatus(status string) bool {
	return in(lower(strings.TrimSpace(status)), "todo", "in-progress")
}

// names is whether the merge will move this row to implemented.
func (d delivery) names(stream string, b *Brief) bool {
	return d.key != "" && openStatus(b.Status) && d.key == canonicalKey(stream+"/"+b.Num)
}

// moved is the board as the merge will leave it.
func (d delivery) moved(board gateBoard) gateBoard {
	if d.key != "" {
		for _, g := range board {
			if canonicalKey(g.board) == d.key && g.hasRow && g.unreadable == "" && openStatus(g.status) {
				g.pr, g.stood, g.status = d.pr, g.status, "implemented"
			}
		}
	}
	return board
}

// untouchedOnFork excuses a refusal that only says no verifier is bound, on a run from a fork that left the brief alone.
func (v *View) untouchedOnFork(s *Stream, num, refusal string) (untouched bool, why string) {
	if _, unbound := v.cfg.actors(); v.cfg.RoleBots["verifier"] != "" || unbound == "" || !strings.HasSuffix(refusal, "provenance: "+unbound) {
		return false, ""
	}
	type scope struct {
		fork    bool
		why     string
		touched map[string]bool
	}
	f := once(v, "fork scope", func() (f scope) {
		if f.fork, f.why = fromFork(); f.fork {
			f.touched, f.why = v.touchedBriefs()
		}
		return f
	})
	return f.fork && f.why == "" && !f.touched[s.Name+"/"+num], f.why
}

func fromFork() (fork bool, why string) {
	if os.Getenv("GITHUB_EVENT_NAME") != "pull_request" {
		return false, ""
	}
	e, why := readPullEvent()
	named := func(s pullSide) string {
		if s.Repo == nil {
			return ""
		}
		return strings.TrimSpace(s.Repo.FullName)
	}
	switch {
	case why != "":
		return false, why
	case e.PullRequest == nil:
		return false, "the event payload carries no pull request"
	case named(e.PullRequest.Head) == "":
		return false, "the event payload names no head repository"
	case named(e.PullRequest.Base) == "":
		return false, "the event payload names no base repository"
	}
	return !strings.EqualFold(named(e.PullRequest.Head), named(e.PullRequest.Base)), ""
}

// touchedBriefs are the briefs whose files or board row differ from the merge base.
func (v *View) touchedBriefs() (touched map[string]bool, why string) {
	base := v.onlyBase("HEAD", remoteMain)
	if base == "" {
		return nil, fmt.Sprintf("the merge-base with %s could not be resolved", remoteMain)
	}
	edited, err := v.changedBriefs(base)
	if err != nil {
		return nil, fmt.Sprintf("the brief files changed since the merge-base could not be read (%v)", err)
	}
	touched = map[string]bool{}
	for _, s := range v.streams {
		dir := v.rel(s.Dir)
		was, now := map[string][]Brief{}, map[string][]Brief{}
		readable := false
		if raw, err := v.git.show(base, dir+"/README.md"); err == nil {
			old, errOld := parseBriefTable(briefBody(string(raw)))
			cur, _ := v.read(s.Dir + "/README.md")
			rows, errNow := parseBriefTable(briefBody(string(cur)))
			readable = errOld == nil && errNow == nil
			for _, b := range old {
				was[b.Num] = append(was[b.Num], b)
			}
			for _, b := range rows {
				now[b.Num] = append(now[b.Num], b)
			}
		}
		oldFiles, files := map[string][]string{}, map[string][]string{}
		tree := v.git.entries(v.git.at(v.git.commit(base), v.git.line("rev-parse", "--show-prefix")+dir))
		for _, name := range slices.Sorted(maps.Keys(tree)) {
			if num, ok := briefNum(name); ok && isBriefPath(name) {
				oldFiles[num] = append(oldFiles[num], dir+"/"+name)
			}
		}
		for _, p := range v.briefPaths(s) {
			if num, ok := briefNum(p); ok {
				files[num] = append(files[num], v.rel(p))
			}
		}
		for _, b := range s.Briefs {
			if !readable || !reflect.DeepEqual(was[b.Num], now[b.Num]) || !slices.Equal(files[b.Num], oldFiles[b.Num]) ||
				slices.ContainsFunc(files[b.Num], func(p string) bool { _, ok := edited[p]; return ok }) {
				touched[s.Name+"/"+b.Num] = true
			}
		}
	}
	return touched, ""
}

var guardedBriefRe = regexp.MustCompile(`^docs/(streams|archive)/([^/]+)/(done/)?brief-([0-9]+[a-z]?)(?:-[^/]*)?\.md$`)

// place is where a brief file sits: level rises as it is archived.
type place struct {
	stream, num string
	level       int
}

func placeOf(rel string) (p place, ok bool) {
	m := guardedBriefRe.FindStringSubmatch(rel)
	if m == nil {
		return p, false
	}
	p = place{stream: m[2], num: m[4]}
	if m[1] == "archive" {
		p.level = 2
	}
	if m[3] != "" {
		p.level++
	}
	return p, true
}

func deliveredStatus(s string) bool {
	return in(lower(strings.TrimSpace(s)), "implemented", "verified", "done")
}

// tableEdits judges one pull request's edits to the Verify tables of briefs already delivered at its base.
type tableEdits struct {
	*View
	base, head *commitNode
	prefix     string
	body       string
}

func verifyEdits(v *View) (r report) {
	if !inPullRequest() {
		return r
	}
	e, why := readPullEvent()
	if why == "" && (e.PullRequest == nil || e.PullRequest.Base.SHA == "") {
		why = "the event payload carries no pull request base commit"
	}
	if why != "" {
		r.prob("verify-edit guard (#7870): %s, so the pull request's edits to delivered Verify tables cannot be judged — failing closed", why)
		return r
	}
	prefix, err := v.git.run("rev-parse", "--show-prefix")
	if err != nil {
		r.prob("verify-edit guard (#7870): the stream root's place in its repository could not be read — failing closed")
		return r
	}
	head := v.git.line("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if head == "" {
		r.prob("verify-edit guard (#7870): revision HEAD is not readable — failing closed")
		return r
	}
	onBase := e.PullRequest.Base.SHA
	bases := strings.Fields(v.git.line("merge-base", "--all", "--end-of-options", onBase, head))
	if len(bases) != 1 {
		r.prob("verify-edit guard (#7870): no single merge-base of %s and HEAD could be read (%d found) — fetch full history; failing closed", onBase, len(bases))
		return r
	}
	t := &tableEdits{View: v, base: v.git.commit(bases[0]), head: v.git.commit(head), prefix: strings.TrimSpace(prefix), body: e.body()}
	names, err := v.git.run("diff", "--name-only", "--no-renames", "-z", "--end-of-options", bases[0], head, "--")
	if err != nil {
		r.prob("verify-edit guard (#7870): the changed files could not be listed (git diff failed) — failing closed")
		return r
	}
	seen := map[place]bool{}
	for name := range strings.SplitSeq(names, "\x00") {
		rel, ours := strings.CutPrefix(name, t.prefix)
		if p, ok := placeOf(rel); ours && ok {
			p.level = 0
			if !seen[p] {
				seen[p] = true
				t.judge(&r, p)
			}
		}
	}
	return r.sorted()
}

func (p place) boards() []string {
	return []string{"docs/streams/" + p.stream, "docs/archive/" + p.stream}
}

// unlisted is the first of the two commits whose whole tree git cannot list.
func (t *tableEdits) unlisted() string {
	for _, c := range []*commitNode{t.base, t.head} {
		if _, err := t.git.run("ls-tree", "-r", "-z", "--name-only", "--full-tree", c.id); err != nil {
			return c.id
		}
	}
	return ""
}

// statusAt is the row's status at a commit, a delivered one first when both boards hold the row.
func (t *tableEdits) statusAt(c *commitNode, p place) (status string) {
	for _, dir := range p.boards() {
		id := t.git.at(c, t.prefix+dir+"/README.md")
		if id == "" {
			continue
		}
		_, raw, _ := t.git.object(id)
		_, rows, _ := boardRows(string(raw))
		if i := slices.IndexFunc(rows, func(b Brief) bool { return b.Num == p.num }); i >= 0 {
			if deliveredStatus(rows[i].Status) {
				return rows[i].Status
			}
			if status == "" {
				status = rows[i].Status
			}
		}
	}
	return status
}

// filesAt are the brief's files at a commit; odd is one that is no regular file.
func (t *tableEdits) filesAt(c *commitNode, p place) (files []string, odd string) {
	for _, board := range p.boards() {
		for _, dir := range []string{board, board + "/done"} {
			for name, e := range t.git.entries(t.git.at(c, t.prefix+dir)) {
				if q, ok := placeOf(dir + "/" + name); ok && q.num == p.num && !e.dir {
					files = append(files, dir+"/"+name)
				}
			}
		}
	}
	slices.Sort(files)
	for _, f := range files {
		if mode := t.git.entries(t.git.at(c, t.prefix+path.Dir(f)))[path.Base(f)].mode; odd == "" && !in(mode, "100644", "100755") {
			odd = f
		}
	}
	return files, odd
}

func (t *tableEdits) judge(r *report, p place) {
	id := p.stream + "/" + p.num
	closed := func(format string, a ...any) {
		r.prob("verify-edit guard (#7870): "+format+" — failing closed", a...)
	}
	for _, dir := range p.boards() {
		readme := dir + "/README.md"
		if t.git.damaged(func() { t.git.object(t.base.id + ":" + t.prefix + readme) }) {
			closed("%s: %s could not be read", id, readme)
			return
		}
	}
	status := lower(strings.TrimSpace(t.statusAt(t.base, p)))
	if !deliveredStatus(status) {
		return
	}
	if c := t.unlisted(); c != "" {
		closed("%s: the brief files could not be listed (the tree of %s could not be listed)", id, short7(c))
		return
	}
	was, odd := t.filesAt(t.base, p)
	now, oddNow := t.filesAt(t.head, p)
	if odd == "" {
		odd = oddNow
	}
	switch {
	case odd != "":
		r.prob("verify-edit guard (#7870): %s: the brief file %s of a row the board shows %s is not a regular file, so its Verify table cannot be judged — failing closed", id, odd, status)
	case slices.Equal(was, now):
		for _, rel := range was {
			t.judgeFile(r, p, rel, status)
		}
	case len(was) > 0 && len(was) == len(now) && t.git.damaged(func() { t.readAll(was, now) }):
		closed("%s: the moved brief files could not be read", id)
	case !t.archivedUnchanged(was, now):
		dir := "docs/streams"
		if all := slices.Concat(was, now); len(all) > 0 {
			dir = path.Dir(all[0])
		}
		r.prob("%s: this pull request adds, removes or moves the brief file of row %s, which the board shows %s at the merge-base %s (merge-base %q, head %q). The accepted Verify table and every acceptance transition are bound to the delivered file's path, so the guard cannot judge a moved table; restore the file at its merge-base path, or archive it unchanged (docs/protected-paths.md#explicit-human-approved-acceptance-transitions)", dir, id, status, short7(t.base.id), was, now)
	}
}

func (t *tableEdits) readAll(was, now []string) {
	for i := range was {
		t.git.object(t.base.id + ":" + t.prefix + was[i])
		t.git.object(t.head.id + ":" + t.prefix + now[i])
	}
}

func (t *tableEdits) archivedUnchanged(was, now []string) bool {
	if len(was) == 0 || len(was) != len(now) {
		return false
	}
	for i := range was {
		a, _ := placeOf(was[i])
		b, _ := placeOf(now[i])
		if kind, _, err := t.git.object(t.git.at(t.base, t.prefix+was[i])); err != nil || kind != "blob" {
			return false
		}
		if path.Base(was[i]) != path.Base(now[i]) || b.level <= a.level || a.level == 1 && b.level == 2 ||
			t.git.at(t.base, t.prefix+was[i]) != t.git.at(t.head, t.prefix+now[i]) {
			return false
		}
	}
	return true
}

// tableState is a Verify table with the version of the brief that carries it.
type tableState struct {
	section string
	version int
}

func stateOf(rel string, raw []byte) (s tableState) {
	s.section, _ = sectionsOf(string(raw))
	if bf, err := parseBrief(rel, string(raw), func(string) string { return "" }); err == nil && bf != nil {
		s.version = bf.Version
	}
	return s
}

func (t *tableEdits) stateAt(c *commitNode, rel string) tableState {
	_, raw, _ := t.git.object(t.git.at(c, t.prefix+rel))
	return stateOf(rel, raw)
}

func (t *tableEdits) judgeFile(r *report, p place, rel, status string) {
	var was, now tableState
	if t.git.damaged(func() { was, now = t.stateAt(t.base, rel), t.stateAt(t.head, rel) }) {
		r.prob("verify-edit guard (#7870): %s: %s could not be read — failing closed", rel, rel)
		return
	}
	if was.section == now.section || slices.Contains(accepted(t.history(p, rel)), now) {
		return
	}
	var missing []string
	if was.version == 0 || now.version != was.version+1 {
		missing = append(missing, fmt.Sprintf("a brief-v2 `version:` bump by exactly one (base %d, head %d)", was.version, now.version))
	}
	mark := "<!-- acceptance-transition: " + rel + " -->"
	if !slices.ContainsFunc(strings.Split(t.body, "\n"), func(l string) bool { return strings.TrimSpace(l) == mark }) {
		missing = append(missing, "the pull request body line `"+mark+"`")
	}
	if len(missing) > 0 {
		r.prob("%s: this pull request edits the Verify table of %s/%s, which the board shows %s at the merge-base %s, without an acceptance transition; it needs %s, and the human approval on a decision issue after merge (docs/protected-paths.md#explicit-human-approved-acceptance-transitions). Revert the Verify edit or declare the transition", rel, p.stream, p.num, status, short7(t.base.id), strings.Join(missing, " and "))
	}
}

// accepted are the newest state of a history of one-version steps and the one before it; stepping back drops a state.
func accepted(history []tableState) []tableState {
	var links []tableState
	for _, s := range history {
		n := len(links)
		switch {
		case n == 0:
			links = append(links, s)
		case s == links[n-1]:
		case s.version == links[n-1].version+1:
			links = append(links, s)
		case n > 1 && s == links[n-2]:
			links = links[:n-1]
		}
	}
	return links[max(0, len(links)-2):]
}

// history is the table's states on the base branch since the commit that delivered it; none when that cannot be told.
func (t *tableEdits) history(p place, rel string) (states []tableState) {
	line := slices.Clone(t.firstParents(t.base.id))
	slices.Reverse(line)
	blob := func(i int) string { return t.git.at(t.git.commit(line[i]), t.prefix+rel) }
	from := len(line)
	for from > 0 && deliveredStatus(t.statusAt(t.git.commit(line[from-1]), p)) {
		from--
	}
	if from == len(line) {
		return nil
	}
	delivered := from
	if at, _ := placeOf(rel); at.level > 0 {
		for from < len(line)-1 && blob(from) == "" {
			from++
		}
	}
	_, raw, _ := t.git.object(t.git.at(t.base, t.prefix+rel))
	start, ok := rebaselinedAt(line, delivered, string(raw))
	if !ok {
		return nil
	}
	from = max(from, start)
	if blob(from) == "" {
		return nil
	}
	last := ""
	for i := from; i < len(line); i++ {
		if b := blob(i); b != last {
			if last = b; b != "" {
				_, raw, _ := t.git.object(b)
				states = append(states, stateOf(rel, raw))
			}
		}
	}
	return states
}

// rebaselinedAt is where a brief's Re-Baseline lines put the start of its history, after the delivery; they must agree.
func rebaselinedAt(line []string, delivered int, brief string) (at int, ok bool) {
	live, _ := stripComments(evidenceBody(brief))
	at = delivered
	for i, m := range markers(live, rebaselineMark) {
		r, err := readRebaseline(m)
		if err != nil {
			return 0, false
		}
		was := at
		if at = slices.Index(line, r.commit); at <= delivered || i > 0 && at != was {
			return 0, false
		}
	}
	return at, true
}

func short7(id string) string { return id[:min(7, len(id))] }
