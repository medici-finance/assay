package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/child"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// want is what a command needs beyond the board itself.
type want struct {
	docs, claims bool
	apart        bool // the claims decide the queue alone: whose turn a brief is, is judged as without them
	merged, open bool // of the forge
	pulls        bool // open pull requests
	labelled     bool // issues that report a bug or ask a person, answered ones too
	base         string
	whole        bool       // the base is only there to be linked to: every brief is asked about, not what changed
	change       bool       // judge the pull request too, which its text ties to briefs
	files        tree.Files // read them as if they were written
	briefs       []string   // the forge is asked about these only, finished or not
}

// trunk is what a change is compared with when nobody says otherwise.
const trunk = "refs/remotes/origin/main"

// readTimeout bounds one read over the network.
const readTimeout = 60 * time.Second

// refusal is an answer of its own: the repository was read, and this build may not go on with it.
type refusal struct{ error }

// understood asks whether this build is one that every stream and brief lets read it. A record that
// needs more would be judged, or written over, as if the part it needs were not there.
func (c *Call) understood(t *tree.Tree) error {
	ask := func(p string, m map[string]any) error {
		v, there := m["reader-requirements"]
		if !there {
			return nil
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("reader capabilities: %s: %w", p, err)
		}
		need, err := readercaps.DecodeRequirements(raw)
		if err != nil {
			return fmt.Errorf("reader capabilities: %s: %s", p, readercaps.Diagnostic(err.Error()))
		}
		if got := readercaps.Assess(need, readercaps.Observation{State: readercaps.Current, Advertisement: c.reads()}); got.State != readercaps.Supported {
			return refusal{fmt.Errorf("reader capabilities: %s: %s", p, readercaps.Diagnostic(got.Reason))}
		}
		return nil
	}
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		if err := ask(s.Path+"/README.md", s.Meta); err != nil {
			return err
		}
		for _, b := range s.Briefs {
			if err := ask(b.Path, b.Meta); err != nil {
				return err
			}
		}
	}
	return nil
}

// inJob: the log of a job may have more readers than this computer has.
func (c *Call) inJob() bool {
	return strings.EqualFold(c.env("GITHUB_ACTIONS"), "true") || strings.EqualFold(c.env("GITLAB_CI"), "true")
}

// unread is the error of a job that could not read the forge.
type unread struct{ error }

func (c *Call) tree(root string, w want) (*tree.Tree, error) {
	o := tree.Options{Root: root, Rev: c.Rev, Base: w.base, Now: c.Now, Repo: c.Repo, Docs: w.docs, Files: w.files, Boards: c.receipt != nil, Here: c.Command.Here && !c.Workflow && !c.inJob()}
	if w.docs {
		for _, one := range strings.Split(strings.Join(c.Budget, ","), ",") {
			file, _, _ := strings.Cut(strings.TrimSpace(one), ":")
			o.Sizes = append(o.Sizes, file)
		}
	}
	branches := make(chan *tree.Forge, 1)
	online := (c.Forge || c.Snapshot != "") && !c.Offline
	if w.claims && (!online || c.Workflow) {
		go func() { branches <- c.heads(root) }()
	} else {
		branches <- nil
	}
	t, err := tree.Load(c.Ctx, o)
	claims := <-branches
	if err != nil {
		return nil, err
	}
	c.trees = append(c.trees, t)
	if c.Command.Write || w.change { // a report on its own says what it did not read
		if err := c.understood(t); err != nil {
			return nil, err
		}
	}
	c.options(t.Config)
	if c.Workflow && t.Config.Bad {
		return nil, fmt.Errorf("the roster cannot be used, so nobody counts as anybody: %s", strings.Join(t.RosterProblems(), "; "))
	}
	named, err := c.numbers()
	if err != nil {
		return nil, err
	}
	if w.change {
		t.Proposals = c.proposals(t, named, online)
	}
	if t.Forge = claims; !online {
		if w.apart {
			t.Forge, t.Heads = nil, claims
		}
		return t, nil
	}
	on := *t
	if w.whole {
		on.Base = nil
	}
	var about func(*tree.Brief) bool
	if t.Base != nil || c.Workflow { // the token of a job reads a thousand times an hour, for all jobs together
		about = gate.New(&on).Hinges
	}
	var only []*tree.Brief
	var unknown []error
	for _, ref := range w.briefs {
		b, err := c.brief(t, ref)
		only, unknown = append(only, b), append(unknown, err)
	}
	if err := errors.Join(unknown...); err != nil { // read for others, the forge would be asked too little about this one
		return nil, err
	}
	if len(only) > 0 {
		about = func(b *tree.Brief) bool { return slices.Contains(only, b) }
	}
	need := forge.NeedOf(&on, about, only...)
	need.File, need.Merged, need.OpenAll, need.Branches = c.Snapshot, need.Merged || w.merged, w.open, w.claims && !c.Workflow
	need.Heads = claims
	if w.claims {
		holds := board.Holds(t)
		need.Holds = func(branch string) bool { return len(holds(branch)) > 0 }
	}
	need.OpenPRs, need.Labelled, need.Workflow = w.pulls, w.labelled, c.Workflow
	need.PRs = append(need.PRs, named...)
	if gate.Claimed(t) { // which only the pull request itself answers
		for _, p := range t.Proposals {
			need.PRs = append(need.PRs, p.PR)
		}
	}
	slices.Sort(need.Issues)
	slices.Sort(need.PRs)
	need.Issues, need.PRs = slices.Compact(need.Issues), slices.Compact(need.PRs)
	need.Receipt = c.receipt
	t.Forge = forge.Load(c.Ctx, need)
	c.nameless(t)
	if c.Workflow {
		c.note("%s", t.Forge.Used)
	}
	if (c.Workflow || strings.EqualFold(c.env("GITHUB_ACTIONS"), "true")) && len(t.Forge.Down) > 0 {
		// Nobody reads the answers of a job one by one: a job that could not read must not end like one that found nothing.
		if forge.LimitSpent(t.Forge.Down) { // fixed words only: this line is a command to the runner. A job may go on after this call, so it speaks for the call alone.
			c.warn("::error title=could-not-check, the read limit is used up::statusgen could not read the forge, because the limit for reads is used up. This call of statusgen decided nothing: it found no defect, and that is not a pass. Once the limit has reset, a new call reads again.\n")
		}
		return nil, unread{fmt.Errorf("the forge could not be read, so nothing was decided: %s", strings.Join(t.Forge.Down, "; "))}
	}
	if t.Base != nil {
		t.Base.Forge = t.Forge
	}
	return t, nil
}

// nameless looks at the commits of squashed pull requests that name no account: the gate asks which of them
// are merges that wrote nothing. The default branch does not hold them, so where the forge is read they are
// fetched, once: git keeps what it has, and no branch or tag moves. Without them their writers stay unknown.
func (c *Call) nameless(t *tree.Tree) {
	var want []string
	for _, s := range t.Forge.Commits {
		parts, read := s.Parts.All()
		for _, p := range parts {
			if read && p.Author.UID == 0 {
				want = append(want, p.SHA)
			}
		}
	}
	slices.Sort(want)
	if want = slices.Compact(want); len(want) == 0 || t.Git == nil || t.Git.Shallow {
		return
	}
	defer t.Remake(want)
	if c.Snapshot != "" {
		return
	}
	lacks, err := t.Lacks(c.Ctx, want)
	if err == nil && len(lacks) > 0 {
		err = c.fetchParts(t.Root, lacks, readTimeout)
	}
	if err != nil {
		c.note("some commits of squashed pull requests could not be fetched, so who wrote them stays unknown: %v", err)
	}
}

// fetchParts fetches these commits, together if that works. A server refuses all of them for one that it no
// longer has, so then each is asked for alone. The limit is for all of it.
func (c *Call) fetchParts(root string, commits []string, limit time.Duration) error {
	return child.Within(c.Ctx, limit, "git fetch", func(ctx context.Context) error {
		in := *c
		in.Ctx = ctx
		get := func(which ...string) error {
			return in.fetch(root, append([]string{"--no-auto-maintenance", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules", "origin"}, which...)...)
		}
		err := get(commits...)
		if err == nil || len(commits) == 1 {
			return err
		}
		err = nil
		for _, h := range commits {
			if bad := get(h); ctx.Err() != nil {
				return ctx.Err()
			} else if bad != nil {
				err = cmp.Or(err, bad)
			}
		}
		return err
	})
}

// options hands the rules what this call says about them.
func (c *Call) options(cfg *tree.Config) {
	if cfg.Opts == nil {
		cfg.Opts = map[string]string{}
	}
	if len(c.Budget) > 0 {
		cfg.Opts["word-budget"] = strings.Join(c.Budget, ",")
	}
	if c.AllowEmpty {
		cfg.Opts["allow-empty-root"] = "true"
	}
}

// one is the tree of a command that answers about a single root.
func (c *Call) one(w want) (*tree.Tree, error) {
	if len(c.Roots) > 1 {
		return nil, errors.New("this answers for one --root at a time")
	}
	return c.tree(c.Roots[0], w)
}

// over is a command that answers about the tree of its root and asks for nothing more.
func over(answer func(*Call, *tree.Tree) int) func(*Call) int {
	return func(c *Call) int {
		t, err := c.one(want{})
		if err != nil {
			return c.fail("%v", err)
		}
		return answer(c, t)
	}
}

// heads reads the open branches, which are the claims. A failed read says why; it is never an
// empty list.
func (c *Call) heads(root string) *tree.Forge {
	f := &tree.Forge{At: time.Now().UTC(), Missing: map[string]string{"prs": tree.NotAsked, "issues": tree.NotAsked, "cards": tree.NotAsked, tree.BranchPRs: tree.NotAsked}}
	var err error
	if c.Claims || c.env("DESK_LOOP") != "" {
		f.Branches, f.Tips, err = c.roleHeads(root)
	} else {
		var out string
		out, err = c.git(root, "ls-remote", "--heads", "origin")
		f.Branches, f.Tips = tree.Read[string](), tree.Read[tree.Tip]()
		for l := range strings.Lines(out) {
			if tip, name, ok := strings.Cut(strings.TrimSpace(l), "refs/heads/"); ok {
				f.Branches.Add(name)
				f.Tips.Add(tree.Tip{Branch: name, SHA: strings.TrimSpace(tip)})
			}
		}
	}
	if err != nil {
		f.Branches, f.Tips = tree.List[string]{}, tree.List[tree.Tip]{}
		f.Missing["branches"] = err.Error()
	}
	return f
}

// roleHeads asks the desk's own transport, which reads with the role's credential.
func (c *Call) roleHeads(root string) (names tree.List[string], tips tree.List[tree.Tip], err error) {
	repo := c.Repo
	if repo == "" {
		if repo, err = tree.Origin(c.Ctx, root); err != nil {
			return names, tips, err
		}
	}
	out, err := c.deskgit(root, "heads", "--repo", repo)
	if err != nil {
		return names, tips, err
	}
	env, err := forgeread.ParseHeadsEnvelope([]byte(out), repo)
	names, tips = forge.Heads(env)
	return names, tips, err
}

func (c *Call) git(root string, args ...string) (string, error) {
	return c.output("", "git", args[0], func(ctx context.Context) *exec.Cmd { return tree.GitCmd(ctx, root, args...) })
}

// commitAt is the commit that a name stands for.
func (c *Call) commitAt(root, name string) (string, error) {
	at, err := c.git(root, "rev-parse", "--verify", "--end-of-options", name+"^{commit}")
	return strings.TrimSpace(at), err
}

func (c *Call) fetch(root string, what ...string) error {
	_, err := c.git(root, append([]string{"fetch", "--quiet"}, what...)...)
	return err
}

// gitPaths asks git where n of its files are. An old git repeats an option that it doesn't know, so
// anything but n absolute paths is no answer.
func (c *Call) gitPaths(root string, n int, args ...string) ([]string, error) {
	out, err := c.git(root, append([]string{"rev-parse", "--path-format=absolute"}, args...)...)
	if err != nil {
		return nil, err
	}
	paths := strings.Split(strings.ReplaceAll(strings.TrimRight(out, "\r\n"), "\r\n", "\n"), "\n")
	if len(paths) != n || slices.ContainsFunc(paths, func(p string) bool { return !filepath.IsAbs(p) }) {
		return nil, fmt.Errorf("git rev-parse did not answer with absolute paths, %d of them", n)
	}
	return paths, nil
}

func (c *Call) deskgit(root string, args ...string) (string, error) {
	return c.output(root, "deskgit", args[0], func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "deskgit", args...) })
}

// output runs a program that only reads. The caller names it in code, so that it can be seen which
// programs this one starts.
//
// The program starts in dir, or where this one stands if dir is empty. One that is told the root as an
// argument gets no dir, or an absolute root: a relative one would count twice.
func (c *Call) output(dir, name, verb string, program func(context.Context) *exec.Cmd) (string, error) {
	var out []byte
	err := child.Within(c.Ctx, readTimeout, name+" "+verb, func(ctx context.Context) (err error) {
		cmd := program(ctx)
		if name != "git" {
			if err := forge.Own(cmd); err != nil {
				return err
			}
		}
		cmd.Dir = dir
		cmd.Env = append(tree.GitEnv(c.Env), "GIT_TERMINAL_PROMPT=0")
		runner.EndWhole(cmd, c.In)
		cmd.WaitDelay = time.Second
		out, err = cmd.Output()
		return err
	})
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		msg, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
		if name != "git" {
			msg = forge.Said(string(exit.Stderr))
		}
		err = fmt.Errorf("%s %s: %s", name, verb, cmp.Or(msg, err.Error()))
	}
	return string(out), err
}

// base is the ref a change is compared with: the one asked for, or the trunk if it is there.
func (c *Call) base(root string) string {
	if c.Base != "" {
		return c.Base
	}
	if _, err := c.commitAt(root, trunk); err != nil {
		return ""
	}
	return trunk
}

// brief finds the brief a caller names, by its id or by the path of its file. An unknown one is an error,
// not a no. The forge read and the command both ask here, so that they mean the same brief.
func (c *Call) brief(t *tree.Tree, ref string) (*tree.Brief, error) {
	ref = strings.TrimSpace(ref)
	if filepath.Ext(ref) != ".md" {
		return c.byID(t, ref)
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

func (c *Call) byID(t *tree.Tree, ref string) (*tree.Brief, error) {
	if ref == "" {
		return nil, errors.New("name a brief as <stream>/<NN>")
	}
	id, ok := t.Local(ref)
	if !ok {
		id = fact.ID(ref)
	}
	if b := t.ByID[id]; b != nil {
		return b, nil
	}
	for _, g := range t.Gaps {
		if hasNumber(g.Path, "docs/streams/"+id.Stream(), id.Num()) {
			return nil, fmt.Errorf("%s could not be read: %s", g.Path, g.Why)
		}
	}
	return nil, fmt.Errorf("there is no brief %s in %s", ref, t.Root)
}

// hasNumber: p is a file in dir that is named after the brief with this number.
func hasNumber(p, dir, num string) bool {
	rest, ok := strings.CutPrefix(p, dir+"/brief-"+num)
	return ok && strings.HasSuffix(rest, ".md") && strings.IndexAny(rest, "-.") == 0 && !strings.Contains(rest, "/")
}

// about is one tree and the brief of it that a command is about.
func (c *Call) about(w want, ref string) (*tree.Tree, *tree.Brief, error) {
	t, err := c.one(w)
	if err != nil {
		return nil, nil, err
	}
	b, err := c.brief(t, ref)
	return t, b, err
}

// actor is who acts. Unless the caller names somebody it is the identity that will commit the
// record, because the gate compares the two.
func (c *Call) actor(t *tree.Tree, name string) fact.Actor {
	out, _ := c.git(t.Root, "var", "GIT_AUTHOR_IDENT")
	who, rest, _ := strings.Cut(out, " <")
	email, _, _ := strings.Cut(rest, ">")
	me := t.Config.ActorOf(email, who)
	name = cmp.Or(name, c.By)
	if name == "" || strings.EqualFold(name, me.Login) {
		return me
	}
	for a := range maps.Values(t.Config.Bots) {
		if strings.EqualFold(a.Login, name) {
			return a
		}
	}
	for _, a := range t.Config.Trusted {
		if strings.EqualFold(a.Login, name) {
			return a
		}
	}
	return fact.Actor{Login: name, Kind: "unknown"}
}

// write replaces a file in one step, so a reader never sees half of it.
func write(root, rel, text string) (changed bool, err error) {
	to := filepath.Join(root, filepath.FromSlash(rel))
	if old, err := os.ReadFile(to); err == nil && string(old) == text {
		return false, nil
	}
	if fi, err := os.Lstat(to); err == nil && !fi.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", rel)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(to), ".sg-*")
	if err != nil {
		return false, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.WriteString(text)
	if err = errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return false, err
	}
	return true, os.Rename(tmp.Name(), to)
}
