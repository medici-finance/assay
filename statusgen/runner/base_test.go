package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func (r repo) link(to, at string) {
	r.t.Helper()
	at = filepath.Join(r.dir, at)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		r.t.Fatal(err)
	}
}

func (r repo) remove(name string) {
	r.t.Helper()
	if err := os.Remove(filepath.Join(r.dir, name)); err != nil {
		r.t.Fatal(err)
	}
}

// A script that the work brought is missing before it, and that is the answer. Any other "not found"
// says nothing about the work.
func TestWhatTheDeliveryBrought(t *testing.T) {
	needNetns(t)
	const script = "#!/bin/sh\necho done\n"
	for name, c := range map[string]struct {
		run            string   // starts the script when empty
		files          []string // the script when nil
		before, brings map[string]string
		later          map[string]string
		folder, link   string // where these lead: the script's folder before the work, the script after it
		result, base   fact.Result
	}{
		"it is new":                  {result: fact.Pass, base: fact.Fail},
		"by a shell":                 {run: "bash tools/new.sh 2>&1", result: fact.Pass, base: fact.Fail},
		"it was there and ends so":   {before: map[string]string{"tools/new.sh": "#!/bin/sh\nexit 127\n"}, result: fact.Pass},
		"another exit":               {before: map[string]string{"tools/new.sh": "#!/bin/sh\nexit 3\n"}, result: fact.Pass, base: fact.Fail},
		"not of this brief":          {files: []string{"tools/other.sh"}, result: fact.Pass},
		"a folder of this brief":     {files: []string{"tools/"}, result: fact.Pass},
		"a pipe":                     {run: "./tools/new.sh | cat", result: fact.Pass},
		"two commands":               {run: "true && ./tools/new.sh", result: fact.Pass},
		"it does not pass":           {brings: map[string]string{"tools/new.sh": "#!/bin/sh\nexit 1\n"}, result: fact.Fail},
		"it came after the work":     {brings: map[string]string{"g": "x"}, later: map[string]string{"tools/new.sh": script}, result: fact.Pass},
		"it is a link":               {brings: map[string]string{"tools/real.sh": script}, link: "real.sh", files: []string{"tools/new.sh", "tools/real.sh"}, result: fact.Pass},
		"its folder is a link there": {folder: "/nowhere", result: fact.Pass},
		"its folder was a file":      {before: map[string]string{"tools": "x"}, result: fact.Pass}, // the shell ends with 126
		"a path that leads out":      {run: "../tree/tools/new.sh", files: []string{"../tree/tools/new.sh"}, result: fact.Pass},
	} {
		t.Run(name, func(t *testing.T) {
			rp := newRepo(t)
			put := func(files map[string]string) string {
				rp.commit(files)
				for f := range files {
					if filepath.Ext(f) == ".sh" {
						rp.git("update-index", "--chmod=+x", f)
					}
				}
				rp.git("commit", "--quiet", "--amend", "--allow-empty", "-m", "step")
				rp.git("checkout", "--quiet", "-f", "HEAD")
				return rp.git("rev-parse", "HEAD")
			}
			if c.before == nil {
				c.before = map[string]string{"f": "old"}
			}
			if c.brings == nil {
				c.brings = map[string]string{"tools/new.sh": script}
			}
			if c.folder != "" {
				rp.link(c.folder, "tools")
			}
			put(c.before)
			if c.folder != "" || c.before["tools"] != "" {
				rp.remove("tools")
			}
			if c.link != "" {
				rp.link(c.link, "tools/new.sh")
			}
			delivery := put(c.brings)
			head := delivery
			if c.later != nil {
				head = put(c.later)
			}
			if c.files == nil {
				c.files = []string{"tools/new.sh"}
			}
			if c.run == "" {
				c.run = "./tools/new.sh"
			}
			e, err := testRunner(t, rp).Run(t.Context(), Request{Brief: "s/01", Files: c.files, Checks: []fact.Check{one("1", "ci", c.run)}, Commit: head, Delivery: delivery, Base: []string{"1"}, By: verifier})
			if err != nil {
				t.Fatal(err)
			}
			if got := e.Run.Checks[0]; got.Result != c.result || got.Base != c.base {
				t.Errorf("%v, and before the work %v; want %v, %v", got.Result, got.Base, c.result, c.base)
			}
		})
	}
}

// A script under verify.d puts the question. The parent is asked with the same one, so that neither
// its absence there nor an older one of its name is an answer.
func TestTheParentIsAskedWithTheSameScript(t *testing.T) {
	needNetns(t)
	const at, lib = "docs/streams/s/verify.d/01.sh", "docs/streams/s/verify.d/lib.sh"
	for name, c := range map[string]struct {
		before map[string]string
		work   string
		linked bool
		base   fact.Result
	}{
		"the work was missing":     {before: map[string]string{"f": "old"}, work: "f", base: fact.Fail},
		"the work changes nothing": {before: map[string]string{"f": "new"}, work: "g", base: fact.Pass},
		"another one stood there":  {before: map[string]string{"f": "new", at: "exit 1\n"}, work: "g", base: fact.Pass},
		"its folder leads outside": {before: map[string]string{"f": "old"}, work: "f", linked: true, base: fact.Unknown},
	} {
		t.Run(name, func(t *testing.T) {
			rp, outside := newRepo(t), t.TempDir()
			if c.linked {
				rp.link(outside, "docs")
			}
			rp.commit(c.before)
			if c.linked {
				rp.remove("docs")
			}
			delivery := rp.commit(map[string]string{c.work: "new", at: ". \"$(dirname \"$0\")/lib.sh\"\nask\n", lib: "ask() { grep -qx new f; }\n"})
			e, err := testRunner(t, rp).Run(t.Context(), Request{Brief: "s/01", Files: []string{at}, Checks: []fact.Check{one("1", "ci", "bash "+at)}, Commit: delivery, Delivery: delivery, Base: []string{"1"}, By: verifier})
			if err != nil {
				t.Fatal(err)
			}
			if got := e.Run.Checks[0]; got.Result != fact.Pass || got.Base != c.base {
				t.Errorf("%v, and before the work %v; want %v", got.Result, got.Base, c.base)
			}
			if left, _ := os.ReadDir(outside); len(left) != 0 {
				t.Errorf("written outside: %v", left)
			}
		})
	}
}
