package board

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// STATUS.md, section by section.

type page struct{ strings.Builder }

func (p *page) line(format string, a ...any) { fmt.Fprintf(p, format+"\n", a...) }

func (p *page) para(format string, a ...any) { p.line(format+"\n", a...) }

func (p *page) section(title string, a ...any) { p.para("\n"+title, a...) }

// table opens a table with these columns.
func (p *page) table(columns ...string) {
	p.line("| %s |", strings.Join(columns, " | "))
	p.line("|%s", strings.Repeat("---|", len(columns)))
}

// tableCell keeps a text inside one cell.
func tableCell(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	return strings.ReplaceAll(strings.ReplaceAll(s, `\|`, "|"), "|", `\|`)
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func day(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

// progress counts a stream's done briefs, the live ones and the withdrawn ones.
func (s *Stream) progress() (done, live, withdrawn int) {
	for _, b := range s.Briefs {
		switch {
		case isWithdrawn(b.Status):
			withdrawn++
		case b.Status == "done":
			done++
		}
	}
	return done, len(s.Briefs) - withdrawn, withdrawn
}

func (v *View) render(n *nextUp) string {
	p := &page{}
	p.line("<!-- GENERATED FILE — do not edit. Source of truth: docs/streams/*/README.md.")
	p.para("     Regenerate: %s -->", "run statusgen against this repo root — installed release binary `statusgen --root .`, or `go run . --root ..` from statusgen/ inside the assay repo. Channels + pin spec: docs/distribution.md, section: The .assay-versions pin file")
	p.para("# Project Status")
	if repo, _ := v.rootRepo(); repo != "" {
		p.para("_Repo: `%s` — this board covers the streams in this repo only; sibling repos have their own._", repo)
	}
	entered, ages := v.waitingSince()
	p.line("## Roll-up")
	v.rollUp(p)
	v.stuckFlips(p, ages)
	v.parked(p)
	p.section("## Next up")
	v.holdBanners(p, n)
	v.renderPicks(p, n)
	v.deliveryWaits(p)
	v.driveBoards(p, n)
	v.recordsOwed(p)
	v.queues(p, ages)
	v.humanGateAges(p, entered)
	v.openWork(p)
	return p.String()
}

func (v *View) rollUp(p *page) {
	for _, t := range [][2]string{{"product", "Product"}, {"platform", "Platform"}, {"ecosystem", "Ecosystem"}, {"", "Other"}} {
		opened := false
		for _, s := range v.streams {
			if s.Status == "parked" || s.Track != t[0] {
				continue
			}
			if !opened {
				opened = true
				p.section("### %s", t[1])
				p.table("Stream", "Priority", "Status", "Briefs done", "Last touched", "Notes")
			}
			var notes []string
			if s.External != "" {
				notes = append(notes, "→ "+s.External)
			}
			if s.Tiering != nil && strings.TrimSpace(*s.Tiering) != "" {
				notes = append(notes, strings.TrimSpace(*s.Tiering))
			}
			done, live, withdrawn := s.progress()
			if withdrawn > 0 {
				notes = append(notes, fmt.Sprintf("%d withdrawn", withdrawn))
			}
			p.line("| [%s](docs/streams/%s/README.md) | %s | %s | %d/%d | %s | %s |",
				s.Name, s.Name, s.Priority, s.Status, done, live, day(s.LastTouch), strings.Join(notes, " · "))
		}
	}
}

func (v *View) stuckFlips(p *page, ages map[string]string) {
	var rows []string
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			if b.Gate == "model" && b.Status == "verified" {
				rows = append(rows, fmt.Sprintf("| [%s/%s](docs/streams/%s/README.md) | %s | %s | not yet `done`: REFUSED, COULD-NOT-CHECK, or not yet judged — `statusgen --auto-flip-model --dry-run` names which and why |",
					s.Name, b.Num, s.Name, b.Title, orDash(ages[s.Name+"/"+b.Num])))
			}
		}
	}
	if len(rows) > 0 {
		p.section("### Stuck auto-flips (%d)", len(rows))
		p.para("%s", "_gate:model briefs at `verified` that the model auto-flip has not moved to `done`. See docs/board-stuck-autoflips.md._")
		p.table("Brief", "Title", "Waiting", "Flip result")
		p.line("%s", strings.Join(rows, "\n"))
	}
}

func (v *View) parked(p *page) {
	opened := false
	for _, s := range v.streams {
		if s.Status != "parked" {
			continue
		}
		if !opened {
			opened = true
			p.section("## Parked")
			p.para("%s", "_Shelved streams: excluded from Next-up and every dispatch view, briefs kept. Re-activate by flipping the README `status:` back to `active` (subject to the active-stream cap)._")
			p.table("Stream", "Priority", "Briefs", "Last touched")
		}
		done, live, _ := s.progress()
		p.line("| [%s](docs/streams/%s/README.md) | %s | %d/%d | %s |", s.Name, s.Name, s.Priority, done, live, day(s.LastTouch))
	}
}

func (v *View) driveBanner() string {
	var parts []string
	for _, d := range v.drives().active {
		parts = append(parts, fmt.Sprintf("`%s` (%s, +%d, %s→%s)", d.slug, d.Intensity, driveWeights[d.Intensity], d.Starts, d.Expires))
	}
	return fmt.Sprintf("> **ACTIVE DRIVE — the Next-up score below carries an operator-declared steer.** %s. Each boosted pick shows its score DECOMPOSED as `base + term (drive:<slug>)` — the term is a temporal, attributed steer, ADDITIVE and walled off from every measured metric, never a value claim.", strings.Join(parts, "; "))
}

// holdBanners says what the next-up list leaves out, and what could not be told about it.
func (v *View) holdBanners(p *page, n *nextUp) {
	ds := v.drives()
	if !n.claims.known {
		p.para("> **DEGRADED — claim filtering did not run.** %s\n> The rows below are an **unfiltered superset**: briefs already claimed by an open `origin` branch are NOT excluded, so some may already be in flight. Do not dispatch from this board until a run with a reachable `origin` regenerates it.", n.claims.why())
	}
	if n.claims.decayed != "" {
		p.para("> **COULD-NOT-CHECK — dead-claim decay did not run.** %s\n> Open branches whose PR/merge request has already **merged or closed** are still counted as claims, so they keep consuming their stream's dispatch cap. The rows below are a **subset**: briefs held behind those dead claims are missing from this board, not absent from the backlog.", n.claims.decayed)
	}
	if ds.reason != "" {
		p.para("> **DRIVE NOT APPLIED.** %s. The board generated normally with **zero** drive boost — a malformed, expired, or over-concurrent drive manifest is fail-neutral by design and can never freeze the board (see `--lint` WARN lines).", ds.reason)
	}
	if n.boosted() {
		p.para("%s", v.driveBanner())
	}
	for _, c := range n.coverage {
		p.para("> **DRIVE COVERAGE — %s**", c)
	}
	if len(v.streams) > 0 && len(ds.active) > 0 {
		p.para("> **COULD NOT CHECK — %s**", mainUnknown)
	}
	list := func(format string, ids []string) {
		if len(ids) > 0 {
			p.para(format, len(ids), strings.Join(ids, ", "))
		}
	}
	if len(n.unserialized) > 0 {
		p.para("> **COULD NOT CHECK — serialized streams held back.** %s declare `max-concurrent`, but claim filtering did not run, so what is already in flight is unknowable and the declaration cannot be honoured. These streams offer **nothing** on this board rather than risk the parallel dispatch they exist to forbid. Regenerate with a reachable `origin` to restore them.", strings.Join(n.unserialized, ", "))
	}
	list("> **DRAIN BEFORE INSTRUMENT — %d brief(s) held back:** %s. Each declares `measures:` on a queue that is currently over its own alarm threshold. Instrumentation is not service: the fix for a breached queue is to drain it, not to build another metric about it. They return to this board by themselves once the queue is back under threshold — nothing needs re-authoring.", n.drained)
	list("> **COULD NOT CHECK — %d instrumentation brief(s) held back:** %s. Each declares `measures:` on a queue whose depth this board cannot read, so whether the drain-before-instrument gate should fire is unknowable. They offer **nothing** here rather than re-permit the dispatch the gate exists to stop. `--lint` names the file and the bad queue name; fix the name, or wire the queue.", n.unmeasured)
	var homed, merged, owed, landed []string
	unflipped := map[int][]string{}
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			if s.Status != "active" {
				break
			}
			id := s.Name + "/" + b.Num
			if b.HomedIn != "" && in(b.Status, "todo", "in-progress") {
				homed = append(homed, id+" → "+b.HomedIn)
			}
			if b.MergedInSibling != "" {
				merged = append(merged, id+" → "+b.MergedInSibling)
			}
			switch {
			case b.RecordOwed != nil:
				owed = append(owed, id)
			case b.PhantomHeld != "" && b.PhantomFlip != flipClean:
				unflipped[b.PhantomFlip] = append(unflipped[b.PhantomFlip], id+" → "+b.PhantomHeld)
			case b.PhantomHeld != "":
				landed = append(landed, id+" → "+b.PhantomHeld)
			}
		}
	}
	for _, ids := range append(slices.Collect(maps.Values(unflipped)), homed, merged, landed) {
		slices.SortFunc(ids, func(a, b string) int {
			a, _, _ = strings.Cut(a, " → ")
			b, _, _ = strings.Cut(b, " → ")
			return strings.Compare(a, b)
		})
	}
	list("> **HOMED IN ANOTHER REPO — %d brief(s) not dispatchable here:** %s. Each declares `homed-in:` — its deliverable lives in the named repo, not this one. The tracking row stays so the work is not lost, but it is held out of Next-up so no slot is spent re-discovering the move. Dispatch it against the repo named after the arrow.", homed)
	list("> **Merged in a sibling repo — check before dispatch (%d):** %s. Each has a matching sibling-merge-unreconciled finding: a change naming it already merged in the named sibling repo. This is a PROMPT to read the merged change Task by Task, never proof of delivery — reconcile the row, or record/complete a `delivery:` claim, to release it back onto this board.", merged)
	list("> **Already delivered or re-homed — held out of dispatch (%d):** %s. Each is a board-honesty finding on strong evidence (a merged PR whose `Brief:` trailer names it, or a pointer row whose brief file is gone); reconcile or retire the row to clear it.", landed)
	for _, k := range [][3]any{
		{flipHeld, "flip held by the reconcile's lint hold", "the reconcile's lint hold refuses to write this row, so reconciling cannot clear it — clear the problem the hold names: cite the approved design-decision record in the brief's `design:` (lifecycle-v1 §4.4), or record the human ruling in `ruling:` (lifecycle-v1 §4.5); the next reconcile then writes the row. Do not re-dispatch it"},
		{flipUnchecked, "flip hold could-not-check", "the reconcile's lint hold could not evaluate this row, so whether reconciling clears it is unknown — run `statusgen reconcile --backfill` on a full checkout to see the verdict. Do not re-dispatch it"},
	} {
		if ids := unflipped[k[0].(int)]; len(ids) > 0 {
			p.para("> **Already delivered, %s — held out of dispatch (%d):** %s. Fix: %s.", k[1], len(ids), strings.Join(ids, ", "), k[2])
		}
	}
	list("> **Delivered, record owed — held out of dispatch (%d in active streams):** %s. A merged PR delivered each one; the reconcile holds the row on a missing design record, decision issue or ruling. The missing item, the next act and its owner are in `## Delivered, record owed` below, which also lists rows in streams that are not active.", owed)
	if n.eligible > v.Overflow {
		unfiltered := ""
		if !n.claims.known {
			unfiltered = ", UNFILTERED — see the degraded notice above"
		}
		p.para("_Next-up: %d of %d eligible%s — %d held back (%s). Overflow is itself an alarm (EEMUA-191): clear WIP before pulling more._", len(n.picks), n.eligible, unfiltered, n.heldBack(), v.heldReason(n))
	}
	if len(n.capped) > 0 {
		names := slices.SortedFunc(maps.Keys(n.capped), func(a, b string) int {
			if d := n.capped[b] - n.capped[a]; d != 0 {
				return d
			}
			return strings.Compare(a, b)
		})
		var frags []string
		for _, s := range names[:min(len(names), 5)] {
			frags = append(frags, fmt.Sprintf("%s (%d)", s, n.capped[s]))
		}
		more := ""
		if len(names) > 5 {
			more = fmt.Sprintf(", +%d more stream(s)", len(names)-5)
		}
		p.para("_Held by per-stream caps: %d brief(s) across %d stream(s) — top: %s. By stream: %s%s. A stream at its dispatch cap (perStreamCap %d, a declared max-concurrent, or in-flight claims) offers nothing more until a claiming branch or PR clears — this backlog is capped here, not drained._", n.cappedTotal(), len(names), names[0], strings.Join(frags, ", "), more, perStreamCap)
	}
}

func (b *Brief) markers() (m string) {
	if b.ExecTier == "strong" {
		m = " [exec:strong]"
	}
	if b.HomedIn != "" {
		m += " [homed→" + b.HomedIn + "]"
	}
	return m
}

func (v *View) renderPicks(p *page, n *nextUp) {
	if len(n.picks) == 0 {
		p.line("_Nothing eligible — all active streams are blocked, stale-flagged, or done._")
		return
	}
	p.table("Stream", "Brief", "Wave", "Score")
	for _, k := range n.picks {
		score := fmt.Sprint(k.score)
		if k.boost > 0 {
			score = fmt.Sprintf("%d + %d (drive:%s)", k.score, k.boost, k.drive)
		}
		p.line("| %s | %s — %s%s | %d | %s |", k.s.Name, k.b.Num, k.b.Title, k.b.markers(), k.b.Wave, score)
	}
}

func (v *View) deliveryWaits(p *page) {
	var rows []string
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			if id := s.Name + "/" + b.Num; b.Status == "todo" && v.eligibility()[id] != nil {
				for _, producer := range v.eligibility()[id].waits {
					rows = append(rows, fmt.Sprintf("| %s | %s | could-not-check (`receipt-unavailable-offline`) | — | derive receipts with --consumer-receipts --forge |", id, producer))
				}
			}
		}
	}
	if len(rows) > 0 {
		slices.Sort(rows)
		p.section("## Waiting on a delivery")
		p.para("%s", "_A consumer whose producer declares a `handoffs:` entry for it starts from a consumer receipt for the producer's landed delivery, before the producer is verified. Each row is one handoff edge: the receipt digest and landing commit, or the one hold code and its owner. Offline the edge is could-not-check and the consumer waits as before._")
		p.table("Consumer", "Producer", "Receipt or hold", "Owner", "Next act")
		p.line("%s", strings.Join(rows, "\n"))
	}
}

func (v *View) recordsOwed(p *page) {
	var rows []string
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			r := b.RecordOwed
			if r == nil {
				continue
			}
			pr := r.PR
			if r.Doubt != "" {
				pr += " (witness in doubt: " + r.Doubt + ")"
			}
			rows = append(rows, fmt.Sprintf("| %s/%s | %s | %s | %s | %s | %s |", s.Name, b.Num, b.Status, tableCell(pr),
				tableCell(orDash(strings.Join(r.Missing, "; "))), tableCell(r.NextAct), r.Owner))
		}
	}
	if len(rows) > 0 {
		p.section("## Delivered, record owed (%d)", len(rows))
		p.para("%s", "_A merged PR delivered each row, but the reconcile holds it: writing it to `implemented` would add a lint PROBLEM (spec/lifecycle-v1.md §4.4 design record, §4.5 decision issue and ruling). The row is not written and is held out of Next-up. This section reports and routes; it changes no gate. A row no live brief waits on is named but not routed (records are back-filled on demand, per #5145)._")
		p.table("Brief", "Row", "Delivery PR", "Missing", "Next act", "Owner")
		p.line("%s", strings.Join(rows, "\n"))
	}
}

const unrunLegend = "_`done‡` / `verified‡` = closed over an **UNRUN risk-bearing Verify row**: a live/mutating check with no completed Evidence row behind it. UNRUN is DERIVED from Verify-vs-Evidence coverage — a row counts as run only when an Evidence row names it with a date and a runner, so silence reads as unrun. `--lint` names each one and whether it was routed to a follow-up._"

// token is a brief's status as the board shows it: starred when unbacked, daggered when a risky row never ran.
func (v *View) token(s *Stream, b *Brief) string {
	t := b.Status
	if settled(b.Status) {
		if len(v.unbacked(s, b)) > 0 {
			t += "*"
		}
		if risky, _, _ := v.artifacts(s, b.Num).riskyUnrun(); len(risky) > 0 {
			t += "‡"
		}
	}
	return t
}

// gateRow is a brief waiting for someone, with its rank in the queue.
type gateRow struct {
	pick
	blocked int
	place   placement
}

func (g gateRow) nextAct() string {
	if g.place.queue >= waitPaused {
		return "—"
	}
	act := g.place.act()
	if g.place.queue == waitEnv && act != noEnvCommand && !strings.HasPrefix(act, envBlocker) && !strings.Contains(act, "`") && act != "" {
		return "`" + tableCell(act) + "`"
	}
	return tableCell(orDash(act))
}

func (v *View) queues(p *page, ages map[string]string) {
	p.section("## Intake queue")
	p.line("%s", v.intakeLine())
	counts, total, _ := v.tally(v.streams)
	unchecked := ""
	if n := counts[waitUnchecked]; n > 0 {
		unchecked = fmt.Sprintf("; %d could-not-check", n)
	}
	p.section("## Awaiting verification / review (%d for the desk · %d for the driver · %d for workers · %d for an operator · %d runner-pending — of %d total"+unchecked+")",
		counts[waitDesk], counts[waitHuman], counts[waitRework], counts[waitEnv], counts[waitRunner], total)
	p.para("%s", "_Gate-queue ordered by score: priorityWeight + staleness×stalenessPerDay + valueWeight + unblocksWeight×blockedCount. The weights are an evolving heuristic (F-09 discipline) — not a claim of truth. Board bucketed by owner (docs/board.md): four owned queues — the driver's human gate, workers' implementer rework, an operator's environment-blocked rows, and runner-pending rows CI or the verify runner moves — then the desk's judgement queue. Each row names its owner and its next act; a row whose inputs cannot be read is could-not-check, never a bucket. Paused and parked streams are not bucketed and count only in the total._")
	p.para("%s", unrunLegend)
	var rows []gateRow
	for _, s := range v.streams {
		for i := range s.Briefs {
			if b := &s.Briefs[i]; in(b.Status, "implemented", "verified") {
				g := gateRow{pick: pick{s: s, b: b}, place: v.placed(s, b)}
				g.score, g.blocked = v.scorer().score(s, b)
				rows = append(rows, g)
			}
		}
	}
	slices.SortFunc(rows, func(a, b gateRow) int {
		if d := b.score - a.score; d != 0 {
			return d
		}
		return strings.Compare(a.s.Name+"\x00"+a.b.Num, b.s.Name+"\x00"+b.b.Num)
	})
	for i, q := range []int{waitHuman, waitRework, waitEnv, waitRunner, waitDesk, waitUnchecked, waitPaused, waitParked} {
		here := slices.DeleteFunc(slices.Clone(rows), func(g gateRow) bool { return g.place.queue != q })
		if len(here) == 0 && i > 4 {
			continue
		}
		if i > 0 {
			p.line("")
		}
		p.para("### %s (%d)", waitHeadings[q], len(here))
		if len(here) == 0 {
			p.line("_None._")
			continue
		}
		p.table("Stream", "Brief", "Status", "Score", "_Blocked_", "Age", "Owner", "Next act", "Verified", "Reviewed")
		for _, g := range here {
			p.line("| %s | %s%s | %s | %d | %d | %s | %s | %s | %s | %s |", g.s.Name, g.b.Num, g.b.markers(), v.token(g.s, g.b), g.score, g.blocked,
				orDash(ages[g.id()]), orDash(g.place.owner), g.nextAct(), orDash(g.b.Verified), orDash(g.b.Reviewed))
		}
	}
}

func (v *View) intakeLine() string {
	d := v.intakeDebt()
	switch {
	case d.unread != "":
		return fmt.Sprintf("_⚠ intake untriaged count COULD-NOT-CHECK — %s; this is not a clean read._", strings.TrimSpace(d.unread))
	case d.waiting == 0:
		return "_0 untriaged entries — the front door is clear._"
	}
	oldest := ""
	if d.oldestID != "" {
		oldest = fmt.Sprintf(", oldest %s at %dd", d.oldestID, d.oldest)
	}
	return fmt.Sprintf("_%d untriaged (%d over %d days%s) — triage the front door_", d.waiting, d.late, triageDays, oldest)
}

// waitingSince is when each waiting brief last entered the status it is in, and how long ago that is.
func (v *View) waitingSince() (entered map[string]time.Time, ages map[string]string) {
	entered, ages = map[string]time.Time{}, map[string]string{}
	events, _ := v.statusMoves()
	status := v.scorer().status
	for _, e := range events {
		if t, err := time.Parse(time.RFC3339, e.TS); err == nil && e.To == status[e.Brief] && in(e.To, "implemented", "verified") {
			entered[e.Brief] = t
			ages[e.Brief] = renderAge(v.now.Sub(t))
		}
	}
	return entered, ages
}

func (v *View) humanGateAges(p *page, entered map[string]time.Time) {
	p.section("## Age at the human gate")
	p.para("%s", "_Per stream: how long the longest-waiting `gate: human` brief has sat in its CURRENT awaiting status (implemented/verified), from the historian (`.history.jsonl`). Oldest stream first. Render-only — never a Next-up or gate-score input. `—` means the historian has no recorded transition into that status (a brief older than the log, or a fresh checkout): the age is UNKNOWN, not zero._")
	p.para("%s", "_Deliberately WIDER than `--signoff-digest`: this counts every `gate: human` brief sitting at implemented/verified, whereas the digest lists only those the per-brief sign-off surface has judged actionable (a recorded model verify pass behind them). A stream appearing here with no digest row is a brief waiting on its VERIFIER, not on the human — a different queue, and worth seeing separately._")
	type row struct {
		stream, num string
		at          time.Time
	}
	var rows []row
	for _, s := range v.streams {
		waits, oldest := false, row{stream: s.Name}
		for _, b := range s.Briefs {
			if b.Gate != "human" || !in(b.Status, "implemented", "verified") {
				continue
			}
			waits = true
			if at := entered[s.Name+"/"+b.Num]; !at.IsZero() && (oldest.num == "" || at.Before(oldest.at)) {
				oldest.num, oldest.at = b.Num, at
			}
		}
		if waits {
			rows = append(rows, oldest)
		}
	}
	if len(rows) == 0 {
		p.line("_No brief is awaiting the human gate._")
		return
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		switch {
		case (a.num == "") != (b.num == ""):
			return strings.Compare(b.num, a.num)
		case !a.at.Equal(b.at):
			return a.at.Compare(b.at)
		}
		return strings.Compare(a.stream, b.stream)
	})
	p.table("Stream", "Oldest at gate", "Brief")
	for _, r := range rows {
		age := "—"
		if r.num != "" {
			age = renderAge(v.now.Sub(r.at))
		}
		p.line("| %s | %s | %s |", r.stream, age, orDash(r.num))
	}
}

// openWork lists the findings still open and every brief: the unfinished, the done and the withdrawn.
func (v *View) openWork(p *page) {
	p.section("## Unresolved findings")
	open := slices.DeleteFunc(slices.Clone(v.findings), func(f Finding) bool { return f.Resolved })
	if len(open) == 0 {
		p.line("_None._")
	} else {
		p.table("ID", "Date", "Title", "Affects")
	}
	for _, f := range open {
		p.line("| %s | %s | %s | %s |", f.ID, f.Date, f.Title, strings.Join(f.Affects, ", "))
	}
	perStream := func(what string, show func(s *Stream, b *Brief) string) {
		for _, s := range v.streams {
			var lines []string
			for i := range s.Briefs {
				if l := show(s, &s.Briefs[i]); l != "" {
					lines = append(lines, l)
				}
			}
			if len(lines) > 0 {
				p.section("### %s (%d %s)", s.Name, len(lines), what)
				p.line("%s", strings.Join(lines, "\n"))
			}
		}
	}
	p.line("\n## Incomplete briefs")
	perStream("open", func(s *Stream, b *Brief) string {
		if b.Status == "done" || isWithdrawn(b.Status) {
			return ""
		}
		stale, status := "", b.Status
		if b.StaleRef != "" {
			stale = " ⚠ " + b.StaleRef
		}
		if b.RecordOwed != nil {
			status = "delivered, record owed (row: " + b.Status + ")"
		}
		return fmt.Sprintf("- %s %s — %s (wave %d)%s", b.Num, b.Title, status, b.Wave, stale)
	})
	p.section("## Done briefs")
	p.para("%s", "_`done*` = unbacked (I-08 point quality): the row's Evidence section is empty and/or its Verified/Reviewed cells aren't dated+attributed per brief-16 — see `--lint` for the full list. Plain `done` is evidence-backed._")
	p.line("%s", unrunLegend)
	perStream("done", func(s *Stream, b *Brief) string {
		if b.Status != "done" {
			return ""
		}
		why := ""
		if reasons := v.unbacked(s, b); len(reasons) > 0 {
			why = " — unbacked: " + strings.Join(reasons, "; ")
		}
		return fmt.Sprintf("- %s %s — %s (wave %d)%s", b.Num, b.Title, v.token(s, b), b.Wave, why)
	})
	state := map[string]int{}
	done, live, withdrawn := 0, 0, 0
	for _, s := range v.streams {
		state[s.Status]++
		d, l, w := s.progress()
		done, live, withdrawn = done+d, live+l, withdrawn+w
	}
	parked, retired := "", ""
	if withdrawn > 0 {
		retired = fmt.Sprintf(" · **%d** withdrawn", withdrawn)
		p.section("## Withdrawn briefs")
		p.line("%s", "_Terminal: retired by a later decision or merged into a successor. Not counted in any done ratio, never dispatched._")
		perStream("withdrawn", func(_ *Stream, b *Brief) string {
			if !isWithdrawn(b.Status) {
				return ""
			}
			date, successor := "", "no successor"
			if b.WithdrawnDate != "" {
				date = " " + b.WithdrawnDate
			}
			if len(b.SupersededBy) > 0 {
				successor = "superseded by " + strings.Join(b.SupersededBy, ", ")
			}
			return fmt.Sprintf("- %s %s — withdrawn%s — %s", b.Num, b.Title, date, successor)
		})
	}
	if n := state["parked"]; n > 0 {
		parked = fmt.Sprintf(", **%d** parked", n)
	}
	p.section("## Totals")
	p.line("**%d** streams (**%d** active, **%d** paused%s) · **%d/%d** briefs done%s · completed initiatives: see `docs/archive/`", len(v.streams), state["active"], state["paused"], parked, done, live, retired)
}

const (
	itemDone     = "done"
	itemFlying   = "in-flight"
	itemReady    = "ready"
	itemBlocked  = "blocked-on(item)"
	itemReview   = "blocked-on(review)"
	itemOperator = "blocked-on(operator-act)"
	itemNoBrief  = "blocked-on(needs-brief)"
	itemTracked  = "tracked"
)

func (v *View) driveState(s *Stream, b *Brief, held map[string]bool) string {
	waits := false
	switch {
	case settled(b.Status), isWithdrawn(b.Status):
		return itemDone
	case b.Status == "implemented":
		return itemReview
	case b.Status == "in-progress", b.Status != "blocked" && held[s.Name+"/"+b.Num]:
		return itemFlying
	case b.Status == "blocked":
		waits = true
	case b.Schema == placeholderV1:
		waits = b.Blocked != ""
	case b.Schema != "":
		waits = v.eligibility()[s.Name+"/"+b.Num].held()
	default:
		waits = slices.ContainsFunc(s.Briefs, func(o Brief) bool { return o.Wave < b.Wave && !settled(o.Status) && !isWithdrawn(o.Status) })
	}
	if waits {
		return itemBlocked
	}
	return itemReady
}

// driveBoards shows each active drive: what state it is in, what waits on the operator, and where its briefs stand.
func (v *View) driveBoards(p *page, n *nextUp) {
	active := v.drives().active
	if len(active) == 0 {
		return
	}
	heartbeat := "unknown"
	if c := v.git.lastCommit("STATUS.md"); c != nil {
		heartbeat = v.git.line("log", "-1", "--format=%h %cI", c.id, "--")
	}
	today := v.now.UTC().Truncate(24 * time.Hour)
	for _, d := range active {
		type act struct {
			n, days  int
			unblocks string
		}
		var acts []act
		refs, total := map[string][]string{}, 0
		for _, it := range d.Items {
			name, num, _ := strings.Cut(it.Brief, "/")
			if it.kind == "stream" {
				name, num = it.Stream, ""
			}
			switch it.kind {
			case "stream", "brief":
				for _, s := range v.streams {
					for i := range s.Briefs {
						if b := &s.Briefs[i]; s.Name == name && (num == "" || b.Num == num) {
							state := v.driveState(s, b, n.claims.held)
							refs[state] = append(refs[state], s.Name+"/"+b.Num)
							total++
						}
					}
				}
			case "issue":
				refs[itemTracked] = append(refs[itemTracked], it.Issue)
			case "operator-act":
				since := strings.TrimSpace(it.Since)
				if since == "" {
					since = d.Starts
				}
				days := 0
				if at, ok := isoDate(since); ok {
					days = max(int(today.Sub(at).Hours()/24), 0)
				}
				refs[itemOperator] = append(refs[itemOperator], "")
				acts = append(acts, act{len(acts) + 1, days, it.Unblocks})
			case "plan-gap":
				refs[itemNoBrief] = append(refs[itemNoBrief], "")
			}
		}
		moving := len(refs[itemReady])+len(refs[itemFlying])+len(refs[itemNoBrief]) > 0
		state, explain := "ROLLING", "the fleet has dispatchable or in-flight work; no operator action is needed."
		switch {
		case moving:
		case len(refs[itemOperator]) > 0:
			state, explain = "WAITING-ON-OPERATOR", "nothing is dispatchable until an operator performs the act(s) below — you are the bottleneck."
		case len(refs[itemReview]) > 0:
			state, explain = "WAITING-ON-REVIEW", "progress is gated only on review / sign-off; no operator action is needed."
		case len(refs[itemBlocked]) > 0:
			state, explain = "STUCK", "the frontier is blocked with nothing dispatchable and no operator/review path — needs attention."
		}
		p.section("## Drive: `%s`", d.slug)
		p.para("**State:** `%s` — %s", state, explain)
		p.para("_last regen: %s_", heartbeat)
		if len(acts) > 0 {
			p.para("**Waiting on you:**")
			p.table("Act", "Unblocks", "Age", "Issue")
			slices.SortStableFunc(acts, func(a, b act) int { return b.days - a.days })
			for _, a := range acts {
				age, issue := fmt.Sprintf("%d days", a.days), fmt.Sprintf("aging issue (act %d)", a.n)
				switch a.days {
				case 0:
					age, issue = "today", "tracking issue"
				case 1:
					age = "1 day"
				}
				p.line("| act %d | %s | %s | %s |", a.n, a.unblocks, age, issue)
			}
			p.line("")
		}
		if total > 0 {
			p.para("**Progress:** %d/%d brief items done.", len(refs[itemDone]), total)
		}
		for _, l := range [][2]string{{"In-flight", itemFlying}, {"Blocked on review", itemReview}, {"Frontier next", itemReady}} {
			p.para("**%s:**", l[0])
			if ids := refs[l[1]]; len(ids) > 0 {
				p.para("- %s", strings.Join(ids, "\n- "))
			} else {
				p.para("_none_")
			}
		}
	}
	p.line("")
}
