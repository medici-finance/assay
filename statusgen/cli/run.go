package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
	switch { // an answer about other checks than the ones named would be taken for one about them
	case c.set["rows"] && c.Check:
		return c.fail("--rows chooses checks to run and --check runs none: it reads the record of all of them; leave --rows out")
	case c.set["rows"] && (c.Ordered != "" || c.TakeOver != ""):
		return c.fail("--rows is for the call that orders the run; --ordered and --take-over go by the checks of the order")
	case c.Ordered != "":
		return c.inPod()
	case c.TakeOver != "":
		return c.takeOver()
	case c.PodOut != "" || len(c.Swept) > 0:
		return c.fail("--out and --swept are for a pod, with --ordered; without it one call runs the checks and writes the record")
	}
	box, ok := sandboxes[c.Lane]
	if !ok {
		return c.fail("there is no sandbox %q; use netns, container, sealed or none", c.Lane)
	}
	var asked want
	var in admission
	if c.Check {
		asked.briefs = append(c.Args, c.Brief)
	} else if len(c.Roots) == 1 {
		var err error
		if in, err = c.admitted(c.Roots[0], c.ref()); err != nil {
			return c.fail("%v", err)
		}
		if c.Order != "" && in.repo != "" {
			return c.fail("the work was admitted in %s, which a pod cannot read, so nothing was ordered; run the checks here with `deskdispatch --run-checks`", in.repo)
		}
		if in.root != "" { // its brief may lie in another checkout than the work
			c.Roots, c.Brief = []string{in.root}, in.brief
		}
	}
	t, err := c.one(asked)
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.runBrief(t)
	if err != nil {
		return c.fail("%v", err)
	}
	if c.Check {
		return c.covered(t, b)
	}
	if b.Stream != nil && !b.Stream.Native && !c.DryRun { // nobody admitted the verifier, and nothing would say so
		return c.unconverted(b)
	}
	head, err := c.commitAt(t.Root, cmp.Or(c.Rev, "HEAD"))
	if err != nil {
		return c.fail("%v", err)
	}
	if c.set["runner"] || c.set["actor"] {
		return c.fail("who runs the checks is read from the forge token, never from a flag")
	}
	by := c.self(t)
	switch {
	case c.set["for"]:
		if by.For, ok = t.Config.Person(c.Text["for"]); !ok {
			return c.fail("--for %q is nobody in the roster", c.Text["for"])
		}
	case by.App():
		if by.For = t.Config.Owner(); by.For == "" {
			c.note("nobody is named for whom %s runs the checks, so the record would not count: pass --for, or list the bless login under the people of the roster", by.Login)
		}
	}
	checks, err := t.ScriptedAt(c.Ctx, head, b.Checks) // what runs is the commit's
	if err != nil {
		return c.fail("%v", err)
	}
	for _, x := range checks {
		if x.Waits != "" {
			c.note("check %s waits for a builder and is not run: %s", x.ID, x.Waits)
		}
	}
	req := runner.Request{Brief: b.ID, Files: b.Files, Checks: checks, Commit: head, By: by, Model: c.env("ASSAY_MODEL"), Tier: c.env("ASSAY_TIER"), Dispatcher: c.env("ASSAY_DISPATCHER")}
	if c.set["rows"] { // no name, or a slip in the list, must not start checks that nobody chose
		for _, id := range strings.Split(c.Only, ",") {
			if id = strings.TrimSpace(id); id == "" {
				return c.fail("--rows %q names an empty check id; nothing ran", c.Only)
			}
			req.Only = append(req.Only, id)
		}
	}
	if req.Delivery = c.Delivery; req.Delivery == "" {
		if d := gate.DeliveredBy(t, b.ID); d != nil {
			req.Delivery = d.Hash
		}
	}
	for _, x := range b.Checks {
		if x.Waits == "" && gate.FailsFirst(b, x) && (len(req.Only) == 0 || slices.Contains(req.Only, x.ID)) {
			req.Base = append(req.Base, x.ID)
		}
	}
	if err := c.within(t.Root, req.Delivery+"^1", req.Commit); len(req.Base) > 0 && c.Delivery == "" && err != nil {
		req.Delivery = ""
		if c.Order == "" { // a pod has no neighbours
			req.There = gate.DeliveredThere(t, b.ID)
		}
		alone := slices.DeleteFunc(slices.Clone(req.Base), func(id string) bool {
			return slices.ContainsFunc(b.Checks, func(x fact.Check) bool {
				return x.ID == id && slices.ContainsFunc(slices.Collect(maps.Keys(req.There)), x.Reads)
			})
		})
		missing := fmt.Sprintf("no record says which commit delivered %s, so nothing can show that its checks fail without the work; run reconcile --apply first, or pass --delivering-commit", b.ID)
		if len(req.There) > 0 {
			missing = fmt.Sprintf("the work of %s landed only in %s, so nothing can show that checks %s fail without it: they do not read it", b.ID, strings.Join(slices.Sorted(maps.Keys(req.There)), ", "), strings.Join(alone, ", "))
		}
		if len(alone) > 0 && c.FailFirst {
			return c.fail("%s", missing)
		} else if len(alone) > 0 {
			c.note("%s", missing)
		}
		req.Base = slices.DeleteFunc(req.Base, func(id string) bool { return slices.Contains(alone, id) })
	} else if c.Order == "" {
		req.There = gate.DeliveredThere(t, b.ID)
	}
	if c.Delivery == "" && req.Delivery != "" {
		c.choice(b.ID, gate.AllDelivered(t, b.ID), req.Delivery)
	}
	c.forewarn(t, b, by, req.Tier, req.Model)
	if at, err := c.commitAt(t.Root, trunk); err == nil {
		if c.within(t.Root, req.Commit, at) != nil {
			c.note("%.9s has not landed, so a pass on it does not count, and a change that brings the record is refused; run the checks again after the merge", req.Commit)
		}
	}
	c.changed(t, b)
	req.At = map[string]string{}
	for _, v := range c.Beside {
		name, commit, ok := fact.ParseRepo(v)
		if !ok || commit == "" {
			return c.fail("--beside %q is not name@<full commit>", v)
		}
		req.At[name] = commit
	}
	r := c.runner(t.Root, box(c), c.watch)
	r.Name, r.Beside = neighbours(c.Ctx, t)
	if err := in.binds(b, &req, r.Beside); err != nil {
		return c.fail("%v", err)
	}
	r.Owners = owners(t)
	r.Roster, r.RosterAt = t.Config.ForChecks(t.Repo)
	for _, s := range unstated(t, b.Checks) {
		c.note("%s", s)
	}
	if c.Order != "" {
		return c.order(t, r, req)
	}
	if in.root != "" { // DR-verifyrun-pg-lane, D3
		r.InPod = []string{"disposable-postgres"}
	}
	if req.Answers, err = c.answers(t, r, req.Commit, checks, req.Only); err != nil {
		return c.fail("--answers: %v", err)
	}
	if !c.CI {
		for _, class := range []string{"host", "service", "cluster"} {
			r.Lanes[class] = runner.Lane{Sandbox: runner.None{}, Target: c.env("ASSAY_" + strings.ToUpper(class) + "_TARGET")}
		}
		if err := c.hooked(&r, t.Root); err != nil {
			return c.fail("--service-hook: %v", err)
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
	return c.verdict(e.Run.Verdict)
}

// choice says which of several deliveries the run takes for the work, when nobody named one.
func (c *Call) choice(id fact.ID, all []*tree.Commit, used string) {
	if len(all) < 2 {
		return
	}
	var list []string
	for _, d := range all {
		s := d.Hash
		if d.PR != 0 {
			s += fmt.Sprintf(" (#%d)", d.PR)
		}
		if d.Hash == used {
			s += ", which is used"
		}
		list = append(list, s)
	}
	c.note("%d deliveries of %s have landed: %s; to take another for the work, pass --delivering-commit <commit>", len(all), id, strings.Join(list, "; "))
}

// answers reads what a model said to the checks of its class, and shows each question that is still open.
func (c *Call) answers(t *tree.Tree, r runner.Runner, commit string, checks []fact.Check, only []string) (out map[string]fact.CheckResult, err error) {
	checks = slices.DeleteFunc(slices.Clone(checks), func(x fact.Check) bool { return len(only) > 0 && !slices.Contains(only, x.ID) })
	if files := c.Many["answers"]; len(files) > 1 {
		return nil, errors.New("give one file")
	} else if len(files) == 1 {
		if err = outside(t.Root, files[0]); err == nil || errors.Is(err, fs.ErrExist) {
			var raw []byte
			if raw, err = read(files[0]); err == nil {
				out, err = r.Answers(c.Ctx, commit, checks, raw)
			}
		}
	}
	for _, x := range checks {
		if _, given := out[x.ID]; x.Class == "model" && x.Waits == "" && !given && err == nil {
			raw, _ := json.Marshal(x.Question())
			c.note("check %s is for a model to answer, with --answers; its digest is %s: %s", x.ID, x.Asked(), raw)
		}
	}
	return out, err
}

func (c *Call) verdict(v fact.Result) int {
	c.say("VERIFY: %s", strings.ToUpper(v.String()))
	switch v {
	case fact.Pass:
		return Yes
	case fact.Fail:
		return No
	}
	return Unchecked
}

// changed shows every landed edit of the checks, old and new, so that whoever runs them can judge
// whether they still ask what the brief promised.
func (c *Call) changed(t *tree.Tree, b *tree.Brief) {
	if b.Stream == nil || !b.Stream.Native {
		return
	}
	edits, err := t.CheckEdits(c.Ctx, b)
	if err != nil {
		c.note("whether the checks of %s were edited is not known: %v", b.ID, err)
	}
	show := func(x *fact.Check) string {
		if x == nil {
			return "(none)"
		}
		raw, _ := json.Marshal(x.Question())
		if x.Script != "" {
			raw = append(raw, " with script "+x.Script...)
		}
		return string(raw)
	}
	for _, e := range edits {
		id := cmp.Or(e.Now, e.Was).ID
		c.note("check %s of %s was edited in %.9s; does it still ask what the brief promises?\n  old: %s\n  new: %s", id, b.ID, e.Commit, show(e.Was), show(e.Now))
	}
}

// forewarn says before the checks run what would keep their record from counting.
func (c *Call) forewarn(t *tree.Tree, b *tree.Brief, by fact.Actor, tier, model string) {
	person := by.Kind == "human" && slices.ContainsFunc(slices.Collect(maps.Values(t.Config.Humans)), func(a fact.Actor) bool { return a.UID == by.UID })
	if gate.NeedsStrong(b) && tier != "strong" && !person {
		c.note("%s needs a strong model, and ASSAY_TIER says %q; if this run was dispatched as one, set ASSAY_TIER=strong and ASSAY_MODEL", b.ID, tier)
	} else if gate.NeedsStrong(b) && !person && !t.Config.Strong.Has(model) {
		c.note("the record would not count for %s: %s", b.ID, t.Config.Strong.Missing(model))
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

// self is who runs the checks: the account whose credential reads the forge here. The gate asks
// whether the runner wrote the work, so a name from a flag, a variable or git's settings will not do.
func (c *Call) self(t *tree.Tree) fact.Actor {
	me, err := c.account(t)
	if err != nil {
		c.note("who ran this is unknown, so it does not count as an independent verification: %v", err)
	}
	return me
}

// account asks whose credential reads the forge here.
func (c *Call) account(t *tree.Tree) (fact.Actor, error) {
	me, err := forge.Self(c.Ctx, t.Repo, c.Ask)
	if err != nil {
		return fact.Actor{Kind: "unknown"}, err
	}
	for _, a := range t.Config.Bots {
		if a.UID == me.UID {
			return a, nil
		}
	}
	return me, nil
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
		f := forge.Load(c.Ctx, forge.Need{Repo: m[1], Issues: []int{n}, File: c.Snapshot, Workflow: c.Workflow})
		var said []tree.Comment
		read := false
		if i := f.Issues[n]; i != nil {
			said, read = i.Comments.All()
		}
		if !read {
			return c.fail("%s could not be read: %s", ref, cmp.Or(f.Unread("issue issue "+m[2], "comments issue "+m[2]), "no reason was given"))
		}
		for _, x := range said {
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
		Timeout: c.Timeout, ModCache: c.ModCache, CacheSeed: c.GoCache, Inputs: c.InputRoot, Swept: c.Swept, Now: c.clock, Watch: watch}
}

// named lists the repositories this one knows by the name of their folder: those of the roster,
// those of the register, and those its checks name in full.
func named(t *tree.Tree, checks []fact.Check) map[string][]string {
	out := map[string][]string{}
	add := func(slug string) {
		if name := path.Base(slug); slug != "" && name != "*" && !slices.ContainsFunc(out[name], func(s string) bool { return strings.EqualFold(s, slug) }) {
			out[name] = append(out[name], slug)
		}
	}
	for _, slug := range slices.Sorted(maps.Keys(t.Config.Repos)) {
		add(slug)
	}
	for _, a := range slices.Sorted(maps.Keys(t.Reg.Aliases)) {
		add(t.Reg.Aliases[a].Repo)
	}
	for _, c := range checks {
		for _, entry := range c.Repos {
			add(fact.RepoSlug(entry))
		}
	}
	return out
}

// owners are the forge accounts whose modules are nobody else's business.
func owners(t *tree.Tree) (out []string) {
	var checks []fact.Check
	for _, b := range t.ByID {
		checks = append(checks, b.Checks...)
	}
	if t.Repo == "" {
		return nil
	}
	slugs := []string{t.Repo}
	for _, l := range named(t, checks) {
		slugs = append(slugs, l...)
	}
	for _, s := range slugs {
		if o, _, ok := strings.Cut(strings.ToLower(s), "/"); ok && o != "" && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// neighbours are the repositories this one knows, where they are checked out next to it, and what
// they call this one. A record may name one only when its readers may know of it.
func neighbours(ctx context.Context, t *tree.Tree) (own string, near map[string]runner.Neighbour) {
	var checks []fact.Check
	for _, b := range t.ByID {
		checks = append(checks, b.Checks...)
	}
	near = map[string]runner.Neighbour{}
	for name, slugs := range named(t, checks) {
		var n runner.Neighbour
		for _, slug := range slugs {
			if n.Dir == "" {
				if n.Dir = t.Clone(ctx, slug); n.Dir != "" {
					n.Repo = slug
				}
			}
			n.Seal = n.Seal || t.Hides(slug)
		}
		near[name] = n
	}
	return path.Base(t.Repo), near
}

// unstated says what the roster lacks about the repositories these checks read beside this one.
func unstated(t *tree.Tree, checks []fact.Check) (out []string) {
	own, slugs := path.Base(t.Repo), named(t, checks)
	say := func(slug, then string) {
		out = append(out, fmt.Sprintf("%s: nothing says whether it is public, so %s; write %s:public, :private or :internal in %s of the roster",
			slug, then, slug, tree.ReposKey))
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
			sealed = sealed || slices.ContainsFunc(slugs[name], t.Hides)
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

// ref is the brief that the caller names.
func (c *Call) ref() string {
	if c.Brief == "" && len(c.Args) > 0 {
		return c.Args[0]
	}
	return c.Brief
}

// runBrief takes an id or the path of the brief's file.
func (c *Call) runBrief(t *tree.Tree) (*tree.Brief, error) {
	ref := c.ref()
	var b *tree.Brief
	if filepath.Ext(ref) != ".md" {
		var err error
		if b, err = c.brief(t, ref); err != nil {
			return nil, err
		}
	} else {
		if !filepath.IsAbs(ref) {
			ref = filepath.Join(t.Root, ref)
		}
		for _, x := range t.ByID {
			if filepath.Join(t.Root, x.Path) == ref {
				b = x
			}
		}
		if b == nil {
			return nil, fmt.Errorf("%s is not a brief of the board", ref)
		}
	}
	for _, g := range t.Gaps {
		if g.Blocks && g.Path == b.Path { // a pass of the checks that were read would look like a pass of all
			return nil, fmt.Errorf("could not check %s: %s", b.ID, g.Why)
		}
	}
	return b, nil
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
func (c *Call) covered(t *tree.Tree, b *tree.Brief) int {
	res, open := gate.New(t).Counted(b).Covered()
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
