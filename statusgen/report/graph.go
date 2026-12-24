package report

import (
	"encoding/json"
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

// graphText is one JSON object per line, nodes first.
func graphText(_ *Q, o Obj) string {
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
