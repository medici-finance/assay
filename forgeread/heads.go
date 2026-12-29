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
	// Tips is the commit each head stands at. A program from before it leaves it out.
	Tips map[string]string `json:"tips,omitempty"`
}

func ParseHeadsEnvelope(data []byte, repo string) (HeadsEnvelope, error) {
	var env, none HeadsEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return none, fmt.Errorf("cannot parse branch advertisement: %w", err)
	}
	if env.Schema != EnvelopeSchema || env.Repo != repo || !env.Complete || env.Heads == nil {
		return none, fmt.Errorf("branch advertisement is incomplete or does not match the requested repository/schema")
	}
	seen := map[string]bool{}
	for _, head := range env.Heads {
		if !strings.HasPrefix(head, "refs/heads/") || len(head) == len("refs/heads/") || seen[head] {
			return none, fmt.Errorf("invalid or repeated branch in advertisement")
		}
		seen[head] = true
	}
	for head := range env.Tips {
		if !seen[head] {
			return none, fmt.Errorf("a tip of a branch that is not in the advertisement")
		}
	}
	return env, nil
}
