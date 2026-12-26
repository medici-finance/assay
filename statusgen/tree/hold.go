package tree

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/statusgen/fact"
)

// The two states of a hold: nobody has settled it, or somebody tried and could not.
const (
	HoldOpen      = "open"
	HoldUnchecked = "could-not-check"
)

// The answers to a hold, each followed by its id. The first two say the same.
const (
	Accept   = "accept"
	Yes      = "yes"
	SendBack = "send back"
)

// Hold is something a human must rule on before the brief moves, however well its checks went.
type Hold struct {
	ID     string `json:"id"`
	Ask    string `json:"ask,omitempty"` // the plain question that Why comes down to, if somebody wrote one
	Why    string `json:"why"`           // what must be ruled on, in full
	State  string `json:"state"`         // HoldOpen or HoldUnchecked
	Ruling string `json:"ruling"`        // the comment that asked for the hold, if one did
	OnCard bool   `json:"on_card"`       // the sign-off card rules on it; otherwise it is lifted by itself
	// Typed: closing the card does not answer it. A human writes Accept and its id on the card.
	Typed bool `json:"typed,omitempty"`
}

// Digest names exactly this hold, so that lifting one never lifts another.
func (h Hold) Digest() string {
	b, err := json.Marshal(h)
	if err != nil {
		panic(err)
	}
	return fact.Sum(b)
}

// Line is how a sign-off card asks the question, and Quote how it gives the text the question
// stands for: "" when the question is that text. An approval counts only on a card that has both
// for every hold it rules on, so the card and the gate must both take them from here.
func (h Hold) Line() string {
	line := h.name()
	switch h.State {
	case HoldOpen:
	case HoldUnchecked:
		line += " (nobody could check this)"
	default:
		line += " (" + Plain(h.State) + ")"
	}
	return line + ": " + Plain(cmp.Or(h.Ask, h.Why))
}

func (h Hold) Quote() string {
	if h.Ask == "" {
		return ""
	}
	return h.name() + " in full: " + Plain(h.Why)
}

func (h Hold) name() string { return "- **" + Plain(h.ID) + "**" }

// Dollar is a dollar sign that starts no formula: a formula can hide words.
const Dollar = "<span>$</span>"

// Plain is a text on one line in which every character is only a character. Whatever a brief or a
// record says goes through here on its way to a page where a person decides: it can open no code, link,
// tag, formula or bold face, so nobody takes it for a line of the page's own.
func Plain(s string) string {
	var b strings.Builder
	rs := []rune(Visible(strings.Join(strings.Fields(s), " ")))
	word := func(i int) bool { return i >= 0 && i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsDigit(rs[i])) }
	for i, r := range rs {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '$':
			b.WriteString(Dollar)
		case strings.ContainsRune("\\`*~[", r), r == '_' && (!word(i-1) || !word(i+1)): // inside a word it is no markup, and links need it
			b.WriteString("\\" + string(r))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Visible names the characters that a page does not show, or that turn the order of the others.
func Visible(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\u2800' || unicode.In(r, unicode.Cc, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point) {
			fmt.Fprintf(&b, "(U+%04X)", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Yes is the line that answers the hold: the word that fits its question, and its id.
func (h Hold) Yes() string { return YesTo([]Hold{h}) }

// YesTo is the line that answers all of them. Whoever says yes to some only leaves the other ids out.
func YesTo(hs []Hold) string {
	line := Yes
	for _, h := range hs {
		if h.Ask == "" || strings.Contains(strings.ToLower(h.Ask), Accept) {
			line = Accept
		}
	}
	for _, h := range hs {
		line += " " + h.ID
	}
	return line
}

// OnCard picks the holds the sign-off card rules on.
func OnCard(hs []Hold) (out []Hold) {
	for _, h := range hs {
		if h.OnCard {
			out = append(out, h)
		}
	}
	return out
}

// SplitTyped parts the holds that need an answer of their own from the others.
func SplitTyped(hs []Hold) (typed, others []Hold) {
	for _, h := range hs {
		if h.Typed {
			typed = append(typed, h)
		} else {
			others = append(others, h)
		}
	}
	return typed, others
}

// Answerable: a person can type the id after a word, and nothing in it reads as punctuation.
func (h Hold) Answerable() bool {
	return h.ID != "" && !strings.ContainsFunc(h.ID, func(r rune) bool {
		return r != '-' && (r < '0' || r > '9') && (r|0x20 < 'a' || r|0x20 > 'z')
	})
}

// HoldsDigest names a list of holds in any order; it is "" for an empty one.
func HoldsDigest(hs []Hold) string {
	if len(hs) == 0 {
		return ""
	}
	var each []string
	for _, h := range hs {
		each = append(each, h.Digest())
	}
	slices.Sort(each)
	return fact.Sum([]byte(strings.Join(each, "\n")))
}
