package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// probeProgram returns a script that records that it ran and passes its input through, and a
// check that it never did.
func probeProgram(t *testing.T) (script string, neverRan func(when string)) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the probe program is a POSIX shell script")
	}
	dir := t.TempDir()
	script = filepath.Join(dir, "program")
	marker := filepath.Join(dir, "ran")
	writeFile(t, script, "#!/bin/sh\necho ran >> '"+marker+"'\ncat\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	return script, func(when string) {
		t.Helper()
		if ran, err := os.ReadFile(marker); !os.IsNotExist(err) {
			t.Errorf("%s ran a program only the judged tree names: %q (%v)", when, ran, err)
		}
	}
}

// staleStat gives a tracked file a time the index does not record, so status hashes it.
func staleStat(t *testing.T, file string) {
	t.Helper()
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(file, past, past); err != nil {
		t.Fatal(err)
	}
}

// armFilter names script as the clean filter of every file through the given config scope.
func armFilter(t *testing.T, tree, script string, scope ...string) {
	t.Helper()
	attrs := filepath.Join(filepath.Dir(script), "attributes")
	writeFile(t, attrs, "* filter=probe\n")
	for _, kv := range [][2]string{{"core.attributesFile", attrs}, {"filter.probe.clean", script}} {
		mustGit(t, tree, append(append([]string{"config"}, scope...), kv[0], kv[1])...)
	}
	staleStat(t, filepath.Join(tree, "README.md"))
}

// configProbes are the per-worktree settings that make a later git read run a program, or load
// configuration that can.
var configProbes = []struct {
	name, key string
	arm       func(t *testing.T, rt, script string)
}{
	{"clean filter", "core.attributesfile", func(t *testing.T, rt, script string) { armFilter(t, rt, script, "--worktree") }},
	{"filter process", "filter.probe.process", func(t *testing.T, rt, script string) {
		mustGit(t, rt, "config", "--worktree", "filter.probe.process", script)
		armFilter(t, rt, script, "--worktree")
		mustGit(t, rt, "config", "--worktree", "--unset", "filter.probe.clean")
	}},
	{"fsmonitor", "core.fsmonitor", func(t *testing.T, rt, script string) {
		mustGit(t, rt, "config", "--worktree", "core.fsmonitor", script)
	}},
	{"hooks", "core.hookspath", func(t *testing.T, rt, script string) {
		hooks := filepath.Join(filepath.Dir(script), "hooks")
		body, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(hooks, "post-index-change"), string(body))
		if err := os.Chmod(filepath.Join(hooks, "post-index-change"), 0o755); err != nil {
			t.Fatal(err)
		}
		mustGit(t, rt, "config", "--worktree", "core.hooksPath", hooks)
		staleStat(t, filepath.Join(rt, "README.md"))
	}},
	{"include", "include.path", func(t *testing.T, rt, script string) {
		extra := filepath.Join(filepath.Dir(script), "extra")
		mustGit(t, rt, "config", "--file", extra, "filter.probe.clean", script)
		attrs := filepath.Join(filepath.Dir(script), "attributes")
		writeFile(t, attrs, "* filter=probe\n")
		mustGit(t, rt, "config", "--file", extra, "core.attributesFile", attrs)
		mustGit(t, rt, "config", "--worktree", "include.path", extra)
		staleStat(t, filepath.Join(rt, "README.md"))
	}},
	{"textconv", "diff.probe.textconv", func(t *testing.T, rt, script string) {
		mustGit(t, rt, "config", "--worktree", "diff.probe.textconv", script)
	}},
}

// configArms are the removing arms with their dry runs, and `remove` of a locked home, which
// makes one more status read.
func configArms() []looseArm {
	arms := slices.Clone(looseArms)
	for _, i := range []int{0, 1, 2} {
		dry := looseArms[i]
		dry.name += " dry run"
		dry.args = func(rt string) []string { return append(looseArms[i].args(rt), "--dry-run") }
		arms = append(arms, dry)
	}
	locked := looseArms[3]
	locked.name = "remove own lock"
	locked.make = func(t *testing.T, work string) string {
		t.Setenv("DESK_SESSION", "")
		rt := addWorktree(t, "loose")
		lockAs(t, work, rt, "test")
		return rt
	}
	return append(arms, locked)
}

// A sweep or a removal only inspects the tree it judges. It must not run a program that only
// that tree's own configuration names: the tree is kept, the setting is named, and once it is
// gone the tree goes.
// regression: F-loose-files-config
func TestLooseFilesRunsNoConfiguredProgram(t *testing.T) {
	for _, arm := range configArms() {
		for _, p := range configProbes {
			t.Run(arm.name+"/"+p.name, func(t *testing.T) {
				work := looseRepo(t)
				rt := arm.make(t, work)
				mustGit(t, rt, "config", "extensions.worktreeConfig", "true")
				script, neverRan := probeProgram(t)
				p.arm(t, rt, script)
				_ = os.Remove(filepath.Join(filepath.Dir(script), "ran")) // the fixture's own git calls
				ageWorktreeAdmin(t, work, rt)
				rc, stderr := runCapErr(t, arm.args(rt))
				neverRan(arm.name)
				if _, err := os.Stat(rt); err != nil {
					t.Fatalf("the tree was deleted:\n%s", stderr)
				}
				if arm.name == "role-clean" && p.name == "include" {
					return // its repository check refuses the include before this one looks
				}
				if rc != arm.kept || !strings.Contains(stderr, p.key) {
					t.Fatalf("rc=%d, want %d with %s named:\n%s", rc, arm.kept, p.key, stderr)
				}
			})
		}
	}
}

// Git's status enters a populated submodule and obeys that submodule's own configuration. The
// check judges the directory itself and never lets git in.
// regression: F-loose-files-config
func TestLooseFilesDoesNotEnterSubmodules(t *testing.T) {
	for _, arm := range configArms() {
		if arm.name == "role-clean" {
			continue // its fixture cuts the tree before the submodule exists
		}
		t.Run(arm.name, func(t *testing.T) {
			work := looseRepo(t)
			mustGit(t, work, "-c", "protocol.file.allow=always", "submodule", "add", "-q", newRepo(t), "vendor/lib")
			mustGit(t, work, "commit", "-m", "submodule")
			mustGit(t, work, "push", "--quiet", "origin", "main")
			mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
			rt := arm.make(t, work)
			mustGit(t, rt, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
			script, neverRan := probeProgram(t)
			armFilter(t, filepath.Join(rt, "vendor", "lib"), script)
			ageWorktreeAdmin(t, work, rt)
			rc, stderr := runCapErr(t, arm.args(rt))
			neverRan(arm.name)
			if _, err := os.Stat(rt); err != nil || rc != arm.kept || !strings.Contains(stderr, "vendor/lib") {
				t.Fatalf("rc=%d, tree error %v, want it kept with vendor/lib named:\n%s", rc, err, stderr)
			}
		})
	}
}

// What git and deskwt themselves write into a worktree's configuration holds nothing.
func TestLooseFilesAcceptsOrdinaryConfig(t *testing.T) {
	helper := deskkit.AppTokenHelper("x-access-token", "/abs/token")
	for name, set := range map[string][][]string{
		"identity and run key": {{"user.name", "Bot"}, {"user.email", "b@e.st"}, {"author.name", ""}, {"committer.email", ""},
			{"assay.workpad", "7"}},
		"role transport": {{"credential.helper", ""}, {"remote.origin.url", ""}, {"--add", "remote.origin.url", "https://example.com:443/o/r.git"},
			{"remote.origin.pushurl", ""}, {"--add", "remote.origin.pushurl", "https://example.com:443/o/r.git"},
			{"credential.https://example.com.helper", helper}, {"credential.https://example.com.username", "x-access-token"}},
		"inherited helper pair": {{"credential.https://example.com:443.helper", ""},
			{"--add", "credential.https://example.com:443.helper", helper}, {"credential.https://example.com:443.username", "x-access-token"}},
		"harness":         {{"codex.localEnvironmentConfigPath", "/abs/environment.toml"}, {"extensions.worktreeConfig", "true"}},
		"sparse checkout": {{"core.sparseCheckout", "true"}, {"core.sparseCheckoutCone", "true"}, {"index.sparse", "false"}},
	} {
		for _, i := range []int{0, 3} { // prune, remove
			arm := looseArms[i]
			t.Run(name+"/"+arm.name, func(t *testing.T) {
				work := looseRepo(t)
				rt := arm.make(t, work)
				mustGit(t, rt, "config", "extensions.worktreeConfig", "true")
				if name == "sparse checkout" {
					mustGit(t, rt, "sparse-checkout", "set", "docs")
				}
				for _, kv := range set {
					mustGit(t, rt, append([]string{"config", "--worktree"}, kv...)...)
				}
				rc, stderr := runCapErr(t, arm.args(rt))
				if _, err := os.Stat(rt); rc != deskkit.ExitOK || !os.IsNotExist(err) {
					t.Fatalf("rc=%d, tree still there=%v, want it removed:\n%s", rc, err == nil, stderr)
				}
			})
		}
	}
}

// Git lists no .git entry, so a repository started in a directory that has tracked files is
// invisible to status. Every arm finds it and keeps its commits.
// regression: F-loose-files-nested
func TestLooseFilesNestedRepositoryBesideTrackedFiles(t *testing.T) {
	for _, arm := range looseArms {
		t.Run(arm.name, func(t *testing.T) {
			work := looseRepo(t)
			writeFile(t, filepath.Join(work, "docs", "a.md"), "tracked\n")
			mustGit(t, work, "add", "docs/a.md")
			mustGit(t, work, "commit", "-m", "docs")
			mustGit(t, work, "push", "--quiet", "origin", "main")
			mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
			rt := arm.make(t, work)
			docs := filepath.Join(rt, "docs")
			mustGit(t, docs, "init", "-q")
			mustGit(t, docs, "add", "a.md")
			mustGit(t, docs, "-c", "user.name=T", "-c", "user.email=t@e.st", "commit", "-q", "-m", "only here")
			rc, stderr := runCapErr(t, arm.args(rt))
			assertExists(t, filepath.Join(docs, ".git", "HEAD"))
			if rc != arm.kept || !strings.Contains(stderr, "docs/.git") {
				t.Fatalf("rc=%d, want %d with docs/.git named:\n%s", rc, arm.kept, stderr)
			}
		})
	}
}

// core.ignorecase=true, copied to a disk that tells the two names apart, makes git treat an
// untracked readme.md as the tracked README.md.
// regression: F-loose-files-case
func TestLooseFilesCaseVariantHolds(t *testing.T) {
	for _, arm := range looseArms {
		t.Run(arm.name, func(t *testing.T) {
			work := looseRepo(t)
			rt := arm.make(t, work)
			mustGit(t, work, "config", "core.ignorecase", "true")
			if _, err := os.Lstat(filepath.Join(rt, "readme.md")); err == nil {
				t.Skip("this disk does not tell the two names apart")
			}
			put("readme.md")(t, rt)
			rc, stderr := runCapErr(t, arm.args(rt))
			assertExists(t, filepath.Join(rt, "readme.md"))
			if rc != arm.kept || !strings.Contains(stderr, "readme.md") {
				t.Fatalf("rc=%d, want %d with readme.md named:\n%s", rc, arm.kept, stderr)
			}
		})
	}
}

// A .git file that points into another repository would lend that repository's configuration to
// every read, so the check does not start.
func TestLooseFilesForeignGitFileHolds(t *testing.T) {
	work := looseRepo(t)
	rt := resolvePath(addWorktree(t, "loose"))
	script, neverRan := probeProgram(t)
	entry := filepath.Join(foreignFilter(t, rt, script), "worktrees", "elsewhere")
	writeFile(t, filepath.Join(rt, ".git"), "gitdir: "+entry+"\n")
	staleStat(t, filepath.Join(rt, "README.md"))
	if hold := holdOf(rt); !strings.HasPrefix(hold, "could-not-check") {
		t.Fatalf("hold = %q in %s, want could-not-check", hold, work)
	}
	neverRan("the check")
}

// foreignFilter makes another repository whose configuration names a clean filter, with one
// registered worktree whose entry points back at rt. It returns the repository's Git directory.
func foreignFilter(t *testing.T, rt, script string) string {
	t.Helper()
	other := newRepo(t)
	mustGit(t, other, "worktree", "add", "-q", "--detach", filepath.Join(t.TempDir(), "elsewhere"))
	armFilter(t, other, script)
	writeFile(t, filepath.Join(other, ".git", "worktrees", "elsewhere", "gitdir"), filepath.Join(rt, ".git")+"\n")
	return filepath.Join(other, ".git")
}

// The own-lock status is read before the loose-file check. An admin directory whose commondir
// names another repository must not lend it that repository's filter.
// regression: F-loose-files-config
func TestRemoveOwnLockedForeignCommonDir(t *testing.T) {
	work := looseRepo(t)
	t.Setenv("DESK_SESSION", "")
	rt := resolvePath(addWorktree(t, "loose"))
	lockAs(t, work, rt, "test")
	script, neverRan := probeProgram(t)
	foreign := foreignFilter(t, rt, script)
	// The other repository must know this worktree's commit, or the gates before refuse it.
	mustGit(t, work, "push", "--quiet", foreign, "+HEAD:refs/remotes/origin/main")
	branch := headBranch(t, rt)
	mustGit(t, work, "push", "--quiet", foreign, branch+":refs/heads/"+branch)
	mustGit(t, filepath.Dir(foreign), "config", "branch."+branch+".remote", "origin")
	mustGit(t, filepath.Dir(foreign), "config", "branch."+branch+".merge", "refs/heads/main")
	mustGit(t, filepath.Dir(foreign), "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	writeFile(t, filepath.Join(work, ".git", "worktrees", filepath.Base(rt), "commondir"), foreign+"\n")
	staleStat(t, filepath.Join(rt, "README.md"))
	_ = os.Remove(filepath.Join(filepath.Dir(script), "ran")) // the fixture's own git calls
	rc, stderr := runCapErr(t, []string{"remove", rt})
	neverRan("remove")
	assertExists(t, rt)
	if rc != deskkit.ExitUnverifiable || !strings.Contains(stderr, "names another repository") {
		t.Fatalf("rc=%d, want %d with the reason:\n%s", rc, deskkit.ExitUnverifiable, stderr)
	}
}

// The report `add` prints for a branch another worktree holds reads that worktree's status too.
// regression: F-loose-files-config
func TestHolderReportForeignGitFile(t *testing.T) {
	work := looseRepo(t)
	rt := resolvePath(addWorktree(t, "holder"))
	guard, err := newPathGuard(work)
	if err != nil {
		t.Fatal(err)
	}
	script, neverRan := probeProgram(t)
	foreign := foreignFilter(t, rt, script)
	writeFile(t, filepath.Join(foreign, "info", "exclude"), ".gitignore\n")
	entry := filepath.Join(foreign, "worktrees", "elsewhere")
	writeFile(t, filepath.Join(rt, ".git"), "gitdir: "+entry+"\n")
	staleStat(t, filepath.Join(rt, "README.md"))
	_ = os.Remove(filepath.Join(filepath.Dir(script), "ran"))
	report := holderReport(guard, work, rt, "")
	neverRan("the holder report")
	if !strings.Contains(report, "clean: "+checkUnknown) || !strings.Contains(report, "names another repository") {
		t.Fatalf("the report does not say why it could not check:\n%s", report)
	}
}

// The check reads this disk only. In a partial clone git fetches a missing object on demand,
// from the address and with the helper a worktree may configure, so the check denies git every
// protocol: nothing is fetched, no program starts, and the tree is held.
// regression: F-loose-files-config
func TestLooseFilesNeverFetches(t *testing.T) {
	for _, kind := range []string{"program", "directory"} {
		t.Run(kind, func(t *testing.T) {
			work := looseRepo(t)
			writeFile(t, filepath.Join(work, ".gitattributes"), "*.x text\n")
			mustGit(t, work, "add", ".gitattributes")
			mustGit(t, work, "commit", "-m", "attributes")
			mustGit(t, work, "push", "--quiet", "origin", "main")
			mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
			rt := resolvePath(addWorktree(t, "loose"))
			origin := originBare(t, work)
			mustGit(t, origin, "config", "uploadpack.allowFilter", "true")
			mustGit(t, origin, "config", "uploadpack.allowAnySHA1InWant", "true")
			mustGit(t, work, "config", "core.repositoryformatversion", "1")
			mustGit(t, work, "config", "extensions.partialClone", "origin")
			mustGit(t, work, "config", "remote.origin.promisor", "true")
			mustGit(t, work, "config", "protocol.allow", "always")
			_, neverRan := probeProgram(t)
			if kind == "program" {
				script, never := probeProgram(t)
				neverRan = never
				writeFile(t, script, "#!/bin/sh\necho ran >> '"+filepath.Join(filepath.Dir(script), "ran")+"'\nexit 1\n")
				mustGit(t, work, "config", "--unset", "remote.origin.url") // else git tries that one first
				mustGit(t, rt, "config", "--worktree", "remote.origin.url", "ext::"+script)
			}
			blob := mustGit(t, work, "rev-parse", "HEAD:.gitattributes")
			object := filepath.Join(work, ".git", "objects", blob[:2], blob[2:])
			if err := os.Remove(object); err != nil {
				t.Fatal(err)
			}
			// With the file gone git reads the attributes from the index, that is from the lost blob.
			if err := os.Remove(filepath.Join(rt, ".gitattributes")); err != nil {
				t.Fatal(err)
			}
			staleStat(t, filepath.Join(rt, "README.md"))
			packs := func() int {
				found, err := filepath.Glob(filepath.Join(work, ".git", "objects", "pack", "*.pack"))
				if err != nil {
					t.Fatal(err)
				}
				return len(found)
			}
			before := packs()
			if hold := holdOf(rt); hold == "" {
				t.Fatal("a tree with a deleted file and a lost object was not held")
			}
			neverRan("the check")
			if _, err := os.Lstat(object); err == nil || packs() != before {
				t.Error("the check fetched the lost object")
			}
		})
	}
}

// Every key git, deskwt or a harness is known to write per worktree. None may hold a tree.
func TestInertConfigKeys(t *testing.T) {
	for _, name := range []string{
		"user.name", "user.email", "author.name", "author.email", "committer.name", "committer.email",
		"credential.helper", "credential.https://example.com.helper", "credential.https://example.com.username",
		"credential.https://example.com:443.helper", "credential.https://example.com:443.username",
		"remote.origin.url", "remote.origin.pushurl", "remote.origin.fetch",
		"assay.claimrepo", "assay.claimstore", "assay.runkey", "assay.dispatchref", "assay.reviewattempt",
		"assay.workpad", "assay.handoffsourceref", "codex.localenvironmentconfigpath",
		"core.sparsecheckout", "core.sparseCheckoutCone", "index.sparse", "extensions.worktreeConfig", "core.bare", "core.worktree",
	} {
		if !inertConfigKey(name) {
			t.Errorf("%s holds a worktree", name)
		}
	}
	for _, name := range []string{
		"core.fsmonitor", "core.hookspath", "core.attributesfile", "core.excludesfile", "core.sshcommand", "core.ignorecase",
		"core.pager", "core.editor", "filter.x.clean", "filter.x.smudge", "filter.x.process", "diff.external", "diff.x.command",
		"diff.x.textconv", "include.path", "includeif.gitdir:/x/.path", "alias.status", "pager.status", "gpg.program",
		"remote.origin.uploadpack", "remote.origin.vcs", "remote.origin.promisor", "remote.origin.proxy", "protocol.allow",
		"extensions.partialclone", "submodule.x.update", "user", "remote.url.x", "assay.", "credentials.helper", "", "unknown.key",
	} {
		if inertConfigKey(name) {
			t.Errorf("%s does not hold a worktree", name)
		}
	}
}

// On a disk that does not tell case apart, one file answers to both names. A hard link stands
// in for that here: the second name is then no file of its own.
func TestCaseAliasIsNotLoose(t *testing.T) {
	rt := t.TempDir()
	writeFile(t, filepath.Join(rt, "README.md"), "x\n")
	aliases := caseAliases{rt: rt, index: map[string]string{"README.md": "H 100644 0 0"}}
	if err := os.Link(filepath.Join(rt, "README.md"), filepath.Join(rt, "Readme.md")); err != nil && !os.IsExist(err) {
		t.Skip("hard links unavailable")
	}
	if !aliases.isTracked("Readme.md") {
		t.Error("a second name of the tracked file is taken for a file of its own")
	}
	writeFile(t, filepath.Join(rt, "other.md"), "x\n")
	if aliases.isTracked("other.md") {
		t.Error("a file with a name of its own is taken for a tracked one")
	}
}
