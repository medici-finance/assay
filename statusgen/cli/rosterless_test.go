package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A lint inside a check finds a copy of the roster of this machine. Where there is none, the check is
// not answered, even if it expects the very exit of a lint that finds no roster. What the lint says of
// an entry is masked, as the output of a check can reach a public log and its last line the record.
func TestALintInsideACheck(t *testing.T) {
	r := newRepo(t)
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "statusgen"), "..").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(filepath.ListSeparator)+os.Getenv("PATH"))
	path := "docs/streams/alpha/brief-01-one.md"
	r.write(path, strings.Replace(r.read(path), "checks:\n", `checks:
  - {id: lint, class: host, env: host, run: "statusgen --lint --root .", expect: [{kind: exit, value: "5"}]}
  - {id: last, class: host, env: host, run: "nosuchtool 2>/dev/null || { statusgen --lint --root . 2>&1 | grep -m1 'has no account id' >&2; exit 127; }", expect: [{kind: exit, value: "0"}]}
  - {id: other, class: host, env: host, run: "exit 5", expect: [{kind: exit, value: "5"}]}
`, 1))
	r.commit(worker, "ask for it")
	repo{T: t, dir: os.Getenv("HOME")}.write(fact.RosterFile, "ASSAY_HUMAN_LOGIN_MAP=secretname:secretlogin\n")
	verify := func(want string, flags ...string) string {
		t.Helper()
		_, out, errs := r.run(append([]string{"verifyrun", "alpha/01", "--sandbox", "none"}, flags...)...)
		if !strings.Contains(out+errs, want) || !strings.Contains(out+errs, "other: pass") {
			t.Errorf("no %q:\n%s%s", want, out, errs)
		}
		return out + errs
	}
	said := verify("lint: fail")
	_, name, _ := strings.Cut(said, "record: ")
	name, _, _ = strings.Cut(name, "\n")
	for where, text := range map[string]string{"output": said, "record": r.read(name)} {
		if strings.Contains(text, "secret") || !strings.Contains(text, "masked in CI") {
			t.Errorf("the %s:\n%s", where, text)
		}
	}
	if err := os.Remove(filepath.Join(os.Getenv("HOME"), fact.RosterFile)); err != nil {
		t.Fatal(err)
	}
	verify("lint: unknown it asks who is trusted", "--dry-run")
}
