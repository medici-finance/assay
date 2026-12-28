package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var statusgenCall = regexp.MustCompile("statusgen((?: +[^ `|;&)]+)+)")

// dropped returns the calls in a text that use a command or a flag statusgen no longer has.
func dropped(text string) (calls []string) {
	gone := map[string]bool{}
	for _, x := range replaced {
		for _, n := range strings.Fields(x.names) {
			gone[n] = gone[n] || x.in == ""
		}
	}
	for _, m := range statusgenCall.FindAllStringSubmatch(text, -1) {
		for i, w := range strings.Fields(m[1]) {
			name, flag := strings.CutPrefix(w, "-")
			name, _, _ = strings.Cut(strings.Trim(strings.TrimPrefix(name, "-"), ".,:"), "=")
			if gone[name] && (flag || i == 0) {
				calls = append(calls, strings.TrimSpace(m[0]))
			}
		}
	}
	return calls
}

// TestTheSkillsNameNoDroppedCommand: the plugin tells a role what to call, and a dropped command
// only answers that it is gone.
func TestTheSkillsNameNoDroppedCommand(t *testing.T) {
	read := 0
	err := filepath.WalkDir("../../plugins/assay", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		b, err := os.ReadFile(p)
		read++
		for _, c := range dropped(string(b)) {
			t.Errorf("%s: %s", p, c)
		}
		return err
	})
	if err != nil || read == 0 {
		t.Fatalf("%d files read: %v", read, err)
	}
	plant := "Run `statusgen context recheck` or `statusgen --root . --owed-issues`, then `statusgen lint --root context`."
	if got := dropped(plant); len(got) != 2 {
		t.Errorf("the plants give %q", got)
	}
}
