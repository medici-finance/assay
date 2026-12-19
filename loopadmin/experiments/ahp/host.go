package ahp

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Error codes the specification assigns (reference/error-codes).
const (
	CodeUnsupportedProtocolVersion = -32005
	CodePermissionDenied           = -32009
)

// RPCError is a JSON-RPC error as the host would return it.
type RPCError struct {
	Code    int
	Message string
}

func (e *RPCError) Error() string { return fmt.Sprintf("ahp error %d: %s", e.Code, e.Message) }

// IsCode reports whether err is an RPCError with the given code.
func IsCode(err error, code int) bool {
	var re *RPCError
	return errors.As(err, &re) && re.Code == code
}

// Snapshot is a subscribe or recovery snapshot: current state at FromSeq.
// Incarnation is NOT an AHP member: it is what a bridge behind deskd stamps on
// every result so a viewer can tell a replacement desk from a continuation.
type Snapshot struct {
	URI         string `json:"resource"`
	Incarnation string `json:"x-incarnation"`
	FromSeq     uint64 `json:"fromSeq"`
	State       State  `json:"state"`
}

// Reconnect is the result of a reconnect request: either a replay of the
// actions after the client's lastSeenServerSeq, or, when the gap exceeds the
// replay buffer, a fresh snapshot. The specification sends no gap marker.
type Reconnect struct {
	Kind        string    `json:"type"`
	Incarnation string    `json:"x-incarnation"`
	Actions     []Action  `json:"actions,omitempty"`
	Snapshot    *Snapshot `json:"snapshot,omitempty"`
}

// Host simulates one AHP host serving one session. It publishes the
// fixture's actions one at a time, keeps the last Replay actions for
// reconnect, and checks every read against its revocation set.
type Host struct {
	URI         string
	Incarnation string
	Versions    []string
	// TerminalChannel is false for a host that offers no terminal channel:
	// terminal/data actions are then not part of the session it serves.
	TerminalChannel bool
	// Replay is the replay buffer capacity in actions (0 = unbounded).
	Replay int

	log       []Action
	head      int
	telemetry []Telemetry
	revoked   map[string]bool
	// Disclosed counts every action and snapshot handed to each client.
	Disclosed map[string]int
}

// NewHost builds a host over a fixture. Nothing is published yet.
func NewHost(f *Fixture, incarnation string, replay int) *Host {
	return &Host{
		URI:             f.Session,
		Incarnation:     incarnation,
		Versions:        append([]string(nil), f.Versions...),
		TerminalChannel: true,
		Replay:          replay,
		log:             append([]Action(nil), f.Actions...),
		telemetry:       append([]Telemetry(nil), f.Telemetry...),
		revoked:         map[string]bool{},
		Disclosed:       map[string]int{},
	}
}

// Publish advances the host's head to seq (inclusive).
func (h *Host) Publish(seq uint64) {
	if int(seq) > len(h.log) {
		seq = uint64(len(h.log))
	}
	if int(seq) > h.head {
		h.head = int(seq)
	}
}

// Head is the latest published serverSeq.
func (h *Host) Head() uint64 { return uint64(h.head) }

// Revoke withdraws a client's access. Every later read refuses.
func (h *Host) Revoke(client string) { h.revoked[client] = true }

// gate models what AHP 1.1.0 itself supplies: a connection whose credential no
// longer permits observation (an empty token revokes) is refused with -32009.
// It is keyed by the connection's client identity. What AHP does not supply is
// a grant that permits observation without permitting writes, or a per-operator
// identity behind one shared bridge connection; those stay deskd's job.
func (h *Host) gate(client string) error {
	if h.revoked[client] {
		return &RPCError{Code: CodePermissionDenied, Message: "client is no longer permitted to observe " + h.URI}
	}
	return nil
}

// Initialize negotiates a protocol version. For each offered version and each
// supported version with the same major, the candidate is the lower of the two,
// so the result is never newer than either side supports; the highest
// candidate wins. None: -32005, and the host closes the connection.
func (h *Host) Initialize(client string, offered []string) (string, error) {
	if err := h.gate(client); err != nil {
		return "", err
	}
	best := ""
	for _, o := range offered {
		for _, s := range h.Versions {
			if major(o) != major(s) || major(o) < 0 {
				continue
			}
			cand := lower(o, s)
			if best == "" || less(best, cand) {
				best = cand
			}
		}
	}
	if best == "" {
		return "", &RPCError{Code: CodeUnsupportedProtocolVersion, Message: "supportedVersions: " + strings.Join(h.Versions, ",")}
	}
	return best, nil
}

func major(v string) int {
	m, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(m)
	if err != nil {
		return -1
	}
	return n
}

func lower(a, b string) string {
	if less(b, a) {
		return b
	}
	return a
}

func less(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

func (h *Host) visible(a Action) bool {
	return h.TerminalChannel || a.Channel != "terminal"
}

func (h *Host) stateAt(seq int) State {
	s := State{}
	for _, a := range h.log[:seq] {
		if h.visible(a) {
			s = Reduce(s, a)
		}
	}
	return s
}

// Subscribe returns a snapshot of current state at the head.
func (h *Host) Subscribe(client string) (Snapshot, error) {
	if err := h.gate(client); err != nil {
		return Snapshot{}, err
	}
	h.Disclosed[client]++
	return Snapshot{URI: h.URI, Incarnation: h.Incarnation, FromSeq: h.Head(), State: h.stateAt(h.head)}, nil
}

// Since returns the published actions after seq: live delivery.
func (h *Host) Since(client string, after uint64) ([]Action, error) {
	if err := h.gate(client); err != nil {
		return nil, err
	}
	var out []Action
	for _, a := range h.log[min(int(after), h.head):h.head] {
		if h.visible(a) {
			out = append(out, a)
		}
	}
	h.Disclosed[client] += len(out)
	return out, nil
}

// TelemetryUpTo returns the telemetry batches published so far. A transport
// may drop them; nothing replays them.
func (h *Host) TelemetryUpTo() []Telemetry {
	var out []Telemetry
	for _, t := range h.telemetry {
		if t.After <= h.Head() {
			out = append(out, t)
		}
	}
	return out
}

// Reconnect resumes a client from lastSeen. Within the replay buffer it
// replays; otherwise (older than the buffer, or beyond anything this host
// published) it sends a fresh snapshot. A lastSeen that this host's own
// sequence happens to cover is replayed even when the client last saw a
// different incarnation: the host cannot know, which is why the bridge stamps
// the incarnation and the viewer checks it.
func (h *Host) Reconnect(client string, lastSeen uint64) (Reconnect, error) {
	if err := h.gate(client); err != nil {
		return Reconnect{}, err
	}
	oldest := 0
	if h.Replay > 0 && h.head > h.Replay {
		oldest = h.head - h.Replay
	}
	if int(lastSeen) >= oldest && int(lastSeen) <= h.head {
		acts, _ := h.Since(client, lastSeen)
		return Reconnect{Kind: "replay", Incarnation: h.Incarnation, Actions: acts}, nil
	}
	s, _ := h.Subscribe(client)
	return Reconnect{Kind: "snapshot", Incarnation: h.Incarnation, Snapshot: &s}, nil
}

// Pending reports whether call id awaits confirmation at the head.
func (h *Host) Pending(call string) bool {
	return h.stateAt(h.head).Calls[call] == StatusPendingConfirmation
}

// Confirm records a chat/toolCallConfirmed action at head+1 and publishes it.
// It is how the host records an accepted answer; the experiment's fake
// executor is the only thing that counts it as an effect. Actions not yet
// published stay in the log after it, renumbered, so no action is discarded
// and serverSeq stays contiguous.
func (h *Host) Confirm(call string, approve bool) {
	a := Action{Channel: "chat", Type: "chat/toolCallConfirmed", Call: call, Approved: &approve}
	rest := append([]Action(nil), h.log[h.head:]...)
	h.log = append(append(h.log[:h.head:h.head], a), rest...)
	for i := h.head; i < len(h.log); i++ {
		h.log[i].Seq = uint64(i + 1)
	}
	h.head++
}

// Log returns a copy of every action the host holds, published or not.
func (h *Host) Log() []Action { return append([]Action(nil), h.log...) }

// Append adds synthetic actions to the end of the log (used to build a
// replacement desk's longer history).
func (h *Host) Append(acts ...Action) {
	for _, a := range acts {
		a.Seq = uint64(len(h.log) + 1)
		h.log = append(h.log, a)
	}
}
