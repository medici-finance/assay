// Package preflight checks, before any work is claimed, that a desk can do its role's work where it runs.
package preflight

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// State is what one check found.
type State string

const (
	Unknown       State = "could-not-check"
	Clean         State = "checked-clean"
	Failed        State = "checked-failed"
	NotApplicable State = "not-applicable"
)

func (s State) Passing() bool { return s == Clean || s == NotApplicable }

// Check names.
const (
	ColdMint       = "token-mint-cold"
	AppScopes      = "app-scopes-vs-duties"
	WriteTransport = "write-transport"
	CommitIdentity = "commit-identity"
	Siblings       = "sibling-checkouts"
	AmbientID      = "ambient-identity"
	RunWorld       = "run-prerequisites"
)

type Check struct {
	Name        string
	State       State
	Detail      string
	Remediation string
	Refs        string
	Notice      string // worth telling, but blocks nothing
}

type Report struct {
	Role   string
	Checks []Check
	World  *World // what the run may rely on, when it was asked for and is ready
}

func (r Report) Green() bool {
	for _, c := range r.Checks {
		if !c.State.Passing() {
			return false
		}
	}
	return len(r.Checks) > 0
}

// Summary is the whole report on one line.
func (r Report) Summary() string {
	green, verdict := 0, "RED"
	var blocking, skipped, notices strings.Builder
	for _, c := range r.Checks {
		b, arrow := &blocking, " → fix: "
		if c.State == NotApplicable {
			b, arrow = &skipped, " → confirm: "
		}
		if c.State == Clean {
			green++
		} else {
			fmt.Fprintf(b, " · %s=%s: %s%s%s", c.Name, c.State, c.Detail, arrow, c.Remediation)
			if c.Refs != "" {
				fmt.Fprintf(b, " [%s]", c.Refs)
			}
		}
		if c.Notice != "" {
			fmt.Fprintf(&notices, " · NOTICE %s: %s", c.Name, c.Notice)
		}
	}
	if r.Green() {
		verdict = "GREEN"
	}
	return kit.OneLine(fmt.Sprintf("preflight role=%s %s %d/%d checked-clean", r.Role, verdict, green, len(r.Checks)) +
		blocking.String() + skipped.String() + notices.String())
}

func (r Report) Err() error {
	if r.Green() {
		return nil
	}
	return kit.Unverifiable(r.Summary(), nil)
}

type Request struct {
	Role         string
	Root         string // whose queued briefs declare sibling checkouts
	Repo         string // the repository to act on, read from Remote when empty
	Dir          string // the worktree that lands, by default Root
	Remote       string // by default origin
	ClaimedBrief string
	World        *WorldSpec
}

// envelope is the request with its defaults and what the checks share.
type envelope struct {
	role, root, repo, dir, remote string
	gitlab                        bool
	tokenPath                     string // of the minted credential, "" without
}

func (req Request) Run() Report {
	e := envelope{role: strings.ToLower(strings.TrimSpace(req.Role)), root: or(req.Root, "."), remote: or(req.Remote, "origin"),
		repo: strings.TrimSpace(req.Repo)}
	if e.role == "" {
		return Report{Checks: []Check{{Name: ColdMint, State: Unknown, Detail: "no role given",
			Remediation: "call preflight with the desk role this session acts as (reviewer/verifier/worker/desk/issue-loop/intake-loop)"}}}
	}
	e.dir = orDot(or(req.Dir, e.root))
	if e.repo == "" {
		e.repo = repoOf(e.dir, e.remote)
	}
	res, err := forge.KindFor(forge.RepoOf(slashed(e.repo)))
	e.gitlab = err == nil && res.Kind == forge.KindGitLab

	mint := e.coldMint()
	scopes := e.appScopes()
	rep := Report{Role: e.role, Checks: []Check{mint, scopes, e.writeTransport(), e.commitIdentity(),
		e.siblings(req.ClaimedBrief), e.ambientIdentity()}}
	if req.World != nil {
		spec := *req.World
		spec.Root, spec.Repo, spec.Capability, spec.Base = e.root, e.repo, scopes, nil
		admitted := Admit(spec)
		rep.Checks = append(rep.Checks, admitted.Check())
		if admitted.Ready() {
			rep.World = &admitted.World
		}
	}
	return rep
}

// slashed drops what is not an owner/name, which then names no repository.
func slashed(repo string) string {
	if !strings.Contains(repo, "/") {
		return ""
	}
	return repo
}

func repoOf(dir, remote string) string {
	r, err := git.Open(dir)
	if err != nil {
		return ""
	}
	raw, err := forge.SlugURL(r, remote, false)
	if err != nil {
		return ""
	}
	slug, _ := forge.RemoteSlug(raw)
	return slug
}

// RepoAt names the repository of the checkout at dir by its origin, or "".
func RepoAt(dir string) string { return repoOf(orDot(dir), "origin") }

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

func orDot(s string) string {
	if strings.TrimSpace(s) == "" {
		return "."
	}
	return s
}
