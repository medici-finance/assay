package board

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// mergeWindow is how many first-parent commits the delivery checks look back over.
const mergeWindow = "400"

var (
	mergeSubjectRe  = regexp.MustCompile(`^Merge pull request #(\d+) from [^/\s]+/(\S+)`)
	squashSubjectRe = regexp.MustCompile(`\(#(\d+)\)\s*$`)
	subjectBriefRe  = regexp.MustCompile(`\b([a-z][a-z0-9]*(?:-[a-z0-9]+)*)/(\d{2}[a-z]?)\b`)
	branchBriefRe   = regexp.MustCompile(`(?:^|/)(?:brief|shepherd)/([a-z][a-z0-9-]*?)-(\d{2}[a-z]?)(?:-|$)`)
	trailerRe       = regexp.MustCompile(`^[ \t]*(Brief|Authors):[ \t]*(\S.*?)[ \t]*$`)
	digitsRe        = regexp.MustCompile(`^[0-9]+$`)
)

// landedPR is a merged pull request that names briefs, and how its trailers say it bears on them.
type landedPR struct {
	number             int
	sha, subject       string
	briefs             []string
	delivers, authored []string
}

func (p landedPR) ref() string {
	if p.number <= 0 {
		return "PR"
	}
	return fmt.Sprintf("PR #%d", p.number)
}

type commit struct {
	sha     string
	parents []string
	message string
}

func (c *commit) subject() (subject, body string) {
	lines := strings.Split(strings.TrimLeft(c.message, "\n"), "\n")
	var title []string
	for len(lines) > 0 && strings.TrimSpace(lines[0]) != "" {
		title = append(title, strings.TrimSpace(lines[0]))
		lines = lines[1:]
	}
	return strings.Join(title, " "), strings.TrimLeft(strings.Join(lines, "\n"), "\n")
}

type landedRead struct {
	line    []*commit // HEAD's first-parent line, newest first
	commits map[string]*commit
	prs     []landedPR
	err     error
}

// merges reads the merged pull requests within the window.
func (v *View) merges() *landedRead {
	return once(v, "landed", func() *landedRead {
		r := &landedRead{commits: map[string]*commit{}}
		window, err := v.git.run("rev-list", "--parents", "--first-parent", "-n", mergeWindow, "--end-of-options", "HEAD")
		if err != nil {
			r.err = err
			return r
		}
		order := strings.Split(strings.TrimSpace(window), "\n")
		span := []string{"log", "--format=%H%x00%P%x00%B%x1e", "HEAD"}
		if last := strings.Fields(order[len(order)-1]); len(last) > 1 {
			span = append(span, "^"+last[1])
		}
		out, err := v.git.run(span...)
		if err != nil {
			r.err = fmt.Errorf("commit-message read: %w", err)
			return r
		}
		for rec := range strings.SplitSeq(out, "\x1e") {
			if f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x00", 3); len(f) == 3 {
				r.commits[f[0]] = &commit{f[0], strings.Fields(f[1]), f[2]}
			}
		}
		for _, l := range order {
			sha, _, _ := strings.Cut(l, " ")
			if c := r.commits[sha]; c != nil {
				r.line = append(r.line, c)
			}
		}
		brought := r.brought()
		for _, c := range r.line {
			if pr, ok := c.landedPR(brought[c.sha]); ok {
				r.prs = append(r.prs, pr)
			}
		}
		return r
	})
}

// brought gives each merge on the line the messages of the commits it was the first to bring in.
func (r *landedRead) brought() map[string]string {
	claimed, out := map[string]bool{}, map[string]string{}
	for _, c := range r.line {
		claimed[c.sha] = true
	}
	for _, m := range slices.Backward(r.line) {
		if len(m.parents) < 2 {
			continue
		}
		var text strings.Builder
		for stack := []string{m.parents[1]}; len(stack) > 0; {
			sha := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			c := r.commits[sha]
			if c == nil || claimed[sha] {
				continue
			}
			claimed[sha] = true
			text.WriteString(c.message + "\n")
			for _, p := range slices.Backward(c.parents) {
				stack = append(stack, p)
			}
		}
		out[m.sha] = text.String()
	}
	return out
}

func (c *commit) landedPR(brought string) (pr landedPR, ok bool) {
	subject, body := c.subject()
	branch := ""
	m := mergeSubjectRe.FindStringSubmatch(subject)
	if m != nil {
		branch = m[2]
	} else if m = squashSubjectRe.FindStringSubmatch(subject); m == nil {
		return pr, false
	}
	pr = landedPR{sha: c.sha, subject: subject}
	pr.number, _ = strconv.Atoi(m[1])
	if branch != "" {
		if b := branchBriefRe.FindStringSubmatch("/" + branch); b != nil {
			addOnce(&pr.briefs, b[1]+"/"+b[2])
		}
	}
	for _, text := range []string{subject, branch} {
		for _, b := range subjectBriefRe.FindAllStringSubmatch(text, -1) {
			addOnce(&pr.briefs, b[1]+"/"+b[2])
		}
	}
	pr.readTrailers(body)
	if branch != "" && len(pr.delivers)+len(pr.authored) == 0 {
		pr.readTrailers(brought)
	}
	for _, d := range pr.delivers {
		addOnce(&pr.briefs, d)
	}
	slices.Sort(pr.briefs)
	return pr, len(pr.briefs) > 0
}

func (p *landedPR) readTrailers(body string) {
	for _, line := range outsideFences(body) {
		m := trailerRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		key := strings.TrimRight(m[2], ".,;:")
		if stream, num, ok := briefKey(key); ok {
			key = stream + "/" + num
		}
		if key = lower(strings.TrimSpace(key)); m[1] == "Brief" {
			p.delivers = append(p.delivers, key)
		} else {
			p.authored = append(p.authored, key)
		}
	}
}

// outsideFences are the lines of a message that are not in a code fence.
func outsideFences(body string) (out []string) {
	fence := ""
	for raw := range strings.SplitSeq(body, "\n") {
		t := strings.TrimSpace(raw)
		run := ""
		if t != "" && (t[0] == '`' || t[0] == '~') {
			run = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
		}
		rest := t[len(run):]
		switch {
		case fence != "":
			if run != "" && run[0] == fence[0] && len(run) >= len(fence) && strings.TrimSpace(rest) == "" {
				fence = ""
			}
		case len(run) >= 3 && (run[0] == '~' || !strings.Contains(rest, "`")):
			fence = run
		default:
			out = append(out, strings.TrimRight(raw, "\r"))
		}
	}
	return out
}

// briefKey splits "stream/NN" or "repo:stream:NN"; the number must be digits only.
func briefKey(id string) (stream, num string, ok bool) {
	parts := strings.SplitN(id, "/", 2)
	if strings.Contains(id, ":") {
		parts = strings.Split(id, ":")
	}
	if len(parts) < 2 {
		return "", "", false
	}
	stream, num = parts[len(parts)-2], parts[len(parts)-1]
	return stream, num, stream != "" && digitsRe.MatchString(num)
}

// siblingRoots stops a run told to read the merge history of other checkouts.
func siblingRoots() {
	if strings.TrimSpace(os.Getenv("DESK_ROOTS")) != "" {
		gap("deliveries merged in sibling checkouts (DESK_ROOTS)")
	}
}

// landedRows names the open rows that a merged pull request already names.
func landedRows(v *View) (r report) {
	siblingRoots()
	if v.hasNoGitDir() {
		return r
	}
	l := v.merges()
	if l.err != nil {
		r.note("could-not-check: merged-PR/status reconciliation (#270) could not read the merge history — %v. No conclusion about status drift is drawn from this run.", l.err)
		return r
	}
	status := map[string]string{}
	for _, s := range v.checked {
		for _, b := range s.Briefs {
			status[s.Name+"/"+b.Num] = b.Status
		}
	}
	seen := map[string]string{}
	for _, pr := range l.prs {
		for _, id := range pr.briefs {
			delivered := slices.Contains(pr.delivers, id)
			if seen[id] != "" || !in(status[id], "todo", "in-progress") || !delivered && slices.Contains(pr.authored, id) {
				continue
			}
			where, doubt := "a merged PR", ""
			if pr.number > 0 {
				where = "merged " + pr.ref()
			}
			if !delivered {
				doubt = " Delivery is UNCONFIRMED (no `Brief:` trailer names it, so this may be an authoring or partial PR): the row is a lead, not held from dispatch on this evidence alone."
			}
			seen[id] = fmt.Sprintf("%s names %s but its README row is still %q — Next-up will keep offering work that has already landed (#270). Reconcile the row, or say in the PR why the merge did not advance it.%s Merge subject: %s", where, id, status[id], doubt, pr.subject)
			r.N = append(r.N, seen[id])
		}
	}
	return r
}

var (
	outOfRepoRe  = regexp.MustCompile(`(?i)deliverable lands in`)
	dehousedRe   = regexp.MustCompile(`(?i)\bde-?housed\b`)
	rehomedRe    = regexp.MustCompile(`(?i)\bre-?homed\b|do not re-implement|\[homed→|deliverable-repo:`)
	sourceAwayRe = regexp.MustCompile(`(?i)statusgen SOURCE change must be made in|must be made in [^\n]*medici-finance/assay`)
	deferredRe   = regexp.MustCompile(`(?i)status:[^\n]*deferred|do not dispatch ahead of|do not dispatch until`)
)

const (
	alreadyMerged = "already-merged-unflipped"
	rehomed       = "re-homed"
	deferred      = "deferred-by-gate"
)

// phantom is a todo row that cannot be worked from here.
type phantom struct {
	stream             *Stream
	row                *Brief
	id                 string
	class, reason, fix string
	hold               string // why Next-up holds it back; "" when it does not
	pr                 *landedPR
	flip               *flipVerdict
}

func phantomClass(merged, hasFile bool, body, cell string) (class, reason, fix string) {
	lowered := strings.ToLower(body)
	switch {
	case merged:
		return alreadyMerged, "a merged PR/commit already names this brief but the row is still todo — Next-up keeps offering work that has already landed", "reconcile the row (verified->done + regen), or say in the PR why the merge did not advance it"
	case mayHold(lowered, "must be made in") && sourceAwayRe.MatchString(body):
		return "statusgen-source-elsewhere", "the brief's task is a source change whose source now lives in another repo — un-implementable from a dispatch here", "make the change in the repo that now owns the source; here the tool is a pinned binary"
	case outOfRepoRe.MatchString(body):
		return "out-of-repo-deliverable", "the brief's deliverable lands in a sibling repo — the artifact is not produced here", "route the work to the owning repo and leave a pointer/archived row here so the board stops reading it as fresh todo"
	case mayHold(lowered, "housed") && dehousedRe.MatchString(body) || dehousedRe.MatchString(cell):
		return "dehoused", "the work was de-housed to another repo by ruling — owned there, not here", "leave a pointer/archived row here; the work is owned by the repo it was de-housed to"
	case !hasFile && rehomedRe.MatchString(cell):
		return rehomed, "this row's own board cell carries a re-home marker ([homed→…] / deliverable-repo: / do-not-re-implement) and its brief file is gone — the record merged elsewhere, only the pointer row remains", "the record already merged elsewhere; retire the row (do not re-implement)"
	case mayHold(lowered, "deferred", "do not dispatch") && deferredRe.MatchString(body):
		return deferred, "the brief declares itself deferred behind an unmet sequencing gate — un-dispatchable until the gate brief lands", "hold until the gating brief lands; the row returns to the board by itself, nothing needs re-authoring"
	}
	return "", "", ""
}

// phantoms finds the todo rows of some streams that cannot be worked, and asks of each delivered one whether
// reconciling its row would add a lint problem.
func (v *View) phantoms(streams []*Stream) (finds []*phantom, r report) {
	merged := map[string]bool{}
	delivered := map[string]*landedPR{}
	if v.hasNoGitDir() {
		r.note("could-not-check: board-honesty could not read the merge history (%v), so the already-merged-unflipped class was NOT checked — no conclusion is drawn about it. The other five phantom classes, which need no git, still ran.", "no .git directory — merge history unavailable")
	} else if l := v.merges(); l.err != nil {
		r.note("could-not-check: board-honesty could not read the merge history (%v), so the already-merged-unflipped class was NOT checked — no conclusion is drawn about it. The other five phantom classes, which need no git, still ran.", l.err)
	} else {
		for i, pr := range l.prs {
			for _, id := range pr.briefs {
				if slices.Contains(pr.delivers, id) {
					if delivered[id] == nil {
						delivered[id] = &l.prs[i]
					}
				} else if slices.Contains(pr.authored, id) {
					continue
				}
				merged[id] = true
			}
		}
	}
	for _, s := range streams {
		files := map[string]string{}
		for _, p := range v.briefPaths(s) {
			if num, ok := briefNum(p); ok {
				files[num] = p
			}
		}
		for i := range s.Briefs {
			row := &s.Briefs[i]
			if row.Status != "todo" {
				continue
			}
			f := &phantom{stream: s, row: row, id: s.Name + "/" + row.Num}
			path, body := files[row.Num], ""
			if path != "" {
				raw, err := v.read(path)
				if body = string(raw); err != nil {
					r.note("could-not-check: board-honesty could not read %s (%v), so the body-keyed phantom classes were not checked for %s.", path, err, f.id)
				}
			}
			f.class, f.reason, f.fix = phantomClass(merged[f.id], path != "", body, row.RawCell)
			if f.class == "" || row.HomedIn != "" && !in(f.class, alreadyMerged, deferred) {
				continue
			}
			partial := slices.ContainsFunc(row.Delivery, func(d DeliveryClaim) bool { return d.Covers == "partial" })
			if f.class == rehomed {
				f.hold = rehomed + " (pointer row, brief file gone)"
			} else if pr := delivered[f.id]; f.class == alreadyMerged && pr != nil && !partial {
				f.pr = pr
			}
			finds = append(finds, f)
		}
	}
	ask := map[string]int{}
	for _, f := range finds {
		if f.pr != nil {
			ask[filepath.Base(f.stream.Dir)+"/"+f.row.Num] = f.pr.number
		}
	}
	for _, c := range v.reconcileHeld() {
		if _, asked := ask[c.key]; !asked && openRow(streams, c.key) != nil {
			ask[c.key] = c.number
		}
	}
	v.flip(ask)
	for _, f := range finds {
		if f.pr == nil {
			continue
		}
		f.flip = v.flips()[filepath.Base(f.stream.Dir)+"/"+f.row.Num]
		evidence := "merged PR, Brief: trailer"
		if f.pr.number > 0 {
			evidence = fmt.Sprintf("merged %s, Brief: trailer", f.pr.ref())
		}
		if f.flip.state() != flipClean {
			evidence += "; " + f.flip.label()
		}
		f.hold = fmt.Sprintf("%s (%s)", f.class, evidence)
	}
	return finds, r
}

func openRow(streams []*Stream, key string) *Brief {
	name, num, _ := strings.Cut(key, "/")
	for _, s := range streams {
		if filepath.Base(s.Dir) != name {
			continue
		}
		for i := range s.Briefs {
			if b := &s.Briefs[i]; b.Num == num && in(b.Status, "todo", "in-progress") {
				return b
			}
		}
	}
	return nil
}

func falseTodos(v *View) report {
	finds, r := v.phantoms(v.checked)
	for _, f := range finds {
		reason, fix := f.reason, f.fix
		if f.flip.state() != flipClean {
			reason, fix = strings.TrimRight(reason+"; "+f.flip.label(), "."), f.flip.remedy()
		}
		r.note("NON-DISPATCHABLE (%s): %s — %s. This todo row passes the freshness gate but is not dispatchable from here; it inflates the Next-up count. Fix: %s. (board-honesty)", f.class, f.id, reason, fix)
	}
	return r
}

func readSiblings() {
	if os.Getenv("ASSAY_SIBLING_MERGE") == "1" {
		gap("the merge history of sibling repositories (ASSAY_SIBLING_MERGE)")
	}
}

// siblingRows counts the open rows that rest on another repository's history, which is only read on request.
func siblingRows(v *View) (r report) {
	readSiblings()
	reg, _ := v.aliases()
	own, _ := v.rootRepo()
	if reg != nil {
		if self, ok := reg.Repos[reg.Self]; ok && reg.Self != "" && !self.Unpublished && siblingRepoRe.MatchString(self.Repo) && !dotName(self.Repo) {
			own = self.Repo
		}
	}
	rows := 0
	for _, s := range v.streams {
		counted := map[string]bool{}
		for _, b := range s.Briefs {
			if in(b.Status, "todo", "in-progress") && !counted[b.Num] && v.namesSibling(s, &b, reg, own) {
				counted[b.Num] = true
				rows++
			}
		}
	}
	if rows > 0 {
		r.note("not-checked: sibling-merge-unreconciled is opt-in (--sibling-merge or %s=1) — %d todo/in-progress row(s) name a sibling repo and were not checked against its history; no conclusion is drawn.", "ASSAY_SIBLING_MERGE", rows)
	}
	return r
}

var siblingRepoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}/[A-Za-z0-9_.-]{1,100}$`)

func dotName(repo string) bool {
	return in(filepath.Base(repo), ".", "..", "/") || strings.HasSuffix(repo, "/..")
}

func (v *View) namesSibling(s *Stream, b *Brief, reg *aliasRegistry, own string) bool {
	if b.DeliverableRepo != "" {
		if reg == nil {
			return true
		}
		if e, ok := reg.Repos[b.DeliverableRepo]; !ok || own == "" || e.Repo != own {
			return true
		}
	}
	if reg == nil {
		return false
	}
	body := ""
	for _, p := range v.briefPaths(s) {
		if num, ok := briefNum(p); ok && num == b.Num {
			raw, _ := v.read(p)
			body = string(raw)
		}
	}
	for _, e := range reg.Repos {
		if e.Unpublished || !siblingRepoRe.MatchString(e.Repo) || dotName(e.Repo) || own != "" && e.Repo == own {
			continue
		}
		if b.HomedIn == e.Repo || strings.Contains(body, "../"+filepath.Base(e.Repo)+"/") {
			return true
		}
	}
	return false
}
