package loopengine

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Payload keys an admitted item carries to its adapter: the receipt its provider checks effects
// against, and the role packet projected from the instance.
const (
	PayloadGraphReceipt = "graph-receipt"
	PayloadGraphPacket  = "graph-packet"
)

// errCoalesced means the item's inputs are already dispatched or accepted, so nothing was started.
var errCoalesced = errors.New("graph admission: coalesced with an earlier dispatch")

// GraphAdmission carries the shared admission binding into Run. It schedules nothing and decides
// nothing; deskkit.GraphBinding does, for this caller and for deskdispatch alike. Only Run's own
// goroutine uses it.
type GraphAdmission struct {
	Binding *deskkit.GraphBinding
	// Result says which candidate and artifacts a returned result speaks for.
	Result func(Result) (deskkit.GraphResult, error)

	admitted map[string]deskkit.DispatchReceipt
}

// dispatch is Loop.Dispatch with the cohort's admission and launch recheck in front of it.
func (c Config) dispatch(loop Loop, it Item, tier Tier) (Handle, error) {
	if c.Admission == nil {
		return loop.Dispatch(it, tier)
	}
	ctx, b := context.Background(), c.Admission.Binding
	d, err := b.Admit(ctx, it.ID)
	switch {
	case err != nil:
		return nil, err
	case d.Outcome == deskkit.GraphUnbound:
		return loop.Dispatch(it, tier)
	case d.Outcome == deskkit.GraphCoalesced:
		return nil, errCoalesced
	}
	receipt, err := json.Marshal(d.Receipt)
	if err == nil {
		err = b.Launch(ctx, d.Receipt)
	}
	if err != nil {
		c.settle(d.Receipt, false, err.Error())
		return nil, err
	}
	payload := map[string]string{PayloadGraphReceipt: string(receipt), PayloadGraphPacket: string(d.Packet)}
	for k, v := range it.Payload {
		if _, reserved := payload[k]; !reserved {
			payload[k] = v
		}
	}
	it.Payload = payload
	h, err := loop.Dispatch(it, tier)
	if err != nil {
		// Only a failure that proves nothing started may be retried. A transport failure proves
		// nothing about the far side, so its outcome is unknown and the next Admit holds.
		class := Classify(err).Class
		started := class != ClassRefusal && class != ClassDeterministic && class != ClassRetryAfter
		c.settle(d.Receipt, started, err.Error())
		return nil, err
	}
	if c.Admission.admitted == nil {
		c.Admission.admitted = map[string]deskkit.DispatchReceipt{}
	}
	c.Admission.admitted[it.ID] = d.Receipt
	return h, nil
}

// land is Loop.Land, run for an admitted item inside the authority's acceptance transaction.
func (c Config) land(loop Loop, r Result) error {
	receipt, ok := c.takeReceipt(r.Item.ID)
	if !ok {
		return loop.Land(r)
	}
	if r.Verdict != VerdictPass && r.Verdict != VerdictFail {
		// Nothing was judged, so there is nothing to accept: record that the run ended.
		c.settle(receipt, false, "ended "+r.Verdict)
		return loop.Land(r)
	}
	if c.Admission.Result == nil {
		return deskkit.Unverifiable("graph admission: no reader for the result's candidate", nil)
	}
	res, err := c.Admission.Result(r)
	if err != nil {
		return deskkit.Unverifiable("graph admission: the result's candidate could not be read", err)
	}
	return c.Admission.Binding.Accept(context.Background(), receipt, res, func() error { return loop.Land(r) })
}

// abandon records that the engine stopped tracking a run that may still be going.
func (c Config) abandon(id, reason string) {
	if receipt, ok := c.takeReceipt(id); ok {
		c.settle(receipt, true, reason)
	}
}

func (c Config) takeReceipt(id string) (deskkit.DispatchReceipt, bool) {
	if c.Admission == nil {
		return deskkit.DispatchReceipt{}, false
	}
	receipt, ok := c.Admission.admitted[id]
	delete(c.Admission.admitted, id)
	return receipt, ok
}

func (c Config) settle(receipt deskkit.DispatchReceipt, unknown bool, reason string) {
	if err := c.Admission.Binding.Settle(context.Background(), receipt, unknown, reason); err != nil {
		c.logf("graph-settle-error: %s: %v", receipt.Work.Attempt, err)
	}
}
