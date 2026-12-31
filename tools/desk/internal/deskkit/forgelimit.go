package deskkit

import (
	"errors"
	"net/http"
	"strings"
)

// answerError is an error that the forge gives in an answer with HTTP 200, as its GraphQL API does.
type answerError struct{ kind, text string }

func (e answerError) Error() string { return e.text }

func (e answerError) limit() bool {
	return rateLimitText.MatchString(e.kind) || rateLimitText.MatchString(e.text)
}

var (
	// allowanceText is the forge's word for an hourly allowance that is used up. Queries and other
	// reads have one each. Every other limit is the word to wait with all of them.
	allowanceText = lazyRegexp(`(?i)\bAPI rate limit (?:already )?exceeded`)
	waitText      = lazyRegexp(`(?i)\bsecondary rate limit|\babuse detection`)
)

// forgeLimit reports whether err is a refusal by one of the forge's limits, and whether it is the word
// to wait with everything. The status, the Retry-After of a 403, the type of an error and the forge's
// own words decide. IsForgeRateLimited is not asked: it also takes the digits 429 in a request id.
func forgeLimit(err error) (hit, wait bool) {
	if err == nil {
		return false, false
	}
	var in answerError
	var ae *ForgeAPIError
	text := err.Error() // some reads keep only the words of an error in an answer
	switch {
	case errors.As(err, &in):
		hit, text = in.limit(), in.text
	case errors.As(err, &ae):
		text = strings.TrimSpace(ae.Message + "\n" + ae.Body)
		hit = ae.Status == http.StatusTooManyRequests || ae.Status == http.StatusForbidden && ae.RetryAfter || rateLimitText.MatchString(text)
	default:
		hit = rateLimitText.MatchString(text)
	}
	return hit, hit && (!allowanceText.MatchString(text) || waitText.MatchString(text))
}

// limitsQueries reports whether err is a limit that a shared query would meet too: any but the
// allowance of the reads that are no queries.
func limitsQueries(err error) bool {
	hit, wait := forgeLimit(err)
	var ae *ForgeAPIError
	return wait || hit && (!errors.As(err, &ae) || ae.Path == "/graphql")
}
