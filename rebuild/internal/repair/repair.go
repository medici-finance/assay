// Package repair reads and writes the repairs that failed verifications owe, one JSON line for each step of each repair.
package repair

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	schema = "repair-obligation-v1"

	// Lease is how long a worker keeps a repair without a sign of life.
	Lease = 45 * time.Minute
)

// File is the log of a checkout, below its root.
var File = filepath.Join("docs", "streams", "repair-obligations.jsonl")

// states are in the order a repair passes through them.
var states = []string{"needs-assignment", "waiting-external", "repairing", "awaiting-review", "awaiting-merge",
	"awaiting-reverification", "resolved"}

// Obligation is a repair that is owed until an independent verification passes.
type Obligation struct {
	TS                 string `json:"ts"`
	Brief              string `json:"brief"`
	Schema             string `json:"repair_schema,omitempty"`
	ID                 string `json:"obligation_id,omitempty"`
	Repo               string `json:"repo,omitempty"`
	ReceiptID          string `json:"receipt_id,omitempty"`
	Rows               []int  `json:"rows,omitempty"`
	BlockerKind        string `json:"blocker_kind,omitempty"`
	ResponsibleRole    string `json:"responsible_role,omitempty"`
	State              string `json:"state,omitempty"`
	Reproduction       string `json:"reproduction,omitempty"`
	Expected           string `json:"expected,omitempty"`
	RequiredAction     string `json:"required_action,omitempty"`
	Attempt            int    `json:"attempt,omitempty"`
	ClaimID            string `json:"claim_id,omitempty"`
	LeaseTS            string `json:"lease_ts,omitempty"`
	RepairPR           string `json:"repair_pr,omitempty"`
	RepairSHA          string `json:"repair_sha,omitempty"`
	RepairedBy         string `json:"repaired_by,omitempty"`
	OriginalPR         string `json:"original_pr,omitempty"`
	OriginalMerged     bool   `json:"original_merged,omitempty"`
	ResolvedByVerifier string `json:"resolved_by_verifier,omitempty"`
	ResolvedAtSHA      string `json:"resolved_at_sha,omitempty"`
}

// Joined writes row numbers in order, separated by commas.
func Joined(rows []int) string {
	var out []string
	for _, n := range slices.Sorted(slices.Values(rows)) {
		out = append(out, strconv.Itoa(n))
	}
	return strings.Join(out, ",")
}

const implementation = "implementation"

// New fills in the identity, the state and the role of a repair from its other fields. A verifier can tell only whether
// the implementation is what failed.
func New(o Obligation, failed bool) Obligation {
	o.Repo, o.Brief, o.ReceiptID = strings.TrimSpace(o.Repo), strings.TrimSpace(o.Brief), strings.TrimSpace(o.ReceiptID)
	o.Schema = schema
	o.ID = "repair/" + kit.Sha256Hex([]byte(strings.Join([]string{o.Repo, o.Brief, o.ReceiptID, Joined(o.Rows)}, "\x00")))[:16]
	o.State, o.BlockerKind, o.ResponsibleRole = "needs-assignment", "unknown", "verifier"
	if failed {
		o.BlockerKind, o.ResponsibleRole = implementation, "worker"
	}
	return o
}

// Assignable says whether a worker may take the repair now.
func (o Obligation) Assignable(now time.Time) bool {
	if o.BlockerKind != implementation && o.BlockerKind != "check-definition" {
		return false
	}
	if o.State != "repairing" {
		return o.State == "needs-assignment"
	}
	leased, err := time.Parse(time.RFC3339, strings.TrimSpace(o.LeaseTS))
	return err != nil || now.Sub(leased) >= Lease
}

// FollowUpBranch is the branch for a repair whose original pull request was merged, "" for any other.
func (o Obligation) FollowUpBranch() string {
	if !o.OriginalMerged {
		return ""
	}
	slug := strings.NewReplacer("/", "-", ":", "-", " ", "-").Replace(strings.TrimSpace(o.Brief))
	return "repair/" + slug + "-followup-" + strconv.Itoa(max(o.Attempt, 1))
}

// Load reads the logs below the roots and folds the lines of each repair into one. A line that is not a repair is skipped.
func Load(roots []kit.Root) ([]Obligation, error) {
	byID := map[string]Obligation{}
	for _, root := range roots {
		raw, err := os.ReadFile(filepath.Join(root.Path, File))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			var o Obligation
			if json.Unmarshal([]byte(line), &o) != nil || strings.TrimSpace(o.Brief) == "" || strings.TrimSpace(o.ID) == "" {
				continue
			}
			id := strings.TrimSpace(o.ID)
			if had, ok := byID[id]; ok {
				o = had.merge(o)
			}
			byID[id] = o
		}
	}
	out := make([]Obligation, 0, len(byID))
	for _, o := range byID {
		out = append(out, o)
	}
	slices.SortFunc(out, func(a, b Obligation) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// merge adds a later line: the further state and the later attempt win, and other fields are only filled in.
func (o Obligation) merge(b Obligation) Obligation {
	if slices.Index(states, b.State) > max(slices.Index(states, o.State), 0) {
		o.State = b.State
		o.ResponsibleRole = cmp.Or(b.ResponsibleRole, o.ResponsibleRole)
	}
	switch {
	case b.Attempt > o.Attempt:
		o.Attempt, o.ClaimID, o.LeaseTS = b.Attempt, b.ClaimID, b.LeaseTS
	case b.Attempt == o.Attempt:
		o.LeaseTS = later(o.LeaseTS, b.LeaseTS)
		o.ClaimID = cmp.Or(o.ClaimID, b.ClaimID)
	}
	o.TS = later(o.TS, b.TS)
	for _, f := range [][2]*string{{&o.RepairPR, &b.RepairPR}, {&o.RepairSHA, &b.RepairSHA}, {&o.RepairedBy, &b.RepairedBy},
		{&o.OriginalPR, &b.OriginalPR}, {&o.Reproduction, &b.Reproduction}, {&o.Expected, &b.Expected},
		{&o.RequiredAction, &b.RequiredAction}, {&o.ReceiptID, &b.ReceiptID}, {&o.Repo, &b.Repo},
		{&o.ResolvedByVerifier, &b.ResolvedByVerifier}, {&o.ResolvedAtSHA, &b.ResolvedAtSHA}} {
		*f[0] = cmp.Or(*f[0], *f[1])
	}
	o.OriginalMerged = o.OriginalMerged || b.OriginalMerged
	if len(o.Rows) == 0 {
		o.Rows = b.Rows
	}
	return o
}

func later(a, b string) string {
	ta, badA := time.Parse(time.RFC3339, strings.TrimSpace(a))
	tb, badB := time.Parse(time.RFC3339, strings.TrimSpace(b))
	if badA != nil && badB != nil {
		return cmp.Or(a, b)
	}
	if badA != nil || badB == nil && tb.After(ta) {
		return b
	}
	return a
}
