package convert

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Withdrawn counts what the history shows of rows that said fail or held and are gone.
type Withdrawn struct {
	Rows, Briefs int      // rows taken out or changed, whoever did it, and the briefs they stood in
	Named        []string // checks whose old pass would have counted again
	Look         []string // what was lost in a way that only a person can follow
}

// step is one change of a brief on the main line, or by a commit that a merge brought there.
type step struct {
	commit   *tree.Commit
	was, now string // blobs; "" when there is no file
}

const noBlob = "0000000000000000000000000000000000000000"

// withdrawn looks once at how the evidence of every brief came about. Where a pass counts only
// because somebody else took a later fail out of the table, the fail is put back.
func withdrawn(ctx context.Context, t *tree.Tree, rep *Report) error {
	if t.Git == nil || t.Git.Head == "" {
		return nil
	}
	if t.Git.Shallow {
		return fmt.Errorf("the clone is shallow, so nobody can see which results were taken away: fetch the whole history")
	}
	briefs, base := map[string]*tree.Brief{}, map[string][]string{}
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		for _, b := range s.Briefs {
			if !s.Native && b.Path != "" {
				briefs[b.Path] = b
				base[path.Base(b.Path)] = append(base[path.Base(b.Path)], b.Path)
			}
		}
	}
	renamed := map[string]string{} // older name → what the file is called today
	main, gone, err := steps(ctx, t, briefs, base, renamed, "--first-parent", "--diff-merges=first-parent")
	if err != nil {
		return err
	}
	side, _, err := steps(ctx, t, briefs, base, renamed, "--no-merges", "--full-history")
	if err != nil {
		return err
	}
	blobs, err := open(ctx, t.Root)
	if err != nil {
		return err
	}
	defer blobs.close()
	files, err := replaced(t, blobs, gone)
	if err != nil {
		return err
	}
	logged, err := unlogged(ctx, t)
	if err != nil {
		return err
	}
	rep.Withdrawn.Look = append(files, logged...)
	var mu sync.Mutex
	var failed error
	var wg sync.WaitGroup
	next := make(chan string)
	for range 4 {
		wg.Go(func() {
			for f := range next {
				rows, named, revision, err := look(t, blobs, briefs[f], main[f], side[f], func(l string) {
					mu.Lock()
					rep.Withdrawn.Look = append(rep.Withdrawn.Look, l)
					mu.Unlock()
				})
				mu.Lock()
				if rep.Withdrawn.Rows += rows; rows > 0 {
					rep.Withdrawn.Briefs++
				}
				rep.Withdrawn.Named = append(rep.Withdrawn.Named, named...)
				if b := briefs[f]; unversioned(b) && revision > 1 {
					rep.Revised[b.ID] = revision
				}
				if err != nil {
					failed = fmt.Errorf("%s: %w", f, err)
				}
				mu.Unlock()
			}
		})
	}
	for _, f := range slices.Sorted(maps.Keys(main)) {
		next <- f
	}
	close(next)
	wg.Wait()
	slices.Sort(rep.Withdrawn.Named)
	slices.Sort(rep.Withdrawn.Look)
	return failed
}

// steps lists every change of each brief, newest first, by what the file is called today, and the
// deletions of files that are no brief today.
func steps(ctx context.Context, t *tree.Tree, briefs map[string]*tree.Brief, base map[string][]string, renamed map[string]string, how ...string) (map[string][]step, map[string]step, error) {
	args := append([]string{"log", "--raw", "--no-abbrev", "--relative", "-M", "-l0", "--format=%x01%H"}, how...)
	out, err := tree.GitCmd(ctx, t.Root, append(args, t.Git.Head, "--", "docs/streams/", "docs/archive/")...).Output()
	if err != nil {
		return nil, nil, err
	}
	today := func(p string) string {
		if n := renamed[p]; n != "" {
			p = n
		}
		if same := base[path.Base(p)]; briefs[p] == nil && len(same) == 1 {
			p = same[0] // rewritten so much on the way that git calls it another file
		}
		return p
	}
	all, gone := map[string][]step{}, map[string]step{}
	var c *tree.Commit
	for l := range strings.Lines(string(out)) {
		l = strings.TrimSuffix(l, "\n")
		if h, ok := strings.CutPrefix(l, "\x01"); ok {
			if c = t.Git.ByHash[h]; c == nil {
				return nil, nil, fmt.Errorf("commit %s is not in the history that was read", h)
			}
			continue
		}
		change, p, ok := strings.Cut(l, "\t")
		x := strings.Fields(change)
		if !ok || len(x) != 5 {
			continue
		}
		if old, now, moved := strings.Cut(p, "\t"); moved {
			if p = now; renamed[old] == "" {
				renamed[old] = today(now)
			}
		}
		s := step{c, strings.ReplaceAll(x[2], noBlob, ""), strings.ReplaceAll(x[3], noBlob, "")}
		if p = today(p); briefs[p] != nil {
			all[p] = append(all[p], s)
		} else if s.now == "" && gone[p].commit == nil {
			gone[p] = s
		}
	}
	return all, gone, nil
}

// page is what one version of a brief says.
type page struct {
	events   []fact.Event
	last     map[string]said // by check, whether or not the answer was to its present text
	revision int             // 0 when it gives none
}

type said struct {
	run *fact.Event
	fact.CheckResult
}

func newPage(events []fact.Event) *page {
	p := &page{events: events, last: map[string]said{}}
	for i := range events {
		if e := &events[i]; e.Kind == fact.KRun {
			for _, r := range e.Run.Checks {
				if old := p.last[r.ID]; r.Result != fact.Unknown && (old.run == nil || !e.At.Before(old.run.At)) {
					p.last[r.ID] = said{e, r}
				}
			}
		}
	}
	return p
}

var revisionRe = regexp.MustCompile(`(?m)^version:[ \t]*["']?([0-9]+)`)

// says finds the run that gave a check this kind of answer on this day at this commit.
func (p *page) says(id string, of *fact.Event, results ...fact.Result) bool {
	return slices.ContainsFunc(p.events, func(e fact.Event) bool {
		return e.Kind == fact.KRun && sameRun(&e, of) && slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool {
			return r.ID == id && slices.Contains(results, r.Result)
		})
	})
}

// refuses finds that run, where any of it said fail or held.
func (p *page) refuses(of *fact.Event) bool {
	return slices.ContainsFunc(p.events, func(e fact.Event) bool {
		return e.Kind == fact.KRun && sameRun(&e, of) && (refused(e.Run.Verdict) || slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return refused(r.Result) }))
	})
}

func day(e *fact.Event) time.Time { return e.At.Truncate(24 * time.Hour) }

func sameRun(a, b *fact.Event) bool {
	n := min(len(a.Commit), len(b.Commit))
	return day(a).Equal(day(b)) && a.Commit[:n] == b.Commit[:n]
}

func refused(r fact.Result) bool { return r == fact.Fail || r == fact.Held }

// loss is an answer that was the last word on its check until a commit took it away.
type loss struct {
	run    *fact.Event
	answer fact.CheckResult
	at     int // the step
	before *page
}

func look(t *tree.Tree, blobs *blobs, b *tree.Brief, main, side []step, tell func(string)) (rows int, named []string, revision int, err error) {
	pages, err := blobs.read(b, main)
	if err != nil {
		return 0, nil, 0, err
	}
	for _, p := range pages {
		revision = max(revision, p.revision)
	}
	lost := map[string][]loss{} // newest first
	var bare []loss             // verdicts that no row explains, so they are about every check
	for i, s := range slices.Backward(main) {
		was, now := pages[s.was], pages[s.now]
		for j := range was.events {
			e := &was.events[j]
			if e.Kind != fact.KRun {
				continue
			}
			for _, r := range e.Run.Checks {
				if refused(r.Result) && !now.says(r.ID, e, fact.Fail, fact.Held) {
					rows++
				}
			}
			if refused(e.Run.Verdict) && !slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.Result != fact.Pass }) &&
				!now.refuses(e) &&
				!slices.ContainsFunc(b.Events, func(x fact.Event) bool { return x.Kind == fact.KRun && sameRun(&x, e) && refused(x.Run.Verdict) }) {
				bare = append([]loss{{e, fact.CheckResult{Result: e.Run.Verdict}, i, was}}, bare...)
			}
		}
		for id, r := range was.last {
			if refused(r.Result) && !refused(now.last[id].Result) && !now.says(id, r.run, fact.Fail, fact.Held) {
				lost[id] = append([]loss{{r.run, r.CheckResult, i, was}}, lost[id]...)
			}
		}
	}
	fair := func(l loss, has func(*page) bool) (bool, error) {
		more, err := blobs.read(b, side)
		maps.Copy(pages, more)
		return err == nil && honest(t, b, pages, has, l.at, main, side), err
	}
	for _, l := range bare {
		gone, back := main[l.at].commit, (*fact.Event)(nil)
		for id, pass := range b.State.ByCheck {
			d := day(pass).Compare(day(l.run))
			if b.State.Result[id].Result == fact.Pass && (d < 0 || d == 0 && (sameRun(pass, l.run) || l.before.says(id, pass, fact.Pass))) && (back == nil || pass.At.After(back.At)) {
				back = pass
			}
		}
		if back != nil {
			ok, err := fair(l, func(p *page) bool { return p.refuses(l.run) })
			if err != nil {
				return rows, named, revision, err
			} else if !ok {
				run := *l.run.Run
				run.Checks = nil // it never was about one of them
				putBack(b, l, gone, run, back.At)
				named = append(named, fmt.Sprintf("%s: commit %.9s took away the verdict %s of %s, and passes up to %s would have counted again",
					b.ID, gone.Hash, l.answer.Result, day(l.run).Format(time.DateOnly), day(back).Format(time.DateOnly)))
				continue
			}
		}
		tell(fmt.Sprintf("%s: commit %.9s took away the verdict %s of %s, which no row explained", b.ID, gone.Hash, l.answer.Result, day(l.run).Format(time.DateOnly)))
	}
	for _, id := range slices.Sorted(maps.Keys(lost)) {
		if l := lost[id][0]; !slices.ContainsFunc(b.Checks, func(c fact.Check) bool { return c.ID == id }) {
			tell(fmt.Sprintf("%s: commit %.9s took away the %s of check %s, and no check has that number today", b.ID, main[l.at].commit.Hash, l.answer.Result, id))
			continue
		}
		pass := b.State.ByCheck[id]
		if b.State.Result[id].Result != fact.Pass || pass == nil {
			continue
		}
		for _, l := range lost[id] {
			if !day(pass).Before(day(l.run)) && !sameRun(pass, l.run) && !l.before.says(id, pass, fact.Pass) {
				continue // a later run replaced it
			}
			ok, err := fair(l, func(p *page) bool { return p.says(id, l.run, fact.Fail, fact.Held) })
			if err != nil {
				return rows, named, revision, err
			} else if ok {
				continue
			}
			gone, answer := main[l.at].commit, l.answer
			answer.Hash = b.State.Result[id].Hash
			run := *l.run.Run
			run.Checks, run.Verdict = []fact.CheckResult{answer}, answer.Result
			putBack(b, l, gone, run, pass.At)
			named = append(named, fmt.Sprintf("%s check %s: commit %.9s took away the %s of %s, and the pass of %s would have counted again",
				b.ID, id, gone.Hash, l.answer.Result, day(l.run).Format(time.DateOnly), day(pass).Format(time.DateOnly)))
			break
		}
	}
	return rows, named, revision, nil
}

// honest: whoever took the answer away had written it, and did not make the work it is about.
func honest(t *tree.Tree, b *tree.Brief, pages map[string]*page, stands func(*page) bool, at int, main, side []step) bool {
	has := func(blob string) bool { return stands(pages[blob]) }
	var wrote []*tree.Commit
	for _, s := range main[at+1:] {
		if has(s.now) && !has(s.was) {
			wrote = authors(t, s.commit, side, func(s step) bool { return has(s.now) && !has(s.was) })
			break
		}
	}
	for _, c := range authors(t, main[at].commit, side, func(s step) bool { return has(s.was) && !has(s.now) }) {
		if made(t, b, c) || !slices.ContainsFunc(wrote, func(w *tree.Commit) bool { return same(w, c) }) {
			return false
		}
	}
	return true
}

// putBack makes the run the last word again, over what counts since after.
func putBack(b *tree.Brief, l loss, gone *tree.Commit, run fact.Run, after time.Time) {
	e := *l.run
	if e.At.Before(after) {
		e.At = after
	}
	e.Run = &run
	e.Note = strings.TrimSpace(fmt.Sprintf("%s This answer stood in %s until commit %s took it away.", e.Note, l.run.Src, gone.Hash))
	b.Events = append(slices.Clone(b.Events), e)
	slices.SortStableFunc(b.Events, func(a, b fact.Event) int { return a.At.Compare(b.At) })
	b.State = fact.Reduce(b.Checks, b.Events)
}

// authors are the commits that did it: those that a merge brought to the main line, or else c.
func authors(t *tree.Tree, c *tree.Commit, side []step, did func(step) bool) (out []*tree.Commit) {
	if len(c.Parents) > 1 {
		for _, s := range side {
			if t.Git.Landing[s.commit] == c && did(s) {
				out = append(out, s.commit)
			}
		}
	}
	if len(out) == 0 {
		out = append(out, c)
	}
	return out
}

func same(a, b *tree.Commit) bool {
	return a.Email == b.Email || a.Author.Same(b.Author) == fact.Pass
}

// made: whoever made c also made work that delivered the brief.
func made(t *tree.Tree, b *tree.Brief, c *tree.Commit) bool {
	return slices.ContainsFunc(t.Git.Commits, func(w *tree.Commit) bool {
		return w.Code && len(w.Parents) < 2 && same(w, c) && (slices.Contains(w.Briefs, b.ID) || slices.Contains(t.Git.Delivered[b.ID], w) || slices.Contains(t.Git.Delivered[b.ID], t.Git.Landing[w]))
	})
}

// blobs is one git that hands out file contents.
type blobs struct {
	sync.Mutex
	in    io.WriteCloser
	out   *bufio.Reader
	close func()
}

func open(ctx context.Context, root string) (*blobs, error) {
	cmd := tree.GitCmd(ctx, root, "cat-file", "--batch")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return &blobs{in: in, out: bufio.NewReader(out), close: func() { _ = in.Close(); _ = cmd.Wait() }}, cmd.Start()
}

func (g *blobs) get(hash string) (string, error) {
	g.Lock()
	defer g.Unlock()
	if _, err := fmt.Fprintln(g.in, hash); err != nil {
		return "", err
	}
	head, err := g.out.ReadString('\n')
	f := strings.Fields(head)
	if err != nil || len(f) != 3 {
		return "", fmt.Errorf("version %s cannot be read: %s", hash, strings.TrimSpace(head))
	}
	n, err := strconv.Atoi(f[2])
	if err != nil {
		return "", err
	}
	raw := make([]byte, n+1)
	_, err = io.ReadFull(g.out, raw)
	return strings.ReplaceAll(string(raw[:n]), "\r\n", "\n"), err
}

// read gives every version of a brief that the steps name, by blob. No file says nothing.
func (g *blobs) read(b *tree.Brief, ss []step) (map[string]*page, error) {
	pages := map[string]*page{"": {}}
	for _, s := range ss {
		for _, h := range []string{s.was, s.now} {
			if pages[h] != nil {
				continue
			}
			text, err := g.get(h)
			if err != nil {
				return nil, err
			}
			_, events, _ := legacy.Facts(legacy.Input{ID: b.ID, Path: b.Path, Body: text})
			p := newPage(events)
			if m := revisionRe.FindStringSubmatch(text[:max(0, closing(text))]); m != nil {
				p.revision, _ = strconv.Atoi(m[1])
			}
			pages[h] = p
		}
	}
	return pages, nil
}
