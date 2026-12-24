package convert

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Tally counts one kind of old text by how well it became a fact.
type Tally struct{ Clean, Inferred, Unread int }

func (t *Tally) count(clean, inferred bool) {
	switch {
	case clean:
		t.Clean++
	case inferred:
		t.Inferred++
	default:
		t.Unread++
	}
}

// Report is what a conversion did, or would do.
type Report struct {
	Streams, Skipped, Briefs int
	Tables                   map[string]*Tally          // checks, rows, runs, ...
	Problems                 map[string]map[fact.ID]int // class → brief or document → how often
	Rulings                  map[string][]fact.ID       // question → briefs only a person can settle

	Declared                int            // checks that now say what they cannot do without
	Unknown                 map[string]int // what stands after ../ in a command and is no repository known here
	Beside                  string         // the neighbours that were looked into
	Rewritten, Added, Stuck int
	Tags                    map[string]int // on rewritten checks, that this format does not know
	Edits                   []string       // what a rewritten check needs the text of its brief to say
	Left                    []string       // rewritten checks that do not fit, each with why

	why map[string][]string // brief path → "class: detail" lines
}

func newReport(t *tree.Tree) *Report {
	r := &Report{Tables: map[string]*Tally{}, Problems: map[string]map[fact.ID]int{}, Rulings: map[string][]fact.ID{}, Unknown: map[string]int{}, Tags: map[string]int{}, why: map[string][]string{}}
	for _, g := range t.Gaps {
		r.why[g.Path] = append(r.why[g.Path], g.Why)
	}
	return r
}

func (r *Report) tally(k string) *Tally {
	if r.Tables[k] == nil {
		r.Tables[k] = &Tally{}
	}
	return r.Tables[k]
}

func (r *Report) problem(class string, id fact.ID) {
	if r.Problems[class] == nil {
		r.Problems[class] = map[fact.ID]int{}
	}
	r.Problems[class][id]++
}

func (r *Report) add(c change) {
	r.Streams++
	for _, b := range c.stream.Briefs {
		r.Briefs++
		for _, k := range b.Checks {
			r.tally("checks with a typed matcher").count(len(k.Expect) > 0, false)
			r.tally("checks with a command").count(k.Run != "", false)
		}
		for _, e := range b.Events {
			r.tally(string(e.Kind)+" events").count(e.Basis == fact.Imported, true)
			if e.Kind != fact.KRun {
				continue
			}
			r.tally("run verdicts").count(e.Run.Verdict != fact.Unknown, false)
			for _, x := range e.Run.Checks {
				r.tally("run rows, result").count(x.Result != fact.Unknown, false)
				r.tally("run rows, bound to the current check").count(x.Hash != "", false)
			}
		}
		if b.Meta["files"] == nil {
			paths, prob := legacy.Files(c.source[b.ID])
			if len(paths)+len(prob) > 0 {
				r.tally("briefs with a files: label").count(len(prob) == 0, len(paths) > 0)
				r.tally("files: entries").Clean += len(paths)
				r.tally("files: entries").Unread += len(prob)
			}
		}
		had := map[string]bool{}
		for _, w := range r.why[b.Path] {
			class, _, ok := strings.Cut(w, ": ")
			if !ok || strings.Contains(class, " ") {
				continue
			}
			had[class] = true
			r.problem(class, b.ID)
		}
		for _, q := range questions {
			if q.holds(b, had) {
				r.Rulings[q.name] = append(r.Rulings[q.name], b.ID)
				break
			}
		}
	}
}

// questions are the ways a history can be truly ambiguous, most serious first. A brief is
// listed under the first that holds, so a person rules on each once.
var questions = []struct {
	name  string
	holds func(b *tree.Brief, had map[string]bool) bool
}{
	{"Signed off, but its last run says fail or held: does the sign-off stand?", func(b *tree.Brief, _ map[string]bool) bool {
		return passed(b) && b.State.LastRun != nil && b.State.LastRun.Run.Verdict > fact.Pass
	}},
	{"Signed off, but no run on record passed: what was it signed off on?", func(b *tree.Brief, _ map[string]bool) bool {
		return passed(b) && !slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KRun && e.Run.Verdict == fact.Pass })
	}},
	{"The Evidence and the outcome record disagree on whether a check or run passed: which one is right?", func(b *tree.Brief, had map[string]bool) bool {
		return b.State.Status == fact.Implemented && had["outcome-disagrees"]
	}},
	{"One PASS stands over several runs: which run did it judge?", func(b *tree.Brief, had map[string]bool) bool {
		return b.State.Status.Rank() >= 2 && had["verdict-over-several-runs"]
	}},
	{"A run has no date, so its place in the history is a guess: when was it?", func(b *tree.Brief, had map[string]bool) bool {
		return b.State.Status.Rank() >= 2 && had["run-undated"]
	}},
	{"The last run has no verdict and rows whose result is prose: did it pass?", func(b *tree.Brief, _ map[string]bool) bool {
		r := b.State.LastRun
		return b.State.Status == fact.Implemented && r != nil && r.Run.Verdict == fact.Unknown
	}},
	{"A board stamp is not a date and a name: who verified or reviewed it?", func(_ *tree.Brief, had map[string]bool) bool {
		return had["verified-cell"] || had["reviewed-cell"]
	}},
}

func passed(b *tree.Brief) bool { return b.State.Status.Rank() >= fact.Verified.Rank() }

// String is the report for a person.
func (r *Report) String() string {
	var w strings.Builder
	fmt.Fprintf(&w, "%d streams, %d briefs to convert; %d streams already converted.\n\n", r.Streams, r.Briefs, r.Skipped)
	w.WriteString("| What | Read cleanly | In part or inferred | Not read |\n|---|---|---|---|\n")
	for _, k := range slices.Sorted(maps.Keys(r.Tables)) {
		t := r.Tables[k]
		fmt.Fprintf(&w, "| %s | %d | %d | %d |\n", k, t.Clean, t.Inferred, t.Unread)
	}
	w.WriteString("\n| Class of text not read as a fact | Times | Files |\n|---|---|---|\n")
	for _, k := range slices.Sorted(maps.Keys(r.Problems)) {
		n := 0
		for _, x := range r.Problems[k] {
			n += x
		}
		fmt.Fprintf(&w, "| %s | %d | %d |\n", k, n, len(r.Problems[k]))
	}
	fmt.Fprintf(&w, "\n%d checks declare a neighbour or a thing they need.\n%s", r.Declared, r.Beside)
	for _, k := range slices.Sorted(maps.Keys(r.Unknown)) {
		fmt.Fprintf(&w, "Left alone: ../%s, in %d checks; no repository of that name is known here.\n", k, r.Unknown[k])
	}
	if r.Rewritten+r.Added+r.Stuck+len(r.Left) > 0 {
		fmt.Fprintf(&w, "\n%d checks rewritten, %d added, %d left because nobody could say what a pass is, %d not applied.\n", r.Rewritten, r.Added, r.Stuck, len(r.Left))
		for _, k := range slices.Sorted(maps.Keys(r.Tags)) {
			fmt.Fprintf(&w, "- left out: the tag %s, on %d checks; the format has no such tag.\n", k, r.Tags[k])
		}
		for _, l := range r.Edits {
			fmt.Fprintf(&w, "- edit by hand: %s\n", l)
		}
		for _, l := range r.Left {
			fmt.Fprintf(&w, "- not applied: %s\n", l)
		}
	}
	w.WriteString("\n" + r.Questions())
	return w.String()
}

// Questions lists the briefs a person has to rule on, by class.
func (r *Report) Questions() string {
	var w strings.Builder
	for _, q := range questions {
		if ids := r.Rulings[q.name]; len(ids) > 0 {
			fmt.Fprintf(&w, "## %s (%d)\n\n", q.name, len(ids))
			for _, id := range ids {
				fmt.Fprintf(&w, "- %s\n", id)
			}
			w.WriteString("\n")
		}
	}
	return w.String()
}
