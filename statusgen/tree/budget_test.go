package tree

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What a load may cost. The least it can do is to read every page once and the history once. How often
// it starts git does not depend on the machine, so that is always looked at. The time does, so it is
// judged only where somebody asks for it by naming a repository.
const loadTree = "ASSAY_LOAD_TREE"

const (
	loadTimes    = 10 // as long as that least
	loadLaunches = 8  // however many briefs there are
)

type loadCost struct {
	briefs, launches int
	files            time.Duration // the pages alone
	least, load      time.Duration // the best of all runs
}

func (c loadCost) over() string {
	var out []string
	if c.launches > loadLaunches {
		out = append(out, fmt.Sprintf("launches: git was started %d times for %d briefs, want at most %d", c.launches, c.briefs, loadLaunches))
	}
	if os.Getenv(loadTree) != "" && c.load > loadTimes*c.least {
		out = append(out, fmt.Sprintf("time: %v, more than %d times %v", c.load, loadTimes, c.least))
	}
	return strings.Join(out, "; ")
}

func (c loadCost) String() string {
	return fmt.Sprintf("%d briefs: pages %v, with the history %v, load %v (%.1f times), git started %d times",
		c.briefs, c.files, c.least, c.load, float64(c.load)/float64(c.least), c.launches)
}

// costOf takes both in turns, so that a busy machine is busy for both.
func costOf(t *testing.T, root string, runs int, load func(context.Context, Options) (*Tree, error)) loadCost {
	t.Helper()
	var c loadCost
	best := func(d *time.Duration, start time.Time) {
		if took := time.Since(start); *d == 0 || took < *d {
			*d = took
		}
	}
	trace := filepath.Join(t.TempDir(), "trace")
	for range runs {
		t.Setenv("GIT_TRACE", "0")
		start := time.Now()
		pages, _ := filepath.Glob(filepath.Join(root, "docs/streams/*/*.md"))
		for _, p := range pages {
			if _, err := os.ReadFile(p); err != nil {
				t.Fatal(err)
			}
		}
		best(&c.files, start)
		if _, err := git(t.Context(), root, "log", "--raw", logFormat); err != nil {
			t.Fatal(err)
		}
		best(&c.least, start)

		t.Setenv("GIT_TRACE", trace)
		start = time.Now()
		tr, err := load(t.Context(), Options{Root: root, Env: []string{}})
		best(&c.load, start)
		if err != nil {
			t.Fatal(err)
		}
		c.briefs = len(tr.ByID)
		raw, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		c.launches = bytes.Count(raw, []byte("trace: built-in: git "))
		if err := os.Remove(trace); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

// sizedRepo has as many streams as briefs in each, every page as long as ours are, and a merge for
// each brief after the pages.
func sizedRepo(t *testing.T, n int) repo {
	r := newRepo(t)
	var in strings.Builder
	at := 1767225600
	commit := func(msg string, files map[string]string) {
		at += 3600
		fmt.Fprintf(&in, "commit refs/heads/main\ncommitter w <7+w@users.noreply."+"github.com> %d +0000\ndata %d\n%s\n", at, len(msg), msg)
		for p, text := range files {
			fmt.Fprintf(&in, "M 100644 inline %s\ndata %d\n%s\n", p, len(text), text)
		}
	}
	line := "What was run, what it printed and why that is enough, on one line of an evidence table.\n"
	var merges []func()
	for s := range n {
		stream, files, rows := fmt.Sprintf("s%02d", s), map[string]string{}, ""
		for i := range n {
			num, pr := fmt.Sprintf("%02d", i+1), 100+len(merges)
			id := stream + "/" + num
			files["docs/streams/"+stream+"/brief-"+num+".md"] = briefText(id, "") + "\n## Evidence\n" + strings.Repeat(line, 340)
			rows += "| " + num + " | [T](brief-" + num + ".md) | 1 | M | implemented | — | — |\n"
			merges = append(merges, func() {
				commit(fmt.Sprintf("do it (#%d)\n\nBrief: %s", pr, id), map[string]string{"src/" + stream + num + ".go": "package x\n"})
			})
		}
		files["docs/streams/"+stream+"/README.md"] = "---\nstream: " + stream + "\nstatus: active\nrepo: o/n\n---\n# x\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n" + rows
		commit("the pages of "+stream, files)
	}
	for _, m := range merges {
		m()
	}
	cmd := GitCmd(t.Context(), r.dir, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	r.git("reset", "-q", "--hard")
	return r
}

// TestLoadBudget: what a load costs does not grow faster than what it reads. The planted load asks git
// about each brief by itself.
func TestLoadBudget(t *testing.T) {
	small, big := sizedRepo(t, 3), sizedRepo(t, 8)
	few, many := costOf(t, small.dir, 1, Load), costOf(t, big.dir, 5, Load)
	t.Log(many)
	if few.briefs != 9 || many.briefs != 64 {
		t.Fatalf("%d and %d briefs were read, want 9 and 64", few.briefs, many.briefs)
	}
	if few.launches != many.launches {
		t.Errorf("git was started %d times for %d briefs and %d times for %d", few.launches, few.briefs, many.launches, many.briefs)
	}
	if over := many.over(); over != "" {
		t.Error(over)
	}
	planted := costOf(t, big.dir, 1, func(ctx context.Context, o Options) (*Tree, error) {
		tr, err := Load(ctx, o)
		if err != nil {
			return nil, err
		}
		for _, b := range tr.ByID {
			if _, err := git(ctx, o.Root, "log", "-1", "--", b.Path); err != nil {
				return nil, err
			}
		}
		return tr, nil
	})
	t.Logf("planted: %s; %v", planted.over(), planted)
	if over := planted.over(); !strings.Contains(over, "launches: ") || os.Getenv(loadTree) != "" && !strings.Contains(over, "time: ") {
		t.Errorf("a load that asks git about each brief keeps the budget: %q, %v", over, planted)
	}
}

// TestLoadBudgetOfATree holds the named repository to the same budget.
func TestLoadBudgetOfATree(t *testing.T) {
	root := os.Getenv(loadTree)
	if root == "" {
		t.Skip(loadTree + " names no repository")
	}
	c := costOf(t, root, 3, Load)
	t.Log(c)
	if over := c.over(); over != "" || c.briefs == 0 {
		t.Errorf("%d briefs; %s", c.briefs, over)
	}
}
