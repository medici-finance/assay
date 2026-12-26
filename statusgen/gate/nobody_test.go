package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Where no merge names the brief, reading the forge again cannot help, so the gate names the comment that does.
func TestNoMergeIsNotAnUnreadForge(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	b.Stream.Native = false
	e := w.result(b, fact.Pass, w.Git.Head)
	e.Basis = fact.Imported
	w.add(b, e, verifier)
	judge := func() Reason { return New(w.Tree).subject(b).answer(b.Checks[0])[0] }
	if why := judge(); why.Code != "no-delivery" || why.Result != fact.Unknown || !strings.Contains(why.Detail, `"approve x/1 delivered-by <its commit>"`) {
		t.Errorf("%+v", why)
	}
	for name, unread := range map[string]func(){
		"the pull requests are missing": func() { w.Forge.Missing["prs"] = "no answer" },
		"nobody asked":                  func() { w.Forge = (*tree.Forge)(nil) },
	} {
		unread()
		if why := judge(); why.Code != "forge-unread" {
			t.Errorf("%s: %+v", name, why)
		}
	}
}
