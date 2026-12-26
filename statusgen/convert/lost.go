package convert

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

var briefFile = regexp.MustCompile(`^brief-([0-9]+[a-z]?)\b`)

// replaced names deleted brief files that may have ended in a fail and whose number lives on under a name
// that git does not connect with them.
func replaced(t *tree.Tree, blobs *blobs, gone map[string]step) (out []string, err error) {
	for p, s := range gone {
		m := briefFile.FindStringSubmatch(path.Base(p))
		if m == nil {
			continue
		}
		b := t.ByID[fact.ID(path.Base(path.Dir(p))+"/"+m[1])]
		if b == nil || b.Path == "" || b.Path == p {
			continue
		}
		pages, err := blobs.read(b, []step{s})
		if err != nil {
			return nil, err
		}
		was, now := pages[s.was], newPage(b.Events)
		var bad []string
		for _, e := range was.events {
			if e.Kind != fact.KRun {
				continue
			}
			for _, r := range e.Run.Checks {
				last, read := was.last[r.ID]
				if (!read || refused(last.Result) && !now.says(r.ID, last.run, fact.Fail, fact.Held)) && !slices.Contains(bad, r.ID) {
					bad = append(bad, r.ID)
				}
			}
		}
		if len(bad) > 0 {
			out = append(out, fmt.Sprintf("%s: commit %.9s deleted %s, where the last answer to check %s was fail or held or cannot be read; the brief is %s today", b.ID, s.commit.Hash, p, strings.Join(bad, ", "), b.Path))
		}
	}
	return out, nil
}

// unlogged names results that the old outcome log said fail or held of and holds no longer, where
// no later one of the brief says so too.
func unlogged(ctx context.Context, t *tree.Tree) (out []string, err error) {
	gone, err := t.Unlogged(ctx)
	for id, list := range gone {
		b := t.ByID[id]
		if b == nil {
			continue
		}
		for _, u := range list {
			_, events, _ := legacy.Facts(legacy.Input{ID: id, Outcomes: []legacy.Outcome{u.Outcome}})
			for _, e := range events {
				if e.Kind == fact.KRun && refused(e.Run.Verdict) && !slices.ContainsFunc(b.Events, func(x fact.Event) bool {
					return x.Kind == fact.KRun && refused(x.Run.Verdict) && !x.At.Before(e.At)
				}) {
					out = append(out, fmt.Sprintf("%s: commit %.9s took the %s of %s out of the outcome log", id, u.Commit, e.Run.Verdict, e.At.Format(time.DateOnly)))
				}
			}
		}
	}
	return out, err
}
