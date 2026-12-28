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
	Tags                    map[string]int      // on rewritten checks, that this format does not know
	Unread                  int                 // rewritten or added, and no review names them
	Edits                   []string            // what a rewritten check needs the text of its brief to say
	Answers, Elsewhere      int                 // answers written down, and those about another repository
	Edited                  []string            // the edits that were made
	Linked                  []string            // the links to a person's ruling that were added
	Asked                   []string            // the briefs that got an issue on which a person can answer
	Decided                 map[int][]string    // what was changed on a decision of the owner, by its number
	Repaired                map[string][]string // the repaired checks, by what was wrong
	Renamed                 []string            // checks that take the delivery from the runner now
	Left                    []string            // rewritten checks that do not fit, each with why
	Settled                 []string            // entries that the brief no longer needs

	Withdrawn  Withdrawn
	Versioned  int             // briefs that said no version and say 1 now
	Revised    map[fact.ID]int // those that said a later one once, which nobody but a person can settle
	Altered    []Altered
	Earlier    []string            // the briefs whose page was somewhere else when their work landed
	Delivered  []string            // deliveries that history alone does not tie to their brief
	Accepted   map[string][]string // changed checks that the merge approves, by what the owner answered, "" where he had no need to
	Fates      []Fate              // what became of the entries of the lists
	Next       []string            // what waits for the next verification of a verified brief
	Unplanted  []string            // checks that no longer ask for the planted fault their words name
	Words      []string            // checks of delivered briefs that ask for a planted fault in words alone
	WordsLater []string            // the same, of briefs that are not delivered
	Dropped    []string            // checks that nobody has to do any more
	Waiting    []string            // checks that no run answers until a builder has mended them
	Replaced   []string            // entries of which a later list has another version
	entries    []entry
	readings   []Reading
	inWords    func() // to be called once the checks are what is written

	earlier map[fact.ID]*fact.Earlier
	why     map[string][]string // brief path → "class: detail" lines
}

func newReport(t *tree.Tree) *Report {
	r := &Report{earlier: map[fact.ID]*fact.Earlier{}, Accepted: map[string][]string{}, Tables: map[string]*Tally{}, Problems: map[string]map[fact.ID]int{}, Rulings: map[string][]fact.ID{}, Unknown: map[string]int{}, Tags: map[string]int{}, Decided: map[int][]string{}, Repaired: map[string][]string{}, Revised: map[fact.ID]int{}, why: map[string][]string{}}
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
	{"Signed off, but no run on record passed: what was it signed off on?", func(b *tree.Brief, _ map[string]bool) bool {
		return passed(b) && !slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KRun && e.Run.Verdict == fact.Pass })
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
	if len(r.Repaired) > 0 {
		w.WriteString("\nChecks that could not show what they say, and were repaired. Whoever merges the conversion takes these too. By what was wrong:\n")
	}
	for _, k := range slices.Sorted(maps.Keys(r.Repaired)) {
		fmt.Fprintf(&w, "\n%s (%d):\n", k, len(r.Repaired[k]))
		for _, l := range r.Repaired[k] {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	if len(r.Decided) > 0 {
		fmt.Fprint(&w, "\nChanged on a decision of the owner:\n")
	}
	for _, n := range slices.Sorted(maps.Keys(r.Decided)) {
		for _, l := range r.Decided[n] {
			fmt.Fprintf(&w, "- decision %d: %s\n", n, l)
		}
	}
	if len(r.Renamed) > 0 {
		fmt.Fprintf(&w, "\n%d open checks take the delivery from the runner now, and have to run again: %s\n", len(r.Renamed), strings.Join(r.Renamed, ", "))
	}
	if r.Versioned > 0 {
		fmt.Fprintf(&w, "\n%d briefs had no version and say version 1 now.\n", r.Versioned)
	}
	for _, id := range slices.Sorted(maps.Keys(r.Revised)) {
		fmt.Fprintf(&w, "\nWrite the version by hand: %s has none, and its history says %d.\n", id, r.Revised[id])
	}
	if gone := r.Withdrawn; gone.Rows > 0 {
		fmt.Fprintf(&w, "\n%d rows of %d briefs that said fail or held were taken out of an evidence table or changed. %d of them were put back, because somebody else did it and an older pass would have counted again; a new run or a person settles each:\n", gone.Rows, gone.Briefs, len(gone.Named))
		for _, l := range gone.Named {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	if look := r.Withdrawn.Look; len(look) > 0 {
		fmt.Fprintf(&w, "\n%d fails or held results were taken away in a way that only a person can follow:\n", len(look))
		for _, l := range look {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	if len(r.Delivered) > 0 {
		fmt.Fprintf(&w, "\n%d deliveries were taken from a list that a second reader let through:\n", len(r.Delivered))
		for _, l := range r.Delivered {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	if len(r.Earlier) > 0 {
		fmt.Fprintf(&w, "\nThe work of %d briefs landed when their page was somewhere else. Whoever merges the conversion takes the checks of that page for the ones the work found. That its commit is older than the work and no part of it is the word of the reader, who looked at the forge; of another repository, and of a squash, nothing here checks that:\n", len(r.Earlier))
		for _, l := range r.Earlier {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	merge, compared, lost := 0, 0, []Altered{}
	for _, a := range r.Altered {
		switch {
		case a.Approved:
			merge++
		case a.Lost:
			lost = append(lost, a)
		case len(a.compared) > 0 && a.settled():
			compared++
		}
	}
	if all := len(r.Altered) - len(lost); all > 0 {
		fmt.Fprintf(&w, "\n%d open briefs have checks that came with the work or changed after it. Merging the conversion approves those of %d, which have no risk and ask for no person, and those of %d where each was compared. For each of the other %d a person has to read the checks and comment the line given here:\n", all, merge, compared, all-merge-compared)
		for _, a := range r.Altered {
			end := a.Line
			if a.Lost {
				continue
			} else if a.Approved {
				end = "approved by the merge"
			} else if n := len(a.compared); n > 0 && a.settled() {
				end = "each was compared, and is approved by the merge"
			} else if n > 0 {
				end = fmt.Sprintf("%d were compared, and are approved by the merge; for the rest: %s", n, end)
			} else if a.Why != "" {
				end += " (could not be compared: " + a.Why + ")"
			}
			fmt.Fprintf(&w, "- %s: %d came with the work, %d changed after it; %s\n", a.Brief, a.Brought, a.Since, end)
		}
	}
	if len(lost) > 0 {
		fmt.Fprintf(&w, "\n%d open briefs are said to be delivered, and no delivery is on record. Nobody can tell which of their checks came with the work, and no comment changes that. Find the merge that did the work of each:\n", len(lost))
		for _, a := range lost {
			fmt.Fprintf(&w, "- %s: %s\n", a.Brief, a.Why)
		}
	}
	if len(r.Accepted) > 0 {
		w.WriteString("\nChecks that changed with the work or after it, each compared by a second reader with what stood there before. Whoever merges the conversion approves these, as they are named here, and no others.\n")
	}
	for _, k := range slices.Sorted(maps.Keys(r.Accepted)) {
		fmt.Fprintf(&w, "\n%d %s:\n", len(r.Accepted[k]), map[string]string{"": "are as strict as before or stricter", "accept": "became easier, and the owner accepted each by the answer named",
			"add": "became easier, and the owner accepted each together with the checks named", "restore": "became easier, and the checks named ask again what was lost",
			"disputed": "are as strict as before or stricter, though one reader called them easier; a third one compared them afresh, and the owner was not asked about them",
			"own":      "are of work that the owner delivered himself; an agent that wrote none of it compared them, and that counts with his merge"}[k])
		for _, l := range r.Accepted[k] {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	if slices.ContainsFunc(r.Fates, func(f Fate) bool { return f.Given > 0 }) {
		w.WriteString("\n| Entries of the lists | Given | Found in the converted files | No longer needed | Not applied | Nobody could say |\n|---|---|---|---|---|---|\n")
		for _, f := range r.Fates {
			fmt.Fprintf(&w, "| %s | %d | %d | %d | %d | %d |\n", f.Kind, f.Given, f.Found, f.Settled, f.NotApplied, f.NobodyKnows)
		}
	}
	if len(r.Replaced) > 0 {
		fmt.Fprintf(&w, "\n%d entries were replaced by a later list:\n", len(r.Replaced))
		for _, l := range r.Replaced {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	if len(r.Next) > 0 {
		slices.Sort(r.Next)
		fmt.Fprintf(&w, "\n%d questions wait for the next verification of their brief: it is verified, and its passes stand. Its page names them:\n", len(r.Next))
		for _, l := range r.Next {
			fmt.Fprintf(&w, "- next time: %s\n", l)
		}
	}
	if len(r.Unplanted) > 0 {
		slices.Sort(r.Unplanted)
		fmt.Fprintf(&w, "\n%d checks lost their planted fault. Their words ask that a fault is caught, and nothing in the result asks for a run that fails. Repair the entry, or let it say under \"planted\" where the fault is:\n", len(r.Unplanted))
		for _, l := range r.Unplanted {
			fmt.Fprintf(&w, "- no planted fault: %s\n", l)
		}
	}
	if len(r.Words)+len(r.WordsLater) > 0 {
		fmt.Fprintf(&w, "\n%d checks of delivered briefs, and %d of briefs that are not delivered, speak of a planted fault in words alone: their command shows none, and no list gives them a question about it. Nobody ran them to see it. Of %d a reader found by the text and the command that nothing is missing, and of only %d of these he read the test itself too: of the others nobody can say that their test holds the fault. %d were read by nobody:\n",
			len(r.Words), len(r.WordsLater), r.saying(inFull)+r.saying(byWords), r.saying(inFull), r.saying(unread))
		for _, l := range r.Words {
			fmt.Fprintf(&w, "- in words, delivered: %s\n", l)
		}
		for _, l := range r.WordsLater {
			fmt.Fprintf(&w, "- in words, not delivered: %s\n", l)
		}
	}
	if len(r.Dropped) > 0 {
		fmt.Fprintf(&w, "\n%d checks were withdrawn. The page of each brief says why:\n", len(r.Dropped))
		for _, l := range r.Dropped {
			fmt.Fprintf(&w, "- %s\n", l)
		}
	}
	if len(r.Waiting) > 0 {
		fmt.Fprintf(&w, "\n%d checks wait for a builder. No pass of them counts, and nothing runs them, until what they wait for is taken off:\n", len(r.Waiting))
		for _, l := range r.Waiting {
			fmt.Fprintf(&w, "- waits: %s\n", l)
		}
	}
	for _, l := range r.Linked {
		fmt.Fprintf(&w, "\nA ruling was linked, which the gate still has to read: %s\n", l)
	}
	for _, l := range r.Asked {
		fmt.Fprintf(&w, "\n%s now, so that a person can answer there.\n", l)
	}
	if r.Answers+r.Elsewhere > 0 {
		fmt.Fprintf(&w, "\n%d answers to questions written down; %d are about another repository.\n", r.Answers, r.Elsewhere)
	}
	if r.Rewritten+r.Added+len(r.Dropped)+r.Stuck+len(r.Left)+len(r.Settled) > 0 {
		fmt.Fprintf(&w, "\n%d checks rewritten, %d added, %d left because nobody could say what a pass is, %d not applied.\n", r.Rewritten, r.Added, r.Stuck, len(r.Left))
		if r.Unread > 0 {
			fmt.Fprintf(&w, "- no review names %d of the rewritten and added ones: give it as --checks LIST=REVIEW.\n", r.Unread)
		}
		for _, k := range slices.Sorted(maps.Keys(r.Tags)) {
			fmt.Fprintf(&w, "- left out: the tag %s, on %d checks; the format has no such tag.\n", k, r.Tags[k])
		}
		for _, l := range r.Edits {
			fmt.Fprintf(&w, "- edit by hand: %s\n", l)
		}
		for _, l := range r.Edited {
			fmt.Fprintf(&w, "- edited: %s\n", l)
		}
		for _, l := range r.Left {
			fmt.Fprintf(&w, "- not applied: %s\n", l)
		}
		for _, l := range r.Settled {
			fmt.Fprintf(&w, "- no longer needed: %s\n", l)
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

// saying counts the checks with a planted fault in words of which the report says this.
func (r *Report) saying(what string) (n int) {
	for _, l := range slices.Concat(r.Words, r.WordsLater) {
		if strings.Contains(l, ": "+what) {
			n++
		}
	}
	return n
}
