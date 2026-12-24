package board

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type telemetryPayload struct {
	Schema      string         `json:"schema"`
	Version     string         `json:"statusgen_version"`
	Streams     int            `json:"stream_count"`
	Briefs      int            `json:"brief_count"`
	Statuses    map[string]int `json:"brief_status_counts"`
	Failures    map[string]int `json:"lint_failure_categories"`
	Transitions map[string]int `json:"lifecycle_transitions"`
}

func countedStatus(s string) string {
	switch {
	case s == "":
		return "none"
	case in(s, "todo", "in-progress", "implemented", "verified", "done", "blocked", "withdrawn"):
		return s
	}
	return "other"
}

// problemKinds are tried in order; every part of one word group must be in the line.
var problemKinds = []struct {
	name  string
	words []string
}{
	{"archive-hygiene", []string{"docs/archive"}},
	{"concurrency-config", []string{"max-concurrent"}},
	{"brief-numbering", []string{"duplicate brief number"}},
	{"brief-status", []string{"requires a verified entry", "requires verified and reviewed", "invalid status"}},
	{"finding-ack", []string{"malformed ack"}},
	{"finding-reference", []string{"affects references unknown"}},
	{"unresolved-finding", []string{"unresolved&demote to todo"}},
	{"frontmatter", []string{"invalid stream status", "frontmatter stream", "requires a priority", "invalid priority", "invalid track", "tiering present"}},
	{"word-budget", []string{"budget"}},
	{"link-check", []string{"link", "broken reference"}},
}

func problemKind(line string) string {
	line = strings.ToLower(line)
	for _, k := range problemKinds {
		for _, group := range k.words {
			all := true
			for word := range strings.SplitSeq(group, "&") {
				all = all && strings.Contains(line, word)
			}
			if all {
				return k.name
			}
		}
	}
	return "uncategorized"
}

// Telemetry prints the counts that an operator agreed to share. No receiver has ever been set up, so nothing is sent.
func (v *View) Telemetry(preview bool) {
	v = v.unread()
	if err := v.load(); err != nil {
		fmt.Fprintln(os.Stderr, "telemetry: could not collect payload:", err)
		return
	}
	v.checked = v.streams
	v.attachPlaceholders()
	p := telemetryPayload{Schema: "telemetry-v1", Version: Version, Streams: len(v.streams),
		Statuses: map[string]int{}, Failures: map[string]int{}, Transitions: map[string]int{}}
	for _, s := range v.streams {
		p.Briefs += len(s.Briefs)
		for _, b := range s.Briefs {
			p.Statuses[countedStatus(b.Status)]++
		}
	}
	for _, line := range streamShape(v).P {
		p.Failures[problemKind(line)]++
	}
	history, err := v.statusMoves()
	if err != nil {
		fmt.Fprintln(os.Stderr, "telemetry: history log unreadable, proceeding with no transitions:", err)
		history = nil
	}
	for _, e := range history {
		p.Transitions[countedStatus(e.From)+"->"+countedStatus(e.To)]++
	}
	text, _ := json.MarshalIndent(p, "", "  ")
	if _, err := fmt.Printf("telemetry: payload (schema %s) — this is exactly what would be sent:\n%s\n", p.Schema, text); err != nil {
		fmt.Fprintln(os.Stderr, "telemetry: could not print payload:", err)
	}
	if preview {
		fmt.Fprintln(os.Stderr, "telemetry: dry-run — nothing sent.")
		return
	}
	fmt.Fprintln(os.Stderr, "telemetry: no endpoint configured — nothing sent (a receiver is v-next; see docs/telemetry.md)")
}
