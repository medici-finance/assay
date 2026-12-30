package record

// Everything in this file writes the store a stream had before it was converted. It goes when
// package legacy goes.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// markdown plans the edits that say the same events the old way: a state is the cells of a
// README row, and who approved is part of closing. A delivery has no old form of its own; the
// state it earned is all the old board kept. A run is refused.
func (w *Writer) markdown(r *os.Root, b *tree.Brief, events []fact.Event, files []File) ([]File, error) {
	edit := func(p string, f func(string) (string, error)) error {
		i := slices.IndexFunc(files, func(f File) bool { return f.Path == p })
		if i < 0 {
			raw, err := r.ReadFile(p)
			if err != nil {
				return err
			}
			i, files = len(files), append(files, File{Path: p, Text: string(raw), was: string(raw), kind: edited})
		}
		var err error
		files[i].Text, err = f(files[i].Text)
		return err
	}
	history := slices.Clone(b.Events)
	var approved *fact.Event
	for i, e := range events {
		history = append(history, e)
		switch e.Kind {
		case fact.KRun:
			return nil, fmt.Errorf("%s is a table, and only a stream that keeps records takes a run", b.Stream.Path)
		case fact.KApproval, fact.KReview:
			approved = &events[i]
		case fact.KState:
			row := change{num: b.ID.Num(), from: e.State.From, to: e.State.To}
			if row.to == fact.Verified {
				if p := Proof(history); p != nil {
					row.verified = stamp(*p, p.Run.Model)
				}
				if row.verified == "" || strings.Contains(strings.ToLower(row.verified), "human:") {
					return nil, errors.New("the board keeps who verified it, and no passing run on record names a verifier that is not a human")
				}
			}
			if row.to == fact.Done {
				if approved == nil {
					return nil, errors.New("the board keeps who approved it; record the review or the approval with the change to done")
				}
				row.reviewed = approval(*approved, e.At)
				approved = nil
			}
			if err := edit(path.Join(b.Stream.Path, "README.md"), row.apply); err != nil {
				return nil, err
			}
		case fact.KDelivery:
		default:
			return nil, fmt.Errorf("a %s has no place in the markdown store; convert the stream first", e.Kind)
		}
	}
	if approved != nil {
		return nil, errors.New("the markdown store keeps an approval only with the change to done")
	}
	return slices.DeleteFunc(files, func(f File) bool { return f.kind == edited && f.Text == f.was }), nil
}

// reviewer stands in the Reviewed cell for the person who closed the card; the record holds who it was.
const reviewer = "reviewer"

func approval(e fact.Event, at time.Time) string {
	s := at.Format(time.DateOnly) + " "
	if e.Kind == fact.KApproval {
		return s + "human:" + reviewer
	}
	s += who(e.By, "")
	if a := e.Approval; a != nil {
		s += fmt.Sprintf(" (approved PR #%d @ %s)", a.Issue, e.Commit)
	}
	return s
}

// change is one new state of one README row.
type change struct {
	num                string
	from, to           fact.Status
	verified, reviewed string
}

// apply edits the cells of the row and no other byte.
func (c change) apply(raw string) (string, error) {
	at := map[string]int{}
	head := -1
	pos := 0
	for l := range strings.Lines(raw) {
		from := pos
		pos += len(l)
		if !fact.IsRow(l) {
			if head >= 0 {
				break
			}
			continue
		}
		b := fact.CellsAt(l)
		if head < 0 {
			for i, x := range fact.Cells(l) {
				at[strings.ToLower(x)] = i + 1
			}
			if head = len(b); at["#"] == 0 || at["brief"] == 0 || at["status"] == 0 {
				clear(at)
				head = -1
			}
			continue
		}
		cell := func(name string) string {
			if i := at[name]; i > 0 && i <= len(b) {
				return strings.TrimSpace(l[b[i-1][0]:b[i-1][1]])
			}
			return ""
		}
		if cell("#") != c.num {
			continue
		}
		if len(b) != head {
			return "", fmt.Errorf("its README row has %d cells and the header has %d; escape the pipes inside its cells", len(b), head)
		}
		now := fact.Status(strings.ToLower(cell("status")))
		if now == c.to {
			return raw, nil
		}
		if c.from != "" && now != c.from {
			return "", fmt.Errorf("the README says %s by now, not %s; read it again", now, c.from)
		}
		put := map[string]string{"status": string(c.to), "verified": c.verified, "reviewed": c.reviewed}
		if was := cell("reviewed"); c.reviewed != "" && strings.Trim(was, "—–-") != "" {
			if d, _, _ := strings.Cut(was, " "); isDate(d) {
				put["reviewed"] = was + "; accepted " + c.reviewed
			} else {
				put["reviewed"] = c.reviewed + "; prior " + was
			}
		}
		for i := len(b) - 1; i >= 0; i-- {
			for name, v := range put {
				if v == "" || at[name] != i+1 {
					continue
				}
				old := l[b[i][0]:b[i][1]]
				lead := len(old) - len(strings.TrimLeft(old, " "))
				l = l[:b[i][0]+lead] + v + old[len(strings.TrimRight(old, " ")):] + l[b[i][1]:]
			}
		}
		return raw[:from] + l + raw[pos:], nil
	}
	return "", fmt.Errorf("the README has no row for %s in its brief table", c.num)
}

func isDate(s string) bool { _, err := time.Parse(time.DateOnly, s); return err == nil }

// keepCells renders the table of an unconverted README from the brief files, whose state
// lives in the table itself and so is carried over.
func keepCells(raw string, s *tree.Stream) (string, error) {
	from, to, ok := between(raw, "briefs")
	if !ok {
		begin, end := marks("briefs")
		return "", fmt.Errorf("it says `board: generated` and has no %s and %s around its table", begin, end)
	}
	width := 0
	for l := range strings.Lines(raw[from:to]) {
		if n := len(fact.CellsAt(l)); fact.IsRow(l) && width == 0 {
			width = n
		} else if fact.IsRow(l) && n != width {
			return "", fmt.Errorf("a row has %d cells and the header has %d, so its state cannot be carried over; escape the pipes inside its cells: %.60s", n, width, l)
		}
	}
	own := *s
	own.Briefs = slices.DeleteFunc(slices.Clone(s.Briefs), func(b *tree.Brief) bool { return b.Name == "" })
	next, _, err := readme(raw, &own, func(_ *tree.Brief, was []string) []string {
		return []string{cmp.Or(was[0], string(fact.Todo)), was[1], was[2]}
	})
	return next, err
}

// rendered is a README as Readmes writes it. A table kept by hand stays as it is.
func rendered(raw string, s *tree.Stream) (string, error) {
	switch {
	case s.Native:
		next, _, err := Readme(raw, s)
		return next, err
	case s.Board == "generated":
		return keepCells(raw, s)
	}
	return raw, nil
}

// Edited are the lines of a generated brief table that are not in was and do not say what the briefs
// say, and the rows that now lacks: each by its number, or else as it stands. A line that nobody
// touched may be behind: the next rendering brings it up to date.
func Edited(was, now string, s *tree.Stream) (out []string, err error) {
	table := func(raw string) string {
		from, to, _ := board(raw)
		if from < 0 {
			return ""
		}
		return raw[from:to]
	}
	before, after := table(was), table(now)
	if before == after {
		return nil, nil
	}
	next, err := rendered(now, s)
	if err != nil {
		return nil, err
	}
	old := map[string]int{}
	for l := range strings.Lines(before) {
		old[strings.TrimSpace(l)]++
	}
	oldHead, had := rows(before)
	names, want := rows(table(next))
	head, _ := rows(after)
	key := slices.Index(head, "#")
	says := func(head, row []string, name string) string {
		i := slices.IndexFunc(head, func(h string) bool { return strings.EqualFold(h, name) })
		if i < 0 || i >= len(row) || row[i] == "—" {
			return ""
		}
		return strings.Replace(row[i], "](./", "](", 1)
	}
	seen, mine := map[string]int{}, map[string]bool{}
	for l := range strings.Lines(after) {
		l = strings.TrimSpace(l)
		c, num := fact.Cells(l), ""
		if fact.IsRow(l) && key >= 0 && key < len(c) {
			num = c[key]
		}
		seen[num]++
		kept := old[l] > 0
		old[l]--
		switch {
		case l == "" || strings.Trim(l, "|-: ") == "" && num != "" || slices.Equal(c, names):
		case kept && slices.Equal(head, oldHead):
		case want[num] == nil || len(c) != len(head) || slices.ContainsFunc(names, func(n string) bool { return says(head, c, n) != says(names, want[num], n) }):
			out = append(out, cmp.Or(num, l))
		default:
			mine[num] = true
		}
	}
	for num := range mine {
		if seen[num] > 1 {
			out = append(out, num)
		}
	}
	for num := range had {
		if seen[num] == 0 && want[num] != nil {
			out = append(out, num)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// HistoryPath is the log of state changes the board job kept.
const HistoryPath = "docs/streams/.history.jsonl"

type transition struct {
	Ts     string `json:"ts"`
	Brief  string `json:"brief"`
	From   string `json:"from"`
	To     string `json:"to"`
	SHA    string `json:"sha"`
	Source string `json:"source,omitempty"`
}

// Lines adds lines at the end of a log that somebody made, and leaves what it holds as it is: was is
// the text that the lines were computed from.
func (w *Writer) Lines(rel, was, lines string) error {
	if !w.Main {
		return ErrBranch
	}
	end := ""
	if was != "" && !strings.HasSuffix(was, "\n") {
		end = "\n"
	}
	return w.write([]File{{Path: rel, was: was, kind: edited, Text: was + end + lines}})
}

// History logs every state that differs from the last one logged, and returns how many did. The
// records of a converted stream are its own history.
func (w *Writer) History() (int, error) {
	if !w.Main {
		return 0, ErrBranch
	}
	r, err := w.open()
	if err != nil {
		return 0, err
	}
	defer func() { _ = r.Close() }()
	raw, err := r.ReadFile(HistoryPath)
	f := File{Path: HistoryPath, was: string(raw), kind: edited}
	if errors.Is(err, fs.ErrNotExist) {
		f.kind = view
	} else if err != nil {
		return 0, err
	}
	last := map[string]string{}
	for l := range bytes.Lines(raw) {
		if l = bytes.TrimSpace(l); len(l) == 0 {
			continue
		}
		var h transition
		if err := fact.Strict(l, &h); err != nil {
			return 0, fmt.Errorf("%s: a line is not a state change: %w", HistoryPath, err)
		}
		last[h.Brief] = h.To
	}
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		raw = append(raw, '\n')
	}
	out := bytes.NewBuffer(raw)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	sha := ""
	if w.Tree.Git != nil {
		sha = w.Tree.Git.Head
	}
	n := 0
	for b := range w.Tree.Rows() {
		if b.Stream.Native || b.Legacy == nil {
			continue
		}
		from, seen := last[string(b.ID)]
		if seen && from == b.Legacy.Status {
			continue
		}
		n++
		if err := enc.Encode(transition{w.Tree.Now.UTC().Format(time.RFC3339), string(b.ID), from, b.Legacy.Status, sha, ""}); err != nil {
			return 0, err
		}
	}
	if n == 0 {
		return 0, nil
	}
	f.Text = out.String()
	return n, w.write([]File{f})
}

// Moves are the briefs whose state a new README of their stream says in a table kept by hand. It is
// not ok when the README differs from the old one in anything else than what Readmes renders and the
// cells of a brief that moves forward.
func Moves(was, now string, s *tree.Stream) (ids []fact.ID, ok bool) {
	was, err := rendered(was, s)
	if err != nil || s.Native || was == now {
		return nil, err == nil && was == now
	}
	from, to, _ := board(was)
	if from < 0 || !strings.HasPrefix(now, was[:from]) || !strings.HasSuffix(now[from:], was[to:]) {
		return nil, false
	}
	old := strings.SplitAfter(was[from:to], "\n")
	lines := strings.SplitAfter(now[from:len(now)-len(was[to:])], "\n")
	head, _ := rows(was[from:to])
	num := slices.Index(head, "#")
	state := slices.IndexFunc(head, func(h string) bool { return strings.EqualFold(h, "status") })
	if num < 0 || state < 0 || len(old) != len(lines) {
		return nil, false
	}
	for i, l := range old {
		if l == lines[i] {
			continue
		}
		a, b := fact.Cells(l), fact.Cells(lines[i])
		at := slices.IndexFunc(s.Briefs, func(x *tree.Brief) bool { return len(a) == len(head) && x.ID.Num() == a[num] })
		if at < 0 || len(b) != len(a) || !fact.IsRow(lines[i]) || fact.Status(b[state]).Rank() <= fact.Status(a[state]).Rank() {
			return nil, false
		}
		for j, h := range head {
			if a[j] != b[j] && !slices.Contains([]string{"status", "verified", "reviewed"}, strings.ToLower(h)) {
				return nil, false
			}
		}
		ids = append(ids, s.Briefs[at].ID)
	}
	return ids, true
}
