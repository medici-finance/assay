package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Through the program itself, as a desk and as the job run it: an app that takes a label off puts
// nothing on the board, a person does, and a forge that cannot say who it was puts nothing there.
func TestAHoldThroughTheProgram(t *testing.T) {
	bin, none := t.TempDir(), t.TempDir() // none has git and no deskread
	buildInto(t, bin)
	if at, err := exec.LookPath("git"); err != nil || os.Symlink(at, filepath.Join(none, "git")) != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(bin, "statusgen"), filepath.Join(none, "statusgen")); err != nil { // it asks only the deskread beside it
		t.Fatal(err)
	}
	stub := `#!/bin/sh
say() { echo '{"schema":1,"items":[{"repo":"acme/app","number":'"$n"','"$1"'}]}'; }
who='"author":{"login":"ada","id":20,"type":"User"}'
case "$*" in *app#3*) n=3 ;; *) n=9 ;; esac
case "$1" in
issues) echo '{"schema":1,"repos":[{"repo":"acme/app","issues":[{"number":9,"title":"a wish","state":"open","labels":[],"createdAt":"2029-12-01T00:00:00Z",'"$who"'}]}]}' ;;
issue) say '"issue":{"state":"open","title":"a wish","body":"please","labels":[],'"$who"'}' ;;
comments) if [ "$n" = 3 ]; then say '"comments":[{"databaseId":77,"authorLogin":"ada","authorId":20,"authorType":"User","body":"R-7 approved","createdAt":"2029-12-01T00:00:00Z","updatedAt":"2029-12-01T00:00:00Z"}]'; else say '"comments":[]'; fi ;;
trust) say '"trust":{"bodyHistoryKnown":true}' ;;
label-events) [ -n "$OFF" ] || { echo "deskread: refused: unknown kind" >&2; exit 5; }
	say '"labelEvents":{"complete":true,"events":[{"label":"needs-decision","createdAt":"2029-12-02T00:00:00Z","actorLogin":"worker[bot]","actorId":11},{"label":"needs-decision","removed":true,"createdAt":"2029-12-03T00:00:00Z",'"$OFF"'}]}' ;;
*) echo "deskread: refused: $1" >&2; exit 5 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	const page = "docs/streams/issue-loop/issue-9.md"
	const over = "---\nschema: placeholder-v1\nbrief: issue-loop/issue-9\nissue: 9\nrepo: acme/app\nwave: 0\nstatus: done\ngate: model\nresolved: issue-close\n---\nSee issue #9 — the issue body is the spec.\n"
	for lane, args := range map[string][]string{"watched": {"--scan-issues"}, "unattended": {"--transcribe-scan"}} {
		for name, c := range map[string]struct {
			off, path string
			opened    bool
			says      string
		}{
			"an app took it off":    {`"actorLogin":"worker[bot]","actorId":11`, bin, false, "label-removal-hold: NOT "},
			"a person took it off":  {`"actorLogin":"ada","actorId":20`, bin, true, ""},
			"the kind is not known": {"", bin, false, "could-not-check"},
			"no program to ask":     {`"actorLogin":"ada","actorId":20`, none, false, ""},
		} {
			for how, was := range map[string]string{"new": "", "done": over} {
				is := lane + ", " + name + ", " + how
				r := newRepo(t)
				jobRoster(t)
				if lane == "watched" {
					t.Setenv("GITHUB_ACTIONS", "")
				}
				t.Setenv("ASSAY_HOME_REPO", "acme/app")
				t.Setenv("ASSAY_SCAN_REPOS", "acme/app")
				t.Setenv("STATUSGEN_SCAN_PRIMARY_OK", "1")
				repo{T: t, dir: os.Getenv("HOME")}.write(".config/assay/roster.env", "ASSAY_BLESS_LOGIN=ada:20\nASSAY_TRUSTED_LOGINS=ada:20\nASSAY_HOME_REPO=acme/app\nASSAY_SCAN_REPOS=acme/app\n")
				r.write("docs/streams/issue-loop/README.md", "---\nstream: issue-loop\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# issue-loop\n")
				r.write("docs/streams/issue-flow/rulings.md", "# Rulings\n\n## R-7\n\n**Sign-off:** https://github.com/acme/app/issues/3#issuecomment-77\n")
				if was != "" {
					r.write(page, was)
				}
				cmd := exec.Command(filepath.Join(c.path, "statusgen"), append([]string{"--root", r.dir}, args...)...)
				cmd.Env = append(os.Environ(), "PATH="+c.path+string(filepath.ListSeparator)+"/usr/bin"+string(filepath.ListSeparator)+"/bin", "OFF="+c.off)
				raw, _ := cmd.CombinedOutput()
				out := string(raw)
				now, err := os.ReadFile(filepath.Join(r.dir, page))
				if opened := err == nil && strings.Contains(string(now), "\nstatus: todo\n"); opened != c.opened || !c.opened && string(now) != was {
					t.Errorf("%s: open work %v\n%s\n%s", is, opened, now, out)
				}
				if !strings.Contains(out, c.says) || c.opened && strings.Contains(out, "label-removal-hold") {
					t.Errorf("%s: it does not say %q\n%s", is, c.says, out)
				}
			}
		}
	}
}
