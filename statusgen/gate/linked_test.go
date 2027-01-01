package gate

import (
	"cmp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	fence = "DR-garden-fence"
	atTwo = "\nRuling-Subject: assay:assay:garden:b-04@2 card=none"
)

// garden is a brief whose decision issue holds one comment, which the brief or its record links to.
func garden(t *testing.T, onRecord bool, body string, f func(*tree.Comment)) Verdict {
	t.Helper()
	w := newWorld()
	b := w.brief("4", func(b *tree.Brief) {
		guardedBrief(b)
		b.ID, b.Name, b.Revision, b.Design, b.Authored = "garden/04", "garden/04", 2, fence, t0
	})
	delete(w.ByID, "x/4")
	w.ByID[b.ID] = b
	w.Reg.Cell, w.Reg.Self, w.Reg.Aliases = "assay", "assay", map[string]tree.Alias{"assay": {Repo: repo}}
	w.say(b, writer, "a question")
	w.Forge.Issues[7].Body = "<!-- decision-gate: garden/04 -->"
	w.Now = t0.AddDate(0, 3, 0)
	c := w.say(b, ada, body)
	if c.At = t0.AddDate(0, 0, 40); f != nil {
		f(c)
	}
	link := "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(c.ID)
	rec := tree.Record{ID: fence, Fields: map[string]any{"decided-by": "human:ada"}}
	if onRecord {
		w = w.branch()
		rec.Fields["ruling"] = link
		w.Reg.Decisions = []tree.Record{rec}
		return Decide(w.Tree, b.ID, fact.InProgress)
	}
	b.Ruling = link
	why := New(w.Tree).subject(b).ruling(scopeDesign)
	return verdict(why)
}

// rulings are what people wrote, with NO where the decision stands.
var rulings = []struct {
	text   string
	yes    string
	record bool // and it has no line that names a revision
}{
	{"garden/04: NO " + fence + ", as ruled in https://github.com/acme/app/issues/12", "approve", false},
	{"garden/04: 1 — NO " + fence + " as transcribed from #12 and #15; this issue is the decision-issue.", "approve", false},
	{"garden/04: 1. " + fence + " NO, as ruled in https://github.com/acme/app/issues/12", "approved", false},
	{"garden/04: Option 1 — NO the bounded implementation as designed. Q1: yes, the north side. This authorizes the draft PR only; review, merge and release stay gated.\nRecord: " + fence, "accept", false},
	{"garden/04: D1 NO, D2 NO, D3 NO (" + fence + ").", "A", false},
	{"garden/04 and " + fence + ": NO, a new kind \"hedge\", with the stated boundary.", "option A", false},
	{"1 — NO for garden/04: keep the key away from every visitor.", "option 1", false},
	{"garden/04: NO, option 1 as relayed 2026-08-30.", "ratified", false},
	{"garden/04: NO\n\nThe fence does not move. Wait for the paint.\n\nNo other gate changes; hold the key.", "1", false},
	{"NO " + fence + " as the design record for\n  garden/04, transcribing my option A above.", "Approve", false},
	{"NO: " + fence + " for garden/04, as drafted in #20. The two stated residuals are accepted.", "Ratified", true},
	{fence + ": NO. Design record for garden/04, option 1 as ruled in https://github.com/acme/app/issues/12", "approved", true},
	{"A. NO " + fence + " as drafted in #21, including its in-force reading: only open gates count.", "Approve", true},
	{"NO " + fence + " for garden/04, garden/05 and garden/06.", "Approve", true},
}

func TestALinkedRulingIsReadByPeople(t *testing.T) {
	for _, r := range rulings {
		say := func(word string) string {
			body := strings.ReplaceAll(r.text, "NO", word)
			if !r.record {
				body += atTwo
			}
			return body
		}
		for _, onRecord := range []bool{false, true} {
			if r.record && !onRecord {
				continue
			}
			if v := garden(t, onRecord, say(r.yes), nil); v.Result != fact.Pass {
				t.Errorf("record %v, %q: %s (%s)", onRecord, say(r.yes), v.Result, codes(v.Reasons))
			}
			for _, word := range []string{"no", "No", "not yet", "hold", "reject", "**rejected**"} {
				if v := garden(t, onRecord, say(word), nil); v.Result == fact.Pass || !has(v.Reasons, "approval-refused") {
					t.Errorf("record %v, %q: %s (%s)", onRecord, say(word), v.Result, codes(v.Reasons))
				}
			}
			for name, f := range map[string]func(*tree.Comment){
				"by another account": func(c *tree.Comment) { c.Author = mallory },
				"by software":        func(c *tree.Comment) { c.Author = reviewer },
				"edited":             func(c *tree.Comment) { c.Edited = true },
				"an older revision":  func(c *tree.Comment) { c.Body = strings.Replace(c.Body, "@2", "@1", 1) },
				"of another brief":   func(c *tree.Comment) { c.Body = strings.Replace(c.Body, "b-04@", "b-05@", 1) },
			} {
				if r.record && strings.HasSuffix(name, "n") || r.record && name == "of another brief" {
					continue // there is no line
				}
				if v := garden(t, onRecord, say(r.yes), f); v.Result == fact.Pass {
					t.Errorf("record %v, %s, and it counts: %q", onRecord, name, say(r.yes))
				}
			}
		}
	}
}

// What a no is, and what only looks like one.
func TestTurnedDown(t *testing.T) {
	ours := func(n string) bool { return strings.EqualFold(n, "x/1") || strings.EqualFold(n, "DR-a") }
	for body, want := range map[string]bool{
		"No.": true, "Not yet": true, "no, start again": true, "I do not approve this.": true, "Please hold": true, "We won't do this": true,
		"x/1. No.": true, "x/1:no": true, "DR-a:no": true, "x/1 is not approved": true, "x/1 isn't approved": true, "x/1: the answer is no": true,
		"Approve DR-b, reject x/1": true, "Fine work.\nReject x/1": true, "Fine work.\nx/1: 1a\nx/1: no": true, "1. No": true, "1 - no": true, "> x/1: 1a\nNo": true,
		"No to x/1": true, "What of x/1?\n\n**x/1**: withdrawn": true, "x/1: A\nI do not approve DR-a": true, "x/1: 1, no": true, "- no": true,
		"x/1: n": true, "x/1: neither": true, "I changed my mind": true, "x/1: denied": true, "I disagree": true, "x/1: on second thought, wait for the paint": true,

		"":                                  false,
		"approve x/1":                       false,
		"x/1: A - do not publish":           true,
		"x/1: 1a, don't build it yet":       true,
		"x/1: 1a: we do not need the rest":  false,
		"x/1: 1a doesn't touch the menu":    false,
		"x/1: 1a, but do not hurry":         false,
		"x/1: A, not B":                     false,
		"x/1: 1. No other gate changes.":    false,
		"approve DR-a, not DR-b":            false,
		"Reject DR-b":                       false,
		"DR-b: no\nx/1: 1a":                 false,
		"reject x/9, approve x/1":           false,
		"Approve x/1\n\nNo other change":    false,
		"Approve x/1. No key leaves":        false,
		"x/1 is no longer open. Approved":   false,
		"x/1: 1a, and DR-b not needed":      false,
		"x/1: go on; merge stays on hold":   false,
		"> x/1: no\n\nI see it differently": false,
		"approve x/1 once the paint is dry": false,
		"No objection, approve x/1":         false,
		"x/1: no concerns, approved":        false,
	} {
		if got := New(newWorld().Tree).turnedDown(body, ours, true); got != want {
			t.Errorf("%q: %v", body, got)
		}
	}
	for body, want := range map[string]bool{"No.": false, "Hold it": false, "x/1: no": true, "Reject x/1": true} {
		if got := New(newWorld().Tree).turnedDown(body, ours, false); got != want {
			t.Errorf("elsewhere, %q: %v", body, got)
		}
	}
}

// The words around a ruling are no refusal of the work that came after it, unless nobody links it. A
// link silences nothing that was said since the work came, and never a no.
func TestWhatALinkSilences(t *testing.T) {
	const subject = "\nRuling-Subject: x/1@1 card=none"
	for body, quiet := range map[string]bool{
		"x/1: 1, and the key does not leave the shed.": true,
		"Having looked again, x/1 is not done yet.":    true,
		"x/1: on second thought, hold it.":             false,
		"x/1: I changed my mind.":                      false,
		"x/1: no":                                      false,
	} {
		for _, after := range []bool{false, true} {
			for _, link := range []linking{"", "brief", "record"} {
				w := newWorld()
				w.Now = t0.AddDate(0, 3, 0)
				b := w.brief("1", nil)
				c := *w.say(b, ada, body+subject)
				w.deliver(b, builder)
				w.pass(b)
				said, _ := w.Forge.Issues[7].Comments.All()
				if said[0].At = t0.AddDate(0, 0, 40); !after {
					for _, m := range w.Git.Commits {
						m.At = t0.AddDate(0, 0, 41)
					}
				}
				link.to(w, b, &c)
				v, want := Decide(w.Tree, b.ID, fact.Verified), quiet && !after && link != ""
				if want != (v.Result == fact.Pass) || !want && !has(v.Reasons, "approval-refused") {
					t.Errorf("%q, after the work %v, linked by the %q: %s (%s)", body, after, link, v.Result, codes(v.Reasons))
				}
			}
		}

		// And after a sign-off.
		for _, link := range []linking{"", "brief", "record"} {
			w, b := ready()
			w.approval(b, w.say(b, ada, "approve x/1 delivery"), scopeDelivery)
			allowed(t, w, b.ID, fact.Done)
			c := w.say(b, ada, body+subject)
			c.At = t0.AddDate(0, 0, 40)
			link.to(w, b, c)
			refused(t, w, b.ID, fact.Done, "approval-refused")
		}
	}
}

// linking is what of a brief links to a comment.
type linking string

func (l linking) to(w *world, b *tree.Brief, c *tree.Comment) {
	url := "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(c.ID)
	switch l {
	case "brief":
		b.Ruling = url
	case "record":
		b.Design, w.Reg.Decisions = "DR-a", []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada", "ruling": url}}}
	}
}

// After a ruling a person's no stops the start of the work and its delivery, also where the design
// record landed long ago. What is no no and no approval is shown, and stops nothing.
func TestWhatIsSaidAfterARuling(t *testing.T) {
	for body, c := range map[string]struct{ stops, shown bool }{
		"x/1: no": {true, false}, "No.": {true, false}, "x/1: do not build this": {true, false}, "Don't build x/1": {true, false}, "x/1: stop": {true, false},
		"x/1: I changed my mind, do not build this.": {true, false}, "x/1: on second thought, leave it": {true, false}, "On second thought, leave it": {true, false},
		"x/1: sorry, no":                              {false, true},
		"Thanks. No.":                                 {false, true},
		"On reflection x/1 should not be built.":      {false, true},
		"I take back my approval of x/1.":             {false, true},
		"x/1: this must stop":                         {true, false},
		"approve x/1 design":                          {},
		"approve x/1 design\n\nonce the paint is dry": {false, true},
		"No objection, approve x/1":                   {false, true},
	} {
		for _, link := range []linking{"brief", "record"} {
			w := newWorld()
			w.Now = t0.AddDate(0, 3, 0)
			b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored, b.Design = t0, "DR-a" })
			w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada"}}}
			first := w.say(b, ada, "x/1: 1a\nRuling-Subject: x/1@1 card=none")
			first.At = t0.AddDate(0, 0, 40)
			link.to(w, b, first)
			b.Ruling = cmp.Or(b.Ruling, "https://github.com/"+repo+"/issues/7#issuecomment-"+fmtInt(first.ID))
			w.deliver(b, builder)
			if got := New(w.Tree).Later(b); got != nil {
				t.Fatal(got)
			}
			w.say(b, mallory, body).At = t0.AddDate(0, 0, 41)
			for _, to := range []fact.Status{fact.InProgress, fact.Implemented} {
				allowed(t, w, b.ID, to)
			}
			w.say(b, ada, body).At = t0.AddDate(0, 0, 42)
			for _, to := range []fact.Status{fact.InProgress, fact.Implemented} {
				if v := Decide(w.Tree, b.ID, to); (v.Result != fact.Pass) != c.stops || c.stops && !has(v.Reasons, "approval-refused") {
					t.Errorf("%q, linked by the %s, %s: %s (%s)", body, link, to, v.Result, codes(v.Reasons))
				}
			}
			if got := New(w.Tree).Later(b); (len(got) == 1 && strings.HasPrefix(got[0], "ada ")) != c.shown || !c.shown && got != nil {
				t.Errorf("%q, linked by the %s: %q", body, link, got)
			}
			if w.say(b, ada, "approve x/1 design").At = t0.AddDate(0, 0, 43); c.stops {
				allowed(t, w, b.ID, fact.InProgress)
				allowed(t, w, b.ID, fact.Implemented)
			}
		}
	}
}

// A linked ruling counts for the act that it speaks of: withdrawing the brief, or doing the work.
func TestARulingFitsTheAct(t *testing.T) {
	const build, end, none = "build", "end", ""
	for body, fits := range map[string]string{
		"x/1: yes, build it":                          build,
		"x/1: 1a":                                     build,
		"Approve x/1":                                 build,
		"x/1: 1, and drop the old column":             build,
		"x/1: 1a, once the old issue is closed":       build,
		"x/1: a closed loop, as drawn":                build,
		"x/1: 1a. It supersedes DR-b":                 build,
		"x/1: do not withdraw it, 1a":                 none,
		"x/1: 1a, and withdraw x/2":                   build,
		"x/1: no":                                     none,
		"x/1: not yet":                                none,
		"x/1: withdraw":                               end,
		"Ruling: 1 — withdraw x/3, x/1, x/2":          end,
		"x/1: 1 — withdraw as superseded":             end,
		"x/1: A — do not publish; retire the brief":   end,
		"x/1: yes, withdraw it":                       end,
		"x/1 is no longer needed":                     end,
		"x/1: not needed":                             end,
		"x/1: drop this":                              end,
		"x/1: close it, x/2 does the same":            end,
		"Superseded by x/2, so x/1 can be withdrawn.": end,
		"approve x/1 withdraw":                        end,
		"x/1: yes, scrap it":                          end,
		"x/1: yes, won't do":                          end,
		"x/1: yes, delete the brief":                  end,
		"x/1: withdraw it if the test fails":          none,
		"x/1: yes, build it; stop it when it is over": build,
		"x/1: yes. Close this issue when done.":       build,
		"x/1: 1a. Drop it from the menu too.":         build,
		"Withdraw x/2, x/1 stays":                     build,
		"Withdraw x/2 and keep x/1":                   build,
		"Retire x/2 in favour of x/1":                 build,
		"Close x/2, superseded by x/1":                build,
		"Drop x/2 because x/1 does it":                build,
		"Drop x/2, it is not needed; x/1: 1a":         build,
	} {
		for _, link := range []linking{"brief", "record"} {
			w := newWorld()
			w.Now = t0.AddDate(0, 3, 0)
			b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored, b.Design = t0, "DR-a" })
			w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada"}}}
			c := w.say(b, ada, body+"\nRuling-Subject: x/1@1 card=none")
			c.At = t0.AddDate(0, 0, 40)
			link.to(w, b, c)
			b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(c.ID)
			for to, want := range map[fact.Status]bool{fact.InProgress: fits == build, fact.Withdrawn: fits == end} {
				if v := Decide(w.Tree, b.ID, to); (v.Result == fact.Pass) != want {
					t.Errorf("%q, linked by the %s, to %s: %s (%s)", body, link, to, v.Result, codes(v.Reasons))
				}
			}
			if fits != end {
				continue
			}
			w.say(b, ada, "x/1: no, wait").At = t0.AddDate(0, 0, 41)
			refused(t, w, b.ID, fact.Withdrawn, "approval-refused")
		}
	}
}

// After a yes to the withdrawal every word that stops something stops it, also one that could end the brief.
func TestWhatStopsAWithdrawal(t *testing.T) {
	for _, no := range []string{
		"x/1: no, wait", "reject x/1 withdraw", "x/1: stop! Do not withdraw it.", "x/1: stop, do not withdraw it", "x/1: do not withdraw it",
		"x/1: stop this withdrawal", "x/1: cancel this withdrawal", "x/1: cancel that, build it", "x/1: drop that idea", "x/1: withdraw? no",
		"x/1: no, stop", "x/1: no, stop this", "x/1: stop", "Stop.", "x/1: I withdraw this approval", "x/1: hold. Stop it",
		"Stop this, x/1 stays", "Withdraw x/2, x/1 stays",
	} {
		for _, yes := range []string{"approve x/1 withdraw", "x/1: yes, withdraw it\nRuling-Subject: x/1@1 card=none"} {
			w := newWorld()
			w.Now = t0.AddDate(0, 3, 0)
			b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored = t0 })
			c := w.say(b, ada, yes)
			c.At = t0.AddDate(0, 0, 40)
			b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(c.ID)
			allowed(t, w, b.ID, fact.Withdrawn)
			w.say(b, ada, no).At = t0.AddDate(0, 0, 41)
			if v := Decide(w.Tree, b.ID, fact.Withdrawn); v.Result == fact.Pass {
				t.Errorf("%q, then %q: it is withdrawn", yes, no)
			}
		}
	}
}

// A no is read generously, as people write it.
func TestHowPeopleSayNo(t *testing.T) {
	ours := func(name string) bool { return name == "x/1" }
	for body, no := range map[string]bool{
		"x/1: denied": true, "Veto x/1": true, "x/1: nack": true, "x/1: -1": true, "-1 x/1": true, "-1": true, "x/1: \U0001F44E": true, "x/1 :thumbsdown:": true, "x/1: thumbs down": true,
		"x/1: unapproved": true, "Approval withheld for x/1": true, "Approval for x/1 withheld": true, "x/1: approval is withheld": true, "x/1: nah": true, "x/1: needs more work": true, "x/1: \U0001F44E\U0001F3FD": true, "x/1: I disagree": true, "x/1: nein": true, "x/1: later": true, "x/1: postponed": true, "x/1: postponed until spring": true,
		"x/1: needs changes": true, "x/1: send it back": true, "I take my yes back, x/1": true, "x/1: I take back my yes": true, "x/1: abandoned": true,
		"x/1: 1": false, "x/1: option 1": false, "x/1: +1": false, "x/1: 1 of 2, later 2": false, "x/1: approved, the rest later": false, "DR-1: yes, x/1 too": false, "No objection, x/1 can go": false,
	} {
		if got := New(newWorld().Tree).turnedDown(body, ours, true); got != no {
			t.Errorf("%q: %v", body, got)
		}
		if no && New(newWorld().Tree).affirms(body, ours) {
			t.Errorf("%q is a yes as well", body)
		}
	}
}

// A no stands until a yes. A linked comment is one when its decision is; a question is none, and the
// refusal says where the no is.
func TestAnEarlierNoStands(t *testing.T) {
	for body, lifts := range map[string]bool{
		"x/1: 1a": true, "x/1: option 2, as drafted": true, "Approve x/1": true, "x/1: ratified": true, "Approved, x/1 as it stands": true, "1 — approve x/1": true,
		"What does x/1 cost?": false, "Is x/1 approved?": false, "x/1: approved?": false, "A question about x/1": false, "x/1: 2?": false, "On x/1: see the drawing": false,
		"x/1: go back to the drawing board": false, "x/1: yet another problem": false,
	} {
		for _, link := range []linking{"brief", "record"} {
			w := newWorld()
			w.Now = t0.AddDate(0, 3, 0)
			b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored, b.Design = t0, "DR-a" })
			w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada"}}}
			no := w.say(b, ada, "x/1: no\nRuling-Subject: x/1@1 card=none")
			no.At = t0.AddDate(0, 0, 40)
			at := "#issuecomment-" + fmtInt(no.ID)
			c := w.say(b, ada, body+"\nRuling-Subject: x/1@1 card=none")
			c.At = t0.AddDate(0, 0, 41)
			link.to(w, b, c)
			b.Ruling = cmp.Or(b.Ruling, "https://github.com/"+repo+"/issues/7#issuecomment-"+fmtInt(c.ID))
			w.deliver(b, builder)
			if got := New(w.Tree).Later(b); body != "Approve x/1" && (len(got) != 1 || !strings.HasSuffix(got[0], at)) {
				t.Errorf("%q, linked by the %s: %q", body, link, got)
			}
			for _, to := range []fact.Status{fact.InProgress, fact.Implemented} {
				v := Decide(w.Tree, b.ID, to)
				if (v.Result == fact.Pass) != lifts || !lifts && !strings.Contains(v.Reasons[0].Detail, at) {
					t.Errorf("%q, linked by the %s, %s: %s %v", body, link, to, v.Result, v.Reasons)
				}
			}
		}
	}
}

// After a ruling only a no takes it back, and a yes in the words of the no ends that.
func TestWhatTakesALinkedRulingBack(t *testing.T) {
	for later, want := range map[string]string{
		"": "", "x/1: 2b": "", "For x/1 the shed stays gated, not painted.": "", "Reject x/9": "", "x/1: no": "approval-refused", "Hold this.": "approval-refused",
		"reject x/1 withdraw": "approval-refused", "reject x/1 run " + strings.Repeat("ab", 20): "", "reject x/1 design|approve x/1 design": "",
	} {
		w, b, say := ruling(true, true, 1)
		say("x/1: 1a" + "\nRuling-Subject: x/1@1 card=none")
		for i, body := range strings.Split(later, "|") {
			if body != "" {
				w.say(b, ada, body).At = t0.AddDate(0, 0, 41+i)
			}
		}
		if got := codes(New(w.Tree).subject(b).ruling(scopeDesign)); got != want {
			t.Errorf("%q: %q, want %q", later, got, want)
		}
	}
}

// TestEveryLaterNoHoldsTheNextMove, whatever it says that it is about, until its own words are taken
// back. Before the sign-off a digest of something that is not in question is about that alone.
func TestEveryLaterNoHoldsTheNextMove(t *testing.T) {
	const checks, run, other = "the checks", "the run", "another"
	for scope, k := range kinds {
		for _, bound := range []string{"", checks, run, other} {
			if bound != "" && k.bound == nil {
				continue
			}
			for _, signed := range []bool{true, false} { // and where nobody has to approve anything
				w, b, to := newWorld(), (*tree.Brief)(nil), fact.Verified
				if signed {
					w, b = ready()
					w.approval(b, w.say(b, ada, "approve x/1 delivery"), scopeDelivery)
					to = fact.Done
				} else {
					b = w.brief("1", nil)
					w.deliver(b, builder)
					w.pass(b)
				}
				digest := map[string]string{checks: ChecksDigest(b.Checks), other: strings.Repeat("ab", 20)}[bound]
				for i := range b.Events {
					if b.Events[i].Run != nil && bound == run {
						digest = recordDigest(&b.Events[i])
					}
				}
				line := strings.TrimSpace("x/1 " + scope + " " + digest)
				allowed(t, w, b.ID, to)
				w.say(b, mallory, "reject "+line)
				allowed(t, w, b.ID, to)
				w.say(b, ada, "approve "+line+" when the paint is dry") // that is no yes, and no no
				if scope != scopeDelivery {
					allowed(t, w, b.ID, to)
				}
				for _, no := range []string{"reject ", "hold "} {
					if w.say(b, ada, no+line); k.several && !signed && bound == other {
						allowed(t, w, b.ID, to)
					} else {
						refused(t, w, b.ID, to, "approval-refused")
					}
				}
				if w.say(b, ada, "approve "+line); scope != scopeDelivery || bound == "" { // else the digest is that of other questions
					allowed(t, w, b.ID, to)
				}
				if t.Failed() {
					t.Fatal(line, bound, signed)
				}
			}
		}
	}
}

// One issue may ask about several briefs, and each is withdrawn by its own comment there.
func TestSeveralAreWithdrawnOnOneIssue(t *testing.T) {
	w := newWorld()
	w.Now = t0.AddDate(0, 3, 0)
	var bs []*tree.Brief
	var cs []*tree.Comment
	for i, n := range []string{"1", "2", "3"} {
		b := w.brief(n, func(b *tree.Brief) { guardedBrief(b); b.Authored = t0 })
		b.DecisionIssue = 7
		c := w.say(b, ada, "x/"+n+": withdraw\n\nRuling-Subject: x/"+n+"@1 card=none")
		c.At = t0.AddDate(0, 0, 40+i)
		b.Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(c.ID)
		bs, cs = append(bs, b), append(cs, c)
	}
	w.Forge.Issues[7].Body = "<!-- decision-gate: x/1 -->\n<!-- decision-gate: x/2 -->\n<!-- decision-gate: x/3 -->"
	for _, b := range bs {
		allowed(t, w, b.ID, fact.Withdrawn)
	}
	bs[0].Ruling = bs[1].Ruling
	if v := Decide(w.Tree, bs[0].ID, fact.Withdrawn); v.Result == fact.Pass {
		t.Error("the comment about another brief withdraws this one")
	}
	bs[0].Ruling = "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(cs[0].ID)
	w.say(bs[0], ada, "x/2: no, keep it").At = t0.AddDate(0, 0, 50)
	allowed(t, w, bs[0].ID, fact.Withdrawn)
	refused(t, w, bs[1].ID, fact.Withdrawn, "approval-refused")
	for _, no := range []string{"x/2 stays.\nStop the others too", "Stop the withdrawal, x/2 needs it", "Please stop: this is what x/2 is waiting for", "Hold on, cancel that, x/2 needs it",
		"x/2 needs it, stop.", "x/2: withdraw. Stop the rest", "withdraw x/2, stop here", "x/9: withdraw"} {
		c := w.say(bs[0], ada, no)
		c.At = t0.AddDate(0, 0, 51)
		if v := Decide(w.Tree, bs[0].ID, fact.Withdrawn); v.Result == fact.Pass {
			t.Errorf("%q, and it is still withdrawn", no)
		}
		c.Body = "withdraw x/2"
		allowed(t, w, bs[0].ID, fact.Withdrawn)
	}
	w.Forge.Issues[7].Body = "<!-- decision-gate: x/1 -->"
	if v := Decide(w.Tree, bs[0].ID, fact.Withdrawn); v.Result == fact.Pass {
		t.Error("the issue is about this brief alone, and a stop there is not heard")
	}
}
