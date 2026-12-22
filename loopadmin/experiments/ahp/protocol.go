package ahp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
)

// Action is one AHP action envelope, reduced to the members this experiment
// reads. Field names follow the specification's chat, session and terminal
// channels; the action types used are documented spec names only.
type Action struct {
	Seq      uint64 `json:"serverSeq"`
	Channel  string `json:"channel"`
	Type     string `json:"type"`
	Turn     string `json:"turnId,omitempty"`
	Call     string `json:"toolCallId,omitempty"`
	Tool     string `json:"toolName,omitempty"`
	Approved *bool  `json:"approved,omitempty"`
	Data     string `json:"data,omitempty"`
}

// Telemetry is an ephemeral telemetry batch. The specification does not
// replay telemetry on reconnect and it carries no serverSeq, so a receiver
// cannot tell that one was dropped.
type Telemetry struct {
	After uint64 `json:"after"`
	Name  string `json:"name"`
}

// Fixture is the synthetic host log in testdata/session.json.
type Fixture struct {
	Source     map[string]string `json:"source"`
	Desk       string            `json:"desk"`
	Session    string            `json:"session"`
	Chat       string            `json:"chat"`
	Terminal   string            `json:"terminal"`
	Actions    []Action          `json:"actions"`
	Telemetry  []Telemetry       `json:"telemetry"`
	Versions   []string          `json:"hostVersions"`
	ReplayHint string            `json:"replayHint"`
}

// LoadFixture reads and checks a fixture: sequence numbers start at 1 and are
// contiguous, which is what the host simulation assumes.
func LoadFixture(path string) (*Fixture, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f Fixture
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("fixture %s: %w", path, err)
	}
	for i, a := range f.Actions {
		if a.Seq != uint64(i+1) {
			return nil, fmt.Errorf("fixture %s: action %d has serverSeq %d, want %d", path, i, a.Seq, i+1)
		}
	}
	if len(f.Actions) == 0 {
		return nil, errors.New("fixture has no actions")
	}
	return &f, nil
}

// Tool-call statuses used here (a subset of the specification's list).
const (
	StatusStreaming           = "streaming"
	StatusPendingConfirmation = "pending-confirmation"
	StatusRunning             = "running"
	StatusCancelled           = "cancelled"
)

// State is the reduced session state a viewer renders.
type State struct {
	Lifecycle   string            `json:"lifecycle,omitempty"`
	ActiveTurn  string            `json:"activeTurn,omitempty"`
	Calls       map[string]string `json:"calls,omitempty"`
	InputNeeded map[string]bool   `json:"inputNeeded,omitempty"`
	Terminal    string            `json:"terminal,omitempty"`
}

func (s State) clone() State {
	c := s
	c.Calls = make(map[string]string, len(s.Calls))
	for k, v := range s.Calls {
		c.Calls[k] = v
	}
	c.InputNeeded = make(map[string]bool, len(s.InputNeeded))
	for k, v := range s.InputNeeded {
		c.InputNeeded[k] = v
	}
	return c
}

// Reduce applies one action to a state and returns the new state. It is pure:
// the input state is not modified. Unknown action types are ignored, as the
// specification asks of clients.
func Reduce(s State, a Action) State {
	n := s.clone()
	switch a.Type {
	case "session/ready":
		n.Lifecycle = "ready"
	case "chat/turnStarted":
		n.ActiveTurn = a.Turn
	case "chat/turnComplete":
		n.ActiveTurn = ""
	case "chat/toolCallStart":
		n.Calls[a.Call] = StatusStreaming
	case "chat/toolCallReady":
		if n.Calls[a.Call] == StatusStreaming {
			n.Calls[a.Call] = StatusPendingConfirmation
		}
	case "chat/toolCallConfirmed":
		if n.Calls[a.Call] == StatusPendingConfirmation {
			if a.Approved != nil && *a.Approved {
				n.Calls[a.Call] = StatusRunning
			} else {
				n.Calls[a.Call] = StatusCancelled
			}
		}
	case "session/inputNeededSet":
		n.InputNeeded[a.Call] = true
	case "session/inputNeededRemoved":
		delete(n.InputNeeded, a.Call)
	case "terminal/data":
		n.Terminal += a.Data
	}
	return n
}

// Pending lists the call ids awaiting confirmation, sorted.
func (s State) Pending() []string {
	var out []string
	for id, st := range s.Calls {
		if st == StatusPendingConfirmation {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Wire size of a value as JSON: the unit this experiment charges recovery in.
func wireSize(v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	return len(b)
}
