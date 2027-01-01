package main

// detail.go — the "detail fetch" build_item() makes for walk/html (assay-inbox.sh:543-567):
// one issue's body plus its comments, the input format.go's buildRendered() consumes.
//
// Body reads through the resolved Forge's GetIssue. Comments retain the legacy
// GitHub-only REST reader: its exhaustion loop has no page cap, whereas the typed
// comments operation has a cap. Retiring this reader would change its refusal
// semantics. Native body reads are observed; these raw comments remain an explicit
// performance coverage gap. Detail failures still discard body AND comments.
//
// `html` first asks readDetails (issuereads.go) for the details of all its items together, and
// comes here for those that a shared read did not give whole.
//
// testdata/spec.md records this as the scope this brief's port covers; a GitLab
// discussion-notes comments reader is a natural, separately-sized follow-up.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// fetchDetail is the package-var seam build_item's callers (walk.go) use — swapped in
// tests for a canned detail, so format.go's parity tests never need a network or a minted
// credential.
var fetchDetail = func(repo deskkit.ForgeRepo, number int, observers ...deskkit.RequestObserver) issueDetail {
	f, fr, ferr := forgeFor(repo.Slug(), observers...)
	if ferr != nil {
		return issueDetail{Unavailable: true}
	}
	// The inbox lists open ISSUES, so the detail read names that kind: on GitLab issue #N and
	// merge request !N coexist and the bare resolver refuses such a number (#6264).
	iss, ierr := f.GetIssueTyped(fr, number, deskkit.TargetIssue)
	if ierr != nil {
		return issueDetail{Unavailable: true}
	}
	cs, cerr := fetchComments(repo, number)
	if cerr != nil {
		// The oracle treats a FAILED detail fetch as fully unread (body AND comments), not
		// a body-only partial read — build_item() has one `detail` object, and a `gh issue
		// view` failure loses both fields at once. A comments-only failure here is kept to
		// that same all-or-nothing shape rather than inventing a body-only rendering the
		// oracle never produced.
		return issueDetail{Unavailable: true}
	}
	return issueDetail{Body: iss.Body, Comments: cs, Brief: deskkit.ReadDecisionBrief(f, fr, iss.Body)}
}

// fetchComments resolves this session's role/token exactly as forge.go's custody minter
// does, then walks the comments read GitHub-only (see file header for why).
func fetchComments(repo deskkit.ForgeRepo, number int) ([]comment, error) {
	role, _, rerr := sessionRoleFn("deskinbox")
	if rerr != nil {
		return nil, rerr
	}
	if res, kerr := deskkit.ForgeKindFor(repo); kerr == nil && res.Kind != deskkit.ForgeGitHub {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: deskinbox has no %s comment reader yet — %s resolves to the %s forge",
			res.Kind, repo.Slug(), res.Kind), nil)
	}
	tok, _, merr := mintTokenFn(role, repo.Slug())
	if merr != nil {
		return nil, merr
	}
	return listIssueComments(tok, repo, number)
}

// commentsRequestTimeout bounds one comments-page request, response body included. The
// forge answers an API request in seconds, so a page still open after 30s is stalled, not
// slow; without a bound one stalled connection hangs the whole inbox render indefinitely.
// The bound is per page, not per walk.
const commentsRequestTimeout = 30 * time.Second

// commentsTimeout is the deadline commentsClient applies. It is a var only so a test can
// shorten it; production code never changes it.
var commentsTimeout = commentsRequestTimeout

// commentsClient is the client every comments page goes through: the default transport,
// with an overall per-request deadline that http.DefaultClient does not carry.
func commentsClient() *http.Client {
	return &http.Client{Timeout: commentsTimeout}
}

// maxCommentPages bounds one comments walk: 100 pages of 100 is far beyond any real thread,
// and a forge that keeps answering full pages past it is refused, never walked forever. A var
// only so a test can lower it.
var maxCommentPages = 100

// listIssueComments walks GET /issues/{n}/comments to exhaustion.
func listIssueComments(token string, repo deskkit.ForgeRepo, number int) ([]comment, error) {
	var out []comment
	for page := 1; ; page++ {
		if page > maxCommentPages {
			return nil, deskkit.Unverifiable(fmt.Sprintf("GET issues/comments still has pages after %d — "+
				"refusing to read a partial thread as the whole one", maxCommentPages), nil)
		}
		var chunk []struct {
			User struct {
				Login string `json:"login"`
			} `json:"user"`
			Body string `json:"body"`
		}
		url := fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments?per_page=100&page=%d",
			deskkit.GitHubBaseURLOrDefault(forgeAPIBase), repo.Owner, repo.Name, number, page)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, deskkit.Unverifiable("cannot build comments request", err)
		}
		req.Header.Set("Authorization", "token "+token)
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, derr := commentsClient().Do(req)
		if derr != nil {
			return nil, deskkit.Unverifiable("GET issues/comments failed", derr)
		}
		raw, rerr := deskkit.ReadCappedForgeBody(resp.Body, "GET issues/comments")
		resp.Body.Close()
		if rerr != nil {
			// A body cut off mid-read (a stall past the deadline, a dropped connection) is
			// not a page: what arrived before the cut can be a complete-looking "[]".
			return nil, deskkit.Unverifiable("cannot read issues/comments response", rerr)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, deskkit.Unverifiable(fmt.Sprintf("GET issues/comments returned HTTP %d", resp.StatusCode), nil)
		}
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return nil, deskkit.Unverifiable("cannot parse issues/comments response", err)
		}
		for _, c := range chunk {
			out = append(out, comment{Author: ghLogin(c.User.Login), Body: c.Body})
		}
		if !deskkit.HasNextPage(resp.Header) && len(chunk) < 100 {
			break
		}
	}
	return out, nil
}

// ghLogin maps a REST `user.login` onto the login shape the oracle reads — the ONE boundary
// every comment author crosses on its way into format.go (#1797).
//
// The two wires spell a GitHub App's account differently: REST (this reader) reports
// `<slug>[bot]`, while `gh issue view --json comments` — the oracle's reader — reports the
// bare `<slug>`. format.go's desk-note selector is the oracle's literal regex
// (`desknoteAuthorRe`, `\[bot\]$|desk`) and its label prints the login verbatim, so feeding
// it the REST spelling made every App a "desk note" (the `\[bot\]$` arm, which never fires
// on gh's input) and rendered `<slug>[bot]` where the oracle renders `<slug>`. Normalising
// here, at the read, keeps both the selection and the label on the oracle's input shape
// without touching the oracle or the shared literal. A user account's login cannot contain
// `[`, so only an App's suffix is ever removed.
//
// tools/desk/cmd/deskinbox/loginshape_guard_test.go holds every `comment` construction in
// this package to this one function.
func ghLogin(restLogin string) string {
	return strings.TrimSuffix(restLogin, "[bot]")
}
