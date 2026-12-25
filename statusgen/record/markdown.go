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
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// markdown plans the edits that say the same events the old way: a run is a table under
// Evidence, a state is the cells of a README row, and who approved is part of closing. A
// delivery has no old form of its own; the state it earned is all the old board kept.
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
			if err := edit(b.Path, func(s string) (string, error) { return witness(s, b, e, parent(w.Tree.Git, history)) }); err != nil {
				return nil, err
			}
		case fact.KApproval, fact.KReview:
			approved = &events[i]
		case fact.KState:
			row := change{num: b.ID.Num(), from: e.State.From, to: e.State.To}
			if row.to == fact.Verified {
				if row.verified = lastPass(history); row.verified == "" || strings.Contains(strings.ToLower(row.verified), "human:") {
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

func lastPass(events []fact.Event) string {
	for _, e := range slices.Backward(events) {
		if e.Kind == fact.KRun && e.Run.Verdict == fact.Pass {
			return stamp(e, e.Run.Model)
		}
	}
	return ""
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
		if !isRow(l) {
			if head >= 0 {
				break
			}
			continue
		}
		b := bounds(l)
		if head < 0 {
			for i, x := range cells(l) {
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

// parent is the commit before the last delivery: where the checks also ran, to see them fail.
func parent(g *tree.Git, history []fact.Event) string {
	for _, e := range slices.Backward(history) {
		if e.Delivery != nil && g != nil {
			if c := g.ByHash[e.Delivery.Merge]; c != nil && len(c.Parents) > 0 {
				return short(c.Parents[0])
			}
			break
		}
	}
	return "-"
}

// witness puts a run's table at the end of the Evidence section.
func witness(raw string, b *tree.Brief, e fact.Event, before string) (string, error) {
	base := slices.ContainsFunc(e.Run.Checks, func(c fact.CheckResult) bool { return c.Base != fact.Unknown })
	lines := []string{"| # | Command | Result | Output | Date | Runner |", "|---|---------|--------|--------|------|--------|"}
	if base {
		lines[0], lines[1] = lines[0]+" Base |", lines[1]+"------|"
	}
	word := map[fact.Result]string{fact.Pass: "pass", fact.Fail: "fail"}
	text, known := strings.ReplaceAll(raw, "\r\n", "\n"), true
	color := map[fact.Result]string{fact.Pass: "green", fact.Fail: "red"}
	at := short(cmp.Or(e.Run.Tree, e.Commit))
	runner := who(e.By, e.Run.Model) + " @ " + at
	if e.By.For != "" && e.By.Login != "" {
		runner += " (on-behalf-of human:" + e.By.For + ")"
	}
	if e.Run.Model != "" && e.Run.Tier != "" {
		runner += " (" + e.Run.Model + ", " + e.Run.Tier + " tier)"
	}
	for _, c := range e.Run.Checks {
		i := slices.IndexFunc(b.Checks, func(x fact.Check) bool { return x.ID == c.ID })
		if i < 0 {
			return "", fmt.Errorf("the run answers check %s, which the brief does not have", c.ID)
		}
		exit := "-"
		if c.Exit != nil && *c.Exit >= 0 {
			exit = strconv.Itoa(*c.Exit)
		}
		result := cmp.Or(word[c.Result], "could-not-run") + " exit=" + exit
		if c.Sandbox != "" {
			result += " sandbox=" + c.Sandbox
		}
		out := strings.TrimPrefix(c.Output, "sha256:")
		l := fmt.Sprintf("| %s | %s | %s | sha256:%s | %s | %s |", c.ID, span(pipes(cmp.Or(b.Checks[i].Run, b.Checks[i].Text))), result,
			out[:min(12, len(out))], e.At.UTC().Format(time.DateOnly), runner)
		known = known && strings.Contains(text, "\n"+l)
		if base {
			l += fmt.Sprintf(" base=%s %s · head=%s |", before, cmp.Or(color[c.Base], "unproven"), at)
		}
		lines = append(lines, l)
	}
	if known {
		return raw, nil
	}
	table := strings.Join(lines, "\n")
	body := strings.Split(text, "\n")
	from := slices.IndexFunc(body, func(l string) bool { return strings.TrimSpace(l) == "## Evidence" }) + 1
	if from == 0 {
		return "", errors.New("it has no `## Evidence` section to put the run in")
	}
	to := len(body)
	if i := slices.IndexFunc(body[from:], func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "## ") }); i >= 0 {
		to = from + i
	}
	for to > from && strings.TrimSpace(body[to-1]) == "" {
		to--
	}
	block := []string{"", table}
	if to >= len(body) || strings.TrimSpace(body[to]) != "" {
		block = append(block, "")
	}
	eol := "\n"
	if strings.Count(raw, "\r\n") == strings.Count(raw, "\n") {
		eol = "\r\n"
	}
	return strings.ReplaceAll(strings.Join(slices.Insert(body, to, block...), "\n"), "\n", eol), nil
}

func pipes(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ")
}

// span quotes s as code, whatever backticks it holds.
func span(s string) string {
	fence := "`"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return fence + s + fence
}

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
		if n := len(bounds(l)); isRow(l) && width == 0 {
			width = n
		} else if isRow(l) && n != width {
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
