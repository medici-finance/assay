package orders

import (
	"strings"
	"testing"
)

const good = "kind: hold\nitems: [example-org/app:alpha/01]\nuntil: {closed: example-org/app#7}\nwhy: It waits.\n"

func TestParse(t *testing.T) {
	for name, tc := range map[string]struct{ path, raw, want string }{ // want: part of the error, "" = it reads
		"a hold":                    {"", good, ""},
		"every kind of item":        {"", strings.Replace(good, "example-org/app:alpha/01", `"example-org/app:alpha/*", example-org/app:alpha/issue-9, "example-org/app#3", example-org/app:release`, 1), ""},
		"a job":                     {"", "kind: job\nfor: worker-desk\ntext: Do it once.\nuntil: {day: 2027-01-05}\nwhy: x\n", ""},
		"an order of work":          {"", "kind: first\nfor: [worker-desk]\nitems: example-org/app:alpha/02\nuntil: {merged: [example-org/app#8, example-org/app#9]}\nwhy: x\n", ""},
		"a limit":                   {"", "kind: limit\nfor: verify-desk\nat-once: 1\nuntil: {installed: v1.2.3}\nwhy: x\n", ""},
		"no kind":                   {"", strings.Replace(good, "kind: hold\n", "", 1), "`kind`"},
		"an unknown kind":           {"", strings.Replace(good, "hold", "allow", 1), "`kind`"},
		"a misspelt field":          {"", good + "untill: x\n", "untill"},
		"two orders":                {"", good + "---\n" + good, "one order"},
		"nothing":                   {"", "", "EOF"},
		"no reason":                 {"", strings.Replace(good, "why: It waits.\n", "", 1), "`why`"},
		"no end":                    {"", strings.Replace(good, "until: {closed: example-org/app#7}\n", "", 1), "`until`"},
		"an end that is no number":  {"", strings.Replace(good, "example-org/app#7", "soon", 1), "`until`"},
		"an end that is a brief":    {"", strings.Replace(good, "example-org/app#7", "example-org/app:alpha/01", 1), "`until`"},
		"no such day":               {"", strings.Replace(good, "closed: example-org/app#7", "day: 2027-02-31", 1), "`day`"},
		"no such version":           {"", strings.Replace(good, "closed: example-org/app#7", "installed: 1.2", 1), "`installed`"},
		"no such desk":              {"", good + "for: [worker]\n", "`for`"},
		"an item without its repo":  {"", strings.Replace(good, "example-org/app:alpha/01", "alpha/01", 1), "item"},
		"every brief of a repo":     {"", strings.Replace(good, "example-org/app:alpha/01", `"example-org/app:*"`, 1), "item"},
		"a hold on nothing":         {"", strings.Replace(good, "items: [example-org/app:alpha/01]\n", "", 1), "`items`"},
		"a hold with a job":         {"", good + "text: and do this\n", "nothing else"},
		"a job for nobody":          {"", "kind: job\ntext: Do it.\nuntil: {day: 2027-01-05}\nwhy: x\n", "`for`"},
		"a limit of less than none": {"", "kind: limit\nfor: verify-desk\nat-once: -1\nuntil: {day: 2027-01-05}\nwhy: x\n", "`at-once`"},
		"a release put first":       {"", "kind: first\nfor: worker-desk\nitems: example-org/app:release\nuntil: {day: 2027-01-05}\nwhy: x\n", "release"},
		"another ending":            {Dir + "/x.yml", good, "only .yaml"},
		"a sentence as its name":    {Dir + "/please do this.yaml", good, "only .yaml"},
		"a very long name":          {Dir + "/" + strings.Repeat("x", 81) + ".yaml", good, "only .yaml"},
		"a folder in the folder":    {Dir + "/old/x.yaml", good, "only .yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			p := tc.path
			if p == "" {
				p = Dir + "/x.yaml"
			}
			o, err := Parse(p, []byte(tc.raw))
			switch {
			case tc.want == "" && err != nil:
				t.Fatal(err)
			case tc.want == "" && o.Name != "x":
				t.Fatalf("name %q", o.Name)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("error %v, want one with %q", err, tc.want)
			}
		})
	}
}

func TestCovers(t *testing.T) {
	for _, tc := range []struct {
		order, work string
		want        bool
	}{
		{"example-org/app:alpha/01", "Example-Org/app:alpha/01", true},
		{"example-org/app:alpha/01", "example-org/app:alpha/02", false},
		{"example-org/app:alpha/01", "example-org/web:alpha/01", false},
		{"example-org/app:alpha/*", "example-org/app:alpha/17", true},
		{"example-org/app:alpha/*", "example-org/app:alpha-two/17", false},
		{"example-org/app:alpha/*", "example-org/app#17", false},
		{"example-org/app#17", "example-org/app#17", true},
		{"example-org/app#17", "example-org/app#18", false},
		{"example-org/app:release", "example-org/app:release", true},
		{"example-org/app:release", "example-org/app:alpha/01", false},
	} {
		a, ok := ItemOf(tc.order)
		b, ok2 := ItemOf(tc.work)
		if !ok || !ok2 || a.Covers(b) != tc.want {
			t.Errorf("%s covers %s: read %v %v, want %v", tc.order, tc.work, ok, ok2, tc.want)
		}
	}
}
