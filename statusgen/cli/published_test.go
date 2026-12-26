package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// judgmentOf is a line of the log a desk keeps: this issue is to be repaired as it stands.
func judgmentOf(item, opened, evidence string) string {
	return `{"schema":"intake-handoff-v1","item":"` + item + `","opened":"` + opened + `","revision":1,"deciding_role":"intake-desk","disposition":"repair","delivered":false,"route":"repair",` +
		`"successor":"` + item + `","author_tier":"","external_role":"","required_action":"","wake_condition":"","evidence":"` + evidence + `","verification":null}` + "\n"
}

// withLog is the scan that also carries the judgments in the log to the board.
func withLog(t *testing.T, target, log string) []string {
	file := filepath.Join(t.TempDir(), "judgments.jsonl")
	if err := os.WriteFile(file, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{"--scan-issues", "--judgments", file, "--scan-target", target}
}

// A scan carries the judgment to the issue's file, and the board then offers the issue. A judgment of
// another event frees nothing, and the register of ideas says the same as before.
func TestAPublishedRepairIsOffered(t *testing.T) {
	const page, item, opened = "docs/streams/issue-loop/issue-77.md", "acme/app#77", "2026-10-25T12:00:00Z"
	r := loopRepo(t)
	r.write("docs/streams/INTAKE.md", "# Intake\n")
	r.write("docs/streams/intake/completed/I-a.md", "---\nid: I-a\ndate: 2026-10-25\ntitle: T\ndisposition: scoped\nscoped-to: issue #77\ntriaged: \"2026-10-25T12:00:00Z\"\ntriaged-by: intake-desk\ntriager-tier: strong\nhandoff: I-a.json\nhandoff-opened: \""+opened+"\"\n---\n")
	r.write("docs/streams/intake/completed/I-a.json", strings.Replace(judgmentOf("I-a", opened, item), `"successor":"I-a"`, `"successor":"`+item+`"`, 1))
	r.commit(checker, "an idea (#6)")
	open := r.snapshot(&tree.Forge{At: clock, Branches: tree.Read("main"), Issues: map[int]*tree.Issue{77: plainIssue(77, "a bug", "bug")}})
	register := func() (all string) {
		for _, name := range []string{"--intake-handoffs", "--intake-exits"} {
			code, out, errs := r.run(name, "--json")
			if code != Yes || !strings.Contains(out, "I-a") {
				t.Fatalf("%s: exit %d\n%s%s", name, code, out, errs)
			}
			all += out
		}
		return all + r.allUnder("docs/streams/intake")
	}
	offered := func(when string, want bool) {
		t.Helper()
		code, out, errs := r.run("queue", "--json", "--forge-snapshot", open)
		if code != Yes || strings.Contains(out, `"brief":"issue-loop/issue-77"`) != want {
			t.Errorf("%s, want it offered: %t: exit %d\n%s%s", when, want, code, out, errs)
		}
	}
	scan := func(call ...string) {
		t.Helper()
		if code, out, errs := r.run(append(call, "--forge-snapshot", open)...); code != Yes {
			t.Fatalf("the scan: exit %d\n%s%s", code, out, errs)
		}
	}
	was := register()
	if !strings.Contains(was, "observed") {
		t.Fatalf("the idea is not settled:\n%s", was)
	}
	scan("--scan-issues")
	offered("before anybody judged it", false)
	publish := withLog(t, "acme/app", judgmentOf(item, opened, item))
	scan(append(publish, "--dry-run")...)
	if strings.Contains(r.allUnder("docs"), "issue-77.handoff.json") {
		t.Error("a dry run published")
	}
	offered("after a dry run", false)
	scan(publish...)
	offered("after the scan", true)
	if now := register(); now != was {
		t.Errorf("the register was\n%s\nand is\n%s", was, now)
	}
	files := r.allUnder("docs")
	scan(publish...)
	if now := r.allUnder("docs"); now != files {
		t.Errorf("a second scan changed\n%s\nto\n%s", files, now)
	}
	r.write(page, strings.Replace(r.read(page), opened, "2026-10-26T12:00:00Z", 1))
	offered("with a judgment of another event", false)
}

// Free text leaves the machine only for a repository that is marked private and that origin pushes to.
func TestFreeTextOnlyForAPrivateTarget(t *testing.T) {
	const private, public, unlisted, unmarked, home = "acme/agents", "acme/ledger", "acme/unlisted", "acme/plain", "acme/app"
	const web, user = "https://github.com/", "git" + "@"
	for name, c := range map[string]struct {
		target, origin, source string
		free                   bool
	}{
		"public":                               {public, web + public + ".git", home, false},
		"not listed":                           {unlisted, web + unlisted + ".git", home, false},
		"listed, not marked":                   {unmarked, web + unmarked + ".git", home, false},
		"private":                              {private, web + private + ".git", home, true},
		"private, by ssh":                      {private, user + "github.com:" + private + ".git", home, true},
		"private, by an ssh address":           {private, "ssh://" + user + "github.com/" + private + ".git", home, true},
		"public, an issue of a private one":    {public, web + public + ".git", private, false},
		"private, an issue of a public one":    {private, web + private + ".git", public, true},
		"private, origin is public":            {private, web + public + ".git", home, false},
		"private, origin is not listed":        {private, web + unlisted + ".git", home, false},
		"private, no origin":                   {private, "", home, false},
		"private, origin is a folder":          {private, "/some/local/path", home, false},
		"private, another host":                {private, "https://other.example/" + private + ".git", home, false},
		"private, another host by ssh":         {private, user + "other.example:" + private + ".git", home, false},
		"private, another host by ssh address": {private, "ssh://" + user + "other.example/" + private + ".git", home, false},
		"private, a name for a host":           {private, user + "work-alias:" + private + ".git", home, false},
		"private, another port":                {private, "https://github.com:8443/" + private + ".git", home, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := loopRepo(t)
			repo{T: t, dir: os.Getenv("HOME")}.write(".config/assay/roster.env", "ASSAY_BLESS_LOGIN=ada:20\nASSAY_TRUSTED_LOGINS=ada:20\nASSAY_HOME_REPO="+home+"\nASSAY_SCAN_REPOS="+home+"\nASSAY_ALLOWED_REPOS="+home+":private,"+private+":private,"+public+":public,"+unmarked+":ci\n")
			if r.git("remote", "set-url", "origin", c.origin); c.origin == "" {
				r.git("remote", "remove", "origin")
				r.git("update-ref", "refs/remotes/origin/main", "main")
			}
			item := func(n int) string { return fmt.Sprintf("%s#%d", c.source, n) }
			page := func(n int) string { return fmt.Sprintf("docs/streams/issue-loop/issue-%d.md", n) }
			for n := 1; n <= 3; n++ {
				r.write(page(n), fmt.Sprintf("---\nschema: placeholder-v1\nbrief: issue-loop/issue-%d\nissue: %[1]d\nrepo: %s\nwave: 0\nstatus: todo\ngate: model\nlabels: [bug]\n---\nSee the issue.\n", n, c.source))
			}
			waits := strings.NewReplacer(`"repair","delivered"`, `"external-prerequisite","delivered"`, `"route":"repair"`, `"route":"external"`, `"successor":"`+item(3)+`"`, `"successor":""`,
				`"external_role":""`, `"external_role":"human"`, `"required_action":""`, `"required_action":"rotate the signing key"`, `"wake_condition":""`, `"wake_condition":"the key has been rotated"`)
			const day = "2026-10-25T12:00:00Z"
			log := judgmentOf(item(1), day, "reproduced on staging last Tuesday") + judgmentOf(item(2), day, item(2)) + waits.Replace(judgmentOf(item(3), day, "F-needs-key-rotation"))
			seen := &tree.Forge{At: clock, Issues: map[int]*tree.Issue{}}
			for n := 1; n <= 3; n++ {
				seen.Issues[n] = plainIssue(n, "a bug", "bug")
			}
			_, out, errs := r.run(append(withLog(t, c.target, log), "--forge-snapshot", r.snapshot(seen))...)
			all := r.allUnder("docs")
			for n, want := range map[int]bool{1: c.free, 2: true, 3: c.free} {
				if got := strings.Contains(r.read(page(n)), fmt.Sprintf("handoff: issue-%d.handoff.json\n", n)); got != want {
					t.Errorf("issue %d published: %t, want %t\n%s%s", n, got, want, out, errs)
				}
			}
			for n, text := range map[int]string{1: "last Tuesday", 3: "rotate the signing key"} {
				if strings.Contains(all, text) != c.free || !c.free && !strings.Contains(errs, item(n)+": ") || strings.Contains(out+errs, text) {
					t.Errorf("%q is in the files: %t, want %t\n%s%s", text, !c.free, c.free, out, errs)
				}
			}
			if !c.free && (!strings.Contains(errs, item(1)+": evidence") || !strings.Contains(errs, item(3)+": required_action")) {
				t.Errorf("the fields are not named:\n%s", errs)
			}
		})
	}
}

// Without a target there is no scan with judgments at all.
func TestAJudgmentNeedsATarget(t *testing.T) {
	r := loopRepo(t)
	call := withLog(t, "", judgmentOf("acme/app#77", "2026-10-25T12:00:00Z", "last Tuesday"))
	was := r.allUnder("docs")
	if code, out, errs := r.run(append(call, "--forge-snapshot", r.snapshot(&tree.Forge{At: clock, Issues: map[int]*tree.Issue{77: plainIssue(77, "a bug", "bug")}}))...); code == Yes || out != "" ||
		!strings.Contains(errs, "--judgments and --scan-target go together") || r.allUnder("docs") != was {
		t.Errorf("exit %d\n%s%s", code, out, errs)
	}
}
