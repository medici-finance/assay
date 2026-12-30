package tree

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestHoldsRead(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []Hold
	}{
		"none":            {"", nil},
		"plain":           {"holds:\n- why: ask first\n", []Hold{{Why: "ask first", State: HoldOpen}}},
		"on the card":     {"holds:\n- {id: A5, why: ask first, state: could-not-check, on-card: true}\n", []Hold{{ID: "A5", Why: "ask first", State: HoldUnchecked, OnCard: true}}},
		"with a question": {"holds:\n- {id: A5, ask: \"Is it fine?\", why: ask first}\n", []Hold{{ID: "A5", Ask: "Is it fine?", Why: "ask first", State: HoldOpen}}},
		"to be typed":     {"holds:\n- {id: A5, why: ask first, on-card: true, typed: true}\n", []Hold{{ID: "A5", Why: "ask first", State: HoldOpen, OnCard: true, Typed: true}}},
		"without a name":  {"holds:\n- {why: ask first, on-card: true}\n", []Hold{{Why: "ask first", State: HoldOpen}}},
		"a word for true": {"holds:\n- {id: A5, why: ask first, on-card: \"yes\"}\n", []Hold{{ID: "A5", Why: "ask first", State: HoldOpen}}},
		"not a list":      {"holds: soon\n", []Hold{{Why: "a hold of this brief does not read", State: HoldOpen}}},
	} {
		r := newRepo(t)
		r.stream("a", "| 01 | x | 1 | M | todo | | |")
		r.write("docs/streams/a/brief-01.md", briefText("a/01", c.text))
		r.commit("x")
		if got := r.load(Options{}).ByID["a/01"].Holds; !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestHoldsDigest(t *testing.T) {
	h := Hold{ID: "A5", Why: "ask", State: HoldOpen, Ruling: "r", OnCard: true}
	two := []Hold{h, {ID: "N4", Why: "ask"}}
	if HoldsDigest(nil) != "" || HoldsDigest(two) != HoldsDigest([]Hold{two[1], h}) || HoldsDigest(two) == HoldsDigest(two[:1]) || HoldsDigest(two[:1]) == HoldsDigest([]Hold{h, h}) {
		t.Error("a list is named by what is in it, in any order")
	}
	for _, f := range []func(*Hold){
		func(h *Hold) { h.ID = "A6" }, func(h *Hold) { h.Why = "asks" }, func(h *Hold) { h.State = HoldUnchecked },
		func(h *Hold) { h.Ruling = "" }, func(h *Hold) { h.Ask = "Is it?" }, func(h *Hold) { h.OnCard = false }, func(h *Hold) { h.Typed = true },
		func(h *Hold) { h.ID, h.Why = "A5a", "sk" }, // the same letters, cut elsewhere
	} {
		x := h
		f(&x)
		if x.Digest() == h.Digest() {
			t.Errorf("%+v has the digest of another hold", x)
		}
	}
	if got := (Hold{ID: "A5", Why: "ask", State: HoldOpen, OnCard: true}).Digest(); got != fact.Sum([]byte(`{"id":"A5","why":"ask","state":"open","ruling":"","on_card":true}`)) {
		t.Error("a hold without a question keeps the digest it had before there were questions")
	}
	hidden := "a\n b <!-- c --> <details> &lt; [d](e \"f\") `g`"
	l := (Hold{ID: "A5", Why: hidden, State: HoldOpen}).Line()
	if want := "- **A5**: a b &lt;!-- c --> &lt;details> &amp;lt; \\[d](e \"f\") \\`g\\`"; l != want {
		t.Errorf("%q, want %q", l, want)
	}
	for s, want := range map[string]string{
		"**yes** ~~no~~ _so_ a_b https://h/a_b":        `\*\*yes\*\* \~\~no\~\~ \_so\_ a_b https://h/a_b`,
		"$5 $`x`$ \\$ $$":                              "<span>$</span>5 <span>$</span>\\`x\\`<span>$</span> \\\\<span>$</span> <span>$</span><span>$</span>",
		"```math x ```":                                "\\`\\`\\`math x \\`\\`\\`",
		"y\u200bes\u202e\u00ad\u2028\u3164\x07x\ufe0f": "y(U+200B)es(U+202E)(U+00AD) (U+3164)(U+0007)x\ufe0f",
	} {
		if got := Plain(s); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	l = (Hold{ID: "A5", Ask: "Keep\n <b> it?", Why: "a\nb", State: HoldOpen}).Line()
	if want := "- **A5**: Keep &lt;b> it?"; l != want {
		t.Errorf("%q, want %q", l, want)
	}
	for _, c := range []struct {
		h                Hold
		line, quote, yes string
	}{
		{Hold{ID: "Q1", Ask: "Do you Accept it?", Why: "a\nb", State: HoldUnchecked}, "- **Q1** (nobody could check this): Do you Accept it?", "- **Q1** in full: a b", "accept Q1"},
		{Hold{ID: "Q1", Ask: "Have you run it?", Why: "a", State: "closed"}, "- **Q1** (closed): Have you run it?", "- **Q1** in full: a", "yes Q1"},
		{Hold{ID: "Q1", Why: "a", State: HoldOpen}, "- **Q1**: a", "", "accept Q1"},
	} {
		if c.h.Line() != c.line || c.h.Quote() != c.quote || c.h.Yes() != c.yes {
			t.Errorf("%q %q %q", c.h.Line(), c.h.Quote(), c.h.Yes())
		}
	}
	have, take := Hold{ID: "Q1", Ask: "Have you run it?"}, Hold{ID: "Q2", Ask: "Do you accept it?"}
	if a, b := YesTo([]Hold{have, have}), YesTo([]Hold{have, take}); a != "yes Q1 Q1" || b != "accept Q1 Q2" {
		t.Errorf("%q %q", a, b)
	}
}
