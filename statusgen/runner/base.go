package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// decideBase never turns a failure to *run* the assertion into proof that
// the delivery fixed it. A command can conceal an empty test invocation or
// turn the consumer checker's refusal into exit 1.
func decideBase(c fact.Check, e evidence, offline bool, gaps []string, brought bool) answer {
	// The watch can see an empty selection even when the command hid its
	// output. Keep a successful parent exit in that case: the gate needs
	// to report "also passes without the work". Only veto a false red. A check
	// that requires the PASS line of the missing test did assert something.
	empty := e.hollow
	e.hollow = nil
	a := decide(c, e, offline, gaps, brought)
	if a.result != fact.Fail {
		return a
	}
	if (len(empty) > 0 || RanNoTests(c.Run, e.Outcome)) && !needs.MissedTest(c, empty) {
		return unknown(BlockDefinition, "a go test found no tests to run without the delivery, and the check does not ask for the PASS line of the test it names, so what failed is not known")
	}
	if needs.ConsumerCheck(c.Run) {
		return unknown(BlockDefinition, "the consumer report may have refused the delivery range; a shell exit does not prove a missing route")
	}
	return a
}

// brought reports that c starts a file which the delivery brought: one of the brief's own files, not
// there at the parent and a plain file in the delivery. Then "not found" at the parent is the answer
// that the work was missing. Anywhere else it may as well be the machine that lacks something.
func brought(ctx context.Context, c fact.Check, files []string, parent, delivery source) bool {
	file, ok := needs.Starts(c.Run)
	if !ok || c.In != "" || needs.RunsScript(c.Run) || !slices.ContainsFunc(files, func(f string) bool { return path.Clean(f) == file }) {
		return false
	}
	is, err := delivery.modes(ctx)
	was, err2 := parent.modes(ctx)
	if err != nil || err2 != nil || !plainFile(is[file]) || was[file] != "" {
		return false
	}
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		if was[dir] != "" && was[dir] != folder { // a link there may lead to the file after all
			return false
		}
	}
	return true
}

// landed is the default branch as s knows it. What gets the login of the cluster runs with these
// files only: the script, the list that names it, and whatever the script calls.
func (s source) landed(ctx context.Context) (source, []string, error) {
	if err := s.hasLanded(ctx, s.commit); err != nil {
		return s, nil, err
	}
	main, err := openSource(ctx, s.repo, s.main)
	if err != nil {
		return s, nil, err
	}
	main.main, main.branch = s.main, s.branch
	modes, err := main.modes(ctx)
	if err != nil || !plainFile(modes[probeList]) {
		return main, nil, err
	}
	list, err := gitBytes(ctx, s.repo, "cat-file", "blob", main.commit+":"+probeList)
	return main, slices.DeleteFunc(needs.Listed(string(list)), func(p string) bool { return !plainFile(modes[p]) }), err
}

// hasLanded says why commit is not known to be in the default branch of the origin. A branch of the same
// name that only this clone has shows nothing, since whoever runs the check may have written it.
func (s source) hasLanded(ctx context.Context, commit string) error {
	if at, err := git(ctx, s.repo, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+s.branch+"^{commit}"); err != nil || s.main == "" || at != s.main {
		return errors.New("this clone does not know the default branch of an origin")
	}
	if _, err := git(ctx, s.repo, "merge-base", "--is-ancestor", commit, s.main); err != nil {
		return fmt.Errorf("the default branch, as this clone last fetched it, does not hold %.9s; fetch it, or wait for the merge", commit)
	}
	return nil
}

const folder = "040000"

func plainFile(mode string) bool { return mode == "100644" || mode == "100755" }

// modes are git's modes of everything in the commit, by path.
func (s source) modes(ctx context.Context) (map[string]string, error) {
	out, err := gitBytes(ctx, s.repo, "ls-tree", "-r", "-t", "-z", "--full-tree", s.commit)
	if err != nil {
		return nil, err
	}
	modes := map[string]string{}
	for _, l := range strings.Split(string(out), "\x00") {
		if meta, name, ok := strings.Cut(l, "\t"); ok {
			modes[name], _, _ = strings.Cut(meta, " ")
		}
	}
	return modes, nil
}

// lay puts the scripts of verify.d that c runs into the export of another commit at dir, as s has
// them. They belong to the question, so the parent is asked with the same ones.
func (s source) lay(ctx context.Context, c fact.Check, dir string) error {
	files, modes, err := s.scripts(ctx, c)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	root, err := os.OpenRoot(dir) // a link in the parent's tree must not lead a write out of it
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for p, b := range files {
		if !plainFile(modes[p]) {
			continue
		}
		perm := os.FileMode(0o644)
		if modes[p] == "100755" {
			perm = 0o755
		}
		at := filepath.FromSlash(p)
		if err := errors.Join(root.MkdirAll(filepath.Dir(at), 0o755), root.RemoveAll(at), root.WriteFile(at, b, perm)); err != nil {
			return err
		}
	}
	return nil
}

// scripts are the files of verify.d that c runs, as s has them, and git's modes by path. The hash of
// a check covers their text, and of a link the path it holds.
func (s source) scripts(ctx context.Context, c fact.Check) (files map[string][]byte, modes map[string]string, err error) {
	if !needs.RunsScript(c.Run) {
		return nil, nil, nil
	}
	if modes, err = s.modes(ctx); err != nil {
		return nil, nil, err
	}
	files, err = needs.Scripts(c.Run, func(ask []string) ([][]byte, error) {
		out := make([][]byte, len(ask))
		for i, p := range ask {
			if !plainFile(modes[p]) && modes[p] != "120000" {
				continue
			}
			b, err := gitBytes(ctx, s.repo, "cat-file", "blob", s.commit+":"+p)
			if err != nil {
				return nil, err
			}
			out[i] = append([]byte{}, b...)
		}
		return out, nil
	})
	return files, modes, err
}
