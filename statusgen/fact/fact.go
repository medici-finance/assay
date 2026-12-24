// Package fact holds the typed records everything else is computed from.
// Prose is never a fact: a field either has a closed meaning here or is display text.
package fact

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

// ID names a brief as "<stream>/<NN>"; issue placeholders are "<stream>/issue-<n>".
type ID string

func (i ID) Stream() string { s, _, _ := strings.Cut(string(i), "/"); return s }
func (i ID) Num() string    { _, n, _ := strings.Cut(string(i), "/"); return n }

type Status string

const (
	Todo        Status = "todo"
	InProgress  Status = "in-progress"
	Implemented Status = "implemented"
	Verified    Status = "verified"
	Done        Status = "done"
	Blocked     Status = "blocked"
	Withdrawn   Status = "withdrawn"
)

// Rank orders progress; blocked and withdrawn are off the path and rank 0.
func (s Status) Rank() int {
	switch s {
	case InProgress:
		return 1
	case Implemented:
		return 2
	case Verified:
		return 3
	case Done:
		return 4
	}
	return 0
}

func (s Status) Valid() bool {
	return s == Todo || s == Blocked || s == Withdrawn || s.Rank() > 0
}

// Result of anything that was asked. The zero value is Unknown, so a value nobody
// set can never read as a pass.
type Result uint8

const (
	Unknown Result = iota
	Pass
	Fail
	Held
)

var resultNames = [...]string{"unknown", "pass", "fail", "held"}

func (r Result) String() string               { return resultNames[r] }
func (r Result) MarshalText() ([]byte, error) { return []byte(r.String()), nil }
func (r *Result) UnmarshalText(b []byte) error {
	for i, n := range resultNames {
		if n == string(b) {
			*r = Result(i)
			return nil
		}
	}
	return badEnum("result", string(b))
}

// Basis says how a fact came to be known.
type Basis string

const (
	Recorded Basis = "recorded" // written by the tool when it happened
	Imported Basis = "imported" // converted from the old markdown store
	Inferred Basis = "inferred" // deduced from history; never enough for a human gate
)

type Risk struct {
	Regulatory    bool `json:"regulatory"`
	Customer      bool `json:"customer"`
	Irreversible  bool `json:"irreversible"`
	SensitiveData bool `json:"sensitive-data"`
}

func (r Risk) Any() bool { return r.Regulatory || r.Customer || r.Irreversible || r.SensitiveData }

// Edge is a dependency on another brief, milestone or issue.
type Edge struct {
	Ref    string `json:"ref"`
	Type   string `json:"type,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type Handoff struct {
	Consumer string `json:"consumer"`
	Needs    string `json:"needs"`
	Contract string `json:"contract"`
}

// Expect is one typed matcher. Kind is one of exit, stdout, stderr, output (both streams), lines,
// jsonpath, digest, compare.
type Expect struct {
	Kind  string `json:"kind"`
	Op    string `json:"op,omitempty"` // ==, >=, <=, contains, excludes, regex; on an exit also unknown: the command could not look
	Path  string `json:"path,omitempty"`
	Value string `json:"value"`
}

// Check is one runnable question about the work.
type Check struct {
	ID     string   `json:"id"`
	Class  string   `json:"class"`          // ci, host, service, cluster, model, human
	Tags   []string `json:"tags,omitempty"` // mutation, flow, dereference, neighbour, risk-bearing
	Env    string   `json:"env,omitempty"`
	Run    string   `json:"run,omitempty"`
	Expect []Expect `json:"expect,omitempty"`
	Target string   `json:"target,omitempty"`
	Repos  []string `json:"repos,omitempty"` // repositories it reads beside this one, see ParseRepo
	In     string   `json:"in,omitempty"`    // the one of Repos it starts in, when that is not this repository
	Needs  []string `json:"needs,omitempty"` // forge, cluster, database, containers, network
	Text   string   `json:"text,omitempty"`  // for people; not hashed, never decides a result

	Unmatched []string `json:"unmatched,omitempty"` // what the text asks for and no matcher covers; not hashed either
}

// Hash binds a run to exactly what was asked.
func (c Check) Hash() string {
	c.Text, c.Unmatched = "", nil
	return Digest(c)
}

// Typed reports whether matchers alone decide the check. Otherwise its text is the question, and
// changing the text changes the check.
func (c Check) Typed() bool { return c.Class != "human" && c.Run != "" && len(c.Expect) > 0 }

// Question is what the check asks, without words that decide nothing.
func (c Check) Question() Check {
	if c.Typed() {
		c.Text, c.Unmatched = "", nil
	}
	return c
}

// ChecksDigest names a whole list of checks, so that one approval covers exactly that list.
func ChecksDigest(cs []Check) string {
	h := sha256.New()
	for _, c := range cs {
		b, err := json.Marshal(c.Question())
		if err != nil {
			panic(err)
		}
		h.Write(append(b, '\n'))
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// Digest is the first 16 hex digits of the sha256 of v's JSON.
func Digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:8])
}

// Actor is an identity. Login text alone proves nothing; UID is the forge's numeric id.
type Actor struct {
	Login string `json:"login,omitempty"`
	UID   int64  `json:"uid,omitempty"`
	Kind  string `json:"kind,omitempty"` // human, app, model, unknown
	For   string `json:"for,omitempty"`  // on whose behalf
}

// Same reports whether two identities are provably the same one, provably different, or unknown.
func (a Actor) Same(b Actor) Result {
	switch {
	case a.UID != 0 && b.UID != 0:
		return boolResult(a.UID == b.UID)
	case a.Login != "" && b.Login != "":
		return boolResult(strings.EqualFold(a.Login, b.Login))
	}
	return Unknown
}

func boolResult(ok bool) Result {
	if ok {
		return Pass
	}
	return Fail
}

type Kind string

const (
	KState       Kind = "state"
	KRun         Kind = "run"
	KDelivery    Kind = "delivery"
	KApproval    Kind = "approval"
	KReview      Kind = "review"
	KCheckChange Kind = "check-change"
	KNote        Kind = "note"
)

// Event is one thing that happened to one brief. Exactly one payload is set, named by Kind.
type Event struct {
	V      int       `json:"v"`
	Kind   Kind      `json:"kind"`
	Brief  ID        `json:"brief"`
	At     time.Time `json:"at"`
	By     Actor     `json:"by"`
	Commit string    `json:"commit,omitempty"`
	Basis  Basis     `json:"basis"`

	State    *StateChange `json:"state,omitempty"`
	Run      *Run         `json:"run,omitempty"`
	Delivery *Delivery    `json:"delivery,omitempty"`
	Approval *Approval    `json:"approval,omitempty"`
	Change   *CheckChange `json:"change,omitempty"`
	Note     string       `json:"note,omitempty"`

	// DateOnly marks an imported event whose source gave a day, not a time.
	DateOnly bool   `json:"date-only,omitempty"`
	Src      string `json:"-"` // file it was read from
}

type StateChange struct {
	To   Status `json:"to"`
	From Status `json:"from,omitempty"`
	Why  string `json:"why,omitempty"`
	Succ []ID   `json:"superseded-by,omitempty"`
}

type Run struct {
	Tree    string        `json:"tree,omitempty"`
	Main    string        `json:"main,omitempty"` // what origin/main was, when not the commit itself
	Checks  []CheckResult `json:"checks"`
	Verdict Result        `json:"verdict"`           // the runner's own overall call
	Blocker *Blocker      `json:"blocker,omitempty"` // why it could not finish
	Tool    string        `json:"tool,omitempty"`
	Model   string        `json:"model,omitempty"`
	Tier    string        `json:"tier,omitempty"`
}

type CheckResult struct {
	ID       string `json:"id"`
	Hash     string `json:"hash,omitempty"`      // "" on imported rows whose check text is lost: never current
	ByNumber bool   `json:"by_number,omitempty"` // an imported row that names its check by number only; history shows the check unedited since
	Result   Result `json:"result"`
	Exit     *int   `json:"exit,omitempty"`
	Output   string `json:"output,omitempty"` // digest
	Sandbox  string `json:"sandbox,omitempty"`
	Base     Result `json:"base,omitempty"` // same check on the parent of the delivery

	Blocker *Blocker `json:"blocker,omitempty"` // why there is no answer
	Repos   []Beside `json:"repos,omitempty"`   // the neighbouring repositories it read
}

// Beside is a neighbouring repository as one check read it. When this record may be read by people
// who may not know of that repository, only Seal is set.
type Beside struct {
	Repo   string `json:"repo,omitempty"`
	Commit string `json:"commit,omitempty"`
	Seal   string `json:"seal,omitempty"`
}

// Sealed binds b without telling what it is: whoever knows the commit can check it, and a commit id
// cannot be guessed.
func (b Beside) Sealed() Beside { return Beside{Seal: "sha256:" + Digest(b)} }

type Blocker struct {
	Kind string `json:"kind"` // check-definition, environment, human-action, implementation
	Ref  string `json:"ref,omitempty"`
}

type Delivery struct {
	Repo   string `json:"repo,omitempty"`
	PR     int    `json:"pr,omitempty"`
	Merge  string `json:"merge"`
	Author Actor  `json:"author"`
}

// Approval points at a comment on the forge. The comment, not this record, is the proof.
type Approval struct {
	Repo    string `json:"repo"`
	Issue   int    `json:"issue"`
	Comment int64  `json:"comment"`
	Scope   string `json:"scope"` // design, delivery, check-change, withdraw, review
	Verdict Result `json:"verdict"`
	// Closed: no comment says it, the person closed the issue. Comment is 0.
	Closed bool `json:"closed,omitempty"`
}

type CheckChange struct {
	Check string `json:"check"`
	Old   string `json:"old"`
	New   string `json:"new"`
	Why   string `json:"why"`
}
