package ahp

import "sort"

// Gap is a closed range of serverSeq values a viewer never observed.
type Gap struct {
	From uint64 `json:"from"`
	To   uint64 `json:"to"`
}

// Viewer is a read-only AHP subscriber. It has no method that writes to a
// host: answering a pending request is the Gate's job, behind deskd's
// existing authority checks.
type Viewer struct {
	Client      string
	URI         string
	Incarnation string
	LastSeen    uint64
	State       State
	Gaps        []Gap
	Dups        int
	// Replaced is set when a reconnect reached a different incarnation
	// under the same session URI.
	Replaced bool
	// RecoveredBytes is the JSON wire size of everything the viewer was
	// sent to recover after a disconnect: the experiment's cost measure.
	RecoveredBytes int
	// Telemetry is every telemetry batch the transport delivered.
	Telemetry []Telemetry
	attached  bool
}

// ReceiveTelemetry takes the telemetry batches the transport delivered. A
// batch carries no serverSeq, so a batch the transport dropped leaves nothing
// to compare against: no gap can be recorded, and the action history is
// untouched.
func (v *Viewer) ReceiveTelemetry(batches []Telemetry) {
	v.Telemetry = append(v.Telemetry, batches...)
}

// NewViewer returns an unattached viewer for one client identity.
func NewViewer(client string) *Viewer { return &Viewer{Client: client} }

// Attach subscribes: the viewer takes the snapshot as its state. A snapshot
// taken after serverSeq 0 hides everything before it, so that range is
// recorded as a gap.
func (v *Viewer) Attach(h *Host) error {
	s, err := h.Subscribe(v.Client)
	if err != nil {
		v.clear()
		return err
	}
	v.Gaps, v.Dups, v.Replaced = nil, 0, false
	v.takeSnapshot(s, 0)
	v.attached = true
	return nil
}

func (v *Viewer) takeSnapshot(s Snapshot, after uint64) {
	v.URI, v.Incarnation = s.URI, s.Incarnation
	v.State = s.State.clone()
	if s.FromSeq > after {
		v.Gaps = append(v.Gaps, Gap{From: after + 1, To: s.FromSeq})
	}
	v.LastSeen = s.FromSeq
}

func (v *Viewer) clear() {
	v.State = State{}
	v.attached = false
}

// Apply delivers actions. An action at or below LastSeen is a duplicate and
// is ignored (the specification orders by serverSeq).
func (v *Viewer) Apply(acts []Action) {
	for _, a := range acts {
		if a.Seq <= v.LastSeen {
			v.Dups++
			continue
		}
		if a.Seq > v.LastSeen+1 {
			v.Gaps = append(v.Gaps, Gap{From: v.LastSeen + 1, To: a.Seq - 1})
		}
		v.State = Reduce(v.State, a)
		v.LastSeen = a.Seq
	}
}

// Poll takes live delivery from the host.
func (v *Viewer) Poll(h *Host) error {
	acts, err := h.Since(v.Client, v.LastSeen)
	if err != nil {
		v.clear()
		return err
	}
	v.Apply(acts)
	return nil
}

// Recover reconnects after a disconnect. A result from a different
// incarnation is never merged into the old state: the viewer discards it
// and starts again from a fresh snapshot, with the whole new history as a
// gap.
func (v *Viewer) Recover(h *Host) error {
	r, err := h.Reconnect(v.Client, v.LastSeen)
	if err != nil {
		v.clear()
		return err
	}
	v.RecoveredBytes += wireSize(r)
	if r.Incarnation != v.Incarnation {
		v.Replaced = true
		v.Gaps = nil
		v.LastSeen = 0
		s, err := h.Subscribe(v.Client)
		if err != nil {
			v.clear()
			return err
		}
		v.RecoveredBytes += wireSize(s)
		v.takeSnapshot(s, 0)
		return nil
	}
	if r.Kind == "snapshot" {
		v.takeSnapshot(*r.Snapshot, v.LastSeen)
		return nil
	}
	v.Apply(r.Actions)
	return nil
}

// Observation is what a viewer reports to an operator surface.
type Observation struct {
	Client      string   `json:"client"`
	URI         string   `json:"uri"`
	Incarnation string   `json:"incarnation"`
	Seq         uint64   `json:"seq"`
	Pending     []string `json:"pending"`
	InputNeeded []string `json:"inputNeeded"`
	Complete    bool     `json:"complete"`
	Gaps        []Gap    `json:"gaps"`
	Replaced    bool     `json:"replaced"`
	// Telemetry is the number of telemetry batches received.
	Telemetry int `json:"telemetry"`
	// TelemetryComplete is never true: telemetry has no serverSeq and is not
	// replayed, so no receiver can know whether it saw all of it, however
	// complete its action history is.
	TelemetryComplete bool `json:"telemetryComplete"`
}

// Observe reports the viewer's current view. History is complete only when
// the viewer saw every action from serverSeq 1.
func (v *Viewer) Observe() Observation {
	o := Observation{
		Client: v.Client, URI: v.URI, Incarnation: v.Incarnation, Seq: v.LastSeen,
		Pending: v.State.Pending(), Gaps: append([]Gap(nil), v.Gaps...),
		Replaced: v.Replaced, Complete: v.attached && len(v.Gaps) == 0,
		Telemetry: len(v.Telemetry),
	}
	// Action-history completeness says nothing about telemetry.
	o.TelemetryComplete = false
	for id := range v.State.InputNeeded {
		o.InputNeeded = append(o.InputNeeded, id)
	}
	sort.Strings(o.InputNeeded)
	return o
}
