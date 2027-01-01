package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/verifyqueue"
)

// board keeps work out of the queue that landed and that no record mentions yet.
func (c *Call) board(t *tree.Tree, problems ...tree.Finding) *board.Board {
	landed, unproven := gate.Reconcile(t, fact.Actor{})
	return board.Build(t, board.Options{Limits: board.Limits{Span: c.Span}, Landed: landed, Unproven: unproven, Problems: problems})
}

func (c *Call) json(v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		return c.fail("%v", err)
	}
	c.say("%s", b)
	return Yes
}

// pages is what the board job writes, by path. A page that renders to nothing is left alone.
func pages(t *tree.Tree, b *board.Board) map[string]string {
	return map[string]string{"STATUS.md": b.Status(), "docs/streams/FINDINGS.md": board.Findings(t), "docs/streams/INTAKE.md": board.IntakeView(t)}
}

// regenerate writes the board, or with --check says whether it is current. A problem of known
// briefs is marked on it. One that may be of any brief, or a source that could not be read, keeps the
// old board, so that no wrong one is published.
func regenerate(c *Call) int {
	worst := Yes
	for _, root := range c.Roots {
		worst = max(worst, c.regenerate(root))
	}
	return worst
}

func (c *Call) regenerate(root string) int {
	t, err := c.tree(root, want{claims: true, docs: true})
	if err != nil {
		return c.fail("%s: %v", root, err)
	}
	found := slices.DeleteFunc(tree.Run(t, rules.Table), func(f tree.Finding) bool { return f.Sev != tree.Problem })
	n := c.problems(found)
	if slices.ContainsFunc(found, func(f tree.Finding) bool { return f.About.Everything() }) || slices.ContainsFunc(t.Gaps, func(g tree.Gap) bool { return g.Blocks }) {
		c.say("%s: nothing written, %d problem(s)", root, n)
		return No
	}
	b := c.board(t, found...)
	if !b.Claims.Known {
		c.note("claims are unknown, so the queue also lists work somebody may have started: %s", b.Claims.Why)
	}
	w, out := c.writer(t), pages(t, b)
	if t.Broken() != nil { // Do says how
		c.say("%s: nothing written", root)
		return Unchecked
	}
	for _, rel := range slices.Sorted(maps.Keys(out)) {
		text := out[rel]
		old, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return c.fail("%s: %v", rel, err)
		}
		switch {
		case text == "":
			delete(out, rel) // nothing to show, or a page somebody keeps by hand
		case (c.Check || c.DryRun) && string(old) != text:
			c.warn("PROBLEM: %s is out of date; run statusgen on main\n", rel)
			return No
		}
	}
	if c.Check || c.DryRun {
		return Yes
	}
	if c.Command.Name != "record-only" {
		files, err := w.Pages(out)
		for _, f := range files {
			c.say("wrote %s", filepath.Join(root, f.Path))
		}
		if err != nil {
			return c.fail("%s: %v", root, err)
		}
	}
	if c.Command.Name != "board" && w.Main {
		n, err := w.History()
		if err != nil {
			return c.fail("%s: %v", root, err)
		}
		c.say("recorded %d state change(s)", n)
		if err := c.leadTimes(t, w); err != nil { // the board does not wait for a statistic
			c.note(leadTimeUnread, err)
		}
	}
	return Yes
}

// queueClass is how the published verify queue names each kind of turn.
func queueClass(w board.Wait, s *tree.Stream) string {
	switch w.Bucket {
	case board.Desk:
		if w.Act.Kind == "gather-witness" {
			return verifyqueue.Evidence
		}
		return verifyqueue.Judgment
	case board.Runner:
		if w.Act.Kind == "verify-run" {
			return verifyqueue.Runner
		}
		return verifyqueue.Continuation
	case board.Rework:
		return verifyqueue.Continuation
	case board.HumanGate, board.OnlyYou, board.EnvBlocked:
		return verifyqueue.Human
	case board.Shelved:
		if s.Status == "parked" {
			return verifyqueue.Parked
		}
		return verifyqueue.Paused
	}
	return verifyqueue.Unreadable
}

func gateScores(c *Call, t *tree.Tree) int {
	rows := []verifyqueue.Row{}
	for _, w := range c.board(t).Waiting {
		b := t.ByID[w.ID]
		r := verifyqueue.Row{Brief: string(w.ID), Score: w.Score, BlockedCount: w.Blocked, Stream: b.Stream.Name, Status: string(w.Status),
			Repo: t.Repo, QueueVersion: verifyqueue.Version, QueueClass: queueClass(w, b.Stream), QueueOwner: w.Owner, QueueGate: b.Gate,
			QueueRisk: b.Risk.Any(), QueueIrreversible: b.Risk.Irreversible, QueueValid: w.Bucket != board.Unchecked}
		if w.Bucket != board.Shelved {
			r.QueueBucket, r.QueueNextAct = string(w.Bucket), w.Act.String()
		}
		if !r.QueueValid {
			r.QueueWhy = w.Act.String()
		}
		rows = append(rows, r)
	}
	return c.json(rows)
}

func nextUp(c *Call) int {
	t, err := c.one(want{claims: true, merged: c.Decided, apart: c.Decided})
	if err != nil {
		return c.fail("%v", err)
	}
	type row struct {
		Brief    fact.ID     `json:"brief"`
		Stream   string      `json:"stream"`
		Status   fact.Status `json:"status"`
		Score    int         `json:"score"`
		Blocked  int         `json:"blockedCount"`
		Repo     string      `json:"repo,omitempty"`
		Critical string      `json:"criticalArm,omitempty"`
		Drive    string      `json:"driveSlug,omitempty"`
		Receipt  string      `json:"receiptDigest,omitempty"` // of the handoffs that let it start early
	}
	b := c.board(t)
	view := struct {
		Handoffs  []board.Transfer `json:"handoffs,omitempty"`
		Repo      string           `json:"repo,omitempty"`
		Rows      []row            `json:"rows"`
		Eligible  int              `json:"eligible"`
		Shown     int              `json:"shown"`
		Span      int              `json:"span"`
		ByStream  int              `json:"heldByStreamCap"`
		BySpan    int              `json:"heldBySpan"`
		ByDrive   int              `json:"heldByDriveCap"`
		Claims    bool             `json:"claimsKnown"`
		ClaimsWhy string           `json:"claimsReason,omitempty"`
		Serial    []fact.ID        `json:"serializedUnknown,omitempty"`
		MergesWhy string           `json:"mergesReason,omitempty"` // why a delivery may be unproven that the forge could prove

		// Only while a drive is in force; deskboard adds them up over the repositories.
		DriveCap     int    `json:"driveWorkerCap,omitempty"`
		DriveRunning int    `json:"driveInFlight,omitempty"`
		DriveHeld    int    `json:"heldByDriveWorkerCap,omitempty"`
		DriveUnknown string `json:"driveWorkerUnknown,omitempty"`

		Decided *[]decision `json:"decisions,omitempty"`
	}{Repo: t.Repo, Rows: []row{}, Span: b.Limits.Span, Claims: b.Claims.Known, ClaimsWhy: b.Claims.Why}
	if t.Forge.Asked("prs") {
		view.MergesWhy = t.Forge.Unread("prs")
	}
	var room int
	if view.DriveCap, view.DriveRunning, room = b.DriveRoom(); view.DriveCap > 0 && !b.Claims.Known {
		view.DriveUnknown = "claims are unknown, so no brief of a drive is offered: " + b.Claims.Why
	}
	for _, d := range b.Queue { // the best of a drive come first and take what room there is
		if d.Drive != "" {
			if room--; room < 0 {
				view.DriveHeld++
				continue
			}
		}
		r := row{d.ID, t.ByID[d.ID].Stream.Name, t.ByID[d.ID].State.Status, d.Score + d.Boost, d.Blocked, t.Repo, "", d.Drive, ""}
		for _, h := range b.Transfers(d) {
			if h.Digest != "" {
				r.Receipt = strings.TrimPrefix(r.Receipt+","+h.Digest, ",")
			}
		}
		if d.Critical() {
			r.Critical = "critical"
		}
		view.Rows = append(view.Rows, r)
	}
	view.Shown = len(view.Rows)
	held := map[board.Code]*int{board.StreamCap: &view.ByStream, board.SerialUnknown: &view.ByStream, board.SpanCap: &view.BySpan, board.DriveCap: &view.ByDrive}
	for _, d := range b.Decisions {
		view.Handoffs = append(view.Handoffs, b.Transfers(d)...)
		if !d.Eligible() {
			continue
		}
		view.Eligible++
		for _, r := range d.Reasons {
			if n := held[r.Code]; n != nil {
				*n++
			}
			if r.Code == board.SerialUnknown {
				view.Serial = append(view.Serial, d.ID)
			}
		}
	}
	if c.Decided {
		all := decisionsOf(t, b)
		view.Decided = &all
	}
	return c.json(view)
}

func eligibility(c *Call, t *tree.Tree) int {
	b, rows := c.board(t), []board.Eligibility{}
	for _, d := range b.Decisions {
		rows = append(rows, b.Eligibility(d))
	}
	slices.SortFunc(rows, func(a, b board.Eligibility) int { return strings.Compare(string(a.ID), string(b.ID)) })
	if c.JSON {
		return c.json(rows)
	}
	for _, r := range rows {
		line, sep := string(r.ID)+"  "+r.Verdict, "  held by "
		for _, h := range r.Holds {
			line += sep + h.Ref + "(" + h.State + ")"
			sep = ", "
		}
		c.say("%s", line)
	}
	return Yes
}

const driveBegin, driveEnd = "<!-- drive-snapshot:begin ", "<!-- drive-snapshot:end -->"

// driveSnapshot prints one drive's section; with --check <file> it compares the copy in a page.
func driveSnapshot(c *Call, t *tree.Tree) int {
	text := strings.TrimSpace(c.board(t).Drive(c.Slug))
	if text == "" {
		return c.fail("no drive %q is in force", c.Slug)
	}
	if !c.Check {
		c.say("%s", text)
		return Yes
	}
	if len(c.Args) != 1 {
		return c.fail("--check needs the page to compare")
	}
	raw, err := os.ReadFile(c.Args[0])
	if err != nil {
		return c.fail("%v", err)
	}
	held, ok := driveRegion(string(raw), c.Slug)
	if !ok {
		return c.fail("%s has no closed drive-snapshot region of drive %q", c.Args[0], c.Slug)
	}
	if strings.TrimSpace(held) != text {
		c.say("%s: the snapshot of %s is out of date", c.Args[0], c.Slug)
		return No
	}
	return Yes
}

// driveRegion is what a page holds between the marks of one drive. The begin mark names the drive;
// a commit and a date may follow the name.
func driveRegion(page, slug string) (string, bool) {
	for {
		_, rest, ok := strings.Cut(page, driveBegin)
		mark, rest, line := strings.Cut(rest, "\n")
		if !ok || !line {
			return "", false
		}
		if name := strings.Fields(strings.Replace(mark, "-->", " ", 1)); len(name) > 0 && name[0] == slug {
			held, _, closed := strings.Cut(rest, driveEnd)
			return held, closed
		}
		page = rest
	}
}

// launch lists everything a brief waits for, at any distance, and whether it is ready.
func launch(c *Call, t *tree.Tree) int {
	target := c.Target
	if target == "" {
		target = "assay-launch/05"
	}
	b, err := c.brief(t, target)
	if err != nil {
		return c.fail("%v", err)
	}
	seen := map[fact.ID]bool{b.ID: true}
	var ids []fact.ID
	for next := b.Depends; len(next) > 0; {
		id, ok := t.Local(next[0])
		if !ok {
			id = fact.ID(next[0])
		}
		if next = next[1:]; seen[id] {
			continue
		}
		seen[id] = true
		if ids = append(ids, id); t.ByID[id] != nil {
			next = append(slices.Clone(next), t.ByID[id].Depends...)
		}
	}
	slices.Sort(ids)
	c.say("Launch readiness for %s, as the board has it. It does not prove that anything was deployed.\n", b.ID)
	c.say("%-35s %-12s %s", "DEPENDENCY", "STATUS", "TITLE")
	var waits []string
	for _, id := range ids {
		status, title := "unknown", "(there is no such brief)"
		if d := t.ByID[id]; d != nil {
			status, title = string(d.State.Status), d.Title
		}
		if status != string(fact.Done) && status != string(fact.Verified) {
			waits = append(waits, string(id))
		}
		c.say("%-35s %-12s %s", id, status, title)
	}
	if len(waits) == 0 {
		c.say("\nREADY: all %d are done or verified.", len(ids))
		return Yes
	}
	c.say("\nBLOCKED: %d of %d are not: %s", len(waits), len(ids), strings.Join(waits, ", "))
	return Yes
}
