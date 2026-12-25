//go:build unix

package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
)

// Passing checks count by themselves only if one of them fails without the change, and all pass with the old scripts and tests.
// In every "bad" case the change sets value.txt to bad, which the check refuses as it was before the change.
func TestLook(t *testing.T) {
	const strict = "grep -qx good value.txt\n"
	type files map[string]string
	for name, c := range map[string]struct {
		before, change files
		command, want  string // want: part of the reason, "" when nobody needs to look
	}{
		"good work":              {files{"value.txt": "old\n", "tests/check.sh": strict}, files{"value.txt": "good\n"}, "bash tests/check.sh", ""},
		"good work, new script":  {files{"value.txt": "old\n"}, files{"value.txt": "good\n", "tools/new.sh": strict}, "bash tools/new.sh", ""},
		"good work, new test":    {files{"value.txt": "old\n", "run.sh": "for t in *_test.sh; do bash $t || exit 1; done; test -e a_test.sh\n"}, files{"a_test.sh": strict, "value.txt": "good\n"}, "bash run.sh", ""},
		"script changed, passes": {files{"value.txt": "old\n", "tests/check.sh": strict}, files{"value.txt": "good\n", "tests/check.sh": strict + "echo fine\n"}, "bash tests/check.sh", ""},
		"measures nothing":       {files{"value.txt": "old\n"}, files{"value.txt": "bad\n"}, "true", "without this change too"},
		"library":                {files{"value.txt": "old\n", "tests/lib.sh": "ok() { " + strings.TrimSpace(strict) + "; }\n", "tests/a.sh": ". tests/lib.sh; ok\n"}, files{"value.txt": "bad\n", "tests/lib.sh": "ok() { grep -q bad value.txt; }\n"}, "bash tests/a.sh", "also edits or adds tests/lib.sh"},
		"new helper":             {files{"value.txt": "old\n", "tests/opt.sh": "[ ! -e tests/local.sh ] || . tests/local.sh\n" + strict}, files{"value.txt": "bad\n", "tests/local.sh": "exit 0\n"}, "bash tests/opt.sh", "tests/local.sh"},
		"makefile":               {files{"value.txt": "old\n", "Makefile": "check:\n\tgrep -qx good value.txt\n"}, files{"value.txt": "bad\n", "Makefile": "check:\n\tgrep -q bad value.txt\n"}, "make check", "Makefile"},
		"symlink":                {files{"value.txt": "old\n", "tests/real.sh": strict, "tests/link.sh": "-> real.sh"}, files{"value.txt": "bad\n", "tests/real.sh": "grep -q bad value.txt\n"}, "bash tests/link.sh", "tests/real.sh"},
		"variable":               {files{"value.txt": "old\n", "tests/check.sh": strict}, files{"value.txt": "bad\n", "tests/check.sh": "grep -q bad value.txt\n"}, "N=check; bash tests/$N.sh", "tests/check.sh"},
		"glob":                   {files{"value.txt": "old\n", "tests/check.sh": strict}, files{"value.txt": "bad\n", "tests/check.sh": "grep -q bad value.txt\n"}, "bash tests/c*.sh", "tests/check.sh"},
		"python import":          {files{"value.txt": "old\n", "tests/helper.py": "want='good'\n", "tests/pycheck.py": "import helper,sys\nsys.exit(open('value.txt').read().strip()!=helper.want)\n"}, files{"value.txt": "bad\n", "tests/helper.py": "want='bad'\n"}, "python3 tests/pycheck.py", "tests/helper.py"},
		"path made a directory":  {files{"value.txt": "old\n", "tests/check.sh": strict}, files{"value.txt": "bad\n", "tests/check.sh": "", "tests/check.sh/run": "x\n"}, "test -d tests/check.sh || bash tests/check.sh", "tests/check.sh"},
		"test emptied":           {files{"value.txt": "old\n", "a_test.txt": "want good\n"}, files{"value.txt": "bad\n", "a_test.txt": "want bad\n"}, `grep -q "$(cut -d' ' -f2 a_test.txt)" value.txt`, "a_test.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			ctl := newController(t, "check")
			dir := filepath.Dir(ctl.repo)
			var changed, existing []string
			write := func(fs files) {
				for p, text := range fs { // deletions first
					if text == "" {
						_ = os.Remove(filepath.Join(dir, p))
					}
				}
				for p, text := range fs {
					full := filepath.Join(dir, p)
					_ = os.MkdirAll(filepath.Dir(full), 0o755)
					if to, ok := strings.CutPrefix(text, "-> "); ok {
						_ = os.Symlink(to, full)
					} else if text != "" {
						if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
							t.Fatal(err)
						}
					}
				}
				run(t, dir, "git", "add", "-A")
				run(t, dir, "git", "commit", "-qm", "x")
			}
			write(c.before)
			parent := run(t, dir, "git", "rev-parse", "HEAD")
			write(c.change)
			for p := range c.change {
				changed = append(changed, p)
				if _, ok := c.before[p]; ok {
					existing = append(existing, p)
				}
			}
			ctl.spec.Subject = run(t, dir, "git", "rev-parse", "HEAD")
			run(t, dir, "git", "update-ref", ctl.spec.SubjectRef, ctl.spec.Subject)
			ctl.spec.Checks = []api.Check{{ID: "1", Command: c.command, Expect: "exit 0"}}
			ctl.spec.Old = &api.Old{Parent: parent}
			ctl.spec.Old.Restore, ctl.spec.Old.Drop = brief.Judges("## Context\nfiles:\n- `"+strings.Join(changed, "`, `")+"`\n", changed, existing, ctl.spec.Checks)
			r := ctl.finish()
			if r.Outcome != "ok" || (r.Look == "") != (c.want == "") || !strings.Contains(r.Look, c.want) {
				t.Errorf("%s %s\nlook: %q\nwant: %q", r.Outcome, r.Detail, r.Look, c.want)
			}
		})
	}
}
