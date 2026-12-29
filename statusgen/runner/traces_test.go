package runner

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// No check sees what another one left, and none can change what the runner hands to the next.
func TestNoCheckSeesWhatAnotherLeft(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	shared := t.TempDir()
	leaves := `for d in . "$HOME" "$TMPDIR" "$GOCACHE" SHARED; do test ! -e "$d/mark" && mkdir "$d/mark" || exit 1; done`
	inside, outside := strings.ReplaceAll(leaves, "SHARED", "/var/tmp /dev/shm"), strings.ReplaceAll(leaves, "SHARED", shared)
	for name, c := range map[string]struct {
		class, first, second string
		want                 fact.Result
	}{
		"contained":                {"ci", inside, inside, fact.Pass},
		"not contained":            {"host", outside, outside, fact.Pass},
		"without write permission": {"host", "mkdir -p " + shared + "/mark/in; chmod 0 " + shared + "/mark/in", outside, fact.Pass},
		"a file that was there":    {"host", "echo 2 > " + shared + "/own; touch -d 2001-01-01 " + shared + "/own", "true", fact.Unknown},
		"a file taken away":        {"host", "rm " + shared + "/own", "true", fact.Unknown},
		"the modules":              {"host", `rmdir "$GOMODCACHE"`, "true", fact.Unknown},
		"put among the modules":    {"host", `mkdir "$GOMODCACHE/x"`, `test ! -e "$GOMODCACHE/x"`, fact.Pass},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(shared, "own"), []byte("1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			r := testRunner(t, rp)
			r.CacheSeed, r.Swept, r.Grant = "", []string{shared}, []string{"network"}
			first, second := one("1", c.class, c.first), one("2", c.class, c.second)
			if c.class == "host" { // or it would be contained
				first.Needs, second.Needs = r.Grant, r.Grant
			}
			e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{first, second}, Commit: commit, By: verifier})
			if err != nil {
				t.Fatal(err)
			}
			if got := e.Run.Checks; got[0].Result != c.want || got[1].Result != c.want {
				t.Errorf("%+v", got)
			}
			if exists(filepath.Join(shared, "mark")) {
				t.Error("it is still there")
			}
		})
	}
}

// Each check of a service gets a new one, before the work as well.
func TestFreshService(t *testing.T) {
	rp := newRepo(t)
	rp.commit(map[string]string{"f": "old"})
	delivery := rp.commit(map[string]string{"f": "new"})
	creates := one("1", "service", `mkdir "$ASSAY_TEST_POSTGRES_DSN/table"`)
	creates.Env = "service:pg:ASSAY_TEST_POSTGRES_DSN"
	again := creates
	again.ID = "2"
	no := errors.New("no")
	for name, c := range map[string]struct {
		none               bool
		up, down           error
		first, other, base fact.Result
		started            int
	}{
		"new each time":        {first: fact.Pass, other: fact.Pass, base: fact.Pass, started: 3},
		"none is started here": {none: true, first: fact.Pass, other: fact.Fail},
		"it does not start":    {up: no, started: 1},
		"it does not stop":     {down: no, started: 1},
	} {
		t.Run(name, func(t *testing.T) {
			r, shared := testRunner(t, rp), t.TempDir()
			started, running := 0, 0
			lane := Lane{Sandbox: None{}, Target: "pg"}
			if !c.none {
				lane.Fresh = func(context.Context) (string, func() error, error) {
					if started++; running != 0 {
						t.Error("the one before still runs")
					}
					running++
					at := filepath.Join(shared, "pg") // left there by down, for the runner to clear
					return at, func() error { running--; return c.down }, errors.Join(c.up, os.Mkdir(at, 0o755))
				}
			}
			r.Lanes["service"] = lane
			r.Swept, r.Grant, r.Host = []string{shared}, []string{"ASSAY_TEST_POSTGRES_DSN"}, append(r.Host, "ASSAY_TEST_POSTGRES_DSN="+t.TempDir())
			e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{creates, again}, Commit: delivery, Delivery: delivery, Base: []string{"1"}, By: verifier})
			if err != nil {
				t.Fatal(err)
			}
			got := e.Run.Checks
			if got[0].Result != c.first || got[1].Result != c.other || got[0].Base != c.base || started != c.started {
				t.Errorf("%d started: %+v", started, got)
			}
			if exists(filepath.Join(shared, "pg")) {
				t.Error("its files are still there")
			}
		})
	}
}

// Every object is named by its content on the way into the runner's own repository. One that was
// exchanged does not arrive, wherever in the history it lies.
func TestExchangedObjects(t *testing.T) {
	for name, what := range map[string]string{"nothing": "", "a file": "HEAD:f", "a file before the work": "HEAD^:f", "a file that is gone since": "HEAD^:gone",
		"a tree": "HEAD^{tree}", "a commit": "HEAD^"} {
		t.Run(name, func(t *testing.T) {
			rp := newRepo(t)
			rp.commit(map[string]string{"f": "old", "gone": "x", "d/e": "e"})
			rp.remove("gone")
			head := rp.commit(map[string]string{"f": "new"})
			if what != "" {
				id, other := rp.git("rev-parse", what), rp.git("rev-parse", "HEAD:d/e")
				at := func(id string) string { return filepath.Join(rp.dir, ".git", "objects", id[:2], id[2:]) }
				switch rp.git("cat-file", "-t", id) {
				case "tree":
					other = rp.git("rev-parse", "HEAD:d")
				case "commit":
					other = head
				}
				b, err := os.ReadFile(at(other))
				if err != nil {
					t.Fatal(err)
				}
				if err := errors.Join(os.Remove(at(id)), os.WriteFile(at(id), b, 0o444)); err != nil {
					t.Fatal(err)
				}
			}
			dir := t.TempDir()
			if err := received(t.Context(), rp.dir, dir, head, ""); (err == nil) != (what == "") {
				t.Errorf("%v", err)
			}
		})
	}
}

// A module is taken from a given cache only as go.sum has it, whatever stands unpacked beside it.
func TestModulesOfAGivenCache(t *testing.T) {
	needNetns(t)
	cache, mods := t.TempDir(), t.TempDir()
	at := filepath.Join(cache, "cache", "download", "golang.org", "x", "none", "@v")
	put := func(name string, b []byte) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, b, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	const mod = "module golang.org/x/none\n"
	pack := func(body string) {
		put(filepath.Join(at, "v0.1.0.mod"), []byte(mod))
		put(filepath.Join(at, "v0.1.0.info"), []byte(`{"Version":"v0.1.0"}`))
		f, err := os.Create(filepath.Join(at, "v0.1.0.zip"))
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for n, b := range map[string]string{"go.mod": mod, "a.go": body} {
			w, err := z.Create("golang.org/x/none@v0.1.0/" + n)
			if err == nil {
				_, err = w.Write([]byte(b))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(z.Close(), f.Close()); err != nil {
			t.Fatal(err)
		}
	}
	const right, wrong = "package none\n\nconst Is = \"right\"\n", "package none\n\nconst Is = \"wrong\"\n"
	pack(right)
	if err := quiet(mods); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "mod", "download", "-json", "golang.org/x/none@v0.1.0")
	cmd.Dir = mods
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + mods, "GOPROXY=file://" + filepath.Join(cache, "cache", "download"), "GOSUMDB=off", "GOMODCACHE=" + mods, "GOFLAGS=-modcacherw"}
	out, err := cmd.Output()
	var sum struct{ Sum, GoModSum string }
	if err := errors.Join(err, json.Unmarshal(out, &sum)); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"go.mod": pub, "go.sum": "golang.org/x/none v0.1.0 " + sum.Sum + "\ngolang.org/x/none v0.1.0/go.mod " + sum.GoModSum + "\n",
		"main.go": "package main\n\nimport \"golang.org/x/none\"\n\nfunc main() { print(none.Is) }\n"})
	r := testRunner(t, rp)
	r.ModCache = cache
	put(filepath.Join(cache, "golang.org", "x", "none@v0.1.0", "a.go"), []byte(wrong))
	run := one("1", "ci", "go run . 2>&1", fact.Expect{Kind: "stdout", Value: "right"})
	// On a host Go could write among the modules, and that would end the run.
	build := one("2", "host", `go build golang.org/x/none && grep -c right "$(go list -f '{{.Dir}}' golang.org/x/none)/a.go"`, fact.Expect{Kind: "stdout", Value: "1"})
	again := build
	again.ID, build.Needs, again.Needs, r.Grant = "3", []string{"network"}, []string{"network"}, []string{"network"}
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{run, build, again}, Commit: commit, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range e.Run.Checks {
		if got.Result != fact.Pass || (got.Sandbox == "none") != (i > 0) {
			t.Errorf("%+v", got)
		}
	}
	pack(wrong)
	for what, sums := range map[string]map[string]string{
		"no go.sum": nil, "an empty one": {"go.sum": ""}, "only its go.mod": {"go.sum": "golang.org/x/none v0.1.0/go.mod " + sum.GoModSum + "\n"},
	} {
		rp := newRepo(t)
		files := map[string]string{"go.mod": pub, "main.go": "package main\n\nimport \"golang.org/x/none\"\n\nfunc main() { print(none.Is) }\n"}
		maps.Copy(files, sums)
		r := testRunner(t, rp)
		r.ModCache = cache
		got, seen, _ := ask(t, r, rp.commit(files), one("1", "ci", "go run -mod=mod . 2>&1", fact.Expect{Kind: "exit", Value: "0"}))
		if got.Result != fact.Unknown || !strings.Contains(seen.Why, "golang.org/x/none@v0.1.0") {
			t.Errorf("%s, and a module of the given cache was believed: %+v %+v", what, got, seen)
		}
	}
	if got, seen, _ := ask(t, r, commit, one("1", "ci", "true")); got.Result != fact.Unknown || got.Exit != nil {
		t.Errorf("a check ran beside a changed module: %+v %+v", got, seen)
	}
}
