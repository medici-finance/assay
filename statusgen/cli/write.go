package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/deskcore/hiderefs"
	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/scaffold"
	"github.com/medici-finance/assay/statusgen/tree"
)

// writer is the one way to change the repository. The gate has already passed each move; here it
// sees all of them together. What it cannot know yet, because nothing of this is committed, does
// not stop the write: lint asks again about the change that carries it. No state changes while lint
// has a problem with the brief; problems of others hold up nobody.
func (c *Call) writer(t *tree.Tree) *record.Writer {
	return &record.Writer{Tree: t, Main: record.OnMain(c.Ctx, t.Root, c.env), Judge: func(next *tree.Tree, events []fact.Event) error {
		next.Now = c.clock() // t was read before the work that the events are about, which can take long
		var ids []fact.ID
		for _, e := range events {
			if !slices.Contains(ids, e.Brief) {
				ids = append(ids, e.Brief)
			}
		}
		// A run is kept whatever else is wrong. A state is not given to a brief with a problem.
		var table []tree.Rule
		if slices.ContainsFunc(events, func(e fact.Event) bool { return e.State != nil }) {
			table = rules.Table
		}
		if no := c.stops(next, table, ids...); len(no) > 0 {
			return no
		}
		return nil
	}}
}

// stopped says which briefs may not take their step, and why.
type stopped map[fact.ID][]tree.Finding

func (s stopped) why(id fact.ID) string {
	var out []string
	for _, f := range s[id] {
		out = append(out, text(f))
	}
	return strings.Join(out, "; ")
}

func (s stopped) Error() string {
	var out []string
	for _, id := range slices.Sorted(maps.Keys(s)) {
		out = append(out, s.why(id))
	}
	return strings.Join(out, "\n")
}

// stops is the one place where a problem stops a brief: whoever wants to give or accept a state asks
// here. What stops none of these briefs is shown, once.
func (c *Call) stops(t *tree.Tree, table []tree.Rule, ids ...fact.ID) stopped {
	fs := tree.Run(t, table)
	if t.Base != nil {
		fs = append(fs, gate.Transitions(t)...)
	}
	no, rest := gate.Stops(t, ids, slices.DeleteFunc(fs, func(f tree.Finding) bool { return f.Sev != tree.Problem || f.Unknown }))
	if c.told == nil {
		c.told = map[string]bool{}
	}
	g := gate.New(t)
	for _, id := range ids {
		if b := t.ByID[id]; b != nil && table != nil {
			for _, l := range g.Later(b) {
				if !c.told[l] {
					c.told[l] = true
					c.note("%s: %s", id, l)
				}
			}
		}
	}
	for _, f := range rest {
		if s := text(f); !c.told[s] {
			c.told[s] = true
			c.note("a problem elsewhere, which stops nothing here: %s", s)
		}
	}
	return no
}

// each gives do all events, and again without the briefs that a problem stops until the rest goes
// through. An error is about them all.
func each(events []fact.Event, do func([]fact.Event) ([]record.File, error)) (files []record.File, kept []fact.Event, out stopped, err error) {
	out = stopped{}
	for {
		files, err = do(events)
		var no stopped
		if !errors.As(err, &no) {
			return files, events, out, err
		}
		maps.Copy(out, no)
		events = slices.DeleteFunc(slices.Clone(events), func(e fact.Event) bool { return no[e.Brief] != nil })
	}
}

// record writes events, all or none, and returns the files; a dry run only plans them.
func (c *Call) record(t *tree.Tree, events []fact.Event) ([]record.File, error) {
	if !c.Command.Write { // the table must say so, or the command would take a flag it does not know
		return nil, fmt.Errorf("%s may not write", c.Command.Name)
	}
	kept, err := record.Readable(t, events)
	if err != nil {
		return nil, err
	}
	if !slices.EqualFunc(events, kept, func(a, b fact.Event) bool { return a.FileName() == b.FileName() }) {
		c.note("the record says %q for each repository that is not known to be public; write owner/name:public in %s of the roster if it is", hiderefs.Withheld, tree.ReposKey)
	}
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
	t, b, err := c.about(want{}, c.Args[0])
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
	if n := len(c.Sha); n < 7 || n > 40 || strings.Trim(c.Sha, "0123456789abcdef") != "" {
		return c.fail("--sha takes 7 to 40 hex digits of the commit that the run names, not %q", c.Sha)
	}
	c.Forge = !c.Offline // only the forge knows whose account ran the checks
	t, b, err := c.about(want{}, c.Brief)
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
	ref := cmp.Or(c.Ref, c.Brief)
	t, b, err := c.about(want{briefs: []string{ref}}, ref)
	if err != nil {
		return c.fail("%v", err)
	}
	if b.State.Status == fact.Done {
		c.say("%s is done already", b.ID)
		return Yes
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
			if c := fact.Cells(l); len(c) > 1 && c[0] == b.ID.Num() {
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
	if c.Signed {
		// What was only now found to have landed is judged at the next run, as it is on record.
		found := slices.Clone(events)
		signed, open := gate.Signed(t, c.actor(t, ""))
		events = append(events, slices.DeleteFunc(signed, func(e fact.Event) bool { return len(of(found, e.Brief)) > 0 })...)
		skips = append(skips, open...)
	}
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
		// The last delivery known of it, on record or not.
		Where string `json:"repo,omitempty"`
		PR    int    `json:"pr,omitempty"`
		Merge string `json:"merge,omitempty"`
	}
	out := struct {
		Repo    string  `json:"repo"`
		Looked  bool    `json:"lookedAt"`
		Reason  string  `json:"reason"`
		Applied []moved `json:"applied,omitempty"`
		Would   []moved `json:"wouldApply,omitzero"` // an empty list says that it looked and found nothing
		Held    []waits `json:"held,omitempty"`
	}{Repo: t.Repo, Looked: t.Forge.Unread("prs") == ""}
	if t.Forge == nil {
		out.Reason = "the forge was not read; only the local history was"
	} else {
		out.Reason = t.Forge.Unread("prs", tree.OlderPRs)
	}
	if c.Token != "" {
		c.note("--token-file is not used: the forge is read as the bound desk role")
	}
	if c.Apply && c.Forge && !out.Looked {
		return c.fail("the merged pull requests were not read, so nothing was written: %s", out.Reason)
	}
	files, events, no, err := each(events, c.writer(t).Plan)
	if err != nil {
		return c.fail("%v", err)
	}
	for _, id := range slices.Sorted(maps.Keys(no)) {
		skips = append(skips, gate.Skip{Brief: id, Verdict: gate.Verdict{Result: fact.Fail, Reasons: []gate.Reason{{Code: "problem", Detail: no.why(id), Owner: "author", Result: fact.Fail}}}})
	}
	witness, landed := map[fact.ID]string{}, map[fact.ID]fact.Delivery{}
	for _, s := range skips {
		if b := t.ByID[s.Brief]; b != nil {
			for _, e := range b.Events {
				if e.Delivery != nil {
					landed[s.Brief] = *e.Delivery
				}
			}
		}
	}
	for _, e := range events {
		if d := e.Delivery; d != nil {
			landed[e.Brief] = *d
			witness[e.Brief] = cmp.Or(fmt.Sprintf("#%d", d.PR), d.Merge) + " @ " + d.Merge
		} else if a := e.Approval; a != nil {
			witness[e.Brief] = fmt.Sprintf("signed off on #%d", a.Issue)
		} else if s := e.State; s != nil {
			m := moved{ID: e.Brief, From: s.From, To: s.To, Readme: t.ByID[e.Brief].Stream.Path + "/README.md", Witness: witness[e.Brief]}
			m.Before, m.After = rows(t, e, files)
			out.Would = append(out.Would, m)
		}
	}
	for _, s := range skips {
		d := landed[s.Brief]
		out.Held = append(out.Held, waits{s.Brief, s.Verdict, d.Repo, d.PR, d.Merge})
	}
	if out.Would == nil && out.Looked && (!c.Apply || c.DryRun) {
		out.Would = []moved{}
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
	var answers []convert.Answer
	for _, at := range c.Many["answers"] {
		list, err := convert.ReadAnswers(at)
		if err != nil {
			return c.fail("--answers: %v", err)
		}
		answers = append(answers, list...)
	}
	var compared []convert.Compared
	for _, at := range c.Many["compared"] {
		list, err := convert.ReadCompared(at)
		if err != nil {
			return c.fail("--compared: %v", err)
		}
		compared = append(compared, list...)
	}
	var delivered []convert.Delivered
	for _, at := range c.Many["delivered"] {
		list, err := convert.ReadDelivered(at)
		if err != nil {
			return c.fail("--delivered: %v", err)
		}
		delivered = append(delivered, list...)
	}
	var earlier []convert.Earlier
	for _, at := range c.Many["earlier"] {
		list, err := convert.ReadEarlier(at)
		if err != nil {
			return c.fail("--earlier: %v", err)
		}
		earlier = append(earlier, list...)
	}
	var readings []convert.Reading
	for _, at := range c.Many["words"] {
		list, err := convert.ReadReadings(at)
		if err != nil {
			return c.fail("--words: %v", err)
		}
		readings = append(readings, list...)
	}
	from := map[string]string{}
	for _, at := range c.Many["earlier-from"] {
		name, clone, _ := strings.Cut(at, "=")
		if name == "" || clone == "" {
			return c.fail("--earlier-from: give owner/name=CLONE")
		}
		from[strings.ToLower(name)] = clone
	}
	for _, root := range c.Roots {
		if target == "gitlab-anchors" {
			if code := scaffold.Refresh(root, c.DryRun, c.Out, c.Err); code != Yes {
				return code
			}
			continue
		}
		r, err := convert.Run(c.Ctx, root, convert.Options{Dry: c.DryRun, Holds: holds, Checks: checks, Answers: answers, Compared: compared, Own: c.Many["own-work"], Delivered: delivered, Earlier: earlier, From: from, Readings: readings, Beside: c.Many["neighbour"]})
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
