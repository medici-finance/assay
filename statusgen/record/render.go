package record

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
)

// owned are the pages rendered from the whole tree.
var owned = []string{"STATUS.md", "docs/streams/INTAKE.md", "docs/streams/FINDINGS.md"}

// Pages writes the rendered pages, by path. An empty text means there is nothing to render, and
// leaves the file alone. It returns the files that changed.
func (w *Writer) Pages(pages map[string]string) ([]File, error) {
	if !w.Main {
		return nil, ErrBranch
	}
	r, err := w.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	var files []File
	for _, p := range slices.Sorted(maps.Keys(pages)) {
		if !slices.Contains(owned, p) {
			return nil, fmt.Errorf("%s is not a rendered page", p)
		}
		was, err := r.ReadFile(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if pages[p] != "" && string(was) != pages[p] {
			files = append(files, File{Path: p, Text: pages[p], kind: view})
		}
	}
	return files, w.write(files)
}

// Readmes writes the generated regions of every active stream README: the brief table, and
// each region of regions(s) by its marker name when the README has those markers. hand names
// the streams whose table is still kept by hand. A README that cannot be rendered does not
// stop the others.
func (w *Writer) Readmes(regions func(s *tree.Stream) map[string]string) (files []File, hand []string, err error) {
	r, err := w.open()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = r.Close() }()
	var bad []error
	for _, s := range w.Tree.Streams {
		if !s.Native && s.Board != "generated" {
			hand = append(hand, s.Name)
		}
		p := path.Join(s.Path, "README.md")
		raw, err := r.ReadFile(p)
		if err != nil {
			bad = append(bad, err)
			continue
		}
		f := File{Path: p, was: string(raw), Text: string(raw), kind: edited}
		switch {
		case s.Native:
			f.Text, _, err = Readme(f.was, s)
		case s.Board == "generated":
			f.Text, err = keepCells(f.was, s)
		}
		if err == nil && regions != nil {
			f.Text, err = fill(f.Text, regions(s))
		}
		switch {
		case err != nil:
			bad = append(bad, fmt.Errorf("%s: %w", p, err))
		case f.Text == f.was:
		case s.Native && !w.Main:
			bad = append(bad, fmt.Errorf("%s: %w", p, ErrBranch))
		default:
			files = append(files, f)
		}
	}
	return files, hand, errors.Join(append(bad, w.write(files))...)
}

func fill(raw string, regions map[string]string) (string, error) {
	for _, name := range slices.Sorted(maps.Keys(regions)) {
		begin, end := marks(name)
		if !strings.Contains(raw, begin) && !strings.Contains(raw, end) {
			continue
		}
		from, to, ok := between(raw, name)
		if ok = ok && strings.Count(raw, begin) == 1 && strings.Count(raw, end) == 1; ok {
			f, t, on := between(raw, "briefs")
			ok = !on || to < f || from > t
		}
		if !ok {
			return "", fmt.Errorf("the %s region needs one %s and then one %s, outside the brief table", name, begin, end)
		}
		raw = raw[:from] + "\n" + regions[name] + "\n" + raw[to:]
	}
	return raw, nil
}

// OnMain reports whether this checkout is the main branch: it is checked out, or a CI job
// runs for it on a detached head. env is the caller's environment lookup.
func OnMain(ctx context.Context, root string, env func(string) string) bool {
	git := func(args ...string) string {
		out, err := tree.GitCmd(ctx, root, args...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	trunk := cmp.Or(env("CI_DEFAULT_BRANCH"), strings.TrimPrefix(git("symbolic-ref", "--short", "refs/remotes/origin/HEAD"), "origin/"))
	is := func(b string) bool { return b != "" && (b == trunk || trunk == "" && (b == "main" || b == "master")) }
	if b := git("symbolic-ref", "--short", "HEAD"); b != "" {
		return is(b)
	}
	switch {
	case env("GITHUB_REF") != "":
		b, ok := strings.CutPrefix(env("GITHUB_REF"), "refs/heads/")
		return ok && is(b)
	case env("CI_COMMIT_BRANCH") != "":
		return is(env("CI_COMMIT_BRANCH"))
	}
	return false
}
