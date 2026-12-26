package rules

import (
	"cmp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	records "github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

// generated files have one writer, the board job on main.
var generated = oneOf("STATUS.md")

// generatedEdited: a brief table is generated too, but the rest of its page is not.
func generatedEdited(t *tree.Tree, report emit) {
	if t.Base == nil {
		return
	}
	for _, p := range t.Changed {
		if in(p, generated) {
			onPath(p, report)("edited", "it is generated on main: take it out of this change.")
		}
	}
	for _, s := range t.Streams {
		p := streamFile(s)
		if !s.Native && s.Board != "generated" || !slices.Contains(t.Changed, p) || t.Base.Paths[p] != tree.File {
			continue
		}
		was, err := t.Base.Read(p)
		now, err2 := t.Read(p)
		var lines []string
		if err = cmp.Or(err, err2); err == nil {
			lines, err = records.Edited(string(was), string(now), s)
		}
		switch out := onPath(p, report); {
		case err != nil:
			out("briefs", "nobody can tell whether this change edits its generated brief table: %v.", err)
		case len(lines) > 0:
			out("briefs", "its brief table is generated, and here it is not what the briefs say: %s. Put it back, and change the brief instead.", strings.Join(lines, ", "))
		}
	}
}

// historyEdited: what was recorded stays recorded. A wrong record is corrected by a later one.
func historyEdited(t *tree.Tree, report emit) {
	if t.Base == nil {
		return
	}
	for id, old := range t.Base.ByID {
		b := t.ByID[id]
		if b == nil {
			b = &tree.Brief{ID: id, Path: old.Path}
		}
		have := make([]string, len(b.Events))
		for i, e := range b.Events {
			have[i] = fact.Digest(e)
		}
		for _, e := range old.Events {
			if e.Basis == fact.Recorded && !slices.Contains(have, fact.Digest(e)) {
				onBrief(b, report)(string(e.Kind)+" "+e.At.Format("2006-01-02T15:04:05Z"), "a recorded %s event was changed or removed: put it back and add a new one.", e.Kind)
			}
		}
	}
}

var freezeRules = []tree.Rule{
	{ID: "generated-edited", Sev: tree.Problem, Doc: "Only the board job writes generated files.", Check: generatedEdited, Change: true},
	{ID: "history-edited", Sev: tree.Problem, Doc: "Recorded events are only ever added to.", Check: historyEdited, Change: true},
}
