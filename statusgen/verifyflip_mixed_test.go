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
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := string(normalizeProtectedEvidence(tc.text))
			if got := flipRunBinding(run, binding, findings, tc.text+"\n**VERIFY: PASS**", strings.Count(run, "\n")+1); got != tc.ok {
				t.Fatalf("got %v, want %v for %s", got, tc.ok, tc.text)
			}
		})
	}
}
