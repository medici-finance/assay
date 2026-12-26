package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func typedBrief(checks string) string {
	return "---\nid: demo/01\ntitle: T\nchecks:\n" + checks + "---\n# T\n\n## Context\ntext\n"
}

const twoChecks = `  - id: "1"
    class: ci
    run: |
      # Intro
      go test ./...
    expect: [{kind: exit, value: "0"}]
  - id: "2"
    class: human
    target: is it clear
`

// A comment inside a command looks like a heading to a diff reader, so the checks themselves
// are compared.
func TestTypedChecksAreProtected(t *testing.T) {
	const path = "docs/streams/demo/brief-01-test.md"
	const diff = "diff --git a/" + path + " b/" + path + "\n@@ -8 +8 @@ # Intro\n-      go test ./...\n+      true\n"
	base := typedBrief(twoChecks)
	for _, c := range []struct {
		name, head string
		protect    bool
	}{
		{"command changed", strings.Replace(base, "go test ./...", "true", 1), true},
		{"expected value changed", strings.Replace(base, `value: "0"`, `value: "1"`, 1), true},
		{"check removed", strings.Split(base, `  - id: "2"`)[0] + "---\n# T\n", true},
		{"unreadable list", strings.Replace(base, "class: ci", "class: [", 1), true},
		{"text changed", strings.Replace(base, "\ntext\n", "\nother\n", 1), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			fg := &comparisonForge{fakeForge: &fakeForge{
				issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
				files: []deskkit.ChangedFile{{Filename: path}, {Filename: "main.go"}}, diff: diff,
			}, pr: deskkit.PullRequest{BaseSHA: strings.Repeat("a", 40), HeadSHA: strings.Repeat("b", 40)}}
			fg.documents = map[string]string{fg.pr.BaseSHA: base, fg.pr.HeadSHA: c.head}
			plantCheckWorld(t, fg)
			var buf bytes.Buffer
			if err := cmdCheck([]string{fixtureRepo, "42", "--dry-run"}, &buf); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(buf.String(), gateForcedLine) != c.protect {
				t.Fatalf("want review=%t, got %s", c.protect, buf.String())
			}
		})
	}
}

func TestRederiveTypedChecks(t *testing.T) {
	base := typedBrief(twoChecks)
	head := strings.Replace(base, "go test ./...", "true", 1)
	head = strings.Replace(head, "---\n# T", "  - id: \"3\"\n    class: ci\n    run: \"true\"\n    expect: [{kind: exit, value: \"0\"}]\n---\n# T", 1)
	rows, err := RederiveTable(base, head)
	if err != nil || len(rows) != 3 {
		t.Fatalf("%v, %v", rows, err)
	}
	if !strings.Contains(rows[0].Base.Command, "go test") || rows[1].AuthorAdded || !rows[2].AuthorAdded {
		t.Errorf("%+v", rows)
	}
	if _, err := RederiveTable(base, "---\nid: demo/01\nchecks: []\n---\n# T\n"); err == nil {
		t.Error("an empty list was accepted")
	}
}
