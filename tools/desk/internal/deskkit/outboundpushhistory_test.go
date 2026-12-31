package deskkit

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// obHistory builds a branch "work" from main in a fresh checkout and returns the push of it.
func obHistory(t *testing.T, build func(p *obPushRepo)) (*obPushRepo, func(repo string) error) {
	t.Helper()
	p := newObPushRepo(t)
	p.git("checkout", "-q", "-b", "work")
	build(p)
	return p, func(repo string) error {
		return OutboundCheckPush(OutboundPush{Dir: p.dir, Repo: repo, Base: "main", Head: "work", Branch: "work", Role: "worker"})
	}
}

// put commits one file.
func (p *obPushRepo) put(rel, body string) {
	p.t.Helper()
	p.write(rel, body)
	p.git("add", rel)
	p.git("commit", "-q", "-m", "change a file")
}

// rev is the short name of a revision, as a refusal gives it.
func (p *obPushRepo) rev(name string) string {
	p.t.Helper()
	cmd := exec.Command("git", "rev-parse", name)
	cmd.Dir = p.dir
	out, err := cmd.Output()
	if err != nil {
		p.t.Fatal(err)
	}
	return shortHash(strings.TrimSpace(string(out)))
}

// A push publishes every new commit, so on a target that is not known-private a text that one
// commit brings is refused although a later commit takes it out again and the net diff is clean.
//
// regression: #5186
func TestOutboundConformancePushHistory(t *testing.T) {
	withheld := "about " + obWithheld + "\n"
	mail := "ask " + obEmailOutside + "\n"
	for _, c := range []struct {
		name, rule, at string
		build          func(p *obPushRepo)
	}{
		{"a line", RuleWithheldIdentifier, "notes.txt:2", func(p *obPushRepo) {
			p.put("notes.txt", "one\n"+withheld)
			p.git("tag", "bad")
			p.put("notes.txt", "one\n")
		}},
		{"personal data", RulePIIEmail, "notes.txt:1", func(p *obPushRepo) {
			p.put("notes.txt", mail)
			p.git("tag", "bad")
			p.git("rm", "-q", "notes.txt")
			p.git("commit", "-q", "-m", "remove a file")
			p.put("other.txt", "one\n")
		}},
		{"everything reverted", RuleWithheldIdentifier, "notes.txt:1", func(p *obPushRepo) {
			p.put("notes.txt", withheld)
			p.git("tag", "bad")
			p.git("revert", "--no-edit", "HEAD")
			p.git("commit", "-q", "--amend", "-m", "take it back")
		}},
		{"a path", RuleWithheldIdentifier, "path:1", func(p *obPushRepo) {
			p.put(obWithheld+".txt", "one\n")
			p.git("tag", "bad")
			p.git("mv", obWithheld+".txt", "plain.txt")
			p.git("commit", "-q", "-m", "rename a file")
		}},
		{"a branch merged in", RuleWithheldIdentifier, "side.txt:1", func(p *obPushRepo) {
			p.git("checkout", "-q", "-b", "side")
			p.put("side.txt", withheld)
			p.git("tag", "bad")
			p.put("side.txt", "one\n")
			p.git("checkout", "-q", "work")
			p.put("mine.txt", "one\n")
			p.git("merge", "-q", "--no-ff", "-m", "merge a branch", "side")
		}},
		{"written by a merge", RuleWithheldIdentifier, "mine.txt:3", func(p *obPushRepo) {
			p.put("mine.txt", "one\ntwo\n")
			p.git("checkout", "-q", "main")
			p.put("theirs.txt", "one\n")
			p.git("checkout", "-q", "work")
			p.git("merge", "-q", "--no-ff", "--no-commit", "main")
			p.write("mine.txt", "one\ntwo\n"+withheld)
			p.git("add", "mine.txt")
			p.git("commit", "-q", "-m", "merge main")
			p.git("tag", "bad")
			p.put("mine.txt", "one\ntwo\n")
		}},
		{"a file added by a merge", RuleWithheldIdentifier, "path:1", func(p *obPushRepo) {
			p.put("mine.txt", "one\n")
			p.git("checkout", "-q", "main")
			p.put("theirs.txt", "one\n")
			p.git("checkout", "-q", "work")
			p.git("merge", "-q", "--no-ff", "--no-commit", "main")
			p.write(obWithheld+".txt", "one\n")
			p.git("add", obWithheld+".txt")
			p.git("commit", "-q", "-m", "merge main")
			p.git("tag", "bad")
			p.git("rm", "-q", obWithheld+".txt")
			p.git("commit", "-q", "-m", "remove a file")
		}},
		{"a root commit", RuleWithheldIdentifier, "notes.txt:1", func(p *obPushRepo) {
			p.git("checkout", "-q", "--orphan", "root")
			p.put("notes.txt", withheld)
			p.git("tag", "bad")
			p.put("notes.txt", "one\n")
			p.git("checkout", "-q", "work")
			p.git("merge", "-q", "--allow-unrelated-histories", "-m", "merge a root", "root")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			obRoster(t)
			t.Setenv(EnvWithheldIdentifiers, obWithheld)
			p, push := obHistory(t, c.build)
			for _, target := range []string{obPublic, obUnknown} {
				err := push(target)
				if ExitCodeOf(err) != ExitRefused {
					t.Fatalf("%s: %v, want a refusal", target, err)
				}
				for _, want := range []string{c.rule, " at " + c.at + " ", "(file write to ", "Commit " + p.rev("bad") + " brings it"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("%s: %q is not in %v", target, want, err)
					}
				}
			}
			if err := push(obPrivate); err != nil {
				t.Errorf("a private target reads the net diff only: %v", err)
			}
			// The commit's text has the rules of any other: only personal data can be overridden.
			prev := currentOutboundContext()
			t.Cleanup(func() { SetOutboundContext(prev) })
			SetOutboundContext(OutboundContext{Tool: "conformance", Verb: "push", OverrideReason: "a reviewed false positive"})
			if err := push(obPublic); (err == nil) != (c.rule == RulePIIEmail) {
				t.Errorf("with an override: %v", err)
			}
		})
	}
}

// What the base already has is not the push's: neither its own commits nor what a merge of it
// carries over is read again. A clean history passes.
//
// regression: #5186
func TestOutboundConformancePushHistorySkipsBase(t *testing.T) {
	obRoster(t)
	t.Setenv(EnvWithheldIdentifiers, obWithheld)
	_, push := obHistory(t, func(p *obPushRepo) {
		p.put("mine.txt", "one\ntwo\n")
		p.put("both.txt", "mine\n")
		p.git("checkout", "-q", "main")
		p.put("theirs.txt", "about "+obWithheld+"\n")
		p.put(obWithheld+".txt", "one\n")
		p.put("both.txt", "about "+obWithheld+"\n")
		p.git("checkout", "-q", "work")
		p.git("merge", "-q", "--no-ff", "--no-commit", "-X", "ours", "main")
		p.write("both.txt", "about "+obWithheld+"\nmine\n") // both sides kept
		p.git("add", "both.txt")
		p.git("commit", "-q", "-m", "merge main")
		p.put("mine.txt", "one\n")
	})
	for _, target := range []string{obPublic, obUnknown, obPrivate} {
		if err := push(target); err != nil {
			t.Errorf("%s: %v", target, err)
		}
	}
}

// A commit whose files cannot be read is no pass on a public target, though the net diff is
// complete; a finding in what can be read is still the refusal.
//
// regression: #5186
func TestOutboundConformancePushHistoryUnread(t *testing.T) {
	for _, line := range []string{"one\n", "about " + obWithheld + "\n"} {
		obRoster(t)
		t.Setenv(EnvWithheldIdentifiers, obWithheld)
		p, push := obHistory(t, func(p *obPushRepo) {
			p.write("other.txt", line)
			p.git("add", "other.txt")
			p.put("lost.txt", "a text of its own\n")
			p.git("tag", "lost")
			p.put("other.txt", "two\n")
			p.put("lost.txt", "three\n")
		})
		cmd := exec.Command("git", "rev-parse", "lost:lost.txt")
		cmd.Dir = p.dir
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		id := strings.TrimSpace(string(out))
		if err := os.Remove(filepath.Join(p.dir, ".git", "objects", id[:2], id[2:])); err != nil {
			t.Fatal(err)
		}
		want := ExitUnverifiable
		if line != "one\n" {
			want = ExitRefused
		}
		err = push(obPublic)
		var de *DeskError
		if !errors.As(err, &de) || ExitCodeOf(err) != want {
			t.Errorf("%q: %v, want exit %d", line, err, want)
		}
		if err := push(obPrivate); err != nil {
			t.Errorf("private: %v", err)
		}
	}
}
