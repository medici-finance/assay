package forge

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// The lists whose labels say what is work, and what waits for a person, are never asked of what
// deskread keeps. A deskread that does not know the word is asked without it.
func TestTheLabelsThatDecideAreReadLive(t *testing.T) {
	const list = `{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"issues":[]}]}`
	refused := exec.Command("sh", "-c", "exit 5").Run()
	broken := exec.Command("sh", "-c", "exit 6").Run()
	lists := []string{"issues --repo acme/app", "issue-list --repo acme/app --state all --label needs-decision", "issue-list --repo acme/app --state all --label verify-gate"}
	for name, c := range map[string]struct {
		workflow bool
		live     error // what a read with the word ends with
		again    bool  // it is asked without the word
	}{
		"it knows the word":    {},
		"it is older":          {live: refused, again: true},
		"the forge is down":    {live: broken},
		"a job, that has none": {workflow: true, again: true},
	} {
		var asked []string
		f := Load(context.Background(), Need{Repo: "acme/app", OpenAll: true, Labelled: true, Cards: []string{"x/1"}, Workflow: c.workflow,
			Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
				asked = append(asked, strings.TrimSuffix(strings.Join(args, " "), " --ci-workflow-token"))
				if args[len(args)-1] == "--live" && c.live != nil {
					return nil, c.live
				}
				return []byte(list), nil
			}})
		for _, l := range lists {
			if live, plain := slices.Contains(asked, l+" --live"), slices.Contains(asked, l); live == c.workflow || plain != c.again {
				t.Errorf("%s: asked %q", name, asked)
			}
		}
		if _, missing := f.Missing[tree.DecisionIssues]; missing != (c.live != nil && !c.again) {
			t.Errorf("%s: missing %v", name, f.Missing)
		}
	}
}
