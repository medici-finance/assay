package contract

import (
	"slices"
	"strings"
	"testing"
)

func readView(t *testing.T, file, node string) DispatchView {
	t.Helper()
	v, err := ReadDispatchView("testdata/instances/"+file+".yaml", "testdata/instances/root", "example-cell", "inst-example-07-a."+node, nil)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// The dispatcher's view carries the validator's own answer, the pattern's outputs and the packet.
func TestDispatchViewProjects(t *testing.T) {
	v := readView(t, "valid", "implement")
	if v.State != "checked-clean" || v.Eligibility == nil || v.Eligibility.Verdict != "eligible" {
		t.Fatalf("valid instance: state %q, eligibility %+v", v.State, v.Eligibility)
	}
	if v.Work != "example-stream/07" || v.Cell != "example-cell" || v.Backend != "example-backend" ||
		v.Generation != 4 || v.AcceptanceVersion != 3 || v.Attempt != "inst-example-07-a.implement.a1" {
		t.Fatalf("assignment not projected: %+v", v)
	}
	if !slices.Equal(v.Outputs, []string{"branch", "draft-pr"}) {
		t.Fatalf("outputs = %v, want the bound pattern node's", v.Outputs)
	}
	// Copied reporter text stays unresolved in the packet: its "trusted" label is not a disposition.
	if p := string(v.Packet); !strings.Contains(p, `"disposition":"unresolved"`) || !strings.Contains(p, "is not a disposition") {
		t.Fatalf("packet lost the unresolved reporter input: %s", p)
	}
}

// A node nobody is assigned to has no packet, and a human node's floor artifact is visible.
func TestDispatchViewHumanNode(t *testing.T) {
	v := readView(t, "valid", "merge")
	if v.Packet != nil || v.PacketGap == "" || !slices.Equal(v.Outputs, []string{"merge-commit"}) {
		t.Fatalf("merge node: packet %s, gap %q, outputs %v", v.Packet, v.PacketGap, v.Outputs)
	}
	if _, err := ReadDispatchView("testdata/instances/valid.yaml", "testdata/instances/root", "example-cell", "inst-example-07-a.absent", nil); err == nil {
		t.Fatal("an absent node was projected")
	}
}

// An instance the validator refuses yields its findings and nothing a caller could dispatch on.
func TestDispatchViewRefuses(t *testing.T) {
	for file, code := range map[string]string{
		"cross-cell":              "instance-cross-cell",
		"reporter-trust-promoted": "instance-trust-not-authoritative",
		"stale-acceptance":        "instance-acceptance-stale",
	} {
		v := readView(t, file, "implement")
		if v.State == "checked-clean" || !strings.Contains(strings.Join(v.Findings, "\n"), code) {
			t.Errorf("%s: state %q, findings %v; want %s", file, v.State, v.Findings, code)
		}
		if v.Work != "" || v.Eligibility != nil || v.Packet != nil {
			t.Errorf("%s: a refused instance still projected %+v", file, v)
		}
	}
}
