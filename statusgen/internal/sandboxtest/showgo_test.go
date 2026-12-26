package sandboxtest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShowGo(t *testing.T) {
	put := func(root string, library bool) (bin string) {
		bin = filepath.Join(root, "bin")
		dirs := []string{bin}
		if library {
			dirs = append(dirs, filepath.Join(root, "src", "runtime"))
		}
		for _, d := range dirs {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(bin, "go"), nil, 0o755); err != nil { //nolint:gosec // it stands for a program
			t.Fatal(err)
		}
		return bin
	}
	whole, bare, none := t.TempDir(), t.TempDir(), t.TempDir()
	inWhole, inBare := put(whole, true), put(bare, false)
	list := func(d ...string) (out string) {
		for i, one := range d {
			if i > 0 {
				out += string(filepath.ListSeparator)
			}
			out += one
		}
		return out
	}
	for name, c := range map[string]struct{ path, want string }{
		"its folder comes first":      {list(none, inWhole), list(whole, none, inWhole)},
		"the first go counts":         {list(inBare, inWhole), list(inBare, inWhole)},
		"a go without its library":    {list(inBare), list(inBare)},
		"no go":                       {list(none), list(none)},
		"the first of two whole ones": {list(inWhole, inBare), list(whole, inWhole, inBare)},
	} {
		t.Setenv("PATH", c.path)
		if err := ShowGo(); err != nil {
			t.Fatal(err)
		}
		if got := os.Getenv("PATH"); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
