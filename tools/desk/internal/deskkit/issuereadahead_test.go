package deskkit

import (
	"errors"
	"testing"
)

// Only the forge's own words are a limit: not a number or a repository name that looks like one.
// regression: class issueboard-read-ahead
func TestForgeLimit(t *testing.T) {
	const (
		later = "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
		used  = "API rate limit exceeded for installation ID 1429."
	)
	refusal := func(status int, text string) error {
		return Unverifiable("cannot read", &ForgeAPIError{Status: status, Message: text, RateLimited: GhRateLimitSignature.MatchString(text)})
	}
	for name, c := range map[string]struct {
		err       error
		hit, wait bool
	}{
		"none":                          {nil, false, false},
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
	}
}
