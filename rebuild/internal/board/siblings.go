package board

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Other repositories' checkouts. Only those the operator names in DESK_ROOTS or with --sibling-root are ever read.

const mergeSibling = "sibling-merge-unreconciled"

var (
	siblingRepoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}/[A-Za-z0-9_.-]{1,100}$`)
	originRefRe   = regexp.MustCompile(`^refs/remotes/origin/[A-Za-z0-9._/-]+$`)
)

func siblingRepo(repo string) bool {
	return siblingRepoRe.MatchString(repo) && !in(filepath.Base(repo), ".", "..")
}

// siblings maps a repository to its checkout.
func (v *View) siblings() map[string]string {
	out := map[string]string{}
	for _, spec := range append(strings.Split(os.Getenv("DESK_ROOTS"), ","), v.Siblings...) {
		repo, path, _ := strings.Cut(spec, "=")
		if repo, path = strings.TrimSpace(repo), strings.TrimSpace(path); repo != "" && path != "" {
			out[repo] = path
		}
	}
	return out
}

// here is whether a checkout is the one this run is about.
func (v *View) here(path string) bool {
	full := func(p string) (string, error) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		return filepath.EvalSymlinks(p)
	}
	ours, err := full(v.root)
	theirs, err2 := full(path)
	if err != nil || err2 != nil {
		a, _ := filepath.Abs(v.root)
		b, _ := filepath.Abs(path)
		return a == b
	}
	return ours == theirs
}

// at opens another checkout, or says why its history cannot be read.
func (v *View) at(path string) (*View, string) {
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		return nil, "sibling checkout not found at " + path
	}
	other := NewView(path, v.cfg, Options{})
	if other.hasNoGit() {
		return nil, path + " is not a git directory (no .git)"
	}
	shallow, err := other.git.run("rev-parse", "--is-shallow-repository")
	if err != nil {
		return nil, fmt.Sprintf("git rev-parse --is-shallow-repository failed at %s: %v", path, err)
	}
	if strings.TrimSpace(shallow) == "true" {
		return nil, path + " is a shallow clone — first-parent history is truncated"
	}
	return other, ""
}

func (v *View) hasNoGit() bool {
	_, err := os.Stat(filepath.Join(v.root, ".git"))
	return err != nil
}

// tip is the commit of the branch a checkout integrates on.
func (v *View) tip() (string, error) {
	ref := remoteMain
	if t := v.git.line("symbolic-ref", "-q", "refs/remotes/origin/HEAD"); originRefRe.MatchString(t) && !strings.Contains(t, "..") {
		ref = t
	}
	sha := v.git.line("rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if !objectIDRe.MatchString(sha) {
		return "", fmt.Errorf("%s does not resolve (fetch origin, or `git remote set-head origin -a`)", ref)
	}
	return sha, nil
}

// oneLine writes what would break a line of output as an escape.
func oneLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type deliveries struct {
	prs     []landedPR
	notices []string
	err     error
}

// deliveries are the merged pull requests here, and those in named checkouts whose trailer names a brief of this board.
func (v *View) deliveries() *deliveries {
	return once(v, "deliveries", func() *deliveries {
		l := v.merges()
		d := &deliveries{prs: l.prs, err: l.err}
		if l.err == nil {
			own, _ := v.rootRepo()
			x := v.landedElsewhere(own)
			d.prs, d.notices = append(slices.Clone(l.prs), x.prs...), x.notices
		}
		return d
	})
}

// landedElsewhere reads the named checkouts of the repositories other than own.
func (v *View) landedElsewhere(own string) *crossReader {
	x := &crossReader{v: v, roots: v.siblings(), published: map[string]bool{}, carried: map[string][]string{}}
	x.read(own)
	return x
}

type crossReader struct {
	v         *View
	roots     map[string]string
	others    []string // the configured repositories other than this one
	published map[string]bool
	carried   map[string][]string // the others that hold a stream, as they are to be named
	prs       []landedPR
	notices   []string
}

func (x *crossReader) say(format string, a ...any) {
	x.notices = append(x.notices, fmt.Sprintf(format, a...))
}

func (x *crossReader) read(own string) {
	reg, err := x.v.aliases()
	unread := ""
	switch {
	case err != nil:
		unread = "the registry could not be read"
	case reg == nil:
		unread = "this tree has no registry"
	default:
		for _, e := range reg.Repos {
			if !e.Unpublished {
				x.published[strings.ToLower(e.Repo)] = e.Repo != ""
			}
		}
	}
	var named []string
	for _, repo := range slices.Sorted(maps.Keys(x.roots)) {
		if !siblingRepo(repo) || own != "" && strings.EqualFold(repo, own) || x.v.here(x.roots[repo]) {
			continue
		}
		x.others = append(x.others, repo)
		if x.published[strings.ToLower(repo)] {
			named = append(named, repo)
		}
	}
	if n := len(x.others) - len(named); n > 0 {
		why := "are not published in this tree's docs/streams/graph-repos.yaml"
		if unread != "" {
			why = "cannot be matched against docs/streams/graph-repos.yaml (" + unread + ")"
		}
		x.say("could-not-check: cross-root delivery witness: %d configured root(s) %s, so none is read, named or located here — a `Brief:` trailer merged there is not seen this run, so no row is held or written on its account.", n, why)
	}
	for _, repo := range named {
		x.repo(repo)
	}
}

func (x *crossReader) repo(repo string) {
	other, why := x.v.at(x.roots[repo])
	var prs []landedPR
	if why == "" {
		if tip, err := other.tip(); err != nil {
			why = fmt.Sprintf("integration branch not resolvable: %v", err)
		} else if l := other.mergesAt(tip); l.err != nil {
			why = fmt.Sprintf("merge-history read failed: %v", l.err)
		} else {
			prs = l.prs
		}
	}
	if why != "" {
		x.say("could-not-check: cross-root delivery witness: %s: %s — a `Brief:` trailer merged there is not seen this run, so no row is held or written on its account.", repo, oneLine(strings.ReplaceAll(why, x.roots[repo], "<root>")))
		return
	}
	doubtful := map[string]int{}
	for _, pr := range prs {
		ids := slices.Compact(slices.Sorted(slices.Values(pr.delivers)))
		if len(ids) == 0 {
			continue
		}
		stream, _, ok := strings.Cut(ids[0], "/")
		switch {
		case len(ids) > 1:
			if slices.ContainsFunc(ids, func(id string) bool { s, _, ok := strings.Cut(id, "/"); return ok && x.owns(s) }) {
				x.say("could-not-check: cross-root delivery witness: %s %s carries %d `Brief:` trailers (%s); a multi-linked merge is not a derivable delivery edge, so no row is held or written on its account.", repo, pr.ref(), len(ids), oneLine(strings.Join(ids, ", ")))
			}
		case !ok:
		case len(x.carriers(stream)) > 0:
			if x.owns(stream) {
				doubtful[stream]++
			}
		default:
			pr.briefs, pr.delivers, pr.authored, pr.repo = ids, ids, nil, repo
			x.prs = append(x.prs, pr)
		}
	}
	for _, stream := range slices.Sorted(maps.Keys(doubtful)) {
		x.say("could-not-check: cross-root delivery witness: %s: %d merged PR(s) carry a `Brief:` trailer for stream %s, which %s also carries or could not be read to rule out — a trailer cannot say which board it means, so none is held or written on its account.", repo, doubtful[stream], oneLine(stream),
			strings.Join(x.carriers(stream), ", "))
	}
}

func (x *crossReader) owns(stream string) bool {
	has, _ := hasStream(x.v.root, stream)
	return has
}

// hasStream is whether a checkout holds a stream's directory; unread when that cannot be told.
func hasStream(root, stream string) (has, unread bool) {
	if stream == "" || strings.ContainsAny(stream, `/\`) || in(stream, ".", "..") {
		return false, false
	}
	fi, err := os.Stat(filepath.Join(root, "docs", "streams", stream))
	if errors.Is(err, fs.ErrNotExist) {
		at, err := os.Stat(root)
		return false, err != nil || !at.IsDir()
	}
	return err == nil && fi.IsDir(), err != nil
}

// carriers names the other checkouts that hold a stream or could not be read; an unpublished one is only counted.
func (x *crossReader) carriers(stream string) []string {
	names, ok := x.carried[stream]
	if ok {
		return names
	}
	unnamed := 0
	for _, repo := range x.others {
		has, unread := hasStream(x.roots[repo], stream)
		switch {
		case !has && !unread:
		case !x.published[strings.ToLower(repo)]:
			unnamed++
		case unread:
			names = append(names, repo+" (unreadable)")
		default:
			names = append(names, repo)
		}
	}
	if unnamed > 0 {
		names = append(names, fmt.Sprintf("%d other configured root(s)", unnamed))
	}
	x.carried[stream] = names
	return names
}

// siblingRow is an open row whose work may land in another repository.
type siblingRow struct {
	id  string
	row *Brief
}

type siblingRows struct {
	by      map[string][]siblingRow // by alias
	doubts  map[string]bool
	ids     map[string]bool
	invalid []string
	reg     *aliasRegistry
}

func (v *View) siblingRows() *siblingRows {
	reg, _ := v.aliases()
	r := &siblingRows{by: map[string][]siblingRow{}, doubts: map[string]bool{}, ids: map[string]bool{}, reg: reg}
	own, _ := v.rootRepo()
	var aliases []string
	if reg != nil {
		if self, ok := reg.Repos[reg.Self]; ok && reg.Self != "" && !self.Unpublished && siblingRepo(self.Repo) {
			own = self.Repo
		}
		aliases = slices.Sorted(maps.Keys(reg.Repos))
	}
	for i, a := range aliases {
		if e := reg.Repos[a]; !e.Unpublished && e.Repo != "" && !siblingRepo(e.Repo) {
			r.invalid = append(r.invalid, fmt.Sprintf("sibling-merge-unreconciled skipped docs/streams/graph-repos.yaml registry entry #%d (sorted alias order): its repo: value is not a valid <owner>/<name> (letters, digits, '-', '_', '.'; no '.' or '..' segment, no control characters) — no sibling read is made for it.", i+1))
		}
	}
	for _, s := range v.streams {
		bodies := map[string]string{}
		for _, p := range v.briefPaths(s) {
			if num, ok := briefNum(p); ok {
				raw, _ := v.read(p)
				bodies[num] = string(raw)
			}
		}
		for i := range s.Briefs {
			b := &s.Briefs[i]
			if !in(b.Status, "todo", "in-progress") {
				continue
			}
			row := siblingRow{s.Name + "/" + b.Num, b}
			var found []string
			for _, a := range aliases {
				e := reg.Repos[a]
				if !e.Unpublished && siblingRepo(e.Repo) && (own == "" || e.Repo != own) &&
					(b.HomedIn == e.Repo || strings.Contains(bodies[b.Num], "../"+filepath.Base(e.Repo)+"/")) {
					found = append(found, a)
				}
			}
			if to := b.DeliverableRepo; to != "" {
				if doubt := reg.undeliverable(to); doubt != "" {
					r.doubts["deliverable_repo: "+to+" "+doubt] = true
					r.ids[row.id] = true
				} else if own == "" || reg.Repos[to].Repo != own {
					addOnce(&found, to)
				}
			}
			for _, a := range found {
				r.by[a] = append(r.by[a], row)
				r.ids[row.id] = true
			}
		}
	}
	return r
}

func (reg *aliasRegistry) undeliverable(alias string) string {
	if reg == nil {
		return "cannot be resolved — no docs/streams/graph-repos.yaml registry"
	}
	e, ok := reg.Repos[alias]
	switch {
	case !ok:
		return "is not in docs/streams/graph-repos.yaml"
	case e.Unpublished || e.Repo == "":
		return "is unpublished — its target repo is not resolvable from this tree"
	case !siblingRepo(e.Repo):
		return "names a registry entry whose repo: value is not a valid <owner>/<name> — it is never read"
	}
	return ""
}

// mergedInSiblings holds back the open rows a change in another repository already names. It reads that history only
// on request, and otherwise counts the rows it did not check.
func mergedInSiblings(v *View) (r report) {
	rows := v.siblingRows()
	if !v.SiblingMerge && os.Getenv("ASSAY_SIBLING_MERGE") != "1" {
		if n := len(rows.ids); n > 0 {
			r.note("not-checked: sibling-merge-unreconciled is opt-in (--sibling-merge or %s=1) — %d todo/in-progress row(s) name a sibling repo and were not checked against its history; no conclusion is drawn.", "ASSAY_SIBLING_MERGE", n)
		}
		return r
	}
	r.N = rows.invalid
	for doubt := range rows.doubts {
		r.note("could-not-check: sibling-merge-unreconciled — %s. No conclusion is drawn about whether work for this repo's briefs has already merged there.", doubt)
	}
	roots := v.siblings()
	for _, alias := range slices.Sorted(maps.Keys(rows.by)) {
		repo := rows.reg.Repos[alias].Repo
		path := roots[repo]
		if path == "" {
			r.note("could-not-check: sibling-merge-unreconciled did not read %s's history — it is not in the operator's sibling-root map (%s or --sibling-root); the tree's registry alone never authorizes a read. No conclusion is drawn about whether work for this repo's briefs has already merged there.", repo, "DESK_ROOTS")
			continue
		}
		if v.here(path) {
			continue
		}
		other, why := v.at(path)
		var commits []siblingCommit
		if why == "" {
			var err error
			if commits, err = other.siblingCommits(); err != nil {
				why = err.Error()
			}
		}
		if why != "" {
			r.note("could-not-check: sibling-merge-unreconciled could not read %s's history at %s (%s) — no conclusion is drawn about whether work for this repo's briefs has already merged there.", repo, path, why)
			continue
		}
		for _, row := range rows.by[alias] {
			row.landed(&r, alias, repo, commits)
		}
	}
	for i := range r.N {
		r.N[i] = oneLine(r.N[i])
	}
	return r.sorted()
}

type siblingCommit struct {
	sha, body string
	number    int
}

func (c siblingCommit) subject() string {
	s, _, _ := strings.Cut(c.body, "\n")
	return s
}

func (v *View) siblingCommits() (out []siblingCommit, err error) {
	log, err := v.git.run("log", "--first-parent", "-n", mergeWindow, "--format=%x1e%H%x00%B")
	for rec := range strings.SplitSeq(log, "\x1e") {
		sha, body, ok := strings.Cut(rec, "\x00")
		if !ok {
			continue
		}
		c := siblingCommit{sha: sha, body: strings.TrimRight(body, "\n")}
		m := mergeSubjectRe.FindStringSubmatch(c.subject())
		if m == nil {
			m = squashSubjectRe.FindStringSubmatch(c.subject())
		}
		if m != nil {
			c.number, _ = strconv.Atoi(m[1])
		}
		out = append(out, c)
	}
	return out, err
}

// landed looks for the row's name, or an issue it is tracked in, in the commits of a repository.
func (row siblingRow) landed(r *report, alias, repo string, commits []siblingCommit) {
	id := regexp.QuoteMeta(row.id)
	name := regexp.MustCompile(`\b(?:` + id + `|` + regexp.QuoteMeta(strings.Replace(row.id, "/", "-", 1)) + `)\b`)
	var issues []*regexp.Regexp
	for _, ref := range row.row.TrackedIn {
		a, num, ok := strings.Cut(ref, "#")
		if n, err := strconv.Atoi(num); ok && a == alias && err == nil {
			issues = append(issues, regexp.MustCompile(`(?i)(?:\bissue:\s*#|\b(?:close[sd]?|fixe[sd]?|resolve[sd]?)(?::\s*|\s+)#)`+strconv.Itoa(n)+`\b`))
		}
	}
	var claimed *siblingCommit
	for _, c := range commits {
		via := "id"
		if !name.MatchString(c.body) {
			if via = "tracked-in"; !slices.ContainsFunc(issues, func(re *regexp.Regexp) bool { return re.MatchString(c.body) }) {
				continue
			}
		}
		covers := row.covers(alias + "#" + strconv.Itoa(c.number))
		if c.number == 0 || covers == "" {
			r.note("NON-DISPATCHABLE (%s): %s — a change in %s (%s, %q) names this brief (matched via %s) — check what it covers, Task by Task; this NEVER derives a lifecycle cell. Fix: %s. (board-honesty)", mergeSibling, row.id, repo, shortSHA(c.sha), c.subject(), via,
				"read the merged sibling change Task by Task and reconcile the row, or record a `delivery:` claim naming what it covers")
			row.hold(repo)
			return
		}
		if covers == "full" && claimed == nil {
			claimed = &c
		}
	}
	if claimed != nil {
		r.note("NON-DISPATCHABLE (%s): %s — claimed delivered in %s (%s, PR #%d) via a `delivery: covers: full` claim, but the row's cell has not landed here yet — check the claim and reconcile the row. (board-honesty)", mergeSibling, row.id, repo, shortSHA(claimed.sha), claimed.number)
		row.hold(repo)
	}
}

func (row siblingRow) covers(change string) (covers string) {
	for _, d := range row.row.Delivery {
		if d.In == change && (d.Covers == "full" || d.Covers == "partial" && covers == "") {
			covers = d.Covers
		}
	}
	return covers
}

func (row siblingRow) hold(repo string) {
	if row.row.Status == "todo" {
		row.row.MergedInSibling = repo
	}
}
