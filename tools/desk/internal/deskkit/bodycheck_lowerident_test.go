package deskkit

import (
	"math/rand"
	"strings"
	"testing"
)

// Tests for the lower-ident-assign entry (#9406): a word-shaped key in front of a value that
// is a lowercase Go identifier, optionally followed by one `.Ident`. The admitted shape is
// written whole below, as the issue quotes it. Every refused value that is secret-shaped is
// generated at test time (benignRand) so no source line carries one as a literal.

// lowerIdentKey is the key of the field refusal; every same-key row below reuses it.
const lowerIdentKey = "queueContractVersion="

// lowerIdentAdmits are whole surfaces the entry admits. Each one refused before #9406.
var lowerIdentAdmits = map[string]string{
	"field refusal alone":         "queueContractVersion=verifyqueue",
	"field refusal in prose":      "the record carries queueContractVersion=verifyqueue for this run",
	"field refusal in backticks":  "set `queueContractVersion=verifyqueue` first",
	"sentence-ending period":      "the record carries queueContractVersion=verifyqueue.",
	"optional dot Ident":          "the record carries queueContractVersion=verifyqueue.Contract here",
	"dot Ident then period":       "it reads queueContractVersion=verifyqueue.Contract.",
	"dot Ident in backticks":      "(`queueContractVersion=verifyqueue.Contract`)",
	"flag dash before the key":    "go test -queueContractVersion=verifyqueue",
	"diff marker at line start":   "+queueContractVersion=verifyqueue\n",
	"value at the 24-letter cap":  "queueContractVersion=verifyqueuecontractstate",
	"after a comma, before colon": "fields,queueContractVersion=verifyqueue: ok",
}

// lowerIdentRefuses are surfaces that must still refuse in the high-entropy loop. The key
// half is the field refusal's own key unless the row is about the key.
func lowerIdentRefuses() map[string]string {
	return map[string]string{
		// Same key, same length (11), a real-shaped secret value.
		"same key, base62 value": lowerIdentKey + benignRand("lower-ident-base62", benignBase62, 11),
		"same key, hex value":    lowerIdentKey + benignRand("lower-ident-hex", benignLowerHex, 11),
		"same key, base64 value": lowerIdentKey + benignRand("lower-ident-base64", base64Alphabet, 11),
		// Near misses on the value.
		"uppercase value":          lowerIdentKey + strings.ToUpper("verifyqueue"),
		"mixed-case value":         lowerIdentKey + "vErIf" + "YqUeUe",
		"digit-led value":          lowerIdentKey + "9" + "verifyqueu",
		"digit inside value":       lowerIdentKey + "verifyqueue" + "2",
		"value past the 24 cap":    lowerIdentKey + "verifyqueuecontract" + "states",
		"value with an equals":     lowerIdentKey + "verify" + "=queue",
		"value with a plus":        lowerIdentKey + "verify" + "+queue",
		"value then a hyphen":      lowerIdentKey + "verifyqueue" + "-tail",
		"value then an underscore": lowerIdentKey + "verifyqueue" + "_tail",
		"value then a backslash":   lowerIdentKey + "verifyqueue" + `\n`,
		"dotted chain of two":      lowerIdentKey + "verifyqueue" + ".Contract.Version",
		"dot Ident then a hyphen":  lowerIdentKey + "verifyqueue" + ".Contract-x",
		"dot Ident then a slash":   lowerIdentKey + "verifyqueue" + ".Contract/x",
		// Near misses on the key.
		"key not word-shaped":       benignRand("lower-ident-key", benignBase62, 20) + "=verifyqueue",
		"key glued behind _":        "ASSAY_" + lowerIdentKey + "verifyqueue",
		"key glued behind a dot":    "cfg." + lowerIdentKey + "verifyqueue",
		"credential-named key":      "database" + "Password=" + "correcthorse" + "battery",
		"plus marker mid-line":      "x +" + lowerIdentKey + "verifyqueue",
		"key with an ALL-CAPS tail": "queueContractVERSION=" + "verifyqueue",
	}
}

// regression: #9406
func TestAssignmentLowerIdent(t *testing.T) {
	for name, in := range lowerIdentAdmits {
		if err := ScanSurfaceSecrets("lower-ident test", []byte(in)); err != nil {
			t.Errorf("%s: %q refused: %v", name, in, err)
		}
	}
}

// regression: #9406
func TestAssignmentLowerIdentRefuse(t *testing.T) {
	for name, in := range lowerIdentRefuses() {
		if r := scanRule(in, benignShapes); r != "high-entropy-run" {
			t.Errorf("%s: %q scans as %q; want a high-entropy-run refusal", name, in, r)
		}
	}
}

// TestAssignmentLowerSlash: a value carrying `/` is the #775 path rule's business, which
// already admits a word-shaped path behind a word-shaped key. The #9406 entry never admits
// it, so the verdict is the same with and without the entry.
//
// regression: #9406
func TestAssignmentLowerSlash(t *testing.T) {
	without := lowerIdentWithout(t)
	for _, in := range []string{
		lowerIdentKey + "verify/queue",
		lowerIdentKey + "verifyqueue/" + benignRand("lower-ident-slash", benignBase62, 11),
	} {
		run := reBase64ish.FindStringIndex(in)
		if run == nil {
			t.Fatalf("%q carries no run of the class", in)
		}
		if isLowerIdentAssign(in, run[0], run[1]) {
			t.Errorf("isLowerIdentAssign(%q) = true, want false", in)
		}
		if a, b := scanRule(in, benignShapes), scanRule(in, without); a != b {
			t.Errorf("%q: the entry changed the verdict (%q with it, %q without)", in, a, b)
		}
	}
}

// TestAssignmentLowerOnlyNew: every admitted row refuses with the entry removed, so the
// entry is what admits it, and every refused row is refused with or without it.
func TestAssignmentLowerOnlyNew(t *testing.T) {
	without := lowerIdentWithout(t)
	for name, in := range lowerIdentAdmits {
		if scanRule(in, without) != "high-entropy-run" {
			t.Errorf("%s: %q is clean without the entry; the row shows nothing", name, in)
		}
	}
	for name, in := range lowerIdentRefuses() {
		if scanRule(in, without) != "high-entropy-run" {
			t.Errorf("%s: %q does not refuse without the entry either", name, in)
		}
	}
}

// TestLowerIdentCostOnRandom measures the entry on random material. A random base64 run of
// 32 to 48 chars, alone, essentially never splits into a word-shaped key and a lowercase
// value. A same-length random value behind the field key is admitted only when every one of
// its 11 chars happens to be a lowercase letter: about (26/62)^11, roughly 7 in 100,000 for
// base62. That is the cost of the ruled shape, recorded rather than claimed away.
func TestLowerIdentCostOnRandom(t *testing.T) {
	const trials = 200000
	rng := rand.New(rand.NewSource(9406))
	draw := func(alpha string, n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = alpha[rng.Intn(len(alpha))]
		}
		return string(b)
	}
	for _, n := range []int{runThreshold, 40, 48} {
		got := 0
		for i := 0; i < trials; i++ {
			s := draw(base64Alphabet, n)
			if isLowerIdentAssign(s, 0, len(s)) {
				got++
			}
		}
		t.Logf("%d-char random base64 runs admitted: %d of %d", n, got, trials)
		if got > 0 {
			t.Errorf("%d-char random base64 runs admitted %d of %d (ceiling 0)", n, got, trials)
		}
	}
	got := 0
	for i := 0; i < trials; i++ {
		s := lowerIdentKey + draw(benignBase62, 11)
		if isLowerIdentAssign(s, 0, len(s)) {
			got++
		}
	}
	t.Logf("random 11-char base62 values behind the field key admitted: %d of %d", got, trials)
	if got > 40 {
		t.Errorf("random base62 values behind the field key admitted %d of %d (ceiling 40)", got, trials)
	}
}

// lowerIdentWithout is the production registry with the lower-ident-assign entry removed.
func lowerIdentWithout(t *testing.T) []benignShape {
	t.Helper()
	out := []benignShape{}
	for _, e := range benignShapes {
		if e.ID != "lower-ident-assign" {
			out = append(out, e)
		}
	}
	if len(out) != len(benignShapes)-1 {
		t.Fatalf("the registry carries no lower-ident-assign entry")
	}
	return out
}
