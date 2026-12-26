package runner

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// A login that is here and was not granted is had by the next run. Only one that is missing may be
// left to a person, and the record says so with its word.
func TestNotGrantedIsNotMissing(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	bare, kept, glab := t.TempDir(), t.TempDir(), t.TempDir()
	for _, p := range []string{kept + "/.config/gh/hosts.yml", glab + "/.config/glab-cli/config.yml"} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		needs []string
		env   string
		host  []string
		grant []string
		lacks string

		class, target string
	}{
		"no login":                   {needs: []string{needs.Forge}, lacks: fact.LacksLogin},
		"an empty login":             {needs: []string{needs.Forge}, host: []string{"GH_TOKEN="}, lacks: fact.LacksLogin},
		"a login that is not given":  {needs: []string{needs.Forge}, host: []string{"GH_TOKEN=abcdefgh"}},
		"only the place of a login":  {needs: []string{needs.Forge}, host: []string{"GH_HOST=forge.example"}, lacks: fact.LacksLogin},
		"granted, and no login":      {needs: []string{needs.Forge}, grant: []string{needs.Forge}, lacks: fact.LacksLogin},
		"the network":                {needs: []string{needs.Network}},
		"an engine that is named":    {needs: []string{needs.Containers}, host: []string{"DOCKER_HOST=tcp://127.0.0.1:1"}},
		"a login in a file":          {needs: []string{needs.Forge}, host: []string{"HOME=" + kept}},
		"a login of glab":            {needs: []string{needs.Forge}, host: []string{"HOME=" + glab}},
		"a login kept elsewhere":     {needs: []string{needs.Forge}, host: []string{"GH_CONFIG_DIR=" + kept + "/.config/gh"}},
		"granted, but in a file":     {needs: []string{needs.Forge}, host: []string{"HOME=" + kept}, grant: []string{needs.Forge}},
		"a variable that is not set": {env: "host:lab:ASSAY_TEST_X", grant: []string{"ASSAY_TEST_X"}},
		"no lane":                    {env: "service:lab", class: "service"},
		"a lane that says nothing":   {env: "host:lab", target: "-"},
		"another machine":            {env: "host:lab", target: "attic", lacks: fact.LacksMachine},
		"a variable not given":       {env: "host:lab:ASSAY_TEST_X", host: []string{"ASSAY_TEST_X=1"}},
	} {
		r := testRunner(t, rp)
		r.Lanes = map[string]Lane{"host": {Sandbox: None{}, Target: strings.TrimPrefix(cmp.Or(c.target, "lab"), "-")}}
		r.Host = slices.DeleteFunc(slices.Clone(r.Host), func(kv string) bool {
			return slices.ContainsFunc(append([]string{"HOME", "GH_CONFIG_DIR", "GLAB_CONFIG_DIR"}, needs.ForgeLogins...), func(n string) bool { return len(kv) > len(n) && kv[:len(n)+1] == n+"=" })
		})
		r.Host, r.Grant = append(append(r.Host, "HOME="+bare), c.host...), c.grant
		check := one("1", cmp.Or(c.class, "host"), "true")
		if check.Needs = c.needs; c.env != "" {
			check.Env = c.env
		}
		got, seen, _ := ask(t, r, commit, check)
		if got.Result != fact.Held || got.Blocker == nil || got.Blocker.Lacks != c.lacks {
			t.Errorf("%s: %s %+v, want held and %q", name, got.Result, seen.Blocker, c.lacks)
		}
	}
}
