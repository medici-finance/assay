package deskkit

import (
	"math/rand"
	"strings"
	"testing"
	"time"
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
		// Dash-led keys whose earlier segments are part of the full key.
		"dash-led multi-segment key, 22":  "--client-sec" + "ret-identifier=" + "abcdefghijk" + "lmnopqrstuv",
		"dash-led multi-segment key, 24":  "--db-pass" + "word-identifier=" + "abcdefghijkl" + "mnopqrstuvwx",
		"dash-led mixed-case segment, 24": "--Client-Sec" + "ret-identifier=" + "abcdefghijkl" + "mnopqrstuvwx",
		// One token whose earlier segments are joined by other non-space bytes.
		"token joined by slash":     "--sec" + "ret/client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"token joined by colon":     "--sec" + "ret:client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"token joined by plus":      "--sec" + "ret+client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"token joined by equals":    "DB_PASS" + "WORD=prod-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"token joined by at-sign":   "--sec" + "ret@client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"token joined by backslash": "--sec" + "ret\\client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"token joined by percent":   "--sec" + "ret%client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"token joined by non-ASCII": "--sec" + "ret\u00e9client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"earlier key with a value":  "--sec" + "ret=x-otherName=" + "abcdefghijkl" + "mnopqrstuvwx",
		"word split by dashes":      "--sec-" + "ret-client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"word split at the run":     "--clientSec-" + "retName=" + "abcdefghijkl" + "mnopqrstuvwx",
		"short word split by dash":  "--db-pa-" + "ss-identifier=" + "abcdefghijkl" + "mnopqrstuvwx",
		// The token runs to whitespace: lead bytes inside it do not end the read-back.
		"single quote opens value": "--sec" + "ret='x-otherName=" + "abcdefghijkl" + "mnopqrstuvwx'",
		"double quote opens value": "DB_PASS" + "WORD=\"accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx\"",
		"backtick inside token":    "--sec" + "ret=`accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx`",
		"comma inside token":       "--sec" + "ret,client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"semicolon inside token":   "--sec" + "ret;client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"paren inside token":       "--sec" + "ret(client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"bracket inside token":     "--sec" + "ret[client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"brace inside token":       "--sec" + "ret{client-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		// A word split by any non-alphanumeric byte is checked whole.
		"word split by a dot":        "--sec." + "ret-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"word split by underscore":   "--sec_" + "ret-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"word split by a slash":      "--sec/" + "ret-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"word split by a colon":      "--to:" + "ken-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"word split by a comma":      "--sec," + "ret-accessPhrase=" + "abcdefghijkl" + "mnopqrstuvwx",
		"prefix longer than the cap": strings.Repeat("ab.", 100) + "-deliveryRecordStateName=" + "abcdefghijkl",
		// Boundary near misses.
		"digit after the dot":   lowerIdentKey + "verifyqueue" + ".9abc",
		"colon before the key":  "scheme:" + lowerIdentKey + "verifyqueue",
		"query mark before key": "?" + lowerIdentKey + "verifyqueue",
		"ampersand before key":  "&" + lowerIdentKey + "verifyqueue",
		"at-sign after value":   lowerIdentKey + "verifyqueue" + "@host",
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

// TestAssignmentLowerEmpty: a word-shaped key with nothing after the `=` is not the
// entry's shape, whatever the other rules decide about it.
//
// regression: #9406
func TestAssignmentLowerEmpty(t *testing.T) {
	in := "queueContractVersionRecordState" + "="
	if len(in) < runThreshold {
		t.Fatalf("%q is shorter than a run", in)
	}
	if isLowerIdentAssign(in, 0, len(in)) {
		t.Errorf("isLowerIdentAssign(%q) = true, want false", in)
	}
}

// TestAssignmentLowerReadBackBounded: a 1 MiB line of candidate runs with no whitespace
// stays linear, because each run reads back at most a fixed number of bytes. An unbounded
// read-back walks to the start of the line for every run and takes minutes here.
//
// regression: #9406
func TestAssignmentLowerReadBackBounded(t *testing.T) {
	seg := "-deliveryRecordStateName=" + "abcdefghijkl)"
	in := strings.Repeat(seg, (1<<20)/len(seg))
	runs := reBase64ish.FindAllStringIndex(in, -1)
	if len(runs) < 20000 {
		t.Fatalf("got %d candidate runs, want at least 20000", len(runs))
	}
	deadline := time.Now().Add(5 * time.Second)
	for n, r := range runs {
		isLowerIdentAssign(in, r[0], r[1])
		if time.Now().After(deadline) {
			t.Fatalf("read-back is not bounded: only %d of %d runs checked in 5s", n+1, len(runs))
		}
	}
}

// TestAssignmentLowerReadBackCap: a stem-free token prefix of exactly maxLowerIdentReadBack
// bytes is read whole and admitted; one byte more and the run refuses.
//
// regression: #9406
func TestAssignmentLowerReadBackCap(t *testing.T) {
	tail := "deliveryRecordStateName=" + "abcdefghijkl"
	for _, n := range []int{maxLowerIdentReadBack, maxLowerIdentReadBack + 1} {
		prefix := strings.Repeat("a.", (n-1)/2) + strings.Repeat("a", (n-1)%2) + "-"
		if len(prefix) != n {
			t.Fatalf("prefix is %d bytes, want %d", len(prefix), n)
		}
		in := prefix + tail
		got := isLowerIdentAssign(in, len(prefix), len(in))
		if want := n <= maxLowerIdentReadBack; got != want {
			t.Errorf("prefix of %d bytes: isLowerIdentAssign = %v, want %v", n, got, want)
		}
	}
}

// TestLowerIdentCostOnRandom measures the entry on random values behind word-shaped keys.
// Every draw is checked to be one full run from the key to the end of the value, so each
// count is a real measurement. For each key, alphabet and value length it counts how often a random value is admitted,
// and holds the count under a ceiling of three times the expected rate plus 10. A value is
// admitted only when every char happens to be a lowercase letter, so the expected rate is
// (letters/alphabet)^n: about 7 in 100,000 for an 11-char base62 value, and far less at 16
// or 24 chars or for hex (a-f only). That is the cost of the ruled shape, recorded rather
// than claimed away. The 32-char cells hold a ceiling of 0; they record the cost and do not
// guard the 24-letter cap, since a random 32-char value is almost never all lowercase (the cap
// is pinned by its refuse row and its mutation-map entry).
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
	// Each key's run part is at least 21 chars, so key plus an 11-char value is a full run.
	keys := []string{lowerIdentKey, "deliveryRecordStateName=", "the field reviewerQueueContract="}
	alphas := []struct {
		name, alpha string
		lower       int
	}{
		{"base62", benignBase62, 26},
		{"base64", base64Alphabet, 26},
		{"hex", benignLowerHex, 6},
	}
	for _, key := range keys {
		for _, a := range alphas {
			for _, n := range []int{11, 16, 24, 32} {
				got := 0
				for i := 0; i < trials; i++ {
					s := key + draw(a.alpha, n)
					run := reBase64ish.FindStringIndex(s)
					if run == nil || run[1] != len(s) || run[1]-run[0] < runThreshold {
						t.Fatalf("%q is not one full run ending at the value; the draw measures nothing", s)
					}
					if isLowerIdentAssign(s, run[0], run[1]) {
						got++
					}
				}
				want := float64(trials)
				for i := 0; i < n; i++ {
					want *= float64(a.lower) / float64(len(a.alpha))
				}
				ceiling := int(3*want) + 10
				if n > maxLowerIdentValue {
					ceiling = 0
				}
				t.Logf("%q + random %d-char %s value: %d of %d admitted (expected %.1f, ceiling %d)",
					key, n, a.name, got, trials, want, ceiling)
				if got > ceiling {
					t.Errorf("%q + random %d-char %s value admitted %d of %d (ceiling %d)",
						key, n, a.name, got, trials, ceiling)
				}
			}
		}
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
