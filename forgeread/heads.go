package forgeread

import (
	"encoding/json"
	"fmt"
	"strings"
)

// HeadsEnvelope is one complete git branch advertisement. Complete is explicit:
// missing, partial and failed reads must never become known-empty claims.
type HeadsEnvelope struct {
	Schema   int      `json:"schema"`
	Repo     string   `json:"repo"`
	Complete bool     `json:"complete"`
	Heads    []string `json:"heads"`
	// Commits is the commit that each head points to, by its full ref. An older writer leaves it out,
	// so a head that is not in it is one whose commit is not known.
	Commits map[string]string `json:"commits,omitempty"`
}

func ParseHeadsEnvelope(data []byte, repo string) (*HeadsEnvelope, error) {
	var env HeadsEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("cannot parse branch advertisement: %w", err)
	}
	if env.Schema != EnvelopeSchema || env.Repo != repo || !env.Complete || env.Heads == nil {
		return nil, fmt.Errorf("branch advertisement is incomplete or does not match the requested repository/schema")
	}
	seen := map[string]bool{}
	for _, head := range env.Heads {
		if !strings.HasPrefix(head, "refs/heads/") || len(head) == len("refs/heads/") || seen[head] {
			return nil, fmt.Errorf("invalid or repeated branch in advertisement")
		}
		seen[head] = true
	}
	return &env, nil
}
