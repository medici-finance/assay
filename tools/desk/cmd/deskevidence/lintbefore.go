package main

import (
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// lintbefore.go — what a batch's homes already say before a record is added, asked once.
//
// A landing compares two lints: the home's commit as it stands, and that commit with the record
// in it. The verifier homes of one round are worktrees of one repository and often stand on the
// same commit, and the last of them judges the whole batch once more, so the first lint of the
// pair is the same question again. It walks the repository's history and, where that is allowed,
// asks the forge.
//
// Only that first lint is lent. The one with the record in it is always run, and nothing is
// refused on a lent answer: a pair that shows something new is made again, both lints afresh.

// lintBefores holds the answers of one run of the tool. A nil one keeps nothing.
type lintBefores struct {
	said map[string][]string
	lent string // the key of the answer the last pair was given, "" when it asked itself
}

// key names everything the first lint reads besides the forge and the operator's own files, or is
// "" where that cannot be told: the repository with its history, the commit, the origin, and where
// the repositories beside it are looked for (options.roots, else the folder the home is in).
func (b *lintBefores) key(root string, options childOptions) string {
	if b == nil || options.rev == "" {
		return ""
	}
	at, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	common, err := gitcore.CommonDir(at)
	if err != nil {
		return ""
	}
	origin, err := gitcore.OriginAuthority(at)
	if err != nil {
		return ""
	}
	return strings.Join([]string{common, options.rev, origin, options.roots, filepath.Dir(at)}, "\x00")
}

// ask returns the PROBLEM lines of root at options.rev, a commit that holds nothing of this landing.
func (b *lintBefores) ask(root string, options childOptions) ([]string, error) {
	if b != nil {
		b.lent = ""
	}
	key := b.key(root, options)
	if key == "" {
		return statusgenLintFn(root, options)
	}
	if lines, ok := b.said[key]; ok {
		b.lent = key
		return lines, nil
	}
	lines, err := statusgenLintFn(root, options)
	if err == nil {
		b.said[key] = lines
	}
	return lines, err
}

// takeBack forgets the answer the last pair was lent and reports whether there was one.
func (b *lintBefores) takeBack() bool {
	if b == nil || b.lent == "" {
		return false
	}
	delete(b.said, b.lent)
	b.lent = ""
	return true
}
