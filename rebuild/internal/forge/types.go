package forge

import "time"

// The types below are what both forges answer with; some are printed as JSON.

// Repo is one repository on a forge.
type Repo struct {
	Owner string
	Name  string
}

type Account struct {
	Login string
	ID    int64
	Type  string `json:",omitempty"`
	State string `json:",omitempty"`
}

// PullRequest is a pull or merge request.
type PullRequest struct {
	Number            int
	State             string
	Draft             bool
	NodeID            string
	Title             string `json:",omitempty"`
	ChangedFiles      int
	Author            Account
	HeadSHA           string
	Mergeable         string
	MergeStateStatus  string `json:",omitempty"`
	Labels            []string
	URL               string
	HeadRef           string
	BaseSHA           string `json:",omitempty"`
	BaseRef           string
	UpdatedAt         string
	Body              string `json:",omitempty"`
	MergedAt          string `json:",omitempty"`
	Merged            bool   `json:",omitempty"`
	GitLabMergeStatus string `json:",omitempty"`
	CrossRepo         string `json:",omitempty"`
	MergeCommitSHA    string `json:",omitempty"`
}

type MergeHold struct {
	State      string
	ID         string
	ResolvedBy string
	Head       string
}

type MergeHoldUpdate struct {
	Resolved bool
	Head     string
	Reason   string
}

type Issue struct {
	Number        int
	State         string
	Author        Account
	IsPullRequest bool
	Title         string   `json:",omitempty"`
	URL           string   `json:",omitempty"`
	Labels        []string `json:",omitempty"`
	Body          string   `json:",omitempty"`
	ClosedBy      Account  `json:",omitzero"`
	CreatedAt     string   `json:",omitempty"`
	UpdatedAt     string   `json:",omitempty"`
	Confidential  bool     `json:",omitempty"`
}

// Review is one submitted review, or an approval on GitLab.
type Review struct {
	URL           string `json:",omitempty"`
	accountIDOnly bool
	ID            int64
	Author        Account
	State         string
	CommitID      string
	Body          string
	SubmittedAt   string
}

type ChangedFile struct {
	Filename         string
	PreviousFilename string
	Status           string
	Patch            string `json:",omitempty"`
	PatchAbsent      bool   `json:",omitempty"`
}

type StatusContext struct {
	RunID     string `json:",omitempty"`
	URL       string `json:",omitempty"`
	State     string
	Context   string
	CreatedAt string
}

type CheckRun struct {
	URL         string `json:",omitempty"`
	JobID       string `json:",omitempty"`
	RunID       string `json:",omitempty"`
	ID          string
	Name        string
	Status      string
	Conclusion  string
	StartedAt   string
	CompletedAt string
	AppSlug     string
}

type ChecksAtHead struct {
	CombinedState       string
	StatusTotalCount    int
	Statuses            []StatusContext
	CheckRunsTotalCount int
	CheckRuns           []CheckRun
}

type CheckSuitesAtHead struct {
	TotalCount int
	Suites     []CheckSuite
}

type CheckSuite struct {
	ID         string
	App        string
	Status     string
	Conclusion string
	RunCount   int
	CreatedAt  string
}

type DraftChangeInput struct {
	Title string
	Body  string
	Head  string
	Base  string
}

type PullRef struct {
	Number int
	NodeID string
	URL    string
}

type ReviewInput struct {
	HeadSHA string
	Event   string
	Body    string
	Report  func(note string)
}

type IssueInput struct {
	Title string
	Body  string
}

type IssueRef struct {
	Number int
	URL    string
}

type EditChangeInput struct {
	Title string
	Body  string
}

type SearchIssuesInput struct {
	Query               string
	OpenOnly            bool
	DecisionGateMarkers bool
	DecisionGateBrief   string
	DecisionGateLegacy  bool
	FilingKey           string
}

type IssueSearchResult struct {
	Number   int
	Title    string
	State    string
	Labels   []string
	URL      string
	Body     string `json:",omitempty"`
	Author   string `json:",omitempty"`
	AuthorID int64  `json:",omitempty"`
}

type LabelSpec struct {
	Name        string
	Color       string
	Description string
}

type LabelChange struct {
	Target         Target
	Add            []LabelSpec
	Remove         []string
	RemoveFamilies []string
}

type LabelOutcome struct {
	Added   []string
	Removed []string
}

type Comment struct {
	ID         string
	DatabaseID int64
	Author     Account
	Body       string
	Minimized  bool
	CreatedAt  string
	URL        string
	UpdatedAt  string `json:",omitempty"`
	Internal   bool   `json:",omitempty"`
}

type CommentRef struct {
	ID         string
	DatabaseID int64
	URL        string
}

// FileContent is a file read from a branch; Kind says whether it is known to be a plain file.
type FileContent struct {
	Content []byte
	SHA     string
	Exists  bool
	Kind    string `json:",omitempty"`
}

type ReadFileInput struct {
	File string
	Ref  string
}

// WriteFileInput asks for one commit on a branch, with the conditions it was judged under.
type WriteFileInput struct {
	File         string
	Branch       string
	Content      []byte
	Message      string
	AppendOnly   bool
	AllowShrink  bool
	StartBranch  string
	ExpectedSHA  string
	ExpectAbsent bool
	ExpectedHead string
	Delete       bool
	Companions   []CompanionFile
}

type CompanionFile struct {
	File    string
	Content []byte
}

type WriteFileResult struct {
	Changed                  bool
	ContentID                string
	CommitSHA                string
	Author                   string
	DefaultBranchNotWritable bool
	Rows                     int
	PriorRows                int
}

type PushTransport struct {
	RemoteHost           string
	TokenUsername        string
	CredentialHelperHint string
}

type RollupNode struct {
	Typename    string
	ID          string `json:",omitempty"`
	Name        string
	Status      string
	Conclusion  string
	StartedAt   string
	CompletedAt string
	Context     string
	State       string
	CreatedAt   string
}

type OpenChange struct {
	Number           int
	Title            string
	Body             string
	State            string
	Draft            bool
	CreatedAt        string
	LastEditedAt     string
	UpdatedAt        string `json:",omitempty"`
	Author           Account
	Labels           []string
	HeadSHA          string
	HeadRef          string
	BaseRef          string
	MergeStateStatus string
	Mergeable        string `json:",omitempty"`
	Rollup           []RollupNode
	HeadCommittedAt  string `json:",omitempty"`
}

type OpenChanges struct {
	Changes        []OpenChange
	TruncatedAtCap bool
	Cap            int
}

type ReviewQueue struct {
	Visibility     string `json:",omitempty"`
	Changes        []QueuedChange
	TruncatedAtCap bool
	Cap            int
}

type QueuedChange struct {
	OpenChange
	MonitorChecksComplete bool `json:"-"`
	Reviews               []Review
	ReviewsComplete       bool
}

type ChangeStates struct {
	Open    bool
	Merged  bool
	Closed  bool
	HeadRef string
}

type ChangeRef struct {
	Number    int
	State     string
	HeadSHA   string
	HeadRef   string
	Title     string
	Body      string
	MergedAt  string
	UpdatedAt string  `json:",omitempty"`
	Author    Account `json:",omitzero"`
	BaseRef   string  `json:",omitempty"`
	CrossRepo string  `json:",omitempty"`
	HeadRepo  string  `json:",omitempty"`
}

type ChangeList struct {
	Changes    []ChangeRef
	Incomplete bool
	PageCap    int
}

type IssueSummary struct {
	Number    int
	Title     string
	Author    Account
	Labels    []string
	CreatedAt string
	UpdatedAt string `json:",omitempty"`
	URL       string `json:",omitempty"`
	State     string `json:",omitempty"`
	ClosedAt  string `json:",omitempty"`
}

type IssueListQuery struct {
	State string
	Label string
}

type IssueList struct {
	Issues     []IssueSummary
	Incomplete bool
	PageCap    int
}

type IssueStateEvent struct {
	Kind      string
	Actor     Account
	CreatedAt string
}

type ClosingChange struct {
	Repo   string
	Number int
	Merged bool
	Author Account
}

type IssueStateHistory struct {
	Events         []IssueStateEvent
	ClosingChanges []ClosingChange
	Complete       bool
}

type ChangeCommits struct {
	SHAs     []string
	Complete bool
}

type LabelHistory struct {
	Events   []LabelEvent
	Complete bool
}

// TrustPayload is who wrote on an item and when, and whether that is all of it.
type TrustPayload struct {
	BodyHistoryKnown bool `json:"-"`
	BodyEdited       time.Time
	Events           []ContentEvent
	Complete         bool
}

type RepoCommit struct {
	Parents        []string      `json:"-"`
	Files          []ChangedFile `json:"-"`
	FilesComplete  bool          `json:"-"`
	SHA            string
	CommittedDate  string
	AuthorLogin    string
	CommitterLogin string
}

type RefComparison struct {
	Commits         []RepoCommit `json:"-"`
	CommitsComplete bool         `json:"-"`
	Files           []ChangedFile
	AheadBy         int
	BehindBy        int
	Status          string
}

type ChangeSearchResult struct {
	Repo      string
	Number    int
	Title     string
	CreatedAt string
}

type ChangeSearchResults struct {
	Results        []ChangeSearchResult
	TruncatedAtCap bool
	Cap            int
}

type RunWorkflowInput struct {
	Workflow string
	Ref      string
	Inputs   map[string]string
	Actor    string
}

type RunRef struct {
	ID  string
	URL string `json:",omitempty"`
}

type ApproveGateInput struct {
	Gate  string
	Shape string
}

type RunState struct {
	Status     string
	Conclusion string `json:",omitempty"`
	URL        string `json:",omitempty"`
}

type WorkflowRunSubject struct {
	Event        string
	Path         string
	DisplayTitle string
	HeadSHA      string
}

type RunLogPart struct {
	Name      string
	Text      string
	Truncated bool `json:",omitempty"`
}

func (r Repo) Slug() string { return r.Owner + "/" + r.Name }

// LabelEvent is one label put on or taken off an item.
type LabelEvent struct {
	Name        string
	AppliedBy   string
	AppliedByID int64
	CreatedAt   string
	Removed     bool
}

// ContentEvent is one comment or review, as the trust rules see it.
type ContentEvent struct {
	Author    string
	AuthorID  int64
	CreatedAt time.Time
	EditedAt  time.Time
	ForgeBot  bool `json:",omitempty"`
}

// Kind names a forge.
type Kind string

const (
	KindGitHub Kind = "github"
	KindGitLab Kind = "gitlab"
)

// Target says whether a number is an issue or a change; GitLab counts them apart.
type Target string

const (
	TargetIssue  Target = "issue"
	TargetChange Target = "change"
)

const (
	Mergeable            = "MERGEABLE"
	MergeableConflicting = "CONFLICTING"
	MergeableUnknown     = "UNKNOWN"

	CrossRepoSame = "same"
	CrossRepoFork = "fork"

	HoldNotApplicable = "NOT_APPLICABLE"
	HoldAbsent        = "ABSENT"
	HoldUnresolved    = "UNRESOLVED"
	HoldResolved      = "RESOLVED"

	FileRegular   = "file"
	FileSymlink   = "symlink"
	FileSubmodule = "submodule"
	FileUnproven  = "unproven"

	RunQueued     = "queued"
	RunInProgress = "in_progress"
	RunWaiting    = "waiting"
	RunCompleted  = "completed"

	GateEnvironment = "environment"
	GateManualJob   = "manual-job"
)
