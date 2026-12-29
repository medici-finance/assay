package deskkit

import (
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The forge of the release train has more operations than Forge, so nothing but the train gets it.
func TestReleaseTrainForgeConfined(t *testing.T) {
	const only = "cmd/desktrain/main.go"
	found := map[string]bool{}
	err := filepath.WalkDir(deskTreeRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if rel, _ := filepath.Rel(deskTreeRoot, p); strings.Contains(string(raw), "deskkit.ReleaseTrainForge") {
			found[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err != nil || !found[only] {
		t.Fatalf("the scan saw %v (%v), not even %s", found, err, only)
	}
	delete(found, only)
	if len(found) > 0 {
		t.Errorf("%v make the release train's forge; use ResolveForge", found)
	}
}

func TestReleaseTrainForgeChecksItsWrites(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	defer SetCITokenAPIBaseForTest(srv.URL)()
	for _, token := range []string{"", "ghp_x", "gho_x"} {
		if _, err := ReleaseTrainForge(token); !IsRefused(err) {
			t.Errorf("token %q: %v", token, err)
		}
	}
	f, err := ReleaseTrainForge("ghs_x")
	if err != nil {
		t.Fatal(err)
	}
	if !IsOutboundChecked(f.Forge) {
		t.Error("its writes go out unchecked")
	}
	repo := ForgeRepo{Owner: "o", Name: "r"}
	secret := "token ghp_" + strings.Repeat("a1B2", 9)
	if err := f.SetIssueBody(repo, 1, secret); !IsRefused(err) || calls != 0 {
		t.Errorf("a credential in an issue: %v after %d calls", err, calls)
	}
	if err := f.SetIssueBody(repo, 1, "All is well."); err != nil || calls != 1 {
		t.Errorf("a clean text: %v after %d calls", err, calls)
	}
}

// The runs of a workflow file that a pull request, a branch or a fork brings are not the train's, and
// many of them don't hide its own.
func TestWorkflowRunsAreOfThisRepository(t *testing.T) {
	one := func(id int, event, branch, repo string) string {
		return fmt.Sprintf(`{"id": %d, "status": "completed", "created_at": "2026-01-0%dT00:00:00Z", "event": %q, "head_branch": %q, "head_repository": {"full_name": %q}}`, id, id, event, branch, repo)
	}
	answers := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("branch") {
			t.Errorf("asked for one branch: %s", r.URL)
		}
		all, asked := answers[q.Get("event")]
		if !asked {
			t.Errorf("asked for %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"workflow_runs": [` + all + `]}`))
	}))
	defer srv.Close()
	defer SetCITokenAPIBaseForTest(srv.URL)()
	f, err := ReleaseTrainForge("ghs_x")
	if err != nil {
		t.Fatal(err)
	}
	good := map[string]string{"schedule": one(1, "schedule", "main", "o/r"), "push": one(2, "push", "v1.0.0", "o/r"),
		"workflow_dispatch": one(3, "workflow_dispatch", "main", "O/r") + "," + one(4, "workflow_dispatch", "side", "o/r")}
	maps.Copy(answers, good)
	runs, err := f.WorkflowRuns(ForgeRepo{Owner: "o", Name: "r"}, "release.yml")
	got := ""
	for _, r := range runs {
		got += fmt.Sprintf("%s %t ", r.ID, r.Main)
	}
	if err != nil || got != "4 false 3 true 2 false 1 true " {
		t.Errorf("%s, %v", got, err)
	}
	for _, bad := range []string{one(1, "", "main", "o/r"), one(1, "push", "v1.0.0", ""), one(1, "push", "v1.0.0", "o/renamed"), one(1, "pull_request", "main", "o/r")} {
		maps.Copy(answers, good)
		answers["push"] = bad
		if runs, err := f.WorkflowRuns(ForgeRepo{Owner: "o", Name: "r"}, "release.yml"); err == nil {
			t.Errorf("%s was taken: %v", bad, runs)
		}
	}
}

// What the train writes in public has to pass the check on an unconfigured host, as its job is.
func TestReleaseTrainTextPassesTheCheck(t *testing.T) {
	raw, err := os.ReadFile("../../../../.assay-repin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw[strings.Index(string(raw), "\npull:"):])
	hash := strings.Repeat("9f8e7d6c", 8)
	text = strings.NewReplacer("{old}", "v1.0.1", "{new}", "v1.0.2", "{sums_sha256}", hash, "{commit}", hash[:40], "{run}", "https://github.com/medici-finance/assay/actions/runs/1").Replace(text)
	if left := regexp.MustCompile(`\{\w[^}]*\}`).FindString(text); left != "" {
		t.Fatalf("%s is not filled in", left)
	}
	if err := OutboundCheck(OutboundWrite{Role: trainRole, Repo: DefaultReleaseHome, Kind: OutboundKindChange, Fields: []OutboundField{{"body", text}}}); err != nil {
		t.Error(err)
	}
}
