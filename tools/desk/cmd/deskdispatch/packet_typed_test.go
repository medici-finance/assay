package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

const typedBrief = "---\nbrief: a:b:made:01\nchecks:\n" +
	"  - {id: \"1\", class: ci, run: make one, expect: [{kind: stdout, op: \"==\", value: EXPECTED-TEXT}]}\n" +
	"  - {id: \"2\", class: model, text: \"Is it clear?\"}\n---\n# One\n"

// The verifier is shown what to run or answer, not what an answer would look like.
func TestVerifierPacketListsTypedChecks(t *testing.T) {
	text := vpBuild(t, vpInput(vpRepo(t, typedBrief)))
	for _, want := range []string{"[1] make one", "[2] Is it clear?", "records/"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %s", want, text)
		}
	}
	list := text[strings.Index(text, "[1] make one"):]
	if list = list[:strings.Index(list, "[2]")]; strings.Contains(list, "EXPECTED-TEXT") {
		t.Errorf("the list of commands says what is expected: %s", list)
	}
	if broken := parseVerifierBrief("---\nchecks: 3\n---\n"); !broken.native || broken.unread == nil {
		t.Errorf("unreadable checks: %+v", broken)
	}
}

func TestOpenShellRowOfTypedChecks(t *testing.T) {
	brief := strings.Replace(typedBrief, "class: ci", "class: host", 1)
	digest := evaluation.ReadSetDigest([]byte("make one"))
	for _, c := range []struct {
		row    int
		class  string
		digest string
		want   bool
	}{{1, "check", digest, true}, {2, "check", digest, false}, {1, "check:ci", digest, false}, {1, "check", "x", false}} {
		if got := openShellRow(evaluation.OpenShellEnrollment{Namespace: "a:b", Producer: "made/01", Row: c.row, Class: c.class, Command: c.digest}, brief); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
