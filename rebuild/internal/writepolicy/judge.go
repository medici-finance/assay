package writepolicy

import (
	"math"
	"slices"
)

type Decision int

const (
	Allowed Decision = iota
	ClaimFile
	HooksFile
	SharedWrite
	Held // it could not be judged, so it may not go ahead
)

// Why a call is held.
const (
	ManagedHold = "managed-admission-hold"
	Invalid     = "invalid-observation"
	Unsupported = "unsupported-profile-or-platform"
)

type Outcome struct {
	Decision    Decision
	Reason      string // of a held call
	Kind        string // of write that is refused
	Home        string // where the session may write
	SharedHomed bool
	// Near: a command in or about the shared checkout that nothing here objects to.
	Near bool
}

// Claims to the shared checkout. Only a human can make the first two; an agent's own counts for nothing.
const (
	NoClaim       = "none"
	EnvClaim      = "environment"
	SentinelClaim = "sentinel"
	AgentClaim    = "agent"
)

// Claim is what lets a session homed in the shared checkout write there. Times are nanoseconds.
type Claim struct {
	Source                      string
	Token                       string
	Directory                   bool
	ObservedAt, ModifiedAt, TTL int64
	Body                        func() (string, error)
}

// ProducerAPI names the version of the binding that a managed session shows.
const ProducerAPI = "writepolicy/v1"

type Binding struct{ Allocation, Generation, Repository, Owner, Session string }

// Admission asks for the managed reading: the session shows whom its place was given to, no claim from an environment
// counts, and whatever cannot be told is held rather than let through.
type Admission struct {
	Expected, Observed     Binding
	Validated              bool
	ProducerAPI            string
	ObservedAt, ValidUntil int64
}

func (a *Admission) covers(p *Policy, claim Claim) bool {
	b := a.Expected
	return a.Validated && a.ProducerAPI == ProducerAPI && b == a.Observed &&
		!slices.Contains([]string{b.Allocation, b.Generation, b.Repository, b.Owner, b.Session, p.Cwd, p.SharedRoot, p.ProjectDir, p.CwdTop}, "") &&
		a.ObservedAt > 0 && a.ValidUntil >= a.ObservedAt && claim.Source != AgentClaim && claim.Source != EnvClaim
}

// guessed notes that part of a command could not be followed. Only the managed reading minds.
func (p *Policy) guessed() { p.unknown = p.unknown || p.Managed != nil }

// Judge weighs a tool call. target is the file of an editing tool, or the command of Bash.
func (p *Policy) Judge(tool, target string, claim Claim) Outcome {
	hold := func(reason string) Outcome { return Outcome{Decision: Held, Reason: reason} }
	managed := p.Managed != nil
	switch {
	case managed && !p.Managed.covers(p, claim):
		return hold(ManagedHold)
	case !slices.Contains([]string{NoClaim, EnvClaim, SentinelClaim, AgentClaim}, claim.Source):
		return hold(Invalid)
	case !slices.Contains([]string{"Write", "Edit", "MultiEdit", "NotebookEdit", "Bash"}, tool):
		if managed {
			return hold(Unsupported)
		}
		return Outcome{}
	case target == "":
		if managed {
			return hold(ManagedHold)
		}
		return Outcome{}
	}
	p.unknown = false
	if managed && tool == "Bash" { // look at every write, also behind the one that would be refused
		p.findWrite(p.readShell(target), func(string) bool { return false }, false)
	}
	out := p.weigh(tool, target, claim)
	switch {
	case p.unknown && managed:
		return hold(ManagedHold)
	case p.unknown:
		return hold(Invalid)
	}
	return out
}

func (p *Policy) weigh(tool, target string, claim Claim) (out Outcome) {
	if out.Decision, out.Kind = p.checkHumanOnly(tool, target); out.Decision != Allowed {
		return out
	}
	if p.claimed(claim) && p.sharedHomed() {
		return Outcome{}
	}
	out.Decision, out.Kind, out.Near = p.checkShared(tool, target)
	if out.Decision == SharedWrite {
		out.Home, out.SharedHomed = p.home(), p.sharedHomed()
	}
	return out
}

func (p *Policy) claimed(c Claim) bool {
	if c.Source == EnvClaim {
		return c.Token != ""
	}
	if c.Source != SentinelClaim || c.Directory || c.TTL <= 0 || c.Body == nil {
		return false
	}
	age := c.ObservedAt - c.ModifiedAt
	if c.ObservedAt > c.ModifiedAt && age < 0 {
		age = math.MaxInt64
	}
	if age > c.TTL || p.Managed != nil && c.ModifiedAt > c.ObservedAt {
		return false
	}
	body, err := c.Body()
	return err == nil && p.claimCovers(body)
}
