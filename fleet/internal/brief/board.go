// Package brief turns the briefs on main into fleet jobs. What a brief says, how far it is and whether it may start is the answer of
// statusgen, whose packages read both the present and the older form of a brief. This package adds only what the fleet itself needs:
// which checks a worker without logins can run, which files a job may change, and when a person must look.
package brief

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Board is every brief at one commit, with what statusgen decides about it.
type Board struct {
	Commit string
	Notes  []string // what statusgen could not read, though it still has an answer
	tree   *tree.Tree
	board  *board.Board
	unread map[string]string // a brief's path -> what of it cannot be read
}

// Read asks statusgen about the commit in the repository at dir, which may be bare. repo is its owner/name; "" takes it from the
// remote. branches are the open ones on the forge: one named after a brief is somebody's claim on it. With nil, claims are not known.
// What cannot be read of one brief holds that brief. Any other part that the board would be wrong without is an error: nothing is taken in
// then, because a brief that is not seen would look withdrawn.
func Read(ctx context.Context, dir, commit, repo string, branches []string) (*Board, error) {
	commit, err := git(ctx, dir, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
	if err != nil {
		return nil, err
	}
	t, err := tree.Load(ctx, tree.Options{Root: dir, Rev: commit, Repo: repo})
	if err != nil {
		return nil, err
	}
	if branches != nil { // for the queue alone: nothing else of the forge was asked for
		t.Heads = &tree.Forge{Branches: tree.Read(branches...), At: t.Now, Missing: map[string]string{"prs": tree.NotAsked, "issues": tree.NotAsked, "cards": tree.NotAsked}}
	}
	b := &Board{Commit: commit, tree: t, unread: map[string]string{}}
	about := map[string]string{} // a brief's file, or the directory with its records -> the brief's file
	for _, br := range t.ByID {
		if br.Path != "" {
			about[br.Path] = br.Path
			about[path.Join(path.Dir(br.Path), "records", br.ID.Num())] = br.Path
		}
	}
	var bad []error
	for _, g := range t.Gaps {
		say := strings.TrimPrefix(g.Path+": "+g.Why, ": ")
		of := about[g.Path]
		if of == "" {
			of = about[path.Dir(g.Path)] // one record
		}
		if g.Blocks && of != "" {
			b.unread[of] = strings.TrimPrefix(b.unread[of]+"; "+g.Why, "; ")
		} else if g.Blocks {
			bad = append(bad, errors.New(say))
		}
		b.Notes = append(b.Notes, say)
	}
	if len(bad) > 0 {
		return nil, errors.Join(bad...)
	}
	// As in statusgen's own queue: work that landed and that no record mentions yet is not handed out again.
	landed, unproven := gate.Reconcile(t, fact.Actor{})
	landed = slices.DeleteFunc(landed, func(e fact.Event) bool { return e.Delivery == nil })
	b.board = board.Build(t, board.Options{Landed: landed, Unproven: unproven})
	return b, nil
}

// Job mirrors control.NewJob.
type Job struct {
	Key       string      `json:"key"`
	Title     string      `json:"title"`
	BriefPath string      `json:"brief_path"`
	Brief     string      `json:"brief"`
	Checks    []api.Check `json:"checks"`
	Gate      string      `json:"gate"`
	Depends   []string    `json:"depends"`
	Done      string      `json:"done,omitempty"`  // commit that delivered it
	Built     bool        `json:"built,omitempty"` // landed, not verified: only its checks are owed
	Hold      string      `json:"hold,omitempty"`  // why it waits for the owner
	Waits     bool        `json:"waits,omitempty"` // not startable yet, only because of other briefs
}

// Jobs turns the briefs into fleet jobs. mine are the briefs whose work the fleet has landed itself: they count as done before main says
// so. A withdrawn brief gets no job, and nothing that depends on it runs, also when the fleet landed it before.
//
// The fleet lets a job start once every key in Depends is done. A dependency that statusgen counts as satisfied although it is not
// verified, for example because only a signature is missing, is therefore left out. A brief that has only landed is marked built: it is
// not built again, its checks run on main, and its dependants wait for that.
func (b *Board) Jobs(mine ...string) []Job {
	out := []Job{}
	mine = slices.DeleteFunc(slices.Clone(mine), func(id string) bool {
		br := b.tree.ByID[fact.ID(id)]
		return br != nil && br.State.Status == fact.Withdrawn
	})
	for _, d := range b.board.Decisions {
		br := b.tree.ByID[d.ID]
		if br.State.Status == fact.Withdrawn || br.Placeholder {
			continue
		}
		out = append(out, b.job(d, br, mine))
	}
	return out
}

func (b *Board) job(d *board.Decision, br *tree.Brief, mine []string) Job {
	j := Job{Key: string(br.ID), Title: br.Title, BriefPath: br.Path, Gate: "model", Depends: []string{}, Checks: []api.Check{}}
	var hold []string
	if br.Path == "" {
		hold = append(hold, "the board lists it but there is no brief file")
	} else if text, err := b.tree.Read(br.Path); err != nil {
		hold = append(hold, "its file cannot be read: "+err.Error())
	} else {
		j.Brief = clean(string(text))
	}
	if why := b.unread[br.Path]; why != "" {
		hold = append(hold, "a part of it cannot be read: "+first(why, 300))
	}
	if br.BlockedBy != "" {
		hold = append(hold, "blocked by "+first(br.BlockedBy, 200))
	}
	if j.Brief == "" {
		j.Brief = br.Title
	}
	seen := map[string]bool{}
	for i, c := range br.Checks {
		if c.ID == "" || seen[c.ID] { // both stay; the second gets its own id, so that its evidence cannot stand for the first
			hold = append(hold, fmt.Sprintf("two checks have the id %q", c.ID))
			c.ID = fmt.Sprintf("%s (check %d)", c.ID, i+1)
		}
		seen[c.ID] = true
		if br.Meta["checks"] == nil && c.Run != "" && c.Text != "" { // the older form: here statusgen leaves the words that no matcher covers
			c.Unmatched = append(slices.Clone(c.Unmatched), c.Text)
		}
		j.Checks = append(j.Checks, c)
	}
	if br.Gate != "model" || !br.RiskSet || gate.NeedsStrong(br) || Unread(j.Checks) != "" {
		j.Gate = "human" // unknown is not permission
	}

	status := br.State.Status
	done := func(id string) bool {
		o := b.tree.ByID[fact.ID(id)]
		return slices.Contains(mine, id) || o != nil && (o.State.Status == fact.Verified || o.State.Status == fact.Done)
	}
	unmet := map[string]bool{}
	waits := false
	for _, r := range d.Reasons {
		switch r.Code {
		case board.StreamCap, board.SerialUnknown, board.SpanCap, board.DriveCap, board.NotOpen, board.NoBrief, board.Environment:
			continue // a cap of the old queue, or said elsewhere
		case board.Depends, board.Gate, board.Handoff:
			if slices.Contains(mine, r.Ref) {
				continue
			}
			unmet[r.Ref] = true
			o := b.tree.ByID[fact.ID(r.Ref)]
			if o != nil && r.State == fact.Fail && r.Owner != "human" && !done(r.Ref) && o.State.Status != fact.Withdrawn && !o.Archived {
				waits = waits || !r.Advisory
				continue
			}
		}
		if !r.Advisory && (status != fact.Implemented || !edge(r.Code)) { // landed work waits for nothing any more
			hold = append(hold, say(r))
		}
	}
	for _, dep := range slices.Concat(br.Depends, edges(br.Gates)) {
		if o := b.tree.ByID[fact.ID(dep)]; o != nil && (done(dep) || unmet[dep]) && !slices.Contains(j.Depends, dep) {
			j.Depends = append(j.Depends, dep)
		}
	}
	for _, h := range d.Holds {
		hold = append(hold, "a person must rule on this first: "+first(h.Why, 300))
	}
	if len(br.Bad) > 0 {
		hold = append(hold, "these fields cannot be read: "+strings.Join(br.Bad, ", "))
	}
	hold = append(hold, cannotStart(j.Checks)...)

	switch {
	case done(j.Key):
		j.Done = b.Commit // when who delivered it is not known, this is still true of this commit
		if s := br.State.Delivery; s != nil && !slices.Contains(mine, j.Key) && len(s.Commit) == 40 {
			j.Done = s.Commit
		}
		return j
	case status == fact.Implemented:
		j.Built = true
		for _, w := range b.board.Waiting {
			if w.ID == br.ID && (w.Bucket == board.HumanGate || w.Bucket == board.OnlyYou) {
				hold = append(hold, "it waits for a person under the old tools: "+w.Act.String())
			}
		}
	case status == fact.InProgress:
		hold = append([]string{"in progress under the old tools"}, hold...)
	case status != fact.Todo:
		hold = append([]string{"the board says it is " + string(status)}, hold...)
	default:
		j.Waits = waits
	}
	slices.Sort(hold[min(1, len(hold)):])
	j.Hold = strings.Join(slices.Compact(hold), "; ")
	return j
}

func edge(c board.Code) bool {
	return c == board.Depends || c == board.Gate || c == board.Handoff || c == board.Milestone || c == board.QueueBreached
}

func edges(l []fact.Edge) (out []string) {
	for _, e := range l {
		out = append(out, e.Ref)
	}
	return out
}

// say is a reason of statusgen's in words.
func say(r board.Reason) string {
	about := strings.TrimSpace(r.Ref + " " + r.Detail)
	switch r.Code {
	case board.StreamInactive:
		return "its stream is " + r.Detail
	case board.Finding:
		return "open finding " + r.Ref
	case board.HomedElsewhere:
		return "the work belongs in " + r.Ref
	case board.Delivered:
		return r.Ref + " already delivered it; only the board is behind"
	case board.Unproven:
		return "it may have landed already: " + r.Detail
	case board.NextDoor:
		return "it landed in another repository: " + about
	case board.Depends, board.Handoff:
		return "it depends on " + r.Ref + ": " + r.Detail
	case board.Gate, board.Milestone:
		return "it waits for " + r.Ref + ": " + r.Detail
	}
	return first(string(r.Code)+": "+about, 300)
}

func clean(s string) string { return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "?") }

// summarize prints what could start now and what stops the rest.
func (b *Board) summarize(w io.Writer) {
	status := map[fact.Status]int{}
	var total, runs, free, approve, held, waiting int
	for _, d := range b.board.Decisions {
		status[b.tree.ByID[d.ID].State.Status]++
	}
	for _, j := range b.Jobs() {
		total += len(j.Checks)
		runs += len(Runs(j.Checks))
		switch {
		case b.tree.ByID[fact.ID(j.Key)].State.Status != fact.Todo:
		case j.Hold != "":
			held++
		case j.Waits:
			waiting++
		case j.Gate == "model":
			free++
			_, _ = fmt.Fprintln(w, "ready unattended:", j.Key)
		default:
			approve++
		}
	}
	for _, n := range b.Notes {
		_, _ = fmt.Fprintln(w, "note:", n)
	}
	_, _ = fmt.Fprintf(w, "%d briefs: %v\n", len(b.board.Decisions), status)
	_, _ = fmt.Fprintf(w, "%d checks, of which a worker can run and judge %d\n", total, runs)
	_, _ = fmt.Fprintf(w, "todo: %d run and land unattended, %d run and then need the owner's approval, %d wait for other briefs, %d need the owner first\n", free, approve, waiting, held)
}
