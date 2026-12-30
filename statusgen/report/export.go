// Package report turns the tree into one typed JSON export and answers every metric question
// as a small query over that export. It reads no file, clock or forge of its own.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/issueflow"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Version of the export's shape. A field may be added under the same version; one that changes
// meaning or goes away needs the next.
const Version = 1

// Export is the whole repository as data: what the reports see, and what anybody else may read.
type Export struct {
	V         int               `json:"v"`
	Repo      string            `json:"repo"`
	Head      string            `json:"head,omitempty"`
	Now       time.Time         `json:"generated"`
	Streams   []Stream          `json:"streams"`
	Briefs    []Brief           `json:"briefs"`
	Findings  []Entry           `json:"findings"`
	Intake    []Entry           `json:"intake"`
	Decisions []Entry           `json:"decisions"`
	Intervals []Interval        `json:"intervals"`
	Changes   []Change          `json:"changes"`
	Questions []Question        `json:"questions"`
	Bugs      []Bug             `json:"bugs"`
	Unread    map[string]string `json:"unread,omitempty"` // part of the export → why it is missing

	assumed bool // Repo is the configured home, not what the checkout says
}

type Stream struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Priority string `json:"priority,omitempty"`
	Serves   string `json:"serves,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Path     string `json:"path"`
	Archived bool   `json:"archived,omitempty"`

	Issues []string `json:"issues,omitempty"`
}

type Brief struct {
	ID       fact.ID     `json:"id"`
	Title    string      `json:"title"`
	Path     string      `json:"path,omitempty"`
	Listed   bool        `json:"listed"` // a row of the board
	Archived bool        `json:"archived,omitempty"`
	Issue    bool        `json:"issue,omitempty"` // an issue standing in for a brief
	Schema   string      `json:"schema,omitempty"`
	Status   fact.Status `json:"status"`
	Wave     int         `json:"wave"`
	Effort   string      `json:"effort,omitempty"`
	Gate     string      `json:"gate,omitempty"`
	Risk     []string    `json:"risk,omitempty"`
	Value    string      `json:"value,omitempty"`
	Domain   string      `json:"domain,omitempty"`
	Authored string      `json:"authored,omitempty"`
	Depends  []string    `json:"depends,omitempty"`
	Unblocks []string    `json:"unblocks,omitempty"`
	Sources  []string    `json:"sources,omitempty"`
	Issues   []string    `json:"issues,omitempty"`
	Question int         `json:"question,omitempty"` // the issue that asks a person for the decision
	Checks   []Check     `json:"checks,omitempty"`
	Moves    []Move      `json:"moves,omitempty"`
	Runs     []Run       `json:"runs,omitempty"`
	Queue    *Queue      `json:"queue,omitempty"`

	Delivery *fact.Delivery `json:"delivery,omitempty"`
}

type Check struct {
	ID     string      `json:"id"`
	Class  string      `json:"class"`
	Hash   string      `json:"hash"`
	Result fact.Result `json:"result"` // of the latest run at this hash
	Waits  string      `json:"waits,omitempty"`
}

// Move is one change of state. A guessed one says where a brief is, not when it got there.
type Move struct {
	At    time.Time   `json:"at"`
	From  fact.Status `json:"from,omitempty"`
	To    fact.Status `json:"to"`
	Guess bool        `json:"guess,omitempty"`
}

type Run struct {
	At      time.Time   `json:"at"`
	Verdict fact.Result `json:"verdict"`
}

// Queue says whose turn it is on a delivered brief.
type Queue struct {
	Bucket string `json:"bucket"`
	Owner  string `json:"owner,omitempty"`
	Act    string `json:"act,omitempty"`
}

// Entry is one row of a register. Fields keeps the rest of its frontmatter, without its text.
type Entry struct {
	ID      string         `json:"id"`
	Path    string         `json:"path"`
	Title   string         `json:"title"`
	Status  string         `json:"status"`
	Date    string         `json:"date,omitempty"`
	Affects []string       `json:"affects,omitempty"`
	Fields  map[string]any `json:"fields,omitempty"`

	judged   *issueflow.IntakeHandoff
	unjudged string // why the judgment it names was not read
}

// Interval is one recorded stretch of time: from a change's first commit to its merge, or from
// the main branch turning red to it being green again.
type Interval struct {
	Kind    string    `json:"kind"` // lead, restore
	End     time.Time `json:"end"`
	Seconds int64     `json:"seconds"`
}

// Change is one merged pull request.
type Change struct {
	Number int        `json:"number"`
	Merged time.Time  `json:"merged"`
	Author fact.Actor `json:"author"` // only of what kind; no report needs the person
	Briefs []fact.ID  `json:"briefs,omitempty"`
	Sent   *int       `json:"sent-back"` // reviews that asked for changes; null = the reviews were not read
}

// Question is an issue that waits, or waited, for a person's decision.
type Question struct {
	Number int       `json:"number"`
	Opened time.Time `json:"opened"`
	Closed time.Time `json:"closed,omitzero"`
}

// Bug is an issue that reports a fault.
type Bug struct {
	Number int       `json:"number"`
	Opened time.Time `json:"opened"`
}

// Parts of the export that can be missing.
const (
	partBriefs    = "briefs" // some stream or brief on the board
	partFindings  = "findings"
	partHistory   = "history"
	partIntervals = "intervals"
	partBugs      = "bugs"
	partChanges   = "changes"
	partQuestions = "questions"
	partIntake    = "intake"
	partQueues    = "queues"
)

// Sources is what the caller read besides the tree.
type Sources struct {
	Timing []byte            // the interval log; nil = there is none
	Queues map[fact.ID]Queue // from the board; nil = not asked

	Delivered map[int][]fact.ID // what each merged pull request delivered, as the gate judges it
}

// Of builds the export. What the tree could not read stays named in Unread.
func Of(t *tree.Tree, src Sources) *Export {
	x := &Export{V: Version, Repo: t.Repo, assumed: t.Assumed, Now: t.Now.UTC(), Unread: map[string]string{}}
	if t.Git != nil {
		x.Head = t.Git.Head
	}
	for _, set := range [][]*tree.Stream{t.Streams, t.Archived} {
		for _, s := range set {
			x.Streams = append(x.Streams, Stream{Name: s.Name, Title: s.Title, Status: s.Status, Priority: s.Priority, Serves: s.Serves,
				Owner: s.Owner, Path: s.Path, Issues: s.Issues, Archived: slices.Contains(t.Archived, s)})
			for _, b := range s.Briefs {
				x.Briefs = append(x.Briefs, briefOf(b, src.Queues))
			}
		}
	}
	x.Findings, x.Intake, x.Decisions = entries(t.Reg.Findings), entries(t.Reg.Intake), entries(t.Reg.Decisions)
	for _, g := range t.Gaps {
		part := ""
		for name, at := range map[string]string{partHistory: "docs/streams/.history.jsonl", partIntake: "docs/streams/intake", partFindings: "docs/streams/findings"} {
			if g.Path == at || strings.HasPrefix(g.Path, at+"/") || strings.HasPrefix(g.Path, at+":") || strings.EqualFold(g.Path, at+".md") {
				part = name
			}
		}
		if part == "" && g.Blocks {
			part = partBriefs
		}
		if part != "" {
			x.Unread[part] = g.Path + ": " + g.Why
		}
	}
	if src.Queues == nil {
		x.Unread[partQueues] = "the board was not asked"
	}
	if src.Timing == nil {
		x.Unread[partIntervals] = "nothing records them here"
	}
	var err error
	if x.Intervals, err = readIntervals(src.Timing); err != nil {
		x.Unread[partIntervals] = err.Error()
	}
	x.forge(t.Forge, src.Delivered)
	return x
}

func briefOf(b *tree.Brief, queues map[fact.ID]Queue) Brief {
	out := Brief{ID: b.ID, Title: b.Title, Path: b.Path, Listed: b.InTable || b.Placeholder, Archived: b.Archived, Issue: b.Placeholder,
		Schema: b.Schema, Status: b.State.Status, Wave: b.Wave, Effort: b.Effort, Gate: b.Gate, Value: b.Value, Domain: b.Domain,
		Depends: b.Depends, Unblocks: b.Unblocks, Sources: b.Sources, Issues: b.Issues, Question: b.DecisionIssue}
	if !b.Authored.IsZero() {
		out.Authored = b.Authored.Format(time.DateOnly)
	} else if s, _ := b.Meta["authored"].(string); len(s) >= len(time.DateOnly) { // a date with a note behind it
		if at, err := time.Parse(time.DateOnly, s[:len(time.DateOnly)]); err == nil {
			out.Authored = at.Format(time.DateOnly)
		}
	}
	out.Risk = b.Risk.Names()
	for _, c := range b.Checks {
		out.Checks = append(out.Checks, Check{c.ID, c.Class, c.Hash(), b.State.Result[c.ID].Result, c.Waits})
	}
	for _, e := range b.Events {
		switch e.Kind {
		case fact.KState:
			out.Moves = append(out.Moves, Move{e.At.UTC(), e.State.From, e.State.To, e.Basis == fact.Inferred && e.DateOnly})
		case fact.KRun:
			out.Runs = append(out.Runs, Run{e.At.UTC(), e.Run.Outcome()})
		}
	}
	slices.SortStableFunc(out.Moves, func(a, b Move) int { return a.At.Compare(b.At) })
	if d := b.State.Delivery; d != nil {
		own := *d.Delivery
		own.Author = fact.Actor{Kind: own.Author.Kind}
		out.Delivery = &own
	}
	if q, ok := queues[b.ID]; ok {
		out.Queue = &q
	}
	return out
}

func entries(rs []tree.Record) []Entry {
	out := make([]Entry, 0, len(rs))
	for _, r := range rs {
		e := Entry{ID: r.ID, Path: r.Path, Title: r.Title, Status: r.Status, Affects: r.Affects, Fields: map[string]any{}, judged: r.Handoff, unjudged: r.NoHandoff}
		if !r.Date.IsZero() {
			e.Date = r.Date.Format(time.DateOnly)
		}
		for k, v := range r.Fields {
			switch k {
			case "id", "title", "date", "affects", "body":
				continue
			}
			if d, ok := v.(time.Time); ok {
				if v = d.Format(time.DateOnly); !d.Equal(d.Truncate(day)) {
					v = d.Format(time.RFC3339)
				}
			}
			e.Fields[k] = v
		}
		out = append(out, e)
	}
	return out
}

// readIntervals reads the append-only interval log. One bad line makes the whole log unread: a
// median over part of it would look like a measurement.
func readIntervals(raw []byte) ([]Interval, error) {
	var out []Interval
	n := 0
	for line := range bytes.Lines(raw) {
		n++
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		var r struct {
			Type     string    `json:"type"`
			Merged   time.Time `json:"merged_at"`
			Restored time.Time `json:"restored_at"`
			Lead     int64     `json:"lead_seconds"`
			Restore  int64     `json:"restore_seconds"`
		}
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, fmt.Errorf("line %d of the interval log: %w", n, err)
		}
		switch r.Type {
		case "pr_lead_time":
			out = append(out, Interval{"lead", r.Merged.UTC(), r.Lead})
		case "restore_episode":
			out = append(out, Interval{"restore", r.Restored.UTC(), r.Restore})
		}
	}
	return out, nil
}

// labelled are the issues of one list, or why they are not known.
func labelled(f *tree.Forge, l tree.List[int], area string) ([]int, string) {
	nums, read := l.All()
	why := f.Unread(area)
	if !read && why == "" {
		why = "the forge was not asked for them"
	}
	return nums, why
}

func (x *Export) forge(f *tree.Forge, delivered map[int][]fact.ID) {
	if f == nil {
		for _, part := range []string{partChanges, partQuestions, partBugs} {
			x.Unread[part] = "the forge was not asked"
		}
		return
	}
	prs, noChanges := f.ListPRs("prs", tree.OlderPRs)
	bugs, noBugs := labelled(f, f.Bugs, tree.BugIssues)
	questions, noQuestions := labelled(f, f.Decisions, tree.DecisionIssues)
	for part, why := range map[string]string{partChanges: noChanges, partQuestions: noQuestions, partBugs: noBugs} {
		if why != "" {
			x.Unread[part] = why
		}
	}
	merged, noInto := false, ""
	for _, p := range prs {
		on := tree.OnMain(p.Into)
		merged = merged || !p.MergedAt.IsZero()
		if p.MergedAt.IsZero() || on == fact.Fail { // the change that brings that branch to main is counted
			continue
		} else if on == fact.Unknown {
			noInto = "the read does not say into which branch every pull request was merged"
			continue
		}
		c := Change{Number: p.Number, Merged: p.MergedAt.UTC(), Author: fact.Actor{Kind: p.Author.Kind}, Briefs: delivered[p.Number]}
		if reviews, read := p.Reviews.All(); read {
			c.Sent = new(int)
			for _, r := range reviews {
				if r.State == "CHANGES_REQUESTED" {
					*c.Sent++
				}
			}
		}
		x.Changes = append(x.Changes, c)
	}
	if noInto != "" {
		x.Unread[partChanges] = strings.TrimPrefix(noChanges+"; "+noInto, "; ")
	}
	if merged && len(x.Changes) == 0 && x.Unread[partChanges] == "" {
		x.Unread[partChanges] = "no pull request that was read was merged into main"
	}
	slices.SortFunc(x.Changes, func(a, b Change) int { return a.Number - b.Number })
	for _, n := range bugs {
		x.Bugs = append(x.Bugs, Bug{n, f.Issues[n].Created.UTC()})
	}
	for _, n := range questions {
		i := f.Issues[n]
		if i.State == "closed" && i.Closed.IsZero() {
			x.Unread[partQuestions] = "the read does not say when a question was closed"
		}
		x.Questions = append(x.Questions, Question{n, i.Created.UTC(), i.Closed.UTC()})
	}
	slices.SortFunc(x.Questions, func(a, b Question) int { return a.Number - b.Number })
}
