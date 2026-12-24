package scan

import (
	"fmt"
	"slices"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Push is a range of commits about to be pushed from the checkout around Dir.
type Push struct {
	Dir, Repo, Base, Head string
	Branch                string // scanned too, unless empty
	Role                  string
}

// CheckPush runs Check over the branch name, each new commit's message, and the lines the range adds.
func CheckPush(p Push) error {
	fail := func(what string, err error) error { return kit.Unverifiable("outbound check: cannot "+what, err) }
	check := func(kind string, sources map[string]string, fields ...Field) error {
		return Check(Write{Role: p.Role, Repo: p.Repo, Kind: kind, Fields: fields, FileSources: sources})
	}
	if p.Branch != "" {
		if err := check(KindRef, nil, Field{"branch", p.Branch}); err != nil {
			return err
		}
	}
	top, err := kit.Toplevel(p.Dir)
	if err != nil {
		return fail("locate the checkout to read the pushed range", err)
	}
	repo, err := git.Open(top)
	if err != nil {
		return fail("open the checkout to read the pushed range", err)
	}
	old, err := repo.Log(p.Base)
	var ids []string
	if err == nil {
		ids, err = repo.Log(p.Head)
	}
	if err != nil {
		return fail(fmt.Sprintf("list the commits in %s..%s", p.Base, p.Head), err)
	}
	known := set(old...)
	ids = slices.DeleteFunc(ids, func(id string) bool { return known[id] })
	for _, id := range ids {
		msg, err := repo.CommitMessage(id)
		if err != nil {
			return fail("read commit "+id[:12]+"'s message", err)
		}
		if err := check(KindCommit, nil, Field{"commit " + id[:12], msg}); err != nil {
			return err
		}
	}
	if len(ids) == 0 {
		return nil
	}
	base, err := repo.MergeBase(p.Base, p.Head)
	diff := ""
	if err == nil {
		diff, err = repo.Diff(base, p.Head, 0)
	}
	if err != nil {
		return fail(fmt.Sprintf("diff %s...%s", p.Base, p.Head), err)
	}
	var fields []Field
	sources := map[string]string{}
	for _, f := range AddedLinesByFile(diff) {
		if f.New {
			fields = append(fields, Field{"path", f.Path})
		}
		fields = append(fields, Field{f.Path, f.Text})
		if isBriefPath(f.Path) || namesPublishedRelease(f.Text) {
			if whole, err := repo.FileAt(p.Head, f.Path); err == nil {
				sources[f.Path] = whole
			}
		}
	}
	return check(KindFile, sources, fields...)
}
