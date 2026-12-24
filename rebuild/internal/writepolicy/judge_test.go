package writepolicy

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// places makes a shared checkout and a place of one's own.
func places(t *testing.T) (shared, own string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	shared, own = filepath.Join(dir, "shared"), filepath.Join(dir, "own")
	for _, d := range []string{filepath.Join(shared, ".claude", "worktrees", "w"), own} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return shared, own
}

func file(s string) func() (string, error) { return func() (string, error) { return s, nil } }

func TestJudge(t *testing.T) {
	shared, own := places(t)
	mark, hooks := filepath.Join(own, "claim"), filepath.Join(own, "hooks.yaml")
	now := time.Now().UnixNano()
	old := now - int64(2*time.Hour)
	fresh := Claim{Source: SentinelClaim, ObservedAt: now, ModifiedAt: now, TTL: int64(time.Hour), Body: file("")}
	with := func(change func(*Claim)) Claim { c := fresh; change(&c); return c }
	none := Claim{Source: NoClaim}
	for name, c := range map[string]struct {
		home, tool, target string
		claim              Claim
		want               Decision
		reason             string
	}{
		"own file":         {own, "Write", own + "/f", none, Allowed, ""},
		"shared file":      {own, "Write", shared + "/f", none, SharedWrite, ""},
		"worktree":         {own, "Write", shared + "/.claude/worktrees/w/f", none, Allowed, ""},
		"claim file":       {own, "Edit", mark, none, ClaimFile, ""},
		"hooks":            {own, "Bash", "echo > " + hooks, none, HooksFile, ""},
		"other tool":       {own, "Read", shared + "/f", none, Allowed, ""},
		"no target":        {own, "Write", "", none, Allowed, ""},
		"unknown variable": {own, "Bash", "rm $NOWHERE_AT_ALL/f", none, Allowed, ""},
		"unknown source":   {own, "Write", own + "/f", Claim{Source: "rumour"}, Held, Invalid},
		"env claim":        {shared, "Write", shared + "/f", Claim{Source: EnvClaim, Token: "1"}, Allowed, ""},
		"empty env claim":  {shared, "Write", shared + "/f", Claim{Source: EnvClaim}, SharedWrite, ""},
		"agent claim":      {shared, "Write", shared + "/f", Claim{Source: AgentClaim, Token: "1"}, SharedWrite, ""},
		"claimed":          {shared, "Write", shared + "/f", fresh, Allowed, ""},
		"claim, elsewhere": {own, "Write", shared + "/f", fresh, SharedWrite, ""},
		"claim, claim":     {shared, "Write", mark, fresh, ClaimFile, ""},
		"expired":          {shared, "Write", shared + "/f", with(func(c *Claim) { c.ModifiedAt = old }), SharedWrite, ""},
		"dated ahead":      {shared, "Write", shared + "/f", with(func(c *Claim) { c.ObservedAt = old }), Allowed, ""},
		"a directory":      {shared, "Write", shared + "/f", with(func(c *Claim) { c.Directory = true }), SharedWrite, ""},
		"no time to live":  {shared, "Write", shared + "/f", with(func(c *Claim) { c.TTL = 0 }), SharedWrite, ""},
		"for this one":     {shared, "Write", shared + "/f", with(func(c *Claim) { c.Body = file("# x\n" + shared) }), Allowed, ""},
		"for another":      {shared, "Write", shared + "/f", with(func(c *Claim) { c.Body = file(own) }), SharedWrite, ""},
		"unreadable": {shared, "Write", shared + "/f",
			with(func(c *Claim) { c.Body = func() (string, error) { return "", os.ErrPermission } }), SharedWrite, ""},
	} {
		p := Policy{SharedRoot: shared, ProjectDir: c.home, Cwd: c.home, CwdTop: c.home, Sentinel: mark, Hooks: hooks}
		if got := p.Judge(c.tool, c.target, c.claim); got.Decision != c.want || got.Reason != c.reason {
			t.Errorf("%s: %+v, want %v %q", name, got, c.want, c.reason)
		}
	}
}

func TestManagedHoldsWhatItCannotTell(t *testing.T) {
	shared, own := places(t)
	b := Binding{"a", "g", "r", "o", "s"}
	now := time.Now().UnixNano()
	ahead := Claim{Source: SentinelClaim, ObservedAt: now, ModifiedAt: now + 1, TTL: 100, Body: file("")}
	for name, c := range map[string]struct {
		change       func(*Policy)
		tool, target string
		claim        string
		want         Decision
		reason       string
	}{
		"admitted":          {nil, "Write", own + "/f", NoClaim, Allowed, ""},
		"shared":            {nil, "Write", shared + "/f", NoClaim, SharedWrite, ""},
		"no binding":        {func(p *Policy) { *p.Managed = Admission{} }, "Write", own + "/f", NoClaim, Held, ManagedHold},
		"other generation":  {func(p *Policy) { p.Managed.Observed.Generation = "h" }, "Write", own + "/f", NoClaim, Held, ManagedHold},
		"not validated":     {func(p *Policy) { p.Managed.Validated = false }, "Write", own + "/f", NoClaim, Held, ManagedHold},
		"stale":             {func(p *Policy) { p.Managed.ValidUntil = 99 }, "Write", own + "/f", NoClaim, Held, ManagedHold},
		"other producer":    {func(p *Policy) { p.Managed.ProducerAPI = "x" }, "Write", own + "/f", NoClaim, Held, ManagedHold},
		"no cwd":            {func(p *Policy) { p.Cwd = "" }, "Write", own + "/f", NoClaim, Held, ManagedHold},
		"no checkout":       {func(p *Policy) { p.CwdTop = "" }, "Write", own + "/f", NoClaim, Held, ManagedHold},
		"no target":         {nil, "Write", "", NoClaim, Held, ManagedHold},
		"agent's claim":     {nil, "Write", own + "/f", AgentClaim, Held, ManagedHold},
		"environment":       {nil, "Write", own + "/f", EnvClaim, Held, ManagedHold},
		"other tool":        {nil, "Read", own + "/f", NoClaim, Held, Unsupported},
		"unknown variable":  {nil, "Bash", "rm $NOWHERE_AT_ALL/f", NoClaim, Held, ManagedHold},
		"unknown, refused":  {nil, "Bash", "echo > " + shared + "/f; rm $NOWHERE_AT_ALL/f", NoClaim, Held, ManagedHold},
		"unknown directory": {nil, "Bash", "cd $NOWHERE_AT_ALL && echo > f", NoClaim, Held, ManagedHold},
		"no operand":        {nil, "Bash", "tee", NoClaim, Held, ManagedHold},
		"known command":     {nil, "Bash", "echo > " + own + "/f", NoClaim, Allowed, ""},
		"claim dated ahead": {func(p *Policy) { p.ProjectDir, p.Cwd, p.CwdTop = shared, shared, shared }, "Write", shared + "/f", SentinelClaim, SharedWrite, ""},
	} {
		p := Policy{SharedRoot: shared, ProjectDir: own, Cwd: own, CwdTop: own,
			Managed: &Admission{Expected: b, Observed: b, Validated: true, ProducerAPI: ProducerAPI, ObservedAt: 100, ValidUntil: 200}}
		if c.change != nil {
			c.change(&p)
		}
		claim := ahead
		claim.Source = c.claim
		if got := p.Judge(c.tool, c.target, claim); got.Decision != c.want || got.Reason != c.reason {
			t.Errorf("%s: %+v, want %v %q", name, got, c.want, c.reason)
		}
	}
}

func TestFoldWindows(t *testing.T) {
	for in, want := range map[string]string{
		`c:/Shared/log`:             `C:\SHARED\LOG`,
		`//?/c:/shared`:             `C:\SHARED`,
		`//?/UNC/Server/Share/file`: `\\SERVER\SHARE\FILE`,
		`//server/share`:            `\\SERVER\SHARE`,
		`//?/Volume{1}/x`:           `\\?\VOLUME{1}\X`,
	} {
		if got := foldWindows(in); got != want {
			t.Errorf("foldWindows(%q) = %q, want %q", in, got, want)
		}
	}
}
