package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// One change or issue whose blessing cannot be read (#80), next to a trusted one (#81) and an
// unblessed one whose blessing reads fine (#82).
const (
	trustUnreadPRs = `[
{"number":80,"title":"blessing unreadable","isDraft":true,"author":{"login":"external-user"},"headRefOid":"abc80","mergeStateStatus":"CLEAN","statusCheckRollup":[]},
{"number":81,"title":"trusted","isDraft":true,"author":{"login":"ada"},"headRefOid":"abc81","mergeStateStatus":"CLEAN","statusCheckRollup":[]},
{"number":82,"title":"plain outsider","isDraft":true,"author":{"login":"external-user"},"headRefOid":"abc82","mergeStateStatus":"CLEAN","statusCheckRollup":[]}]`
	trustUnreadIssues = `[
{"number":80,"title":"blessing unreadable","user":{"login":"external-user","id":9},"labels":[{"name":"verify-gate"}]},
{"number":81,"title":"trusted","user":{"login":"ada","id":2001},"labels":[{"name":"verify-gate"}]},
{"number":82,"title":"plain outsider","user":{"login":"external-user","id":9},"labels":[{"name":"verify-gate"}]}]`
)

// The three verbs that read a blessing per change or issue keep the rest of the board when that
// read fails for one. The one is listed as could-not-check with the reason, and is never admitted.
//
// regression: #10207
func TestTrustReadFailKeepsBoard(t *testing.T) {
	for _, verb := range []string{"actions", "prs", "queue"} {
		t.Run(verb, func(t *testing.T) {
			installFakeGH(t)
			t.Setenv("DESKBOARD_GH_PR_REPO", "example-org/tracker")
			if verb == "queue" {
				t.Setenv("DESKBOARD_GH_ISSUES_JSON", trustUnreadIssues)
			} else {
				t.Setenv("DESKBOARD_GH_PRLIST_JSON", trustUnreadPRs)
			}
			forgeHooks.trustErrs = map[int]error{80: errors.New("simulated \x1b[31mtimeout")}

			var out, errb bytes.Buffer
			if code := run([]string{verb}, &out, &errb); code != deskkit.ExitOK {
				t.Fatalf("exit %d: one unreadable blessing ended the board for every other row: %s", code, errb.String())
			}
			type numbered struct {
				Repo   string
				Number int
			}
			var rep struct {
				Rows, PRs, Issues []numbered
				External          []struct {
					numbered
					Unread string
				}
			}
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatal(err)
			}
			var admitted []int
			for _, r := range append(append(rep.Rows, rep.PRs...), rep.Issues...) {
				if r.Repo == "example-org/tracker" {
					admitted = append(admitted, r.Number)
				}
			}
			if len(admitted) != 1 || admitted[0] != 81 {
				t.Errorf("admitted = %v, want only the trusted #81", admitted)
			}
			unread := map[int]string{}
			for _, e := range rep.External {
				if e.Repo == "example-org/tracker" {
					unread[e.Number] = e.Unread
				}
			}
			if len(unread) != 2 || !strings.Contains(unread[80], "timeout") || unread[82] != "" {
				t.Errorf("external = %v, want #80 with its reason and #82 without one", unread)
			}

			out.Reset()
			if code := run([]string{verb, "--table"}, &out, &errb); code != deskkit.ExitOK {
				t.Fatalf("--table exit %d", code)
			}
			table := out.String()
			if !strings.Contains(table, "COULD-NOT-CHECK") || !strings.Contains(table, "timeout") {
				t.Errorf("the table does not say that #80 could not be checked, or why:\n%s", table)
			}
			if strings.Contains(table, "\x1b") {
				t.Error("the forge's error text reached the terminal unescaped")
			}
		})
	}
}
