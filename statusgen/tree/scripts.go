package tree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// script digests the files of verify.d that run uses. It is "" when the repository holds none.
func script(run string, read func([]string) ([][]byte, error)) (string, error) {
	files, err := needs.Scripts(run, func(ask []string) ([][]byte, error) {
		archived := make([]string, len(ask))
		for i, p := range ask {
			archived[i] = strings.Replace(p, streamsDir+"/", archiveDir+"/", 1)
		}
		got, err := read(ask)
		if err != nil {
			return nil, err
		}
		moved, err := read(archived)
		for i := range got {
			if got[i] == nil && err == nil { // a finished stream was put away, and its commands still name the old place
				got[i] = moved[i]
			}
		}
		return got, err
	})
	if err != nil || len(files) == 0 {
		return "", err
	}
	seen := map[string]string{}
	for p, b := range files {
		seen[p] = fact.Digest(strings.ReplaceAll(string(b), "\r\n", "\n"))
	}
	return fact.Digest(seen), nil
}

// scripted gives each check the scripts it runs, as read has them. checks is not changed.
func scripted(checks []fact.Check, read func([]string) ([][]byte, error)) ([]fact.Check, error) {
	out := slices.Clone(checks)
	for i := range out {
		var err error
		if out[i].Script, err = script(out[i].Run, read); err != nil {
			return checks, err
		}
	}
	return out, nil
}

func runsScript(checks []fact.Check) bool {
	return slices.ContainsFunc(checks, func(c fact.Check) bool { return needs.RunsScript(c.Run) })
}

// Scripted gives checks the scripts as this tree has them.
func (t *Tree) Scripted(checks []fact.Check) ([]fact.Check, error) {
	return scripted(checks, readEach(t.read))
}

// readEach takes a file that cannot be read for one that is not there: a word of a script that is
// also a directory, or no path at all.
func readEach(read func(string) ([]byte, error)) func([]string) ([][]byte, error) {
	return func(paths []string) ([][]byte, error) {
		out := make([][]byte, len(paths))
		for i, p := range paths {
			if b, err := read(p); err == nil {
				out[i] = append([]byte{}, b...)
			}
		}
		return out, nil
	}
}

// ScriptedAt gives checks the scripts as a commit has them.
func (t *Tree) ScriptedAt(_ context.Context, commit string, checks []fact.Check) ([]fact.Check, error) {
	if !runsScript(checks) {
		return checks, nil
	}
	cat, err := t.cat()
	if err != nil {
		return nil, err
	}
	return scripted(checks, cat.scriptsAt(commit))
}

// ScriptedIn is ScriptedAt for whoever has only the checkout at root and needs no tree of it. Of a commit
// that is not there nobody can say which scripts it has.
func ScriptedIn(ctx context.Context, root, commit string, checks []fact.Check) ([]fact.Check, error) {
	t := &Tree{Root: root}
	if runsScript(checks) {
		cat, err := t.cat()
		if err != nil {
			return nil, err
		}
		if _, err := cat.get([]string{commit + "^{tree}"}); err != nil {
			return nil, err
		}
	}
	return t.ScriptedAt(ctx, commit, checks)
}

// scriptsAt is at for scripts. It fails for a file that the commit lists and git cannot read: taken for
// one that is not there, it would leave the check without its script.
func (c *catFile) scriptsAt(commit string) func([]string) ([][]byte, error) {
	return func(paths []string) ([][]byte, error) {
		got, err := c.get(at(commit, paths))
		if err != nil && !errors.Is(err, errNoObject) {
			return nil, err
		}
		out := make([][]byte, len(got))
		var gone []string
		for i, o := range got {
			if o.kind == "blob" {
				out[i] = o.data
			} else if o.hash == "" {
				gone = append(gone, paths[i])
			}
		}
		return out, c.unlisted(commit, gone)
	}
}

// unlisted fails when the commit lists one of the paths, or a folder above one, that git did not find.
func (c *catFile) unlisted(commit string, gone []string) error {
	for len(gone) > 0 {
		var dirs, above []string
		for _, p := range gone {
			if d := path.Dir(p); !slices.Contains(dirs, d) {
				dirs = append(dirs, d)
			}
		}
		got, err := c.get(at(commit, dirs))
		if err != nil && !errors.Is(err, errNoObject) {
			return err
		}
		for i, o := range got {
			if o.hash == "" && dirs[i] != "." {
				above = append(above, dirs[i])
			}
			for rest := o.data; o.kind == "tree" && len(rest) > 0; {
				entry, after, _ := bytes.Cut(rest, []byte{0})
				mode, name, _ := strings.Cut(string(entry), " ")
				if p := path.Join(dirs[i], name); mode != "160000" && slices.Contains(gone, p) { // a submodule is not in this repository
					return fmt.Errorf("%s lists %s, and git cannot read it: %w", commit, p, errNoObject)
				}
				rest = after[min(len(after), len(o.hash)/2):]
			}
		}
		gone = above
	}
	return nil
}

func (c *catFile) at(commit string) func([]string) ([][]byte, error) {
	return func(paths []string) ([][]byte, error) {
		got, err := files(c.get, commit, paths)
		out := make([][]byte, len(got))
		for i, o := range got {
			out[i] = o.data
		}
		return out, err
	}
}

// files are those of the paths that are files at the commit; the others stay empty.
func files(get func([]string) ([]object, error), commit string, paths []string) ([]object, error) {
	got, err := get(at(commit, paths))
	if err != nil && !errors.Is(err, errNoObject) {
		return nil, err
	}
	return onlyFiles(got), nil
}

func at(commit string, paths []string) []string {
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = commit + ":./" + p
	}
	return names
}

func onlyFiles(got []object) []object {
	for i, o := range got {
		if o.kind != "blob" {
			got[i] = object{}
		}
	}
	return got
}

// scripts binds every check to its script. The runs of a brief from before the conversion are bound
// to the script of the commit they ran at; where that is not known, they answer an older check.
func (l *loader) scripts() {
	for _, b := range l.t.ByID {
		if !runsScript(b.Checks) {
			continue
		}
		plain := slices.Clone(b.Checks) // the base may share them with the head
		for i := range plain {
			plain[i].Script = ""
		}
		var err error
		if b.Checks, err = l.t.Scripted(plain); err != nil {
			l.gap(b.Path, err, true)
			continue
		}
		if b.Stream == nil || !b.Stream.Native {
			cat, err := l.t.cat()
			if err != nil {
				return // the tree is Broken
			}
			b.Events = atItsScript(b.Events, plain, cat)
		}
		b.State = fact.Reduce(b.Checks, b.Events)
	}
}

func atItsScript(events []fact.Event, plain []fact.Check, cat *catFile) []fact.Event {
	events = slices.Clone(events)
	for i, e := range events {
		if e.Kind != fact.KRun || e.Commit == "" {
			continue
		}
		then, err := scripted(plain, cat.scriptsAt(e.Commit))
		if err != nil {
			continue
		}
		run := *e.Run
		run.Checks = slices.Clone(run.Checks)
		for j, r := range run.Checks {
			if k := slices.IndexFunc(plain, func(c fact.Check) bool { return c.ID == r.ID && c.Hash() == r.Hash }); k >= 0 {
				run.Checks[j].Hash = then[k].Hash()
			}
		}
		events[i].Run = &run
	}
	return events
}

// ScriptEdits are the commits of the change against Base that touched scripts, when a check of b
// runs another script than on the base. The page of the brief does not show who did that.
func (t *Tree) ScriptEdits(b, was *Brief) (out []*Commit) {
	then := map[string]string{}
	for _, c := range was.Checks {
		then[c.ID] = c.Script
	}
	if t.Git == nil || !slices.ContainsFunc(b.Checks, func(c fact.Check) bool { old, there := then[c.ID]; return there && old != c.Script }) {
		return nil
	}
	landed := t.Landed().ByHash
	for _, c := range t.Git.Commits {
		if landed[c.Hash] == nil && slices.ContainsFunc(c.Files, needs.RunsScript) {
			out = append(out, c)
		}
	}
	return out
}
