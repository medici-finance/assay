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

// TestLintClipsALongTriageStamp: what somebody pasted into a stamp by mistake does not reach a public log in full.
//
// regression: #10209
func TestLintClipsALongTriageStamp(t *testing.T) {
	const most = len("pr-review-desk") // the longest role
	long := strings.Repeat("pasted-text-", 20)
	for _, key := range []string{"triaged", "triaged-by", "triager-tier"} {
		for value, shown := range map[string]string{
			long:                        long[:most] + "…",
			strings.Repeat("é", most+1): strings.Repeat("é", most) + "…", // letters, not bytes
			strings.Repeat("x", most):   strings.Repeat("x", most),
		} {
			r := newRepo(t)
			r.write("docs/streams/intake/watching/I-an-idea-we-had.md", "---\nid: I-an-idea-we-had\ndate: 2029-11-01\ntitle: T\ndisposition: watching\n"+key+": "+value+"\n---\n")
			code, out, errs := r.run("--lint")
			if want := key + ` is "` + shown + `": want `; code != No || strings.Count(out+errs, want) != 1 {
				t.Errorf("%s: %s: exit %d, %q, want %q", key, value, code, out+errs, want)
			}
			if value == long && strings.Contains(out+errs, long[:most+1]) {
				t.Errorf("%s: more than %d letters of the value got out: %q", key, most, out+errs)
			}
		}
	}
}

// TestIntakeDebtIgnoresTheStamp: only the disposition says whether an idea was triaged.
func TestIntakeDebtIgnoresTheStamp(t *testing.T) {
	const stamp = "triaged: 2029-11-02\ntriaged-by: intake-desk\ntriager-tier: any\n"
	r := newRepo(t)
	for name, fields := range map[string]string{
		"new":              "disposition: new\n",
		"new-stamped":      "disposition: new\n" + stamp,
		"watching":         "disposition: watching\n",
		"watching-stamped": "disposition: watching\n" + stamp,
		"scoped":           "disposition: scoped\nscoped-to: alpha\n",
	} {
		r.write("docs/streams/intake/I-idea-"+name+".md", "---\nid: I-idea-"+name+"\ndate: 2029-11-01\ntitle: T\n"+fields+"---\n")
	}
	if code, out, errs := r.run("intake-debt", "--json"); code != Yes || !strings.Contains(out, `"untriaged": 2,`) {
		t.Errorf("exit %d, %q %q, want the two new ones, stamped or not", code, out, errs)
	}
}
