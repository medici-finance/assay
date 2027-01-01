// Package fact holds the typed records everything else is computed from.
// Prose is never a fact: a field either has a closed meaning here or is display text.
package fact

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/workref"
)

// ID names a brief as "<stream>/<NN>"; issue placeholders are "<stream>/issue-<n>".
type ID string

func (i ID) Stream() string { s, _, _ := strings.Cut(string(i), "/"); return s }
func (i ID) Num() string    { _, n, _ := strings.Cut(string(i), "/"); return n }

// FrontEnds: this line closes a page's frontmatter. An indented one is text inside a field, such as
// a command that writes a page.
func FrontEnds(l string) bool { return strings.TrimRight(l, " \t\r") == "---" }

// FrontEnd is the line that closes the frontmatter of a page, or 0: it has none, or an open one.
func FrontEnd(lines []string) int {
	if strings.TrimSpace(lines[0]) != "---" {
		return 0
	}
	return 1 + slices.IndexFunc(lines[1:], FrontEnds)
}

// BriefNum is a number, or "[<repo>-]issue-<n>" for an issue that stands in for a brief.
func BriefNum(s string) bool {
	i := strings.LastIndex(s, "issue-")
	if i < 0 || i > 0 && s[i-1] != '-' {
		return workref.BriefNumber(s)
	}
	n := strings.TrimPrefix(s[i:], "issue-")
	return strings.Trim(n, "0123456789") == "" && strings.Trim(n, "0") != ""
}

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

// Names are the risk questions answered yes.
func (r Risk) Names() (out []string) {
	for _, q := range []struct {
		yes  bool
		name string
	}{{r.Regulatory, "regulatory"}, {r.Customer, "customer"}, {r.Irreversible, "irreversible"}, {r.SensitiveData, "sensitive-data"}} {
		if q.yes {
			out = append(out, q.name)
		}
	}
	return out
}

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
	Timeout   string   `json:"timeout,omitempty"`   // like 35m, when a run may need longer than others; a run out of time proves nothing, so not hashed

	// Waits is what a builder has to do before the check can say anything. While it stands no run answers
	// the check. It is hashed, so that taking it off is a change of the check like any other.
	Waits string `json:"waits,omitempty"`

	// Script is the digest of the script files that Run names and the repository holds. It is read
	// with the brief and never written in it: without it, a weaker script would keep the old pass.
	Script string `json:"-"`
}

// Hash binds a run to exactly what was asked.
func (c Check) Hash() string {
	c.Text, c.Unmatched, c.Timeout = "", nil, ""
	if c.Script != "" {
		return Digest([]any{c, c.Script})
	}
	return Digest(c)
}

// Runs gives what of c a runner carries out, as a check of the class whose rules hold for it, and
// whether that is anything. Whatever is about commands asks here: the command beside a model's
// question stands where a check of its place would, and must at least succeed.
func (c Check) Runs() (Check, bool) {
	if c.Class == "human" || strings.TrimSpace(c.Run) == "" {
		return c, false
	}
	if c.Class == "model" {
		c.Class = "host"
		if place, _ := ParseEnv(c.Env); place.Kind == "service" || place.Kind == "cluster" {
			c.Class = place.Kind
		}
		if len(c.Expect) == 0 {
			c.Expect = []Expect{{Kind: "exit", Op: "==", Value: "0"}}
		}
	}
	return c, true
}

// Typed reports whether matchers alone decide the check. Otherwise its text is the question, and
// changing the text changes the check.
func (c Check) Typed() bool {
	return c.Class != "human" && c.Class != "model" && c.Run != "" && len(c.Expect) > 0
}

// Question is what the check asks, without words that decide nothing.
func (c Check) Question() Check {
	c.Timeout = ""
	if c.Typed() {
		c.Text, c.Unmatched = "", nil
	}
	return c
}

// Asked names the question whole. Hash does not where the text is part of it.
func (c Check) Asked() string { return ChecksDigest([]Check{c}) }

// ChecksDigest names a whole list of checks, so that one approval covers exactly that list.
func ChecksDigest(cs []Check) string {
	h := sha256.New()
	for _, c := range cs {
		b, err := json.Marshal(c.Question())
		if err != nil {
			panic(err)
		}
		h.Write(append(append(b, c.Script...), '\n'))
	}
	return short(h.Sum(nil))
}

// digestSize is how many bytes of a sha256 every digest keeps that something is decided by. Fewer
// than 16 are not enough: one person can write two texts with the same digest, have the harmless
// one approved and exchange it. It is as long as a git object id, so nothing may tell the two apart by
// their length: each field and each verb says which of them it takes.
const digestSize = 20

func short(sum []byte) string { return hex.EncodeToString(sum[:digestSize]) }

// Sum is the digest of a text.
func Sum(b []byte) string {
	s := sha256.Sum256(b)
	return short(s[:])
}

// IsDigest reports whether s could be one, whole. A git object id could be one too.
func IsDigest(s string) bool {
	return len(s) == 2*digestSize && strings.Trim(s, "0123456789abcdef") == ""
}

// Digest is the digest of v's JSON.
func Digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return Sum(b)
}

// Actor is an identity. Login text alone proves nothing; UID is the forge's numeric id.
type Actor struct {
	Login string `json:"login,omitempty"`
	UID   int64  `json:"uid,omitempty"`
	Kind  string `json:"kind,omitempty"` // human, app, model, unknown
	For   string `json:"for,omitempty"`  // on whose behalf
}

// App: software acts under this identity.
func (a Actor) App() bool { return a.Kind == "app" || strings.HasSuffix(a.Login, "[bot]") }

// Called is how a sentence or a table speaks of the account: an app by its login, and a person without,
// because the board is public. The record, or the page that the sentence links to, says who it was.
func (a Actor) Called() string {
	switch {
	case a.Login != "" && a.App():
		return a.Login
	case a.Kind == "human":
		return "a person"
	case a.Login != "" || a.UID != 0:
		return "some account"
	}
	return "nobody the forge names"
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
	Blob     string `json:"-"` // git's id of that file's content, for a record
	Mate     string `json:"-"` // file of the outcome record that was read into this run

	Lines []string `json:"-"` // of an old page: those that say it
}

// File is the one it was read from, without the line that Src may name in it.
func (e *Event) File() string {
	if i := strings.LastIndexByte(e.Src, ':'); i > 0 {
		return e.Src[:i]
	}
	return e.Src
}

type StateChange struct {
	To   Status `json:"to"`
	From Status `json:"from,omitempty"`
	Why  string `json:"why,omitempty"`
	Run  string `json:"run,omitempty"` // to verified: the file name of the newest run it rests on
	Succ []ID   `json:"superseded-by,omitempty"`
}

type Run struct {
	Tree    string        `json:"tree,omitempty"`
	Main    string        `json:"main,omitempty"` // what origin/main was, when not the commit itself
	Checks  []CheckResult `json:"checks"`
	Started time.Time     `json:"started,omitzero"` // before the first check, in whole seconds; Event.At is the end, or when a pod run was ordered
	Verdict Result        `json:"verdict"`          // the runner's own overall call

	BaseCommit string `json:"base_commit,omitempty"` // where this repository stood for CheckResult.Base, when it was taken back

	Blocker *Blocker `json:"blocker,omitempty"` // why it could not finish
	Tool    string   `json:"tool,omitempty"`
	Model   string   `json:"model,omitempty"`
	Tier    string   `json:"tier,omitempty"`

	Dispatcher string `json:"dispatcher,omitempty"` // whose word Model and Tier are: the account that started the runner
	Order      string `json:"order,omitempty"`      // the one-time id of a run in a pod that had no login; Event.By ordered it and took it over
	Signed     string `json:"signed,omitempty"`     // the issue with the signed statement that says all this, as owner/name#N
}

// Outcome is what the run says of the work. A check that failed in it is a failure, whatever the run
// calls itself: held, or even a pass.
func (r *Run) Outcome() Result {
	if slices.ContainsFunc(r.Checks, func(c CheckResult) bool { return c.Result == Fail }) {
		return Fail
	}
	return r.Verdict
}

// Edited: the files that ran were not those of a commit.
func (r *Run) Edited() bool { return strings.Contains(r.Tree, "+") }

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
	Answer  *Answer  `json:"answer,omitempty"`  // of a check that a model answers

	Inputs []string `json:"inputs,omitempty"` // name=inherited or name=generated for service variables; name=kind:<input-root>/path for folders

	Main string `json:"main,omitempty"` // the commit of the default branch that it ran with instead, as whatever gets the login of the cluster does

	BaseRepos []Beside `json:"base_repos,omitempty"` // and those it read for Base
}

// Answer is what a model said, and where it looked. A command of the same check ran beside it, and
// its exit and output are in the result.
type Answer struct {
	Asked  string `json:"asked"` // Check.Asked of the question it read
	Path   string `json:"path,omitempty"`
	Lines  string `json:"lines,omitempty"`
	Reason string `json:"reason"` // for people; nothing is decided by it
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
	// Lacks is what the runner could not give the check, so that it did not start: login or machine.
	// It is empty where another run, or a later one, would do.
	Lacks string `json:"lacks,omitempty"`
}

const (
	LacksLogin   = "login"
	LacksMachine = "machine"
)

type Delivery struct {
	Repo   string `json:"repo,omitempty"`
	PR     int    `json:"pr,omitempty"`
	Merge  string `json:"merge"`
	Author Actor  `json:"author"`
	// Pushed is for the commits of the merge that name no forge id.
	Pushed []Pushed `json:"pushed,omitempty"`
}

// Pushed is the account that the forge says pushed a commit. Seen is what a second reader found in
// the commit, whose own name and address prove nothing.
type Pushed struct {
	Commit string `json:"commit"`
	By     Actor  `json:"by"`
	Seen   string `json:"seen"`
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
	// Compared: no comment says it either, whoever merges the conversion approves these checks alone.
	Compared *Compared `json:"compared,omitempty"`
	// Earlier: nor here, whoever merges the conversion takes these for the checks that the work found.
	Earlier *Earlier `json:"earlier,omitempty"`
}

// Compared names checks that a second reader found as strict as what they were before the work.
type Compared struct {
	Checks map[string]string `json:"checks"` // Check.Asked by id, "" of one that is gone
	List   string            `json:"list"`   // the file that names them, with its digest
	// Reader is who compared them where the owner did the work himself, and wrote none of it.
	Reader string `json:"reader,omitempty"`
}

// Earlier are the checks of a brief whose page was somewhere else when its work landed.
type Earlier struct {
	Checks map[string]string `json:"checks"` // Check.Asked by id
	// Commit and Page say where it was in this repository, on a branch or under another name. Without
	// them it was in another one, which readers of this one may not know of.
	Commit string `json:"commit,omitempty"`
	Page   string `json:"page,omitempty"`
	List   string `json:"list"`   // the file that names them, with its digest
	Reader string `json:"reader"` // who read that page and wrote none of the checks
	// Before: he asked the forge, and that commit was there before the work began and is no part of it. Its
	// own date proves nothing.
	Before bool `json:"beforeWork"`
}

var (
	readerForm = regexp.MustCompile(`^agent [a-z0-9]{1,40}$`)
	listForm   = regexp.MustCompile(`^[a-z0-9-]{1,60}\.json( sha256:[0-9a-f]{1,64})?$`)
)

// NamesReader and NamesList: what a record says of a reader and of a list has one form, since everyone
// who may see the repository reads it. Free text there could name a place that they may not know of.
func NamesReader(s string) bool { return readerForm.MatchString(s) }

func NamesList(s string) bool { return listForm.MatchString(s) }

type CheckChange struct {
	Check string `json:"check"`
	Old   string `json:"old"`
	New   string `json:"new"`
	Why   string `json:"why"`
	// Who wrote and who read a change that a conversion made: name and digest of each one's file.
	List   string `json:"list,omitempty"`
	Review string `json:"review,omitempty"`
}
