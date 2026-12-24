package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// What the trust gate says of an event. Nothing but an admitted one is ever queued.
const (
	admitted   = "ADMITTED"
	quarantine = "QUARANTINED"
	unchecked  = "COULD-NOT-CHECK"
)

// Why an event goes where it goes.
const (
	newIssue   = "new-issue"
	update     = "update"
	unreadable = "unreadable-placeholder-state"
	noTarget   = "no-scan-target"
	outside    = "scan-target-outside-write-boundary"
)

// Where it goes: the scan writes placeholders for all new issues at once, and a model chooses the exit of the rest.
const (
	scanning = "scan-carrier-pr"
	routing  = "routing"
)

const scanDir = "docs/streams/issue-loop"

type admission struct {
	event
	state, author, why string
	gone               bool // the forge has no such issue
	lane, kind         string
}

func open(repo string) (forge.Forge, error) {
	if !strings.Contains(repo, "/") {
		return nil, kit.Unverifiable("bad repo slug "+repo, nil)
	}
	role, _, err := cred.SessionRole("scanloop")
	if err != nil {
		return nil, kit.Unverifiable("cannot resolve the scanloop App role to read "+repo+
			" — the trust gate authenticates as a minted App token, never an ambient gh identity", err)
	}
	f, _, err := forge.Open(forge.RepoOf(repo), role)
	return f, err
}

func blesser() string {
	if login := kit.BlessAuthorityLogin(); login != "" {
		return login
	}
	return "the configured blessing authority"
}

// judge asks the forge who wrote the issue and, unless that is somebody trusted, whether it was blessed since.
func (a *admission) judge() string {
	a.state = unchecked
	f, err := open(a.repo)
	var issue *forge.Issue
	if err == nil {
		if issue, err = f.GetIssueTyped(forge.RepoOf(a.repo), a.number, forge.TargetIssue); err != nil {
			err = fmt.Errorf("cannot read the author of %s: %w", a.id(), err)
		}
	}
	if err == nil {
		a.author = issue.Author.Login
		if kit.TrustedAuthor(a.author) {
			a.state, a.why = admitted, "trusted author"
			return a.state
		}
	}
	var thread *forge.TrustPayload
	if err == nil {
		if thread, err = f.IssueTrustEvents(forge.RepoOf(a.repo), a.number); err != nil {
			err = fmt.Errorf("cannot read the thread of %s: %w", a.id(), err)
		}
	}
	switch {
	case err != nil:
		status := (*forge.APIError)(nil)
		a.gone = forge.NotFound(err) || errors.As(err, &status) && status.Status == http.StatusGone
		a.why = "trust read failed: " + err.Error()
	case !thread.Complete:
		a.state, a.why = quarantine, "untrusted author and the comment thread overflowed a single page — a blessing "+
			"cannot be read off a partial thread, so it fails closed to quarantine"
	case kit.Blessed(thread.BodyEdited, thread.Events):
		a.state, a.why = admitted, "blessed by "+blesser()+" and nothing untrusted has moved since"
	default:
		a.state, a.why = quarantine, "untrusted author with no standing blessing — visible and counted, never routed; "+
			"one comment from "+blesser()+" admits it"
	}
	return a.state
}

// admit puts the events through the trust gate, unless there is no forge to ask, and says where each goes. Those outside
// the scope come last.
func (r *report) admit(o *options, scope []string, ask bool) (all []admission, err error) {
	var strays []admission
	for _, e := range r.events {
		a := admission{event: e, state: unchecked, why: "no trust probe is wired — the author and the blessing are both unread. " +
			"An unread gate admits nothing; it also does not quarantine, because quarantine is a verdict about an item we looked at."}
		switch {
		case !slices.Contains(scope, e.repo):
			a.state = quarantine
			a.why = "outside the configured intake scan scope — a leftover baseline in the poller's state " +
				"dir can outlive the roster entry that created it; visible and counted, never routed"
			strays = append(strays, a)
			continue
		case ask:
			a.judge()
		}
		all = append(all, a)
	}
	if err := r.settle(all); err != nil {
		return nil, err
	}
	all = append(all, strays...)
	for i := range all {
		all[i].lane, all[i].kind = o.classify(all[i].event)
	}
	return all, nil
}

// settle records the events that need no judgment: the quarantined, and those of issues that are gone, unless the poll of
// their repository was degraded.
func (r *report) settle(all []admission) error {
	if r.retire == nil {
		return nil
	}
	degraded := map[string]bool{}
	for _, d := range r.degraded {
		if f := strings.Fields(d); len(f) > 0 {
			degraded[f[0]] = true
		}
	}
	var done []intakeObservation
	for _, a := range all {
		why := ""
		switch {
		case a.state == quarantine:
			why = quarantined
		case a.state == unchecked && a.gone && !degraded[a.repo]:
			why = gone
		default:
			continue
		}
		done = append(done, intakeObservation{a.id(), a.at.UTC(), why})
		r.retired = append(r.retired, a.id()+" "+why+" at "+a.at.UTC().Format(time.RFC3339))
	}
	if len(done) == 0 {
		return nil
	}
	return r.retire(done)
}

func (o *options) classify(e event) (lane, kind string) {
	switch {
	case e.seenBefore:
		return routing, update
	case o.target == "":
		return routing, noTarget
	case !kit.IsAllowedRepo(o.target):
		return routing, outside
	}
	entries, err := os.ReadDir(filepath.Join(o.root, filepath.FromSlash(scanDir)))
	if err != nil && !os.IsNotExist(err) {
		return routing, unreadable
	}
	for _, f := range entries {
		if !f.IsDir() && isPlaceholder(f.Name(), e.repo, e.number) {
			return routing, update
		}
	}
	return scanning, newIssue
}

// isPlaceholder compares without regard to case: a file system may.
func isPlaceholder(name, repo string, number int) bool {
	short := fmt.Sprintf("issue-%d.md", number)
	home := kit.EffectiveConfig().HomeRepo
	return strings.EqualFold(name, repo[strings.LastIndex(repo, "/")+1:]+"-"+short) ||
		home != "" && strings.EqualFold(repo, home) && strings.EqualFold(name, short)
}

func count(all []admission) string {
	n := map[string]int{}
	for _, a := range all {
		n[a.state]++
	}
	return fmt.Sprintf("%d admitted · %d quarantined · %d could-not-check", n[admitted], n[quarantine], n[unchecked])
}
