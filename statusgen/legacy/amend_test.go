package legacy

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestAmendments(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	link := " approval=https://github.com/acme/app/issues/7#issuecomment-"
	body := "## Evidence\n\nAcceptance-Changes: 8=Command,9=Expect\nVerification-Table: delivery=" + b + "\nAcceptance-Transition: amendment=" + a + link + "1\n\n" +
		"Acceptance-Changes: 8=Command,9=Expect\nAcceptance-Transition: amendment=" + a + link + "1\n\n" +
		"Acceptance-Transition: link=2 amendment=" + b + link + "2\n\n" +
		"```\nAcceptance-Transition: amendment=" + b + link + "3\n```\n\nAcceptance-Transition: amendment=short" + link + "4\n"
	_, events, prob := Facts(Input{ID: "x/1", Body: body})
	var got []string
	for _, e := range events {
		if err := e.Validate(); err != nil {
			t.Error(err)
		}
		switch e.Kind {
		case fact.KCheckChange:
			got = append(got, e.Commit[:1]+" "+e.Change.Check+" "+e.Change.Why)
		case fact.KApproval:
			got = append(got, e.Commit[:1]+" "+string(rune('0'+e.Approval.Comment)))
		}
	}
	if want := []string{"a 8 Command", "a 9 Expect", "a 1", "b  ", "b 2"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if len(prob) != 1 || !strings.HasPrefix(prob[0], "amendment-unreadable") {
		t.Errorf("problems %q", prob)
	}
}
