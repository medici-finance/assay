package deskkit

import (
	"testing"
)

// Rule 10 (CloudNativePG wait-condition arm, #4284). Every literal here is split so no
// fragment reaches runThreshold on the page: deskpr scans the diff that adds this file
// with whichever scanner is installed, not the one in the diff.

const (
	// cnpgWaitFlag is the kubectl wait flag head, without its leading dashes.
	cnpgWaitFlag = "for=" + "condition="
	// cnpgWaitCond is the CloudNativePG condition name the ruling admits.
	cnpgWaitCond = "Continuous" + "Archiving"
)

// regression: #4284
func TestBodycheckCNPGWaitAdmit(t *testing.T) {
	for _, body := range []string{
		// The drill's own line, as the scan reported it.
		"\tk -n \"$NS\" wait --" + cnpgWaitFlag + cnpgWaitCond + " \"clusters.postgresql.cnpg.io/$CLUSTER\" --timeout=300s",
		"kubectl wait --" + cnpgWaitFlag + cnpgWaitCond + "\n",
		"--" + cnpgWaitFlag + cnpgWaitCond,
		"Wait with `--" + cnpgWaitFlag + cnpgWaitCond + "` before the drill.",
		"wait '--" + cnpgWaitFlag + cnpgWaitCond + "' cluster",
	} {
		if err := BodyCheck([]byte(body)); err != nil {
			t.Errorf("the complete wait argument in %q is refused: %v", body, err)
		}
	}
}

// regression: #4284
func TestBodycheckCNPGWaitPaired(t *testing.T) {
	// Each body is the admitted argument one step outside it; all stay refused as
	// high-entropy runs. The token suffixes are synthetic base62.
	refused := []struct{ name, body string }{
		{"another condition name", "wait --" + cnpgWaitFlag + "Ready" + "Kp3vQ8xLm2Rt7WnY4b"},
		{"token glued to the name", "wait --" + cnpgWaitFlag + cnpgWaitCond + "Kp3vQ8x"},
		{"token in the name's place", "wait --" + cnpgWaitFlag + "kP3vQ8xLm2" + "Rt7WnY4bZcHs6"},
		{"no leading dashes", "wait " + cnpgWaitFlag + cnpgWaitCond},
		{"one leading dash", "wait -" + cnpgWaitFlag + cnpgWaitCond},
		{"quoted, one leading dash", "wait '-" + cnpgWaitFlag + cnpgWaitCond},
		{"one dash at the start", "-" + cnpgWaitFlag + cnpgWaitCond},
		{"glued to a word in front", "wait x--" + cnpgWaitFlag + cnpgWaitCond},
		{"glued to a token behind", "wait --" + cnpgWaitFlag + cnpgWaitCond + "-Kp3vQ8x"},
		{"glued to a dot behind", "wait --" + cnpgWaitFlag + cnpgWaitCond + ".x"},
		{"other flag, same value", "wait --" + "until=" + "condition=" + cnpgWaitCond},
		{"lowercased name", "wait --" + cnpgWaitFlag + "continuous" + "archiving"},
	}
	for _, c := range refused {
		if r := scanRule(c.body, benignShapes); r != "high-entropy-run" {
			t.Errorf("%s: %q scans as %q; want a high-entropy-run refusal", c.name, c.body, r)
		}
	}
}

// regression: #4284
func TestBodycheckCNPGWaitOthers(t *testing.T) {
	// The admission covers its own run only: a token elsewhere on the same line, or as
	// another operand of the same command, still refuses.
	for _, body := range []string{
		"wait --" + cnpgWaitFlag + cnpgWaitCond + " kP3vQ8xLm2Rt7WnY4bZc" + "Hs6JdF9aE1uG5oVyTqXi",
		"wait --" + cnpgWaitFlag + cnpgWaitCond + " --token=" + "kP3vQ8xLm2Rt7WnY4bZc" + "Hs6JdF9aE1uG5oVy",
	} {
		if BodyCheck([]byte(body)) == nil {
			t.Errorf("a token beside the admitted argument scans clean: %q", body)
		}
	}
}
