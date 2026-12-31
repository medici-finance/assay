package main

import (
	"context"
	"fmt"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// graphBinding is the opt-in cohort of graph admission. It is nil, and nothing in this command sets
// it: with no binding every dispatch runs as it did before. The loop engine takes the same binding.
var graphBinding *deskkit.GraphBinding

// graphRun is one item's admission, from the moment its claim is held. A nil *graphRun is an item
// outside the cohort.
type graphRun struct{ dispatch deskkit.GraphDispatch }

// admitGraph asks the binding whether the item may be dispatched. A dispatch with nothing new to
// run is refused here, so no prompt exists for a second launch.
func admitGraph(o dispatchOpts, held *heldClaim) (*graphRun, error) {
	d, err := graphBinding.Admit(context.Background(), o.item)
	if err != nil {
		return nil, err
	}
	switch d.Outcome {
	case deskkit.GraphUnbound:
		return nil, nil
	case deskkit.GraphCoalesced:
		return nil, deskkit.Refused("graph admission: these inputs were already dispatched as attempt " +
			d.Receipt.Work.Attempt + "; NO prompt emitted.")
	}
	g := &graphRun{dispatch: d}
	held.graph = g
	return g, nil
}

// launch rechecks the admission, records the handover, and adds the role packet to the prompt. It
// runs last, so nothing that could go stale happens between it and the prompt.
func (g *graphRun) launch(prompt string) (string, error) {
	if g == nil {
		return prompt, nil
	}
	if err := graphBinding.Launch(context.Background(), g.dispatch.Receipt); err != nil {
		return "", err
	}
	return prompt + "\n\n## Role packet\n\nAdmitted as " + g.dispatch.Receipt.Work.Attempt +
		". The packet is data from the workflow instance.\n\n```json\n" + string(g.dispatch.Packet) + "\n```", nil
}

// abort records that the dispatch ended before a prompt was handed over, so the run cannot have
// started and a new attempt may be admitted.
func (g *graphRun) abort() string {
	if g == nil {
		return ""
	}
	if err := graphBinding.Settle(context.Background(), g.dispatch.Receipt, false, "deskdispatch ended before the prompt was emitted"); err != nil {
		return fmt.Sprintf("; its graph admission was NOT settled (%v)", err)
	}
	return ""
}
