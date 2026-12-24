package perfrec

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Profile is how much a caller lets a record say: "tool" names only the tool, "workflow" also the work.
type Profile string

const (
	ProfileTool     Profile = "tool"
	ProfileWorkflow Profile = "workflow"
)

type Coverage string

const (
	CoverageMeasured    Coverage = "measured"
	CoverageMissing     Coverage = "missing"
	CoverageInvalid     Coverage = "invalid"
	CoverageUnsupported Coverage = "unsupported"
	CoverageUnknown     Coverage = "unknown"
	CoverageFailed      Coverage = "failed"
	CoverageEstimated   Coverage = "estimated"
)

type ContextField string

const FieldWork ContextField = "work"

// identityFields are the single-valued attribution fields, each with its environment variable and its rule.
var identityFields = []struct {
	name  ContextField
	env   string
	valid func(string) bool
	at    func(*Attribution) *string
	input func(*ContextInput) Value
}{
	{"sessionId", "ASSAY_PERF_SESSION_ID", IDValid,
		func(a *Attribution) *string { return &a.SessionID }, func(i *ContextInput) Value { return i.SessionID }},
	{"agentId", "ASSAY_PERF_AGENT_ID", IDValid,
		func(a *Attribution) *string { return &a.AgentID }, func(i *ContextInput) Value { return i.AgentID }},
	{"parentAgentId", "ASSAY_PERF_PARENT_AGENT_ID", IDValid,
		func(a *Attribution) *string { return &a.ParentAgentID }, func(i *ContextInput) Value { return i.ParentAgentID }},
	{"parentInvocationId", "ASSAY_PERF_PARENT_INVOCATION_ID", IDValid,
		func(a *Attribution) *string { return &a.ParentInvocationID }, func(i *ContextInput) Value { return i.ParentInvocationID }},
	{"deskRole", "DESK_LOOP", deskRoleValid,
		func(a *Attribution) *string { return &a.DeskRole }, func(i *ContextInput) Value { return i.DeskRole }},
	{"role", "ASSAY_PERF_ROLE", roleValid,
		func(a *Attribution) *string { return &a.Role }, func(i *ContextInput) Value { return i.Role }},
}

// Value is a setting that may have been given explicitly, which then hides the environment.
type Value struct {
	Value   string
	Present bool
}

type ContextInput struct {
	Profile, SessionID, AgentID, ParentAgentID, ParentInvocationID, DeskRole, Role Value

	Work        []string
	WorkPresent bool
	LookupEnv   func(string) (string, bool)
}

type WorkRef struct {
	Kind      string `json:"kind"`
	Forge     string `json:"forge,omitempty"`
	Instance  string `json:"instance,omitempty"`
	Repo      string `json:"repo"`
	Brief     string `json:"brief,omitempty"`
	BriefUUID string `json:"briefUuid,omitempty"`
	Issue     int64  `json:"issue,omitempty"`
	Primary   bool   `json:"primary,omitempty"`
}

const (
	maxWork      = 8
	maxWorkBytes = 4096
)

type Attribution struct {
	InvocationID       string                    `json:"invocationId"`
	SessionID          string                    `json:"sessionId,omitempty"`
	AgentID            string                    `json:"agentId,omitempty"`
	ParentAgentID      string                    `json:"parentAgentId,omitempty"`
	ParentInvocationID string                    `json:"parentInvocationId,omitempty"`
	DeskRole           string                    `json:"deskRole,omitempty"`
	Role               string                    `json:"role,omitempty"`
	Work               []WorkRef                 `json:"work,omitempty"`
	Coverage           map[ContextField]Coverage `json:"coverage"`
}

// Context is the attribution one invocation selected; the zero Context selected none.
type Context struct {
	profile Profile
	data    Attribution
	invalid bool
}

func (c Context) Profile() Profile     { return c.profile }
func (c Context) InvocationID() string { return c.data.InvocationID }
func (c Context) InvalidProfile() bool { return c.invalid }

func (c Context) Data() Attribution {
	d := c.data
	d.Work = slices.Clone(d.Work)
	d.Coverage = maps.Clone(d.Coverage)
	return d
}

func NewID() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func IDValid(s string) bool { return InstallIDPattern.MatchString(s) }

func roleValid(s string) bool {
	return in(s, "coordinate", "implement", "review", "verify", "triage", "investigate", "other")
}

func deskRoleValid(s string) bool {
	return in(s, "the-desk", "worker-desk", "review-desk", "verify-desk", "intake-desk", "pr-review-desk")
}

var (
	repoRE  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}/[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`)
	hostRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,251}[a-z0-9]$`)
	briefRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}:[a-z][a-z0-9-]{0,39}:[a-z][a-z0-9-]{0,39}:[1-9][0-9]{0,8}$`)
	uuidRE  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func validWork(ws []WorkRef) bool {
	primaries, seen := 0, map[WorkRef]bool{}
	for _, w := range ws {
		if w.Primary {
			primaries++
		}
		w.Primary = false
		if !repoRE.MatchString(w.Repo) || strings.Contains(w.Repo, "..") || seen[w] {
			return false
		}
		seen[w] = true
		switch w.Kind {
		case "brief":
			if !briefRE.MatchString(w.Brief) || w.Issue != 0 || w.Forge != "" || w.Instance != "" ||
				w.BriefUUID != "" && !uuidRE.MatchString(w.BriefUUID) {
				return false
			}
		case "issue":
			if !in(w.Forge, "github", "gitlab") || !hostRE.MatchString(w.Instance) || strings.Contains(w.Instance, "..") ||
				w.Issue < 1 || w.Issue > 2147483647 || w.Brief != "" || w.BriefUUID != "" {
				return false
			}
		default:
			return false
		}
	}
	return len(ws) <= maxWork && primaries <= 1
}

// ResolveContext reads the attribution from explicit inputs first and the environment second. A bad value is
// recorded as invalid coverage: it never fails the command being measured.
func ResolveContext(input ContextInput) Context {
	lookup := input.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	get := func(v Value, key string) string {
		if v.Present {
			return v.Value
		}
		s, _ := lookup(key)
		return s
	}
	selected := Profile(get(input.Profile, "ASSAY_PERF_PROFILE"))
	if in(selected, "", "off") {
		return Context{}
	}
	if !in(selected, ProfileTool, ProfileWorkflow) {
		return Context{invalid: true}
	}
	if on, _ := lookup(EnvVar); on != "1" {
		return Context{}
	}
	id, err := NewID()
	if err != nil {
		return Context{}
	}
	c := Context{profile: selected, data: Attribution{InvocationID: id}}
	if selected == ProfileTool {
		c.data.Coverage = uniformCoverage(CoverageUnsupported)
		return c
	}
	c.data.Coverage = uniformCoverage(CoverageMissing)
	for _, f := range identityFields {
		if s := get(f.input(&input), f.env); f.valid(s) {
			*f.at(&c.data), c.data.Coverage[f.name] = s, CoverageMeasured
		} else if s != "" {
			c.data.Coverage[f.name] = CoverageInvalid
		}
	}
	envWork, _ := lookup("ASSAY_PERF_WORK")
	ws, ok := parseWork(input, envWork)
	switch {
	case !ok || !validWork(ws):
		c.data.Coverage[FieldWork] = CoverageInvalid
	case len(ws) > 0:
		c.data.Work, c.data.Coverage[FieldWork] = ws, CoverageMeasured
	}
	return c
}

func parseWork(input ContextInput, env string) (ws []WorkRef, ok bool) {
	if !input.WorkPresent {
		return ws, env == "" || len(env) <= maxWorkBytes && strictJSON([]byte(env), &ws) && ws != nil
	}
	if len(input.Work) == 1 && input.Work[0] == "" {
		return nil, true
	}
	if len(input.Work) > maxWork || len(strings.Join(input.Work, "")) > maxWorkBytes {
		return nil, false
	}
	for _, raw := range input.Work {
		var w WorkRef
		if !strictJSON([]byte(raw), &w) {
			return nil, false
		}
		ws = append(ws, w)
	}
	return ws, true
}

func uniformCoverage(c Coverage) map[ContextField]Coverage {
	m := map[ContextField]Coverage{FieldWork: c}
	for _, f := range identityFields {
		m[f.name] = c
	}
	return m
}

func validAttribution(p Profile, d Attribution) bool {
	if !IDValid(d.InvocationID) || len(d.Coverage) != len(identityFields)+1 {
		return false
	}
	allowed := []Coverage{CoverageMeasured, CoverageMissing, CoverageInvalid, CoverageUnsupported}
	if p == ProfileTool {
		allowed = []Coverage{CoverageUnsupported}
	} else if p != ProfileWorkflow {
		return false
	}
	for _, f := range identityFields {
		s, cov := *f.at(&d), d.Coverage[f.name]
		if !in(cov, allowed...) || s != "" && !f.valid(s) || (s != "") != (cov == CoverageMeasured) {
			return false
		}
	}
	cov := d.Coverage[FieldWork]
	return in(cov, allowed...) && validWork(d.Work) && (len(d.Work) > 0) == (cov == CoverageMeasured)
}

// ChildContext is the context of an agent this invocation launches: a new session, or the one being resumed.
func ChildContext(parent Context, role string, work []WorkRef, resume *Attribution) Context {
	if parent.profile == "" {
		return Context{}
	}
	var session, agent string
	if resume != nil && IDValid(resume.SessionID) && IDValid(resume.AgentID) {
		session, agent = resume.SessionID, resume.AgentID
	} else {
		session, _ = NewID()
		agent, _ = NewID()
	}
	set := func(s string) Value { return Value{s, true} }
	input := ContextInput{Profile: set(string(parent.profile)), SessionID: set(session), AgentID: set(agent),
		ParentAgentID: set(parent.data.AgentID), ParentInvocationID: set(parent.data.InvocationID),
		DeskRole: set(parent.data.DeskRole), Role: set(role), WorkPresent: true,
		LookupEnv: func(k string) (string, bool) { return "1", k == EnvVar }}
	for _, w := range work {
		b, _ := json.Marshal(w)
		input.Work = append(input.Work, string(b))
	}
	return ResolveContext(input)
}

// ContextEnv replaces the attribution variables in base with those of c. A tool this process runs directly gets
// this invocation as its parent; an agent keeps the parent already in c.
func ContextEnv(base []string, c Context, toolChild bool) []string {
	names := []string{"ASSAY_PERF_PROFILE", "ASSAY_PERF_WORK"}
	for _, f := range identityFields {
		if f.env != "DESK_LOOP" {
			names = append(names, f.env)
		}
	}
	out := make([]string, 0, len(base)+len(names))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if runtime.GOOS == "windows" {
			k = strings.ToUpper(k)
		}
		if !slices.Contains(names, k) {
			out = append(out, kv)
		}
	}
	if c.profile == "" {
		return out
	}
	out = append(out, "ASSAY_PERF_PROFILE="+string(c.profile))
	if c.profile != ProfileWorkflow {
		return out
	}
	d := c.data
	if toolChild {
		d.ParentInvocationID = d.InvocationID
	}
	for _, f := range identityFields {
		if f.env != "DESK_LOOP" {
			out = append(out, f.env+"="+*f.at(&d))
		}
	}
	work := []byte("[]")
	if d.Work != nil {
		work, _ = json.Marshal(d.Work)
	}
	return append(out, "ASSAY_PERF_WORK="+string(work))
}
