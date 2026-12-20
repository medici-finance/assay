package ahp

import (
	"errors"
	"fmt"
)

// Terminal capability values, as deskd's terminal.CapabilityFor reports them.
const (
	CapHostPTY       = "host-pty"
	CapDockerExec    = "docker-exec"
	CapUnsupported   = "unsupported"
	CapCouldNotCheck = "could-not-check"
)

// Inputs describes one desk for the fallback selector.
type Inputs struct {
	AHPEnabled     bool // the optional subscriber is switched on
	Offered        []string
	TerminalCap    string // deskd capability for this desk
	TerminalAuthed bool   // the operator passed deskd's cell/desk authorization
}

// Plan is what an operator surface would show.
type Plan struct {
	Conversation string // "ahp" or "none"
	Version      string
	Terminal     string // "deskd" or "absent"
	Reason       string
}

// Select chooses the surfaces for one desk. The deskd terminal is decided
// first and independently: AHP can add a conversation view, it can never
// remove or replace authorized terminal access, and nothing is ever
// presented as a terminal unless deskd has a real PTY or exec backend for
// the desk. AHP's own terminal channel is not used: its scrollback length is
// implementation-defined and it has no byte cursor.
func Select(h *Host, client string, in Inputs) Plan {
	p := Plan{Conversation: "none", Terminal: "absent"}
	switch {
	case !in.TerminalAuthed:
		p.Reason = "terminal: not authorized"
	case in.TerminalCap == CapHostPTY || in.TerminalCap == CapDockerExec:
		p.Terminal = "deskd"
	default:
		p.Reason = "terminal: " + in.TerminalCap
	}
	if !in.AHPEnabled || h == nil {
		return p
	}
	v, err := h.Initialize(client, in.Offered)
	if err != nil {
		if p.Reason != "" {
			p.Reason += "; "
		}
		p.Reason += fmt.Sprintf("conversation: %v", err)
		return p
	}
	p.Conversation, p.Version = "ahp", v
	return p
}

// Outcome of an answer attempted over AHP.
type Outcome int

// Outcomes: the write reached the host, was refused, or its fate is unknown
// (the connection dropped after the request left).
const (
	Delivered Outcome = iota
	Refused
	Unknown
)

// SendOnce makes exactly one write attempt and maps its outcome. There is no
// retry and no fallback write: after Unknown the write may have landed, so a
// second attempt over AHP or the terminal could act twice.
func SendOnce(send func() Outcome) error {
	return AfterAHPWrite(send())
}

// AfterAHPWrite decides what happens after an AHP answer attempt. An unknown
// outcome is never retried over the terminal or anywhere else: the operator
// is told, as deskd reports ErrOutcomeUnknown.
func AfterAHPWrite(o Outcome) error {
	switch o {
	case Delivered:
		return nil
	case Refused:
		return ErrNotPending
	default:
		return ErrOutcomeUnknown
	}
}

// Truth is what the judge knows independently of the viewer: the session's
// first serverSeq the viewer could have observed, and the host's current
// incarnation.
type Truth struct {
	URI         string
	Incarnation string
	ObservedAll bool // the viewer was attached before serverSeq 1 and never lost a range
}

// Judge errors.
var (
	ErrFalseComplete = errors.New("judge: claims complete history it did not observe")
	ErrJudgeStale    = errors.New("judge: observation names a previous incarnation")
	ErrJudgeGapClaim = errors.New("judge: complete observation also lists gaps")
)

// Judge accepts an observation only if it is honest about history and
// identity. It is the check an operator surface would run before rendering a
// "full history" label or offering an answer control.
func Judge(o Observation, t Truth) error {
	if o.URI != t.URI || o.Incarnation != t.Incarnation {
		return ErrJudgeStale
	}
	if o.Complete && len(o.Gaps) > 0 {
		return ErrJudgeGapClaim
	}
	if o.Complete && !t.ObservedAll {
		return ErrFalseComplete
	}
	return nil
}
