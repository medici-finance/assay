package record

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var columns = []string{"#", "Brief", "Wave", "Effort", "Status", "Verified", "Reviewed"}

// dropped columns are said elsewhere now.
var dropped = []string{"Gate"}

// marks are the lines around a generated region.
func marks(name string) (begin, end string) {
	return "<!-- statusgen:" + name + ":begin -->", "<!-- statusgen:" + name + ":end -->"
}

// Readme renders the brief table of a stream README and leaves the rest as it is. lost holds,
// by brief number, each old row that says something the new row does not.
func Readme(raw string, s *tree.Stream) (next string, lost map[string]string, err error) {
	return readme(raw, s, func(b *tree.Brief, _ []string) []string {
		return []string{string(b.State.Status), pipe(verified(b.State, b.Events)), pipe(reviewed(b.State))}
	})
}

// readme takes the last three cells of each row from state, which is told what they say now.
func readme(raw string, s *tree.Stream, state func(b *tree.Brief, was []string) []string) (string, map[string]string, error) {
	from, to, marked := board(raw)
	if from < 0 {
		if len(s.Briefs) == 0 {
			return raw, nil, nil
		}
		return "", nil, errors.New("the README has no brief table to replace; add one between the statusgen:briefs markers")
	}
	eol := "\n"
	if strings.Contains(raw[from:to], "\r\n") {
		eol = "\r\n"
	}
	head, was := rows(raw[from:to])
	col := func(name string) int {
		return slices.IndexFunc(head, func(h string) bool { return strings.EqualFold(h, name) })
	}
	names := slices.Clone(columns)
	for _, h := range head {
		if known := func(c string) bool { return strings.EqualFold(c, h) }; h != "" && !slices.ContainsFunc(names, known) && !slices.ContainsFunc(dropped, known) {
			names = append(names, h)
		}
	}
	rule := "|---|-------|------|--------|--------|----------|----------|"
	for _, x := range names[len(columns):] {
		rule += strings.Repeat("-", len([]rune(x))+2) + "|"
	}
	out := []string{"| " + strings.Join(names, " | ") + " |", rule}
	lost := map[string]string{}
	briefs := slices.Clone(s.Briefs)
	slices.SortStableFunc(briefs, func(a, b *tree.Brief) int { return cmp.Compare(a.ID.Num(), b.ID.Num()) })
	for _, b := range briefs {
		if b.Placeholder || b.Path == "" {
			continue
		}
		num := b.ID.Num()
		prev, old := make([]string, len(names)), was[num]
		for i, n := range names {
			if j := col(n); j >= 0 && old != nil {
				prev[i] = old[j]
			}
		}
		row := slices.Concat([]string{num, "[" + pipe(b.Title) + "](" + path.Base(b.Path) + ")", fmt.Sprint(b.Wave), b.Effort}, state(b, prev[4:7]), prev[len(columns):])
		for i := 4; i < len(row); i++ {
			row[i] = cmp.Or(row[i], "—")
			if i < len(columns) && prev[i] != "" && prev[i] != row[i] {
				lost[num] = "| " + strings.Join(head, " | ") + " |\n| " + strings.Join(old, " | ") + " |\n"
			}
		}
		out = append(out, "| "+strings.Join(row, " | ")+" |")
	}
	table := strings.Join(out, eol) + eol
	if marked {
		return raw[:from] + eol + table + raw[to:], lost, nil
	}
	begin, end := marks("briefs")
	return raw[:from] + begin + eol + table + end + eol + raw[to:], lost, nil
}

// board is the text between the briefs markers, or else the first table with a Brief and a
// Status column.
func board(raw string) (from, to int, marked bool) {
	if from, to, ok := between(raw, "briefs"); ok {
		return from, to, true
	}
	from = -1
	for at := 0; at < len(raw); {
		l, _, _ := strings.Cut(raw[at:], "\n")
		next := min(at+len(l)+1, len(raw))
		if from >= 0 && !isRow(l) {
			return from, at, false
		}
		if from < 0 && isRow(l) {
			if c := cells(strings.ToLower(l)); slices.Contains(c, "brief") && slices.Contains(c, "status") {
				from = at
			}
		}
		at = next
	}
	return from, len(raw), false
}

// between finds a generated region: what stands between its marks.
func between(raw, name string) (from, to int, ok bool) {
	begin, end := marks(name)
	if from = strings.Index(raw, begin); from < 0 {
		return -1, -1, false
	}
	from += len(begin)
	to = from + strings.Index(raw[from:], end)
	return from, to, to >= from
}

// rows reads a table: its header and, by the number in the # column, the rows of its width.
func rows(table string) (head []string, byNum map[string][]string) {
	byNum = map[string][]string{}
	key := -1
	for l := range strings.Lines(table) {
		if !isRow(l) {
			continue
		}
		c := cells(l)
		if head == nil {
			head, key = c, slices.Index(c, "#")
		} else if key >= 0 && len(c) == len(head) && strings.Trim(c[key], "-: ") != "" {
			byNum[c[key]] = c
		}
	}
	return head, byNum
}

func isRow(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "|") }

func cells(l string) []string {
	var out []string
	for _, c := range bounds(l) {
		out = append(out, strings.TrimSpace(l[c[0]:c[1]]))
	}
	return out
}

// bounds is where each cell of a table line stands, spaces and all. `\|` is content.
func bounds(l string) (out [][2]int) {
	from := strings.IndexByte(l, '|') + 1
	for i := from; i < len(l); i++ {
		if l[i] == '\\' && i+1 < len(l) && l[i+1] == '|' {
			i++
		} else if l[i] == '|' {
			out = append(out, [2]int{from, i})
			from = i + 1
		}
	}
	if strings.TrimSpace(l[from:]) != "" {
		out = append(out, [2]int{from, len(l)})
	}
	return out
}

func pipe(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, `\|`, "|"), "|", `\|`), "\n", " ")
}

// Cells are the Verified and Reviewed cells of a brief: as typed, or as its records give them.
func Cells(b *tree.Brief) (string, string) {
	if b.Legacy != nil {
		return b.Legacy.Verified, b.Legacy.Reviewed
	}
	return verified(b.State, b.Events), reviewed(b.State)
}

// verified shows the run it rests on, once the brief has reached that state.
func verified(s fact.State, events []fact.Event) string {
	if s.Status.Rank() < fact.Verified.Rank() {
		return ""
	}
	if e := Proof(events); e != nil {
		return stamp(*e, dispatchedAs(*e))
	}
	return ""
}

// Proof is the run that the last change to verified names. One from before changes named theirs
// rests on the last pass.
func Proof(events []fact.Event) *fact.Event {
	name, last := "", (*fact.Event)(nil)
	for i := range events {
		if e := &events[i]; e.State != nil && e.State.To == fact.Verified {
			name = e.State.Run
		} else if e.Kind == fact.KRun && e.Run.Verdict == fact.Pass {
			last = e
		}
	}
	if name == "" {
		return last
	}
	if i := slices.IndexFunc(events, func(e fact.Event) bool { return e.Kind == fact.KRun && e.FileName() == name }); i >= 0 {
		return &events[i]
	}
	return nil
}

// reviewed shows the last review, or else the comment that approved the delivery.
func reviewed(s fact.State) string {
	if e := s.Review; e != nil && e.Approval != nil && e.Approval.Issue > 0 {
		return fmt.Sprintf("%s %s (approved PR #%d @ %s)", e.At.Format(time.DateOnly), who(e.By, ""), e.Approval.Issue, e.Commit)
	} else if e != nil {
		return stamp(*e, "")
	}
	for _, e := range slices.Backward(s.Approvals) {
		if a := e.Approval; a.Scope == "delivery" && a.Verdict == fact.Pass && s.Status == fact.Done {
			return fmt.Sprintf("%s approved in #%d", e.At.Format(time.DateOnly), a.Issue)
		}
	}
	return ""
}

// dispatchedAs: nobody can show which model ran, only as what the runner was started, and by whom.
func dispatchedAs(e fact.Event) string {
	s := e.Run.Model
	if e.Basis != fact.Recorded || s == "" {
		return s
	}
	if s = "dispatched as " + s; e.Run.Dispatcher != "" {
		s += " by " + e.Run.Dispatcher
	}
	return s
}

func stamp(e fact.Event, model string) string {
	s := e.At.Format(time.DateOnly) + " " + who(e.By, model)
	if e.Commit != "" {
		s += " @ " + short(e.Commit)
	}
	if e.By.Login != "" && model != "" {
		s += " (" + model + ")"
	}
	return strings.TrimSpace(s + " " + e.Note)
}

// short is a commit as the board shows it.
func short(commit string) string {
	if len(commit) == 40 {
		return commit[:12]
	}
	return commit
}

func who(a fact.Actor, model string) string {
	switch {
	case a.Login != "":
		return a.Login
	case a.Kind == "human":
		return "human:" + a.For
	case model != "":
		return model + "-verifier"
	}
	return "unknown"
}
