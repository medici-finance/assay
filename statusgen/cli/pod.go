package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// order writes down, before a pod starts, the one run that can be taken over from it.
func (c *Call) order(t *tree.Tree, r runner.Runner, req runner.Request) int {
	if err := outside(t.Root, c.Order); err != nil {
		return c.fail("--order: %v", err)
	}
	if len(c.Many["answers"]) > 0 {
		return c.fail("give --answers with --take-over; a pod does not need them")
	}
	r.Lanes["service"] = runner.Lane{Target: c.env("ASSAY_SERVICE_TARGET")}
	o, err := r.Order(c.Ctx, req, c.Image)
	if err != nil {
		return c.fail("%v", err)
	}
	raw, err := json.MarshalIndent(o, "", "  ")
	if err == nil && !c.DryRun {
		err = create(c.Order, raw)
	}
	if err != nil {
		return c.fail("%v", err)
	}
	c.say("ordered: %s at %s, %d checks", o.Brief, o.Commit, len(o.Checks))
	return Yes
}

// inPod carries out an order where there is no network, no login and no roster.
func (c *Call) inPod() int {
	root := "."
	if len(c.Roots) > 0 {
		root = c.Roots[0]
	}
	root, err := filepath.Abs(root)
	if err == nil {
		err = outside(root, c.PodOut)
	}
	if err != nil {
		return c.fail("--out: %v", err)
	}
	order, err := read(c.Ordered)
	if err != nil {
		return c.fail("%v", err)
	}
	if len(c.Swept) == 0 {
		return c.fail("name with --swept each folder that a check could leave something in for the next one")
	}
	r := c.runner(root, nil, c.watch)
	r.Lanes = map[string]runner.Lane{}
	if err := c.hooked(&r, root); err != nil {
		return c.fail("--service-hook: %v", err)
	}
	a, verdict, err := r.Fill(c.Ctx, order)
	if err != nil {
		return c.fail("%v", err)
	}
	raw, err := json.MarshalIndent(a, "", "  ")
	if err == nil {
		err = create(c.PodOut, raw)
	}
	if err != nil {
		return c.fail("%v", err)
	}
	code := c.verdict(verdict)
	c.say("run written to %s", c.PodOut) // the pod's script waits for exactly this as the last line
	return code
}

// hooked lets the operator's program start a new service for every check of one.
func (c *Call) hooked(r *runner.Runner, root string) error {
	path := c.ServiceHook
	if path == "" {
		return nil
	}
	if err := outside(root, path); !errors.Is(err, fs.ErrExist) {
		return cmp.Or(err, fs.ErrNotExist)
	}
	if st, err := os.Lstat(path); err != nil || !filepath.IsAbs(path) || !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not the absolute path of a plain file", path)
	}
	lane := r.Lanes["service"]
	lane.Fresh = func(ctx context.Context) (string, func() error, error) {
		down := func() error { _, err := c.hook(context.WithoutCancel(ctx), path, "down"); return err }
		out, err := c.hook(ctx, path, "up")
		at := strings.TrimSuffix(string(out), "\n")
		if err == nil && (at == "" || strings.ContainsAny(at, "\n\r\x00")) {
			err = errors.New("it must print one line, which says where the service is")
		}
		if err != nil {
			return "", nil, errors.Join(err, down())
		}
		return at, down, nil
	}
	r.Lanes["service"] = lane
	return nil
}

// hook runs the operator's program. What it prints goes to a file, as the service it started may
// hold on to its output for as long as it lives.
func (c *Call) hook(ctx context.Context, path, verb string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := os.CreateTemp("", "sg-hook-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = errors.Join(out.Close(), os.Remove(out.Name())) }()
	cmd := exec.CommandContext(ctx, path, verb)
	cmd.Env, cmd.Dir, cmd.Stdout = c.Env, filepath.Dir(path), out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s %s: %w", filepath.Base(path), verb, err)
	}
	return os.ReadFile(out.Name())
}

// takeOver records a pod's answers as a run of the account that ordered them.
func (c *Call) takeOver() int {
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	var files [2][]byte
	for i, path := range []string{c.Order, c.TakeOver} {
		err := outside(t.Root, path)
		if err == nil || errors.Is(err, fs.ErrExist) {
			files[i], err = read(path)
		}
		if err != nil {
			return c.fail("%v", err)
		}
	}
	o, _, err := runner.Accept(files[0], files[1], nil)
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.brief(t, string(o.Brief))
	if err != nil {
		return c.fail("%v", err)
	}
	if _, err := c.git(t.Root, "merge-base", "--is-ancestor", o.Commit, "HEAD"); err != nil {
		return c.fail("the ordered commit %s is not in the history of this checkout", o.Commit)
	}
	var ordered []string
	for _, x := range o.Checks {
		if !slices.ContainsFunc(b.Checks, func(now fact.Check) bool { return now.ID == x.Check.ID && now.Hash() == x.Hash }) {
			return c.fail("check %s of %s asks something else now; order a new run", x.Check.ID, b.ID)
		}
		ordered = append(ordered, x.Check.ID)
	}
	r := c.runner(t.Root, nil, nil)
	r.Name, r.Beside = neighbours(c.Ctx, t)
	in, err := c.admitted(t.Root, string(o.Brief))
	if err == nil {
		err = in.binds(b, &runner.Request{Commit: o.Commit, At: map[string]string{}}, r.Beside)
	}
	if err != nil {
		return c.fail("%v", err)
	}
	said, err := c.answers(t, r, o.Commit, b.Checks, ordered)
	if err != nil {
		return c.fail("--answers: %v", err)
	}
	_, e, err := runner.Accept(files[0], files[1], said)
	if err != nil {
		return c.fail("%v", err)
	}
	for _, x := range t.ByID {
		if slices.ContainsFunc(x.Events, func(e fact.Event) bool { return e.Kind == fact.KRun && e.Run.Order == o.ID }) {
			return c.fail("this run was taken over before, for %s", x.ID)
		}
	}
	if me := c.self(t); me.UID == 0 || me.UID != o.By.UID || me.Login != o.By.Login {
		return c.fail("%s ordered this run, and only that account can take it over; the token in use is %s's", o.By.Login, me.Login)
	}
	c.forewarn(t, b, o.By, o.Tier, o.Model)
	taken := c.Order + ".taken"
	if !c.DryRun {
		if err := create(taken, nil); err != nil {
			return c.fail("this run was taken over before: %v", err)
		}
	}
	written, err := c.record(t, []fact.Event{e})
	if err != nil {
		if !c.DryRun {
			_ = os.Remove(taken)
		}
		return c.fail("%v", err)
	}
	c.say("record: %s", paths(written))
	return c.verdict(e.Run.Verdict)
}

// outside refuses a path in the repository, where it would become part of the work, and with
// fs.ErrExist one that is there already.
func outside(root, path string) error {
	if path == "" {
		return errors.New("name a file")
	}
	dir, err := filepath.Abs(filepath.Dir(path))
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(root, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s is inside the repository; keep it elsewhere", path)
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s: %w", path, fs.ErrExist)
	}
	return nil
}

func create(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Close())
}

// read takes a plain file only: what lies at the path may come from a pod.
func read(path string) ([]byte, error) {
	const most = 8 << 20
	st, err := os.Lstat(path)
	switch {
	case err != nil:
		return nil, err
	case !st.Mode().IsRegular() || st.Size() > most:
		return nil, fmt.Errorf("%s is not a plain file of at most %d MiB", path, most>>20)
	}
	return os.ReadFile(path)
}
