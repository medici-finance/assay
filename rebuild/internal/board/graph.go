package board

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var registerTokenRe = regexp.MustCompile(`[FI]-[a-z0-9][a-z0-9-]*`)

type graphNode struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label,omitempty"`
}

type graphLink struct {
	Kind string `json:"kind"`
	Type string `json:"type"`
	From string `json:"from"`
	To   string `json:"to"`
}

// graph is the streams, briefs, register entries and issues of a tree, and what names what.
type graph struct {
	nodes map[string]*graphNode
	links map[graphLink]bool
}

func (g *graph) node(id, kind, label string) {
	if n := g.nodes[id]; n == nil && id != "" {
		g.nodes[id] = &graphNode{"node", id, kind, label}
	} else if n != nil && n.Label == "" {
		n.Label = label
	}
}

func (g *graph) link(kind, from, to string) {
	if g.nodes[from] != nil && g.nodes[to] != nil {
		g.links[graphLink{"edge", kind, from, to}] = true
	}
}

func (g *graph) issue(from, number string) {
	g.node("#"+number, "issue", "")
	g.link("issues", from, "#"+number)
}

// graphShapes are the node kinds in the order they are listed, and their shapes in a drawing.
var graphShapes = [][2]string{{"stream", "box3d"}, {"brief", "box"}, {"finding", "octagon"}, {"intake", "note"}, {"issue", "ellipse"}}

func (v *View) graph() (*graph, error) {
	if err := v.open(false); err != nil {
		return nil, err
	}
	intake, err := v.anyIntake()
	if err != nil {
		return nil, err
	}
	g := &graph{map[string]*graphNode{}, map[graphLink]bool{}}
	for _, s := range v.streams {
		g.node(s.Name, "stream", s.Name)
		for _, b := range s.Briefs {
			g.node(s.Name+"/"+b.Num, "brief", b.Title)
		}
	}
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			g.link("contains", s.Name, s.Name+"/"+b.Num)
		}
		for _, n := range s.Issues {
			g.issue(s.Name, fmt.Sprint(n))
		}
	}
	register := map[string]bool{}
	for _, f := range v.findings {
		g.node(f.ID, "finding", f.Title)
		register[f.ID] = true
	}
	for _, e := range intake {
		g.node(e.ID, "intake", e.Title)
		register[e.ID] = true
		if e.DecisionIssue != "" {
			g.issue(e.ID, strings.TrimPrefix(strings.TrimSpace(e.DecisionIssue), "#"))
		}
	}
	for _, f := range v.findings {
		for _, a := range f.Affects {
			at, kind := strings.TrimSpace(a), "stream"
			if stream, num, ok := strings.Cut(at, "/"); ok {
				at, kind = stream+"/"+strings.TrimPrefix(num, "brief-"), "brief"
			}
			if n := g.nodes[at]; n != nil && n.Type == kind {
				g.link("affects", f.ID, at)
			}
		}
	}
	for c := range v.cards(v.streams) {
		num, ok := briefNum(c.File.Path)
		from := filepath.Base(c.Stream.Dir) + "/" + num
		if n := g.nodes[from]; !ok || n == nil || n.Type != "brief" {
			continue
		}
		for _, to := range c.File.Depends {
			g.link("depends", from, to)
		}
		for _, to := range c.File.Unblocks {
			g.link("unblocks", from, to)
		}
		for _, source := range c.File.Sources {
			for _, id := range registerTokenRe.FindAllString(source, -1) {
				if register[id] {
					g.link("sources", from, id)
				}
			}
		}
		for _, n := range c.File.Issues {
			g.issue(from, fmt.Sprint(n))
		}
		if n := c.File.DecisionIssue; n != 0 {
			g.issue(from, fmt.Sprint(n))
		}
	}
	return g, nil
}

// Graph prints the tree as a drawing for dot, or as one JSON object a line.
func (v *View) Graph(format string) int {
	g, err := v.graph()
	if err != nil {
		return failed(1, fmt.Errorf("--graph: %w", err))
	}
	var nodes []*graphNode
	for _, shape := range graphShapes {
		at := len(nodes)
		for _, n := range g.nodes {
			if n.Type == shape[0] {
				nodes = append(nodes, n)
			}
		}
		slices.SortFunc(nodes[at:], func(a, b *graphNode) int { return strings.Compare(a.ID, b.ID) })
	}
	var links []graphLink
	for l := range g.links {
		links = append(links, l)
	}
	slices.SortFunc(links, func(a, b graphLink) int {
		return cmp.Or(strings.Compare(a.Type, b.Type), strings.Compare(a.From, b.From), strings.Compare(a.To, b.To))
	})
	switch format {
	case "jsonl":
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		for _, n := range nodes {
			err = cmp.Or(err, enc.Encode(n))
		}
		for _, l := range links {
			err = cmp.Or(err, enc.Encode(l))
		}
	case "dot":
		quote := func(s string) string {
			return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ").Replace(s) + `"`
		}
		p := &page{}
		p.line("digraph assay {\n  rankdir=LR;\n  node [fontsize=10];")
		for _, n := range nodes {
			shape := graphShapes[slices.IndexFunc(graphShapes, func(s [2]string) bool { return s[0] == n.Type })][1]
			p.line("  %s [type=%s shape=%s label=%s];", quote(n.ID), n.Type, shape, quote(cmp.Or(n.Label, n.ID)))
		}
		for _, l := range links {
			p.line("  %s -> %s [label=%s];", quote(l.From), quote(l.To), quote(l.Type))
		}
		p.line("}")
		_, err = os.Stdout.WriteString(p.String())
	default:
		fmt.Fprintf(os.Stderr, "statusgen: --graph wants \"dot\" or \"jsonl\", got %q\n", format)
		return 2
	}
	if err != nil {
		return failed(1, fmt.Errorf("--graph: %w", err))
	}
	return 0
}

// Launch prints whether everything the target brief rests on is finished.
func (v *View) Launch(target string) int {
	if err := v.open(true); err != nil {
		return failed(1, err)
	}
	if v.ownBrief(target) == nil {
		return failed(1, fmt.Errorf("target %q not found in any stream", target))
	}
	seen := map[string]bool{target: true}
	var deps []string
	for todo := v.ownBrief(target).Depends; len(todo) > 0; todo = todo[1:] {
		if id := todo[0]; !seen[id] {
			seen[id] = true
			deps = append(deps, id)
			if b := v.ownBrief(id); b != nil {
				todo = append(slices.Clone(todo), b.Depends...)
			}
		}
	}
	slices.Sort(deps)
	p := &page{}
	row := "%-35s %-6s %s"
	p.para("Launch readiness for %s\nReadiness per the board — does not verify deploys happened.", target)
	p.line(row, "DEPENDENCY", "STATUS", "TITLE")
	p.line(row, strings.Repeat("-", 35), strings.Repeat("-", 6), strings.Repeat("-", 50))
	var open []string
	for _, id := range deps {
		mark, status, title := "❓", "unknown", "(unresolved)"
		if b := v.ownBrief(id); b != nil {
			mark, status, title = "❌", b.Status, b.Title
			if settled(status) {
				mark = "✅"
			} else {
				if in(status, "in-progress", "implemented") {
					mark = "⏳"
				}
				if status != "unknown" {
					open = append(open, id)
				} else {
					mark = "❓"
				}
			}
		}
		p.line("%-35s %-2s %-6s %s", id, mark, status, title)
	}
	p.line("\n---")
	switch {
	case len(deps) == 0:
		p.line("READY: no dependencies — nothing blocks the gate.")
	case len(open) == 0:
		p.line("READY: all %d deps done.", len(deps))
	default:
		p.line("BLOCKED: %d of %d deps not done: %s", len(open), len(deps), strings.Join(open, ", "))
	}
	fmt.Print(p.String())
	return 0
}
