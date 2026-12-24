package forge

import "github.com/medici-finance/assay/rebuild/internal/kit"

// readOnly refuses every write by name.
type readOnly struct{ Reads }

func noWrite(method string) error {
	return kit.Refusedf("Forge.%s is refused: the CI workflow-token transport is read-only", method)
}

func (readOnly) CreateDraftChange(Repo, DraftChangeInput) (*PullRef, error) {
	return nil, noWrite("CreateDraftChange")
}
func (readOnly) EditChange(Repo, int, EditChangeInput) error   { return noWrite("EditChange") }
func (readOnly) MarkReadyForReview(string) error               { return noWrite("MarkReadyForReview") }
func (readOnly) ConvertToDraft(string) error                   { return noWrite("ConvertToDraft") }
func (readOnly) PostReview(Repo, int, ReviewInput) error       { return noWrite("PostReview") }
func (readOnly) OpenMergeHold(Repo, int) (string, error)       { return "", noWrite("OpenMergeHold") }
func (readOnly) SetMergeHold(Repo, int, MergeHoldUpdate) error { return noWrite("SetMergeHold") }
func (readOnly) PostComment(Repo, int, string) (*CommentRef, error) {
	return nil, noWrite("PostComment")
}
func (readOnly) PostCommentTyped(Repo, int, Target, string) (*CommentRef, error) {
	return nil, noWrite("PostCommentTyped")
}
func (readOnly) EditComment(Repo, string, string) error          { return noWrite("EditComment") }
func (readOnly) FileIssue(Repo, IssueInput) (*IssueRef, error)   { return nil, noWrite("FileIssue") }
func (readOnly) CloseIssueTyped(Repo, int, Target, string) error { return noWrite("CloseIssueTyped") }
func (readOnly) ReopenIssue(Repo, int) error                     { return noWrite("ReopenIssue") }
func (readOnly) ApplyLabels(Repo, int, LabelChange) (*LabelOutcome, error) {
	return nil, noWrite("ApplyLabels")
}
func (readOnly) WriteFile(Repo, WriteFileInput) (*WriteFileResult, error) {
	return nil, noWrite("WriteFile")
}
func (readOnly) DeleteRef(Repo, string) error { return noWrite("DeleteRef") }
func (readOnly) RunWorkflow(Repo, RunWorkflowInput) (RunRef, error) {
	return RunRef{}, noWrite("RunWorkflow")
}
func (readOnly) ApproveGate(Repo, RunRef, ApproveGateInput) error { return noWrite("ApproveGate") }
func (readOnly) RetryRun(Repo, RunRef) error                      { return noWrite("RetryRun") }
