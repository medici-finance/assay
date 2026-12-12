package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/confinement/testfixture"
)

func fixtureGOROOT(t *testing.T) string {
	t.Helper()
	b, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// regression: #8684
func TestOfflineGoRow(t *testing.T) {
	physical := func(path string) string {
		d, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	root, cache, tools := physical(t.TempDir()), physical(t.TempDir()), fixtureGOROOT(t)
	write := func(dir, name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(cache, "go.mod", "module example.invalid/local\n\ngo 1.22\n")
	write(cache, "value.go", "package local\nconst Value=42\n")
	write(root, "go.mod", fmt.Sprintf("module example.invalid/check\n\ngo 1.22\nrequire example.invalid/local v1.0.0\nreplace example.invalid/local => %q\n", cache))
	write(root, "offline_test.go", `package check
import ("testing";"example.invalid/local")
func TestValue(t *testing.T) { if local.Value!=42 {t.Fatal(local.Value)} }
`)
	cfg, err := parseVerdictFlags([]string{"--root", root, "--go-root", tools, "--module-cache", cache, "--unsigned-out", filepath.Join(t.TempDir(), "payload")})
	if err != nil {
		t.Fatal(err)
	}
	exit, out := cfg.execFn()(root, `test "$HOME" != "$PWD" && test "$GOPROXY" = off && test -r "$GOMODCACHE/value.go" && test ! -w "$GOMODCACHE/value.go" && go test -count=1 .`)
	if testfixture.MissingBubblewrap(t) {
		if exit != couldNotRunExit || out != "cannot isolate verifier row" {
			t.Fatalf("missing backend: %d %s", exit, out)
		}
		return
	}
	if exit != 0 || !strings.Contains(out, "ok") {
		t.Fatalf("offline go test: exit %d: %s", exit, out)
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 2 {
		t.Fatalf("row left build state in checkout: %v %v", files, err)
	}
}

// regression: #8684
func TestOfflineGoInputs(t *testing.T) {
	if _, err := parseVerdictFlags([]string{"--unsigned-out", "payload", "--go-root", fixtureGOROOT(t)}); err == nil {
		t.Fatal("accepted incomplete Go inputs")
	}
	work := t.TempDir()
	if (offlineGo{root: fixtureGOROOT(t), cache: work}).valid(work) {
		t.Fatal("accepted writable cache in checkout")
	}
}
