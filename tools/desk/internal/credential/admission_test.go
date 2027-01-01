package credential

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Callers with one admission share what was read from the forge, so anything that leaves a doubt
// about it is no admission at all.
func TestCachedAdmission(t *testing.T) {
	const perms = `{"pull_requests":"read","issues":"read"}`
	type files struct{ name, held, perms, owner string }
	whole := files{"worker-token-42", "tok", perms, "worker Acme\n"}
	for name, tc := range map[string]struct {
		change   func(*files)
		permsAge time.Duration // how much older the permissions are than the token
		token    string
		want     bool
	}{
		"whole":                          {want: true, token: "tok"},
		"another token in the file":      {token: "tok", change: func(f *files) { f.held = "next" }},
		"no token asked about":           {change: func(f *files) { f.held = "" }},
		"no installation in the name":    {token: "tok", change: func(f *files) { f.name = "worker-token" }},
		"an installation that is a word": {token: "tok", change: func(f *files) { f.name = "worker-token-4x" }},
		"no permissions":                 {token: "tok", change: func(f *files) { f.perms = "" }},
		"empty permissions":              {token: "tok", change: func(f *files) { f.perms = "{}" }},
		"damaged permissions":            {token: "tok", change: func(f *files) { f.perms = `{"issues":` }},
		"permissions of the last token":  {token: "tok", permsAge: time.Second},
		"no owner":                       {token: "tok", change: func(f *files) { f.owner = "" }},
	} {
		t.Run(name, func(t *testing.T) {
			f := whole
			if tc.change != nil {
				tc.change(&f)
			}
			path := filepath.Join(t.TempDir(), f.name)
			now := time.Now()
			for _, file := range []struct {
				path, text string
				at         time.Time
			}{{path, f.held, now}, {PermsPath(path), f.perms, now.Add(-tc.permsAge)}, {path + ".owner", f.owner, now}} {
				if file.text == "" && file.path != path {
					continue
				}
				if err := os.WriteFile(file.path, []byte(file.text), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(file.path, file.at, file.at); err != nil {
					t.Fatal(err)
				}
			}
			got := CachedAdmission(path, tc.token)
			if (got != "") != tc.want {
				t.Errorf("admission %q, want one: %v", got, tc.want)
			}
		})
	}
}
