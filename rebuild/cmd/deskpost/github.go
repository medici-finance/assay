package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const reviewer = "reviewer"

// backend is the forge of one repository, as the reviewer.
type backend struct {
	forge.Forge
	repo   forge.Repo
	kind   forge.Kind
	github *gitHub // nil on GitLab
}

func connect(repo forge.Repo) (*backend, error) {
	res, err := forge.KindFor(repo)
	if err == nil && res.Kind != forge.KindGitHub {
		f, err := open(repo)
		return &backend{Forge: f, repo: repo, kind: res.Kind}, err
	}
	g, err := openGitHub(repo)
	if err != nil {
		return nil, err
	}
	return &backend{forge.Checked(g, reviewer), repo, forge.KindGitHub, g}, nil
}

// open is the forge every desk command uses, with a token of its own.
func open(repo forge.Repo) (forge.Forge, error) {
	f, _, err := forge.Open(repo, reviewer)
	return f, err
}

// gitHub makes the requests and words their failures: a refused one says which permission of the App is missing.
type gitHub struct {
	*forge.GitHub
	repo  forge.Repo
	token string
	last  string // the path last asked for
}

func openGitHub(repo forge.Repo) (*gitHub, error) {
	if res, err := forge.KindFor(repo); err == nil && res.Kind != forge.KindGitHub {
		return nil, kit.Unverifiable(fmt.Sprintf("could-not-check: deskpost has no %s write backend — %s resolves to the %[1]s forge (%[3]s), but every "+
			"precondition deskpost verifies (reviews, the label timeline, CI rollups, the changed-file diff, "+
			"the trust read) is read through a GitHub App-authenticated client, so a verdict, comment, or "+
			"ready-flip cannot be formed on %[1]s yet. This is NOT a missing REVIEWER_APP_ID: do NOT provision a "+
			"GitHub App credential for a %[1]s repo — the %[1]s write path is the follow-up to medici-finance/assay#772.",
			res.Kind, repo.Slug(), res.Source), nil)
	}
	token, err := mint(repo.Owner)
	if err != nil {
		return nil, err
	}
	g := &gitHub{repo: repo, token: token}
	g.GitHub = &forge.GitHub{Token: token, Exchange: g.exchange}
	return g, nil
}

type apiError struct {
	status                       int
	method, path, scope, install string
}

func (e *apiError) Error() string {
	msg := fmt.Sprintf("GitHub API %s %s returned HTTP %d", e.method, e.path, e.status)
	if e.status != http.StatusForbidden {
		return msg
	}
	msg += " — 403 from an App installation token is a PERMISSION answer, not a" +
		" transient failure: retrying changes nothing until the grant does"
	if e.scope != "" {
		msg += fmt.Sprintf(", and this endpoint is gated by the reviewer App permission %q", e.scope)
	}
	if e.install != "" {
		msg += fmt.Sprintf(" (installation %s; the grant is per-App but the TOKEN embeds the"+
			" permission set at mint time, so a token minted before the grant still 403s)", e.install)
	}
	return msg + ". Grant it and re-mint (docs/github-apps-setup.md), or record it as deliberately" +
		" withheld — but do NOT route around this refusal with a raw `gh pr ready` / `gh pr review`," +
		" which drops every precondition this call exists to verify."
}

func hasStatus(err error, status int) bool {
	var e *apiError
	return errors.As(err, &e) && e.status == status
}

func permission(method, path string) string {
	path, _, _ = strings.Cut(path, "?")
	access := ": write"
	if method == http.MethodGet {
		access = ": read"
	}
	switch {
	case strings.HasSuffix(path, "/status"):
		return "statuses: read"
	case strings.HasSuffix(path, "/check-runs"), strings.HasSuffix(path, "/check-suites"):
		return "checks: read"
	case strings.Contains(path, "/pulls/"):
		return "pull_requests" + access
	case strings.Contains(path, "/issues/"):
		return "issues" + access
	}
	return ""
}

// ask makes one request and reads the whole answer. An empty one is an error where wanted says that an answer is needed.
func ask(method, path, auth string, body []byte, what string, wanted bool) (*http.Response, []byte, error) {
	var in io.Reader
	if body != nil {
		in = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, forge.GitHubAPI+path, in)
	if err != nil {
		return nil, nil, kit.Unverifiable("cannot build request", err)
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: forge.RequestTimeout}).Do(req)
	if err != nil {
		return nil, nil, kit.Unverifiable(what+" failed", err)
	}
	defer resp.Body.Close()
	raw, err := forge.ReadBody(resp.Body, what)
	switch noBody := resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusResetContent; {
	case forge.OverCap(err):
		return nil, nil, err
	case err != nil:
		return nil, nil, kit.Unverifiable(what+": response body not read in full", err)
	case wanted && resp.StatusCode/100 == 2 && !noBody && len(raw) == 0:
		return nil, nil, kit.Unverifiable(fmt.Sprintf("%s: HTTP %d with an empty body where a result was expected", what, resp.StatusCode), nil)
	}
	return resp, raw, nil
}

// exchange replaces an expired token once.
func (g *gitHub) exchange(method, path string, body []byte) (*http.Response, error) {
	g.last = path
	wanted := method == http.MethodGet || path == "/graphql"
	send := func() (*http.Response, []byte, error) {
		return ask(method, path, "token "+g.token, body, method+" "+path, wanted)
	}
	resp, raw, err := send()
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		if g.token, err = mint(g.repo.Owner); err == nil {
			resp, raw, err = send()
		}
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		e := &apiError{status: resp.StatusCode, method: method, path: path}
		if e.status == http.StatusForbidden {
			e.scope = permission(method, path)
			e.install, _ = kit.InstallID(reviewer, g.repo.Owner)
		}
		return nil, e
	}
	if wanted && len(raw) == 0 {
		raw = []byte("null")
	}
	if method == http.MethodGet {
		if err := checkInherited(path, raw); err != nil {
			return nil, err
		}
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, nil
}

func (g *gitHub) get(out any, path string, args ...any) error {
	path = "/repos/" + g.repo.Slug() + fmt.Sprintf(path, args...)
	resp, err := g.exchange(http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	raw, _ := io.ReadAll(resp.Body) // it is in memory
	return decode(path, raw, out)
}

// pages reads pages of 100 until a short one, at most max of them when that is not 0; whole says that there was one.
func pages[T any](g *gitHub, max int, path string, args ...any) (all []T, whole bool, err error) {
	path = fmt.Sprintf(path, args...)
	for page := 1; max == 0 || page <= max; page++ {
		var chunk []T
		if err := g.get(&chunk, "%s?per_page=100&page=%d", path, page); err != nil {
			return nil, false, err
		}
		if all = append(all, chunk...); len(chunk) < 100 {
			return all, true, nil
		}
	}
	return all, false, nil
}

func (g *gitHub) GetCommit(_ forge.Repo, sha string) (*forge.RepoCommit, error) {
	var w commitInfo
	if err := g.get(&w, "/commits/%s", sha); err != nil {
		return nil, err
	}
	return &forge.RepoCommit{SHA: sha, AuthorLogin: w.Author.Login, CommittedDate: w.Commit.Committer.Date}, nil
}

func (g *gitHub) GetIssueTyped(repo forge.Repo, n int, kind forge.Target) (*forge.Issue, error) {
	is, err := g.GetIssue(repo, n)
	switch {
	case err != nil:
		return nil, err
	case is.IsPullRequest && kind == forge.TargetIssue:
		return nil, kit.Unverifiablef(nil, "could-not-check: #%d is a pull request, not an issue — state the kind you mean (--kind mr)", n)
	case !is.IsPullRequest && kind == forge.TargetChange:
		return nil, kit.Unverifiablef(nil, "could-not-check: #%d is an issue, not a pull request — state the kind you mean (--kind issue)", n)
	}
	return is, nil
}

func (g *gitHub) ListCommentsTyped(_ forge.Repo, n int, _ forge.Target) (out []forge.Comment, err error) {
	const most = 20
	rows, whole, err := pages[issueCommentRow](g, most, "/issues/%d/comments", n)
	if err == nil && !whole {
		err = fmt.Errorf("PR #%d's comment thread runs past %d pages of 100, so it was not read to the end", n, most)
	}
	for _, r := range rows {
		out = append(out, forge.Comment{DatabaseID: r.ID, Author: forge.Account{Login: r.User.Login, ID: r.User.ID}, Body: r.Body, URL: r.HTMLURL})
	}
	return out, err
}

// PostCommentTyped does not read the answer: the comment stands whatever it says.
func (g *gitHub) PostCommentTyped(_ forge.Repo, n int, _ forge.Target, body string) (*forge.CommentRef, error) {
	in, err := json.Marshal(map[string]any{"body": body})
	if err != nil {
		return nil, err
	}
	_, err = g.exchange(http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/comments", g.repo.Slug(), n), in)
	return nil, err
}

// stamps reads the labels a pull request has and who set them.
func (b *backend) stamps(n int) (tl change.Timeline, err error) {
	if b.github == nil {
		pr, err := b.GetPullRequest(b.repo, n)
		if err != nil {
			return tl, err
		}
		tl.Present = pr.Labels
		tl.Events, err = b.ListLabelEvents(b.repo, n)
		return tl, err
	}
	events, _, err := pages[timelineEvent](b.github, 0, "/issues/%d/timeline", n)
	if err != nil {
		return tl, err
	}
	for _, e := range events {
		if e.Event == "labeled" || e.Event == "unlabeled" {
			tl.Events = append(tl.Events, forge.LabelEvent{Name: e.Label.Name, AppliedBy: e.Actor.Login, Removed: e.Event == "unlabeled"})
		}
	}
	labels, _, err := pages[struct {
		Name string `json:"name"`
	}](b.github, 0, "/issues/%d/labels", n)
	for _, l := range labels {
		tl.Present = append(tl.Present, l.Name)
	}
	return tl, err
}

// mint asks for a token of the reviewer's App.
func mint(owner string) (string, error) {
	const without = " — the App token cannot be minted without it"
	appID, err := kit.AppID(reviewer)
	if err != nil {
		return "", kit.Unverifiable(err.Error()+without, nil)
	}
	install, err := kit.InstallID(reviewer, owner)
	if err != nil {
		return "", kit.Unverifiable(err.Error()+without, nil)
	}
	key, err := appKey()
	if err != nil {
		return "", err
	}
	b64, now := base64.RawURLEncoding.EncodeToString, time.Now()
	jwt := b64([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." +
		b64(fmt.Appendf(nil, `{"iat":%d,"exp":%d,"iss":"%s"}`, now.Add(-time.Minute).Unix(), now.Add(9*time.Minute).Unix(), appID))
	sum := sha256.Sum256([]byte(jwt))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", kit.Unverifiable("cannot sign reviewer App JWT", err)
	}
	resp, raw, err := ask(http.MethodPost, "/app/installations/"+install+"/access_tokens", "Bearer "+jwt+"."+b64(sig), nil, "POST access_tokens", true)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusCreated {
		return "", kit.Unverifiable(fmt.Sprintf("access_tokens HTTP %d", resp.StatusCode), nil)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", kit.Unverifiable("cannot parse access_tokens response", err)
	}
	if out.Token == "" {
		return "", kit.Unverifiable("empty token in access_tokens response", nil)
	}
	return out.Token, nil
}

func appKey() (*rsa.PrivateKey, error) {
	path, where := strings.TrimSpace(os.Getenv("REVIEWER_PEM")), ""
	if path == "" {
		var searched []string
		if path, searched, _ = kit.FindConfigFile("reviewer-app.pem"); len(searched) > 0 {
			where = " (searched: " + strings.Join(searched, ", ") + ")"
		}
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, rest)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, kit.Unverifiable("cannot read reviewer App key at "+path+where+" — restore it there (see the review-desk skill), "+
			"or put the directory that has it at the head of the App-credential search path "+
			"("+kit.EnvConfigHome+"=<dir>), or name the file outright (REVIEWER_PEM=<file>); "+
			"the App token cannot be minted without it (#794)", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, kit.Unverifiable("no PEM block in reviewer App key at "+path, nil)
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	any, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, kit.Unverifiable("cannot parse reviewer App RSA private key (tried PKCS1 and PKCS8)", nil)
	}
	key, ok := any.(*rsa.PrivateKey)
	if !ok {
		return nil, kit.Unverifiable("reviewer App PKCS8 key is not RSA", nil)
	}
	return key, nil
}
