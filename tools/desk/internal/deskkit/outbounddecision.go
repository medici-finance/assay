package deskkit

// outbounddecision.go — the outbound-write check for a caller that decides before it may write.
//
// OutboundCheck decides and reports in one call: the notices, the callout's words and the audit
// rows are out by the time it returns. A verb that runs its checks once to prepare and again
// where it acts would report each of them twice, and an extra `outbound_callout` row is not
// harmless: the circuit breaker counts it (ratelimit.go). Such a verb takes the decision with
// DecideOutbound, which reports nothing and asks the house callout once, and calls Report where
// the outcome counts.
//
// This changes nothing about the check at the write itself: the checking Forge runs OutboundCheck
// there on the text it is about to send, whatever was decided before.

// outboundReport is where the check hands everything it would write: reportNow runs it on the
// spot, a decision keeps it for Report.
type outboundReport func(write func() error) error

func reportNow(write func() error) error { return write() }

// OutboundDecision is one outbound-write check whose report is still to be written.
type OutboundDecision struct {
	err    error
	report []func() error
}

// DecideOutbound runs the whole outbound-write check on w and reports nothing.
func DecideOutbound(w OutboundWrite) *OutboundDecision {
	d := &OutboundDecision{}
	d.err = outboundCheck(w, func(write func() error) error {
		d.report = append(d.report, write)
		return nil
	})
	return d
}

// Err is what was decided: nil, or the refusal. It does not say whether an override's audit row
// can be written, so a caller about to write asks Report.
func (d *OutboundDecision) Err() error { return d.err }

// Report writes the notices, messages and audit rows of the check in the order OutboundCheck
// writes them, and returns the decision. A second call writes nothing and returns the same. An
// override whose row cannot be written becomes a refusal, as in OutboundCheck.
func (d *OutboundDecision) Report() error {
	report := d.report
	d.report = nil
	for _, write := range report {
		if err := write(); err != nil {
			d.err = err
			break
		}
	}
	return d.err
}
