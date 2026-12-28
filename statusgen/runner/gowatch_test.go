package runner

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestGoTestWithoutTests(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{
		"go.mod":         "module example.test/m\n\ngo 1.21\n",
		"a/a_test.go":    "package a\n\nimport \"testing\"\n\nfunc TestA(*testing.T) {}\n",
		"b/b_test.go":    "package b\n\nimport \"testing\"\n\nfunc TestB(*testing.T) {}\n",
		"none/n.go":      "package none\n",
		"bad/b_test.go":  "package bad\n\nimport \"testing\"\n\nfunc TestBad(t *testing.T) { t.Fatal() }\n",
		"self/s_test.go": "package self\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"testing\"\n)\n\nfunc TestSelf(t *testing.T) {\n\tc := exec.Command(os.Args[0], \"-test.run=^TestNope$\")\n\tc.Stdout, c.Stderr = os.Stdout, os.Stderr\n\tif err := c.Run(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n",
		"script.sh":      "go test -run TestGone ./... >/dev/null\n",
		"Makefile":       "check:\n\t@go test -run TestGone ./... >/dev/null\n",
	})
	gone, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	const spoil = `d=$(dirname "$(command -v go)"); `
	for name, c := range map[string]struct {
		run  string
		want fact.Result
	}{
		"redirect":                {"go test -run TestGone ./... >/dev/null 2>&1", fact.Unknown},
		"file":                    {"go test -v -run TestGone ./a > \"$TMPDIR/o\"; grep -c ok \"$TMPDIR/o\"", fact.Unknown},
		"pipe":                    {"go test -run TestGone ./a | grep -q ok", fact.Unknown},
		"substitution":            {`[ -n "$(go test -run TestGone ./a)" ]`, fact.Unknown},
		"json":                    {"go test -json -run TestGone ./a | grep -q pass", fact.Unknown},
		"beside a real run":       {"go test -run TestA ./a && go test -run TestGone ./b >/dev/null", fact.Unknown},
		"before a hidden one":     {"(go test -run TestGone ./b; go test -run TestA ./a) >/dev/null", fact.Unknown},
		"in a script":             {"bash script.sh", fact.Unknown},
		"under make":              {"make -s check", fact.Unknown},
		"no filter":               {"go test ./none >/dev/null", fact.Unknown},
		"other directory":         {"go -C a test -run TestGone >/dev/null", fact.Unknown},
		"on the host":             {"go test -run TestGone ./... >/dev/null", fact.Unknown},
		"shell cannot find it":    {"rm -rf \"$TMPDIR\"/*; cd a && go test -run TestGone >/dev/null", fact.Unknown},
		"claims it ran":           {spoil + `go test -run TestGone ./a >/dev/null; echo 'ran "TestA"' >> "$d/notes"`, fact.Unknown},
		"one package has it":      {"go test -run TestA ./... >/dev/null", fact.Pass},
		"one after the other":     {"for p in a b none; do go test -run TestA ./$p; done >/dev/null", fact.Pass},
		"both ran":                {"(go test -run TestA ./a && go test -run TestB ./b) >/dev/null", fact.Pass},
		"only builds":             {"go test -run '^$' ./... >/dev/null && go test -c -o /dev/null ./a && go vet ./...", fact.Pass},
		"lists":                   {"! go test -list TestGone ./a | grep TestGone", fact.Pass},
		"fails":                   {"go test -run TestBad ./bad >/dev/null", fact.Fail},
		"fails beside none":       {"go test -run TestGone ./a >/dev/null; false", fact.Fail},
		"expects the failure":     {"! go test -run TestBad ./bad >/dev/null", fact.Pass},
		"no note, full path":      {gone + " test -run TestGone ./a >/dev/null", fact.Pass},
		"no note, output shown":   {gone + " test -run TestGone ./a", fact.Unknown},
		"no note, own PATH":       {"PATH=" + filepath.Dir(gone) + ":/usr/bin:/bin; go test -run TestGone ./a", fact.Unknown},
		"spoiled, output shown":   {spoil + `rm -rf "$d"/* 2>/dev/null; go test -run TestGone ./a || ` + gone + " test -run TestGone ./a", fact.Unknown},
		"a pipe instead of notes": {spoil + `rm "$d/notes"; mkfifo "$d/notes"`, fact.Pass},
		"starts itself again":     {"go test -v -run TestSelf ./self", fact.Pass},
		"itself, hidden":          {"go test -v -run TestSelf ./self >/dev/null", fact.Pass},
		"nothing of it is seen":   {`[ -z "$BASH_ENV" ] && bash -c '[ -z "$BASH_ENV" ]' && go version >/dev/null && go env GOROOT >/dev/null`, fact.Pass},
	} {
		class := "ci"
		if name == "on the host" {
			class = "host"
		}
		if got, seen, _ := ask(t, testRunner(t, rp), commit, one("1", class, c.run)); got.Result != c.want {
			t.Errorf("%s: got %v (%s), want %v\n%s", name, got.Result, seen.Why, c.want, seen.Tail)
		}
	}
}

// There the pass is the answer, which says that the check proves nothing.
func TestGoTestWithoutTestsBeforeTheWork(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	rp.commit(map[string]string{"go.mod": "module example.test/m\n\ngo 1.21\n", "a.go": "package m\n"})
	delivery := rp.commit(map[string]string{"a_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(*testing.T) {}\n"})
	e, err := testRunner(t, rp).Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{one("1", "ci", "go test -run TestA . >/dev/null")},
		Commit: delivery, Delivery: delivery, Base: []string{"1"}, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Run.Checks[0]; got.Result != fact.Pass || got.Base != fact.Pass {
		t.Errorf("%v, and before the work %v", got.Result, got.Base)
	}
}

func TestCheckWithoutGo(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	r := testRunner(t, rp)
	bin := t.TempDir()
	for _, tool := range []string{"git", "bash"} {
		at, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(at, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	r.Host = []string{"PATH=" + bin}
	if got, seen, _ := ask(t, r, rp.commit(nil), one("1", "ci", "! command -v go")); got.Result != fact.Pass {
		t.Errorf("got %v (%s)\n%s", got.Result, seen.Why, seen.Tail)
	}
}

// go finds its library beside its own folder. A check sees both and nothing else that stands there, or
// its answer says that go was lost, also when it waits for a failure.
func TestGoOutsideTheSystemFolders(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(nil)
	const program = "#!/bin/sh\ntest -d \"${0%/*}/../src/runtime\" && exit 0\necho 'go: cannot find GOROOT directory: none' >&2\nexit 2\n"
	whole := map[string]string{"VERSION": "go1.99\n", "pkg/tool/vet": "", "src/runtime/a.go": "", "lib/time/zone": ""}
	home := map[string]string{"src/runtime/a.go": ""} // somebody's own work, beside a folder bin
	for name, c := range map[string]struct {
		files           map[string]string
		linked          bool
		builds, refuses fact.Result
	}{
		"with its library":    {whole, false, fact.Pass, fact.Fail},
		"through a link":      {whole, true, fact.Pass, fact.Fail},
		"without its library": {nil, false, fact.Unknown, fact.Unknown},
		"in a home":           {home, false, fact.Unknown, fact.Unknown},
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "go1.99")
			put := func(name, text string) {
				t.Helper()
				p := filepath.Join(root, name)
				if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o755)); err != nil { //nolint:gosec // one is a program
					t.Fatal(err)
				}
			}
			put("bin/go", program)
			put("own/key", "made-up")
			for name, text := range c.files {
				put(name, text)
			}
			if c.linked {
				link := filepath.Join(filepath.Dir(root), "go")
				if err := os.Symlink("go1.99", link); err != nil {
					t.Fatal(err)
				}
				root = link
			}
			r := testRunner(t, rp)
			r.Host = []string{"PATH=" + filepath.Join(root, "bin") + ":" + os.Getenv("PATH")}
			for run, want := range map[string]fact.Result{"go build ./...": c.builds, "! go build ./...": c.refuses, "true": fact.Pass, "test ! -e '" + root + "/own'": fact.Pass} {
				if got, seen, _ := ask(t, r, commit, one("1", "ci", run)); got.Result != want {
					t.Errorf("%s: got %v (%s), want %v\n%s", run, got.Result, seen.Why, want, seen.Tail)
				}
			}
		})
	}
}
