package tree

import (
	"context"
	"testing"

	"github.com/medici-finance/assay/statusgen/internal/gittest"
)

// Only "it is not there" sends the search on to the next place.
func TestAFailureOfGitIsNotAnAbsentRef(t *testing.T) {
	r := newRepo(t)
	r.write("a", "a\n")
	r.commit("start")
	ctx := context.Background()
	if mainOf(ctx, r.dir) == "" {
		t.Fatal("the local main branch is not found")
	}
	answer := gittest.Answer(t)
	if answer("*refs/remotes/origin/HEAD*", "exit 128"); mainOf(ctx, r.dir) != "" {
		t.Error("git could not look for the branch of the origin, and a local one took its place")
	}
	tr := &Tree{Root: r.dir + "/../here", Config: &Config{}}
	tr.Reg.Aliases = map[string]Alias{"x": {Repo: "o/x"}}
	t.Setenv("DESK_ROOTS", "o/x="+r.dir)
	if tr.Clone(ctx, "o/x") != r.dir {
		t.Error("a registered clone without an origin is not known")
	}
	if answer("*remote.origin.url*", "exit 128"); tr.Clone(ctx, "o/x") != "" {
		t.Error("git could not read the origin, and the folder counts as the clone")
	}
}
