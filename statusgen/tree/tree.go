// Package tree reads a repository once and hands every other package the same typed picture.
package tree

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/deskcore/issueflow"
	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
)

// Tree is one repository at one moment. Nothing outside Load changes it.
type Tree struct {
	Root      string
	Rev       string    // "" = working tree, else the commit it was read at
	Now       time.Time // the only clock
	Repo      string    // owner/name
	Here      bool      // the answer stays on this computer, so it may tell of any repository that is there
	Assumed   bool      // Repo is only what this computer calls home: nothing in the checkout names it
	Streams   []*Stream // name order; active board only
	Archived  []*Stream
	ByID      map[fact.ID]*Brief // active and archived
	Reg       Registers
	Docs      []*Doc
	Sizes     map[string]int // the words of the files asked for, if they are there
	Git       *Git
	Forge     *Forge              // nil = not asked; a rule that needs it answers Unknown
	Heads     *Forge              // the branches, when they are all that was read and the rest is judged as not asked for
	Config    *Config             // identities and options
	Changed   []string            // paths changed against Base, when a base was given
	Base      *Tree               // the same repository at the merge base, for gates
	RiskPaths map[string][]string // what topology.yaml adds, by owner/name in lower case
	Gaps      []Gap               // what could not be read: never silently empty
	Proposals []Proposal          // the pull requests that this change is
	Cites     []Cite              // the pull requests of other repositories that the change against Base names
	Mains     map[string][]string // the first-parent history of those repositories, newest first, by owner/name in lower case
	There     []Landing           // those of them, and of what open briefs name, that the clones beside this one hold

	// Paths is every file and directory at this moment, for "does it exist" questions.
	// nil = not listed; a rule that needs it answers Unknown.
	Paths map[string]PathKind

	owners   func() (*lineHistory, error)
	nextDoor func() (map[fact.ID][]Landing, []string)
	nearby   func(repo string) *neighbour
	beheld   func() []Beside
	boards   bool   // Options.Boards
	origin   string // the address of origin as it was read, when nobody named the repository
	around   Around
	pageAt   func(b *Brief, commit string) (string, error)
	wasHere  func(b *Brief, landing string) (string, error)
	since    func(b *Brief, landing *Commit) (Since, error)
	remade   func(merge string) (sides, own []string, err error)
	works    *memo[*Commit, Work]
	fieldsAt func(b *Brief, commit string) (map[string]any, error)
	touching *memo[*Commit, touching] // by the newest one
	nextTo   *memo[string, nextTo]    // by alias
	expect   func(*Brief, []string)
	objects  func() (*catFile, error)
	listed   func(hash string) (*commit, error) // an older commit, read once
	earlier  Earlier
	erased   func(*Brief) ([]Erased, error)
	names    func(*Brief) []string // where its page has been
	logged   map[fact.ID][]legacy.Outcome
	failed   *failure
	read     func(p string) ([]byte, error)
}

type PathKind uint8

const (
	Absent PathKind = iota
	File
	Exec
	Dir
)

// Proposal is a pull request under judgement and the briefs here that its text says it delivers.
type Proposal struct {
	PR     int
	Briefs []fact.ID
	Unread string // why the text was not read; what it delivers is not known then
}

// failure keeps the first read of this repository that git broke off.
type failure struct {
	mu   sync.Mutex
	err  error
	cat  *catFile
	none bool // there is no history that it could fail to read
}

func (f *failure) note(what string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err != nil && f.err == nil {
		f.err = fmt.Errorf("%s: %w", what, err)
	}
}

// Broken says that git failed in a read of this repository, also in one that somebody asked for after
// the tree was loaded. It belongs to no file, so what the tree says of any brief may be wrong. What git
// fails to tell of a repository next door is not in it: that one need not be there.
func (t *Tree) Broken() error {
	f := t.failed
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.none {
		return nil
	} else if f.err == nil && f.cat != nil {
		return f.cat.broken(nil)
	}
	return f.err
}

// Gap is something that should have been readable and was not.
type Gap struct {
	Path, Why string
	Blocks    bool // the board would be wrong without it; Load says why where it would not be
}

// About is a file of a stream, or an entry that only its own register reads. Any other source is
// needed by all, and an unread finding may be against any brief.
func (g Gap) About() Subject {
	for _, dir := range []string{streamsDir, archiveDir, "docs/roadmap/drives"} {
		if rest, in := strings.CutPrefix(g.Path, dir+"/"); in {
			if name, _, _ := strings.Cut(rest, "/"); name == "findings" || dir == streamsDir && strings.Contains(name, ".") {
				return Subject{}
			}
			return Subject{Paths: []string{g.Path}}
		}
	}
	if g.Path == pinFile || g.Path == publicationFile {
		return Subject{Paths: []string{g.Path}}
	}
	return Subject{}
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
	Inputs                                              []string // all that its checks read; nil when it does not say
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
	Probes       []string         // docs/streams/.pod-probes: the scripts that may have the login of the cluster
}

// Record is one register entry: a few common fields and the rest typed by its schema.
type Record struct {
	ID, Path, Title, Status string
	Date                    time.Time
	Affects                 []string
	Fields                  map[string]any
	Body                    string `json:"-"` // the text below the frontmatter
	Drills, Undrilled       int    // a runbook's drill rows, and those without evidence
	Handoff                 *issueflow.IntakeHandoff
	NoHandoff               string // why the judgment the entry names was not read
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
	tree        *Tree
	board       *Board // the checkout it was read from, when Options.Boards asks
}

// Doc is a markdown file seen only as links and anchors.
type Doc struct {
	Path  string
	State string // first word after "**Status:**" in its header, or frontmatter status; "" = neither
	Words int
	Links []Link
	Lost  bool // its header says approved or routed, and not which stream the work goes to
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
	Records   map[Written]*Commit   // the commit each record first landed with; nil when that is not clear
	Landing   map[*Commit]*Commit   // the first-parent commit that brought each one in
	Converted *Commit               // the landing that turned the whole board into records; nil: none, or in parts
	Err       error

	first *Commit   // the landing that brought the first converted records
	chain []*Commit // the first-parent line, for which every brief asks
}

type Commit struct {
	Hash, Subject string
	Email         string // as recorded, lower case
	Parents       []string
	At            time.Time
	Author        fact.Actor
	Briefs        []fact.ID
	Title         fact.ID // the brief that its title starts with; of a merge, the title of its pull request
	Trailers      map[string][]string
	Files         []string  // every path it changes; none for a merge, see Tree.Landing and Tree.Works
	Net           []string  // of a merge into the default branch, every path that differs from before it; nil: not read
	Wrote         []Written // the records among them that it adds or changes
	Gone          []Written // and those that it takes away
	PR            int
	body          string // of the board job's own commits only
	pull          string // the title of the pull request, where the subject is the merge button's
	reverts       []reverted
	Code          bool // itself changes a path outside docs/, changelog/ and STATUS.md; a merge does not
}

// OlderPRs in Missing says that the list of merged pull requests stops before the oldest. What it
// has can be used; that it lacks one proves nothing.
const OlderPRs = "older-prs"

// These in Missing speak of Made: why it is not known at all, and why finished pull requests that did
// not change lately are not in it.
const (
	BranchPRs      = "branch-prs"
	OlderBranchPRs = "older-branch-prs"
)

// NotAsked in Missing says that this call had no use for the area.
const NotAsked = "it was not asked for"

// These in Missing say why a list of labelled issues is not whole.
const (
	BugIssues      = "bug-issues"
	DecisionIssues = "decision-issues"
)

// Forge is one read of the forge, taken before any check runs.
type Forge struct {
	PRs      map[int]*PR
	Issues   map[int]*Issue
	Branches List[string]   // open heads, for claims
	Tips     List[Tip]      `json:",omitzero"` // where those stand; a desk tool from before it does not say
	Made     List[BranchPR] // the pull requests made from the branches that hold a brief

	Commits map[string]*Signed // by full hash

	Bugs, Decisions List[int] // issues that report a bug or ask a person, open or closed
	At              time.Time
	Missing         map[string]string // area → why it could not be read
	Down            []string          `json:",omitempty"` // the kinds of read that gave no answer at all
	Used            string            `json:"-"`          // what the reads cost

	// Elsewhere is what was read of other repositories, by owner/name in lower case: only the state and
	// the labels of the issues that hold work back here. The token of a job reads none of it.
	Elsewhere map[string]*Forge `json:",omitempty"`
}

// BranchPR is what a pull request says about the branch it was made from.
type BranchPR struct {
	Number         int
	Branch, Commit string // the commit it ended at, or its open head
	Merge          string `json:",omitempty"` // the commit that its merge made, where the forge says so
	State          string // OPEN, MERGED or CLOSED
	From           string // whose branch it is: "same" for one of this repository, "fork", or "" when that is not known
	Into           string // the branch it is for, or "" when that was not read
	Author         fact.Actor
}

// OnMain: what was merged into this branch is on the main one. A merge into any other says nothing of main,
// where all that is judged here stands.
func OnMain(into string) fact.Result {
	switch into {
	case "":
		return fact.Unknown
	case "main":
		return fact.Pass
	}
	return fact.Fail
}

// Tip is the commit a branch stands at.
type Tip struct{ Branch, SHA string }

type PR struct {
	Number                    int
	Title, Body, State, Merge string
	Head, Into                string // the branch it was made from, and the one that it is for
	Author                    fact.Actor
	Labels                    []string
	MergedAt                  time.Time
	Comments                  List[Comment]
	HeadSHA                   string       // the commit that was merged, or the open head
	Briefs                    []fact.ID    // `Brief:` trailers of the body
	BodyRead                  bool         // the body's edit history was read
	BodyEdited                time.Time    // last edit of the body; zero = never edited
	Reviews                   List[Review] // oldest first
	Files                     List[string] // of an open one, both names of a renamed file
	MoreFiles                 int          // files the read did not return
	Fork                      bool         // its branch is in another repository
}

// Review is one submitted review; Commit is the head it was given against.
// Signed is what the forge itself says about a commit. Everything else about who made it is typed.
type Signed struct {
	SHA               string
	Verified          bool         // the forge vouches for the signature
	Mute              bool         // the read says nothing of a signature
	Author, Committer fact.Actor   // the accounts it links to the addresses, whoever typed those
	Changes           List[Change] // the pull requests that hold it: the one that landed it, else the open ones
	Parts             List[Signed] // of a squash merge, the commits it was made from
}

// Change is a pull request as the read of a commit names it.
type Change struct {
	Number int
	Merge  string // the commit it landed as
	Opener fact.Actor
}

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
	Comments                 List[Comment]
	BodyEdited               time.Time        // last edit of the body; zero = never
	LabelLog                 List[LabelEvent] // oldest first
	History                  bool             // Comments, BodyEdited and LabelLog are all there, to the end
	States                   List[StateEvent] // each close and reopen, oldest first
}

type StateEvent struct {
	Closed      bool
	By          fact.Actor
	At          time.Time
	Reason, Via string // why and through what it was closed, in the forge's words; "" = not said
}

// IsAChange is in Missing for an issue read whose number is a pull request's, in the words of the read verb.
const IsAChange = "is a change, not an issue"

// AsksAPerson is the label of an issue that only a person can settle.
const AsksAPerson = "needs-decision"

// ByHand is the Via of what somebody did on the issue itself: a close that is not that of a change
// which names it, a label that no app put on or took off for them.
const ByHand = "hand"

type LabelEvent struct {
	Label   string // "" when the forge no longer names it
	By      fact.Actor
	At      time.Time // zero when unreadable
	Removed bool
	Via     string // ByHand, or "app" when software acted under the account; "" = not said
}

type Comment struct {
	ID     int64
	Author fact.Actor
	Body   string
	At     time.Time
	Edited bool
	// EditedAt is the last edit; zero when there was none, or when the forge did not say when.
	EditedAt time.Time
	// Internal: the forge shows it to members of the project only. GitLab has such comments.
	Internal bool `json:",omitempty"`
}

// Config is who is trusted with what.
type Config struct {
	Humans    map[string]fact.Actor // short name → forge identity
	Trusted   []fact.Actor
	Bots      map[string]fact.Actor // role → app identity
	forges    []string              // the forge of each app
	emails    map[string]fact.Actor // address → the account of a role that commits with it
	Former    map[string]fact.Actor // people who left: their old acts still count
	Authors   map[string]fact.Actor // login → may put work on the board unattended
	Bless     fact.Actor            // the one identity that may admit outside work
	Repos     map[string]string     // owner/name → visibility, "unknown" when not stated; see ReposKey
	Strong    trust.Models          // models that may verify a guarded brief
	RiskPaths []string              // what this roster adds to the risk paths
	RiskWords []string              // the words it adds to riskWords
	HomeRepo  string
	StreamCap int               // 0 = not set
	Opts      map[string]string // every roster key as written
	Notes     []string          // entries that cannot take effect
	file      string            // where they were read, when that was a file
	Unread    bool              // the file that says who is trusted is not there or cannot be read
	Bad       bool              // there is a roster and an entry of it does not read, so nobody is trusted
	digest    string
}
