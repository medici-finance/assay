package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// silent is a forge that answers nothing and reports no error.
type silent struct{ forge.Forge }

func (silent) ListIssues(forge.Repo, forge.IssueListQuery) (*forge.IssueList, error) { return nil, nil }
func (silent) ListChanges(forge.Repo, forge.ChangeStates) (*forge.ChangeList, error) { return nil, nil }
func (silent) RepoDefaultBranch(forge.Repo) (string, error)                          { return "", nil }
func (silent) IssueTrustEvents(forge.Repo, int) (*forge.TrustPayload, error)         { return nil, nil }
func (silent) PRTrustEvents(forge.Repo, int) (*forge.TrustPayload, error)            { return nil, nil }
func (silent) GetIssueTyped(forge.Repo, int, forge.Target) (*forge.Issue, error)     { return nil, nil }
func (silent) IssueStateEvents(forge.Repo, int) (*forge.IssueStateHistory, error)    { return nil, nil }
func (silent) IssueLabelHistory(forge.Repo, int) (*forge.LabelHistory, error)        { return nil, nil }
func (silent) GetPullRequest(forge.Repo, int) (*forge.PullRequest, error)            { return nil, nil }
func (silent) ListChangeCommits(forge.Repo, int) (*forge.ChangeCommits, error)       { return nil, nil }

func TestNoAnswerIsNotAnEmptyOne(t *testing.T) {
	repo, all := forge.RepoOf("o/r"), "all"
	o := &options{state: &all}
	for name, want := range map[string]string{
		"issue-list":     "the forge returned no issue list for o/r",
		"changes":        "the forge returned no change list for o/r",
		"default-branch": "the forge reported no default branch for o/r",
		"trust":          "the forge returned no trust payload for o/r#5",
		"change-trust":   "the forge returned no trust payload for o/r#5",
		"issue":          "the forge returned no issue for o/r#5",
		"issue-states":   "the forge returned no state history for o/r#5",
		"label-events":   "the forge returned no label history for o/r#5",
		"change":         "the forge returned no change for o/r#5",
		"change-commits": "the forge returned no commit list for o/r#5",
		"change-files":   "the forge returned no change for o/r#5",
	} {
		var err error
		if k := kinds[name]; k.repo != nil {
			err = k.repo(silent{}, repo, o, &repoResult{Repo: "o/r"})
		} else {
			err = k.item(silent{}, repo, o, &itemResult{target: target{"o/r", 5}})
		}
		if kit.ExitCodeOf(err) != kit.ExitUnverifiable || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v; want could-not-check, %q", name, err, want)
		}
	}
}

func TestUnknownKindIsRefused(t *testing.T) {
	if err := reads("nonsense", false); !kit.IsRefused(err) || !strings.Contains(err.Error(), "unknown per-repo kind nonsense") {
		t.Errorf("per repo: %v", err)
	}
	if err := reads("issues", true); !kit.IsRefused(err) || !strings.Contains(err.Error(), "unknown per-item kind issues") {
		t.Errorf("per item: %v", err)
	}
}
