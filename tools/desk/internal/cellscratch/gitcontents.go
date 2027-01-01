package cellscratch

import (
	"context"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

// foreignRepo names the directory another version control system keeps a repository in.
// Nothing here can judge one.
func foreignRepo(name string) bool {
	switch strings.ToLower(name) {
	case ".hg", ".jj", ".svn", ".bzr", "_darcs", ".pijul", ".fslckout", "_fossil_":
		return true
	}
	return false
}

// gitFiles are the files of a Git directory that may go with it, as paths inside it. Each is
// read by some check, or is a setting or a copy of what the objects hold. Everything else,
// a directory of a tool's own included, keeps the repository: an unfinished operation
// (MERGE_AUTOSTASH, AUTO_MERGE, rebase-merge), a lock a killed Git left, a worktree or a
// file somebody put there. So a name that a later Git adds keeps it as well.
//
//   - HEAD, FETCH_HEAD, ORIG_HEAD, logs, refs, packed-refs, shallow: repoTips, storedWork;
//   - index: cleanTree, stagedOnly; commondir, gitdir, locked: worktreeTree, gitPaths;
//   - config, config.worktree, info, hooks: settings. Hooks that are no samples are counted
//     with the ignored files;
//   - COMMIT_EDITMSG: the last message typed, which its commit has; description: a name;
//     gc.log, gc.pid: of Git's own housekeeping; the lock files this project's tools leave;
//   - objects: storedWork.
var gitFiles = regexp.MustCompile(`^(?:` +
	`HEAD|FETCH_HEAD|ORIG_HEAD|COMMIT_EDITMSG|index|config|config\.worktree|description|packed-refs|shallow|gc\.log|gc\.pid|` + FetchedFile +
	`|(?:assay-fetched|assay-maintenance|assay-maintenance-temprefs|assay-review-retirement|cellctl-fetch)\.lock` +
	`|info/(?:exclude|attributes|sparse-checkout|refs)|hooks/[^/]+|logs/.+|refs/.+` +
	`|objects/[0-9a-f]{2}/[0-9a-f]{38}(?:[0-9a-f]{24})?` +
	`|objects/pack/(?:pack-[0-9a-f]+\.(?:pack|idx|rev|bitmap|keep|mtimes|promisor)|multi-pack-index(?:-[0-9a-f]+\.(?:rev|bitmap))?)` +
	`|objects/info/(?:packs|alternates|commit-graph|commit-graphs/[^/]+)` +
	`|worktrees/[^/]+/(?:HEAD|FETCH_HEAD|ORIG_HEAD|COMMIT_EDITMSG|index|config\.worktree|commondir|gitdir|locked|info/sparse-checkout|logs/.+)` +
	`)$`)

// operations are leftovers worth naming for what they are.
var operations = regexp.MustCompile(`^(?:worktrees/[^/]+/)?(MERGE_|AUTO_MERGE|CHERRY_PICK_HEAD|REVERT_HEAD|REBASE_HEAD|BISECT_|rebase-merge|rebase-apply|sequencer|SQUASH_MSG|NOTES_MERGE_)`)

// refFile is what a loose ref may hold.
var refFile = regexp.MustCompile(`^(?:[0-9a-f]{40}(?:[0-9a-f]{24})?|ref: refs/\S+)\s*$`)

// gitContents looks at every file of the Git directory dir and keeps the repository for one it
// does not know. within is where dir lies in its repository's, "" for that one itself. It
// returns how many hooks go with it.
func gitContents(dir, within string, bare bool) (hooks int, err error) {
	indexed := map[string]bool{} // packs, and whether their index was seen
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := within + filepath.ToSlash(rel)
		if operations.MatchString(name) {
			return keepf("a Git operation is in progress or was cut short (%s)", name)
		}
		if strings.HasPrefix(name, "modules/") {
			return keepf("it has submodules")
		}
		if !d.Type().IsRegular() || !gitFiles.MatchString(name) || metadataPath(name) {
			where := "its Git directory"
			if bare {
				where = "the bare repository"
			}
			return keepf("%s holds something that could not be judged: %s", where, name)
		}
		if pack, ok := strings.CutSuffix(name, ".pack"); ok {
			indexed[pack] = indexed[pack]
		} else if pack, ok := strings.CutSuffix(name, ".idx"); ok {
			indexed[pack] = true
		}
		if strings.HasPrefix(name, "hooks/") && !strings.HasSuffix(name, ".sample") {
			hooks++
		}
		if strings.HasPrefix(name, "refs/") {
			if b, err := readMeta(p); err != nil {
				return err
			} else if !refFile.Match(b) {
				return keepf("its Git directory holds something that could not be judged: %s", name)
			}
		}
		return nil
	})
	for pack, seen := range indexed {
		if err == nil && !seen {
			err = keepf("its Git directory holds objects that Git cannot read: %s.pack", pack)
		}
	}
	return hooks, err
}

// storedWork lists every commit and every tag object in the repository at top, whether or
// not anything still names it: a dropped stash, the work of a worktree that was removed, a
// commit some tool noted in a file of its own. Borrowed objects are listed too; keptBy
// tells them apart.
func storedWork(ctx context.Context, top string) (commits, tags []string, err error) {
	out, err := proofGit(ctx, top, nil, "cat-file", "--batch-all-objects", "--unordered", "--batch-check=%(objecttype) %(objectname)")
	if err != nil {
		return nil, nil, err
	}
	for line := range strings.Lines(string(out)) {
		kind, sha, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		switch {
		case !objectName.MatchString(sha): // "<name> missing": it is there and damaged
			return nil, nil, keepf("one of its objects could not be read")
		case kind == "commit":
			commits = append(commits, sha)
		case kind == "tag":
			tags = append(tags, sha)
		}
	}
	return commits, tags, nil
}

// objectTypes answers which of these objects the repository at top has, "missing" for none.
func objectTypes(ctx context.Context, top string, names []string) (map[string]string, error) {
	out, err := proofGit(ctx, top, []byte(strings.Join(names, "\n")+"\n"), "cat-file", "--batch-check=%(objectname) %(objecttype)")
	if err != nil {
		return nil, err
	}
	types := map[string]string{}
	for line := range strings.Lines(string(out)) {
		if sha, kind, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " "); ok {
			types[sha] = kind
		}
	}
	return types, nil
}
