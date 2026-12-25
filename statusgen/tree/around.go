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
	"github.com/medici-finance/assay/statusgen/needs"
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

// PageAt is the path that the page of a brief had at a commit, empty when it had none.
func (t *Tree) PageAt(b *Brief, c *Commit) (string, error) {
	if t.pageAt == nil {
		return "", errors.New("the history of the pages was not read")
	}
	return t.pageAt(b, c.Hash)
}

// AroundBy replaces how ChecksAround reads.
func (t *Tree) AroundBy(f Around) { t.around = f }

// besideName is a page by its directory and name, so that a stream may have been moved.
func besideName(p string) string { return path.Base(path.Dir(p)) + "/" + path.Base(p) }

// numbered is the stream and the number that a page has by its path, whatever title its name carries.
func numbered(p string) string {
	num, ok := fileNum(path.Base(p))
	if !ok {
		return ""
	}
	return path.Base(strings.TrimSuffix(path.Dir(p), "/done")) + "/" + strings.TrimLeft(num, "0")
}

// pageNames are the paths at which the page of a brief may have been: the same number in the same stream,
// among the active streams or where it is now.
func (t *Tree) pageNames() func(*Brief) []string {
	read := sync.OnceValue(func() map[string][]string {
		out := map[string][]string{}
		for _, c := range t.Git.Commits {
			for _, f := range c.Files {
				if k := numbered(f); k != "" && !slices.Contains(out[k], f) {
					out[k] = append(out[k], f)
				}
			}
		}
		return out
	})
	return func(b *Brief) []string {
		out := []string{b.Path}
		for _, f := range read()[numbered(b.Path)] {
			root := path.Dir(path.Dir(strings.Replace(f, "/done/", "/", 1)))
			if f != b.Path && (root == streamsDir || strings.HasPrefix(b.Path, root+"/")) {
				out = append(out, f)
			}
		}
		return out
	}
}

// ownPage reads the one of these texts that was the page of the brief. A note that shares the name is
// none, as on the board of that day. Where two are left, or one with another id, the page is not found.
func ownPage(b *Brief, texts [][]byte) (own *front, body string, n int, err error) {
	for i, raw := range texts {
		if raw == nil {
			continue
		}
		f, text, err := parseFront([]byte(strings.ReplaceAll(string(raw), "\r\n", "\n")))
		if err == errNoFront || err == nil && !strings.HasPrefix(f.str("schema"), "brief-v") {
			continue
		}
		if id := f.str("id"); err != nil || own != nil || id != "" && b.UUID != "" && id != b.UUID {
			return nil, "", 0, err
		}
		own, body, n = &f, text, i
	}
	return own, body, n, nil
}

func (t *Tree) checksAround(ctx context.Context) Around {
	t.names = t.pageNames()
	var mu sync.Mutex
	open := sync.OnceValues(func() (*catFile, error) { return openCat(context.WithoutCancel(ctx), t.Root) })
	page := func(b *Brief, commit string) (cat *catFile, f *front, body, name string, err error) {
		if cat, err = open(); err != nil {
			return
		}
		names := t.names(b)
		texts, err := cat.at(commit)(names)
		if err != nil {
			return
		}
		f, body, n, err := ownPage(b, texts)
		if f != nil {
			name = names[n]
		}
		return cat, f, body, name, err
	}
	t.pageAt = func(b *Brief, commit string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		_, _, _, name, err := page(b, commit)
		return name, err
	}
	at := func(b *Brief, commit string) ([]fact.Check, error) {
		cat, f, body, _, err := page(b, commit)
		if f == nil {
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

// CheckEditors are the commits after a landing that made the checks of a brief what they are at the
// newest one: in each landing that changed them, those that touched its page or a script. It fails when
// some difference is in none of them.
func (t *Tree) CheckEditors(b *Brief, first *Commit) (out []*Commit, last string, err error) {
	g, page := t.Landed(), []string{b.Path}
	if g == nil {
		return nil, "", errors.New("the history was not read")
	}
	if t.names != nil {
		page = t.names(b)
	}
	touched := map[*Commit][]*Commit{}
	for _, c := range g.Commits {
		in := g.Landing[c]
		if in == nil {
			in = c
		}
		if slices.ContainsFunc(c.Files, func(f string) bool { return slices.Contains(page, f) || needs.RunsScript(f) }) {
			touched[in] = append(touched[in], c)
		}
	}
	then := ""
	for _, in := range g.Chain() {
		if in != first && touched[in] == nil {
			continue
		}
		before, after, err := t.ChecksAround(b, in)
		if err != nil {
			return nil, "", err
		}
		if len(after) == 0 || len(before) == 0 && in != first {
			return nil, "", errors.New("the page of the brief was not found there, so who changed it before is not known")
		}
		was, is := fact.ChecksDigest(before), fact.ChecksDigest(after)
		if last == "" {
			last = is
		} else if is != then {
			return nil, "", errors.New("the checks changed in a commit that does not name their page")
		}
		if in == first {
			return out, last, nil
		}
		if then = was; was == is {
			continue
		}
		out = append(out, touched[in]...)
		if len(in.Parents) > 1 && !slices.Contains(out, in) { // whoever merges can write something of their own
			theirs, _, err := t.ChecksAround(b, &Commit{Hash: in.Hash, Parents: in.Parents[1:]})
			if err != nil {
				return nil, "", err
			}
			if fact.ChecksDigest(theirs) != is {
				out = append(out, in)
			}
		}
	}
	return nil, "", errors.New("the landing is not in the history that was read")
}
