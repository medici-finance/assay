package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/tree"
)

// want is what a command needs beyond the board itself.
type want struct {
	docs, claims bool
	merged, open bool // of the forge
	pulls        bool // open pull requests
	questions    bool // every decision issue, answered ones too
	bugs         bool // issues that report a bug
	base         string
	files        tree.Files // read them as if they were written
}

// trunk is what a change is compared with when nobody says otherwise.
const trunk = "refs/remotes/origin/main"

// readTimeout bounds one read over the network.
const readTimeout = 60 * time.Second

func (c *Call) tree(root string, w want) (*tree.Tree, error) {
	o := tree.Options{Root: root, Rev: c.Rev, Base: w.base, Now: c.Now, Repo: c.Repo, Docs: w.docs, Files: w.files}
	branches := make(chan *tree.Forge, 1)
	online := (c.Forge || c.Snapshot != "") && !c.Offline
	if w.claims && !online {
		go func() { branches <- c.heads(root) }()
	} else {
		branches <- nil
	}
	t, err := tree.Load(c.Ctx, o)
	claims := <-branches
	if err != nil {
		return nil, err
	}
	c.options(t.Config)
	if t.Forge = claims; !online {
		return t, nil
	}
	need := forge.NeedOf(t)
	need.File, need.Merged, need.OpenAll, need.Branches = c.Snapshot, need.Merged || w.merged, w.open, w.claims
	need.OpenPRs, need.Bugs = w.pulls, w.bugs
	for _, x := range strings.FieldsFunc(c.PRs, func(r rune) bool { return r == ',' || r == ' ' }) {
		n, err := strconv.Atoi(strings.TrimPrefix(x, "#"))
		if err != nil {
			return nil, fmt.Errorf("%q is not a pull request number", x)
		}
		need.PRs = append(need.PRs, n)
	}
	if w.questions {
		for _, b := range t.ByID {
			if b.DecisionIssue > 0 {
				need.Issues = append(need.Issues, b.DecisionIssue)
			}
		}
	}
	slices.Sort(need.Issues)
	slices.Sort(need.PRs)
	need.Issues, need.PRs = slices.Compact(need.Issues), slices.Compact(need.PRs)
	t.Forge = forge.Load(c.Ctx, need)
	if t.Base != nil {
		t.Base.Forge = t.Forge
	}
	for _, i := range t.Forge.Issues {
		if i.State == "closed" && i.Closed.IsZero() {
			t.Forge.Missing["closed-issues"] = "the read does not say when an issue was closed"
			break
		}
	}
	return t, nil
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

// heads reads the open branches, which are the claims. A failed read says why; it is never an
// empty list.
func (c *Call) heads(root string) *tree.Forge {
	const only = "only branch names were read"
	f := &tree.Forge{At: time.Now().UTC(), Missing: map[string]string{"prs": only, "issues": only}}
	var err error
	if c.Claims || c.env("DESK_LOOP") != "" {
		f.Branches, err = c.roleHeads(root)
	} else {
		var out string
		out, err = c.git(root, "ls-remote", "--heads", "origin")
		for l := range strings.Lines(out) {
			if _, name, ok := strings.Cut(strings.TrimSpace(l), "refs/heads/"); ok {
				f.Branches = append(f.Branches, name)
			}
		}
	}
	if err != nil {
		f.Missing["branches"] = err.Error()
	}
	return f
}

// roleHeads asks the desk's own transport, which reads with the role's credential.
func (c *Call) roleHeads(root string) ([]string, error) {
	repo := c.Repo
	if repo == "" {
		url, err := c.git(root, "config", "--get", "remote.origin.url")
		if err != nil {
			return nil, err
		}
		parts := strings.FieldsFunc(strings.TrimSuffix(strings.TrimSpace(url), ".git"), func(r rune) bool { return r == '/' || r == ':' })
		if len(parts) < 2 {
			return nil, errors.New("the origin remote names no repository")
		}
		repo = strings.Join(parts[len(parts)-2:], "/")
	}
	out, err := c.deskgit(root, "heads", "--repo", repo)
	if err != nil {
		return nil, err
	}
	names, err := forgeread.ParseHeadsEnvelope([]byte(out), repo)
	for i := range names {
		names[i] = strings.TrimPrefix(names[i], "refs/heads/")
	}
	return names, err
}

func (c *Call) git(root string, args ...string) (string, error) {
	return c.output(root, "git", args[0], func(ctx context.Context) *exec.Cmd { return tree.GitCmd(ctx, root, args...) })
}

func (c *Call) deskgit(root string, args ...string) (string, error) {
	return c.output(root, "deskgit", args[0], func(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "deskgit", args...) })
}

// output runs a program that only reads. The caller names it in code, so that it can be seen which
// programs this one starts.
func (c *Call) output(dir, name, verb string, program func(context.Context) *exec.Cmd) (string, error) {
	ctx, cancel := context.WithTimeout(c.Ctx, readTimeout)
	defer cancel()
	cmd := program(ctx)
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(c.Env), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		err = fmt.Errorf("%s %s: no answer in %s", name, verb, readTimeout)
	case errors.As(err, &exit):
		msg, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
		err = fmt.Errorf("%s %s: %s", name, verb, cmp.Or(msg, err.Error()))
	}
	return string(out), err
}

// base is the ref a change is compared with: the one asked for, or the trunk if it is there.
func (c *Call) base(root string) string {
	if c.Base != "" {
		return c.Base
	}
	if _, err := c.git(root, "rev-parse", "--verify", "--quiet", trunk+"^{commit}"); err != nil {
		return ""
	}
	return trunk
}

// brief finds the brief a caller names. An unknown one is an error, not a no.
func (c *Call) brief(t *tree.Tree, ref string) (*tree.Brief, error) {
	ref = strings.TrimSpace(ref)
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
	return nil, fmt.Errorf("there is no brief %s in %s", ref, t.Root)
}

// actor is who acts. Unless the caller names somebody it is the identity that will commit the
// record, because the gate compares the two.
func (c *Call) actor(t *tree.Tree, name string) fact.Actor {
	out, _ := c.git(t.Root, "var", "GIT_AUTHOR_IDENT")
	who, rest, _ := strings.Cut(out, " <")
	email, _, _ := strings.Cut(rest, ">")
	me := tree.ActorOf(email, who)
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
