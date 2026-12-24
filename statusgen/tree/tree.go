// Package tree reads a repository once and hands every other package the same typed picture.
package tree

import (
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Tree is one repository at one moment. Nothing outside Load changes it.
type Tree struct {
	Root     string
	Rev      string    // "" = working tree, else the commit it was read at
	Now      time.Time // the only clock
	Repo     string    // owner/name
	Streams  []*Stream // name order; active board only
	Archived []*Stream
	ByID     map[fact.ID]*Brief // active and archived
	Reg      Registers
	Docs     []*Doc
	Git      *Git
	Forge    *Forge    // nil = not asked; a rule that needs it answers Unknown
	Config   *Config   // identities and options
	Changed  []string  // paths changed against Base, when a base was given
	Base     *Tree     // the same repository at the merge base, for gates
	Gaps     []Gap     // what could not be read: never silently empty
	Cites    []Cite    // the pull requests of other repositories that the change against Base names
	There    []Landing // those of them, and of what open briefs name, that the clones beside this one hold

	// Paths is every file and directory at this moment, for "does it exist" questions.
	// nil = not listed; a rule that needs it answers Unknown.
	Paths map[string]PathKind

	owners func() (map[string]map[string]*Commit, error)
	read   func(p string) ([]byte, error)
}

type PathKind uint8

const (
	Absent PathKind = iota
	File
	Exec
	Dir
)

// Gap is something that should have been readable and was not.
type Gap struct {
	Path, Why string
	Blocks    bool // the board would be wrong without it
}

type Stream struct {
	Name, Title, Repo, Serves, Status, Priority, Track string
	External, Tiering, Theme                           string
	Owner, Board, Spec                                 string
	Traced                                             bool
	Issues                                             []string
	MaxConcurrent                                      int
	Marked                                             bool   // the brief table sits between the generated-region markers
	Path                                               string // its directory
	Native                                             bool   // read from records, not markdown
	Briefs                                             []*Brief
	Meta                                               map[string]any // raw frontmatter, for schema rules only
	Extra                                              map[string]any // typed stream frontmatter not named above (mission, milestones)
	Bad                                                []string       // frontmatter fields and table rows that do not read
	LastTouch                                          time.Time
}

type Brief struct {
	ID                                                  fact.ID
	UUID, Name, Title, Schema                           string // Name is the declared `brief:` id
	Revision, Wave                                      int
	Effort, Gate, Value, ExecTier, Domain               string
	Authored                                            time.Time
	Risk                                                fact.Risk
	RiskSet                                             bool // all four answers present
	Depends, Unblocks                                   []string
	Gates, Feathers                                     []fact.Edge
	Handoffs                                            []fact.Handoff
	Milestones                                          []string
	Issues, Consumers, Files, Satisfies                 []string
	BlockedBy, HomedIn, DeliverableRepo, Design, Ruling string
	DecisionIssue                                       int
	Measures                                            *string
	Placeholder                                         bool // an issue standing in for a brief
	Path                                                string
	Stream                                              *Stream
	InTable                                             bool // listed on the stream's board
	Archived                                            bool
	Meta                                                map[string]any // raw frontmatter, for schema rules only
	Checks                                              []fact.Check
	Events                                              []fact.Event
	State                                               fact.State // Reduce(Checks, Events)
	Legacy                                              *Legacy    // display cells of an unconverted brief; nil when native
	BodyHash                                            string
	Bad                                                 []string // fields of the wrong shape, left at zero

	Why, GateWhy, ExecTierWhy, SplitFrom string
	Sources, Supersedes, TrackedIn       []string
	Delivers                             []Delivers
	Parallel                             []Shard
	Withdrawal                           *Withdrawal
	Holds                                []Hold

	// Issue placeholders only.
	Labels                  []string
	Blocked, CloseCandidate string
	Intake, IntakeWhy       string // how far the triage of the issue got; "" = nothing to settle
}

// Cite is a pull request as somebody named it. Repo is owner/name where the register knows it.
type Cite struct {
	Repo string
	PR   int
}

// Delivers says which part of a brief lands in which repository.
type Delivers struct{ In, Covers, Note string }

// Shard is one part of a brief that can be built in parallel.
type Shard struct {
	Name  string
	Files []string
}

type Withdrawal struct {
	Date, Reason string
	SupersededBy []string
}

// Legacy keeps the hand-typed cells the old board prints. Display only: no rule may decide on them.
type Legacy struct {
	Verified, Reviewed string
	Cell               string // the Brief cell as typed, link and all
	Status, Effort     string
	Wave               int
}

// Registers are the typed side files under docs/streams.
type Registers struct {
	Findings     []Record
	Intake       []Record
	Decisions    []Record
	Requirements []Record
	Deploys      []Record
	Drives       []Record
	Aliases      map[string]Alias // graph-repos.yaml
	Cell, Self   string           // graph-repos.yaml: this cell, and this repository's own alias
	Pins         []Pin            // .assay-versions
	Publication  []Publication    // docs/publication-manifest.yaml
}

// Record is one register entry: a few common fields and the rest typed by its schema.
type Record struct {
	ID, Path, Title, Status string
	Date                    time.Time
	Affects                 []string
	Fields                  map[string]any
	Drills, Undrilled       int // a runbook's drill rows, and those without evidence
}

// Pin is one released artifact this repository runs.
type Pin struct {
	Artifact, Tag string
	Exempt        bool // carries a same-tag exemption
}

// Publication says what happens to a path when the repository is published.
type Publication struct{ Path, Disposition string }

type Alias struct {
	Repo, Cell  string
	Unpublished bool
	Streams     []*Stream // a sibling checkout next to this one, when present
	ByID        map[fact.ID]*Brief
	Why         string // why Streams is empty
}

// Doc is a markdown file seen only as links and anchors.
type Doc struct {
	Path  string
	State string // first word after "**Status:**" in its header, or frontmatter status; "" = neither
	Words int
	Links []Link
}

type Link struct {
	Line   int
	Target string
	Text   string // what a markdown link shows
	Tick   bool   // a backticked path, not a markdown link
	OK     fact.Result
}

// Git is what one pass over history says.
type Git struct {
	Head      string
	Shallow   bool
	Commits   []*Commit // newest first
	ByHash    map[string]*Commit
	Delivered map[fact.ID][]*Commit // first-parent merges whose commits carry a `Brief:` trailer for the id
	Touched   map[string]*Commit    // newest commit per path
	Records   map[string]*Commit    // the commit each record file first landed with, by the file's own name
	Landing   map[*Commit]*Commit   // the first-parent commit that brought each one in
	Err       error
}

type Commit struct {
	Hash, Subject string
	Email         string // as recorded, lower case
	Parents       []string
	At            time.Time
	Author        fact.Actor
	Briefs        []fact.ID
	Trailers      map[string][]string
	Files         []string // every path it changes; none for a merge
	PR            int
	body          string // of the board job's own commits only
	Code          bool   // itself changes a path outside docs/, changelog/ and STATUS.md; a merge does not
}

// OlderPRs in Missing says that the list of merged pull requests stops before the oldest. What it
// has can be used; that it lacks one proves nothing.
const OlderPRs = "older-prs"

// BugIssues in Missing says why the list of issues that report a bug is not whole.
const BugIssues = "bug-issues"

// Forge is one read of the forge, taken before any check runs.
type Forge struct {
	PRs      map[int]*PR
	Issues   map[int]*Issue
	Branches []string // open heads, for claims
	Bugs     []int    // issues that report a bug, open or closed; nil = not asked
	At       time.Time
	Missing  map[string]string // area → why it could not be read
}

type PR struct {
	Number                    int
	Title, Body, State, Merge string
	Head                      string
	Author                    fact.Actor
	Labels                    []string
	MergedAt                  time.Time
	Comments                  []Comment
	HeadSHA                   string    // the commit that was merged, or the open head
	Briefs                    []fact.ID // `Brief:` trailers of the body
	BodyRead                  bool      // the body's edit history was read
	BodyEdited                time.Time // last edit of the body; zero = never edited
	Reviews                   []Review  // oldest first
	Files                     []string  // of an open one, both names of a renamed file
	MoreFiles                 int       // files the read did not return
	Fork                      bool      // its branch is in another repository
}

// Review is one submitted review; Commit is the head it was given against.
type Review struct {
	Author fact.Actor
	State  string // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED
	Commit string
	At     time.Time
}

type Issue struct {
	Number                   int
	Title, Body, State       string
	Labels                   []string
	Author                   fact.Actor
	Created, Updated, Closed time.Time
	Comments                 []Comment
	BodyEdited               time.Time    // last edit of the body; zero = never
	LabelLog                 []LabelEvent // oldest first
	History                  bool         // Comments, BodyEdited and LabelLog are all there, to the end
	States                   []StateEvent // each close and reopen, oldest first
	StatesRead               bool         // States is there, to the end
}

type StateEvent struct {
	Closed      bool
	By          fact.Actor
	At          time.Time
	Reason, Via string // why and through what it was closed, in the forge's words; "" = not said
}

// ByHand is the Via of a close by somebody who looked at the issue, and not at a change that
// names it.
const ByHand = "hand"

type LabelEvent struct {
	Label   string // "" when the forge no longer names it
	By      fact.Actor
	At      time.Time // zero when unreadable
	Removed bool
}

type Comment struct {
	ID     int64
	Author fact.Actor
	Body   string
	At     time.Time
	Edited bool
}

// Config is who is trusted with what.
type Config struct {
	Humans    map[string]fact.Actor // short name → forge identity
	Trusted   []fact.Actor
	Bots      map[string]fact.Actor // role → app identity
	Former    map[string]fact.Actor // people who left: their old acts still count
	Authors   map[string]fact.Actor // login → may put work on the board unattended
	Bless     fact.Actor            // the one identity that may admit outside work
	Repos     map[string]string     // owner/name → visibility, "unknown" when not stated; see ReposKey
	HomeRepo  string
	StreamCap int               // 0 = not set
	Opts      map[string]string // every roster key as written
	Notes     []string          // entries that cannot take effect
	Bad       bool              // there is a roster and an entry of it does not read, so nobody is trusted
}
