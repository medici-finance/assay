package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

func TestMain(m *testing.M) { os.Exit(gitquiet.Run(m)) }

// The command as a workflow calls it: only the job's own variables and a checkout.
func TestCheck(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.org"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	order := filepath.Join(root, "docs", "orders", "wait.yaml")
	if err := os.MkdirAll(filepath.Dir(order), 0o755); err != nil {
		t.Fatal(err)
	}
	text := "kind: hold\nitems: [\"example-org/app:release\", \"example-org/app#5\", \"example-org/app:alpha/04\"]\nuntil: {merged: \"example-org/app#7\"}\nwhy: The repair comes first.\n"
	if err := os.WriteFile(order, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "order")
	sha := git("rev-parse", "HEAD")
	git("remote", "add", "origin", "https://github.com/example-org/app.git")
	git("update-ref", "refs/remotes/origin/main", sha)

	merged, base, sent := false, "scratch", 0
	six := map[string]any{"number": 6, "title": "Mend it", "body": "It names nothing.", "head": map[string]any{"ref": "work"}}
	linked := `{"totalCount": 0, "nodes": []}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent++
		switch p := r.URL.Path; {
		case p == "/graphql" && r.Method == http.MethodPost:
			_, _ = fmt.Fprintf(w, `{"data": {"repository": {"pullRequest": {"number": 6, "closingIssuesReferences": %s}}}}`, linked)
		case r.Method != http.MethodGet:
			t.Errorf("%s %s", r.Method, p)
		case strings.HasSuffix(p, "/commits"), strings.HasSuffix(p, sha+"/pulls"):
			_, _ = fmt.Fprintf(w, `[{"sha": %q, "number": 3}]`, sha)
		case strings.HasSuffix(p, "/pulls/3"):
			_, _ = fmt.Fprintf(w, `{"number": 3, "base": {"ref": "main"}, "merged": true, "merge_commit_sha": %q, "merged_by": {"login": "driver", "id": 1}}`, sha)
		case strings.HasSuffix(p, "/pulls/6") && six != nil:
			_ = json.NewEncoder(w).Encode(six)
		case strings.HasSuffix(p, "/pulls/7"):
			_, _ = fmt.Fprintf(w, `{"number": 7, "base": {"ref": %q}, "merged": %v}`, base, merged)
		case p == "/repos/example-org/app":
			_, _ = fmt.Fprint(w, `{"default_branch": "main"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(deskkit.SetCITokenAPIBaseForTest(srv.URL))
	for k, v := range map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_RUN_ID": "12", "GITHUB_EVENT_NAME": "schedule",
		"GITHUB_REPOSITORY": "example-org/app", "ORDERS_TOKEN": "ghs_test0000",
		deskkit.EnvBlessLogin: "driver:1", deskkit.EnvRepoForges: ""} {
		t.Setenv(k, v)
	}
	elsewhere := t.TempDir()
	check := func(code int, says string, args ...string) {
		t.Helper()
		t.Chdir(elsewhere) // a workflow starts it from anywhere
		var out, errs bytes.Buffer
		if got := run(append([]string{"--root", root}, args...), &out, &errs); got != code || !strings.Contains(out.String()+errs.String(), says) {
			t.Errorf("%v: exit %d, want %d and %q\n%s%s", args, got, code, says, &out, &errs)
		}
		if want := "free: " + strings.Join(args, "\nfree: ") + "\n"; (out.String() == want) != (code == deskkit.ExitOK) || code != deskkit.ExitOK && strings.Contains(out.String(), "free: ") {
			t.Errorf("%v: exit %d says %q", args, code, &out)
		}
		if strings.Contains(out.String()+errs.String(), "ghs_") {
			t.Error("the token is in the output")
		}
	}
	check(deskkit.ExitOK, "", "example-org/app#6", "example-org/app#6") // a line for each
	check(deskkit.ExitRefused, "The repair comes first", "example-org/app:release")
	check(deskkit.ExitRefused, "The repair comes first", "example-org/app#6", "example-org/app#5")
	check(deskkit.ExitOK, "", "example-org/app#6")
	// what the pull request says it is about, as for `deskinbox merge`
	const none = `{"totalCount": 0, "nodes": []}`
	for _, c := range []struct {
		title, body, branch, linked string
		code                        int
		says                        string
	}{
		{"Mend it", "Brief: alpha/04", "work", none, deskkit.ExitRefused, "The repair comes first"},
		{"Mend it", "Issue: #5", "work", none, deskkit.ExitRefused, "The repair comes first"},
		{"Mend it", "", "work", `{"totalCount": 1, "nodes": [{"number": 5, "repository": {"nameWithOwner": "example-org/app"}}]}`, deskkit.ExitRefused, "The repair comes first"},
		{"Evidence: docs/streams/alpha/records/04/x.json", "", "work", none, deskkit.ExitRefused, "#6 is left to a person: may be about example-org/app:alpha/04"},
		{"Mend it", "", "mend-5", none, deskkit.ExitRefused, "#6 is left to a person: may be about example-org/app#5"},
		{"Mend it", "Brief: the first", "work", none, deskkit.ExitRefused, "left to a person: naming a brief in a way that can't be read"},
		{"Mend it", "", "work", `{"totalCount": 2, "nodes": []}`, deskkit.ExitRefused, "left to a person: with linked issues that could not be read"},
		{"Mend it", "Brief: beta/01", "work", none, deskkit.ExitOK, ""},
	} {
		six["title"], six["body"], six["head"], linked = c.title, c.body, map[string]any{"ref": c.branch}, c.linked
		check(c.code, c.says, "example-org/app#6")
	}
	six, linked = nil, none
	check(deskkit.ExitUnverifiable, "is about could not be read", "example-org/app#6")
	check(deskkit.ExitUnverifiable, "no item", "release")
	check(deskkit.ExitUnverifiable, "no item", "example-org/other#5")
	check(deskkit.ExitUnverifiable, "no item", "example-org/app#6", "example-org/other#6")
	check(deskkit.ExitUnverifiable, "usage")
	merged = true
	check(deskkit.ExitRefused, "The repair comes first", "example-org/app:release")
	base = "main"
	check(deskkit.ExitOK, "", "example-org/app:release")
	check(deskkit.ExitOK, "", "example-org/app#6") // no order is in force, so nothing about it is read

	for _, bad := range [][2]string{
		{"GITHUB_ACTIONS", ""}, {"GITHUB_REPOSITORY", ""}, {"GITHUB_REPOSITORY", "example-org/other"}, {"ORDERS_TOKEN", ""},
		{"ORDERS_TOKEN", "ghp_test0000"}, {"GITHUB_RUN_ID", ""}, {"GITHUB_RUN_ID", "x"}, {"GITHUB_EVENT_NAME", "pull_request_target"},
		{deskkit.EnvBlessLogin, ""},
	} {
		t.Run(strings.Join(bad[:], "="), func(t *testing.T) {
			t.Setenv(bad[0], bad[1])
			sent = 0
			var out bytes.Buffer
			if got := run([]string{"--root", root, "example-org/app#6"}, &out, &out); got != deskkit.ExitUnverifiable || sent != 0 {
				t.Errorf("exit %d, %d requests\n%s", got, sent, &out)
			}
		})
	}
	check(deskkit.ExitUnverifiable, "could not check", "--root", filepath.Join(root, "none"), "example-org/app#6")
	// a checkout that never had the folder, behind what the forge knows
	behind := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "x"},
		{"remote", "add", "origin", "https://github.com/example-org/app.git"}, {"update-ref", "refs/remotes/origin/main", "HEAD"}} {
		git(append([]string{"-C", behind}, args...)...)
	}
	check(deskkit.ExitUnverifiable, "fetch it", "--root", behind, "example-org/app#6")
	srv.Close()
	check(deskkit.ExitUnverifiable, "could not be read", "example-org/app#6")
}
