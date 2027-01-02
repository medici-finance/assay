package deskkit

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// answerError is an error that the forge gives in an answer with HTTP 200, as its GraphQL API does.
type answerError struct{ kind, text string }

func (e answerError) Error() string { return cmp.Or(e.text, e.kind) }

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

// limitOf gives the limit among errs, or nil. The word to wait goes before an allowance, wherever it
// stands: an answer can say both, and a caller that hears of the allowance alone reads on elsewhere.
func limitOf(errs ...error) (limit error) {
	for _, err := range errs {
		hit, wait := forgeLimit(err)
		if wait {
			return err
		}
		if hit && limit == nil {
			limit = err
		}
	}
	return limit
}

// ForgeSaysWait reports whether err is the forge's word to wait with every read, of whatever kind.
func ForgeSaysWait(err error) bool { _, wait := forgeLimit(err); return wait }

// graphQLLimit gives the limit that an answer with HTTP 200 has in any of its errors, or nil. Such an
// answer is refused as a whole, whatever its other errors are about.
func graphQLLimit(raw []byte) error {
	if !bytes.Contains(raw, []byte(`"errors"`)) {
		return nil
	}
	var a struct {
		Errors []struct{ Type, Message string }
	}
	_ = json.Unmarshal(raw, &a) // what does not parse is for the reader to say
	var errs []error
	for _, e := range a.Errors {
		errs = append(errs, answerError{e.Type, StripControl(e.Message)})
	}
	limit := limitOf(errs...)
	if limit == nil {
		return nil
	}
	return Unverifiable("could-not-check: the forge answers a query with a limit", limit)
}

// readLimits are the limits that the reads of one batch have met. Queries and other reads have an
// allowance each, and the word to wait is for all of them.
type readLimits struct{ wait, queries, rest error }

// note keeps the limits among errs.
func (l *readLimits) note(errs ...error) {
	for _, err := range errs {
		hit, wait := forgeLimit(err)
		switch {
		case wait:
			l.wait = cmp.Or(l.wait, err)
		case hit && limitsQueries(err):
			l.queries = cmp.Or(l.queries, err)
		case hit:
			l.rest = cmp.Or(l.rest, err)
		}
	}
}

// stops is the limit that an own read of this part would meet again, or nil.
func (l *readLimits) stops(part ItemKind) error {
	switch part {
	case ItemIssueComments, ItemChangeComments, ItemIssueTrust, ItemChangeTrust, ItemIssueStates, ItemIssueEdit, ItemChangeEdit:
		return l.stopsQueries()
	}
	return cmp.Or(l.wait, l.rest)
}

func (l *readLimits) stopsQueries() error { return cmp.Or(l.wait, l.queries) }

// limitsQueries reports whether err is a limit that a shared query would meet too: any but the
// allowance of the reads that are no queries.
func limitsQueries(err error) bool {
	hit, wait := forgeLimit(err)
	var ae *ForgeAPIError
	return wait || hit && (!errors.As(err, &ae) || ae.Path == "/graphql")
}
