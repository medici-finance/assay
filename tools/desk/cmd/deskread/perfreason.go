package main

// perfreason.go — why a run read nothing, or only a part, as fixed words in the local performance
// record. The words are this list and nothing else: never a message, a repository or a number. A
// record holds them as phases named "reason:<word>" whose count is how many items it stood for, so
// `deskperf report` counts them without a new record shape.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"sync"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/perfrec"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	whyUsage      = "reason:usage"              // refused before any read: the command line or the CI gate
	whyStartup    = "reason:startup"            // the tool is not activated here, or its configuration is unreadable
	whyStopped    = "reason:stopped"            // the kill switch or a stop flag
	whyNoRole     = "reason:no-role"            // the session names no App role to read as
	whyNoForge    = "reason:no-forge"           // nothing says which forge serves the repository
	whyCredential = "reason:credential-refused" // the role's credential is not provisioned, or not in custody
	whyMint       = "reason:credential-failed"  // it is, and no token came of it
	whyNetwork    = "reason:network"            // no answer
	whyRateLimit  = "reason:rate-limit"
	whyDenied     = "reason:denied" // 401 or 403
	whyNotFound   = "reason:not-found"
	whyServer     = "reason:server" // 5xx
	whyIncomplete = "reason:incomplete"
	whyOther      = "reason:other"
)

// perfReasons is the roster, in the order they are recorded.
var perfReasons = []string{whyUsage, whyStartup, whyStopped, whyNoRole, whyNoForge, whyCredential, whyMint,
	whyNetwork, whyRateLimit, whyDenied, whyNotFound, whyServer, whyIncomplete, whyOther}

// because carries the reason of an error whose text no longer tells. It changes neither the text
// nor the exit code.
type because struct {
	error
	why string
}

func (b because) Unwrap() error { return b.error }

// reasons counts them for one run.
type reasons struct {
	mu sync.Mutex
	n  map[string]int
	// mint is why the last token lookup for a repository failed; the resolver keeps only its text.
	mint map[string]string
}

var runReasons = &reasons{}

func (r *reasons) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n, r.mint = map[string]int{}, map[string]string{}
}

func (r *reasons) note(why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n == nil {
		r.n = map[string]int{}
	}
	r.n[why]++
}

func (r *reasons) noteMint(repo string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mint == nil {
		r.mint = map[string]string{}
	}
	r.mint[repo] = whyNoToken(err)
}

// record writes them into the run's record. A run that failed and said nothing still gets one.
func (r *reasons) record(s *perfrec.Session, code int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.n) == 0 && code != deskkit.ExitOK {
		why := whyOther
		if deskkit.IsRefused(&deskkit.DeskError{Code: code}) {
			why = whyUsage
		}
		r.n = map[string]int{why: 1}
	}
	for _, why := range perfReasons {
		for range r.n[why] {
			s.Phase(why)()
		}
	}
}

// whyUnresolved is the reason ResolveForge gave no backend for repo.
func (r *reasons) whyUnresolved(repo deskkit.ForgeRepo) string {
	r.mu.Lock()
	why := r.mint[repo.Slug()]
	r.mu.Unlock()
	if why != "" {
		return why
	}
	if _, err := deskkit.ForgeKindFor(repo); err != nil {
		return whyNoForge
	}
	return whyCredential
}

// whyNoToken sorts a failed token lookup.
func whyNoToken(err error) string {
	why := whyMint
	for e := err; e != nil; e = errors.Unwrap(e) {
		if de, ok := e.(*deskkit.DeskError); ok {
			if deskkit.IsDisabled(de) {
				return whyStopped
			} else if deskkit.IsRefused(de) {
				why = whyCredential
			}
		}
	}
	if why == whyMint && isNetwork(err) {
		return whyNetwork
	}
	return why
}

func isNetwork(err error) bool {
	var ue *url.Error
	var ne net.Error
	return errors.As(err, &ue) || errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded)
}

// whyUnread sorts a failed read.
func whyUnread(err error) string {
	var b because
	var ae *deskkit.ForgeAPIError
	switch {
	case errors.As(err, &b):
		return b.why
	case deskkit.IsForgeRateLimited(err), deskkit.ForgeLimitSpent(err):
		return whyRateLimit
	case deskkit.ReadClassOf(err) == string(forgeread.ClassTruncated):
		return whyIncomplete
	case errors.As(err, &ae):
		switch {
		case ae.Status == http.StatusNotFound:
			return whyNotFound
		case ae.Status == http.StatusForbidden, ae.Status == http.StatusUnauthorized:
			return whyDenied
		case ae.Status >= 500:
			return whyServer
		}
	case isNetwork(err):
		return whyNetwork
	}
	return whyOther
}
