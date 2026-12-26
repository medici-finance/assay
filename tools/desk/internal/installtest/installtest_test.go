package installtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The hooks come from the test's own folder, and from nowhere once it is empty.
func TestHooksComeFromTheOwnFolder(t *testing.T) {
	old, git := readHookConfig, resolveGit
	t.Cleanup(func() { readHookConfig, resolveGit = old, git })
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	defer Install()()
	if plan, err := deskkit.HookDryRunLine(deskkit.HookBeforeRun); err != nil || plan != "HOOK before_run: none" {
		t.Fatalf("an empty installation: %q, %v", plan, err)
	}
	made, err := filepath.Glob(filepath.Join(os.TempDir(), "desk-install-*"))
	if err != nil || len(made) != 1 {
		t.Fatalf("folders made: %v, %v", made, err)
	}
	if err := os.Mkdir(filepath.Join(made[0], "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(made[0], "etc", "hooks.yaml"), []byte("before_run: exit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if plan, err := deskkit.HookDryRunLine(deskkit.HookBeforeRun); err != nil || plan != "HOOK before_run: would run" {
		t.Fatalf("a hook in the own folder: %q, %v", plan, err)
	}
	if git, err := resolveGit(); err != nil || filepath.Base(git) != "git" {
		t.Fatalf("git: %q, %v", git, err)
	}
}

// Everything but the namespace is still the real rule.
func TestOwnedByKeepsTheRule(t *testing.T) {
	dir, me := t.TempDir(), uint32(os.Getuid())
	file := filepath.Join(dir, "tool")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := OwnedBy(me)(file); err != nil {
		t.Skipf("the folders above the temporary one do not pass here: %v", err)
	}
	if err := OwnedBy(me + 1)(file); err == nil {
		t.Error("another owner was accepted")
	}
	if err := os.Chmod(file, 0o622); err != nil {
		t.Fatal(err)
	}
	if err := OwnedBy(me)(file); err == nil {
		t.Error("a file that others may write was accepted")
	}
}

func TestOnlyTestsUseIt(t *testing.T) {
	const self = "github.com/medici-finance/assay/tools/desk/internal/installtest"
	users := 0
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.Contains(p, "testdata") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			if strings.Trim(i.Path.Value, `"`) != self {
				continue
			}
			if users++; !strings.HasSuffix(p, "_test.go") {
				t.Errorf("%s is no test and imports %s", p, self)
			}
		}
		return nil
	})
	if err != nil || users == 0 {
		t.Errorf("%d files import it, %v", users, err)
	}
}
