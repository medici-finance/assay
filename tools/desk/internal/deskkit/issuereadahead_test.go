package deskkit

import (
	"errors"
	"testing"

	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// Only the status, the header, the type of an error and the forge's own words are a limit: not a number
// or a repository name that looks like one, wherever it stands. The allowance of one interface is no word
// to wait with the other.
// regression: class issueboard-read-ahead
func TestForgeLimit(t *testing.T) {
	const (
		later = "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
		used  = "API rate limit exceeded for installation ID 1429."
	)
	refusal := func(status int, text string) error {
		return Unverifiable("cannot read", &ForgeAPIError{Status: status, Message: text, RateLimited: GhRateLimitSignature.MatchString(text)})
	}
	const id = "Something went wrong while executing your query. Please include `C3F2:1AB4:429A3E:51B2C1:6954` when reporting this issue."
	later403 := &ForgeAPIError{Status: 403, Message: "Forbidden", RetryAfter: true}
	for name, c := range map[string]struct {
		err       error
		hit, wait bool
	}{
		"none":                          {nil, false, false},
		"429, used up":                  {refusal(429, used), true, false},
		"403 with Retry-After":          {later403, true, true},
		"502 with Retry-After":          {&ForgeAPIError{Status: 502, RetryAfter: true}, false, false},
		"502 with 429 in its id":        {refusal(502, id), false, false},
		"403 with 429 in its id":        {refusal(403, "Resource not accessible by integration, request 0429A3E"), false, false},
		"404 of that name":              {refusal(404, "Could not find o/rate-limiter or o/rate_limited or o/too-many-requests"), false, false},
		"words in the body":             {&ForgeAPIError{Status: 403, Body: later}, true, true},
		"path of that name":             {&ForgeAPIError{Status: 404, Path: "/repos/o/rate-limiter/issues/429"}, false, false},
		"answer that names the place":   {Unverifiable("x", answerError{"NOT_FOUND", "Could not resolve to a Repository with the name 'o/rate-limiter'."}), false, false},
		"answer with an id":             {answerError{"", id}, false, false},
		"answer with a type alone":      {answerError{"RATE_LIMITED", "exceeded"}, true, true},
		"both limits at once":           {answerError{"", used + "; " + later}, true, true},
		"words without a type, used up": {Unverifiable("comments GraphQL error: "+used, nil), true, false},
		"words without a type, to wait": {Unverifiable("comments GraphQL error: "+later, nil), true, true},
		"429":                           {refusal(429, ""), true, true},
		"403 to wait":                   {refusal(403, later), true, true},
		"403, used up":                  {refusal(403, used), true, false},
		"403 for a scope":               {refusal(403, "Resource not accessible by integration"), false, false},
		"in an answer, to wait":         {Unverifiable("x", answerError{"", later}), true, true},
		"in an answer, used up":         {Unverifiable("x", answerError{"RATE_LIMITED", used}), true, false},
		"in an answer, of another kind": {Unverifiable("x", answerError{"NOT_FOUND", "Could not resolve to an Issue with the number of 429."}), false, false},
		"a repository of that name":     {Unverifiable("could-not-check: issue trust of o/rate-limiter#429: no answer", errors.New("x")), false, false},
	} {
		if hit, wait := forgeLimit(c.err); hit != c.hit || wait != c.wait {
			t.Errorf("%s: a limit %v, to wait %v, want %v and %v", name, hit, wait, c.hit, c.wait)
		}
		if got := ForgeLimitSpent(c.err); got != c.hit {
			t.Errorf("%s: spent %v, want %v", name, got, c.hit)
		}
	}
	for path, want := range map[string]bool{"/graphql": true, "/repos/o/r/issues/7": false} {
		if got := limitsQueries(&ForgeAPIError{Status: 403, Path: path, Message: used}); got != want {
			t.Errorf("an allowance used up at %s stops queries: %v, want %v", path, got, want)
		}
		if !limitsQueries(&ForgeAPIError{Status: 403, Path: path, Message: later}) {
			t.Errorf("a word to wait at %s does not stop queries", path)
		}
	}
	if ghReadClass(refusal(502, id)) != pager.Transient || ghReadClass(refusal(502, later)) != pager.Stop {
		t.Error("a 502 is asked again for less, unless it says to wait")
	}
}
