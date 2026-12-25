package tree

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
)

// Around are the checks of a brief before and after a landing.
type Around func(b *Brief, landed *Commit) (before, after []fact.Check, err error)

// ChecksAround are the checks of a brief before and after a landing, with their scripts, as history
// has them. Before is nil when the landing brought the brief.
func (t *Tree) ChecksAround(b *Brief, landed *Commit) (before, after []fact.Check, err error) {
	if t.around == nil {
		return nil, nil, errors.New("the history of the checks was not read")
	}
	return t.around(b, landed)
}

// AroundBy replaces how ChecksAround reads.
func (t *Tree) AroundBy(f Around) { t.around = f }

// besideName is a page by its directory and name, so that a stream may have been moved.
func besideName(p string) string { return path.Base(path.Dir(p)) + "/" + path.Base(p) }

func (t *Tree) checksAround(ctx context.Context) Around {
	var mu sync.Mutex
	open := sync.OnceValues(func() (*catFile, error) { return openCat(context.WithoutCancel(ctx), t.Root) })
	pages := sync.OnceValue(func() map[string][]string {
		out := map[string][]string{}
		for _, c := range t.Git.Commits {
			for _, f := range c.Files {
				if k := besideName(f); strings.HasSuffix(f, ".md") && !slices.Contains(out[k], f) {
					out[k] = append(out[k], f)
				}
			}
		}
		return out
	})
	at := func(b *Brief, commit string) ([]fact.Check, error) {
		cat, err := open()
		if err != nil {
			return nil, err
		}
		texts, err := cat.at(commit)(append([]string{b.Path}, pages()[besideName(b.Path)]...))
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(texts, func(raw []byte) bool { return raw != nil })
		if i < 0 {
			return nil, nil
		}
		f, body, err := parseFront([]byte(strings.ReplaceAll(string(texts[i]), "\r\n", "\n")))
		if err != nil {
			return nil, err
		}
		var checks []fact.Check
		if v := f.m["checks"]; v != nil {
			checks, err = fact.DecodeChecks(v)
		} else {
			checks, _, _ = legacy.Facts(legacy.Input{ID: b.ID, Path: b.Path, Meta: f.m, Body: body, Now: t.Now})
		}
		if err != nil || !runsScript(checks) {
			return checks, err
		}
		return scripted(checks, cat.at(commit))
	}
	return func(b *Brief, landed *Commit) (before, after []fact.Check, err error) {
		if len(landed.Parents) == 0 {
			return nil, nil, fmt.Errorf("the history stops at %s", landed.Hash[:min(9, len(landed.Hash))])
		}
		mu.Lock()
		defer mu.Unlock()
		before, err1 := at(b, landed.Parents[0])
		after, err2 := at(b, landed.Hash)
		return before, after, errors.Join(err1, err2)
	}
}
