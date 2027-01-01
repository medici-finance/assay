package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
)

// TestCheckReadsBriefsOnGitLab runs the check over GitLab's own reads. It needs the text of the
// diff as soon as a change touches a brief, and once called every such merge request unreadable.
func TestCheckReadsBriefsOnGitLab(t *testing.T) {
	const brief = "docs/streams/polls/brief-01-store.md"
	table := strings.Replace(verifyTableEditDiff[strings.Index(verifyTableEditDiff, "@@"):], "@@ -40,7 +40,7 @@", "@@ -40,3 +40,3 @@", 1) // the lines it has
	planned := []gitlabtest.File{
		{Old: brief, New: brief, Diff: "@@ -0,0 +1,3 @@\n+# Store\n+\n+## Verify\n", Added: true},
		{Old: "docs/streams/polls/records/.gitkeep", New: "docs/streams/polls/records/.gitkeep", Added: true},
	}
	code := gitlabtest.File{Old: "store.go", New: "store.go", Diff: "@@ -1 +1 @@\n-a\n+b\n"}
	for name, c := range map[string]struct {
		files []gitlabtest.File
		want  string
	}{
		"a new brief alone":             {planned[:1], "state=checked-clean"},
		"a new brief and an empty file": {planned, "state=checked-failed"},
		"checks changed with code":      {[]gitlabtest.File{{Old: brief, New: brief, Diff: table}, code}, "state=checked-failed"},
		"checks changed alone":          {[]gitlabtest.File{{Old: brief, New: brief, Diff: table}}, "state=checked-clean"},
	} {
		t.Run(name, func(t *testing.T) {
			gl := gitlabtest.New(t, fixtureRepo)
			gl.Tokens["stub"], gl.Users = 5, []gitlabtest.User{{ID: 5, Username: "worker"}}
			gl.Changes[2] = &gitlabtest.Change{
				Issue: gitlabtest.Issue{IID: 2, Author: 5, State: "opened"}, Source: "topic", Target: "main",
				SHA: strings.Repeat("a", 40), Base: strings.Repeat("b", 40), Files: c.files,
			}
			plantCheckWorld(t, &deskkit.GitLabForge{Token: "stub", BaseURL: gl.URL})
			var out bytes.Buffer
			err := cmdCheck([]string{fixtureRepo, "2", "--kind", "mr", "--dry-run"}, &out)
			if err != nil || !strings.Contains(out.String(), c.want) {
				t.Fatalf("want %s, got %v\n%s\nunanswered: %v", c.want, err, out.String(), gl.Unknown)
			}
		})
	}
}
