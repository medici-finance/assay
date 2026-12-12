package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// verdictPayload mirrors the verdict-v1 JSON (payload.md). Field tags are the wire contract.
type verdictPayload struct {
	Schema  string         `json:"schema"`
	Repo    string         `json:"repo"`
	TS      string         `json:"ts"`
	Head    string         `json:"head"`
	Entries []verdictEntry `json:"entries"`
}

// verdictEntry is one verified row. Session is OPTIONAL: an absent block means
// ProvenanceUnknown and is never synthesised, so it is omitempty.
type verdictEntry struct {
	Brief    string        `json:"brief"`
	Row      int           `json:"row"`
	Class    string        `json:"class"`
	Result   string        `json:"result"`
	Evidence string        `json:"evidence"`
	Session  *sessionBlock `json:"session,omitempty"`
}

// sessionBlock is the ENGINE-populated provenance for one row (payload.md; brief 04's
// session-provenance capture). It is stamped by the deterministic conductor at Result-time —
// an other-actor by construction, which receives the runner's RAW transcript before any
// model-written text touches the record — never by a runner session about itself. It records
// the sha256 of that raw transcript: attestation of what the engine RECEIVED. A
// session-written digest is worthless by design, so only this code populates the block.
type sessionBlock struct {
	ID               string `json:"id"`
	TranscriptSHA256 string `json:"transcript_sha256"`
	Runner           string `json:"runner"`
}

// rowResult is one executed check/check:ci Verify row — what the deterministic runner
// OBSERVED. Output is the raw transcript the engine received; it feeds both the Evidence key
// line and the provenance digest.
type rowResult struct {
	BriefPath string
	Row       int
	Class     string
	Command   string
	Exit      int
	Output    string
}

// result maps the observed exit code to the payload result. Exit 0 is PASS; any non-zero is
// FAIL — the exit code IS the verdict (row-classes.md).
func (r rowResult) result() string {
	if r.Exit == 0 {
		return loopengine.VerdictPass
	}
	return loopengine.VerdictFail
}

// sessionMeta is the batch-wide provenance the engine stamps onto every entry: the runner
// session id and the runner identity (an App bot login).
type sessionMeta struct {
	ID     string
	Runner string
}

// composePayload builds the verdict-v1 payload for one batch. FAIL rows are INCLUDED (R-6
// cl.8: the transcription lane writes nothing for a FAIL, but the signed verdict itself
// still carries it — the loop's only failure behaviour is filing, never diagnosing).
func composePayload(repo, head string, ts time.Time, meta sessionMeta, rows []rowResult) verdictPayload {
	date := ts.UTC().Format("2006-01-02")
	entries := make([]verdictEntry, 0, len(rows))
	for _, r := range rows {
		sum := sha256.Sum256([]byte(r.Output))
		entries = append(entries, verdictEntry{
			Brief:    r.BriefPath,
			Row:      r.Row,
			Class:    r.Class,
			Result:   r.result(),
			Evidence: evidenceRow(r, date, meta.Runner),
			Session: &sessionBlock{
				ID:               meta.ID,
				TranscriptSHA256: hex.EncodeToString(sum[:]),
				Runner:           meta.Runner,
			},
		})
	}
	return verdictPayload{
		Schema:  deskkit.VerdictSchemaVersion,
		Repo:    repo,
		TS:      ts.UTC().Format(time.RFC3339),
		Head:    head,
		Entries: entries,
	}
}

// evidenceRow renders the exact Evidence markdown row for one result — the verbatim table
// row the transcription lane appends (payload.md: `| # | class | command | exit N | date |
// runner |`). A pipe in observed material would break the table, so it is escaped.
func evidenceRow(r rowResult, date, runner string) string {
	if runner == "" {
		runner = "unknown-runner"
	}
	cmd := strings.ReplaceAll(r.Command, "|", `\|`)
	return fmt.Sprintf("| %d | %s | `%s` | exit %d | %s | %s |",
		r.Row, r.Class, cmd, r.Exit, date, runner)
}

// canonicalPayloadBytes is also the byte representation the separate signer checks.
func canonicalPayloadBytes(p verdictPayload) ([]byte, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("marshal verdict payload: %w", err)
	}
	return deskkit.CanonicalizeJSON(raw)
}
