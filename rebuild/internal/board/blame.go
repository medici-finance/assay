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
	g := v.strict() // a graft or a replacement must not give a line another author
	head := g.commit(g.line("rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	raw, err := v.read(v.path(rel))
	if err == nil && head != nil && g.complete() && v.git.line("config", "--get-regexp", "^(blame|diff)\\.") == "" && !bytes.ContainsRune(raw, '\r') {
		if _, committed, err := g.object(head.id + ":" + rel); err == nil && bytes.Equal(raw, committed) {
			if ids, ok := g.writers(head, rel); ok && start >= 1 && end <= len(ids) {
				lines := xdiff.Lines(raw)
				var out []blamedLine
				for i := start - 1; i < end; i++ {
					out = append(out, blamedLine{commit: ids[i], text: strings.TrimSpace(string(lines[i])), boundary: len(g.commit(ids[i]).parents) == 0})
				}
				return out, nil
			}
		}
	}
	out, err := v.history("blame", "--line-porcelain", "-L", fmt.Sprintf("%d,%d", start, end), "--", rel)
	return blamedLines(out), err
}

// sectionTouched decides from whole files whether anyone but id ever changed a section, as git's line history would
// tell it: yes when a line of it can only have been written by others, no when nobody else wrote the file. ok is false
// when neither is certain.
func (g *gitReader) sectionTouched(rel, id string, section []string, first int) (touched, ok bool) {
	head := g.commit(g.line("rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	if head == nil || !g.complete() {
		return false, false
	}
	if ids, ok := g.writers(head, rel); ok {
		tries := 8
		for i, line := range section {
			if strings.TrimSpace(line) == "" || first+i >= len(ids) || lower(g.commit(ids[first+i]).email) == id {
				continue
			}
			if tries--; tries < 0 {
				break
			}
			if g.onlyOthersWrote(head, rel, line, id) {
				return true, true
			}
		}
	}
	return false, g.soleAuthor(head, rel, id)
}

// ancestry visits commits back from one; visit says which parents to go on to.
func (g *gitReader) ancestry(from *commitNode, visit func(c *commitNode, parents []*commitNode) []*commitNode) {
	seen, todo := map[*commitNode]bool{from: true}, []*commitNode{from}
	for len(todo) > 0 {
		c := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		var parents []*commitNode
		for _, id := range c.parents {
			if p := g.commit(id); p != nil {
				parents = append(parents, p)
			}
		}
		for _, p := range visit(c, parents) {
			if !seen[p] {
				seen[p] = true
				todo = append(todo, p)
			}
		}
	}
}

// onlyOthersWrote is whether every commit that brought a line into a file is an ordinary one by someone else.
func (g *gitReader) onlyOthersWrote(head *commitNode, rel, line, id string) bool {
	holds := map[string]bool{"": false}
	has := func(c *commitNode) bool {
		blob := g.at(c, rel)
		hit, ok := holds[blob]
		if !ok {
			_, text, _ := g.object(blob)
			hit = strings.Count("\n"+strings.ReplaceAll(string(text), "\n", "\n\n")+"\n", "\n"+line+"\n") == 1
			holds[blob] = hit
		}
		return hit
	}
	others := has(head)
	g.ancestry(head, func(c *commitNode, parents []*commitNode) []*commitNode {
		if parents = slices.DeleteFunc(parents, func(p *commitNode) bool { return !has(p) }); len(parents) == 0 {
			others = others && len(c.parents) <= 1 && lower(c.email) != id && lower(c.email) != ""
		}
		if !others {
			return nil
		}
		return parents
	})
	return others
}

// soleAuthor is whether id made every commit that changed a file, which was never renamed.
func (g *gitReader) soleAuthor(head *commitNode, rel, id string) bool {
	sole := true
	g.ancestry(head, func(c *commitNode, parents []*commitNode) []*commitNode {
		blob := g.at(c, rel)
		if blob != "" && !slices.ContainsFunc(parents, func(p *commitNode) bool { return g.at(p, rel) == blob }) {
			born := !slices.ContainsFunc(parents, func(p *commitNode) bool { return g.at(p, rel) != "" })
			sole = sole && lower(c.email) == id && !(born && slices.ContainsFunc(parents, func(p *commitNode) bool { return g.drops(p.tree, c.tree) }))
		}
		if !sole {
			return nil
		}
		return parents
	})
	return sole
}
