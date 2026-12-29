package forge

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/redact"
	"github.com/medici-finance/assay/tools/desk/forgechange"
)

// api makes the calls that differ from forge to forge with the library of the desk tools, so that both speak with a forge in one way.
// This file only turns names and outcomes into those of this package.
type api struct {
	repo string
	c    *forgechange.Landing
	ask  func(ctx context.Context, path string, out any) error // reads what that library has no call for
}

type both struct {
	api
	gitSide
}

// New connects to one repository on its code host, with the credential of one account. It makes no request.
func New(s Site, token TokenSource) (Forge, error) {
	if err := s.CheckRepo(); err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if s.CA != "" {
		pem, err := os.ReadFile(s.CA)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool() // and no other, as git takes the file too
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("the file with the certificate of the forge has none")
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	c, err := forgechange.NewLanding(forgechange.LandingConfig{Forge: s.Kind, URL: s.API, Repository: s.Repo, Tokens: credential{token},
		HTTPClient: &http.Client{Transport: hides{tr}, Timeout: 30 * time.Second}, AllowHTTP: true}) // a forge inside the cluster may have no certificate
	if err != nil {
		return nil, err
	}
	own := newREST(s.API)
	own.hc.Transport = tr
	f := both{api{s.Repo, c, func(ctx context.Context, path string, out any) error {
		tok, err := token.Token(ctx)
		if err != nil {
			return err
		}
		return own.do(ctx, tok, http.MethodGet, path, nil, out)
	}}, newGit(s, token)}
	if s.Kind == GitLab {
		return &gitLab{f}, nil
	}
	return &gitHub{f, token}, nil
}

// Account is whose a credential is, as the forge says it.
type Account struct {
	Login  string    // "" is not known
	Number int64     // 0 is not known
	Ends   time.Time // when the credential ends; zero is never, or not known
}

// ErrCredential: the forge does not accept the credential, whatever it is used for.
var ErrCredential = errors.New("the forge does not accept the credential")

type gitLab struct{ both }

func (g *gitLab) Who(ctx context.Context) (Account, error) {
	a, err := g.c.Who(ctx)
	return Account(a), credentialOr(outcome(err))
}

type gitHub struct {
	both
	token TokenSource
}

// Who of an App asks with its key, since the tokens made from it may not ask who they are.
func (g *gitHub) Who(ctx context.Context) (Account, error) {
	app, ok := g.token.(*appToken)
	if !ok {
		a, err := g.c.Who(ctx)
		if errors.Is(err, forgechange.ErrRefused) { // a token of a kind that has no account
			return Account{}, nil
		}
		return Account(a), credentialOr(outcome(err))
	}
	login, err := app.login(ctx)
	if err != nil {
		return Account{}, credentialOr(err)
	}
	tok, err := app.Token(ctx)
	if err != nil {
		return Account{}, credentialOr(err)
	}
	var user struct {
		ID int64 `json:"id"`
	}
	err = app.rest.do(ctx, tok, http.MethodGet, "/users/"+url.PathEscape(login), nil, &user)
	if errors.Is(err, ErrRefused) {
		err = nil // then the number stays unknown
	}
	return Account{Login: login, Number: user.ID}, err
}

// Private says whether only invited people can read the repository. False with no error is a definite no. GitHub calls an internal repository
// private too, though everyone in the enterprise can read it, so its visibility counts. Whatever word is not known is no.
func (g *gitHub) Private(ctx context.Context) (bool, error) {
	var repo struct {
		Private    *bool  `json:"private"`
		Visibility string `json:"visibility"`
	}
	err := g.ask(ctx, "/repos/"+g.repo, &repo)
	if err == nil && (repo.Private == nil || *repo.Private && repo.Visibility == "") {
		err = errors.New("the forge did not say whether the repository is private")
	}
	return err == nil && *repo.Private && repo.Visibility == "private", err
}

// Private of GitLab: an internal project can be read by everyone who has an account there, so it is not private.
func (g *gitLab) Private(ctx context.Context) (bool, error) {
	var project struct {
		Visibility string `json:"visibility"`
	}
	err := g.ask(ctx, "/api/v4/projects/"+url.PathEscape(g.repo), &project)
	if err == nil && project.Visibility == "" {
		err = errors.New("the forge did not say whether the project is private")
	}
	return err == nil && project.Visibility == "private", err
}

func credentialOr(err error) error {
	if err != nil && strings.Contains(err.Error(), "(401)") {
		return fmt.Errorf("%w: %v", ErrCredential, err)
	}
	return err
}

// credential hands the library a token. That there is none says nothing about the request, so it is never ErrRefused.
type credential struct{ TokenSource }

func (c credential) Token(ctx context.Context) (string, error) {
	tok, err := c.TokenSource.Token(ctx)
	var limited RateLimited
	if errors.As(err, &limited) {
		return "", forgechange.RateLimited{After: limited.After}
	}
	if err != nil {
		return "", fmt.Errorf("forge credential: %v", err)
	}
	return tok, nil
}

// hides takes every secret that the fleet knows the look of out of an answer that is an error, before the library shortens it for its own
// error text: half a secret would no longer be recognized.
type hides struct{ http.RoundTripper }

func (h hides) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := h.RoundTripper.RoundTrip(r)
	if err != nil || resp.StatusCode < 300 {
		return resp, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := bodycap.ReadForgeBodyUpTo(resp.Body, "answer", 1<<20)
	if err != nil {
		data = []byte("the answer could not be read: " + err.Error())
	}
	text := string(data)
	for _, k := range []string{"Authorization", "Private-Token"} {
		if tok := r.Header.Get(k); tok != "" {
			text = strings.ReplaceAll(text, tok[strings.LastIndex(tok, " ")+1:], "[redacted]")
		}
	}
	text = redact.String(text)
	resp.Body, resp.ContentLength = io.NopCloser(strings.NewReader(text)), int64(len(text))
	resp.Header.Del("Content-Length")
	return resp, nil
}

func outcome(err error) error {
	var limited forgechange.RateLimited
	switch {
	case err == nil:
		return nil
	case errors.As(err, &limited):
		return RateLimited{After: limited.After}
	case errors.Is(err, forgechange.ErrMoved):
		return fmt.Errorf("%w: %s", ErrMoved, strings.TrimPrefix(err.Error(), forgechange.ErrMoved.Error()+": "))
	case errors.Is(err, forgechange.ErrRefused):
		return fmt.Errorf("%w: %s", ErrRefused, strings.TrimPrefix(err.Error(), forgechange.ErrRefused.Error()+": "))
	}
	return err
}

// one keeps a client to its repository.
func (a api) one(repo string) error {
	if repo != a.repo {
		return fmt.Errorf("bad repository name %q: this is the forge of %s", repo, a.repo)
	}
	return nil
}

func on[T any](a api, repo string, f func() (T, error)) (T, error) {
	var none T
	if err := a.one(repo); err != nil {
		return none, err
	}
	got, err := f()
	return got, outcome(err)
}

func (a api) Ref(ctx context.Context, repo, branch string) (string, error) {
	return on(a, repo, func() (string, error) { return a.c.Ref(ctx, branch) })
}

func (a api) FindPR(ctx context.Context, repo, branch string) (int, error) {
	return on(a, repo, func() (int, error) { return a.c.FindPR(ctx, branch) })
}

func (a api) OpenPR(ctx context.Context, repo, branch, title, body string) (int, error) {
	return on(a, repo, func() (int, error) { return a.c.OpenPR(ctx, branch, title, body) })
}

func (a api) ClosePR(ctx context.Context, repo string, n int) error {
	_, err := on(a, repo, func() (int, error) { return 0, a.c.ClosePR(ctx, n) })
	return err
}

func (a api) IsOpen(ctx context.Context, repo string, n int) (bool, error) {
	return on(a, repo, func() (bool, error) { return a.c.IsOpen(ctx, n) })
}

func (a api) Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error) {
	return on(a, repo, func() (bool, error) { return a.c.Approved(ctx, n, sha, login) })
}

func (a api) Approve(ctx context.Context, repo string, n int, sha, body string) error {
	_, err := on(a, repo, func() (int, error) { return 0, a.c.Approve(ctx, n, sha, body) })
	return err
}

func (a api) OpenPRs(ctx context.Context, repo string) ([]PR, error) {
	return on(a, repo, func() ([]PR, error) {
		l, err := a.c.OpenPRs(ctx)
		if err != nil {
			return nil, err
		}
		all := make([]PR, len(l))
		for i, p := range l {
			all[i] = PR{Number: p.Number, Body: p.Body}
		}
		return all, nil
	})
}
