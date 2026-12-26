package main

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// regression: #9527, #7516. The checker judges only written routes. A
// controlled deletion needs a separately pinned inventory as its oracle.
func TestFailFirstRangeProbe(t *testing.T) {
	const route = "web/fixed.go: fixed-here"
	const other = "web/excluded.go: out-of-scope (unchanged reader contract)"
	root, base, delivery := deliveryFixture(t, []string{other, route})
	probe := &consumerRouteProbe{route: route}
	observe := func() evaluation.BaseObservation {
		return runDeliveryConsumers(root, base, "alpha/01", delivery, probe)
	}
	if observe() != evaluation.BaseMatch || !probe.detected {
		t.Fatal("missing route was not isolated")
	}
	// An uncheckable range must not reuse a successful probe.
	if runDeliveryConsumers(root, delivery, "alpha/01", delivery, probe) != evaluation.BaseUnavailable || probe.detected {
		t.Fatal("empty range")
	}
	for _, target := range []string{"", other, route + " "} {
		probe.route = target
		if observe() != evaluation.BaseMatch || probe.detected {
			t.Fatalf("unproved route %q", target)
		}
	}
	probe.route = route
	runGit(t, root, "checkout", "--detach", "-q", base)
	if got := observe(); got != evaluation.BaseParentRefusal || evaluation.BaseProofState(got) != baseUnproven || consumerExit(got) != 2 || probe.detected {
		t.Fatalf("wrong parent result %v", got)
	}
	runGit(t, root, "checkout", "--detach", "-q", base+"^")
	if observe() != evaluation.BaseUnavailable || probe.detected {
		t.Fatal("unrelated ancestry refusal")
	}
	runGit(t, root, "checkout", "--detach", "-q", delivery)
	if observe() != evaluation.BaseMatch || !probe.detected {
		t.Fatal("restored range")
	}

	original := []consumerVerdict{{Brief: "alpha/01", Entry: route, State: stateCorroborated}, {Brief: "alpha/01", Entry: other, State: stateUnchecked}}
	for _, mode := range []string{"inert", "extra change", "no restore", "duplicate", "wrong row"} {
		before := slices.Clone(original)
		planted := slices.Clone(original[1:])
		after := slices.Clone(original)
		switch mode {
		case "inert":
			planted = slices.Clone(original)
		case "extra change":
			planted[0].State = stateDisproved
		case "no restore":
			after = planted
		case "duplicate":
			before = append(before, original[0])
			after = before
			planted = before[1:]
		case "wrong row":
			before[0].Entry = "other"
			after = before
		}
		if isolatedRouteLoss(route, before, planted, after) {
			t.Fatal(mode)
		}
	}
}
