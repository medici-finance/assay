package deskkit

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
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

// limitFirst puts the limits among the errors of a GraphQL answer before its other errors, the word to
// wait first of all. So a reader that looks at the first error alone hears of it, and each reader goes on
// making its own error of the answer, in its own words: callers know them. A limit that only the type of
// its error names gets that type into its message, which is all that most readers keep. Nothing else of
// the answer changes, and a reader that uses the part of an answer that it got still does.
func limitFirst(raw []byte) []byte {
	if !bytes.Contains(raw, []byte(`"errors"`)) {
		return raw
	}
	var answer map[string]json.RawMessage
	var errs []map[string]json.RawMessage
	if json.Unmarshal(raw, &answer) != nil || json.Unmarshal(answer["errors"], &errs) != nil {
		return raw // what does not parse is for the reader to say
	}
	rank := func(e map[string]json.RawMessage) int {
		hit, wait := forgeLimit(answerErrorOf(e))
		switch {
		case wait:
			return 0
		case hit:
			return 1
		}
		return 2
	}
	changed := !slices.IsSortedFunc(errs, func(a, b map[string]json.RawMessage) int { return rank(a) - rank(b) })
	slices.SortStableFunc(errs, func(a, b map[string]json.RawMessage) int { return rank(a) - rank(b) })
	for _, e := range errs {
		if was := answerErrorOf(e); was.limit() && !rateLimitText.MatchString(was.text) {
			e["message"], _ = json.Marshal(strings.TrimSpace(was.kind + " " + was.text))
			changed = true
		}
	}
	if !changed {
		return raw
	}
	var err error
	if answer["errors"], err = json.Marshal(errs); err != nil {
		return raw
	}
	out, err := json.Marshal(answer)
	if err != nil {
		return raw
	}
	return out
}

func answerErrorOf(e map[string]json.RawMessage) (out answerError) {
	_ = json.Unmarshal(e["type"], &out.kind)
	_ = json.Unmarshal(e["message"], &out.text)
	return out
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
