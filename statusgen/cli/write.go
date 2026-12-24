package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/scaffold"
	"github.com/medici-finance/assay/statusgen/tree"
)

// writer is the one way to change the repository. The gate has already passed each move; here it
// sees all of them together. What it cannot know yet, because nothing of this is committed, does
// not stop the write: lint asks again about the change that carries it. No state changes while lint
// has a problem.
func (c *Call) writer(t *tree.Tree) *record.Writer {
	return &record.Writer{Tree: t, Main: record.OnMain(c.Ctx, t.Root, c.env), Judge: func(next *tree.Tree, events []fact.Event) error {
		var bad []error
		// A run is kept whatever else is wrong. A state is not given on a board with problems.
		if slices.ContainsFunc(events, func(e fact.Event) bool { return e.State != nil }) {
			for _, f := range tree.Run(next, rules.Table) {
				if f.Sev == tree.Problem {
					bad = append(bad, errors.New(text(f)))
				}
			}
		}
		for _, f := range gate.Transitions(next) {
			if f.Sev == tree.Problem && !f.Unknown {
				bad = append(bad, fmt.Errorf("%s: %s [%s]", f.Brief, f.Msg, f.Rule))
			}
		}
		return errors.Join(bad...)
	}}
}

// record writes events, all or none, and returns the files; a dry run only plans them.
func (c *Call) record(t *tree.Tree, events []fact.Event) ([]record.File, error) {
	if w := c.writer(t); c.DryRun {
		return w.Plan(events)
	} else {
		return w.Append(events)
	}
}

func paths(files []record.File) string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return strings.Join(out, ", ")
}

func of(events []fact.Event, id fact.ID) []fact.Event {
	return slices.DeleteFunc(slices.Clone(events), func(e fact.Event) bool { return e.Brief != id })
}

// moves are the states somebody may give by saying so, and what gives the others.
var moves = map[fact.Status]string{fact.Todo: "", fact.InProgress: "", fact.Implemented: "", fact.Blocked: "", fact.Withdrawn: "",
	fact.Verified: "verifyrun and verifyflip", fact.Done: "flip, or close-verify for a brief a person signs"}

// move records that a brief changed state. The change that carries the work and says so is the
// delivery itself, so its record names no merge: there is none yet.
func move(c *Call) int {
	if len(c.Args) != 2 {
		return c.fail("usage: statusgen move <stream>/<NN> <status> [--why TEXT]")
	}
	to := fact.Status(c.Args[1])
	switch by, known := moves[to]; {
	case !known:
		return c.fail("%q is not a status", to)
	case by != "":
		return c.fail("nobody can say that a brief is %s; use %s", to, by)
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.brief(t, c.Args[0])
	if err != nil {
		return c.fail("%v", err)
	}
	from := b.State.Status
	if from == to {
		c.say("%s is %s already", b.ID, to)
		return Yes
	}
	e := fact.Event{V: 1, Kind: fact.KState, Brief: b.ID, At: c.clock(), By: c.actor(t, ""), Basis: fact.Recorded,
		State: &fact.StateChange{From: from, To: to, Why: c.Text["why"]}}
	for _, ref := range c.Many["superseded-by"] {
		next, err := c.brief(t, ref)
		if err != nil {
			return c.fail("--superseded-by: %v", err)
		}
		e.State.Succ = append(e.State.Succ, next.ID)
	}
	events := []fact.Event{e}
	if to == fact.Implemented {
		d := e
		d.Kind, d.State, d.Delivery = fact.KDelivery, nil, &fact.Delivery{}
		if c.PRs != "" {
			if d.Delivery.PR, err = strconv.Atoi(c.PRs); err != nil || d.Delivery.PR <= 0 {
				return c.fail("%q is not a pull request number", c.PRs)
			}
		}
		events = []fact.Event{d, e}
	}
	files, err := c.record(t, events)
	if err != nil {
		c.warn("statusgen: %s stays %s: %v\n", b.ID, from, err)
		return No
	}
	c.say("record: %s\n%s: %s → %s", paths(files), b.ID, from, to)
	if c.DryRun {
		c.say("dry-run: nothing written")
		return Yes
	}
	c.say("commit it, then lint: only the commit shows who recorded it")
	return c.follow(t.Root)
}

// verifyFlip moves one brief to verified on the strength of its latest run.
func verifyFlip(c *Call) int {
	if c.Brief == "" || c.Sha == "" || c.Runner == "" {
		return c.fail("verifyflip needs --brief, --sha and --runner")
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.brief(t, c.Brief)
	if err != nil {
		return c.fail("%v", err)
	}
	last := b.State.LastRun
	switch {
	case b.State.Status != fact.Implemented:
		c.warn("statusgen verifyflip: %s: it is %s, not implemented\n", b.ID, b.State.Status)
		return No
	case last == nil || !strings.HasPrefix(last.Commit, c.Sha):
		c.warn("statusgen verifyflip: %s: its latest run is not at %s\n", b.ID, c.Sha)
		return No
	}
	events, skips := gate.Flip(t, c.actor(t, c.Runner))
	events = slices.DeleteFunc(of(events, b.ID), func(e fact.Event) bool { return e.State == nil || e.State.To != fact.Verified })
	if len(events) == 0 {
		return c.held(skips, b.ID)
	}
	if c.Outcome != "" {
		c.DryRun = true
	}
	files, err := c.record(t, events)
	if err != nil {
		return c.fail("%v", err)
	}
	if c.Outcome != "" {
		return c.json(map[string]any{"Record": files[0].Path, "Updated": []byte(files[0].Text)})
	}
	c.say("brief: %s\nreadme: %s/README.md\nrecord: %s\nverified-stamp: %s %s @ %s", b.ID, b.Stream.Path, paths(files),
		events[0].At.Format("2006-01-02"), c.Runner, last.Commit)
	if c.DryRun {
		c.say("dry-run: nothing written")
		return Yes
	}
	if code := c.follow(t.Root); code != Yes {
		return code
	}
	c.say("flipped: implemented → verified (%s)", paths(files))
	return Yes
}

// held says what keeps one brief where it is.
func (c *Call) held(skips []gate.Skip, id fact.ID) int {
	for _, s := range skips {
		if s.Brief == id {
			c.warn("statusgen: %s stays where it is: %s\n", id, reasons(s.Verdict))
			return max(No, answer(s.Verdict))
		}
	}
	c.warn("statusgen: %s has no next state to earn\n", id)
	return No
}

// closeVerify finishes one brief a human has approved.
func closeVerify(c *Call) int {
	c.Forge = !c.Offline
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.brief(t, cmp.Or(c.Ref, c.Brief))
	if err != nil {
		return c.fail("%v", err)
	}
	if s := b.State.Status; s != fact.Implemented && s != fact.Verified {
		c.warn("statusgen: %s is %s, not verified\n", b.ID, s)
		return No
	}
	events, skips := gate.Flip(t, c.actor(t, ""))
	if events = of(events, b.ID); !slices.ContainsFunc(events, func(e fact.Event) bool { return e.State != nil && e.State.To == fact.Done }) {
		return c.held(skips, b.ID)
	}
	if _, err := c.record(t, events); err != nil {
		return c.fail("%v", err)
	}
	if c.DryRun {
		c.say("would mark %s done; dry run, nothing written", b.ID)
		return Yes
	}
	c.say("marked %s done", b.ID)
	return c.follow(t.Root)
}

// rows is the brief's line of the stream's table as it is and as the move leaves it.
func rows(t *tree.Tree, e fact.Event, files []record.File) (before, after string) {
	b := t.ByID[e.Brief]
	rel := b.Stream.Path + "/README.md"
	file, err := os.ReadFile(filepath.Join(t.Root, rel))
	if err != nil {
		return "", ""
	}
	raw := string(file)
	line := func(text string) string {
		for l := range strings.Lines(text) {
			if c := legacy.Cells(l); len(c) > 1 && c[0] == b.ID.Num() {
				return strings.TrimRight(l, "\r\n")
			}
		}
		return ""
	}
	if i := slices.IndexFunc(files, func(f record.File) bool { return f.Path == rel }); i >= 0 {
		return line(raw), line(files[i].Text)
	}
	was := b.State
	b.State.Status = e.State.To
	next, _, err := record.Readme(raw, b.Stream)
	b.State = was
	if err != nil {
		return line(raw), ""
	}
	return line(raw), line(next)
}

// reconcile records the deliveries that history proves, and the briefs they move.
func reconcile(c *Call) int {
	c.Forge = !c.Offline && (c.Repo != "" || c.Forge)
	t, err := c.one(want{merged: true})
	if err != nil {
		return c.fail("%v", err)
	}
	events, skips := gate.Reconcile(t, c.actor(t, ""))
	type moved struct {
		ID      fact.ID     `json:"id"`
		From    fact.Status `json:"from"`
		To      fact.Status `json:"to"`
		Readme  string      `json:"readme"`
		Witness string      `json:"witness"`
		Before  string      `json:"rowBefore"`
		After   string      `json:"rowAfter"`
	}
	type waits struct {
		ID      fact.ID      `json:"id"`
		Verdict gate.Verdict `json:"verdict"`
	}
	out := struct {
		Repo    string  `json:"repo"`
		Looked  bool    `json:"lookedAt"`
		Reason  string  `json:"reason"`
		Applied []moved `json:"applied,omitempty"`
		Would   []moved `json:"wouldApply,omitempty"`
		Held    []waits `json:"held,omitempty"`
	}{Repo: t.Repo, Looked: t.Forge != nil && t.Forge.Missing["prs"] == "" && t.Forge.Missing["all"] == ""}
	if t.Forge == nil {
		out.Reason = "the forge was not read; only the local history was"
	} else {
		out.Reason = cmp.Or(t.Forge.Missing["all"], t.Forge.Missing["prs"], t.Forge.Missing[tree.OlderPRs])
	}
	if c.Token != "" {
		c.note("--token-file is not used: the forge is read as the bound desk role")
	}
	if c.Apply && c.Forge && !out.Looked {
		return c.fail("the merged pull requests were not read, so nothing was written: %s", out.Reason)
	}
	files, err := c.writer(t).Plan(events)
	if err != nil {
		return c.fail("%v", err)
	}
	witness := map[fact.ID]string{}
	for _, e := range events {
		if d := e.Delivery; d != nil {
			witness[e.Brief] = cmp.Or(fmt.Sprintf("#%d", d.PR), d.Merge) + " @ " + d.Merge
		} else if s := e.State; s != nil {
			m := moved{ID: e.Brief, From: s.From, To: s.To, Readme: t.ByID[e.Brief].Stream.Path + "/README.md", Witness: witness[e.Brief]}
			m.Before, m.After = rows(t, e, files)
			out.Would = append(out.Would, m)
		}
	}
	for _, s := range skips {
		out.Held = append(out.Held, waits{s.Brief, s.Verdict})
	}
	if c.Apply && len(events) > 0 {
		if _, err := c.record(t, events); err != nil {
			return c.fail("%v", err)
		}
		if !c.DryRun {
			out.Applied, out.Would = out.Would, nil
			if code := c.follow(t.Root); code != Yes {
				return code
			}
		}
	}
	if c.JSON {
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return c.fail("%v", err)
		}
		c.say("%s", b)
		return Yes
	}
	// The scheduled job quotes everything from the first line that starts "reconcile --apply:".
	for _, part := range []struct {
		title string
		moved []moved
	}{{"reconcile --apply: wrote %d row(s)", out.Applied}, {"reconcile (read-only): --apply would write %d row(s)", out.Would}} {
		if len(part.moved) > 0 {
			c.say(part.title, len(part.moved))
		}
		for _, m := range part.moved {
			c.say("  %-40s %s -> %s   %s   [%s]", m.ID, m.From, m.To, m.Readme, m.Witness)
		}
	}
	if c.Apply && len(out.Held) > 0 {
		c.say("reconcile --apply: held %d brief(s)", len(out.Held))
	}
	for _, h := range out.Held {
		c.say("%s held: %s", h.ID, reasons(h.Verdict))
	}
	if out.Reason != "" {
		c.note("%s", out.Reason)
	}
	return Yes
}

// regen writes the brief table of every stream README from the records.
func regen(c *Call) int {
	if !c.Readmes {
		return c.fail("nothing to do; pass --readmes")
	}
	for _, root := range c.Roots {
		if err := c.readmes(root); err != nil {
			return c.fail("%v", err)
		}
	}
	return Yes
}

// readmes writes the generated part of every stream README. A dry run only names the streams
// whose table comes from records.
func (c *Call) readmes(root string) error {
	offline := *c
	offline.Forge, offline.Snapshot = false, ""
	t, err := offline.tree(root, want{})
	if err != nil {
		return err
	}
	if c.DryRun {
		for _, s := range t.Streams {
			raw, err := os.ReadFile(filepath.Join(root, s.Path, "README.md"))
			if err != nil {
				return err
			}
			if !s.Native {
				c.note("%s was not looked at: it is not converted", s.Path)
			} else if text, _, err := record.Readme(string(raw), s); err != nil {
				return err
			} else if text != string(raw) {
				c.say("would regenerate %s/README.md", s.Path)
			}
		}
		return nil
	}
	files, hand, err := c.writer(t).Readmes(nil)
	for _, f := range files {
		c.warn("regenerated %s\n", f.Path)
	}
	if len(hand) > 0 {
		c.note("the table is kept by hand in %s", strings.Join(hand, ", "))
	}
	return err
}

// follow brings the tables up to date after a record. Off the main branch the records are the
// change, and the board job renders them once they land.
func (c *Call) follow(root string) int {
	err := c.readmes(root)
	all := []error{err}
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		all = many.Unwrap()
	}
	for _, e := range all {
		if e != nil && !errors.Is(e, record.ErrBranch) {
			return c.fail("the record is written, the tables are not: %v", err)
		}
	}
	if err != nil {
		c.note("%v", record.ErrBranch)
	}
	return Yes
}

// migrate changes how the repository stores something. Each target runs once.
func migrate(c *Call) int {
	target := strings.Join(c.Args, " ")
	if target != "records-v1" && target != "gitlab-anchors" {
		return c.fail("migrate knows two targets: records-v1 and gitlab-anchors. For brief-v1-to-v2, run the last release that had it, once")
	}
	var holds []convert.Held
	for _, at := range c.Many["holds"] {
		list, err := convert.ReadHolds(at)
		if err != nil {
			return c.fail("--holds: %v", err)
		}
		holds = append(holds, list...)
	}
	var checks []convert.Rewrite
	for _, at := range c.Many["checks"] {
		list, err := convert.ReadChecks(at)
		if err != nil {
			return c.fail("--checks: %v", err)
		}
		checks = append(checks, list...)
	}
	for _, root := range c.Roots {
		if target == "gitlab-anchors" {
			if code := scaffold.Refresh(root, c.DryRun, c.Out, c.Err); code != Yes {
				return code
			}
			continue
		}
		r, err := convert.Run(c.Ctx, root, convert.Options{Dry: c.DryRun, Holds: holds, Checks: checks})
		if r != nil {
			c.say("%s", r)
		}
		if err != nil {
			c.warn("statusgen: refused: %s\n", err)
			return Refused
		}
	}
	return Yes
}
