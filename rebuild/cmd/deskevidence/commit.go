package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// commitTree is a repository at one commit, with what hide names left out.
type commitTree struct {
	root, commit string
	hide         func(file string) (bool, error)
}

func gitAt(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "-C", root}, args...)...)
	cmd.Env = kit.IsolatedGitEnv()
	return cmd.Output()
}

func hasCommit(root, sha string) error {
	_, err := gitAt(root, "cat-file", "-e", sha+"^{commit}")
	return err
}

func treeAt(root, sha string) (t commitTree, err error) {
	if sha = trim(sha); sha == "" || sha[0] == '-' {
		return t, kit.Refused("refused: sha " + strconv.Quote(sha) + " is not a commit")
	}
	if err := hasCommit(root, sha); err != nil {
		return t, kit.Unverifiable("could-not-check: commit "+sha+" is not in the local checkout at "+root, err)
	}
	return commitTree{root: root, commit: sha}, nil
}

func (t commitTree) Read(rel string) ([]byte, error) {
	cmd := exec.Command("git", "--no-replace-objects", "-C", t.root, "show", t.commit+":"+rel)
	var out, errs bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = kit.IsolatedGitEnv(), &out, &errs
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%v: %s", err, trim(errs.String()))
	}
	return out.Bytes(), nil
}

func (t commitTree) entry(rel string) (mode, kind string, err error) {
	out, err := gitAt(t.root, "ls-tree", "-z", t.commit, "--", ":(literal)"+rel)
	if err != nil || len(out) == 0 {
		return "", "", err
	}
	meta, _, _ := strings.Cut(string(out), "\t")
	f := strings.Fields(meta)
	if len(f) != 3 {
		return "", "", errors.New("unreadable input kind")
	}
	return f[0], f[1], nil
}

func (t commitTree) Kind(rel string) (string, error) {
	_, kind, err := t.entry(rel)
	return kind, err
}

func (t commitTree) List(rel string) (files []string, err error) {
	args := []string{"ls-tree", "-rz", "--name-only", t.commit}
	if rel != "." {
		args = append(args, "--", ":(literal)"+strings.TrimSuffix(rel, "/")+"/")
	}
	out, err := gitAt(t.root, args...)
	if err != nil {
		return nil, err
	}
	for f := range strings.SplitSeq(string(out), "\x00") {
		if f == "" {
			continue
		}
		if t.hide != nil {
			if hidden, err := t.hide(f); err != nil {
				return nil, err
			} else if hidden {
				continue
			}
		}
		files = append(files, f)
	}
	return files, nil
}

// without leaves out each file that hide names and that is not in base.
func (t commitTree) without(base commitTree, hide func(file string) (bool, error)) commitTree {
	t.hide = func(f string) (bool, error) {
		if yes, err := hide(f); err != nil || !yes {
			return false, err
		}
		kind, err := base.Kind(f)
		return kind == "", err
	}
	return t
}

// localBrief finds the file of a brief in the checkout at root.
func localBrief(root, stream, number string) (string, error) {
	pattern := filepath.Join(root, "docs", "streams", stream, "brief-"+number+"-*.md")
	found, _ := filepath.Glob(pattern)
	if len(found) == 0 {
		return "", errors.New("brief file not found: " + pattern)
	}
	rel, err := filepath.Rel(root, found[0])
	return filepath.ToSlash(rel), err
}
