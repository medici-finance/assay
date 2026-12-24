package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// sandboxes by the name a caller gives, older names included.
var sandboxes = map[string]func(c *Call) runner.Sandbox{
	"":                func(*Call) runner.Sandbox { return runner.Netns{} },
	"netns":           func(*Call) runner.Sandbox { return runner.Netns{} },
	"unshare":         func(*Call) runner.Sandbox { return runner.Netns{} },
	"container-netns": func(c *Call) runner.Sandbox { return runner.Sealed{Image: c.Image} },
	"sealed":          func(c *Call) runner.Sandbox { return runner.Sealed{Image: c.Image} },
	"container": func(c *Call) runner.Sandbox {
		return runner.Container{Tool: cmp.Or(c.env("ASSAY_CONTAINER_TOOL"), "docker"), Image: c.Image}
	},
	"none": func(*Call) runner.Sandbox { return runner.None{} },
}

// run carries out a brief's checks at a commit and records what happened.
func run(c *Call) int {
	box, ok := sandboxes[c.Lane]
	if !ok {
		return c.fail("there is no sandbox %q; use netns, container, sealed or none", c.Lane)
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.runBrief(t)
	if err != nil {
		return c.fail("%v", err)
	}
	if c.Check {
		return c.covered(b)
	}
	head, err := c.git(t.Root, "rev-parse", cmp.Or(c.Rev, "HEAD")+"^{commit}")
	if err != nil {
		return c.fail("%v", err)
	}
	if c.set["runner"] || c.set["actor"] {
		return c.fail("who runs the checks is read from the forge token, never from a flag")
	}
	by := c.self(t)
	if c.set["for"] {
		if by.For, ok = principal(t.Config, c.Text["for"]); !ok {
			return c.fail("--for %q is nobody in the roster", c.Text["for"])
		}
	}
	req := runner.Request{Brief: b.ID, Checks: b.Checks, Commit: strings.TrimSpace(head), By: by, Model: c.env("ASSAY_MODEL"), Tier: c.env("ASSAY_TIER")}
	req.Only = strings.FieldsFunc(c.Only, func(r rune) bool { return r == ',' || r == ' ' })
	if req.Delivery = c.Delivery; req.Delivery == "" {
		if d := gate.DeliveredBy(t, b.ID); d != nil {
			req.Delivery = d.Hash
		}
	}
	for _, x := range b.Checks {
		if gate.FailsFirst(b, x) && x.Class != "human" && (len(req.Only) == 0 || slices.Contains(req.Only, x.ID)) {
			req.Base = append(req.Base, x.ID)
		}
	}
	if _, err := c.git(t.Root, "merge-base", "--is-ancestor", req.Delivery+"^1", req.Commit); len(req.Base) > 0 && c.Delivery == "" && err != nil {
		const missing = "no record says which commit delivered %s, so nothing can show that its checks fail without the work; run reconcile --apply first, or pass --delivering-commit"
		if c.FailFirst {
			return c.fail(missing, b.ID)
		}
		c.note(missing, b.ID)
		req.Base = nil
	}
	c.forewarn(t, b, by, req.Tier)
	req.At = map[string]string{}
	for _, v := range c.Beside {
		name, commit, ok := fact.ParseRepo(v)
		if !ok || commit == "" {
			return c.fail("--beside %q is not name@<full commit>", v)
		}
		req.At[name] = commit
	}
	r := c.runner(t.Root, box(c), c.watch)
	r.Name, r.Beside = neighbours(t)
	for _, s := range unstated(t, b.Checks) {
		c.note("%s", s)
	}
	if !c.CI {
		for _, class := range []string{"host", "service", "cluster"} {
			r.Lanes[class] = runner.Lane{Sandbox: runner.None{}, Target: c.env("ASSAY_" + strings.ToUpper(class) + "_TARGET")}
		}
	}
	e, err := r.Run(c.Ctx, req)
	if err != nil {
		return c.fail("%v", err)
	}
	if !c.DryRun {
		files, err := c.record(t, []fact.Event{e})
		if err != nil {
			return c.fail("%v", err)
		}
		c.say("record: %s", paths(files))
	}
	c.say("VERIFY: %s", strings.ToUpper(e.Run.Verdict.String()))
	switch e.Run.Verdict {
	case fact.Pass:
		return Yes
	case fact.Fail:
		return No
	}
	return Unchecked
}

// forewarn says before the checks run what would keep their record from counting.
func (c *Call) forewarn(t *tree.Tree, b *tree.Brief, by fact.Actor, tier string) {
	person := by.Kind == "human" && slices.ContainsFunc(slices.Collect(maps.Values(t.Config.Humans)), func(a fact.Actor) bool { return a.UID == by.UID })
	if gate.NeedsStrong(b) && tier != "strong" && !person {
		c.note("%s needs a strong runner, and ASSAY_TIER says %q; if this is one, set ASSAY_TIER=strong", b.ID, tier)
	}
	if by.UID == 0 {
		return
	}
	const set = "set it before you commit the record: git config user.email '%d+%s@users.noreply.<forge host>'"
	switch git := c.actor(t, ""); {
	case git.UID == 0:
		c.note("git's author address names no forge account, so the record would not count; "+set, by.UID, by.Login)
	case git.UID != by.UID:
		c.note("the token is %s's and git would commit as %s, so the record would not count; "+set, by.Login, git.Login, by.UID, by.Login)
	}
}

// self is who runs the checks: the account the forge says the token in use belongs to. The gate asks
// whether the runner wrote the work, so a name from a flag, a variable or git's settings will not do.
func (c *Call) self(t *tree.Tree) fact.Actor {
	remote, err := c.git(t.Root, "config", "--get", "remote.origin.url")
	if err == nil {
		var me fact.Actor
		if me, err = forge.Self(c.Ctx, c.Web, remote, c.env); err == nil {
			for _, a := range t.Config.Bots {
				if a.UID == me.UID {
					return a
				}
			}
			return me
		}
	}
	c.note("who ran this is unknown, so it does not count as an independent verification: %v", err)
	return fact.Actor{Kind: "unknown"}
}

// principal finds the person a run was made for, by the name or the login the roster has. It is a
// note about the run and gives nobody any authority.
func principal(cfg *tree.Config, name string) (string, bool) {
	if cfg.Bad {
		return "", false
	}
	for _, short := range slices.Sorted(maps.Keys(cfg.Humans)) {
		for _, known := range []string{short, cfg.Humans[short].Login} {
			if known != "" && strings.EqualFold(known, strings.TrimSpace(name)) {
				return known, true
			}
		}
	}
	return "", false
}

var issueName = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._][A-Za-z0-9._-]*)#([1-9][0-9]{0,8})$`)

// rowRead answers a check that asks whether somebody commented. It prints who and when and never
// the text, and prints nothing unless every issue was read: a check that tests for any output
// would take half an answer for a yes.
func rowRead(c *Call) int {
	if len(c.Args) != 1 || c.Args[0] != "comments" || len(c.Many["issue"]) == 0 {
		return c.fail("usage: statusgen rowread comments --issue owner/name#N [--issue ...] [--body-contains TEXT]")
	}
	type match struct {
		Repo        string `json:"repo"`
		Number      int    `json:"number"`
		AuthorLogin string `json:"authorLogin"`
		CreatedAt   string `json:"createdAt"`
	}
	found := []match{}
	for _, ref := range c.Many["issue"] {
		m := issueName.FindStringSubmatch(ref)
		if m == nil {
			return c.fail("%q is not owner/name#N", ref)
		}
		n, _ := strconv.Atoi(m[2])
		f := forge.Load(c.Ctx, forge.Need{Repo: m[1], Issues: []int{n}, File: c.Snapshot})
		if i := f.Issues[n]; i == nil || i.Comments == nil {
			return c.fail("%s could not be read: %v", ref, slices.Sorted(maps.Values(f.Missing)))
		}
		for _, x := range f.Issues[n].Comments {
			if strings.Contains(x.Body, c.Text["body-contains"]) {
				found = append(found, match{m[1], n, x.Author.Login, x.At.UTC().Format(time.RFC3339)})
			}
		}
	}
	out := json.NewEncoder(c.Out)
	for _, x := range found {
		if err := out.Encode(x); err != nil {
			return c.fail("%v", err)
		}
	}
	return Yes
}

// runner runs only ci checks until the caller adds lanes.
func (c *Call) runner(root string, box runner.Sandbox, watch func(runner.Observation)) runner.Runner {
	return runner.Runner{Repo: root, Lanes: map[string]runner.Lane{"ci": {Sandbox: box}}, Tool: "statusgen " + c.Version, Host: c.Env, Grant: c.Grant,
		Timeout: c.Timeout, ModCache: c.ModCache, Now: c.clock, Watch: watch}
}

// neighbours are the repositories this one knows, where they would be checked out next to it, and
// what they call this one. A record may name one only when its readers may know of it: this
// repository is not public, or that one is. A visibility nobody stated allows nothing.
func neighbours(t *tree.Tree) (own string, near map[string]runner.Neighbour) {
	seen := map[string]string{}
	for slug, v := range t.Config.Repos {
		seen[strings.ToLower(slug)] = v
	}
	at := seen[strings.ToLower(t.Repo)]
	inside := at == "private" || at == "internal"
	near = map[string]runner.Neighbour{}
	know := func(slug string) {
		if name := path.Base(slug); slug != "" && name != "*" {
			seal := !inside && seen[strings.ToLower(slug)] != "public"
			near[name] = runner.Neighbour{Dir: filepath.Join(filepath.Dir(t.Root), name), Seal: seal || near[name].Seal}
		}
	}
	for slug := range t.Config.Repos {
		know(slug)
	}
	for _, a := range t.Reg.Aliases {
		know(a.Repo)
	}
	return path.Base(t.Repo), near
}

// unstated says what the roster lacks about the repositories these checks read beside this one.
func unstated(t *tree.Tree, checks []fact.Check) (out []string) {
	own, near := neighbours(t)
	say := func(slug, then string) {
		out = append(out, fmt.Sprintf("%s: nothing says whether it is public, so %s; write %s:public, :private or :internal in %s of the roster",
			slug, then, slug, tree.ReposKey))
	}
	slugs := map[string][]string{}
	for slug := range t.Config.Repos {
		slugs[path.Base(slug)] = append(slugs[path.Base(slug)], slug)
	}
	for _, a := range t.Reg.Aliases {
		if name := path.Base(a.Repo); a.Repo != "" && len(slugs[name]) == 0 {
			slugs[name] = []string{a.Repo}
		}
	}
	stated := func(slug string) string { return strings.TrimPrefix(t.Config.Repos[slug], "unknown") }
	seen, sealed := map[string]bool{own: true}, false
	for _, c := range checks {
		for _, entry := range c.Repos {
			name, _, _ := fact.ParseRepo(entry)
			if seen[name] {
				continue
			}
			seen[name] = true
			sealed = sealed || near[name].Seal
			if len(slugs[name]) == 0 {
				out = append(out, fmt.Sprintf("%s: this repository knows no neighbour of that name, so the checks that read it are held; add owner/%s:public, :private or :internal to %s of the roster",
					name, name, tree.ReposKey))
			}
			slices.Sort(slugs[name])
			for _, slug := range slugs[name] {
				if stated(slug) == "" {
					say(slug, "it counts as private")
				}
			}
		}
	}
	if sealed && !slices.ContainsFunc(slugs[own], func(s string) bool { return stated(s) != "" }) {
		say(t.Repo, "it counts as public and its records do not name a private neighbour")
	}
	return out
}

// runBrief takes an id or the path of the brief's file.
func (c *Call) runBrief(t *tree.Tree) (*tree.Brief, error) {
	ref := c.Brief
	if ref == "" && len(c.Args) > 0 {
		ref = c.Args[0]
	}
	if filepath.Ext(ref) != ".md" {
		return c.brief(t, ref)
	}
	if !filepath.IsAbs(ref) {
		ref = filepath.Join(t.Root, ref)
	}
	for _, b := range t.ByID {
		if filepath.Join(t.Root, b.Path) == ref {
			return b, nil
		}
	}
	return nil, fmt.Errorf("%s is not a brief of the board", ref)
}

func (c *Call) watch(o runner.Observation) {
	where := ""
	if o.Base {
		where = " before the change"
	}
	c.warn("%s%s: %s %s (%s)\n", o.Check, where, o.Result, o.Why, o.Took.Round(time.Millisecond))
	if o.Tail != "" {
		c.warn("%s\n", o.Tail)
	}
}

// covered says whether every current check has a passing current answer.
func (c *Call) covered(b *tree.Brief) int {
	res, open := b.State.Covered(b.Checks)
	if res == fact.Pass {
		c.say("%s: every check passed at its current text", b.ID)
		return Yes
	}
	c.say("%s: %s: %s", b.ID, res, strings.Join(open, ", "))
	if res == fact.Unknown {
		return Unchecked
	}
	return No
}
