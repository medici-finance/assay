package change

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	findingSchema = "review-finding/v1"
	findingOpen   = "<!-- assay:review-finding:v1"
)

// Finding is one review finding, as the hidden block of a review or a reply states it.
type Finding struct {
	ID           string   `json:"id"`
	Lane         string   `json:"lane,omitempty"`
	Class        string   `json:"class"`
	Severity     string   `json:"severity"`
	Blocker      string   `json:"blocker"`
	State        string   `json:"state"`
	OriginHead   string   `json:"originHead,omitempty"`
	EvidenceHead string   `json:"evidenceHead,omitempty"`
	Failure      string   `json:"failure,omitempty"`
	Explanation  string   `json:"explanation,omitempty"`
	Resolution   string   `json:"resolution,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
	SharedRepair string   `json:"sharedRepair,omitempty"`
}

var (
	findingFields = []string{"id", "lane", "class", "severity", "blocker", "state", "originHead", "evidenceHead", "failure",
		"explanation", "resolution", "evidence", "sharedRepair"}
	findingLanes  = []string{"correctness", "security", "fact-check", "fail-first"}
	findingStates = []string{"open", "fixed-awaiting-review", "disputed", "resolved", "awaiting-arbitration"}
)

// KnownLane says whether lane, in lower case, is one a finding may name.
func KnownLane(lane string) bool { return slices.Contains(findingLanes, lane) }

// ParseFindings reads the block of a body, if it has one.
func ParseFindings(body string) (fs []Finding, present bool, err error) {
	_, rest, ok := strings.Cut(body, findingOpen)
	if !ok {
		return nil, false, nil
	}
	raw, _, ok := strings.Cut(rest, "-->")
	if !ok {
		return nil, true, kit.Refused("review-finding: the '" + findingOpen + "' marker is not closed by '-->' — the block is truncated")
	}
	type FindingBlockV1 struct { // the name shows in decoding errors
		Schema   string    `json:"schema"`
		Findings []Finding `json:"findings"`
	}
	var b FindingBlockV1
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		if field, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return nil, true, kit.Refused(unknownField(field))
		}
		return nil, true, kit.Refused("review-finding: the finding block is not valid JSON: " + err.Error())
	}
	if b.Schema != findingSchema {
		return nil, true, kit.Refusedf("review-finding: block schema %q is not %q — refusing to read a block whose schema this reader does not know", b.Schema, findingSchema)
	}
	return b.Findings, true, nil
}

func unknownField(quoted string) string {
	msg := "review-finding: the finding block carries field " + quoted + ", which " + findingSchema +
		" does not define — every v1 reader refuses a block with an undefined field, so a new field needs review-finding/v2. A finding's v1 fields are: " +
		strings.Join(findingFields, ", ")
	if strings.Contains(strings.ToLower(quoted), "head") {
		msg += ". For a head, use evidenceHead — the full head this record's assertion (a resolution included) was checked at, which must be the head the review is taken at — or originHead, the head the finding was first raised against"
	}
	return msg
}

// CheckFindings refuses a body whose block is malformed, or says what only a reviewer may say.
func CheckFindings(body string, byWorker bool) error {
	fs, _, err := ParseFindings(body)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range fs {
		if err := f.check(seen, byWorker); err != nil {
			return kit.Refused("review-finding: " + err.Error())
		}
		seen[strings.TrimSpace(f.ID)] = true
	}
	return nil
}

func (f Finding) check(seen map[string]bool, byWorker bool) error {
	id, lane := strings.TrimSpace(f.ID), norm(f.Lane)
	blocking := f.Severity == "blocking"
	blank := func(s string) bool { return strings.TrimSpace(s) == "" }
	switch {
	case id == "":
		return fmt.Errorf("a finding has no id — every finding needs a stable id")
	case seen[id]:
		return fmt.Errorf("finding id %s appears twice in one block", id)
	case blank(f.Class):
		return fmt.Errorf("finding %s has no class — the round cap is per class", id)
	case strings.Contains(f.ID+f.Class, "/"):
		return fmt.Errorf("finding %s has an id or class containing '/' — the ledger joins a lane to an id or class with it, "+
			"so an id or class carrying one would collide with another lane's finding", id)
	case lane != "" && !slices.Contains(findingLanes, lane):
		return fmt.Errorf("finding %s names an unknown lane %s — a lane is one of %s (an unknown word would fork the finding into an identity space of its own)",
			id, strconv.Quote(f.Lane), strings.Join(findingLanes, ", "))
	case !blocking && f.Severity != "advisory":
		return fmt.Errorf("finding %s has an unknown severity %s", id, f.Severity)
	case f.Blocker != "code-content" && f.Blocker != "external-prerequisite":
		return fmt.Errorf("finding %s has an unknown blocker kind %s", id, f.Blocker)
	case !slices.Contains(findingStates, f.State):
		return fmt.Errorf("finding %s has an unknown state %s", id, f.State)
	case blocking && blank(f.Failure) && blank(f.Explanation) && len(f.Evidence) == 0:
		return fmt.Errorf("blocking finding %s carries no concrete reproduction, evidence-based explanation, or evidence link — a bare assertion cannot block", id)
	case byWorker && blocking && f.State == "resolved":
		return fmt.Errorf("a worker reply cannot resolve blocking finding %s — only a reviewer resolves a blocker at the current head", id)
	case byWorker && f.State == "awaiting-arbitration":
		return fmt.Errorf("a worker reply cannot set finding %s to awaiting-arbitration — the cap is derived from the durable round history, never hand-asserted", id)
	}
	return nil
}
