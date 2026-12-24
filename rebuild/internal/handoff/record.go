// Package handoff reads the receipts that say from which plan and guidelines a brief was written, and checks one against
// a snapshot of those sources as they are now.
package handoff

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const (
	SchemaV1 = "context-handoff-v1"
	SchemaV2 = "context-handoff-v2"
	SchemaV3 = "context-handoff-v3"

	MaxInputBytes = 16 << 20
)

// Handoff is a receipt. The order of the fields is the order in which a wrong one is reported; the tag "is" says what a
// text must be: one of the kinds in decode.go, or one of a|list|of values.
type Handoff struct {
	Schema     string       `json:"schema" is:"context-handoff-v1|context-handoff-v2|context-handoff-v3"`
	DeclaredBy string       `json:"declared_by" is:"qid"`
	Target     Target       `json:"target"`
	Discovery  Discovery    `json:"discovery"`
	Impacts    []Impact     `json:"impacts"`
	Amendments []Amendment  `json:"amendments"`
	History    []History    `json:"history"`
	ActiveWork []ActiveWork `json:"active_work"`
	Readiness  Readiness    `json:"readiness"`
	Product    *Product     `json:"product,omitempty"` // of the third version only
}

type Target struct {
	State            string           `json:"state" is:"draft|proposed|approved"`
	Revision         string           `json:"revision" is:"revision"`
	Approval         *Approval        `json:"approval"`
	Intent           string           `json:"intent" is:"text"`
	Contracts        []ContractChange `json:"contracts"`
	Transition       *string          `json:"transition" is:"text"`
	AcceptanceSource string           `json:"acceptance_source" is:"locator"`
}

type Approval struct {
	Revision  string `json:"revision" is:"revision"`
	Reference string `json:"reference" is:"locator"`
}

type ContractChange struct {
	Name string  `json:"name" is:"name"`
	From *string `json:"from" is:"locator"`
	To   string  `json:"to" is:"locator"`
}

type Discovery struct {
	Sources         []Source `json:"sources"`
	Queries         []Query  `json:"queries"`
	DependencySlice []string `json:"dependency_slice" is:"qid"`
	Coverage        Coverage `json:"coverage"`
}

type Source struct {
	ID         string  `json:"id" is:"name"`
	Revision   *string `json:"revision" is:"revision"`
	Membership string  `json:"membership" is:"included|excluded"`
	Reason     string  `json:"reason" is:"text"`
}

type Query struct {
	Rule       string            `json:"rule" is:"name"`
	Version    string            `json:"version" is:"locator"`
	Parameters map[string]string `json:"parameters"`
	Results    []string          `json:"results" is:"locator"`
	Truncated  bool              `json:"truncated"`
}

type Coverage struct {
	State       string        `json:"state" is:"complete|partial"`
	Enumerated  []string      `json:"enumerated" is:"name"`
	Unavailable []Unavailable `json:"unavailable"`
}

type Unavailable struct {
	Source string `json:"source" is:"name"`
	Reason string `json:"reason" is:"text"`
}

const edges = "provides|consumes|owns|enforces|persists|changes|assumes|realizes|replaces|migrates|requires|checked-by"

type Impact struct {
	Subject      string       `json:"subject" is:"qid"`
	Lifecycle    string       `json:"lifecycle" is:"lifecycle"`
	Evidence     *string      `json:"evidence" is:"locator"`
	Relationship Relationship `json:"relationship"`
	Disposition  string       `json:"disposition" is:"retain|amend|split|replace|retire|defer|unresolved"`
	Reason       string       `json:"reason" is:"text"`
}

type Relationship struct {
	Basis   string `json:"basis" is:"declared|observed|inferred"`
	Edge    string `json:"edge" is:"edge"`
	Locator string `json:"locator" is:"locator"`
}

type Amendment struct {
	ID         string   `json:"id" is:"name"`
	Subject    string   `json:"subject" is:"qid"`
	Action     string   `json:"action" is:"amend|split|replace|retire"`
	Changes    []Change `json:"changes" min:"1"`
	ReplacedBy []string `json:"replaced_by" is:"qid"`
	Candidate  *Patch   `json:"candidate"`
}

type Change struct {
	Aspect string `json:"aspect" is:"task|dependencies|consumers|delivery|verify|scope"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type Patch struct {
	BaseRevision string `json:"base_revision" is:"revision"`
	Digest       string `json:"digest" is:"digest"`
}

type History struct {
	Kind       string      `json:"kind" is:"evidence|source-account|decision-account|source-identity"`
	Subject    string      `json:"subject" is:"qid"`
	Locator    string      `json:"locator" is:"locator"`
	Digest     string      `json:"digest" is:"digest"`
	Correction *Correction `json:"correction"`
}

type Correction struct {
	Rationale         string `json:"rationale" is:"text"`
	Source            string `json:"source" is:"locator"`
	Review            string `json:"review" is:"locator"`
	ReplacementDigest string `json:"replacement_digest" is:"digest"`
}

type ActiveWork struct {
	Subject       string `json:"subject" is:"qid"`
	Claim         string `json:"claim" is:"locator"`
	BriefRevision string `json:"brief_revision" is:"revision"`
	ObservedAt    string `json:"observed_at" is:"time"`
	Owner         string `json:"owner" is:"role"`
	Checkpoint    string `json:"checkpoint" is:"text"`
	Treatment     string `json:"treatment" is:"adjust|cancel|reconcile"`
	Acknowledged  bool   `json:"acknowledged"`
}

type Readiness struct {
	Unresolved    []string `json:"unresolved" is:"qid"`
	DecidingRole  string   `json:"deciding_role" is:"role"`
	NextAct       string   `json:"next_act" is:"explore|approve|publish|dispatch"`
	Prerequisites []string `json:"prerequisites" is:"text"`
	Facts         Facts    `json:"facts"`
}

type Facts struct {
	SourceAvailable     bool `json:"source_available"`
	ProposalApproved    bool `json:"proposal_approved"`
	DeploymentQualified bool `json:"deployment_qualified"`
}

// Product says to which revision of which product outcome each brief is bound, and whether that is the approved one.
type Product struct {
	Targets      []ProductTarget      `json:"targets"`
	Bindings     []ProductBinding     `json:"bindings"`
	Assessments  []ProductAssessment  `json:"assessments"`
	Dispositions []ProductDisposition `json:"dispositions"`
}

type ProductTarget struct {
	Outcome   string `json:"outcome" is:"outcome"`
	Revision  string `json:"revision" is:"version"`
	Approval  string `json:"approval" is:"approved|unapproved|unavailable"`
	Reference string `json:"reference" is:"locator"`
}

type ProductBinding struct {
	Subject  string  `json:"subject" is:"qid"`
	State    string  `json:"state" is:"bound|unbound|none|could-not-check"`
	Outcome  *string `json:"outcome" is:"outcome"`
	Declared *string `json:"declared" is:"version"`
	Selected *string `json:"selected" is:"version"`
	Locator  string  `json:"locator" is:"locator"`
	Reason   string  `json:"reason" is:"text"`
}

type ProductAssessment struct {
	Subject  string  `json:"subject" is:"qid"`
	Outcome  *string `json:"outcome" is:"outcome"`
	Relation string  `json:"relation" is:"primary|secondary"`
	Bound    *string `json:"bound" is:"version"`
	Current  *string `json:"current" is:"version"`
	Result   string  `json:"result" is:"aligned|mismatch|unknown|not-applicable"`
	Coverage string  `json:"coverage" is:"covered|unbound|undiscovered|approval-unavailable|target-unknown|could-not-check"`
	Reason   string  `json:"reason" is:"text"`
}

type ProductDisposition struct {
	Subject          string `json:"subject" is:"qid"`
	Outcome          string `json:"outcome" is:"outcome"`
	ExpectedRevision string `json:"expected_revision" is:"version"`
	Decision         string `json:"decision" is:"continue|adapt|stop"`
	Rationale        string `json:"rationale" is:"text"`
	DecidedBy        string `json:"decided_by" is:"role"`
	Basis            string `json:"basis" is:"digest"`
}

// Error is a refusal of a receipt: the rule it breaks and where.
type Error struct{ Rule, Path, Msg string }

func (e *Error) Error() string { return e.Rule + ": " + e.Path + ": " + e.Msg }

func refuse(rule, path, format string, a ...any) *Error {
	return &Error{rule, path, fmt.Sprintf(format, a...)}
}

func at(path string, i int) string { return fmt.Sprintf("%s[%d]", path, i) }

// qualified completes a reference to a brief with the cell and repository of the one that makes it.
func qualified(ref string, from *workref.Identity) (workref.Identity, error) {
	var in *workref.Context
	if from != nil {
		in = &workref.Context{Cell: from.Cell, Repo: from.Repo}
	}
	r, err := workref.ResolveQualified(ref, in)
	return r.Identity, err
}

func name(id workref.Identity) string {
	return id.Cell + ":" + id.Repo + ":" + id.Stream + ":" + id.Number
}

func digest(b []byte) string { return "sha256:" + sha256Hex(b) }

// PatchDigest is the name by which a receipt or a manifest asks for a patch.
func PatchDigest(patch []byte) string { return digest(patch) }

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

var lineSeparator = regexp.MustCompile(`\\\\|\\u202[89]`)

// Digest identifies the receipt's content, whatever its spelling.
func (h *Handoff) Digest() string { return digest(h.Canonical()) }

// Canonical is the receipt as JSON with its keys in order, no spaces and only needed escapes.
func (h *Handoff) Canonical() []byte {
	raw, _ := json.Marshal(h)
	tree, _ := parse(raw)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(tree)
	return lineSeparator.ReplaceAllFunc(bytes.TrimSuffix(out.Bytes(), []byte("\n")), func(m []byte) []byte {
		switch string(m) {
		case `\u2028`:
			return []byte("\u2028")
		case `\u2029`:
			return []byte("\u2029")
		}
		return m
	})
}

// Approved is an error unless the target is approved at the very revision it names.
func (h *Handoff) Approved() error {
	t := h.Target
	if t.State != "approved" {
		return refuse("not-approved", "$.target.state", "target is %s, not approved", t.State)
	}
	if t.Approval == nil || t.Approval.Revision == "" || t.Approval.Revision != t.Revision {
		return refuse("not-approved", "$.target.approval", "target is marked approved but records no approval of revision %s", t.Revision)
	}
	return nil
}
