package tree

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/workref/trailers"
)

// A record: \x01, then hash, parents, time, author mail, author name, subject, trailers, split by \x00.
// The whole message follows, up to a line that ends in \x00.
const logFormat = "--format=%x01%H%x00%P%x00%ct%x00%ae%x00%an%x00%s%x00%(trailers:only,unfold,separator=%x02)%n%B%x00"

// historyRoots are the only directories whose per-commit file lists are kept.
var historyRoots = []string{"docs/", "changelog/"}

// rawFiles make git say which files a commit changed.
var rawFiles = []string{"--no-renames", "--relative", "--raw", "--no-abbrev"}

// diffBatch is how many commits one git compares with their parents. Neighbours have most of their
// files in common, and git unpacks those once.
const diffBatch = 1024

// readHistory is the one pass over the log. Git compares commits with their parents on one core, so
// the log is read without that, and other gits do it at the same time, each for a part. When one of them
// fails, nothing was read.
func readHistory(ctx context.Context, root, rev string) *Git {
	var parts sync.WaitGroup
	var failed atomic.Pointer[error]
	core := make(chan bool, max(1, runtime.GOMAXPROCS(0)-1)) // the log has the other one
	var single, merges []*Commit
	compare := func(part *[]*Commit) {
		if of := *part; len(of) > 0 {
			*part = nil
			parts.Go(func() {
				core <- true
				defer func() { <-core }()
				if len(of[0].Parents) > 1 {
					readNets(ctx, root, of)
				} else if err := readFiles(ctx, root, of); err != nil {
					failed.Store(&err)
				}
			})
		}
	}
	g := scanLog(ctx, root, func(c *Commit) {
		part := &single
		if len(c.Parents) > 1 { // the log leaves out what a merge changed
			if part = &merges; c.PR == 0 {
				return
			}
		}
		if *part = append(*part, c); len(*part) == diffBatch {
			compare(part)
		}
	}, rev)
	for _, c := range g.Chain() {
		if len(c.Parents) > 1 && c.PR == 0 {
			merges = append(merges, c)
		}
	}
	compare(&single)
	compare(&merges)
	parts.Wait()
	if err := failed.Load(); err != nil && g.Err == nil {
		g.Err = *err
	}
	if g.Err == nil && (len(g.Commits) == 0 || slices.ContainsFunc(g.Commits, func(c *Commit) bool {
		return slices.ContainsFunc(c.Parents, func(h string) bool { return g.ByHash[h] == nil })
	})) {
		g.Err = errors.New("git log: it ended before the first commit")
	}
	if g.Err != nil { // a commit whose files are not known would look as if it changed nothing
		none := newGit()
		none.Err, none.Shallow = g.Err, g.Shallow
		return none
	}
	g.touched()
	return g
}

// touched finds the newest commit of each path.
func (g *Git) touched() {
	names := map[string]string{} // one copy of each path, however many commits touch it
	for _, c := range g.Commits {
		for i, f := range c.Files {
			if one, ok := names[f]; ok {
				c.Files[i] = one
			} else {
				names[f], g.Touched[f] = f, c
			}
		}
	}
}

func newGit() *Git {
	return &Git{ByHash: map[string]*Commit{}, Delivered: map[fact.ID][]*Commit{}, Touched: map[string]*Commit{}}
}

// readFiles adds to each of these commits the files it changed, and to a merge those that differ from its
// first parent: from the default branch as it was, where that is what it was merged into.
func readFiles(ctx context.Context, root string, of []*Commit) error {
	byHash := map[string]*Commit{}
	var ask strings.Builder
	for _, c := range of {
		byHash[c.Hash] = c
		if ask.WriteString(c.Hash); len(c.Parents) > 1 {
			ask.WriteString(" " + c.Parents[0])
			c.Net = []string{}
		}
		ask.WriteString("\n")
	}
	var out []byte
	if err := gitRead(ctx, root, strings.NewReader(ask.String()), func(p io.Reader) (err error) {
		out, err = io.ReadAll(p)
		return err
	}, append([]string{"diff-tree", "--stdin", "--always", "-r", "--root"}, rawFiles...)...); err != nil {
		return err
	}
	var c *Commit
	told, names := 0, map[string]string{}
	for l := range bytes.Lines(out) {
		if l = bytes.TrimSuffix(l, []byte{'\n'}); len(l) > 0 && l[0] != ':' {
			if c = byHash[string(l)]; c == nil {
				return fmt.Errorf("git diff-tree: %.60q is none of the commits asked for", l)
			}
			told++
		} else if c != nil {
			c.changed(l, names)
		}
	}
	if told != len(of) { // git passes over a commit that it does not have
		return fmt.Errorf("git diff-tree: it told of %d commits and was asked for %d", told, len(of))
	}
	return nil
}

// changed takes one line of rawFiles.
func (c *Commit) changed(line []byte, names map[string]string) {
	change, b, ok := bytes.Cut(line, []byte{'\t'}) // :<mode> <mode> <blob> <blob> <letter>
	if !ok {
		return
	}
	f, ok := names[string(b)]
	if !ok {
		f = string(b)
		names[f] = f
	}
	if len(c.Parents) > 1 {
		c.Net = append(c.Net, f)
		return
	}
	c.Files = append(c.Files, f)
	if x := strings.Fields(string(change)); isRecord(f) && len(x) == 5 {
		if x[4] == "D" {
			c.Gone = append(c.Gone, Written{f, x[2]})
		} else {
			c.Wrote = append(c.Wrote, Written{f, x[3]})
		}
	}
	c.Code = c.Code || isCode(f)
}

func isCode(path string) bool { return !kept([]byte(path)) && path != "STATUS.md" }

// scanLog reads what git log says with these arguments. With each, which it calls for every commit
// once its message is read, the files come from there.
func scanLog(ctx context.Context, root string, each func(*Commit), args ...string) *Git {
	g := newGit()
	g.Err = gitRead(ctx, root, nil, func(p io.Reader) error { return g.scan(p, each) }, slices.Concat([]string{"log", logFormat}, args, []string{"--"})...)
	if len(g.Commits) > 0 {
		g.Head = g.Commits[0].Hash
	}
	if g.Shallow = isShallow(root); each == nil {
		g.touched()
	}
	return g
}

func (g *Git) scan(p io.Reader, each func(*Commit)) error {
	sc := bufio.NewScanner(bufio.NewReaderSize(p, 1<<20))
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	names := map[string]string{} // one copy of each path, however many commits touch it
	var c *Commit
	var body []byte
	inBody, named, reverts := false, false, false
	for sc.Scan() {
		b := sc.Bytes()
		if inBody {
			b, inBody = bytes.CutSuffix(b, []byte{0})
			inBody = !inBody
			named = named || bytes.Contains(b, []byte("Brief:"))
			reverts = reverts || bytes.HasPrefix(b, []byte("This reverts commit ")) || bytes.HasPrefix(b, []byte("Reverts "))
			if body = append(append(body, b...), '\n'); !inBody && named {
				c.claim(body)
			}
			if !inBody && reverts {
				c.takes(body)
			}
			if !inBody {
				c.titled(body)
			}
			if !inBody && legacy.JobSubject(c.Subject) {
				c.body = string(body)
			}
			if !inBody && each != nil {
				each(c)
			}
			continue
		}
		if len(b) > 0 && b[0] == 1 {
			c = parseCommit(string(b[1:]))
			g.Commits = append(g.Commits, c)
			g.ByHash[c.Hash] = c
			body, inBody, named, reverts = body[:0], true, false, false
			continue
		}
		if c == nil || len(b) == 0 {
			continue
		}
		c.changed(b, names)
	}
	return sc.Err()
}

// nothingYet: the history was not read because there is none, in a folder without a repository or
// before the first commit. Only git itself can say the latter; one that fails does not say it.
func nothingYet(ctx context.Context, root string, err error) bool {
	if NoRepo(root, err.Error()) {
		return true
	}
	_, err = git(ctx, root, "log", "-1", "--format=%H")
	return err != nil && strings.Contains(err.Error(), "does not have any commits yet")
}

// isShallow looks for the file git keeps its cut-off points in.
func isShallow(root string) bool {
	for d := root; ; d = filepath.Dir(d) {
		dir := filepath.Join(d, ".git")
		if fi, err := os.Stat(dir); err == nil {
			if !fi.IsDir() { // a worktree: the file names its own directory, which names the shared one
				b, _ := os.ReadFile(dir)
				dir = strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir:"))
				if !filepath.IsAbs(dir) {
					dir = filepath.Join(d, dir)
				}
				if b, err := os.ReadFile(filepath.Join(dir, "commondir")); err == nil {
					if c := strings.TrimSpace(string(b)); filepath.IsAbs(c) {
						dir = c
					} else {
						dir = filepath.Join(dir, c)
					}
				}
			}
			fi, err := os.Stat(filepath.Join(dir, "shallow"))
			return err == nil && fi.Size() > 0
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

func kept(path []byte) bool {
	for _, r := range historyRoots {
		if len(path) > len(r) && string(path[:len(r)]) == r {
			return true
		}
	}
	return false
}

func parseCommit(l string) *Commit {
	f := strings.SplitN(l, "\x00", 7)
	for len(f) < 7 {
		f = append(f, "")
	}
	c := &Commit{Hash: f[0], Parents: strings.Fields(f[1]), Email: strings.ToLower(f[3]), Subject: f[5], PR: subjectPR(f[5])}
	sec, _ := strconv.ParseInt(f[2], 10, 64)
	c.At = time.Unix(sec, 0).UTC()
	c.Author = actorOf(f[3], f[4])
	for _, t := range strings.Split(f[6], "\x02") {
		if k, v, ok := strings.Cut(t, ":"); ok {
			if c.Trailers == nil {
				c.Trailers = map[string][]string{}
			}
			k = strings.ToLower(k)
			c.Trailers[k] = append(c.Trailers[k], strings.TrimSpace(v))
		}
	}
	return c
}

var gitlabRef = regexp.MustCompile(`^See merge request [^\s!]*!([0-9]+)$`)

// titled reads the brief off the title, which the merge button writes below its own line. GitLab's button
// writes the number too, and only in the last line: the description above can hold one like it. The tools that
// set up a project report a template that this cannot read: GitLabMergeTextLacks in tools/desk/internal/deskkit.
func (c *Commit) titled(message []byte) {
	title := c.Subject
	pull := strings.HasPrefix(title, "Merge pull request #")
	if c.PR == 0 && len(c.Parents) > 1 {
		text := bytes.TrimSpace(message)
		if n := gitlabRef.FindSubmatch(text[bytes.LastIndexByte(text, '\n')+1:]); n != nil {
			c.PR, _ = strconv.Atoi(string(n[1]))
			pull = strings.HasPrefix(title, "Merge branch '")
		}
	}
	if pull {
		_, body, _ := strings.Cut(string(message), "\n")
		title, _, _ = strings.Cut(strings.TrimSpace(body), "\n")
		c.Pull = title
	}
	if n := titleRe.FindStringSubmatch(title); n != nil {
		c.Title = fact.ID(n[1])
	}
}

// claim adds the `Brief:` lines git does not call trailers: a squash merge puts the
// co-authors in a paragraph of their own below them.
func (c *Commit) claim(message []byte) {
	for _, t := range trailers.Scan(message) {
		if t.Kind == trailers.TrailerBrief && !slices.Contains(c.Trailers["brief"], t.Value) {
			if c.Trailers == nil {
				c.Trailers = map[string][]string{}
			}
			c.Trailers["brief"] = append(c.Trailers["brief"], t.Value)
		}
	}
}

var noreplyRe = regexp.MustCompile(`^(\d+)[+-]([^@]+)@users\.noreply\.`)

// actorOf reads the forge identity a noreply address carries. Any other address is a claim the
// committer typed: it gives a login only as an address, and no UID.
func actorOf(email, name string) fact.Actor {
	a := fact.Actor{Login: strings.ToLower(email), Kind: "unknown"}
	if m := noreplyRe.FindStringSubmatch(email); m != nil {
		a.UID, _ = strconv.ParseInt(m[1], 10, 64)
		a.Login, a.Kind = m[2], "human"
	}
	if strings.HasSuffix(a.Login, "[bot]") || strings.HasSuffix(name, "[bot]") {
		a.Kind = "app"
	}
	return a
}

// CoAuthors are the accounts that the message gives as such, where their address names one.
func (c *Commit) CoAuthors() (out []fact.Actor) {
	for _, v := range c.Trailers["co-authored-by"] {
		name, rest, _ := strings.Cut(v, "<")
		mail, _, _ := strings.Cut(rest, ">")
		if a := actorOf(strings.ToLower(mail), strings.TrimSpace(name)); a.UID != 0 {
			out = append(out, a)
		}
	}
	return out
}

func subjectPR(s string) int {
	if r, ok := strings.CutPrefix(s, "Merge pull request #"); ok {
		num, _, _ := strings.Cut(r, " ")
		n, _ := strconv.Atoi(num)
		return n
	}
	if i := strings.LastIndex(s, "(#"); i >= 0 && strings.HasSuffix(s, ")") {
		n, _ := strconv.Atoi(s[i+2 : len(s)-1])
		return n
	}
	return 0
}

// Chain is the first-parent line, newest first: the states main has actually been in.
func (g *Git) Chain() []*Commit {
	if len(g.Commits) == 0 {
		return nil
	}
	if len(g.chain) > 0 && g.chain[0] == g.Commits[0] {
		return slices.Clip(g.chain)
	}
	var out []*Commit
	for c := g.Commits[0]; c != nil; {
		out = append(out, c)
		if len(c.Parents) == 0 {
			break
		}
		c = g.ByHash[c.Parents[0]]
	}
	return out
}

// name resolves the `Brief:` trailers.
func (g *Git) name(own func(string) (fact.ID, bool)) {
	for _, c := range g.Commits {
		if c.Title != "" {
			c.Title, _ = own(string(c.Title))
		}
		for _, v := range c.Trailers["brief"] {
			for _, r := range strings.Split(v, ",") {
				if id, ok := own(strings.TrimSpace(r)); ok && !slices.Contains(c.Briefs, id) {
					c.Briefs = append(c.Briefs, id)
				}
			}
		}
	}
}

// Written is a record file with exactly this content, by git's id of it.
type Written struct{ Path, Blob string }

// Carrier is the first-parent commit that brought a record in; nil when unknown.
func (g *Git) Carrier(e *fact.Event) *Commit { return g.Landing[g.Recorder(e)] }

// Recorder is the commit that wrote a landed record: the first to land with exactly this content
// under exactly this path. One that only moved the file there, unchanged, is passed over for the
// writer. A history that was cut off does not say who came first.
func (g *Git) Recorder(e *fact.Event) *Commit {
	if g.Shallow {
		return nil
	}
	at := Written{e.Src, e.Blob}
	for range len(g.Records) {
		c := g.Records[at]
		if c == nil {
			return nil
		}
		from, moved := c.moved(at)
		if !moved {
			return c
		}
		at = from
	}
	return nil
}

// moved says under which path the commit found the file that it left unchanged under another.
func (c *Commit) moved(to Written) (Written, bool) {
	i := slices.IndexFunc(c.Gone, func(g Written) bool { return g.Blob == to.Blob && path.Base(g.Path) == path.Base(to.Path) })
	if i < 0 {
		return to, false
	}
	return c.Gone[i], true
}

// Recorder is who wrote a record that was there before the change against Base, which may move it.
func (t *Tree) Recorder(e *fact.Event) *Commit {
	if c := t.Landed().Recorder(e); c != nil || t.Git == nil {
		return c
	}
	return t.Git.Recorder(e)
}

// Adder is the commit of the change against Base that wrote a record; nil when there is none, or
// when several people did and nobody can tell whose word it is.
func (t *Tree) Adder(e *fact.Event) *Commit {
	if t.Git == nil {
		return nil
	}
	if t.Landed() == t.Git {
		return nil // no change is open, and the walk below takes long
	}
	landed := t.Landed().ByHash
	var out *Commit
	for _, c := range t.Git.Commits {
		if landed[c.Hash] == nil && slices.Contains(c.Wrote, Written{e.Src, e.Blob}) {
			if out != nil && out.Email != c.Email {
				return nil
			}
			out = c
		}
	}
	return out
}

// Writers are the commits that may have written a record: where it landed, and where this change adds it.
func (t *Tree) Writers(e *fact.Event) (out []*Commit) {
	if t.Git == nil || e.Src == "" {
		return nil
	}
	for _, c := range []*Commit{t.Recorder(e), t.Adder(e)} {
		if c != nil && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// importFile holds what the conversion of one brief read from its old tables.
const importFile = "import.jsonl"

func isRecord(p string) bool {
	return strings.HasPrefix(p, "docs/") && strings.Contains(p, "/records/") && strings.HasSuffix(p, ".json")
}

// record finds the first landing of each record. The order is that of the landings, never of the
// dates, which whoever commits can choose. Of two people who write the same in one landing neither
// is the first.
func (g *Git) record(landed []landing) {
	g.Records = map[Written]*Commit{}
	for _, l := range landed {
		here := map[Written]*Commit{}
		for _, c := range l.commits {
			for _, w := range c.Wrote {
				if old, ok := here[w]; ok && (old == nil || old.Email != c.Email) {
					here[w] = nil
				} else {
					here[w] = c
				}
			}
		}
		for w, c := range here {
			if _, ok := g.Records[w]; !ok {
				g.Records[w] = c
			}
		}
	}
}

// conversion is the first landing that brought in converted records, and the same again as whole if it
// left no brief of its time to a later one. A history that was cut off does not say what came first.
func (g *Git) conversion(landed []landing) (first, whole *Commit) {
	if g.Shallow {
		return nil, nil
	}
	const never = 1 << 30
	at, imports, born := never, map[string]int{}, map[string]int{}
	for i, l := range landed {
		for _, files := range l.files() {
			for _, f := range files {
				dir, name := path.Split(f)
				switch p := strings.Split(strings.TrimSuffix(dir, "/"), "/"); {
				case p[0] != "docs":
				case name == importFile && len(p) > 2 && p[len(p)-2] == "records":
					note(imports, p[len(p)-3]+"/"+strings.TrimLeft(p[len(p)-1], "0"), i)
					at = min(at, i)
				default:
					if n, ok := fileNum(name); ok {
						note(born, p[len(p)-1]+"/"+strings.TrimLeft(n, "0"), i)
					}
				}
			}
		}
	}
	for b, i := range imports {
		if then, ok := born[b]; i > at && ok && then < at {
			return landed[at].Commit, nil
		}
	}
	if at == never {
		return nil, nil
	}
	return landed[at].Commit, landed[at].Commit
}

// note keeps the earliest.
func note(m map[string]int, k string, i int) {
	if old, ok := m[k]; !ok || i < old {
		m[k] = i
	}
}

// Landed is the history the landed state is read in: that of the tree at the bottom.
func (t *Tree) Landed() *Git {
	b := t
	for b.Base != nil {
		b = b.Base
	}
	if b.Git != nil {
		return b.Git
	}
	return t.Git
}

// nets reads what the merges on the first-parent line back from a commit changed there, of those that were
// not yet known to be on it.
func (g *Git) nets(ctx context.Context, root, head string) {
	var of []*Commit
	for c := g.ByHash[head]; c != nil && len(c.Parents) > 0; c = g.ByHash[c.Parents[0]] {
		if len(c.Parents) > 1 && c.Net == nil {
			of = append(of, c)
		}
	}
	if len(of) > 0 {
		readNets(ctx, root, of)
	}
}

// readNets is readFiles for merges. Where it fails, what they changed stays unread, and whoever asks for it
// has to take them for more than they are.
func readNets(ctx context.Context, root string, of []*Commit) {
	if readFiles(ctx, root, of) != nil {
		for _, c := range of {
			c.Net = nil
		}
	}
}

// deliver credits each named brief to the first-parent commit that brought its work in.
func (g *Git) deliver() {
	g.chain = g.Chain()
	landed := g.landings()
	g.record(landed)
	g.first, g.Converted = g.conversion(landed)
	g.Landing = map[*Commit]*Commit{}
	for _, l := range landed {
		got := map[fact.ID]bool{}
		for _, c := range l.commits {
			g.Landing[c] = l.Commit
			for _, id := range c.Briefs {
				if !got[id] {
					got[id] = true
					g.Delivered[id] = append(g.Delivered[id], l.Commit)
				}
			}
		}
	}
}

// at is the same history seen from an older commit.
func (g *Git) at(head string) *Git {
	o := &Git{Head: head, Shallow: g.Shallow, Err: g.Err, ByHash: map[string]*Commit{}, Delivered: map[fact.ID][]*Commit{}, Touched: map[string]*Commit{}}
	for todo := []string{head}; len(todo) > 0; {
		c := g.ByHash[todo[len(todo)-1]]
		todo = todo[:len(todo)-1]
		if c != nil && o.ByHash[c.Hash] == nil {
			o.ByHash[c.Hash] = c
			todo = append(todo, c.Parents...)
		}
	}
	for _, c := range g.Commits {
		if o.ByHash[c.Hash] == nil {
			continue
		}
		o.Commits = append(o.Commits, c)
		for _, f := range c.Files {
			if o.Touched[f] == nil {
				o.Touched[f] = c
			}
		}
	}
	o.deliver()
	return o
}

// mergeBase finds where ref left our history, walking ref's own commits through cat.
func (g *Git) mergeBase(cat *catFile, ref string) (*Commit, error) {
	var best *Commit
	seen := map[string]bool{}
	for level := []string{ref + "^{commit}"}; len(level) > 0; {
		got, err := cat.get(level)
		if err != nil {
			return nil, fmt.Errorf("walking %s back to a shared commit: %w", ref, err)
		}
		level = nil
		visit := func(h string) bool { // true = h is only on ref's side
			if c := g.ByHash[h]; c != nil && (best == nil || c.At.After(best.At)) {
				best = c
			}
			fresh := !seen[h] && g.ByHash[h] == nil
			seen[h] = true
			return fresh
		}
		for _, o := range got {
			if !seen[o.hash] && !visit(o.hash) {
				continue
			}
			_, parents, _ := header(string(o.data)) // git walks a commit of any order
			for _, p := range parents {
				if visit(p) {
					level = append(level, p)
				}
			}
		}
	}
	if best == nil {
		return nil, fmt.Errorf("%s shares no commit with this one", ref)
	}
	return best, nil
}
