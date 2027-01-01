package board

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
)

// register describes one generated view of a folder of entries.
type register struct {
	title, intro string
	entries      func(*tree.Tree) []tree.Record
	first        func(tree.Record) bool // entries that go under firstHeading
	firstHeading string
	fields       []field
}

// field is one line under an entry; an empty value leaves the line out.
type field struct {
	name  string
	value func(tree.Record) string
}

func named(name, key string) field {
	return field{name, func(r tree.Record) string { return text(r.Fields[key]) }}
}

const viewNotice = "Generated on main from the files under `docs/streams/%s/`; edit those, not this. To withdraw an\nentry change its status; never delete the file.\n"

var findingsView = register{
	title: "Findings",
	intro: "Knowledge that changes existing briefs. A brief named under Affects is held out of Next up until\nthe finding says `Resolved: yes`.\n\n" + fmt.Sprintf(viewNotice, "findings"),
	entries: func(t *tree.Tree) []tree.Record {
		return t.Reg.Findings
	},
	fields: []field{
		{"Affects", func(r tree.Record) string { return strings.Join(r.Affects, ", ") }},
		named("Ack", "ack"),
		{"Resolved", func(r tree.Record) string {
			if resolved(r) {
				return "yes"
			}
			return "no"
		}},
		named("Parked-until", "parked-until"), named("Parked-by", "parked-by"), named("Parked-reason", "parked-reason"),
	},
}

var intakeView = register{
	title:   "Intake",
	intro:   "Ideas that are neither rejected nor scoped into a stream. An idea becomes work only as a stream\nor a brief.\n\n" + fmt.Sprintf(viewNotice, "intake"),
	entries: func(t *tree.Tree) []tree.Record { return t.Reg.Intake },
	first:   func(r tree.Record) bool { return r.Status == "decision-needed" }, firstHeading: "Decision queue — waiting on a human",
	fields: []field{{"Disposition", disposition}},
}

func disposition(r tree.Record) string {
	f := func(k string) string { return text(r.Fields[k]) }
	with := func(sep, v string) string {
		if v == "" {
			return r.Status
		}
		return r.Status + sep + v
	}
	switch r.Status {
	case "":
		return "new"
	case "scoped":
		return with(" → ", f("scoped-to"))
	case "rejected":
		return with(" — ", f("why"))
	case "decision-needed":
		return with(" → issue #", strings.TrimPrefix(f("decision-issue"), "#"))
	}
	return r.Status
}

// Findings renders docs/streams/FINDINGS.md, or "" when the register has no entries.
func Findings(t *tree.Tree) string { return findingsView.render(t) }

// IntakeView renders docs/streams/INTAKE.md, or "" when the register has no entries.
func IntakeView(t *tree.Tree) string { return intakeView.render(t) }

func (v register) render(t *tree.Tree) string {
	entries := slices.DeleteFunc(slices.Clone(v.entries(t)), func(r tree.Record) bool {
		return path.Base(r.Path) == strings.ToUpper(v.title)+".md" // kept by hand on the page itself
	})
	if len(entries) == 0 {
		return ""
	}
	slices.SortStableFunc(entries, func(a, b tree.Record) int {
		if c := strings.Compare(dateOf(a), dateOf(b)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	w := &md{}
	w.heading(1, "%s", v.title)
	w.WriteString(v.intro + "\n")
	level := 2
	if v.first != nil && slices.ContainsFunc(entries, v.first) {
		w.heading(2, "%s", v.firstHeading)
		for _, r := range entries {
			if v.first(r) {
				v.entry(w, level+1, r)
			}
		}
	}
	for _, r := range entries {
		if v.first == nil || !v.first(r) {
			v.entry(w, level, r)
		}
	}
	return w.String()
}

func (v register) entry(w *md, level int, r tree.Record) {
	w.heading(level, "%s — %s — %s", r.ID, dateOf(r), r.Title)
	if body := strings.TrimSpace(r.Body); body != "" {
		w.WriteString(rebase(body, path.Dir(strings.TrimPrefix(r.Path, "docs/streams/"))) + "\n\n")
	}
	for _, f := range v.fields {
		if s := f.value(r); s != "" {
			w.put("%s: %s\n", f.name, s)
		}
	}
	w.WriteString("\n")
}

// rebase makes the relative links of a file in dir work from one level of folders up.
func rebase(body, dir string) string {
	lines := strings.Split(body, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if !fenced && strings.Contains(line, "](") {
			lines[i] = rebaseLine(line, dir)
		}
	}
	return strings.Join(lines, "\n")
}

func rebaseLine(line, dir string) string {
	var out strings.Builder
	for {
		before, after, ok := strings.Cut(line, "](")
		out.WriteString(before)
		if !ok {
			return out.String()
		}
		out.WriteString("](")
		n := strings.IndexAny(after, ") ")
		if n < 0 {
			out.WriteString(after)
			return out.String()
		}
		out.WriteString(rebaseLink(after[:n], dir))
		line = after[n:]
	}
}

func rebaseLink(to, dir string) string {
	if to == "" || to[0] == '#' || to[0] == '/' || strings.HasPrefix(to, "mailto:") || strings.Contains(to, "://") {
		return to
	}
	file, anchor, ok := strings.Cut(to, "#")
	if ok {
		anchor = "#" + anchor
	}
	return path.Join(dir, file) + anchor
}
