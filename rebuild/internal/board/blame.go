package board

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/xdiff"
)

// Tracing a brief's lines to the commits that wrote them, from objects read once for the whole run. Where git blame
// would do more than follow one path through whole commits, the caller asks git itself.

// writers names the commit git blame gives for each line of a path in a commit. ok is false when only git can say:
// a file that may have been renamed, history cut short, or a diff git would guess at.
func (g *gitReader) writers(c *commitNode, rel string) (ids []string, ok bool) {
	c, blob := g.settledAt(c, rel)
	key := c.id + ":" + rel
	if hit, seen := g.blamed[key]; seen {
		return hit, hit != nil
	}
	defer func() {
		if !ok {
			ids = nil
		}
		if g.blamed == nil {
			g.blamed = map[string][]string{}
		}
		g.blamed[key] = ids
	}()
	_, text, err := g.object(blob)
	if err != nil {
		return nil, false
	}
	ids = make([]string, len(xdiff.Lines(text)))
	for _, id := range c.parents {
		p := g.commit(id)
		if p == nil {
			return nil, false
		}
		was := g.at(p, rel)
		if was == "" {
			if g.drops(p.tree, c.tree) {
				return nil, false
			}
			continue
		}
		_, before, err := g.object(was)
		if err != nil {
			return nil, false
		}
		older, ok := g.writers(p, rel)
		if !ok {
			return nil, false
		}
		from, ok := xdiff.Match(before, text)
		if !ok || len(from) != len(ids) {
			return nil, false
		}
		for i, j := range from {
			if j >= 0 && ids[i] == "" {
				ids[i] = older[j]
			}
		}
	}
	for i := range ids {
		if ids[i] == "" {
			ids[i] = c.id
		}
	}
	return ids, true
}

// settledAt follows history back while some parent holds the path unchanged.
func (g *gitReader) settledAt(c *commitNode, rel string) (*commitNode, string) {
	blob := g.at(c, rel)
	for {
		i := slices.IndexFunc(c.parents, func(id string) bool { p := g.commit(id); return p != nil && g.at(p, rel) == blob })
		if i < 0 {
			return c, blob
		}
		c = g.commit(c.parents[i])
	}
}

// drops is whether a tree holds a path the other lacks.
func (g *gitReader) drops(was, now string) bool {
	if was == now {
		return false
	}
	here := g.entries(now)
	for name, e := range g.entries(was) {
		n, ok := here[name]
		if !ok || n.dir != e.dir || e.dir && g.drops(e.id, n.id) {
			return true
		}
	}
	return false
}

// blame is git blame's record of a line range of a file on disk, with no text for the caller to look up again.
func (v *View) blame(rel string, start, end int) ([]blamedLine, error) {
	head := v.git.commit(v.git.line("rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	raw, err := v.read(v.path(rel))
	if err == nil && head != nil && v.git.complete() && v.git.line("config", "--get-regexp", "^(blame|diff)\\.") == "" && !bytes.ContainsRune(raw, '\r') {
		if _, committed, err := v.git.object(head.id + ":" + rel); err == nil && bytes.Equal(raw, committed) {
			if ids, ok := v.git.writers(head, rel); ok && start >= 1 && end <= len(ids) {
				lines := xdiff.Lines(raw)
				var out []blamedLine
				for i := start - 1; i < end; i++ {
					out = append(out, blamedLine{commit: ids[i], text: strings.TrimSpace(string(lines[i])), boundary: len(v.git.commit(ids[i]).parents) == 0})
				}
				return out, nil
			}
		}
	}
	out, err := v.history("blame", "--no-ignore-revs-file", "--line-porcelain", "-L", fmt.Sprintf("%d,%d", start, end), "--", rel)
	return blamedLines(out), err
}
