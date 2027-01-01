package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #6908
func TestBoardIssuePRAdmission(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "issue-loop")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{7, 8} {
		raw := fmt.Sprintf("---\nschema: placeholder-v1\nbrief: issue-loop/issue-%d\nrepo: example-org/example\nissue: %d\n---\n", n, n)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("issue-%d.md", n)), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	index := deskkit.IssuePRIndex{List: func(string) ([]deskkit.PRRef, bool, error) {
		return []deskkit.PRRef{{Number: 19, State: "MERGED", Body: "Issue: #7"}}, true, nil
	}, Lookup: func(string, string) ([]deskkit.PRRef, error) { return nil, errors.New("unavailable") }}
	report := dispatchReport{}
	for _, id := range []string{"issue-loop/issue-7", "issue-loop/issue-8", "example/10"} {
		report.Rows = append(report.Rows, dispatchRow{Repo: "example-org/example", Root: root, Brief: id})
	}
	filterIssueRows(&report, &index)
	if len(report.Rows) != 1 || report.Rows[0].Brief != "example/10" || report.HeldByIssuePR != 1 || report.IssuePRUnknown != 1 ||
		len(report.AdmissionHeld) != 2 || !strings.Contains(report.AdmissionHeld[0].Reason, "merged PR example-org/example#19") || !strings.Contains(report.AdmissionHeld[1].Reason, "unavailable") {
		t.Fatalf("%+v", report)
	}
}

type intakeForge struct {
	deskkit.Forge
	files []deskkit.ChangedFile
}

func (f intakeForge) ListChanges(deskkit.ForgeRepo, deskkit.ChangeStates) (*deskkit.ChangeList, error) {
	return &deskkit.ChangeList{Changes: []deskkit.ChangeRef{{Number: 19, State: "MERGED", Body: "Issue: #7"}}}, nil
}

func (f intakeForge) ListChangedFiles(deskkit.ForgeRepo, int) ([]deskkit.ChangedFile, error) {
	return f.files, nil
}

func (f intakeForge) GetPullRequest(deskkit.ForgeRepo, int) (*deskkit.PullRequest, error) {
	return &deskkit.PullRequest{ChangedFiles: len(f.files)}, nil
}

// The change that put an issue on the board carries its link too, and is no delivery.
func TestBoardOffersAnIssueAfterItsIntake(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "issue-loop")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "issue-7.md"), []byte("---\nschema: placeholder-v1\nbrief: issue-loop/issue-7\nrepo: example-org/example\nissue: 7\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	intake := deskkit.ChangedFile{Filename: "docs/streams/issue-loop/issue-7.md", Status: "added"}
	prev := forgeFor
	t.Cleanup(func() { forgeFor = prev })
	for rows, files := range map[int][]deskkit.ChangedFile{1: {intake}, 0: {intake, {Filename: "app.py", Status: "added"}}} {
		forgeFor = func(string) (deskkit.Forge, deskkit.ForgeRepo, error) {
			return intakeForge{files: files}, deskkit.ForgeRepo{Owner: "example-org", Name: "example"}, nil
		}
		report := dispatchReport{Rows: []dispatchRow{{Repo: "example-org/example", Root: root, Brief: "issue-loop/issue-7"}}}
		if applyDispatchIssueAdmission(&report); len(report.Rows) != rows {
			t.Errorf("with %d files: %+v", len(files), report)
		}
	}
}
