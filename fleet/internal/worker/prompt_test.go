package worker

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
)

// The whole first message, so that nothing the model needs can go missing unseen.
func TestFirstMessage(t *testing.T) {
	s := api.Spec{Kind: "review", Key: "s/01", Try: 2, Title: "A title", Base: "aaa", Subject: "bbb", Brief: "Do it.", Idle: "c1 passed without the change.",
		Checks: []api.Check{ck("c1", "go test ./a")}}
	const top, rest = "Job: s/01\nTry: 2\nTitle: A title\n", "\n<brief>\nDo it.\n</brief>\n\n<checks>\nc1: go test ./a\n   expected: exit 0\n</checks>\n"
	want := top + "\nThe change is aaa..bbb (`git diff aaa bbb`).\n" + rest + "\nAbout an earlier commit of this job: c1 passed without the change. Look all the closer at what they were meant to show.\n"
	if got := jobPrompt(s); got != want {
		t.Errorf("review:\n%s\nwant:\n%s", got, want)
	}
	if s.Kind = "build"; jobPrompt(s) != top+rest {
		t.Errorf("build:\n%s", jobPrompt(s))
	}
}

// The builder is told what the controller holds back (brief.Undeclared), and no more: a brief's list of files often leaves out where the new
// code has to be called.
func TestTheBuilderMayChangeWhatTheWorkNeeds(t *testing.T) {
	p := systemPrompt("build")
	for _, want := range []string{"it is often not complete", "Also change the program source that the work needs", "such as a new file under changelog/", "makes the work wait for a person", "go through the tasks of the brief one by one"} {
		if !strings.Contains(p, want) {
			t.Errorf("the builder is not told %q", want)
		}
	}
	const text = "---\nfiles:\n  - cmd/a/new.go\n---\n"
	if why := brief.Undeclared(text, []string{"cmd/a/new.go", "cmd/a/main.go", "docs/a.md", "cmd/a/new_test.go", "changelog/a.md"}, []string{"cmd/a/main.go", "docs/a.md"}); why != "" {
		t.Errorf("the controller holds what the builder may do: %s", why)
	}
	for _, p := range []string{"cmd/a/main_test.go", "run.sh", "a.json", "Makefile"} {
		if brief.Undeclared(text, []string{p}, []string{p}) == "" {
			t.Errorf("%s does not wait for a person, though the builder is told so", p)
		}
	}
}
