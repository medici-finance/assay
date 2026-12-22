package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The container lane of the protected comparison (#9487): the host opens the
// bracket on an approved transition, the container runs the approved table at
// the delivery's first parent and at head with no Git metadata of the host and
// no forge, and the host closes it. Admission and approval are fakes; no
// container engine, real forge or network is used.
type containerCmp struct {
	transBracketFixture
	pack, log string
}

// containerComparison is hostComparison's fixture on the container bracket:
// row 1 greps for a line only the delivery adds, so it is red at the
// delivery's first parent and passes at head. The delivery adds no
// supplemental row, so the approved table is complete.
func containerComparison(t *testing.T, seed ...func(string)) containerCmp {
	t.Helper()
	isolateGit(t)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	c := newContainerFixture(t)
	f := contextHistoryFixture(t, nil, func(stage, body string) string {
		switch stage {
		case "original":
			body = strings.Replace(body, "`true`", "`grep -q '^live delivery$' "+vfBriefRel+"`", 1)
			body = strings.Replace(body, "| # | Command | Expect |", "| # | Command | Expect | Class |", 1)
			body = strings.Replace(body, "|---|---|---|", "|---|---|---|---|", 1)
			body = strings.Replace(body, "| exit 1 |", "| exit 1 | check:ci |", 1)
			body = strings.Replace(body, "| exit 0 |", "| exit 0 | check:ci |", 1)
		case "delivery":
			body = strings.Replace(body, "## Verify", "live delivery\n\n## Verify", 1)
			body = strings.Replace(body, "| 3 | `printf supplemental` | exit 0 |\n", "", 1)
		}
		return body
	}, nil, seed...)
	c.home, c.brief = f.root, f.path
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
	vfGit(t, f.root, vfMailVerifier, "update-ref", "refs/remotes/origin/main", f.amendment)
	putFile(t, c.check, hostReceipt(f))
	record := filepath.Join(t.TempDir(), "record.txt")
	putFile(t, record, f.descriptor+"\n")
	oldNow := nowFunc
	nowFunc = func() time.Time { v, _ := time.Parse(time.RFC3339, fixtureOpened); return v }
	t.Cleanup(func() { nowFunc = oldNow })
	return containerCmp{
		transBracketFixture: transBracketFixture{c, f, record},
		pack:                filepath.Join(t.TempDir(), "history.pack"),
		log:                 filepath.Join(canonicalPath(t.TempDir()), "base"),
	}
}

// openCmp opens the bracket on the approved transition and exports history.
func (f containerCmp) openCmp(t *testing.T) {
	t.Helper()
	r, diag := captureVerifyrun(t, []string{"--open-bracket", "--root", f.home, "--brief", f.brief, "--out", f.receipt, "--acceptance-record", f.record, "--acceptance-forge", "--history-out", f.pack})
	if r.code != 0 {
		t.Fatalf("open: %d %s", r.code, diag)
	}
}

// cmpArgs is the complete protected container comparison.
func (f containerCmp) cmpArgs() []string {
	return append(f.runArgs(), "--acceptance-record", f.record, "--fail-first",
		"--base", f.base, "--delivering-commit", f.delivery, "--base-log", f.log, "--history-pack", f.pack)
}

// inContainer runs args with the home's Git directory replaced by a pointer
// the container cannot follow and the forge poisoned, as the container sees
// the mounted home.
func (f containerCmp) inContainer(t *testing.T, args []string) (int, string) {
	t.Helper()
	gitdir := filepath.Join(f.home, ".git")
	hidden := filepath.Join(t.TempDir(), "git-metadata")
	if err := os.Rename(gitdir, hidden); err != nil {
		t.Fatal(err)
	}
	putFile(t, gitdir, "gitdir: /unmounted-host/git/worktrees/verifier\n")
	client := transitionClient
	transitionClient = func() *ghClient { t.Fatal("container read the forge"); return nil }
	r, diag := captureVerifyrun(t, args)
	transitionClient = client
	if err := os.Remove(gitdir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(hidden, gitdir); err != nil {
		t.Fatal(err)
	}
	return r.code, diag
}

// regression: #9487
func TestContainerProtectedBaseline(t *testing.T) {
	f := containerComparison(t)
	f.openCmp(t)
	if code, diag := f.inContainer(t, f.cmpArgs()); code != 0 {
		t.Fatalf("container: %d %s", code, diag)
	}
	body := getFile(t, f.witness)
	for _, want := range []string{f.descriptor, "Acceptance-Changes: 2=Command", "sh check.sh --no-pull",
		"base=" + ffShort(f.base) + " red rc=1", "delivering=" + ffShort(f.delivery),
		"output=sha256:", "log=row-000001.log", "pass exit=0 sandbox=container-netns"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in witness:\n%s", want, body)
		}
	}
	if _, err := os.Stat(filepath.Join(f.log, "row-000001.log")); err != nil {
		t.Fatal(err)
	}
	if code, diag := f.close(t, true); code != 0 {
		t.Fatalf("close: %d %s", code, diag)
	}
	if strings.Count(getFile(t, f.witness), admissionBracketPrefix) != 1 {
		t.Fatalf("close wrote no bracket:\n%s", getFile(t, f.witness))
	}
}

// swapFlag replaces the value following a flag.
func swapFlag(args []string, flag, value string) []string {
	out := slices.Clone(args)
	out[slices.Index(out, flag)+1] = value
	return out
}

// refusedRun fails the test unless the comparison is refused naming want,
// with no row run, no witness and no base log directory.
func (f containerCmp) refusedRun(t *testing.T, args []string, want string) {
	t.Helper()
	before := getFile(t, f.brief)
	code, diag := f.inContainer(t, args)
	if code == 0 || !strings.Contains(diag, want) {
		t.Fatalf("exit %d, want a refusal naming %q: %s", code, want, diag)
	}
	f.assertNothingRan(t, before)
	if _, err := os.Lstat(f.log); !os.IsNotExist(err) {
		t.Fatalf("a refused run made the base log directory: %v", err)
	}
}

// regression: #9487
func TestContainerCmpRefusals(t *testing.T) {
	const bare = "needs --history-pack, --base-log, --base and --delivering-commit"
	const unbound = "needs a receipt that records the delivery and its first parent"
	for _, c := range []struct {
		name, want string
		args       func(*testing.T, containerCmp) []string
	}{
		{"no history", bare, func(_ *testing.T, f containerCmp) []string {
			return withoutFlag(f.cmpArgs(), "--history-pack")
		}},
		{"no log", bare, func(_ *testing.T, f containerCmp) []string {
			return withoutFlag(f.cmpArgs(), "--base-log")
		}},
		{"no base", bare, func(_ *testing.T, f containerCmp) []string {
			return withoutFlag(f.cmpArgs(), "--base")
		}},
		{"no delivery", bare, func(_ *testing.T, f containerCmp) []string {
			return withoutFlag(f.cmpArgs(), "--delivering-commit")
		}},
		{"no record", "must both be present", func(_ *testing.T, f containerCmp) []string {
			return withoutFlag(f.cmpArgs(), "--acceptance-record")
		}},
		{"other record", "descriptor", func(t *testing.T, f containerCmp) []string {
			putFile(t, f.record, f.descriptor+"\n\n")
			return f.cmpArgs()
		}},
		{"other base", "exact first parent", func(_ *testing.T, f containerCmp) []string {
			return swapFlag(f.cmpArgs(), "--base", f.amendment)
		}},
		{"other delivery", "exact first parent", func(_ *testing.T, f containerCmp) []string {
			return swapFlag(f.cmpArgs(), "--delivering-commit", f.amendment)
		}},
		{"rows", "complete approved transition", func(_ *testing.T, f containerCmp) []string {
			return append(f.cmpArgs(), "--rows", "1")
		}},
		{"dry run", "complete approved transition", func(_ *testing.T, f containerCmp) []string {
			return append(f.cmpArgs(), "--dry-run")
		}},
		{"unbound receipt", unbound, func(t *testing.T, f containerCmp) []string {
			f.editReceipt(t, func(r *bracketReceipt) { r.Acceptance.Delivery, r.Acceptance.DeliveryParent = "", "" })
			return f.cmpArgs()
		}},
		{"other parent", "exact first parent", func(t *testing.T, f containerCmp) []string {
			f.editReceipt(t, func(r *bracketReceipt) { r.Acceptance.DeliveryParent = f.amendment })
			return f.cmpArgs()
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := containerComparison(t)
			f.openCmp(t)
			f.refusedRun(t, c.args(t, f), c.want)
		})
	}
	t.Run("weak tier", func(t *testing.T) {
		f := containerComparison(t)
		putFile(t, f.check, strings.Replace(getFile(t, f.check), "strong", "any", 1))
		f.openCmp(t)
		f.refusedRun(t, f.cmpArgs(), "require strong same-repository verifier admission")
	})
}

// regression: #9487
func TestContainerCmpOpen(t *testing.T) {
	open := func(f containerCmp, cache string, extra ...string) []string {
		return append([]string{"--open-bracket", "--root", f.home, "--brief", f.brief, "--out", f.receipt,
			"--acceptance-record", f.record, "--acceptance-forge", "--module-cache", cache, "--fail-first"}, extra...)
	}
	for _, c := range []struct {
		name, want string
		extra      func(containerCmp) []string
	}{
		{"no base", "needs --base and --delivering-commit", func(f containerCmp) []string {
			return []string{"--delivering-commit", f.delivery}
		}},
		{"no delivery", "needs --base and --delivering-commit", func(f containerCmp) []string {
			return []string{"--base", f.base}
		}},
		{"source", "needs --base and --delivering-commit", func(f containerCmp) []string {
			return []string{"--base", f.base, "--delivering-commit", f.delivery, "--source-acceptance"}
		}},
		{"other base", "needs a complete same-repository transition", func(f containerCmp) []string {
			return []string{"--base", f.amendment, "--delivering-commit", f.delivery}
		}},
		{"other delivery", "needs a complete same-repository transition", func(f containerCmp) []string {
			return []string{"--base", f.base, "--delivering-commit", f.amendment}
		}},
		{"short base", "needs a complete same-repository transition", func(f containerCmp) []string {
			return []string{"--base", ffShort(f.base), "--delivering-commit", f.delivery}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := containerComparison(t)
			dl := stubDownload(t)
			r, diag := captureVerifyrun(t, open(f, filepath.Join(t.TempDir(), "mc"), c.extra(f)...))
			if r.code == 0 || !strings.Contains(diag, c.want) {
				t.Fatalf("exit %d, want a refusal naming %q: %s", r.code, c.want, diag)
			}
			if _, err := os.Lstat(f.receipt); !os.IsNotExist(err) || len(dl.calls) != 0 {
				t.Fatalf("a refused open wrote a receipt or downloaded: %v %v", err, dl.calls)
			}
		})
	}
}

// A home with Go module roots: the open step downloads the first parent's
// modules too, and the whole comparison then runs and closes on that cache.
// regression: #9487
func TestContainerCmpModules(t *testing.T) {
	stubAmbient(t, t.TempDir())
	f := containerComparison(t, func(root string) {
		for path, body := range map[string]string{
			moduleRootsManifest: "tools/desk\n",
			"tools/desk/go.mod": "module example.com/desk\n\ngo 1.27.0\n\nrequire golang.org/x/text v0.43.0\n",
			"tools/desk/go.sum": "golang.org/x/text v0.43.0 h1:fixture=\ngolang.org/x/text v0.43.0/go.mod h1:fixture=\n",
		} {
			p := filepath.Join(root, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			putFile(t, p, body)
		}
	})
	stubDownload(t)
	cache := filepath.Join(t.TempDir(), "mc")
	r, diag := captureVerifyrun(t, []string{"--open-bracket", "--root", f.home, "--brief", f.brief, "--out", f.receipt,
		"--acceptance-record", f.record, "--acceptance-forge", "--history-out", f.pack,
		"--module-cache", cache, "--fail-first", "--base", f.base, "--delivering-commit", f.delivery})
	if r.code != 0 {
		t.Fatalf("open: %d %s", r.code, diag)
	}
	var receipt bracketReceipt
	if err := json.Unmarshal([]byte(getFile(t, f.receipt)), &receipt); err != nil {
		t.Fatal(err)
	}
	if mc := receipt.ModuleCache; mc == nil || mc.Base != f.base {
		t.Fatalf("receipt module cache %+v, want base %s", mc, f.base)
	}
	containerModuleEnv(t, cache)
	stubMountRO(t, true)
	if code, diag := f.inContainer(t, f.cmpArgs()); code != 0 {
		t.Fatalf("container: %d %s", code, diag)
	}
	if code, diag := f.close(t, true); code != 0 {
		t.Fatalf("close: %d %s", code, diag)
	}
}

// regression: #9487
func TestContainerCmpClose(t *testing.T) {
	for _, c := range []struct {
		name, want string
		edit       func(containerCmp, string) string
	}{
		{"other parent", "exact first-parent", func(f containerCmp, w string) string {
			return strings.Replace(w, "| base="+ffShort(f.base), "| base="+ffShort(f.amendment), 1)
		}},
		{"other delivery", "exact first-parent", func(f containerCmp, w string) string {
			return strings.Replace(w, "delivering="+ffShort(f.delivery), "delivering="+ffShort(f.amendment), 1)
		}},
		{"no log name", "every row needs its Base cell", func(_ containerCmp, w string) string {
			return strings.Replace(w, " log=row-000001.log", "", 1)
		}},
		{"unrun risk row", "exact first-parent", func(f containerCmp, w string) string {
			start := strings.Index(w, "| base="+ffShort(f.base)) + len("| ")
			end := start + strings.Index(w[start:], " |\n")
			return w[:start] + "base=- not-selected · head=" + f.amendment + w[end:]
		}},
		{"extra base run", "not risk-bearing", func(f containerCmp, w string) string {
			return strings.Replace(w, "base=- not-selected", "base="+ffShort(f.base)+" red rc=1", 1)
		}},
		{"dropped cell", "every row needs its Base cell", func(f containerCmp, w string) string {
			return strings.Replace(w, " base=- not-selected · head="+f.amendment+" |", "", 1)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := containerComparison(t)
			f.openCmp(t)
			if code, diag := f.inContainer(t, f.cmpArgs()); code != 0 {
				t.Fatalf("container: %d %s", code, diag)
			}
			witness := getFile(t, f.witness)
			edited := c.edit(f, witness)
			if edited == witness {
				t.Fatalf("the edit changed nothing:\n%s", witness)
			}
			putFile(t, f.witness, edited)
			before := getFile(t, f.brief)
			code, diag := f.close(t, true)
			if code == 0 || !strings.Contains(diag, "protected container comparison:") || !strings.Contains(diag, c.want) {
				t.Fatalf("exit %d, want the comparison to refuse naming %q: %s", code, c.want, diag)
			}
			if getFile(t, f.witness) != edited || getFile(t, f.brief) != before {
				t.Fatal("a refused close wrote")
			}
		})
	}
}

// The in-run recheck reads the mounted brief and descriptor again.
// regression: #9487
func TestContainerCmpRecheck(t *testing.T) {
	for _, name := range []string{"table", "descriptor", "plan"} {
		t.Run(name, func(t *testing.T) {
			f := containerComparison(t)
			f.openCmp(t)
			var receipt bracketReceipt
			if err := json.Unmarshal([]byte(getFile(t, f.receipt)), &receipt); err != nil {
				t.Fatal(err)
			}
			verify, _, err := briefSections(f.brief)
			if err != nil {
				t.Fatal(err)
			}
			plan, descriptor, _, why := containerAcceptance(receipt, f.record, verify, "")
			if why != "" {
				t.Fatal(why)
			}
			c := &containerBaseline{receipt: receipt, record: f.record, path: f.brief, descriptor: descriptor, plan: plan}
			switch name {
			case "table":
				putFile(t, f.brief, strings.Replace(getFile(t, f.brief), "| # | Command", "| # |  Command changed", 1))
			case "descriptor":
				putFile(t, f.record, f.descriptor+"\n\n")
			case "plan":
				c.plan.DeliveryParent = f.amendment
			}
			if err := c.recheck(nil, nil); err == nil || !strings.Contains(err.Error(), "plan or approval changed") {
				t.Fatalf("recheck: %v", err)
			}
		})
	}
}
