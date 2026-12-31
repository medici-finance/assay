package forge_test

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

// What git gets to hear from GitLab, from the simulated one, and from a real one too when FLEET_TEST_GITLAB names it:
// "<address> <project> <token of a Maintainer> <token of a Developer>". The project must be a throwaway one with a main branch.
func TestGitOnGitLab(t *testing.T) {
	t.Run("simulated", func(t *testing.T) {
		b := newBench(t)
		dir := t.TempDir()
		const deep = "team/sub/trial"
		if _, err := fakes.SeedRepo(dir, deep, b.local, "main"); err != nil {
			t.Fatal(err)
		}
		f, err := fakes.NewForge(dir, secret)
		if err == nil {
			err = f.AsGitLab(0)
		}
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(f)
		defer srv.Close()
		gitOnGitLab(t, b, srv.URL, deep, secret, secret+"-review")
	})
	t.Run("real", func(t *testing.T) {
		at := strings.Fields(os.Getenv("FLEET_TEST_GITLAB"))
		if len(at) != 4 {
			t.Skip("FLEET_TEST_GITLAB is not set")
		}
		gitOnGitLab(t, newBench(t), at[0], at[1], at[2], at[3])
	})
}

func gitOnGitLab(t *testing.T, b *bench, url, repo, lands, reviews string) {
	at := forge.Site{Kind: forge.GitLab, Git: url, Repo: repo}
	land, review := forge.GitOnly(at, forge.StaticToken(lands)), forge.GitOnly(at, forge.StaticToken(reviews))
	ctx := t.Context()
	want := func(what, kinds string, err error) {
		t.Helper()
		if kind(err) != kinds {
			t.Errorf("%s: %s, want %s: %v", what, kind(err), kinds, err)
		}
		if err != nil && (strings.Contains(err.Error(), lands) || strings.Contains(err.Error(), reviews)) {
			t.Error("a token in an error")
		}
	}
	main := func() string {
		t.Helper()
		sha, err := land.Fetch(ctx, b.local, repo)
		if err != nil {
			t.Fatal(err)
		}
		return sha
	}
	none := ""
	old := main()
	job := b.commit(old, "job "+t.Name())
	branch := "fleet/" + job[:8] // new on a real server too
	want("new branch", "ok", land.Push(ctx, b.local, repo, branch, job, &none))
	want("the same again", "ok", land.Push(ctx, b.local, repo, branch, job, &none))
	want("another over it", "moved", land.Push(ctx, b.local, repo, branch, b.commit(old, "other"), &none))
	names, err := land.Branches(ctx, repo)
	if want("branches", "ok", err); !strings.Contains(strings.Join(names, " ")+" ", branch+" ") {
		t.Error(names)
	}

	want("main by the reviewer", "refused", review.Push(ctx, b.local, repo, "main", job, &old))
	want("main, stale", "moved", land.Push(ctx, b.local, repo, "main", b.commit(job, "x"), &job))
	want("main", "ok", land.Push(ctx, b.local, repo, "main", job, &old))
	want("main, answer lost", "ok", land.Push(ctx, b.local, repo, "main", job, &old))
	want("main, taken back", "refused", land.Push(ctx, b.local, repo, "main", old, &job))
	if got := main(); got != job {
		t.Errorf("main is at %s, want %s", got, job)
	}

	ref, one, two := "refs/dispatch/"+branch[6:], b.commit("", "one "+job), b.commit("", "two "+job)
	id, err := land.FetchRef(ctx, b.local, repo, ref)
	if want("no claim", "ok", err); id != "" {
		t.Error(id)
	}
	want("claim", "ok", land.SwapRef(ctx, b.local, repo, ref, one, ""))
	want("claimed", "moved", review.SwapRef(ctx, b.local, repo, ref, two, ""))
	want("swap", "ok", review.SwapRef(ctx, b.local, repo, ref, two, one))
	id, err = land.FetchRef(ctx, b.local, repo, ref)
	if want("read", "ok", err); id != two {
		t.Errorf("%s, want %s", id, two)
	}
	want("free", "ok", land.SwapRef(ctx, b.local, repo, ref, "", two))

	bad := forge.GitOnly(at, forge.StaticToken("glpat-nonsense"))
	want("bad token", "unknown", bad.Push(ctx, b.local, repo, branch+"x", job, &none))
	missing := forge.GitOnly(at, forge.StaticToken(lands))
	_, err = missing.Branches(ctx, repo+"-none")
	want("no such project", "refused", err)
	gone, cancel := context.WithCancel(ctx)
	cancel()
	want("cancelled", "unknown", land.Push(gone, b.local, repo, branch+"y", job, &none))
}
