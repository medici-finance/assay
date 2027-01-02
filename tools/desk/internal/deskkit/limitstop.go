package deskkit

import (
	"cmp"
	"encoding/json"
	"errors"
	"sync"
)

// limitstop.go: after GitHub said that a limit is used up, a read of many items sends nothing more.
//
// Such a read has many ways on: the other half of a query, the rest of the groups, what one answer gave
// only in part, the accounts behind it, and the own read of each item. So the stop is not in any of
// them but where a request is sent. Whatever needs a request then gets the limit as its error, and is
// named with that reason; what the answers before it gave whole needs none, and stays.

// LimitStop remembers the limit that the reads of one run met. The zero value stops only what the same
// limit would meet again: queries and other reads have an hourly quota each, and a limit that is not
// certainly one of these is for both. With Any the first limit stops everything.
type LimitStop struct {
	Any bool

	mu                 sync.Mutex
	all, queries, rest error
}

// errNotSent marks the error of a request that was not sent.
type errNotSent struct{ error }

func (e errNotSent) Unwrap() error { return e.error }

func notSent(err error) bool {
	var not errNotSent
	return errors.As(err, &not)
}

// note keeps err if it says that a limit is used up.
func (s *LimitStop) note(path string, err error) {
	if s == nil || !ForgeLimitSpent(err) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.Any || !hourlyQuotaSpent(err):
		s.all = cmp.Or(s.all, err)
	case path == "/graphql":
		s.queries = cmp.Or(s.queries, err)
	default:
		s.rest = cmp.Or(s.rest, err)
	}
}

// refusal is the error for a request to path that is not to be sent, or nil.
func (s *LimitStop) refusal(method, path string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	met := s.rest
	if path == "/graphql" {
		met = s.queries
	}
	if met = cmp.Or(s.all, met); met == nil {
		return nil
	}
	return Unverifiable(ForgeLimitSpentText+", so "+method+" "+path+" was not sent", errNotSent{met})
}

// noteAnswer keeps a limit that stands among the errors of an answer with HTTP 200 to a query.
func (s *LimitStop) noteAnswer(path string, raw []byte) {
	if s == nil || path != "/graphql" {
		return
	}
	var a struct {
		Errors []struct{ Type, Message string }
	}
	if json.Unmarshal(raw, &a) != nil {
		return
	}
	for _, e := range a.Errors {
		if rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
			s.note(path, Unverifiable(ForgeLimitSpentText+": "+StripControl(e.Message), nil))
		}
	}
}

// StopAtLimit is f, whose reads send nothing that stop has met a limit for. Forges that share a stop
// must share a credential. Only GitHub's reads are stopped.
func StopAtLimit(f Forge, stop *LimitStop) Forge {
	switch v := f.(type) {
	case *GitHubForge:
		return v.stopping(stop)
	case *outboundForge:
		w := *v
		w.Forge = StopAtLimit(v.Forge, stop)
		return &w
	case *readOnlyForge:
		return &readOnlyForge{inner: StopAtLimit(v.inner, stop)}
	}
	return f
}

// stopping is g for one read of many items, with a stop if it has none yet.
func (g *GitHubForge) stopping(stop *LimitStop) *GitHubForge {
	if g.stop != nil {
		return g
	}
	_, _ = g.restClient() // so that the copies share it; an error comes again with the first request
	w := *g
	w.stop = stop
	return &w
}
