package preflight

import (
	"context"
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/verifyctl/token"
)

const askOwners = "in CODEOWNERS give /docs/streams/ and CODEOWNERS itself an owner, and add a ruleset for main that requires a pull request with review from code owners"

// guarded are paths as the controller reads them. Whoever changes one decides what counts
// as proof.
var guarded = []string{"docs/streams/any/checks/01/1.yaml", "docs/streams/any/checks/01/delivery.yaml", "docs/streams/any/brief-01-any.md"}

// owners checks that somebody in particular has to approve a change to a check or a brief.
func (c *checker) owners(ctx context.Context, app *token.App, repo string) {
	cannot := func(err error) {
		c.unknown(askOwners+"; then run this again", "whether anyone has to approve a change to a check in %s: %v", repo, err)
	}
	t, err := app.Mint(ctx, repo, token.ReadSource)
	if token.Status(err) == http.StatusUnprocessableEntity {
		c.bad("install the App on it, and on every other repository its checks read", "the App cannot reach %s: %v", repo, err)
		return
	} else if err != nil {
		cannot(err)
		return
	}
	defer func() { c.revoke(ctx, app, t) }()

	var text, file string
	for _, at := range []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"} { // GitHub uses the first
		var got struct {
			Content string `json:"content"`
		}
		err := app.Do(ctx, http.MethodGet, "/repos/"+repo+"/contents/"+at+"?ref=main", t.Value, nil, &got)
		if token.Status(err) == http.StatusNotFound {
			continue
		} else if err != nil {
			cannot(err)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(got.Content, "\n", ""))
		if err != nil {
			cannot(err)
			return
		}
		text, file = string(raw), at
		break
	}
	if file == "" {
		c.bad(askOwners, "nobody in particular has to approve a change to a check in %s: it has no CODEOWNERS", repo)
		return
	}
	var broken struct {
		Errors []struct {
			Line int `json:"line"`
		} `json:"errors"`
	}
	if err := app.Do(ctx, http.MethodGet, "/repos/"+repo+"/codeowners/errors?ref=main", t.Value, nil, &broken); err != nil {
		cannot(err)
		return
	}
	if len(broken.Errors) > 0 {
		c.bad("correct it", "GitHub skips line %d of %s in %s", broken.Errors[0].Line, file, repo)
		return
	}
	for _, p := range append(append([]string{}, guarded...), file) {
		if !owned(text, p) {
			c.bad(askOwners, "nobody in particular has to approve a change to %s in %s: %s gives it no owner", strings.ReplaceAll(p, "any", "*"), repo, file)
			return
		}
	}

	var rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			Owners bool `json:"require_code_owner_review"`
		} `json:"parameters"`
	}
	if err := app.Do(ctx, http.MethodGet, "/repos/"+repo+"/rules/branches/main?per_page=100", t.Value, nil, &rules); err != nil {
		cannot(err)
		return
	}
	for _, r := range rules {
		if r.Type == "pull_request" && r.Parameters.Owners {
			c.ok("a change to a check or a brief in %s needs its code owner, except from those on the ruleset's bypass list", repo)
			return
		}
	}
	c.bad(askOwners+"; older branch protection cannot be seen from here, so use a ruleset", "nobody in particular has to approve a change to a check in %s: no ruleset for main requires review from code owners", repo)
}

// owned reports whether CODEOWNERS gives the path an owner. The last line that matches
// decides, and one without an owner takes the path out. A line without an owner for some
// of the guarded files counts for all of them.
func owned(codeowners, file string) bool {
	has := false
	for line := range strings.Lines(codeowners) {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) == 1 && strings.HasPrefix(file, "docs/streams/") && strings.Contains(f[0], "docs/streams/") {
			return false
		}
		if owns(f[0], file) {
			has = len(f) > 1
		}
	}
	return has
}

// owns reports whether a CODEOWNERS pattern covers a file. It has the rules of
// .gitignore, but no negation, and dir/* covers the files directly in dir only.
func owns(pattern, file string) bool {
	p := strings.TrimSuffix(pattern, "/")
	anchored := strings.Contains(p, "/")
	p = strings.TrimPrefix(p, "/")
	re := &strings.Builder{}
	re.WriteString("^")
	if !anchored {
		re.WriteString("(.*/)?")
	}
	for i := 0; i < len(p); {
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			re.WriteString("(.*/)?")
			i += 3
		case strings.HasPrefix(p[i:], "**"):
			re.WriteString(".*")
			i += 2
		case p[i] == '*':
			re.WriteString("[^/]*")
			i++
		case p[i] == '?':
			re.WriteString("[^/]")
			i++
		default:
			re.WriteString(regexp.QuoteMeta(p[i : i+1]))
			i++
		}
	}
	switch {
	case strings.HasSuffix(pattern, "/"):
		re.WriteString("/.*")
	case p == "*" || !strings.HasSuffix(p, "/*"):
		re.WriteString("(/.*)?")
	}
	ok, err := regexp.MatchString(re.String()+"$", file)
	return err == nil && ok
}
