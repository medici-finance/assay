package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// TestLintNamesAWrongTriager: who triaged an idea is a role of the closed set, never a login.
func TestLintNamesAWrongTriager(t *testing.T) {
	const good = "triaged: \"2029-11-02T10:00:00Z\"\ntriaged-by: driver\ntriager-tier: strong\n"
	says := map[string]string{
		good:                          "",
		"":                            "", // the three fields came later
		"triaged: 2029-11-02\n":       "",
		"triaged: last tuesday\n":     `triaged is "last tuesday": `,
		"triaged-by: alice-dev\n":     `triaged-by is "alice-dev": want a role, not a person: one of the-desk, `,
		"triaged-by: reviewer-desk\n": `triaged-by is "reviewer-desk": want a role, not a person: one of the-desk, `,
		"triager-tier: oak-7\n":       `triager-tier is "oak-7": want one of any, strong`,
		"triaged-by: Driver\ntriager-tier: any\n": `triaged-by is "Driver": `,
	}
	for _, role := range tree.Triagers() {
		says[strings.Replace(good, "driver", role, 1)] = ""
	}
	for _, name := range []string{"review-desk", "pr-review-desk"} { // the new name and the old one
		if !slices.Contains(tree.Triagers(), name) {
			t.Errorf("%s is no role any more", name)
		}
	}
	for fields, want := range says {
		r := newRepo(t)
		r.write("docs/streams/intake/watching/I-an-idea-we-had.md", "---\nid: I-an-idea-we-had\ndate: 2029-11-01\ntitle: T\ndisposition: watching\n"+fields+"---\n")
		code, out, errs := r.run("--lint")
		var got []string
		for l := range strings.Lines(out + errs) {
			if strings.Contains(l, "I-an-idea-we-had") {
				got = append(got, l)
			}
		}
		if want == "" && (len(got) != 0 || code != Yes) || want != "" && (len(got) != 1 || code != No || !strings.Contains(got[0], want)) {
			t.Errorf("%q: exit %d, it says %q, want %q", fields, code, got, want)
		}
	}
}
