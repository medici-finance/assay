package outcome

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// RowID names a row of a Verify table: 4, 6a, or a label such as R.
type RowID string

var (
	rowNumber = regexp.MustCompile(`^([1-9][0-9]*)[a-zA-Z]?$`)
	rowLabel  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]*$`)
)

func ParseRowID(s string) (RowID, bool) {
	if rowLabel.MatchString(s) {
		return RowID(s), true
	}
	m := rowNumber.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	_, err := strconv.Atoi(m[1])
	return RowID(s), err == nil
}

// UnmarshalJSON takes a plain integer, or any identity as a string.
func (r *RowID) UnmarshalJSON(raw []byte) error {
	s := string(raw)
	quoted := strings.HasPrefix(s, `"`)
	if quoted {
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
	}
	id, ok := ParseRowID(s)
	if ok && !quoted {
		_, err := strconv.Atoi(s)
		ok = err == nil
	}
	if !ok {
		return fmt.Errorf("Verify row must be a positive integer, a suffixed identity (6a) or a letter-led label (R, S1), got %s", raw)
	}
	*r = id
	return nil
}

func (r RowID) MarshalJSON() ([]byte, error) {
	if _, ok := ParseRowID(string(r)); !ok {
		return nil, fmt.Errorf("invalid Verify row identity %q", r)
	}
	if _, err := strconv.Atoi(string(r)); err == nil {
		return []byte(r), nil
	}
	return json.Marshal(string(r))
}

// Class is what an outcome word amounts to.
type Class int

const (
	Unrecognised Class = iota
	Pass
	Fail
	Hold
)

var words = map[string]Class{"verified": Pass, "verify-fail": Fail, "fail": Fail, "blocked": Hold, "needs_context": Hold, "needs-context": Hold}

func ClassOf(word string) Class { return words[strings.ToLower(strings.TrimSpace(word))] }

// ReceiptSchema marks a record that also says what would make verifying again worth while.
const ReceiptSchema = "verify-wake-v1"

// What wakes a held brief.
const (
	WakeInputChanged = "relevant-input-changed"
	WakeActionDone   = "referenced-action-completed"
	WakeDeadline     = "declared-deadline-reached"
	WakeRecheck      = "explicit-recheck-with-reason"
)

// nextActor is, by the kind of blocker, who has to move.
var nextActor = map[string]string{"implementation": "worker", "check-definition": "brief-author", "human-action": "human",
	"environment": "operator", "unknown": "verifier"}

// Receipt is an outcome record read as a wake receipt.
type Receipt struct {
	TS      string `json:"ts"`
	Brief   string `json:"brief"`
	Outcome string `json:"outcome"`
	SHA     string `json:"sha"`

	Schema   string  `json:"wake_schema,omitempty"`
	ID       string  `json:"receipt_id,omitempty"`
	Repo     string  `json:"repo,omitempty"`
	Verifier string  `json:"verifier,omitempty"`
	Rows     []RowID `json:"rows,omitempty"` // the rows still held

	Inputs      map[string]string `json:"inputs,omitempty"`
	ToolVersion string            `json:"tool_version,omitempty"`

	BlockerKind   string `json:"blocker_kind,omitempty"`
	BlockerRef    string `json:"blocker_ref,omitempty"`
	Wake          string `json:"wake_predicate,omitempty"`
	Deadline      string `json:"deadline,omitempty"`
	RecheckReason string `json:"recheck_reason,omitempty"`

	PRs               []DeliveredPR `json:"prs,omitempty"`
	PRsUnknownReason  string        `json:"prs_unknown_reason,omitempty"`
	VerifierTier      string        `json:"verifier_tier,omitempty"`
	Started           string        `json:"started,omitempty"`
	Finished          string        `json:"finished,omitempty"`
	RowsPassed        int           `json:"rows_passed,omitempty"`
	RowsTotal         int           `json:"rows_total,omitempty"`
	RowResults        []RowResult   `json:"row_results,omitempty"`
	DispatchRef       string        `json:"dispatch_ref,omitempty"`
	DispatchRefSHA256 string        `json:"dispatch_ref_sha256,omitempty"`
}

type DeliveredPR struct {
	Repo     string `json:"repo,omitempty"`
	Number   int    `json:"number,omitempty"`
	MergeSHA string `json:"merge_sha,omitempty"`
	Withheld string `json:"withheld,omitempty"`
}

type RowResult struct {
	Row    RowID  `json:"row"`
	Result string `json:"result"`
}

func ParseReceipt(raw []byte) (r Receipt, ok bool) {
	if json.Unmarshal(raw, &r) != nil || strings.TrimSpace(r.Brief) == "" {
		return Receipt{}, false
	}
	return r, true
}

func (r Receipt) FailedOrHeld() bool { c := ClassOf(r.Outcome); return c == Fail || c == Hold }

// need is the field its wake condition cannot do without.
func (r Receipt) need() (field string, has bool) {
	switch r.Wake {
	case WakeInputChanged:
		return "inputs", len(r.Inputs) > 0
	case WakeActionDone:
		return "blocker_ref", strings.TrimSpace(r.BlockerRef) != ""
	case WakeDeadline:
		return "deadline", strings.TrimSpace(r.Deadline) != ""
	case WakeRecheck:
		return "recheck_reason", strings.TrimSpace(r.RecheckReason) != ""
	}
	return "wake_predicate", false
}

func (r Receipt) Complete() bool {
	_, has := r.need()
	return has && r.Schema == ReceiptSchema && strings.TrimSpace(r.ID) != "" && nextActor[r.BlockerKind] != ""
}

func (r Receipt) NextActor() string {
	if who := nextActor[r.BlockerKind]; who != "" {
		return who
	}
	return "verifier"
}

// CheckBlocker refuses a failed or held record that does not name what blocks it.
func (r Receipt) CheckBlocker() error {
	if nextActor[r.BlockerKind] == "" {
		return kit.Refused("refused: blocker_kind " + strconv.Quote(r.BlockerKind) +
			" is not one of implementation, check-definition, human-action, environment, unknown — a " + r.Outcome + " record names its blocker class")
	}
	_, err := ParseBlocker(r.BlockerRef, "", "")
	return err
}

// Check refuses a receipt that says it can wake a brief but does not say how.
func (r Receipt) Check() error {
	if !r.FailedOrHeld() || r.Schema != ReceiptSchema {
		return nil
	}
	refuse := func(field, why string) error {
		return kit.Refused("refused: " + field + " — " + why + " (a " + r.Outcome + " record carrying wake_schema " +
			ReceiptSchema + " lands only with a complete receipt)")
	}
	if strings.TrimSpace(r.ID) == "" {
		return refuse("receipt_id", "empty")
	}
	if err := r.CheckBlocker(); err != nil {
		return err
	}
	switch field, has := r.need(); {
	case has:
		return nil
	case field == "wake_predicate":
		return refuse(field, strconv.Quote(r.Wake)+" is not a wake predicate")
	case field == "inputs":
		return refuse(field, "empty, so unchangedness cannot be established")
	default:
		return refuse(field, "empty for "+r.Wake)
	}
}

// DeadlineReached reads the declared deadline, a time or a day.
func (r Receipt) DeadlineReached(now time.Time) (reached bool, err error) {
	s := strings.TrimSpace(r.Deadline)
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		at, err = time.Parse(time.DateOnly, s)
	}
	return err == nil && !now.Before(at), err
}

// Blocker is what a receipt waits for. Kind is numbered, issue, change or run.
type Blocker struct {
	Raw, Kind string
	Repo      forge.Repo
	Number    int
	ID        string // the number as written, for a run
}

var (
	bareRef = regexp.MustCompile(`^#([0-9]+)$`)
	repoRef = regexp.MustCompile(`^([\w.-]+)/([\w.-]+)#([0-9]+)$`)
	urlRef  = regexp.MustCompile(`^https?://[^/]+/([\w.-]+)/([\w.-]+)/(issues|pull|actions/runs)/([0-9]+)(?:[/?#].*)?$`)
)

// ParseBlocker reads a reference; a bare number is one of owner/name.
func ParseBlocker(raw, owner, name string) (Blocker, error) {
	raw = strings.TrimSpace(raw)
	b, number := Blocker{Raw: raw, Kind: "numbered", Repo: forge.Repo{Owner: owner, Name: name}}, ""
	if m := bareRef.FindStringSubmatch(raw); m != nil {
		number = m[1]
	} else if m := repoRef.FindStringSubmatch(raw); m != nil {
		b.Repo, number = forge.Repo{Owner: m[1], Name: m[2]}, m[3]
	} else if m := urlRef.FindStringSubmatch(raw); m != nil {
		b.Repo, number = forge.Repo{Owner: m[1], Name: m[2]}, m[4]
		b.Kind = map[string]string{"issues": "issue", "pull": "change", "actions/runs": "run"}[m[3]]
	} else {
		return Blocker{}, kit.Refused("refused: blocker_ref " + strconv.Quote(raw) +
			" is not a reference — must be #<N>, <owner>/<repo>#<N>, or a forge issue/PR/run URL " +
			"(free text, a placeholder and an action: … sentence are refused)")
	}
	b.ID = number
	b.Number, _ = strconv.Atoi(number)
	return b, nil
}

// Pending lists the rows of a table that a receipt neither holds nor has passed. It fails when they do not add up.
func (r Receipt) Pending(table []RowID) (rest []RowID, err error) {
	held, known, passed := map[RowID]bool{}, map[RowID]bool{}, map[RowID]bool{}
	for _, id := range r.Rows {
		if held[id] {
			return nil, fmt.Errorf("rows repeats row %s", id)
		}
		held[id] = true
	}
	if len(r.Rows) == 0 {
		return nil, nil
	}
	for _, id := range table {
		if _, ok := ParseRowID(string(id)); !ok || known[id] {
			return nil, fmt.Errorf("invalid or duplicate Verify row %q", id)
		}
		known[id] = true
	}
	if len(known) == 0 {
		return nil, fmt.Errorf("Verify row identities unavailable")
	}
	for _, id := range r.Rows {
		if !known[id] {
			return nil, fmt.Errorf("held row %q is not in the current Verify table", id)
		}
	}
	free := slices.DeleteFunc(slices.Clone(table), func(id RowID) bool { return held[id] })
	if len(r.RowResults) == 0 {
		if r.RowsTotal <= 0 && r.RowsPassed <= 0 {
			return free, nil
		}
		if r.RowsTotal != len(table) || r.RowsPassed < 0 || r.RowsPassed > len(free) {
			return nil, fmt.Errorf("receipt counts disagree with the current Verify table")
		}
		for i, id := range table {
			if string(id) != strconv.Itoa(i+1) {
				return nil, fmt.Errorf("non-contiguous, suffixed or label rows require exact row_results")
			}
		}
		if r.RowsPassed == len(free) {
			return nil, nil
		}
		return free, nil
	}
	if r.RowsTotal != len(table) || len(r.RowResults) != len(table) {
		return nil, fmt.Errorf("row_results does not cover the current Verify table")
	}
	seen := map[RowID]bool{}
	for _, one := range r.RowResults {
		if !known[one.Row] || seen[one.Row] || !slices.Contains([]string{"pass", "fail", "could-not-run", "deferred"}, one.Result) {
			return nil, fmt.Errorf("unknown, duplicate or invalid result row %q", one.Row)
		}
		seen[one.Row] = true
		if one.Result != "pass" {
			continue
		}
		if held[one.Row] {
			return nil, fmt.Errorf("held row %s also claims PASS", one.Row)
		}
		passed[one.Row] = true
	}
	if len(passed) != r.RowsPassed {
		return nil, fmt.Errorf("row_results holds %d pass rows but rows_passed is %d", len(passed), r.RowsPassed)
	}
	return slices.DeleteFunc(free, func(id RowID) bool { return passed[id] }), nil
}

// MaxClockSkew is how far ahead of this clock a record's time may be.
const MaxClockSkew = 5 * time.Minute

// Latest picks the newest record of each brief. ahead lists the briefs with a record from the future, which never wins.
func Latest(records []Record, now time.Time) (latest map[string]Record, ahead map[string]bool) {
	latest, ahead = map[string]Record{}, map[string]bool{}
	for _, r := range records {
		at, _ := time.Parse(time.RFC3339, r.TS)
		if at.After(now.Add(MaxClockSkew)) {
			ahead[r.Brief] = true
			continue
		}
		old, has := latest[r.Brief]
		was, _ := time.Parse(time.RFC3339, old.TS)
		if !has || at.After(was) || at.Equal(was) && r.Name > old.Name {
			latest[r.Brief] = r
		}
	}
	return latest, ahead
}

var streamName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// SplitBrief splits a brief key into its stream and its number.
func SplitBrief(key string) (stream, number string, err error) {
	stream, number, ok := strings.Cut(key, "/")
	switch {
	case !ok:
		return "", "", fmt.Errorf("invalid brief key %q: want <stream>/<NN>", key)
	case !streamName.MatchString(stream):
		return "", "", fmt.Errorf("invalid brief stream %q in key %q", stream, key)
	case number == "" || strings.Trim(number, "0123456789") != "":
		return "", "", fmt.Errorf("invalid brief number %q in key %q", number, key)
	}
	return stream, number, nil
}
