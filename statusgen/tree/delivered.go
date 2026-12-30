package tree

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
)

// IsWork reports a path that a change must touch to hold work: the records, the board and the
// brief's own text only tell about it.
func IsWork(p string) bool {
	if p == "STATUS.md" || strings.HasPrefix(p, "changelog/") {
		return false
	}
	rest, ok := strings.CutPrefix(p, streamsDir+"/")
	if !ok {
		if rest, ok = strings.CutPrefix(p, archiveDir+"/"); !ok {
			return true
		}
	}
	dirs, name := path.Split(rest)
	return dirs != "" && name != "README.md" && !strings.HasPrefix(name, "brief-") && !strings.HasPrefix(name, ".") && !slices.ContainsFunc(strings.Split(dirs, "/"), func(d string) bool {
		return d == "records" || d == "done" || slices.Contains(registerDirs, d)
	})
}

// isDoc: a page for readers, wherever it lies.
func isDoc(p string) bool {
	return p == "STATUS.md" || strings.HasPrefix(p, "docs/") || strings.HasPrefix(p, "changelog/") || strings.HasSuffix(strings.ToLower(p), ".md")
}

// Finishable reports whether a change of these files can be what a brief asks for. Pages alone are the
// whole work only of a brief that names no other file, or where they lie in a directory that it names.
func (b *Brief) Finishable(changed []string) bool {
	if len(changed) == 0 || slices.ContainsFunc(changed, func(f string) bool { return !isDoc(f) }) {
		return true
	}
	code := false
	for _, own := range b.Files {
		if rest, ok := strings.CutPrefix(own, "../"); ok {
			_, own, _ = strings.Cut(rest, "/")
		}
		if own = strings.TrimPrefix(own, "./"); own == "" || isDoc(own) {
			continue
		}
		dir := strings.TrimSuffix(strings.TrimSuffix(own, "**"), "/") + "/"
		if slices.ContainsFunc(changed, func(f string) bool { return IsWork(f) && strings.HasPrefix(f, dir) }) {
			return true
		}
		code = true
	}
	return !code
}

// ofBoard: every brief that moves writes here.
func ofBoard(f string) bool {
	if !strings.HasPrefix(f, streamsDir+"/") && !strings.HasPrefix(f, archiveDir+"/") {
		return f == "STATUS.md"
	}
	return !IsWork(f) && !slices.Contains(pageDirs, path.Base(path.Dir(f)))
}

// Declares reports whether a change of these files in a repository touches one that the brief names
// under files. The pages of the board change with every brief, so they say nothing.
func (b *Brief) Declares(repo string, changed []string) bool {
	_, name, _ := strings.Cut(repo, "/")
	for _, own := range b.Files {
		if rest, ok := strings.CutPrefix(own, "../"); ok {
			at, file, _ := strings.Cut(rest, "/")
			if own = file; !strings.EqualFold(at, name) {
				continue
			}
		}
		own = strings.TrimPrefix(own, "./")
		if clean := path.Clean(own); clean == "." || strings.HasPrefix(clean, "/") {
			continue
		}
		for _, f := range changed {
			if ofBoard(f) {
				continue
			}
			for _, glob := range []string{own, strings.TrimSuffix(own, "/") + "/"} { // a folder may stand without the slash
				if is, err := Match(glob, f); err == nil && is {
					return true
				}
			}
		}
	}
	return false
}

// landing is a change on the first-parent line with all it brought in.
type landing struct {
	*Commit
	n       int // its place on that line
	commits []*Commit
	work    []string
}

// files are those that each commit of it changed, and those that the merge did.
func (m *landing) files() (out [][]string) {
	for _, c := range m.commits {
		out = append(out, c.Files)
	}
	return append(out, m.Net)
}

// delivered tells whether a change that a report ties to a brief did deliver it: it holds work,
// and the brief's row became implemented with it or after it. moved are the changes that moved
// the row so. The report alone proves neither.
func (m *landing) delivered(moved []*landing) bool {
	return len(m.work) > 0 && slices.ContainsFunc(moved, func(by *landing) bool { return by.n >= m.n })
}

// others: the change says itself whose work it is, and this brief is not among them.
func (m *landing) others(id fact.ID) bool {
	var ids []fact.ID
	for _, c := range m.commits {
		ids = append(ids, c.Briefs...)
	}
	if n := branchRe.FindStringSubmatch(m.Subject); n != nil {
		ids = append(ids, fact.ID(n[1]+"/"+n[2]))
	}
	return len(ids) > 0 && !slices.Contains(ids, id)
}

// landings are oldest first, so a commit belongs to the first change that has it.
func (g *Git) landings() []landing {
	chain, seen := g.Chain(), map[*Commit]bool{}
	out := make([]landing, 0, len(chain))
	for _, m := range slices.Backward(chain) {
		l := landing{Commit: m, n: len(out)}
		for todo := []*Commit{m}; len(todo) > 0; {
			c := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if c == nil || seen[c] {
				continue
			}
			seen[c] = true
			l.commits = append(l.commits, c)
			for _, f := range c.Files {
				if IsWork(f) {
					l.work = append(l.work, f)
				}
			}
			for _, p := range c.Parents {
				todo = append(todo, g.ByHash[p])
			}
		}
		for _, f := range m.Net {
			if IsWork(f) && !slices.Contains(l.work, f) {
				l.work = append(l.work, f)
			}
		}
		out = append(out, l)
	}
	return out
}

// touches reports work on one of a brief's files. Briefs written before a directory moved to its
// own repository name it there, as ../repo/path.
func (l *landing) touches(files []string) bool {
	return slices.ContainsFunc(files, func(own string) bool {
		if rest, ok := strings.CutPrefix(own, "../"); ok {
			_, own, _ = strings.Cut(rest, "/")
		}
		return own != "" && slices.ContainsFunc(l.work, func(f string) bool { return f == own || strings.HasSuffix(own, "/") && strings.HasPrefix(f, own) })
	})
}

// about is what a message says of one of the briefs that its change moved: all of it but the lines
// that name others of them and not this one.
func about(message string, id fact.ID, moved []fact.ID) string {
	return strings.Join(slices.DeleteFunc(strings.Split(message, "\n"), func(l string) bool {
		return !names(l, id) && slices.ContainsFunc(moved, func(o fact.ID) bool { return names(l, o) })
	}), "\n")
}

// names reports a subject that holds the brief's id, or a branch called after it.
func names(subject string, id fact.ID) bool {
	for _, n := range []string{string(id), strings.Replace(string(id), "/", "-", 1)} {
		if _, rest, ok := strings.Cut(subject, n); ok && (rest == "" || rest[0] < '0' || rest[0] > '9') {
			return true
		}
	}
	return false
}

// move is one change of a brief's row on the board to implemented or later.
type move struct{ hash, message string }

// moves reads the board's tables along the first-parent line. A row that arrives already
// finished came from somewhere else and is no move. back names the change that last took a finished
// row to todo or in-progress, unless it was finished again since.
func moves(ctx context.Context, root, rev string) (found map[fact.ID][]move, back map[fact.ID]string, err error) {
	out, err := git(ctx, root, "log", "--first-parent", "-m", "-p", "-U0", "--no-renames", "--no-color", "--no-ext-diff", "--no-textconv", "--relative", "--format=%x01%H%n%B%x02", rev, "--",
		":(glob)"+streamsDir+"/*/README.md", ":(glob)"+archiveDir+"/*/README.md")
	if err != nil {
		return nil, nil, err
	}
	found, back = map[fact.ID][]move{}, map[fact.ID]string{}
	finished := map[fact.ID]bool{}
	for _, rec := range slices.Backward(strings.Split(string(out), "\x01")[1:]) {
		head, diff, _ := strings.Cut(rec, "\x02")
		hash, message, _ := strings.Cut(head, "\n")
		was, now := map[fact.ID]fact.Status{}, map[fact.ID]fact.Status{}
		stream := ""
		for l := range strings.SplitSeq(diff, "\n") {
			switch {
			case strings.HasPrefix(l, "--- a/"), strings.HasPrefix(l, "+++ b/"):
				stream = path.Base(path.Dir(l[6:]))
			case strings.HasPrefix(l, "-|"), strings.HasPrefix(l, "+|"):
				side := now
				if l[0] == '-' {
					side = was
				}
				if n, s := legacy.BoardRow(l[1:]); n != "" {
					side[fact.ID(stream+"/"+n)] = s
				}
			}
		}
		for id, s := range now {
			if s.Rank() >= fact.Implemented.Rank() {
				finished[id] = true
				delete(back, id)
			} else if finished[id] && (s == fact.Todo || s == fact.InProgress) {
				finished[id], back[id] = false, hash
			}
			if w, ok := was[id]; ok && s.Rank() >= fact.Implemented.Rank() && w.Rank() < fact.Implemented.Rank() {
				found[id] = append(found[id], move{hash, message})
			}
		}
	}
	return found, back, nil
}

var (
	branchRe = regexp.MustCompile(` from [^/ ]+/feat/[a-z0-9-]+--([a-z0-9-]+)--(\d{2,4}[a-z]?)$`)
	titleRe  = regexp.MustCompile(`^([a-z0-9-]+/\d{2,4}[a-z]?): `)
	pullRe   = regexp.MustCompile(`(?:([\w.-]+/)?([\w.-]+))?#(\d+)\b`)
	issueRe  = regexp.MustCompile(`([\w.-]+/[\w.-]+)(?:/-)?/issues/(\d+)\b`)
)

// cites are the pull requests a text names, with no repository where the register does not know it.
func (t *Tree) cites(text string) (out []Cite) {
	for _, n := range pullRe.FindAllStringSubmatch(text, -1) {
		num, _ := strconv.Atoi(n[3])
		repo := t.Repo
		if n[1] != "" {
			repo = n[1] + n[2]
		} else if n[2] != "" {
			repo = t.Reg.Aliases[n[2]].Repo
		}
		out = append(out, Cite{repo, num})
	}
	return out
}

// sign is how a landed change came to be tied to a brief.
type sign struct {
	l     *landing
	why   []string
	sound bool // git or the board's own job ties them, not only a sentence
}

// delivered puts the landed changes that hold a finished brief's work on record: imported when
// the change itself moved the row, carries the brief's trailer or branch name, or was named by the
// board's job and git agrees; inferred when only a sentence or a report names it. A change under
// judgement is read against the history of its base, so nothing it commits can add one.
func (l *loader) delivered(ctx context.Context) {
	t, g := l.t, l.t.Git
	if t.Base != nil {
		g = t.Base.Git
	}
	if t.Base != nil && g.Head != "" {
		text, err := git(ctx, t.Root, "log", "--format=%B", g.Head+".."+t.Git.Head)
		if err != nil {
			t.failed.note("what the change says of itself", err)
		}
		for _, c := range t.cites(string(text)) {
			if c.Repo != "" && !strings.EqualFold(c.Repo, t.Repo) && !slices.Contains(t.Cites, c) {
				t.Cites = append(t.Cites, c)
			}
		}
	}
	want, tables := map[fact.ID]*Brief{}, false
	for id, b := range t.ByID {
		if b.Stream != nil && !b.Stream.Native && !b.Placeholder {
			if tables = true; b.State.Status.Rank() >= fact.Implemented.Rank() {
				want[id] = b
			}
		}
	}
	// A change that converts the last table still has a base of tables to be compared with.
	before := t.Base != nil && slices.ContainsFunc(t.Base.Streams, func(s *Stream) bool { return !s.Native })
	if !tables && !before || g.Head == "" {
		return
	}
	moved, back, err := moves(ctx, t.Root, g.Head)
	if err != nil {
		t.failed.note("what each change did to the board", err)
	}
	if l.setBack(g, back); !tables {
		return
	}
	all := g.landings()
	byHash, byPR := map[string]*landing{}, map[int]*landing{}
	signs := map[fact.ID][]*sign{}
	see := func(id fact.ID, m *landing, why string, sound bool) {
		if want[id] == nil || m == nil || len(m.work) == 0 {
			return
		}
		for _, s := range signs[id] {
			if s.l == m {
				if s.sound = s.sound || sound; !slices.Contains(s.why, why) {
					s.why = append(s.why, why)
				}
				return
			}
		}
		signs[id] = append(signs[id], &sign{m, []string{why}, sound})
	}
	for i := range all {
		m := &all[i]
		byHash[m.Hash] = m
		if m.PR != 0 {
			byPR[m.PR] = m
		}
		var ids []fact.ID
		for _, c := range m.commits {
			for _, id := range c.Briefs {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
		for _, id := range ids {
			see(id, m, "trailer", true)
		}
		if n := branchRe.FindStringSubmatch(m.Subject); n != nil {
			see(fact.ID(n[1]+"/"+n[2]), m, "branch", true)
		}
		if m.Title != "" {
			see(m.Title, m, "title", false)
		}
	}
	var reports []legacy.Landing
	_, writers := l.jobReports(g)
	for i := range all { // the job keeps one branch, so one merge may land many of its reports
		commits := all[i].commits
		if !l.jobMerge(all[i].Commit) {
			commits = commits[:1]
		}
		for _, c := range commits {
			if c.body != "" {
				reports = append(reports, c.report())
			}
		}
	}
	for _, d := range legacy.Wrote(reports, writers, t.Local, g.landed) {
		if m := byHash[d.Delivery.Merge]; m != nil {
			var by []*landing
			for _, v := range moved[d.Brief] {
				if x := byHash[v.hash]; x != nil {
					by = append(by, x)
				}
			}
			see(d.Brief, m, "job", m.delivered(by) && !m.others(d.Brief))
		} else if want[d.Brief] != nil && d.Delivery.Repo != "" { // nothing here shows what it held
			d.Basis = fact.Inferred
			l.deliver(d)
		}
	}
	together := map[string][]fact.ID{} // what each change moved
	for id, vs := range moved {
		for _, v := range vs {
			together[v.hash] = append(together[v.hash], id)
		}
	}
	for id, b := range want {
		var told []fact.Event // in another repository
		tell := func(text string, at time.Time, shared bool) {
			for _, c := range t.cites(text) {
				switch m := byPR[c.PR]; {
				case strings.EqualFold(c.Repo, t.Repo) && shared && m != nil && m.others(id):
				case strings.EqualFold(c.Repo, t.Repo):
					see(id, m, "named", false)
				case c.Repo != "":
					told = append(told, fact.Event{V: 1, Kind: fact.KDelivery, Brief: id, At: at, Basis: fact.Inferred, Delivery: &fact.Delivery{Repo: c.Repo, PR: c.PR}, Note: "named"})
				}
			}
		}
		for _, d := range b.Delivers {
			tell(d.In, b.State.Since.At, false)
		}
		for _, v := range moved[id] {
			m := byHash[v.hash]
			see(id, m, "move", true)
			if m != nil && len(m.work) == 0 {
				tell(about(v.message, id, together[v.hash]), m.At, len(together[v.hash]) > 1)
			}
		}
		// While the brief is open on the base, only what the merge says of itself ties it: a report or
		// a move that main no longer shows was wrong or undone, and what the change says is its own.
		open, files := false, b.Files
		if t.Base != nil {
			was := t.Base.ByID[id]
			if open = was == nil || was.State.Status.Rank() < fact.Implemented.Rank(); was != nil {
				files = was.Files
			}
		}
		sound := false
		for _, s := range signs[id] {
			if open {
				s.sound = slices.Contains(s.why, "trailer") || slices.Contains(s.why, "branch") || slices.Contains(s.why, "title") && s.l.touches(files)
			} else if s.sound = s.sound || s.l.touches(b.Files); slices.Equal(s.why, []string{"move"}) && len(b.Files) > 0 && !s.l.touches(b.Files) && !names(s.l.Subject, id) {
				s.sound = false // it also tidied the board
			}
			sound = sound || s.sound
		}
		for _, s := range signs[id] {
			e := fact.Event{V: 1, Kind: fact.KDelivery, Brief: id, At: s.l.At, By: s.l.Author, Commit: s.l.Hash, Basis: fact.Imported, Note: strings.Join(s.why, ", "),
				Delivery: &fact.Delivery{Repo: t.Repo, PR: s.l.PR, Merge: s.l.Hash}}
			if !s.sound {
				e.Basis = fact.Inferred
			}
			if s.sound || !sound {
				l.deliver(e)
			}
		}
		if !sound && b.State.Delivery == nil {
			for _, e := range told {
				l.deliver(e)
			}
			why := "delivery-unfound: no landed change could be tied to it"
			if len(signs[id])+len(told) > 0 {
				why = "delivery-inferred: only a sentence names the change that delivered it"
			}
			l.gap(b.Path, errors.New(why), false)
		}
	}
}

// setBack puts on record that a finished row was taken back, which the table does not say.
func (l *loader) setBack(g *Git, back map[fact.ID]string) {
	for _, side := range []*Tree{l.t, l.t.Base} {
		if side == nil {
			continue
		}
		for id, hash := range back {
			b, c := side.ByID[id], g.ByHash[hash]
			if c == nil || b == nil || b.Stream == nil || b.Stream.Native || b.State.Status != fact.Todo && b.State.Status != fact.InProgress {
				continue
			}
			at := c.At
			if e := b.State.Since; e != nil && e.At.After(at) {
				at = e.At
			}
			b.Tell(fact.Event{V: 1, Kind: fact.KState, Brief: id, At: at, Commit: hash, Basis: fact.Inferred,
				State: &fact.StateChange{From: fact.Implemented, To: b.State.Status}})
		}
	}
}

// deliver adds one event to the brief on both sides of a comparison.
func (l *loader) deliver(e fact.Event) {
	for _, side := range []*Tree{l.t, l.t.Base} {
		if side == nil {
			continue
		}
		if b := side.ByID[e.Brief]; b != nil && b.Stream != nil && !b.Stream.Native {
			b.Tell(e)
		}
	}
}

// Tell adds an event where it belongs in time. A copy of the brief keeps its own list.
func (b *Brief) Tell(e fact.Event) {
	b.Events = append(slices.Clip(b.Events), e)
	slices.SortStableFunc(b.Events, func(x, y fact.Event) int { return x.At.Compare(y.At) })
	b.State = fact.Reduce(b.Checks, b.Events)
}

// landed completes a shortened commit of the first-parent line and dates it.
func (g *Git) landed(short string) (string, time.Time) {
	var hit *Commit
	for _, c := range g.Chain() {
		if strings.HasPrefix(c.Hash, short) {
			if hit != nil {
				return short, time.Time{}
			}
			hit = c
		}
	}
	if hit == nil {
		return short, time.Time{}
	}
	return hit.Hash, hit.At
}
