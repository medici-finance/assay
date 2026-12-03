package main

import (
	"regexp"
	"strings"
	"testing"
)

// The common kit and its objective mirror carry the workpad SHAPE (marker plus the four
// sections in order) and point at the one copyable template, `deskreply --help` WORKPAD
// BODY. They do not carry a second copy of that template.
func TestKitWorkpadShape(t *testing.T) {
	common, err := commonKitText()
	if err != nil {
		t.Fatal(err)
	}
	objective, err := kitText("worker-objective")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"emitted common": common, "objective mirror": objective} {
		for _, required := range []string{"`<!-- assay:workpad -->`", "`## Plan`", "`## Acceptance criteria`", "`## Validation`", "`## Notes`", "`deskreply --help`", "WORKPAD BODY", "--dry-run"} {
			if !strings.Contains(text, required) {
				t.Errorf("%s omits %q", name, required)
			}
		}
		if strings.Contains(text, "<<'WORKPAD_BODY'") {
			t.Errorf("%s carries a second copy of the help template", name)
		}
	}
}

// loopValue matches a concrete loop-identity assignment.
var loopValue = regexp.MustCompile(`DESK_LOOP=[A-Za-z]`)

// The common kit reaches every dispatch class, so it must never name a concrete loop
// identity: each class's own kit or assignment sets that (#1029 class, #2122 SEC-1).
func TestCommonKitNamesNoLoop(t *testing.T) {
	common, err := commonKitText()
	if err != nil {
		t.Fatal(err)
	}
	if m := loopValue.FindString(common); m != "" {
		t.Errorf("the all-class common kit names a loop identity (%q)", m)
	}
	if loopValue.FindString("x DESK_LOOP=worker-desk y") == "" || loopValue.FindString("$DESK_LOOP unset") != "" {
		t.Fatal("loopValue control: matcher no longer separates a value from a mention")
	}
}

// regression: #7971
// The objective kit's escape hatch restates the post-refusal rule for a BLOCK, so it must
// name both of C2's exits rather than say a BLOCK always means stop.
func TestObjectiveHatchNamesC2Exits(t *testing.T) {
	objective, err := kitText("worker-objective")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(objective, "## Blocked-access escape hatch")
	if start < 0 {
		t.Fatal("the objective kit has no blocked-access escape hatch section")
	}
	hatch := objective[start:]
	if end := strings.Index(hatch[1:], "\n## "); end >= 0 {
		hatch = hatch[:end+1]
	}
	if strings.Contains(hatch, "is always this path") {
		t.Error("the escape hatch still says a BLOCK is always the stop path, against C2's exits")
	}
	for _, want := range []string{
		"re-issuing the SAME command",
		"writing the IDENTICAL content to the SAME",
		"the refusal itself names a data-only remedy",
	} {
		if !strings.Contains(hatch, want) {
			t.Errorf("the escape hatch does not name C2's exit %q", want)
		}
	}
}
