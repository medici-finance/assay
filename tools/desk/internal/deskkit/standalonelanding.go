package deskkit

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/gitcore"
)

// standalonelanding.go: the calls a service makes that opens, approves and lands changes by itself, with
// the outcome of each request. Such a service acts on the difference between "nothing was written" and
// "nobody knows", so no request is repeated here and every doubt is an error.

var (
	// ErrStandaloneMoved: what was asked for no longer is where the caller expected it. Nothing was written, except by Approve on
	// GitLab, which may have withdrawn an older approval.
	ErrStandaloneMoved = errors.New("ref moved")
	// ErrStandaloneRefused: the forge definitely rejected the request. Nothing was written, except by Approve on GitLab, which
	// takes several requests: the ones before may have been carried out.
	ErrStandaloneRefused = errors.New("refused by forge")
)

// StandaloneRateLimited asks for a pause before any further write.
type StandaloneRateLimited struct{ After time.Duration }

func (e StandaloneRateLimited) Error() string { return "rate limited for " + e.After.String() }

// StandaloneTokenSource gives the credential to use right now. It is asked for every request, by several goroutines at a time.
type StandaloneTokenSource interface {
	Token(ctx context.Context) (string, error)
}

type StandaloneLandingConfig struct {
	Kind       ForgeKind
	URL        string // GitHub: the root of its REST API. GitLab: the address of the server. With port and path.
	Repository string // owner/name, on GitLab also group/subgroup/name
	Tokens     StandaloneTokenSource
	HTTPClient *http.Client // its transport is used as it is; without one Go's default, which reads the proxy from the environment
	AllowHTTP  bool         // the credential may travel unencrypted, inside a cluster or to a fake
}

// StandaloneLanding is bound to one repository and one credential source. It is safe for concurrent use.
type StandaloneLanding struct {
	kind      ForgeKind
	repo      ForgeRepo
	url       string
	tokens    StandaloneTokenSource
	transport http.RoundTripper
	timeout   time.Duration
}

// StandaloneLandingAccount is whose credential it is, and until when, as far as the forge says.
type StandaloneLandingAccount struct {
	Login  string
	Number int64
	Ends   time.Time // zero: never, or not known
}

// StandaloneOpenPR is one open pull or merge request.
type StandaloneOpenPR struct {
	Number int
	Body   string
}

const (
	landingBase     = "main"
	landingPage     = 100
	landingMaxPages = 50
	landingPause    = time.Minute // when the forge names no time
	landingPauseMax = time.Hour   // then it is asked again
	// landingTitleMax is GitLab's limit for a title. GitHub's is one more, without a prefix in it.
	landingTitleMax = 255
)

var landingSegment = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// landingRoot reads the address of an installation. Its path may only have plain segments.
func landingRoot(raw string, allowHTTP bool) (*url.URL, error) {
	raw = strings.TrimSuffix(raw, "/")
	rest, plain := strings.CutPrefix(raw, "http://")
	if plain && !allowHTTP {
		return nil, errors.New("the forge address must be HTTPS: the credential goes there")
	}
	if plain {
		raw = "https://" + rest
	}
	u, ok := standaloneHTTPSURL(raw)
	if !ok {
		return nil, errors.New("the forge address must be a plain https:// address")
	}
	if u.Path != "" {
		for _, s := range strings.Split(u.Path[1:], "/") {
			if !landingSegment.MatchString(s) {
				return nil, errors.New("the forge address has an unusable path")
			}
		}
	}
	if plain {
		u.Scheme = "http"
	}
	return u, nil
}

func NewStandaloneLanding(cfg StandaloneLandingConfig) (*StandaloneLanding, error) {
	if cfg.Tokens == nil {
		return nil, errors.New("a credential source is required")
	}
	root, err := landingRoot(cfg.URL, cfg.AllowHTTP)
	if err != nil {
		return nil, err
	}
	segments := strings.Split(cfg.Repository, "/")
	switch cfg.Kind {
	case ForgeGitHub:
		if len(segments) != 2 {
			return nil, fmt.Errorf("bad repository name %q: GitHub has owner/name", cfg.Repository)
		}
	case ForgeGitLab:
		if len(segments) < 2 {
			return nil, fmt.Errorf("bad repository name %q: GitLab has group/name, with any number of subgroups", cfg.Repository)
		}
	default:
		return nil, errors.New("forge must be github or gitlab")
	}
	for _, s := range segments {
		if !landingSegment.MatchString(s) {
			return nil, fmt.Errorf("bad repository name %q", cfg.Repository)
		}
	}
	last := len(segments) - 1
	c := &StandaloneLanding{kind: cfg.Kind, repo: ForgeRepo{Owner: strings.Join(segments[:last], "/"), Name: segments[last]},
		url: root.String(), tokens: cfg.Tokens, timeout: boundedTimeout(cfg.HTTPClient), transport: http.DefaultTransport}
	if cfg.HTTPClient != nil && cfg.HTTPClient.Transport != nil {
		c.transport = cfg.HTTPClient.Transport
	}
	return c, nil
}

// landingSecret hides one credential, also in the form in which git sends it, and whatever else looks like one.
type landingSecret string

func (s landingSecret) basic(user string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + string(s)))
}

func (s landingSecret) hide(in string) string {
	if s != "" {
		for _, form := range []string{s.basic(gitcore.GitHubGitUsername), s.basic(gitcore.GitLabGitUsername), string(s), url.QueryEscape(string(s))} {
			in = strings.ReplaceAll(in, form, redactedMarker)
		}
	}
	return Scrub(in)
}

// text makes an answer fit to be shown and kept. It hides before it cuts, and cuts only at white space: half a secret would not be
// found, neither here nor by a caller who knows more secrets than this one.
func (s landingSecret) text(in string) string {
	in = strings.TrimSpace(s.hide(landingOneLine(in)))
	if from := len(in) - 1000; from > 0 {
		space := strings.IndexFunc(in[from-1:], unicode.IsSpace)
		if space < 0 {
			return "..."
		}
		in = "..." + strings.TrimSpace(in[from-1+space:])
	}
	return in
}

// landingUnseen says that a character shows as nothing: white space of any kind, control and format characters, and fillers.
func landingUnseen(r rune) bool {
	return unicode.In(r, unicode.White_Space, unicode.C, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// landingOneLine keeps an answer from shaping the log or terminal that it ends up in: one line, and nothing in it that can't be seen.
func landingOneLine(in string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case landingUnseen(r):
			return -1
		}
		return r
	}, StripControl(strings.ToValidUTF8(in, "")))
}

// landingError is every outcome but a rate limit. Without a kind the outcome is unknown.
type landingError struct {
	text   string
	kind   error // ErrStandaloneMoved, ErrStandaloneRefused or nil
	cause  error // context.Canceled, context.DeadlineExceeded or nil: callers see it, so it has nothing of the forge's answer
	raw    error // the library's error, which has them as they came. Not for callers.
	status int
	looked bool // moved has no more to find out: the branch is at the commit, or belongs to a fork
}

func (e *landingError) Error() string {
	if e.kind != nil {
		return e.kind.Error() + ": " + e.text
	}
	return e.text
}

func (e *landingError) Unwrap() []error {
	var all []error
	for _, err := range []error{e.kind, e.cause} {
		if err != nil {
			all = append(all, err)
		}
	}
	return all
}

func landingStatus(err error) int {
	var e *landingError
	if errors.As(err, &e) {
		return e.status
	}
	return 0
}

// landingDoubt says that nobody knows, whatever err claims.
func landingDoubt(format string, args ...any) error {
	return &landingError{text: fmt.Sprintf(format, args...)}
}

// token asks for the credential. Failing to get one says nothing about the request that needed it, so it is never a refusal.
func (c *StandaloneLanding) token(ctx context.Context) (string, landingSecret, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	tok, err := c.tokens.Token(ctx)
	hide := landingSecret(tok)
	var limited StandaloneRateLimited
	if errors.As(err, &limited) {
		return "", hide, limited
	}
	if err != nil {
		return "", hide, landingDoubt("forge credential: %s", hide.text(err.Error()))
	}
	for _, r := range tok {
		if r <= ' ' || r > '~' {
			return "", hide, landingDoubt("forge credential: it holds a character that no token has")
		}
	}
	return tok, hide, nil // the backends refuse an empty one
}

// landingAnswer keeps what the outcome is read from. The libraries drop the headers, and GitLab's also the text of a 404.
type landingAnswer struct {
	status int
	header http.Header
	text   string
}

type landingTransport struct {
	next   http.RoundTripper
	answer *landingAnswer
	kind   ForgeKind
}

func (t landingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.kind == ForgeGitHub { // else GitHub answers in the newest version, whatever that is by then
		r = r.Clone(r.Context())
		r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	resp, err := t.next.RoundTrip(r)
	if err != nil {
		return resp, err
	}
	t.answer.status, t.answer.header = resp.StatusCode, resp.Header
	if resp.StatusCode < 300 {
		return resp, nil
	}
	raw, err := ReadCappedForgeBody(resp.Body, r.Method+" "+r.URL.Path)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	t.answer.text = string(raw)
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, nil
}

// send makes one request with a credential asked for it alone, never repeats it, and sorts its outcome.
// The path starts behind the repository. An empty out reads nothing.
func (c *StandaloneLanding) send(ctx context.Context, method, path string, q url.Values, in, out any) (http.Header, error) {
	if c.kind == ForgeGitLab {
		return c.sendTo(ctx, method, "projects/"+url.PathEscape(c.repo.Slug())+path, q, in, out)
	}
	return c.sendTo(ctx, method, "/repos/"+c.repo.Slug()+path, q, in, out)
}

func (c *StandaloneLanding) sendTo(ctx context.Context, method, path string, q url.Values, in, out any) (http.Header, error) {
	tok, hide, err := c.token(ctx)
	if err != nil {
		return nil, err
	}
	var answer landingAnswer
	client := standaloneBoundHTTP(&http.Client{Timeout: c.timeout,
		Transport: landingTransport{forgeContextTransport{ctx, c.transport}, &answer, c.kind}}, c.url)
	backend, err := newStandaloneChangeBackend(c.kind, c.repo, tok, c.url, client)
	if err != nil {
		return nil, err
	}
	switch g := backend.(type) {
	case *GitHubForge:
		g.BaseURL, g.ignoreEnv = c.url, true
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
		_, err = g.doJSONHeader(method, path, in, out)
	case *GitLabForge:
		err = g.landingRequest(method, path, q, in, out)
	}
	if err != nil && ctx.Err() != nil {
		err = errors.Join(err, ctx.Err()) // the libraries lose why it was given up
	}
	return answer.header, c.outcome(method, path, answer, hide, err)
}

func (g *GitLabForge) landingRequest(method, path string, q url.Values, in, out any) error {
	cl, err := g.client()
	if err != nil {
		return err
	}
	req, err := cl.NewRequest(method, path, in, nil)
	if err != nil {
		return err
	}
	req.URL.RawQuery = q.Encode()
	_, err = cl.Do(req, out)
	return g.mapErr(method, path, err)
}

var landingLimitText = regexp.MustCompile(`(?i)rate limit|abuse detection`)

func (c *StandaloneLanding) outcome(method, path string, a landingAnswer, hide landingSecret, err error) error {
	if err == nil {
		return nil
	}
	what := method + " " + path
	e := &landingError{status: a.status, raw: err, text: fmt.Sprintf("%s: forge answered %d: %s", what, a.status, hide.text(a.text))}
	for _, known := range []error{context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			e.cause = known
		}
	}
	switch code := a.status; {
	case code < 300: // no answer, or one that can't be read
		e.text = what + ": " + hide.text(err.Error())
	case code == http.StatusTooManyRequests,
		c.kind == ForgeGitHub && code == http.StatusForbidden && (a.header.Get("Retry-After") != "" ||
			a.header.Get("X-Ratelimit-Remaining") == "0" || landingLimitText.MatchString(a.text)):
		return StandaloneRateLimited{After: landingWait(c.kind, a.header, time.Now())}
	case code == http.StatusUnauthorized: // says nothing about this request: every one waits until the credential is mended
		e.text = fmt.Sprintf("%s: the forge did not accept the credential (401): %s", what, hide.text(a.text))
	case code == http.StatusRequestTimeout || code == 499: // a proxy says 499 when it was the one to give up
	case code < 400 && method != http.MethodGet && code != http.StatusTemporaryRedirect && code != http.StatusPermanentRedirect:
		// "look there" can also mean that it is done. Only these two ask for the same request again.
	case code < 500:
		e.kind = ErrStandaloneRefused
	}
	return e
}

// landingWait reads how long to wait. GitHub names the end of its hourly window in every answer. That is the time to wait for only when
// the window is used up; its other limits name no time, and then a minute is GitHub's own advice.
func landingWait(kind ForgeKind, h http.Header, now time.Time) time.Duration {
	number := func(v string) (float64, bool) { // a float64 holds the huge ones, too
		n, err := strconv.ParseFloat(v, 64)
		return n, (err == nil || errors.Is(err, strconv.ErrRange)) && !math.IsNaN(n)
	}
	wait, reset := landingPause.Seconds(), h.Get("Ratelimit-Reset")
	if kind == ForgeGitHub {
		reset = ""
		if h.Get("X-Ratelimit-Remaining") == "0" {
			reset = h.Get("X-Ratelimit-Reset")
		}
	}
	if n, ok := number(h.Get("Retry-After")); ok {
		wait = n
	} else if at, err := http.ParseTime(h.Get("Retry-After")); err == nil {
		wait = at.Sub(now).Seconds()
	} else if n, ok := number(reset); ok {
		wait = n - float64(now.UnixMilli())/1000
	}
	return time.Duration(min(max(wait, 1), landingPauseMax.Seconds()) * float64(time.Second))
}

func landingBranch(branch string) (string, error) {
	ref, err := ValidateRefPath("heads/" + branch)
	if err != nil {
		return "", fmt.Errorf("bad branch name %q", branch)
	}
	return strings.TrimPrefix(ref, "heads/"), nil
}

// Ref returns the commit of a branch, "" when it is absent.
func (c *StandaloneLanding) Ref(ctx context.Context, branch string) (string, error) {
	branch, err := landingBranch(branch)
	if err != nil {
		return "", err
	}
	var got struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
		Name   string `json:"name"`
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	path := "/repository/branches/" + url.PathEscape(branch)
	if c.kind == ForgeGitHub {
		path = "/git/ref/heads/" + strings.ReplaceAll(url.PathEscape(branch), "%2F", "/")
	}
	_, err = c.send(ctx, http.MethodGet, path, nil, nil, &got)
	if landingStatus(err) == http.StatusNotFound {
		if c.kind == ForgeGitLab { // it says what it didn't find: the branch, the project, or a repository that this account may not read
			if strings.Contains(err.Error(), "Branch Not Found") {
				return "", nil
			}
			return "", err
		}
		// GitHub gives the same answer for a repository that this credential can't see. Only a visible one proves the branch absent.
		var seen struct {
			Name string `json:"full_name"`
		}
		_, err = c.send(ctx, http.MethodGet, "", nil, nil, &seen)
		if err == nil && !strings.EqualFold(seen.Name, c.repo.Slug()) {
			return "", landingDoubt("branch %s isn't there, and the answer for the repository has another name or none", branch)
		}
		return "", err
	}
	if err != nil {
		return "", err
	}
	name, sha := got.Name, got.Commit.ID
	if c.kind == ForgeGitHub {
		name, sha = strings.TrimPrefix(got.Ref, "refs/heads/"), got.Object.SHA
	}
	if name != branch || !standaloneSHAPattern.MatchString(sha) {
		return "", landingDoubt("the answer for branch %s has another name or no commit", branch)
	}
	return sha, nil
}

// landingChange is a pull request or a merge request as its forge shows it.
type landingChange struct {
	State string `json:"state"`
	// GitHub
	Number int    `json:"number"`
	Body   string `json:"body"`
	Head   struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo struct {
			Name string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	// GitLab
	IID         int    `json:"iid"`
	Description string `json:"description"`
	SHA         string `json:"sha"`
	Source      string `json:"source_branch"`
	Target      string `json:"target_branch"`
	From        int64  `json:"source_project_id"`
	To          int64  `json:"target_project_id"`
	Draft       bool   `json:"draft"`
}

func (p landingChange) number() int    { return max(p.Number, p.IID) }
func (p landingChange) open() bool     { return gitlabState(p.State) == "open" }
func (p landingChange) branch() string { return p.Head.Ref + p.Source }
func (p landingChange) at() string     { return p.Head.SHA + p.SHA }
func (p landingChange) base() string   { return p.Base.Ref + p.Target }

func (c *StandaloneLanding) ownBranch(p landingChange) bool {
	if c.kind == ForgeGitLab {
		return p.From != 0 && p.From == p.To
	}
	return strings.EqualFold(p.Head.Repo.Name, c.repo.Slug())
}

func (c *StandaloneLanding) changes() string {
	if c.kind == ForgeGitLab {
		return "/merge_requests"
	}
	return "/pulls"
}

func (c *StandaloneLanding) change(n int) string { return c.changes() + "/" + strconv.Itoa(n) }

// landingList reads a list to its end, or until see has enough. A list that doesn't end is an error.
func landingList[T any](ctx context.Context, c *StandaloneLanding, path string, q url.Values, turned func(rows []T) error, see func(T) bool) error {
	for page := 1; page <= landingMaxPages; page++ {
		q.Set("per_page", strconv.Itoa(landingPage))
		q.Set("page", strconv.Itoa(page))
		var rows []T
		h, err := c.send(ctx, http.MethodGet, path, q, nil, &rows)
		if err != nil {
			return err
		}
		if rows == nil {
			return landingDoubt("GET %s: the answer is not a list", path)
		}
		if turned != nil {
			if err := turned(rows); err != nil {
				return err
			}
		}
		for _, r := range rows {
			if see(r) {
				return nil
			}
		}
		if len(rows) < landingPage && !HasNextPage(h) {
			return nil
		}
	}
	return landingDoubt("GET %s: %d entries or more", path, landingMaxPages*landingPage)
}

// find returns the change of a branch: an open one, before others one against main, else the newest. Zero when there is none.
func (c *StandaloneLanding) find(ctx context.Context, branch string) (best landingChange, err error) {
	if branch, err = landingBranch(branch); err != nil {
		return best, err
	}
	q := url.Values{"state": {"all"}}
	if c.kind == ForgeGitLab {
		q.Set("source_branch", branch)
	} else {
		q.Set("head", c.repo.Owner+":"+branch)
	}
	rank := func(p landingChange) int {
		switch {
		case p.open() && p.base() == landingBase:
			return 3
		case p.open():
			return 2
		}
		return 1
	}
	err = landingList(ctx, c, c.changes(), q, nil, func(p landingChange) bool {
		// The filter is only asked for: a forge ignores one that it doesn't understand.
		if p.branch() != branch || p.number() <= 0 || !c.ownBranch(p) {
			return false
		}
		if best.number() == 0 || cmp.Or(cmp.Compare(rank(p), rank(best)), cmp.Compare(p.number(), best.number())) > 0 {
			best = p
		}
		return false
	})
	return best, err
}

// FindPR returns the number of the change of a branch in any state, the open one first, else the newest. 0 when there is none.
func (c *StandaloneLanding) FindPR(ctx context.Context, branch string) (int, error) {
	p, err := c.find(ctx, branch)
	if err != nil {
		return 0, err
	}
	return p.number(), nil
}

// OpenPR opens a draft against main, or returns the number of the one that is open already. It neither scans the title and the body
// nor looks at who can see the repository: that is up to the caller.
func (c *StandaloneLanding) OpenPR(ctx context.Context, branch, title, body string) (int, error) {
	branch, err := landingBranch(branch)
	if err != nil {
		return 0, err
	}
	if c.kind == ForgeGitLab { // it opens one for a branch that isn't there, too
		if sha, err := c.Ref(ctx, branch); err != nil || sha == "" {
			return 0, cmp.Or(err, landingDoubt("GitLab doesn't show the branch %s: look again", branch))
		}
	}
	in := map[string]any{"title": title, "body": body, "head": branch, "base": landingBase, "draft": true}
	if c.kind == ForgeGitLab {
		in = map[string]any{"title": gitlabDraftTitle(title), "description": gitlabPlainText(body), "source_branch": branch, "target_branch": landingBase}
	}
	var got landingChange
	_, err = c.send(ctx, http.MethodPost, c.changes(), nil, in, &got)
	var failed *landingError
	switch errors.As(err, &failed); {
	case c.kind == ForgeGitHub && landingStatus(err) == http.StatusUnprocessableEntity && strings.Contains(failed.text, "already exists"),
		c.kind == ForgeGitLab && landingStatus(err) == http.StatusConflict:
		// Nothing was written for certain, so whatever the search says is the outcome.
		if got, err = c.find(ctx, branch); err != nil {
			return 0, err
		}
		if !got.open() || got.base() != landingBase {
			return 0, landingDoubt("a change of %s exists, but is not in the list", branch)
		}
		return got.number(), nil
	case c.kind == ForgeGitLab && failed != nil && gitlabIsTransientMissingSourceBranch(failed.raw):
		return 0, landingDoubt("GitLab doesn't show the branch %s yet: look again", branch)
	case err != nil:
		return 0, err
	case got.number() <= 0:
		return 0, landingDoubt("no number for the change of %s", branch)
	case c.kind == ForgeGitLab && !got.Draft:
		return 0, landingDoubt("merge request %d of %s was opened, but not as a draft", got.IID, branch)
	}
	return got.number(), nil
}

// gitlabDraftTitle marks a title the only way GitLab has, and cuts it to the length that GitLab takes.
func gitlabDraftTitle(title string) string {
	title = strings.TrimSpace(title)
	if _, already := gitlabStripDraftPrefix(title); !already {
		title = gitlabDraftPrefix + title
	}
	if r := []rune(title); len(r) > landingTitleMax {
		title = string(r[:landingTitleMax-3]) + "..."
	}
	return title
}

var landingLineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// gitlabPlainText keeps GitLab from reading a line of a text as a command, which it would run with the rights of the account.
// The backslash is not shown. GitLab takes a command only when its slash is the first character of a line, and skips nothing before it
// (lib/gitlab/quick_actions/extractor.rb). A carriage return ends a line too. A slash behind something that can't be seen is
// escaped as well, in case somebody takes that away on the way. Nothing may change a text after this.
func gitlabPlainText(s string) string {
	lines := strings.Split(landingLineEnds.Replace(s), "\n")
	for i, l := range lines {
		if rest := strings.TrimLeftFunc(l, landingUnseen); strings.HasPrefix(rest, "/") {
			lines[i] = l[:len(l)-len(rest)] + `\` + rest
		}
	}
	return strings.Join(lines, "\n")
}

// IsOpen reports whether a change is still open.
func (c *StandaloneLanding) IsOpen(ctx context.Context, n int) (bool, error) {
	p, err := c.read(ctx, n)
	return err == nil && p.open(), err
}

func (c *StandaloneLanding) read(ctx context.Context, n int) (p landingChange, err error) {
	if n <= 0 {
		return p, fmt.Errorf("bad change number %d", n)
	}
	if _, err = c.send(ctx, http.MethodGet, c.change(n), nil, nil, &p); err != nil {
		return p, err
	}
	if s := gitlabState(p.State); p.number() != n || s != "open" && s != "closed" {
		return p, landingDoubt("the answer for change %d has another number or an unknown state", n)
	}
	return p, nil
}

// ClosePR closes a change without merging it. Closing a closed one succeeds.
func (c *StandaloneLanding) ClosePR(ctx context.Context, n int) error {
	if n <= 0 {
		return fmt.Errorf("bad change number %d", n)
	}
	method, in := http.MethodPatch, map[string]string{"state": "closed"}
	if c.kind == ForgeGitLab {
		method, in = http.MethodPut, map[string]string{"state_event": "close"}
	}
	var got landingChange
	_, err := c.send(ctx, method, c.change(n), nil, in, &got)
	if errors.Is(err, ErrStandaloneRefused) {
		if open, look := c.IsOpen(ctx, n); look == nil && !open {
			return nil
		}
		return err
	}
	if err == nil && gitlabState(got.State) != "closed" { // GitLab answers 200 also when it left the state alone
		return landingDoubt("change %d is not closed after closing it", n)
	}
	return err
}

// OpenPRs lists every open change of the repository's own branches, or gives an error.
func (c *StandaloneLanding) OpenPRs(ctx context.Context) ([]StandaloneOpenPR, error) {
	q := url.Values{"state": {"open"}, "sort": {"created"}, "direction": {"asc"}}
	if c.kind == ForgeGitLab {
		q = url.Values{"state": {"opened"}, "order_by": {"created_at"}, "sort": {"asc"}}
	}
	all, seen, last, odd := []StandaloneOpenPR{}, 0, 0, false
	err := landingList(ctx, c, c.changes(), q, func(rows []landingChange) error {
		if seen > 0 { // also when this page is empty: then all that was on it may have moved up
			if err := c.stillAt(ctx, q, seen, last); err != nil {
				return err
			}
		}
		if seen += len(rows); len(rows) > 0 {
			last = rows[len(rows)-1].number()
		}
		return nil
	}, func(p landingChange) bool {
		odd = odd || p.number() <= 0
		if c.ownBranch(p) { // a stranger's fork must not speak for this repository
			all = append(all, StandaloneOpenPR{p.number(), p.Body + p.Description})
		}
		return false
	})
	if err == nil && odd {
		err = landingDoubt("the list of open changes has one without a number")
	}
	if err != nil {
		return nil, err
	}
	return all, nil
}

// stillAt makes sure that nothing fell between two pages. When a change on an earlier page is closed, all later ones move up by
// one, and the first of the next page is never shown. Then the last one of the page before is no longer in its place.
func (c *StandaloneLanding) stillAt(ctx context.Context, q url.Values, place, last int) error {
	one := url.Values{}
	for k, v := range q {
		one[k] = v
	}
	one.Set("per_page", "1")
	one.Set("page", strconv.Itoa(place))
	var rows []landingChange
	if _, err := c.send(ctx, http.MethodGet, c.changes(), one, nil, &rows); err != nil {
		return err
	}
	if len(rows) != 1 || rows[0].number() != last {
		return landingDoubt("the list of open changes moved while it was read: read it again")
	}
	return nil
}
