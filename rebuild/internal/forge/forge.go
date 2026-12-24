package forge

import "encoding/json"

// Forge is one repository host.
type Forge interface {
	Reads
	Writes
}

type Reads interface {
	GetPullRequest(repo Repo, number int) (*PullRequest, error)
	OpenChangeForBranch(repo Repo, branch string) (*PullRequest, error)
	ListOpenChanges(repo Repo) (*OpenChanges, error)
	ReviewQueueSnapshot(repo Repo) (*ReviewQueue, error)
	ListChanges(repo Repo, states ChangeStates) (*ChangeList, error)
	ListChangeCommits(repo Repo, number int) (*ChangeCommits, error)
	ListChangedFiles(repo Repo, number int) ([]ChangedFile, error)
	ChangeDiff(repo Repo, number int) (string, error)
	SearchOpenChanges(owner string) (*ChangeSearchResults, error)
	// ReviewsAtHead reads every review, with the head each was given at.
	ReviewsAtHead(repo Repo, number int) ([]Review, error)
	ReadMergeHold(repo Repo, number int) (*MergeHold, error)
	MergeRequirements(repo Repo, number int) (*MergeRequirements, error)

	GetIssue(repo Repo, number int) (*Issue, error)
	GetIssueTyped(repo Repo, number int, kind Target) (*Issue, error)
	ListOpenIssues(repo Repo) ([]IssueSummary, error)
	ListIssues(repo Repo, in IssueListQuery) (*IssueList, error)
	SearchIssues(repo Repo, in SearchIssuesInput) ([]IssueSearchResult, error)
	IssueStateEvents(repo Repo, number int) (*IssueStateHistory, error)
	ListComments(repo Repo, number int) ([]Comment, error)
	ListCommentsTyped(repo Repo, number int, kind Target) ([]Comment, error)
	PRTrustEvents(repo Repo, number int) (*TrustPayload, error)
	IssueTrustEvents(repo Repo, number int) (*TrustPayload, error)
	IssueContentEvents(repo Repo, number int) (*TrustPayload, error)

	ListLabels(repo Repo) ([]string, error)
	ListLabelEvents(repo Repo, number int) ([]LabelEvent, error)
	ListIssueLabelEvents(repo Repo, number int) ([]LabelEvent, error)
	IssueLabelHistory(repo Repo, number int) (*LabelHistory, error)

	ChecksAtHead(repo Repo, sha string) (*ChecksAtHead, error)
	CheckSuitesAtHead(repo Repo, sha string) (*CheckSuitesAtHead, error)
	RequiredStatusChecks(repo Repo, branch string) ([]string, error)
	RunStatus(repo Repo, run RunRef) (*RunState, error)
	RunLog(repo Repo, run RunRef) ([]RunLogPart, error)
	ListWorkflowFiles(repo Repo, ref string) ([]string, error)

	RepoVisibility(repo Repo) (string, error)
	RepoDefaultBranch(repo Repo) (string, error)
	RepoHardeningRead(repo Repo, kind string) (json.RawMessage, error)
	ReadFile(repo Repo, in ReadFileInput) (*FileContent, error)
	GetCommit(repo Repo, sha string) (*RepoCommit, error)
	ListRecentCommits(repo Repo, limit int) ([]RepoCommit, error)
	ListFileCommits(repo Repo, ref, file string, limit int) ([]RepoCommit, error)
	ListCommitChanges(repo Repo, sha string) ([]int, error)
	CompareRefs(repo Repo, base, head string) (*RefComparison, error)
	MatchingRefs(repo Repo, prefix string) ([]string, error)
	PushTransportHint(repo Repo) PushTransport
}

type Writes interface {
	CreateDraftChange(repo Repo, in DraftChangeInput) (*PullRef, error)
	EditChange(repo Repo, number int, in EditChangeInput) error
	MarkReadyForReview(id string) error
	ConvertToDraft(id string) error
	PostReview(repo Repo, number int, in ReviewInput) error
	OpenMergeHold(repo Repo, number int) (string, error)
	SetMergeHold(repo Repo, number int, in MergeHoldUpdate) error
	PostComment(repo Repo, number int, body string) (*CommentRef, error)
	PostCommentTyped(repo Repo, number int, kind Target, body string) (*CommentRef, error)
	EditComment(repo Repo, id, body string) error
	FileIssue(repo Repo, in IssueInput) (*IssueRef, error)
	CloseIssueTyped(repo Repo, number int, kind Target, reason string) error
	ReopenIssue(repo Repo, number int) error
	ApplyLabels(repo Repo, number int, change LabelChange) (*LabelOutcome, error)
	WriteFile(repo Repo, in WriteFileInput) (*WriteFileResult, error)
	DeleteRef(repo Repo, ref string) error
	RunWorkflow(repo Repo, in RunWorkflowInput) (RunRef, error)
	ApproveGate(repo Repo, run RunRef, in ApproveGateInput) error
	RetryRun(repo Repo, run RunRef) error
}

var _, _ Forge = (*GitHub)(nil), (*GitLab)(nil)
