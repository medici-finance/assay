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
// Only the answer "no PROBLEM at all" is lent, so a lent answer cannot excuse one: a commit with
// the record in it that is clean as well introduces nothing, whatever its own first lint would
// have said, and any PROBLEM in it has the pair made again, both lints afresh, before it counts.

// lintBefores holds the clean commits of one run of the tool. A nil one keeps nothing.
type lintBefores struct {
	clean map[string]bool
	lent  string // the key of the answer the last pair was lent, "" when it asked itself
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
	if b.clean[key] {
		b.lent = key
		return nil, nil
	}
	lines, err := statusgenLintFn(root, options)
	if err == nil && len(lines) == 0 {
		b.clean[key] = true
	}
	return lines, err
}

// takeBack forgets the answer the last pair was lent and reports whether there was one.
func (b *lintBefores) takeBack() bool {
	if b == nil || b.lent == "" {
		return false
	}
	delete(b.clean, b.lent)
	b.lent = ""
	return true
}
