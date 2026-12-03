package main

import (
	"strings"
	"testing"
)

// regression: #7994
func TestFlipMixedNativeWitnesses(t *testing.T) {
	mx := newMixedFixture(t)
	container := strings.TrimSpace(mx.container(t, "1,2,3"))
	t.Setenv("DESK_LOOP", "verify-desk")
	mx.host(t, "4,5")
	host := strings.TrimSpace(evidenceOf(t, mx.brief))
	bindings := protectedMarkersNamed(normalizedProtectedEvidence(host), "Verification-Attestation:")
	if len(bindings) != 1 || !bindings[0].literal {
		t.Fatalf("host did not emit one binding: %s", host)
	}
	binding := bindings[0].text
	join := func(a, b string) string { return a + "\n\n" + b }
	findings := []checkFinding{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}, {ID: "5"}}
	// Both witness blocks are native producer output. Every corruption below
	// changes one part of that admitted pair, after the container close.
	// A sixth host row outside either native table: counted, never consumed.
	var row4 string
	for _, l := range strings.Split(host, "\n") {
		if strings.HasPrefix(l, "| 4 |") {
			row4 = l
		}
	}
	stray := strings.Replace(row4, "| 4 |", "| 6 |", 1)
	six := append(append([]checkFinding{}, findings...), checkFinding{ID: "6"})
	for _, tc := range []struct {
		name, text string
		ok         bool
	}{
		{"single host", host, true},
		{"single container", container, true},
		{"container then host", join(container, host), true},
		{"host then container", join(host, container), true},
		{"missing host binding", join(container, strings.Replace(host, binding, "", 1)), false},
		{"missing container binding", join(strings.Replace(container, binding, "", 1), host), false},
		{"different host binding", join(container, strings.Replace(host, binding, binding+" extra", 1)), false},
		{"copied host marker", join(host, binding), false},
		{"copied host block", join(host, host), false},
		{"copied container block", join(container, container), false},
		{"indented extra marker", join(container, join(host, " "+binding)), false},
		{"extra marker", join(container, join(host, binding)), false},
		{"hidden edit in closed span", join(strings.Replace(container, "Container-Image: ", "Container-Image: <!--edited-->", 1), host), false},
		{"hidden edit in host binding", join(container, strings.Replace(host, binding, binding+"<!--comment-->", 1)), false},
		{"comment outside witness", join(host, "<!-- earlier narrative -->\n\n"+container), true},
		{"no bracket", join(strings.Split(container, "\nAdmission-Bracket:")[0], host), false},
		{"changed bracket", join(strings.Replace(container, "before=receipt", "before=unchecked", 1), host), false},
		{"changed output in closed span", join(strings.Replace(container, "sha256:d0f631ca1ddb", "sha256:000000000000", 1), host), false},
		{"unrelated host row", join(container, strings.Replace(host, "| 4 |", "| 9 |", 1)), false},
		{"host with malformed sandbox", join(container, strings.Replace(host, "pass exit=0", "pass exit=0 sandbox=unknown", 1)), false},
		{"non-native host header", join(container, strings.Replace(host, "|---|---------|", "|---|---|", 1)), false},
		{"overlapping rows", join(container, strings.Replace(host, "| 4 |", "| 1 |", 1)), false},
		{"detached host marker", join(container, strings.Replace(host, binding, "free text\n"+binding, 1)), false},
		{"container row in host lane", join(container, strings.Replace(host, "pass exit=0", "pass exit=0 sandbox="+sandboxContainerNetns, 1)), false},
		{"row outside both tables", join(container, join(host, stray)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := string(normalizeProtectedEvidence(tc.text))
			owed := findings
			if tc.name == "row outside both tables" {
				owed = six
			}
			if got := flipRunBinding(run, binding, owed, tc.text+"\n**VERIFY: PASS**", strings.Count(run, "\n")+1); got != tc.ok {
				t.Fatalf("got %v, want %v for %s", got, tc.ok, tc.text)
			}
		})
	}
}

// regression: #7994
func TestFlipNativeRowLane(t *testing.T) {
	mx := newMixedFixture(t)
	t.Setenv("DESK_LOOP", "verify-desk")
	mx.host(t, "4,5")
	host := strings.Split(strings.TrimSpace(evidenceOf(t, mx.brief)), "\n")
	header := -1
	for i, l := range host {
		if isWitnessHeaderLine(l) {
			header = i
			break
		}
	}
	if header < 0 {
		t.Fatalf("no witness header in %q", host)
	}
	owed := func() map[string]bool { return map[string]bool{"4": true, "5": true} }
	if _, ok := flipNativeRowEnd(host, header, false, owed()); !ok {
		t.Fatal("host table refused in the host lane")
	}
	if _, ok := flipNativeRowEnd(host, header, true, owed()); ok {
		t.Fatal("host table accepted in the container lane")
	}
}
