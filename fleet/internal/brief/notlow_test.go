package brief

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// A low-risk change stays inside the files that its brief names, whatever kind of file it is, and off the risk paths.
func TestNotLow(t *testing.T) {
	const front = "---\nbrief: a/1\nfiles: [a.go, docs/, k8s/, topology.yaml, .claude/, CLAUDE.md]\n---\n# B\n"
	for changed, want := range map[string]string{
		"a.go":                          "",
		"a.go docs/x.md":                "",
		"k8s/app/service.yaml":          "",
		"topology.yaml":                 "it changes topology.yaml, which says how work here is done or judged.",
		"docs/AGENTS.md":                "it changes docs/AGENTS.md, which says how work here is done or judged.",
		".claude/settings.json":         "it changes .claude/settings.json, which says how work here is done or judged.",
		"CLAUDE.md":                     "it changes CLAUDE.md, which says how work here is done or judged.",
		"docs/agents.md.txt":            "",
		"docs/topology.yaml":            "",
		"k8s/app/RBAC.yaml":             "it changes k8s/app/RBAC.yaml, which is a risk path.",
		"docs/Inner/x.md":               "it changes docs/Inner/x.md, which is a risk path.",
		"docs/inner2/x.md":              "",
		"docs/inner/x.md":               "it changes docs/inner/x.md, which is a risk path.",
		"b.go":                          "does not name: b.go.",
		"a_test.go":                     "does not name: a_test.go.",
		"README.md":                     "does not name: README.md.",
		"k8s/app/rbac.yaml":             "it changes k8s/app/rbac.yaml, which is a risk path.",
		"secrets/a.go":                  "does not name: secrets/a.go; it changes secrets/a.go, which is a risk path.",
		"1.go 2.go 3.go 4.go 5.go 6.go": "3.go, 4.go, 5.go, 1 more.",
	} {
		got := NotLow(front, strings.Fields(changed), []string{"docs/inner/"})
		if (got == "") != (want == "") || !strings.HasSuffix(got, want) || got != "" && !strings.HasPrefix(got, "Not low risk: ") {
			t.Errorf("%s: %q", changed, got)
		}
	}
	if got := NotLow("no list", []string{"a.go"}, nil); got == "" {
		t.Error("a brief that names no files has a low-risk change")
	}
}

func TestRiskPaths(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	g := newRepo(t)
	at := func(text string) string {
		if text == "" {
			return g.commit(tfiles{"a": "a\n"}, "without")
		}
		return g.commit(tfiles{"topology.yaml": text}, "with")
	}
	for _, c := range []struct{ text, want string }{
		{"", "[] <nil>"},
		{"repos:\n  - {slug: " + strings.ToUpper(repo) + ", risk_path_triggers: [money/]}\n  - {slug: acme/other, risk_path_triggers: [theirs/]}\n", "[money/] <nil>"},
		{"repos: [\n", "cannot be read"},
	} {
		got, err := RiskPaths(t.Context(), g.dir, at(c.text), repo)
		if s := fmt.Sprint(got, " ", err); !strings.Contains(s, c.want) || strings.HasPrefix(c.want, "cannot") != errors.Is(err, ErrRiskPaths) {
			t.Errorf("%q: %s", c.text, s)
		}
	}
	if _, err := RiskPaths(t.Context(), g.dir, "nothing", repo); err == nil || errors.Is(err, ErrRiskPaths) {
		t.Errorf("a commit that is not there: %v", err)
	}
}
