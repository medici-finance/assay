package worker

import (
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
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
