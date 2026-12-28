package forge_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

// An answer that is an error may repeat what was sent to it, may be long, and may say the thing that matters at its end.
func TestWhatAnErrorAnswerTells(t *testing.T) {
	const token = "own-word-of-no-known-look"
	var code int
	var body func(sent string) string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization") + r.Header.Get("Private-Token")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body(h[strings.LastIndex(h, " ")+1:]))
	}))
	defer srv.Close()
	for _, site := range []forge.Site{{Kind: forge.GitHub, API: srv.URL, Git: srv.URL, Repo: "o/r"}, {Kind: forge.GitLab, API: srv.URL, Git: srv.URL, Repo: "o/r"}} {
		f, err := forge.New(site, forge.StaticToken(token))
		if err != nil {
			t.Fatal(err)
		}
		code, body = 422, func(sent string) string {
			if sent != token {
				t.Errorf("%s: sent %q", site.Kind, sent)
			}
			return `{"message":"you sent <` + sent + `>"}`
		}
		if err := f.ClosePR(t.Context(), "o/r", 1); err == nil || strings.Contains(err.Error(), token) || strings.Count(err.Error(), "refused by forge") != 1 || !strings.Contains(err.Error(), "you sent <[redacted]>") {
			t.Errorf("%s: %v", site.Kind, err)
		}
		code, body = 403, func(string) string { return strings.Repeat("<p>", 3000) + "You have exceeded a secondary rate limit" }
		if err := f.ClosePR(t.Context(), "o/r", 1); site.Kind == forge.GitHub && kind(err) != "limited" {
			t.Errorf("%s: %v", site.Kind, err)
		}
		code, body = 422, func(string) string { return strings.Repeat("x", 2<<20) }
		if err := f.ClosePR(t.Context(), "o/r", 1); err == nil || len(err.Error()) > 5000 || !strings.Contains(err.Error(), "the answer could not be read: ") {
			t.Errorf("%s: %.300v", site.Kind, err)
		}
		// Without a credential nothing is sent, by the calls as by git.
		body = func(string) string { t.Error("sent without a credential"); return "" }
		for _, c := range []struct {
			err  error
			kind string
			says string
		}{{errors.New("no key"), "unknown", "forge credential: no key"}, {fmt.Errorf("x: %w", forge.ErrRefused), "unknown", "forge credential: x: refused by forge"}, {forge.RateLimited{After: 7 * time.Minute}, "limited", "rate limited for 7m0s"}} {
			f, err := forge.New(site, noToken{c.err})
			if err != nil {
				t.Fatal(err)
			}
			for what, err := range map[string]error{"the calls": f.ClosePR(t.Context(), "o/r", 1), "git": f.Push(t.Context(), t.TempDir(), "o/r", "a", commitA, nil)} {
				if kind(err) != c.kind || !strings.Contains(err.Error(), c.says) {
					t.Errorf("%s, %s: %v", site.Kind, what, err)
				}
			}
		}
	}
	if _, err := forge.New(forge.Site{Kind: forge.GitLab, API: "ftp://x", Git: "ftp://x", Repo: "o/r"}, forge.StaticToken(token)); err == nil {
		t.Error("an address that nothing can be asked at")
	}
}

// Whoever approves learns that the branch has gone on, which is not the same as a refusal. Only GitLab looks before it takes an approval.
func TestApprovalOfABranchThatWentOn(t *testing.T) {
	b, dir := newBench(t), t.TempDir()
	if _, err := fakes.SeedRepo(dir, repo, b.local, "main"); err != nil {
		t.Fatal(err)
	}
	lab, err := fakes.NewForge(dir, secret)
	if err == nil {
		err = lab.AsGitLab(0)
	}
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(lab)
	defer srv.Close()
	var f [2]forge.Forge
	for i, token := range []string{secret, secret + "-review"} {
		if f[i], err = forge.New(forge.Site{Kind: forge.GitLab, API: srv.URL, Git: srv.URL, Repo: repo}, forge.StaticToken(token)); err != nil {
			t.Fatal(err)
		}
	}
	main, err := f[0].Fetch(t.Context(), b.local, repo)
	if err != nil {
		t.Fatal(err)
	}
	one, none := b.commit(main, "one"), ""
	want(t, "push", f[0].Push(t.Context(), b.local, repo, "fleet/a", one, &none), "ok")
	n, err := f[0].OpenPR(t.Context(), repo, "fleet/a", "T", "B")
	want(t, "open", err, "ok")
	want(t, "push again", f[0].Push(t.Context(), b.local, repo, "fleet/a", b.commit(one, "two"), nil), "ok")
	err = f[1].Approve(t.Context(), repo, n, one, "fine")
	if kind(err) != "moved" || err.Error() != fmt.Sprintf("ref moved: the branch of change %d is not at %s", n, one) {
		t.Error(err)
	}
}
