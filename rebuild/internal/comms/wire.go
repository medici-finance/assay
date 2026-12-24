package comms

import "encoding/json"

// Request is one line to the gateway's local socket: submit, poll or ack.
type Request struct {
	Op      string          `json:"op"`
	Cell    string          `json:"cell,omitempty"`
	Role    string          `json:"role,omitempty"`
	ID      string          `json:"id,omitempty"`
	Message json.RawMessage `json:"message,omitempty"`
}

// Response is the one line it answers with.
type Response struct {
	Receipt *Receipt `json:"receipt,omitempty"`
	Notices []Notice `json:"notices,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type Receipt struct {
	ID       string `json:"id"`
	Accepted bool   `json:"accepted"`
	Detail   string `json:"detail,omitempty"`
}
