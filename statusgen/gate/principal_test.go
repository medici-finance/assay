package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// An app's run needs a person of the roster behind it. The runs from before the records never named
// one everywhere, and keep their standing.
func TestAnAppRunsForSomebody(t *testing.T) {
	for name, c := range map[string]struct {
		by   fact.Actor
		old  bool
		code string
	}{
		"for a person":          {by: fact.Actor{For: "ada"}},
		"by the person's login": {by: fact.Actor{For: "ADA"}},
		"for nobody":            {code: "no-principal"},
		"for a stranger":        {by: fact.Actor{For: "eve"}, code: "principal-unlisted"},
		"for nobody, long ago":  {old: true},
		"by a person":           {by: ada},
	} {
		t.Run(name, func(t *testing.T) {
			w, b := ready()
			for i := range b.Events {
				e := &b.Events[i]
				if e.Kind != fact.KRun {
					continue
				}
				if e.By.For = c.by.For; c.by.UID != 0 {
					e.By = c.by
					w.Forge.Commits[w.Git.Records[written(e.Src)].Hash] = signedBy(c.by)
					w.Git.Records[written(e.Src)].Author = c.by
				}
				if c.old {
					e.Basis = fact.Imported
				}
			}
			w.fold()
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}
}
