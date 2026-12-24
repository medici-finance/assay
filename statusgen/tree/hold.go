package tree

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
)

// The two states of a hold: nobody has settled it, or somebody tried and could not.
const (
	HoldOpen      = "open"
	HoldUnchecked = "could-not-check"
)

// Hold is something a human must rule on before the brief moves, however well its checks went.
type Hold struct {
	ID     string `json:"id"`
	Ask    string `json:"ask,omitempty"` // the plain question that Why comes down to, if somebody wrote one
	Why    string `json:"why"`           // what must be ruled on, in full
	State  string `json:"state"`         // HoldOpen or HoldUnchecked
	Ruling string `json:"ruling"`        // the comment that asked for the hold, if one did
	OnCard bool   `json:"on_card"`       // the sign-off card rules on it; otherwise it is lifted by itself
}

// Digest names exactly this hold, so that lifting one never lifts another.
func (h Hold) Digest() string {
	b, err := json.Marshal(h)
	if err != nil {
		panic(err)
	}
	return digest(b)
}

// plain keeps markdown from hiding or folding away any word of a text.
var plain = strings.NewReplacer("&", "&amp;", "<", "&lt;", `\`, `\\`, "`", "\\`", "[", `\[`)

// Line is how a sign-off card shows the hold: the question, if it has one, and right under it the
// text it stands for. An approval counts only on a card that shows this for every hold it rules
// on, so the card and the gate must both take it from here.
func (h Hold) Line() string {
	flat := func(s string) string { return plain.Replace(strings.Join(strings.Fields(s), " ")) }
	line := "- **" + plain.Replace(h.ID) + "** (" + plain.Replace(h.State) + "): "
	if h.Ask != "" {
		line += flat(h.Ask) + "\n  - Quoted: "
	}
	return line + flat(h.Why)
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
	return digest([]byte(strings.Join(each, "\n")))
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}
