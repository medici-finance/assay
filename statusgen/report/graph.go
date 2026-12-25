package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func graph(x *Q) Obj {
	nodes, edges := []Obj{}, []Obj{}
	issues := map[string]bool{}
	node := func(id, kind, label string) {
		nodes = append(nodes, Obj{{"kind", "node"}, {"id", id}, {"type", kind}, {"label", label}})
	}
	edge := func(kind, from, to string) {
		edges = append(edges, Obj{{"kind", "edge"}, {"type", kind}, {"from", from}, {"to", to}})
	}
	about := func(from string, refs []string) {
		for _, i := range refs {
			if number(i) {
				i = "#" + i
			}
			issues[i] = true
			edge("issues", from, i)
		}
	}
	entry := map[string]bool{}
	for _, e := range slices.Concat(x.Findings, x.Intake) {
		entry[e.ID] = true
	}
	for _, s := range x.Streams {
		if s.Archived {
			continue
		}
		node(s.Name, "stream", s.Title)
		about(s.Name, s.Issues)
	}
	for _, b := range x.board() {
		if b.Issue {
			continue // the issue itself is a node where a stream or a brief names it
		}
		id := string(b.ID)
		about(id, b.Issues)
		if b.Question > 0 {
			about(id, []string{strconv.Itoa(b.Question)})
		}
		node(id, "brief", b.Title)
		edge("contains", b.ID.Stream(), id)
		var sources []string // register entries named anywhere in a source; a document is not a node
		for _, word := range strings.FieldsFunc(strings.Join(b.Sources, " "), func(r rune) bool { return !slug("x"+string(r)) || r == '/' }) {
			if entry[word] && !slices.Contains(sources, word) {
				sources = append(sources, word)
			}
		}
		for _, e := range []struct {
			kind string
			to   []string
		}{{"depends", b.Depends}, {"unblocks", b.Unblocks}, {"sources", sources}} {
			for _, to := range e.to {
				edge(e.kind, id, to)
			}
		}
	}
	for _, f := range x.Findings {
		node(f.ID, "finding", f.Title)
		for _, a := range f.Affects {
			edge("affects", f.ID, a)
		}
	}
	for _, i := range x.Intake {
		node(i.ID, "intake", i.Title)
	}
	for i := range issues {
		node(i, "issue", "")
	}
	slices.SortStableFunc(nodes, func(a, b Obj) int { return strings.Compare(a.Get("id").(string), b.Get("id").(string)) })
	return Obj{{"nodes", nodes}, {"edges", edges}}
}

// graphText is one JSON object per line, nodes first, or a drawing for Graphviz.
func graphText(q *Q, o Obj) string {
	if q.Dot {
		return graphDot(o)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	for _, key := range []string{"nodes", "edges"} {
		for _, l := range o.Get(key).([]Obj) {
			if err := enc.Encode(l); err != nil {
				panic(err) // strings only
			}
		}
	}
	return b.String()
}

// shapes tell the kinds of nodes apart in a drawing. The rest are boxes.
var shapes = map[string]string{"stream": "box3d", "finding": "octagon", "intake": "note", "issue": "ellipse"}

func graphDot(o Obj) string {
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ")
	get := func(l Obj, key string) string { return quote.Replace(l.Get(key).(string)) }
	b := &strings.Builder{}
	b.WriteString("digraph assay {\n  rankdir=LR;\n  node [fontsize=10];\n")
	for _, n := range o.Get("nodes").([]Obj) {
		id, kind := get(n, "id"), get(n, "type")
		fmt.Fprintf(b, "  \"%s\" [type=%s shape=%s label=\"%s\"];\n", id, kind, cmp.Or(shapes[kind], "box"), cmp.Or(get(n, "label"), id))
	}
	for _, e := range o.Get("edges").([]Obj) {
		fmt.Fprintf(b, "  \"%s\" -> \"%s\" [label=\"%s\"];\n", get(e, "from"), get(e, "to"), get(e, "type"))
	}
	return b.String() + "}"
}
