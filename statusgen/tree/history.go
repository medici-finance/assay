package tree

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

// readHistory is the one pass over the log.
func readHistory(ctx context.Context, root, rev string) *Git {
	g := &Git{ByHash: map[string]*Commit{}, Delivered: map[fact.ID][]*Commit{}, Touched: map[string]*Commit{}}
	cmd := GitCmd(ctx, root, "log", "--no-renames", "--relative", "--name-only", logFormat, rev, "--")
	p, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		g.Err = err
		return g
	}
	sc := bufio.NewScanner(bufio.NewReaderSize(p, 1<<20))
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	names := map[string]string{} // one copy of each path, however many commits touch it
	var c *Commit
	var body []byte
	inBody, named := false, false
	for sc.Scan() {
		b := sc.Bytes()
		if inBody {
			b, inBody = bytes.CutSuffix(b, []byte{0})
			inBody = !inBody
			named = named || bytes.Contains(b, []byte("Brief:"))
			if body = append(append(body, b...), '\n'); !inBody && named {
				c.claim(body)
			}
			if !inBody && legacy.JobSubject(c.Subject) {
				c.body = string(body)
			}
			continue
		}
		if len(b) > 0 && b[0] == 1 {
			c = parseCommit(string(b[1:]))
			g.Commits = append(g.Commits, c)
			g.ByHash[c.Hash] = c
			body, inBody, named = body[:0], true, false
			continue
		}
		if c == nil || len(b) == 0 {
			continue
		}
		f, ok := names[string(b)]
		if !ok {
			f = string(b)
			names[f], g.Touched[f] = f, c
		}
		c.Files = append(c.Files, f)
		c.Code = c.Code || !kept(b) && f != "STATUS.md"
	}
	g.Err = sc.Err()
	if err := cmd.Wait(); g.Err == nil {
		g.Err = err
	}
	if len(g.Commits) > 0 {
		g.Head = g.Commits[0].Hash
	}
	g.Shallow = isShallow(root)
	return g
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

// ActorOf is the identity a commit by this author would be credited to.
func ActorOf(email, name string) fact.Actor { return actorOf(email, name) }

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
	var out []*Commit
	if len(g.Commits) == 0 {
		return nil
	}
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
		for _, v := range c.Trailers["brief"] {
			for _, r := range strings.Split(v, ",") {
				if id, ok := own(strings.TrimSpace(r)); ok && !slices.Contains(c.Briefs, id) {
					c.Briefs = append(c.Briefs, id)
				}
			}
		}
	}
}

// Carrier is the first-parent commit that brought a record in, or the newest edit of any other
// path; nil when unknown.
func (g *Git) Carrier(path string) *Commit { return g.Landing[g.Recorder(path)] }

// Recorder is the commit a landed record was written in, and for any other path the newest one.
// The name of a record is bound to its content, so it is the same record wherever a later change
// moves or restores it. A history that was cut off does not say who came first.
func (g *Git) Recorder(p string) *Commit {
	if n := recordName(p); n == "" {
		return g.Touched[p]
	} else if !g.Shallow {
		return g.Records[n]
	}
	return nil
}

func recordName(p string) string {
	if strings.HasPrefix(p, "docs/") && strings.Contains(p, "/records/") && strings.HasSuffix(p, ".json") {
		return path.Base(p)
	}
	return ""
}

// record finds the first landing of each record. The order is that of the landings, never of the
// dates, which whoever commits can choose.
func (g *Git) record(landed []landing) {
	at := map[*Commit]int{}
	for i, l := range landed {
		for _, c := range l.commits {
			at[c] = i
		}
	}
	g.Records = map[string]*Commit{}
	for _, c := range g.Commits {
		for _, f := range c.Files {
			if n := recordName(f); n != "" && (g.Records[n] == nil || at[c] < at[g.Records[n]]) {
				g.Records[n] = c
			}
		}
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

// deliver credits each named brief to the first-parent commit that brought its work in.
func (g *Git) deliver() {
	landed := g.landings()
	g.record(landed)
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
			for l := range strings.SplitSeq(string(o.data), "\n") {
				if l == "" {
					break
				}
				if p, ok := strings.CutPrefix(l, "parent "); ok && visit(p) {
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
