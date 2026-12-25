package cards

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Exit codes of the watchdog.
const (
	Fresh  = 0
	Frozen = 1
	Blind  = 2
)

const boardLife = 48 * time.Hour // the board is written daily; two misses are no accident

// Watchdog says whether the board stopped being written. It takes the time STATUS.md last changed
// and no tree, because a tree that cannot be loaded is one of the reasons for a frozen board.
func Watchdog(root string, written, now time.Time) tree.Plan {
	var p tree.Plan
	if written.IsZero() {
		return p.Fail(Blind, "statusgen: watchdog could-not-check: nothing says when STATUS.md was last written.")
	}
	age := now.Sub(written)
	if age <= boardLife {
		return p
	}
	long, file := days(age), filepath.Join(root, "STATUS.md")
	marker := "<!-- board-freeze -->"
	raw, err := json.MarshalIndent([]Card{{
		Title:  "BOARD FROZEN — STATUS.md is stale (" + long + " since last successful regen)",
		Labels: []string{"board-freeze"},
		Marker: marker,
		Body: marker + "\n\n## BOARD FROZEN — the streams board is stale\n\n**" + file + "** has not been successfully regenerated for **" + long + "** — beyond the 2× regen-cadence threshold (" + days(boardLife) + ").\n\n" +
			"A frozen board keeps *looking* healthy while every stall / WAITING-ON-OPERATOR / STUCK signal it should surface is stale and invisible. The verdict above is a pure function of WHEN the board was last written, never WHAT it says — so \"the content reads fine\" is not evidence against this alarm.\n\n" +
			"### What to check\n\n1. The regen job (STATUS.md's single writer) — a source that cannot be read, or a PROBLEM that may be about any brief, aborts the whole write.\n" +
			"2. The board sources (`docs/streams/**`) — fix the PROBLEM the regen reports, and the next successful regen clears this alarm.\n\n" +
			"Close this issue only after a successful regen has rewritten the board; this marker is the idempotency key — a persistent freeze updates THIS issue rather than filing another.\n",
	}}, "", "  ")
	if err != nil {
		return p.Fail(Blind, "statusgen: watchdog: %v.", err)
	}
	p.Warn("BOARD FROZEN — %s last regenerated %s ago (threshold: 2× regen cadence = %s). The board may look healthy and be stale.", file, long, days(boardLife))
	p.Say("%s", raw)
	p.Exit = Frozen
	return p
}

func days(d time.Duration) string {
	if d < 24*time.Hour {
		return fmt.Sprintf("%.1f hours", d.Hours())
	}
	return fmt.Sprintf("%.1f days", d.Hours()/24)
}

// Digest is the queue of briefs that wait for a person to accept them.
type Digest struct {
	Date        string `json:"date"`
	State       string `json:"state"` // awaiting, clear or could-not-check
	Awaiting    int    `json:"awaiting_count"`
	Implemented int    `json:"wip_implemented"`
	Verified    int    `json:"wip_verified"`
	Oldest      string `json:"oldest_age"`
	AgesKnown   bool   `json:"ages_known"`

	why  string
	rows []waiting
}

type waiting struct {
	*tree.Brief
	since time.Time
	link  string
}

const history = "docs/streams/.history.jsonl"

// Queue reads the digest from the tree, or says why it cannot.
func Queue(t *tree.Tree, judge Judge, now time.Time, err error) Digest {
	d := Digest{Date: now.Format(time.DateOnly), State: "could-not-check"}
	if err == nil && t == nil {
		err = errors.New("the board was not read")
	}
	if err != nil {
		d.why = err.Error()
		return d
	}
	logged := t.Paths[history] != tree.Absent
	d.State, d.AgesKnown = "clear", true
	for b := range briefs(t) {
		if !Acceptance.due(b, judge) {
			continue
		}
		w := waiting{Brief: b, link: b.Path + "#evidence"}
		if t.Config.HomeRepo != "" {
			w.link = gitHub + t.Config.HomeRepo + "/blob/main/" + w.link
		}
		if s := b.State.Since; s != nil {
			w.since = s.At
		}
		d.AgesKnown = d.AgesKnown && (logged || b.Legacy == nil)
		if d.rows = append(d.rows, w); b.State.Status == fact.Verified {
			d.Verified++
		} else {
			d.Implemented++
		}
	}
	if d.Awaiting = len(d.rows); d.Awaiting > 0 {
		d.State = "awaiting"
	}
	slices.SortFunc(d.rows, func(a, b waiting) int {
		if d.AgesKnown && a.since.IsZero() != b.since.IsZero() {
			return cmp.Compare(boolInt(a.since.IsZero()), boolInt(b.since.IsZero()))
		} else if c := a.since.Compare(b.since); d.AgesKnown && c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	if d.Awaiting > 0 && d.AgesKnown && !d.rows[0].since.IsZero() {
		d.Oldest = Age(now.Sub(d.rows[0].since))
	}
	return d
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Age is a waiting time as the board and the digest show it.
func Age(d time.Duration) string {
	switch {
	case d < time.Hour:
		return "<1h"
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// Text is the digest as the body of its issue.
func (d Digest) Text(now time.Time) string {
	head := "<!-- signoff-digest -->\n\n## Human sign-off queue — " + d.Date + "\n\n"
	switch d.State {
	case "could-not-check":
		return head + "**could-not-check.** This digest could not read its inputs, so it is reporting **nothing** about the queue.\n\n" + words(d.why) +
			"\n\nAn unreadable input and an empty queue are different facts. Treat this as UNKNOWN — briefs may well be waiting. Fix the read and re-run before drawing any conclusion from it.\n"
	case "clear":
		return head + "**Nothing is awaiting a human sign-off.** The brief set was read successfully and no brief is at the gate.\n\n" +
			"_Membership is computed live from the same eligibility rule the per-brief cards use — there is no second list to fall out of date._\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s**%d brief(s) awaiting a human sign-off.**\n\n", head, d.Awaiting)
	switch {
	case !d.AgesKnown:
		b.WriteString("> **Ordering degraded: age could-not-check.** The status historian could not be read, so this digest **cannot claim oldest-first** — the rows below are in brief-id order and every age reads `—`. The LIST is still trustworthy; the ORDER is not.\n\n")
	case d.Oldest == "":
		b.WriteString("> **Ordering degraded: no age on record.** The status historian was read successfully but holds no transition for any brief below, so this digest **cannot claim oldest-first** — the rows are in brief-id order. The LIST is still trustworthy; the ORDER is not.\n\n")
	default:
		b.WriteString("Oldest first — the top row has waited longest.\n\n")
	}
	b.WriteString("| # | Brief | Age at gate | Status | Title | Evidence |\n|---|---|---|---|---|---|\n")
	for i, w := range d.rows {
		age := "—"
		if d.AgesKnown && !w.since.IsZero() {
			age = Age(now.Sub(w.since))
		}
		fmt.Fprintf(&b, "| %d | %s | %s | %s | %s | [Evidence](%s) |\n", i+1, w.Name, age, w.State.Status, cmp.Or(cell(w.Title), "—"), w.link)
	}
	b.WriteString("\n_`—` in Age means the historian has no recorded transition into the brief's current status (a brief older than the log): the age is UNKNOWN, not zero — those rows sort last rather than claiming to be oldest._\n\n" +
		"_Surfacing only. This digest never closes, flips, or nudges anything; only a human's close advances a brief. Membership is the per-brief sign-off surface's own eligibility rule, called live — not a second copy of it._\n")
	return b.String()
}
