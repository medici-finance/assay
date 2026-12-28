package brief

import (
	"strings"
	"testing"
)

// A low-risk change stays inside the files that its brief names, whatever kind of file it is, and off the risk paths.
func TestNotLow(t *testing.T) {
	const front = "---\nbrief: a/1\nfiles: [a.go, docs/, k8s/]\n---\n# B\n"
	for changed, want := range map[string]string{
		"a.go":                          "",
		"a.go docs/x.md":                "",
		"k8s/app/service.yaml":          "",
		"b.go":                          "does not name: b.go.",
		"a_test.go":                     "does not name: a_test.go.",
		"README.md":                     "does not name: README.md.",
		"k8s/app/rbac.yaml":             "it changes k8s/app/rbac.yaml, which is a risk path.",
		"secrets/a.go":                  "does not name: secrets/a.go; it changes secrets/a.go, which is a risk path.",
		"1.go 2.go 3.go 4.go 5.go 6.go": "3.go, 4.go, 5.go, 1 more.",
	} {
		got := NotLow(front, strings.Fields(changed))
		if (got == "") != (want == "") || !strings.HasSuffix(got, want) || got != "" && !strings.HasPrefix(got, "Not low risk: ") {
			t.Errorf("%s: %q", changed, got)
		}
	}
	if got := NotLow("no list", []string{"a.go"}); got == "" {
		t.Error("a brief that names no files has a low-risk change")
	}
}
