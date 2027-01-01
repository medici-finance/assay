//go:build !windows

package main

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
	"github.com/medici-finance/assay/tools/desk/internal/gitmaintenance"
	"github.com/medici-finance/assay/tools/desk/internal/installtest"
)

// upgradeWorld is a cell on v1.0.0 whose repository and forge are stand-ins. The programs of both
// releases are scripts that write down what they are asked, in the order of the calls.
type upgradeWorld struct {
	t            *testing.T
	dir, app     string
	gl           *gitlabtest.Server
	forge        string
	said         string
	merge, close bool   // what the person does with an open request
	declines     bool   // he merges only what goes back
	silent       string // the call that gets no answer: "create", "ready" or "all" that ask for a request
	onRequest    func()
	refuses      bool // the forge lets nobody close a request
	args         []string
	late         bool // the person acts right after a look, not before it
	git          string
	fatal        func(...any)
}

const upgradeStub = `#!/bin/sh
# a program of release REL
W=WORLD; name=${0##*/}; case "$name $1" in "statusgen --version" | "cellctl --version") echo REL; exit 0 ;; esac; [ "$1" = --version ] && { echo "$name releaseTag=REL"; exit 0; }
[ "$name $1 $2" != "cellctl upgrade --help" ] || exit 0
[ "$name $1" != "deskinstall --help" ] || { [ REL = v1.0.0 ] || echo "  --commit"; exit 0; }
[ "$name $1" = "cellctl check" ] || echo "$name-REL $*" >> $W/log
fail=; [ ! -f $W/fail ] || IFS= read -r fail < $W/fail; case "$name $*" in "${fail:-none}"*) rm $W/fail; echo "planted: ${FAILS:-broken off}" >&2; exit 1 ;; esac
D=$W/cells/acme/run/cadence; if [ "$1" != upgrade ] && [ -d "$W/ends-at-$name-$1" ]; then mkdir -p $D; rm -rf $D/worker-desk; mv "$W/ends-at-$name-$1" $D/worker-desk; fi # a desk that ends just then
case "$name $1" in
"cellctl up"|"cellctl down") for c in $D/*/checkpoint.json; do [ ! -f "$c" ] || ! grep -q '"running":true' "$c" || { rm -f $W/running; echo "[up] worker-desk  failed  stale"; exit 1; }; done ;; esac
case "$name $1" in
"cellctl up") : > $W/running; [ ! -f $W/at-up ] || { . $W/at-up; }; T=${DESK_TOOLS_BIN:-$W/opt/desk-tools/bin}; [ ! -f $W/mixed ] || IFS= read -r T < $W/mixed
  [ -d $W/cells/acme/shim ] || mkdir -p $W/cells/acme/shim; cp $T/* $W/cells/acme/shim/ ;;
"cellctl down") rm -f $W/running; [ ! -f $W/at-down ] || . $W/at-down ;;
"cellctl check") [ ! -f $W/miss ] || { cat $W/miss; exit 1; } ;;
"upgrade-assay --root") [ -f $W/release ] || { echo "no release" >&2; exit 2; }
  { echo "assay v2.0.0"; cat $W/asset; grep -v '^assay \|^desk-tools' "$2/.assay-versions"; } > $W/pins; cat $W/pins > "$2/.assay-versions" ;;
"statusgen init") cp $W/job-REL .gitlab-ci.yml ;;
"statusgen migrate") [ $2 = records-v1 ] || exit 0
  for b in docs/streams/*/brief-*.md; do r=${b##*/}; r=${b%/*}/records/${r%.md}; [ -d $r ] || { mkdir -p $r; echo '{"kind":"approval"}' > $r/import.jsonl; }; done ;;
"deskinstall --stage") read -r asset _ < $W/asset; rm -rf $2/bin; mkdir -p $2/bin $2/assets; cp $W/new/* $2/bin/; cp $W/release.tar.gz $2/assets/$asset.tar.gz
  echo signed > $2/assets/$asset.tar.gz.sigstore.json
  [ -f $W/running ] || [ ! -f $W/at-stage ] || { mv $W/at-stage $W/staging; while [ -f $W/staging ]; do sleep 0.05; done; } ;;
"deskinstall --pinned") B=$W/opt/desk-tools/bin; case "$*" in
  *--back) mv $B $B.next; mv $B.before $B; mv $B.next $B.before; [ ! -f $W/at-back ] || . $W/at-back ;;
  *) [ "$3 $5" = "--assets --commit" ] && git -C "$2" show "$6:.assay-versions" | grep -q '^desk-tools' || { echo "no pins at $6" >&2; exit 1; }
    mkdir -p ${B%/*}; rm -rf $B.before; [ ! -d $B ] || mv $B $B.before; mkdir $B; cp $W/new/* $B/ ;; esac ;;
esac
exit 0
`

func newUpgradeWorld(t *testing.T, forge string) *upgradeWorld {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "w") // behind a link, as the folder for temporary files is on macOS
	if err := errors.Join(os.Chmod(filepath.Dir(dir), 0o755), os.Mkdir(dir+".real", 0o755), os.Symlink(dir+".real", dir)); err != nil {
		t.Fatal(err)
	}
	w := &upgradeWorld{t: t, dir: dir, forge: forge, merge: true, fatal: t.Fatal}
	w.app = filepath.Join(w.dir, "app")
	machine := os.Getenv("PATH")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("could-not-check: git not on PATH")
	}
	w.git = realGit
	host := "github.com"
	if forge == "gitlab" {
		host = "gitlab.example.test"
	}
	for _, kv := range os.Environ() { // nothing of who runs it, such as the settings of a desk's window
		name, _, _ := strings.Cut(kv, "=")
		t.Setenv(name, "") // so that it comes back
		_ = os.Unsetenv(name)
	}
	if err := os.Mkdir(filepath.Join(w.dir, "tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{{"HOME", w.dir}, {"TMPDIR", filepath.Join(w.dir, "tmp")}, {"PATH", filepath.Join(w.dir, "old") + ":" + filepath.Join(w.dir, "bin") + ":" + filepath.Join(w.dir, "system")}, {"CELLS_ROOT", filepath.Join(w.dir, "cells")},
		{"ASSAY_CONFIG_HOME", filepath.Join(w.dir, "config")}, {"GIT_CONFIG_GLOBAL", filepath.Join(w.dir, "gitconfig")}, {"GIT_CONFIG_NOSYSTEM", "1"}, {"CELL_ROOTS", ""}, {"GITLAB_API_BASE", ""}} {
		t.Setenv(kv[0], kv[1])
	}
	_ = os.Unsetenv("CELL_ROOTS")
	_ = os.Unsetenv("GITLAB_API_BASE")
	w.write("gitconfig", "[user]\n\tname = Ada\n\temail = ada@example.test\n[init]\n\tdefaultBranch = main\n[maintenance]\n\tauto = false\n[gc]\n\tauto = 0\n[url \""+w.dir+"/origin.git\"]\n\tinsteadOf = https://"+host+"/acme/app.git\n")
	// Of the machine a world has these programs and no folder: an Assay that is installed there is none of its own.
	if err := os.Mkdir(filepath.Join(w.dir, "system"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields("basename cat chmod cp cut dirname env grep gzip id kill ln mkdir mktemp mv ps rm sed sh sha256sum shasum sleep sort stty tar touch true tty uname") {
		if p, err := findIn("/usr/bin:/bin:"+machine, name); err == nil { // a stand-in on the PATH may look for the next one
			if err := os.Symlink(p, filepath.Join(w.dir, "system", name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for dir, release := range map[string]string{"old": "v1.0.0", "new": "v2.0.0", "beside": "v2.0.0"} {
		for _, name := range []string{"cellctl", "deskboot", "statusgen", "upgrade-assay", "deskinstall"} {
			w.write(dir+"/"+name, strings.NewReplacer("REL", release, "WORLD", w.dir).Replace(upgradeStub))
		}
	}
	// git itself would name the stand-in's folder, which the configuration puts in place of the address.
	w.write("new/desknew", "only the new release has it\n")
	w.pack()
	archive := sha256.Sum256([]byte(w.read("release.tar.gz")))
	w.write("asset", fmt.Sprintf("desk-tools-%s-%s v2.0.0 %x\n", runtime.GOOS, runtime.GOARCH, archive))
	w.write("bin/git", "#!/bin/sh\ncase \"$*\" in *\"remote get-url origin\") echo https://"+host+"/acme/app.git ;; *) exec "+realGit+" \"$@\" ;; esac\n")
	w.write("bin/claude", "#!/bin/sh\ncase \"$*\" in *list*) cat "+w.dir+"/plugin ;; *add*) echo \"claude $*\" >> "+w.dir+"/log; echo \"\\\"id\\\": \\\"assay@assay\\\" \\\"${4##*@v}\\\"\" > "+w.dir+"/plugin ;; esac\n")
	w.write("plugin", `"id": "assay@assay" "1.0.0"`)
	w.write("bin/tmux", "#!/bin/sh\ncase \"$1 $3\" in \"has-session =acme-cell:\") test -f "+w.dir+"/running ;; \"has-session =other-cell:\") test -f "+w.dir+"/other ;; \"-S has-session\") echo \"asked $2\" >> "+w.dir+"/log; test -f "+w.dir+"/private$5 ;; \"has-session \"*) test -f \""+w.dir+"/session$3\" ;; *) exit 1 ;; esac\n")
	w.write("bin/sudo", "#!/bin/sh\necho sudo $1 $2 >> "+w.dir+"/log\nshift; [ $# = 0 ] || exec \"$@\"\n")
	w.write("bin/df", "#!/bin/sh\nprintf 'a b c d e f g\\n/dev/x 1 1 9000000 1%% /\\n'\n")
	w.write(".claude/settings.json", "{}")
	w.write("running", "")
	w.write("release", "")
	w.write("config/roster.env", "# mine\nASSAY_ALLOWED_REPOS=acme/app:ci\n")
	w.write("config/gitlab-worker.token", "glpat-worker\n")
	w.write("cells/acme/cell.env", "CELL_KIND=house\nCELL_FORGE="+forge+"\nCELL_REPO="+w.app+"\nDESK_TOOLS_BIN="+w.dir+"/old\nGITLAB_TOKEN_STORE="+w.dir+"/config\nROLES=worker-desk\n")
	w.write("app/.assay-versions", "assay v1.0.0\n")
	w.write("app/docs/streams/one/README.md", "table\n")
	w.write("app/docs/streams/one/brief-01.md", "text\n")
	w.begin(host)
	w.alone()

	w.gl = gitlabtest.New(t, "acme/app")
	w.gl.Users = []gitlabtest.User{{ID: 1, Username: "ada"}, {ID: 10, Username: "worker", Bot: true}}
	w.gl.Tokens["glpat-worker"] = 10
	w.gl.Head = w.head
	if forge == "gitlab" {
		w.write("cells/acme/cell.env", w.read("cells/acme/cell.env")+"GITLAB_API_BASE="+w.gl.API()+"\n")
	}
	t.Cleanup(func() { named = "" })
	a, b, c, d, e, f, g, h, i, j, k, l, m, n, o, p := toolsDir, rootOwned, forgeFor, pushTo, gitIs, upgradePoll, upgradeGrace, signed, euid, accountOf, levelOf, reaches, versionOf, markedCells, ownerOf, onlyMine
	t.Cleanup(func() {
		toolsDir, rootOwned, forgeFor, pushTo, gitIs, upgradePoll, upgradeGrace, signed, euid, accountOf, levelOf, reaches, versionOf, markedCells, ownerOf, onlyMine = a, b, c, d, e, f, g, h, i, j, k, l, m, n, o, p
	})
	onlyMine = installtest.OwnedBy(uint32(os.Geteuid()))
	markedCells = func() (map[cellstop.Marker][]cellstop.Marked, error) { // the desks of this machine are none of the world's
		all, err := cellstop.AllMarked()
		maps.DeleteFunc(all, func(m cellstop.Marker, _ []cellstop.Marked) bool {
			return !strings.HasPrefix(realPath(m.Dir), realPath(w.dir)+"/")
		})
		return all, err
	}
	reaches = func() bool { return true }
	euid = func() int { return 0 }
	signed = func(bundle []byte, sum, tag string) error {
		if string(bundle) != "signed\n" || sum != fmt.Sprintf("%x", archive) || tag != "v2.0.0" {
			return errors.New("not signed")
		}
		return nil
	}
	toolsDir = filepath.Join(w.dir, "opt", "desk-tools", "bin")
	rootOwned = func(string) error { return nil }
	gitIs = func(string, int) bool { return true }
	upgradePoll, upgradeGrace = time.Millisecond, 0
	pushTo = func(string, string, string) (deskkit.ForgeGitEndpoint, error) {
		return deskkit.ForgeGitEndpoint{Opts: gitcore.ListOpts{URL: w.dir + "/origin.git"}}, nil
	}
	forgeFor = func(_ deskkit.ForgeRepo, role string, _ ...deskkit.RequestObserver) (deskkit.Forge, error) {
		f, err := w.roleForge(role)
		return &personForge{Forge: f, w: w}, err
	}
	accountOf = func(f deskkit.Forge) (deskkit.Account, error) {
		if p, ok := f.(*personForge); ok {
			f = p.Forge
		}
		return deskkit.SelfAccount(f)
	}
	levelOf = func(f deskkit.Forge, repo deskkit.ForgeRepo) (int, error) {
		if p, ok := f.(*personForge); ok {
			f = p.Forge
		}
		return deskkit.SelfLevel(f, repo)
	}
	versionOf = func(f deskkit.Forge) (string, error) {
		if p, ok := f.(*personForge); ok {
			f = p.Forge
		}
		return deskkit.GitLabVersion(f)
	}
	t.Cleanup(w.own) // before all that is put back
	return w
}

// alone makes a list of programs that has only this test and what it runs in, so that not every look reads
// the whole machine. It stays until a test starts a program of a cell and calls programs.
func (w *upgradeWorld) alone() {
	w.t.Helper()
	if aloneList == "" {
		var pids []string
		for pid := strconv.Itoa(os.Getpid()); pid != "" && pid != "0"; pid = w.sh(w.dir, "ps", "-o", "ppid=", "-p", pid) {
			pids = append(pids, pid)
		}
		for _, fields := range []string{"uid=,pid=,ppid=,pgid=,lstart=,stat=,comm=", "pid=,ppid=,stat=,lstart=,comm=", "pid=,ppid="} {
			zone := ""
			if strings.HasPrefix(fields, "pid=,ppid=,") { // the product reads these times in UTC
				zone = "TZ=UTC"
			}
			list, err := shEnv(w.dir, []string{"LC_ALL=C", zone}, "ps", "-o", fields, "-p", strings.Join(pids, ","))
			if err != nil {
				w.t.Fatal(err)
			}
			aloneList += "\"-axo " + fields + "\") echo " + cockpitQuote(strings.TrimSpace(list)) + " ;;\n"
		}
	}
	w.write("bin/ps", "#!/bin/sh\ncase \"$*\" in\n"+aloneList+"*) exec "+w.dir+"/system/ps \"$@\" ;;\nesac\n")
}

// programs: from here on the list of programs is that of the machine. Every look reads all of it, so the
// waits look less often.
func (w *upgradeWorld) programs() {
	_ = os.Remove(filepath.Join(w.dir, "bin/ps"))
	upgradePoll = 200 * time.Millisecond
}

var aloneList string

// roleForge is what ForgeFor gives for a role whose token file is there.
func (w *upgradeWorld) roleForge(role string) (deskkit.Forge, error) {
	token, err := os.ReadFile(filepath.Join(w.dir, "config", "gitlab-"+role+".token"))
	return deskkit.OutboundChecked(&deskkit.GitLabForge{Token: strings.TrimSpace(string(token)), BaseURL: w.gl.API()}, role), err
}

// personForge is the forge, on which a person acts on the request as soon as somebody looks at it.
type personForge struct {
	deskkit.Forge
	w *upgradeWorld
}

func (f *personForge) GetPullRequest(repo deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	if f.w.silent == "all" {
		return nil, errNoAnswer
	}
	f.w.person(n)
	pr, err := f.Forge.GetPullRequest(repo, n)
	if f.w.late {
		f.w.late = false
		f.w.person(n)
	}
	return pr, err
}

func (f *personForge) CloseIssueTyped(repo deskkit.ForgeRepo, n int, kind deskkit.TargetKind, why string) error {
	if f.w.refuses {
		return errors.New("403 Forbidden")
	}
	return f.Forge.CloseIssueTyped(repo, n, kind, why)
}

func (f *personForge) RepoVisibility(deskkit.ForgeRepo) (string, error) { return "private", nil }

func (w *upgradeWorld) person(n int) {
	w.gl.Lock()
	defer w.gl.Unlock()
	c := w.gl.Changes[n]
	if c == nil || c.State != "opened" || c.Draft {
		return
	}
	if w.onRequest != nil {
		f := w.onRequest
		w.onRequest = nil
		f()
		return
	}
	if w.gl.Head != nil && !c.Fork {
		c.SHA = w.gl.Head(c.Source)
	}
	switch {
	case w.close:
		c.State = "closed"
	case w.merge && (!w.declines || strings.HasSuffix(c.Source, "-back")):
		w.log("person merges")
		git := w.dir + "/origin.git"
		tree := strings.Fields(w.sh(git, "git", "merge-tree", "--write-tree", "main", c.Source))[0]
		c.Merge = w.sh(git, "git", "commit-tree", tree, "-p", "main", "-p", c.Source, "-m", "Merge")
		w.sh(git, "git", "update-ref", "refs/heads/main", c.Merge)
		c.State, c.Merged, c.MergedBy, c.SHA = "merged", time.Now(), 1, w.gl.Head(c.Source)
	}
}

// begun are the two repositories of a world right after the first commit, by the host of their forge.
// They name no folder of their world, so every world of this run begins with the same files.
var begun = map[string]fstest.MapFS{}

func (w *upgradeWorld) begin(host string) {
	w.t.Helper()
	files := begun[host]
	for name, f := range files {
		p := filepath.Join(w.dir, name)
		err := os.MkdirAll(filepath.Dir(p), 0o755)
		if f.Mode.IsDir() {
			err = errors.Join(err, os.MkdirAll(p, f.Mode.Perm()))
		} else {
			err = errors.Join(err, os.WriteFile(p, f.Data, f.Mode.Perm()))
		}
		if err != nil {
			w.t.Fatal(err)
		}
	}
	if files != nil {
		return
	}
	w.sh(w.dir, "git", "init", "-q", "--bare", "-b", "main", "origin.git")
	w.sh(w.app, "git", "init", "-q", "-b", "main")
	w.sh(w.app, "git", "remote", "add", "origin", "https://"+host+"/acme/app.git")
	w.commit("Begin")
	files = fstest.MapFS{}
	for _, repo := range []string{"origin.git", "app/.git"} {
		if err := filepath.WalkDir(filepath.Join(w.dir, repo), func(p string, e fs.DirEntry, err error) error {
			if err != nil || strings.HasSuffix(p, ".sample") {
				return err
			}
			name, err := filepath.Rel(w.dir, p)
			if err != nil {
				return err
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			files[name] = &fstest.MapFile{Mode: info.Mode()}
			if !e.IsDir() {
				files[name].Data, err = os.ReadFile(p)
			}
			return err
		}); err != nil {
			w.t.Fatal(err)
		}
	}
	begun[host] = files
}

// pack makes the archive of the new release.
func (w *upgradeWorld) pack() {
	w.t.Helper()
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	a, body := tar.NewWriter(z), w.read("new/deskinstall")
	err := a.WriteHeader(&tar.Header{Name: "./deskinstall", Mode: 0o755, Size: int64(len(body))})
	_, err2 := a.Write([]byte(body))
	if err := errors.Join(err, err2, a.Close(), z.Close()); err != nil {
		w.t.Fatal(err)
	}
	w.write("release.tar.gz", out.String())
}

// head is the commit of a branch on the forge.
func (w *upgradeWorld) head(branch string) string {
	if at := strings.TrimSpace(w.read("origin.git/refs/heads/" + branch)); at != "" {
		return at
	}
	return w.sh(w.dir+"/origin.git", "git", "rev-parse", "refs/heads/"+branch)
}

func (w *upgradeWorld) write(name, text string) {
	w.t.Helper()
	p := filepath.Join(w.dir, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o755)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *upgradeWorld) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(w.dir, name))
	return string(b)
}

func (w *upgradeWorld) log(line string) { w.write("log", w.read("log")+line+"\n") }

func (w *upgradeWorld) sh(dir, name string, args ...string) string {
	w.t.Helper()
	if name == "git" { // the stand-in is for the upgrade
		name = w.git
	}
	out, err := sh(dir, name, args...)
	if err != nil {
		w.t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func (w *upgradeWorld) commit(message string) {
	w.t.Helper()
	w.sh(w.app, "git", "add", "-A")
	w.sh(w.app, "git", "commit", "-q", "-m", message)
	w.sh(w.app, "git", "push", "-q", "origin", "HEAD:main")
}

func (w *upgradeWorld) main(name string) string {
	out, _ := sh(w.dir+"/origin.git", w.git, "show", "main:"+name)
	return strings.TrimSpace(out)
}

func (w *upgradeWorld) pin() string {
	first, _, _ := strings.Cut(w.main(".assay-versions"), "\n")
	return first
}

func findIn(path, name string) (string, error) {
	for _, dir := range filepath.SplitList(path) {
		if p := filepath.Join(dir, name); isExecFile(p) {
			return p, nil
		}
	}
	return "", fs.ErrNotExist
}

// strange are the folders that an upgrade would find in its settings and that are not of this world.
func (w *upgradeWorld) strange() (out []string) {
	home, err := filepath.EvalSymlinks(w.dir) // the folder for temporary files can be behind a link
	if err != nil {
		w.t.Fatal(err)
	}
	dirs := []string{toolsDir}
	for _, kv := range os.Environ() {
		_, value, _ := strings.Cut(kv, "=")
		dirs = append(dirs, slices.DeleteFunc(filepath.SplitList(value), func(p string) bool { return !filepath.IsAbs(p) || strings.HasPrefix(p, "//") })...)
	}
	dirs = append(dirs, deskToolsBin(envWithFileForCursor(filepath.Join(w.dir, "cells/acme/cell.env"), nil))) // the machine's own if there is no line
	_ = filepath.WalkDir(home, func(p string, e fs.DirEntry, err error) error {                               // such as the roster
		if err == nil && e.Type() == fs.ModeSymlink && filepath.Dir(p) != filepath.Join(home, "system") {
			dirs = append(dirs, p)
		}
		return nil
	})
	for _, dir := range dirs {
		at := dir
		for range 99 { // what is not there yet would be made there
			if to, err := os.Readlink(at); err == nil && !filepath.IsAbs(to) {
				at = filepath.Join(filepath.Dir(at), to)
			} else if err == nil {
				at = to
			} else if !exists(at) {
				at = filepath.Dir(at)
			} else {
				break
			}
		}
		if at, err := filepath.EvalSymlinks(at); err != nil || !strings.HasPrefix(at+"/", home+"/") && at != "/proc" { // there nothing can be made
			out = append(out, dir)
		}
	}
	return out
}

// own fails the test when an upgrade would find a folder that is not of this world, or has found one.
func (w *upgradeWorld) own() {
	w.t.Helper()
	if dirs := w.strange(); len(dirs) > 0 {
		w.fatal(fmt.Sprintf("this upgrade would change %s, which is not of this test", dirs))
	}
}

// types runs the command as a person who answers with these lines.
func (w *upgradeWorld) types(answers string, back bool) error {
	w.t.Helper()
	w.own()
	defer w.own() // what it runs may have changed the PATH
	in, out := filepath.Join(w.dir, "in"), filepath.Join(w.dir, "out")
	w.write("in", answers)
	r, err := os.Open(in)
	if err != nil {
		w.t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		w.t.Fatal(err)
	}
	stdin, stdout := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = r, f
	defer func() {
		os.Stdin, os.Stdout = stdin, stdout
		_, _ = r.Close(), f.Close()
		w.said = w.read("out")
	}()
	u, err := newUpgrade(w.args, "", back)
	if err != nil {
		return err
	}
	u.beside = filepath.Join(w.dir, "beside")
	return u.whole(back)
}

// steps is the log without what only looks.
func (w *upgradeWorld) steps() string {
	var out []string
	for _, l := range strings.Split(w.read("log"), "\n") {
		if m := regexp.MustCompile(`^(cellctl-\S+ (?:up|down)|deskinstall-\S+ --pinned.*?(--back)?$|person merges|claude plugin marketplace add \S+)`).FindString(l); m != "" {
			if strings.HasPrefix(m, "deskinstall") {
				m = map[bool]string{true: "root back", false: "root install"}[strings.HasSuffix(m, "--back")]
			}
			out = append(out, m)
		}
	}
	return strings.Join(out, "\n")
}

const wholeUpgrade = `cellctl-v2.0.0 down
person merges
root install
claude plugin marketplace add medici-finance/assay@v2.0.0
cellctl-v2.0.0 up`

func (w *upgradeWorld) upgraded() {
	w.t.Helper()
	if got := w.pin(); got != "assay v2.0.0" {
		w.t.Errorf("main pins %q", got)
	}
	if !strings.Contains(w.main("docs/streams/one/records/brief-01/import.jsonl"), "approval") {
		w.t.Error("main has no records")
	}
	if n := len(w.gl.Changes); n != 1 {
		w.t.Errorf("%d requests, want one", n)
	}
	if got := w.read("config/roster.env"); !strings.HasPrefix(got, "# mine\nASSAY_ALLOWED_REPOS=acme/app:ci:private\n") {
		w.t.Errorf("roster:\n%s", got)
	}
	if got := w.read("cells/acme/cell.env"); !strings.Contains(got, "CELL_ROOTS=acme/app="+w.app+"\n") || !strings.Contains(got, "DESK_TOOLS_BIN="+toolsDir+"\n") {
		w.t.Errorf("cell.env:\n%s", got)
	}
	if got := releaseOf("deskboot"); got != "v2.0.0" {
		w.t.Errorf("the shell of the person finds cellctl %s", got)
	}
	if !exists(filepath.Join(w.dir, "running")) || !strings.Contains(w.said, "Assay v2.0.0 is running.") {
		w.t.Errorf("the desks do not run; the end was:\n%s", w.said)
	}
	if exists(filepath.Join(w.dir, "cells/acme/upgrade/state.json")) {
		w.t.Error("the upgrade is not ended")
	}
}

// One yes, one merge, the password: and in this order, so that before the merge nothing of the old
// version is gone.
func TestUpgradeInOneRun(t *testing.T) {
	for _, forge := range []string{"gitlab", "github"} {
		t.Run(forge, func(t *testing.T) {
			w := newUpgradeWorld(t, forge)
			if err := w.types("y\n", false); err != nil {
				t.Fatal(err, "\n", w.said)
			}
			w.upgraded()
			if got := w.steps(); got != wholeUpgrade {
				t.Errorf("steps:\n%s\nwant:\n%s", got, wholeUpgrade)
			}
			if n := strings.Count(w.said, "[y/N]"); n != 1 {
				t.Errorf("asked %d times", n)
			}
			// GitLab has no kind of merge that approves the checks too.
			if got := strings.Contains(w.gl.Changes[1].Body, "approves the checks of 1 briefs"); got != (forge == "github") {
				t.Errorf("the text of the request:\n%s", w.gl.Changes[1].Body)
			}
			if err := w.types("", false); err != nil || !strings.Contains(w.said, "There is nothing to upgrade.") {
				t.Errorf("a second time: %v\n%s", err, w.said)
			}
		})
	}
}

// The commit has the name of the person, and one of its own only where git has none for him.
func TestUpgradeCommitsAsThePerson(t *testing.T) {
	for _, want := range []string{"Ada <ada@example.test>", "cellctl upgrade <cellctl@localhost>"} {
		w := newUpgradeWorld(t, "gitlab")
		config := w.read("gitconfig")
		if strings.HasPrefix(want, "cellctl") {
			w.write("gitconfig", strings.Replace(config, "[user]\n\tname = Ada\n\temail = ada@example.test\n", "", 1))
		}
		w.onRequest = func() { w.write("gitconfig", config) }
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		if got := w.sh(w.dir+"/origin.git", "git", "log", "-1", "--format=%an <%ae>", "assay-upgrade-v2.0.0"); strings.TrimSpace(got) != want {
			t.Errorf("the commit is by %q, want %q", got, want)
		}
	}
}

// unchanged runs the command, which must stop with these words and leave everything as it was.
func (w *upgradeWorld) unchanged(answers string, want ...string) {
	w.t.Helper()
	state := func() string {
		return w.main(".assay-versions") + w.read("config/roster.env") + w.read("cells/acme/cell.env") + w.read("opt/desk-tools/bin/deskboot")
	}
	before, steps := state(), w.steps()
	err := w.types(answers, false)
	for _, s := range want {
		if err == nil || !strings.Contains(err.Error(), s) {
			w.t.Errorf("want %q in: %v", s, err)
		}
	}
	if state() != before || w.steps() != steps || len(w.gl.Changes) != 0 || exists(filepath.Join(w.dir, "cells/acme/upgrade/state.json")) {
		w.t.Errorf("something was changed; steps: %s", w.steps())
	}
}

// Before the one question the plan says what will change, and without a yes nothing does.
func TestUpgradePlan(t *testing.T) {
	for _, answer := range []string{"", "n\n", "\n", "maybe\n"} {
		w := newUpgradeWorld(t, "gitlab")
		w.unchanged(answer, "Nothing was changed.")
		for _, want := range []string{"Assay v1.0.0 -> v2.0.0", "the desk tools in ", "how it stores its briefs", "CELL_ROOTS", "ASSAY_ALLOWED_REPOS"} {
			if !strings.Contains(w.said, want) {
				t.Errorf("the plan does not say %q:\n%s", want, w.said)
			}
		}
	}
}

// What only the person can do is said at once, before anything is changed.
func TestUpgradeListsEverythingAtOnce(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.gl.Users[1].Bot = false
	w.write("bin/df", "#!/bin/sh\nprintf 'a b c d e f g\\n/dev/x 1 1 9 1%% /\\n'\n")
	gitIs = func(string, int) bool { return false }
	rootOwned = func(string) error { return errors.New("uid 7") }
	w.unchanged("y\n", "ordinary account worker", "git must be version", "MB free", "uid 7", "Nothing was changed.")
}

func TestUpgradeConversionRefused(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("fail", "statusgen migrate records-v1")
	w.unchanged("y\n", "could not be turned into records", "planted", "Nothing was changed.")
}

// Whoever has to leave the upgrade with the desks closed is told so, and how the old ones start again.
func TestUpgradeSaysThatTheDesksAreClosed(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	push := pushTo
	pushTo = func(string, string, string) (deskkit.ForgeGitEndpoint, error) {
		return deskkit.ForgeGitEndpoint{}, errors.New("no way to the forge")
	}
	for _, step := range []string{"before the merge", "after it"} {
		if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "Until then the desks of this cell are closed. The same command with --back") {
			t.Errorf("%s: got %v", step, err)
		}
		pushTo = push
		w.write("fail", "deskinstall --pinned")
	}
	w.write("fail", "")
	if err := w.types("", false); err != nil {
		t.Fatal(err)
	}
	w.upgraded()
}

func TestUpgradeShaMismatchStops(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("fail", "deskinstall --stage")
	t.Setenv("FAILS", "sha256 mismatch")
	w.unchanged("y\n", "not the one that was released", "Nothing was changed.")
}

func TestUpgradeWrongSignatureStops(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("beside/upgrade-assay", "#!/bin/sh\nexit 11\n")
	w.unchanged("y\n", "right signature", "nothing was changed")
}

// lyingRelease has a deskboot that does not say the new version.
func lyingRelease(t *testing.T) *upgradeWorld {
	w := newUpgradeWorld(t, "gitlab")
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	w.write("opt/desk-tools/bin/deskboot", w.read("old/deskboot"))
	w.write("new/deskboot", strings.ReplaceAll(w.read("new/deskboot"), "v2.0.0", "v1.5.0"))
	if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "v1.5.0 and not v2.0.0") {
		t.Errorf("got %v", err)
	}
	return w
}

func TestUpgradeVersionVerifyGatesRestart(t *testing.T) {
	if w := lyingRelease(t); strings.Contains(w.steps(), " up") {
		t.Errorf("the desks were started:\n%s", w.steps())
	}
}

func TestUpgradeRestoreOnFailure(t *testing.T) {
	w := lyingRelease(t)
	if got := releaseOf(filepath.Join(toolsDir, "deskboot")); got != "v1.0.0" || !strings.HasSuffix(w.steps(), "root back") {
		t.Errorf("installed %s; steps:\n%s", got, w.steps())
	}
	if !strings.Contains(w.read("plugin"), "1.0.0") {
		t.Errorf("the plugin is %s", w.read("plugin"))
	}
}

// The plugin comes from the release's own tag. When Claude Code does not take it, no desk starts with
// new tools and the old plugin.
func TestUpgradePluginPinnedOrRefused(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	claude := w.read("bin/claude")
	w.write("bin/claude", "#!/bin/sh\ncase \"$*\" in *list*) cat "+w.dir+"/plugin ;; *) echo no such tag >&2; exit 1 ;; esac\n")
	if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "no such tag") || strings.Contains(w.steps(), " up") {
		t.Errorf("got %v\n%s", err, w.steps())
	}
	reaches = func() bool { return false }
	if err := w.types("", false); err == nil || !strings.HasPrefix(err.Error(), string(noAnswer)) || strings.Contains(err.Error(), "no such tag") {
		t.Errorf("without github.com: %v", err)
	}
	reaches = func() bool { return true }
	w.write("bin/claude", claude)
	if err := w.types("", false); err != nil {
		t.Fatal(err)
	}
	w.upgraded()
	if !strings.Contains(w.steps(), "claude plugin marketplace add medici-finance/assay@v2.0.0") {
		t.Errorf("steps:\n%s", w.steps())
	}
}

// An upgrade in a test never comes to the programs of who runs it.
func TestUpgradeWorldIsItsOwn(t *testing.T) {
	theirs := t.TempDir()
	for _, name := range []string{"cellctl", "deskboot", "statusgen"} {
		if err := os.WriteFile(filepath.Join(theirs, name), []byte("#!/bin/sh\necho releaseTag=v1.5.0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", theirs+":"+os.Getenv("PATH"))
	t.Setenv("DESK_TOOLS_BIN", theirs)
	t.Setenv("CELLS_ROOT", theirs)
	w := newUpgradeWorld(t, "gitlab")
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err, "\n", w.said)
	}
	w.upgraded()
	if entries, err := os.ReadDir(theirs); err != nil || len(entries) != 3 || isLink(filepath.Join(theirs, "cellctl")) {
		t.Errorf("the installed programs were changed: %v %v", entries, err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(theirs, link); err != nil {
		t.Fatal(err)
	}
	mine, tools, env := os.Getenv("PATH"), toolsDir, w.read("cells/acme/cell.env")
	roster, names := filepath.Join(w.dir, "config/roster.env"), w.read("config/roster.env")
	for name, plant := range map[string]func(){
		"on the PATH":     func() { t.Setenv("PATH", mine+":"+theirs) },
		"behind a link":   func() { t.Setenv("PATH", link+":"+mine) },
		"the root's own":  func() { toolsDir = deskkit.DefaultDeskToolsBin },
		"another HOME":    func() { t.Setenv("HOME", theirs) },
		"by no setting":   func() { w.write("cells/acme/cell.env", "") },
		"in the settings": func() { w.write("cells/acme/cell.env", "DESK_TOOLS_BIN="+theirs+"\n") },
		"the roster": func() {
			if err := errors.Join(os.Remove(roster), os.Symlink(filepath.Join(theirs, "cellctl"), roster)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		if plant(); len(w.strange()) != 1 {
			t.Errorf("%s: %q", name, w.strange())
		}
		refused, done := false, make(chan struct{})
		w.said = ""
		w.fatal = func(...any) { refused = true; runtime.Goexit() }
		go func() {
			defer close(done)
			_ = w.types("n\n", false)
		}()
		if <-done; !refused || w.said != "" { // before it, not only after it
			t.Errorf("%s: it ran", name)
		}
		t.Setenv("PATH", mine)
		t.Setenv("HOME", w.dir)
		toolsDir = tools
		w.write("cells/acme/cell.env", env)
		_ = os.Remove(roster)
		w.write("config/roster.env", names)
	}
	w.fatal = t.Fatal
	if got := w.strange(); got != nil {
		t.Errorf("%q is strange", got)
	}
	for _, when := range []string{"in the run", "after it"} {
		seen, other := 0, t.TempDir()
		t.Run(when, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.fatal = func(...any) { seen++ }
			if when == "after it" { // the end of the world sees it
				if err := os.Symlink(other, filepath.Join(w.dir, "link")); err != nil {
					t.Fatal(err)
				}
				return
			}
			before := os.Getenv("PATH")
			w.onRequest = func() { _ = os.Setenv("PATH", before+":"+other) }
			_ = w.types("y\n", false)
			_ = os.Setenv("PATH", before)
		})
		if seen != 1 {
			t.Errorf("%s: seen %d times", when, seen)
		}
	}
}

// startedOld: the old desks run, and know where their tools are, also when only the shell of the
// person said it.
func (w *upgradeWorld) startedOld() {
	w.t.Helper()
	if got := releaseOf(filepath.Join(w.dir, "cells/acme/shim/deskboot")); !exists(filepath.Join(w.dir, "running")) || got != "v1.0.0" {
		w.t.Errorf("the desks have the tools of %q", got)
	}
}

func (w *upgradeWorld) other() {
	w.write("cells/other/cell.env", "CELL_KIND=house\n")
	w.args = []string{"acme"}
}

func TestUpgradeUnknownLivenessRefuses(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.other()
	if err := os.MkdirAll(filepath.Join(w.dir, "cells/other/run/cadence/worker-desk/owner.lock"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.unchanged("y\n", "The cell other runs with the same tools")
}

// The tools are the machine's, so every cell counts that can be known: those of all the folders where cells
// are looked for, and those of which a desk runs. It holds before the question and right before the exchange,
// forward and back, and the line in the refusal names the cell so that it can be stopped.
func TestUpgradeRefusesLiveSharedCells(t *testing.T) {
	if beside(t) {
		return
	}
	type cell struct {
		at, env string
		start   func(w *upgradeWorld, c *Cell) (stop func())
		refusal string // WORLD is the folder of the world, PID the desk
	}
	desk := func(cockpit string) func(w *upgradeWorld, c *Cell) func() {
		return func(w *upgradeWorld, c *Cell) func() {
			w.programs()
			pid := startDesk(w.t, c, "worker-desk")
			w.write("pid", strconv.Itoa(pid))
			if cockpit != "" {
				if err := writeSurfaceReceipt(c.cadenceDir("worker-desk"), surfaceReceipt{Cockpit: cockpit}); err != nil {
					w.fatal(err)
				}
			}
			return func() {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				_ = os.RemoveAll(surfaceReceiptPath(c.cadenceDir("worker-desk")))
			}
		}
	}
	file := func(name string) func(w *upgradeWorld, c *Cell) func() {
		return func(w *upgradeWorld, _ *Cell) func() {
			w.write(name, "")
			return func() { _ = os.Remove(filepath.Join(w.dir, name)) }
		}
	}
	for name, c := range map[string]cell{
		"in tmux": {"cells/other", "CELL_KIND=house\n", file("other"), "The cell other runs with the same tools. When its work is done, stop it with: CELLS_ROOT=WORLD/cells cellctl down other"},
		"a desk without a window": {"cells/other", "CELL_KIND=house\n", func(w *upgradeWorld, c *Cell) func() {
			lease, err := cellcadence.Acquire(c.cadenceDir("worker-desk"))
			if err != nil {
				w.fatal(err)
			}
			return func() { _ = lease.Close() }
		}, "stop it with: CELLS_ROOT=WORLD/cells cellctl down other"},
		"scrubbed": {"cells/other", "CELL_KIND=scrubbed\nTMUX_SESSION=unused\n", func(w *upgradeWorld, c *Cell) func() {
			w.socket(c.Dir)
			return file("private=other-cell:")(w, c)
		}, "stop it with: CELLS_ROOT=WORLD/cells cellctl down other"},
		"under another root":    {"far/cells/twin", "CELL_KIND=house\n", file("session=twin-cell:"), "The cell twin runs with the same tools. When its work is done, stop it with: CELLS_ROOT=WORLD/far/cells cellctl down twin"},
		"of the same name":      {"far/off/cells/acme", "CELL_KIND=house\n", desk(""), "stop it with: CELLS_ROOT=WORLD/far/off/cells cellctl down acme"},
		"k8s in Herdr":          {"cells/pod", "CELL_KIND=k8s\n", desk("herdr"), "stop it with: CELLS_ROOT=WORLD/cells cellctl down pod --cockpit herdr"},
		"k8s in Orca elsewhere": {"far/cells/pod", "CELL_KIND=k8s\n", desk("orca"), "stop it with: CELLS_ROOT=WORLD/far/cells cellctl down pod --cockpit orca"},
		"with its own session":  {"cells/one", "CELL_KIND=house\nTMUX_SESSION=work\n", file("session=work:"), "stop it with: CELLS_ROOT=WORLD/cells cellctl down one"},
		"in an unknown root":    {"un known/deep/er/still/one", "CELL_KIND=house\n", desk(""), "stop it with: CELLS_ROOT=WORLD/un\\ known/deep/er/still cellctl down one"},
		"with torn settings": {"cells/torn", "", func(w *upgradeWorld, c *Cell) func() {
			env := filepath.Join(c.Dir, "cell.env")
			if err := errors.Join(os.Remove(env), os.Mkdir(env, 0o755)); err != nil {
				w.fatal(err)
			}
			return func() { _ = os.Remove(env); w.write("cells/torn/cell.env", "") }
		}, "Whether the cell torn runs cannot be told, because its settings cannot be read: "},
		"without settings": {"un known/deep/er/still/one", "CELL_KIND=house\n", func(w *upgradeWorld, c *Cell) func() {
			_ = os.Remove(filepath.Join(c.Dir, "cell.env"))
			return desk("")(w, c)
		}, "When its work is done, end it with: kill PID"},
		"no list of programs": {"cells/one", "CELL_KIND=house\n", func(w *upgradeWorld, _ *Cell) func() {
			seen := markedCells
			markedCells = func() (map[cellstop.Marker][]cellstop.Marked, error) { return nil, errors.New("no ps") }
			return func() { markedCells = seen }
		}, "Whether another cell runs cannot be told, because the programs of this machine cannot be listed: no ps. This has to work: ps -A"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.write(c.at+"/cell.env", c.env)
			w.args = []string{"acme"}
			w.installed("v1.0.0")
			other := &Cell{Dir: filepath.Join(w.dir, c.at), Ref: filepath.Base(c.at), Name: filepath.Base(c.at)}
			for _, back := range []bool{false, true} {
				for _, late := range []bool{false, true} { // it comes up after the yes
					var stop func()
					start := func() { stop = c.start(w, other) }
					w.write("pid", "")
					w.write("log", "")
					if late {
						w.onRequest = start
					} else {
						start()
					}
					want := func() string { return strings.NewReplacer("WORLD", w.dir, "PID", w.read("pid")).Replace(c.refusal) }
					if !back && !late {
						w.unchanged("y\n", want())
					}
					err := w.types("y\n", back)
					if err == nil || !strings.Contains(err.Error(), want()) {
						t.Errorf("back=%t late=%t: got %v\nand not %s", back, late, err, want())
					}
					if did := w.steps(); !late && did != "" || strings.Contains(did, "root") {
						t.Errorf("back=%t late=%t: it did\n%s", back, late, did)
					}
					if stop == nil {
						t.Fatal("it never came up\n", w.said)
					}
					stop()
				}
				if err := w.types("y\n", back); err != nil {
					t.Fatal(err, "\n", w.said)
				}
				if said := " CELLS_ROOT=" + bashQuote(filepath.Dir(other.Dir)) + " cellctl up " + other.Ref + "\n"; strings.Contains(w.said, said) == strings.HasPrefix(c.at, "un known") { // nothing tells of that one any more
					t.Errorf("back=%t: said\n%s", back, w.said)
				}
			}
		})
	}
}

// socket makes the one in which the tmux of a scrubbed cell would answer.
func (w *upgradeWorld) socket(cell string) {
	w.t.Helper()
	if exists(filepath.Join(cell, "run", "tmux.sock")) {
		return
	}
	here, err := os.Getwd()
	if err := errors.Join(err, os.MkdirAll(filepath.Join(cell, "run"), 0o755), os.Chdir(filepath.Join(cell, "run"))); err != nil {
		w.t.Fatal(err)
	}
	l, err := net.Listen("unix", "tmux.sock") // a longer name is too long
	if err := errors.Join(err, os.Chdir(here)); err != nil {
		w.t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = l.Close()
}

// belongs gives these files and folders to another user, and what is in them if no / ends the name.
func (w *upgradeWorld) belongs(names ...string) {
	owner := ownerOf
	ownerOf = func(p string) (int, error) {
		uid, err := owner(p)
		for _, name := range names {
			for _, dir := range []string{w.dir, realPath(w.dir)} {
				at := filepath.Join(dir, name)
				if err == nil && (p == at || !strings.HasSuffix(name, "/") && strings.HasPrefix(p, at+"/")) {
					uid = os.Geteuid() + 4242
				}
			}
		}
		return uid, err
	}
}

// Of another user's cell nothing is opened and nothing counts, whatever it says.
func TestUpgradeAsksOnlyCellsOfThePerson(t *testing.T) {
	for _, theirs := range []string{"far/cells/x", "far/cells/x/cell.env"} {
		t.Run(filepath.Base(theirs), func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.args = []string{"acme"}
			w.write("far/cells/x/cell.env", "CELL_KIND=scrubbed\nTMUX_SESSION=work\nDESK_TOOLS_BIN="+w.dir+"/old\n")
			w.socket(filepath.Join(w.dir, "far/cells/x"))
			w.write("session=work:", "")
			w.write("private=x-cell:", "")
			lease, err := cellcadence.Acquire(filepath.Join(w.dir, "far/cells/x/run/cadence/worker-desk"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = lease.Close() }()
			w.belongs(theirs)
			if err := w.types("y\n", false); err != nil {
				t.Fatal(err, "\n", w.said)
			}
			w.upgraded()
			if strings.Contains(w.read("log"), "asked") || strings.Contains(w.said, "far/cells") || !isLink(filepath.Join(w.dir, "old/cellctl")) {
				t.Errorf("the cell counted:\n%s\n%s", w.read("log"), w.said)
			}
			other := &Cell{Name: "x", Dir: filepath.Join(w.dir, "far/cells/x")} // a desk of ours that runs there counts
			w.programs()
			pid := startDesk(t, other, "worker-desk")
			if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "they belong to another user\n") || !strings.Contains(err.Error(), fmt.Sprintf("end it with: kill %d\n", pid)) || strings.Contains(w.read("log"), "asked") {
				t.Errorf("got %v\n%s", err, w.read("log"))
			}
		})
	}
}

// A cell of the person in which others could have put something is not asked there, and counts as one that
// may run. One without a socket of its own may have folders that a group can write to.
func TestUpgradeAsksNothingThatOthersCanChange(t *testing.T) {
	const closed = "When the cell is closed, this settles it: "
	for name, c := range map[string]struct {
		plant func(w *upgradeWorld, cell string) error
		want  string // "" where it goes on
	}{
		"the socket is theirs": {func(w *upgradeWorld, _ string) error { w.belongs("cells/other/run/tmux.sock"); return nil }, "it belongs to another user. " + closed + "rm -f CELL/run/tmux.sock"},
		"run is theirs":        {func(w *upgradeWorld, _ string) error { w.belongs("cells/other/run/"); return nil }, closed + "mv CELL/run CELL/run.old"},
		"the roles are theirs": {func(w *upgradeWorld, _ string) error { w.belongs("cells/other/run/cadence"); return nil }, closed + "mv CELL/run CELL/run.old"},
		"a role is theirs":     {func(w *upgradeWorld, _ string) error { w.belongs("cells/other/run/cadence/worker-desk"); return nil }, "The cell other runs with the same tools."},
		"the defaults are theirs": {func(w *upgradeWorld, _ string) error {
			w.write("cells/defaults.env", "")
			w.belongs("cells/defaults.env")
			return nil
		}, "its settings cannot be read: they belong to another user"},
		"a group can change run":       {func(_ *upgradeWorld, cell string) error { return os.Chmod(filepath.Join(cell, "run"), 0o775) }, closed + "rm -f CELL/run/tmux.sock"},
		"a group can change the cell":  {func(_ *upgradeWorld, cell string) error { return os.Chmod(cell, 0o775) }, closed + "rm -f CELL/run/tmux.sock"},
		"a group can change the root":  {func(_ *upgradeWorld, cell string) error { return os.Chmod(filepath.Dir(cell), 0o775) }, closed + "rm -f CELL/run/tmux.sock"},
		"everybody may use the socket": {func(_ *upgradeWorld, cell string) error { return os.Chmod(filepath.Join(cell, "run/tmux.sock"), 0o777) }, "everybody may use it. " + closed},
		"the socket is a link": {func(_ *upgradeWorld, cell string) error {
			at := filepath.Join(cell, "run/tmux.sock")
			return errors.Join(os.Rename(at, at+"2"), os.Symlink(at+"2", at))
		}, "it is no socket. " + closed},
		"folders of a group and no socket": {func(_ *upgradeWorld, cell string) error {
			err := os.Remove(filepath.Join(cell, "run/tmux.sock"))
			for _, dir := range []string{"..", "", "run", "run/cadence", "run/cadence/worker-desk"} {
				err = errors.Join(err, os.Chmod(filepath.Join(cell, dir), 0o775))
			}
			return err
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.other()
			cell := filepath.Join(w.dir, "cells/other")
			if err := os.MkdirAll(filepath.Join(cell, "run/cadence/worker-desk"), 0o755); err != nil {
				t.Fatal(err)
			}
			w.socket(cell)
			if err := c.plant(w, cell); err != nil {
				t.Fatal(err)
			}
			if c.want != "" {
				w.unchanged("y\n", strings.ReplaceAll(c.want, "CELL", cell))
			} else if err := w.types("y\n", false); err != nil {
				t.Error(err)
			}
			if strings.Contains(w.read("log"), "asked") != (name == "a role is theirs") { // that one's socket is ours
				t.Errorf("log:\n%s", w.read("log"))
			}
		})
	}
}

// Without a name a cell is looked for, and one of another user is none that it may find.
func TestUpgradeFindsOnlyCellsOfThePerson(t *testing.T) {
	selected := cellsRootSelected
	t.Cleanup(func() { cellsRootSelected = selected })
	for _, theirs := range []string{"my/cells/", "my/cells/defaults.env", "my/cells/acme/", "my/cells/acme/cell.env"} {
		w := newUpgradeWorld(t, "gitlab")
		w.sh(w.dir, "mkdir", "my")
		w.sh(w.dir, "cp", "-r", "cells", "my/cells")
		t.Setenv("HOME", w.dir+"/my")
		w.write("my/cells/defaults.env", "")
		t.Setenv("CELLS_ROOT", "")
		find := func() (string, error) { return theCell(newEnvFromProcess(), nil, false) }
		owner := ownerOf
		w.belongs(theirs)
		if name, err := find(); err == nil || !strings.Contains(err.Error(), "There is one in "+w.dir+"/my/cells. I left it alone, because it belongs to another user.") {
			t.Errorf("%s: got %q, %v", theirs, name, err)
		}
		t.Setenv("CELLS_ROOT", w.dir+"/my/cells") // the person names it
		if name, err := find(); err != nil || name != "acme" {
			t.Errorf("%s: got %q, %v", theirs, name, err)
		}
		ownerOf = owner
		t.Setenv("CELLS_ROOT", "")
		if name, err := find(); err != nil || name != "acme" {
			t.Errorf("%s: got %q, %v", theirs, name, err)
		}
	}
}

// It is looked at again right before the tools are exchanged; when the other cell is down, it goes on.
func TestUpgradeSharedCellCameUpAfterPlan(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.other()
	w.onRequest = func() { w.write("other", "") }
	if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "cellctl down other") || strings.Contains(w.steps(), "root install") {
		t.Errorf("got %v\n%s", err, w.steps())
	}
	_ = os.Remove(filepath.Join(w.dir, "other"))
	if err := w.types("", false); err != nil {
		t.Fatal(err)
	}
	w.upgraded()
	if !strings.Contains(w.said, "wants its own upgrade now: CELLS_ROOT="+w.dir+"/cells cellctl upgrade other") {
		t.Errorf("said:\n%s", w.said)
	}
}

// The pins are those of the forge's main, whatever this machine has under that name.
func TestUpgradePinsFromFetchedRef(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("app/.assay-versions", "assay v3.0.0\n")
	w.sh(w.app, "git", "commit", "-qam", "not pushed")
	w.sh(w.app, "git", "update-ref", mainRef, "HEAD")
	w.write("app/.assay-versions", "assay v4.0.0\n")
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err)
	}
	w.upgraded()
	if w.read("app/.assay-versions") != "assay v4.0.0\n" || !strings.Contains(w.said, "there is work of yours in it") {
		t.Errorf("the person's work: %q\n%s", w.read("app/.assay-versions"), w.said)
	}
}

// cell is the cell as the tests of the desks' records know it.
func (w *upgradeWorld) cell() *Cell {
	return &Cell{Name: "acme", Dir: filepath.Join(w.dir, "cells/acme"), Kind: "house"}
}

// A desk whose window, program or terminal server is gone does not hold the upgrade up, on the way
// there and on the way back. What it left behind is cleared after the one yes.
func TestUpgradeClearsADeskThatEnded(t *testing.T) {
	if beside(t) {
		return
	}
	const dir = "cells/acme/run/cadence/worker-desk/"
	const line = "worker-desk ended by itself; I clear what it left behind."
	stale := func(t *testing.T, w *upgradeWorld) {
		writeStale(t, w.cell(), "worker-desk", deadPID(t), "1.000000", deadPID(t), "2.000000")
	}
	at := func(when string) func(*testing.T, *upgradeWorld) { // the desk ends when this is called
		return func(t *testing.T, w *upgradeWorld) {
			stale(t, w)
			w.sh(w.dir, "mv", dir, "ends-at-"+when)
		}
	}
	for name, plant := range map[string]func(*testing.T, *upgradeWorld){
		"its window was closed": stale,
		"all of the terminal is gone": func(t *testing.T, w *upgradeWorld) {
			stale(t, w)
			writeStale(t, w.cell(), "the-desk", deadPID(t), "1.000000", 0, "")
			_ = os.Remove(filepath.Join(w.dir, "running"))
		},
		"its program quit": func(t *testing.T, w *upgradeWorld) {
			if err := writeSurfaceReceipt(filepath.Join(w.dir, dir), surfaceReceipt{Cell: "acme", Role: "worker-desk", Cockpit: "tmux", HarnessPID: deadPID(t), HarnessStart: "1.000000"}); err != nil {
				t.Fatal(err)
			}
		},
		"it ends when the desks close": at("cellctl-down"),
		"it ends before the start":     at("deskinstall---pinned"),
	} {
		for _, back := range []bool{false, true} {
			if back && name == "it ends before the start" { // the stand-in has no such moment
				continue
			}
			t.Run(fmt.Sprintf("%s back=%t", name, back), func(t *testing.T) {
				w := newUpgradeWorld(t, "gitlab")
				if back {
					if err := w.types("y\n", false); err != nil {
						t.Fatal(err)
					}
				}
				plant(t, w)
				if err := w.types("y\n", back); err != nil {
					t.Fatalf("%v\n%s", err, w.said)
				}
				if back {
					w.startedOld()
				} else {
					w.upgraded()
				}
				line := line
				if name == "all of the terminal is gone" {
					line = "worker-desk and the-desk ended by themselves; I clear what they left behind."
				}
				if strings.Count(w.said, line) != 1 || strings.Contains(w.said, "recovery recorded") {
					t.Errorf("said:\n%s", w.said)
				}
				if n := strings.Count(w.read("log"), " down acme"); name == "its window was closed" && n != 1+strings.Count(fmt.Sprint(back), "true") {
					t.Errorf("the desks were closed %d times:\n%s", n, w.read("log"))
				}
				if before, _, _ := strings.Cut(w.said, "[y/N]"); strings.Contains(before, line) != !strings.HasPrefix(name, "it ends") {
					t.Errorf("said before the question:\n%s", before)
				}
				for _, f := range []string{"checkpoint.json", "surface.json"} {
					if exists(filepath.Join(w.dir, dir, f)) {
						t.Errorf("%s is left behind", f)
					}
				}
			})
		}
	}
	t.Run("without a yes nothing is cleared", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		stale(t, w)
		w.unchanged("n\n", "Nothing was changed.")
		if !strings.Contains(w.said, line) || !exists(filepath.Join(w.dir, dir, "checkpoint.json")) {
			t.Errorf("said:\n%s", w.said)
		}
	})
	t.Run("nothing to upgrade", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		stale(t, w)
		if err := w.types("", false); err != nil || !strings.Contains(w.said, "worker-desk ended without `cellctl down`.") || !strings.Contains(w.said, "cellctl up acme --plan") {
			t.Errorf("%v\n%s", err, w.said)
		}
	})
	t.Run("a stop of the person", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		stale(t, w)
		w.write(dir+"STOP", "mine\n")
		at := filepath.Join(w.dir, dir, "STOP")
		was, _ := os.Stat(at)
		if err := w.types("y\n", false); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		// Not put back but never gone: a break in between would lose it.
		if is, err := os.Stat(at); err != nil || !os.SameFile(was, is) || w.read(dir+"STOP") != "mine\n" {
			t.Errorf("stop %q %v", w.read(dir+"STOP"), err)
		}
	})
	t.Run("Herdr is closed", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.write("bin/herdr", "#!/bin/sh\n[ -f "+w.dir+"/herdr-runs ]\n")
		if err := os.Chmod(filepath.Join(w.dir, "bin/herdr"), 0o755); err != nil {
			t.Fatal(err)
		}
		stale(t, w)
		_ = os.Remove(filepath.Join(w.dir, "running"))
		w.write("cells/acme/run/herdr/workspace.json", "{}")
		w.unchanged("y\n", "The desks run in Herdr, and Herdr is not running here. Start it in a terminal with: herdr")
		w.write("herdr-runs", "")
		if err := w.types("y\n", false); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.upgraded()
		if log := w.read("log"); !strings.Contains(log, "down acme --cockpit herdr --only-desks") || !strings.Contains(log, "up acme --no-attach --cockpit herdr") {
			t.Errorf("not in Herdr:\n%s", log)
		}
	})
	t.Run("Herdr is installed and not used", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.write("bin/herdr", "#!/bin/sh\nexit 1\n")
		_ = os.Remove(filepath.Join(w.dir, "running"))
		w.unchanged("y\n", "Herdr is installed, so the desks would open there, and it is not running here.", "cellctl set acme --cockpit tmux")
		w.write("running", "") // now the desks are in tmux
		if err := w.types("y\n", false); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.upgraded()
		if log := w.read("log"); !strings.Contains(log, "down acme --cockpit tmux") || !strings.Contains(log, "up acme --no-attach --cockpit tmux") {
			t.Errorf("not in tmux:\n%s", log)
		}
	})
	t.Run("while the upgrade waits for it", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		at := filepath.Join(w.dir, dir)
		lease, err := cellcadence.Acquire(at)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(writeRoleMode(at, "cadence"), os.WriteFile(filepath.Join(w.dir, "new/desksupervise"), []byte("#!/bin/sh\necho '{\"schema\":\"x\"}'\n"), 0o755)); err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		busy := cellcadence.State{Schema: cellcadence.Schema, Mode: "interactive", Cell: "acme", Role: "worker-desk", PID: os.Getpid(), Running: true, Sequence: 1, NextDue: now, Heartbeat: now, LastStart: now, Outcome: "running"}
		raw, _ := json.Marshal(busy)
		w.write(dir+"checkpoint.json", string(raw))
		go func() {
			for !strings.Contains(w.read("out"), "Still at work: worker-desk.") {
				time.Sleep(10 * time.Millisecond)
			}
			busy.PID = 1 << 30
			raw, _ := json.Marshal(busy)
			w.write(dir+"checkpoint.json", string(raw))
			_ = lease.Close()
		}()
		if err := w.types("y\n", false); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.upgraded()
		if !strings.Contains(w.said, line) {
			t.Errorf("said:\n%s", w.said)
		}
	})
}

// A program that may be working is never ended, and what cannot be told is asked before the question,
// each with the one command that settles it.
func TestUpgradeEndsNoProgramThatLives(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.programs()
	child := liveChild(t)
	start, _, err := deskkit.ProcessStart(child.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	writeStale(t, w.cell(), "worker-desk", deadPID(t), "1.000000", child.Process.Pid, start)
	settles := fmt.Sprintf("kill %d", child.Process.Pid)
	w.unchanged("y\n", "worker-desk ended, but it left something running", "\"sleep\", pid ", settles, "Nothing was changed.", "type `cellctl upgrade` again")
	if !alive(child.Process.Pid) {
		t.Fatal("it was ended")
	}
	_, _ = child.Process.Kill(), child.Wait()
	if err := w.types("y\n", false); err != nil {
		t.Fatalf("%v\n%s", err, w.said)
	}
	other := liveChild(t)
	writeStale(t, w.cell(), "worker-desk", other.Process.Pid, "", 0, "")
	_ = os.Remove(filepath.Join(w.dir, "cells/acme/run/cadence/worker-desk/owner.lock.holder"))
	err = w.types("y\n", true)
	for _, want := range []string{"Whether worker-desk still works cannot be told", "cellctl cadence acme recover worker-desk --confirm-stopped", "type `cellctl upgrade --back` again"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q in: %v", want, err)
		}
	}
	if strings.Contains(w.said, "[y/N]") || !alive(other.Process.Pid) {
		t.Errorf("said:\n%s", w.said)
	}
}

// One that shows up after the yes, and that something else may use, is waited for.
func TestUpgradeWaitsForAProgramThatLives(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.programs()
	child := liveChild(t)
	start, _, err := deskkit.ProcessStart(child.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	writeStale(t, w.cell(), "worker-desk", deadPID(t), "1.000000", child.Process.Pid, start)
	w.sh(w.dir, "mv", "cells/acme/run/cadence/worker-desk", "ends-at-cellctl-down")
	ended := make(chan string, 1)
	go func() {
		w.said1("I wait for this")
		time.Sleep(100 * time.Millisecond)
		ended <- w.steps()
		_, _ = child.Process.Kill(), child.Wait()
	}()
	if err := w.types("y\n", false); err != nil {
		t.Fatalf("%v\n%s", err, w.said)
	}
	if steps := <-ended; steps != "cellctl-v2.0.0 down" || !strings.Contains(w.said, fmt.Sprintf("kill %d\n  - \"sleep\", pid %d, since ", child.Process.Pid, child.Process.Pid)) {
		t.Errorf("%s\n%s", steps, w.said)
	}
	w.upgraded()
}

// Such a wait can be long. A desk that got work meanwhile finishes it before the desks are closed.
func TestUpgradeDrainsAgainAfterAWait(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("new/desksupervise", "#!/bin/sh\necho '{\"schema\":\"x\"}'\n")
	if err := os.Chmod(filepath.Join(w.dir, "new/desksupervise"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.programs()
	child := liveChild(t)
	start, _, err := deskkit.ProcessStart(child.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	// Each look begins at Herdr. The one after the program was named waits until it has ended.
	w.write("cells/acme/cell.env", w.read("cells/acme/cell.env")+"CELL_COCKPIT=herdr\n")
	w.write("bin/herdr", strings.ReplaceAll(`#!/bin/sh
if [ ! -f WORLD/ended ] && grep -qs "I wait for this" WORLD/out; then touch WORLD/named; until [ -f WORLD/ended ]; do sleep 0.02; done; fi
`, "WORLD", w.dir))
	early := make(chan bool, 1)
	w.onRequest = func() { // the desks run again, one left a program, and then another one gets work
		w.write("running", "")
		writeStale(t, w.cell(), "worker-desk", deadPID(t), "1.000000", child.Process.Pid, start)
		downs := strings.Count(w.steps(), " down")
		go func() {
			for !exists(filepath.Join(w.dir, "named")) && t.Context().Err() == nil {
				time.Sleep(5 * time.Millisecond)
			}
			at := filepath.Join(w.dir, "cells/acme/run/cadence/verify-desk")
			lease, err := cellcadence.Acquire(at)
			if err != nil {
				t.Error(err)
			}
			now := time.Now().UTC()
			raw, _ := json.Marshal(cellcadence.State{Schema: cellcadence.Schema, Mode: "interactive", Cell: "acme", Role: "verify-desk", PID: os.Getpid(), Running: true, Sequence: 1, NextDue: now, Heartbeat: now, LastStart: now, Outcome: "running"})
			w.write("cells/acme/run/cadence/verify-desk/checkpoint.json", string(raw))
			_ = writeRoleMode(at, "cadence")
			_, _ = child.Process.Kill(), child.Wait()
			w.write("ended", "")
			w.said1("Still at work: verify-desk.")
			early <- strings.Count(w.steps(), " down") > downs
			_ = os.RemoveAll(at)
			_ = lease.Close()
		}()
	}
	if err := w.types("y\n", false); err != nil {
		t.Errorf("%v\n%s", err, w.said)
	}
	if <-early || !strings.Contains(w.said, "Still at work: verify-desk.") {
		t.Errorf("closed while a desk works:\n%s", w.said)
	}
	w.upgraded()
}

// A pause that somebody else set outlives the upgrade, the upgrade's own does not; and the tools stay
// while a desk that was told to close still works with them.
func TestUpgradeDeskInstances(t *testing.T) {
	t.Run("a desk still at work", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		lease, err := cellcadence.Acquire(filepath.Join(w.dir, "cells/acme/run/cadence/worker-desk"))
		if err != nil {
			t.Fatal(err)
		}
		if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "worker-desk still runs") || strings.Contains(w.steps(), "root install") {
			t.Errorf("got %v\n%s", err, w.steps())
		}
		if err := lease.Close(); err != nil {
			t.Fatal(err)
		}
		if err := w.types("", false); err != nil {
			t.Fatal(err)
		}
		w.upgraded()
	})
	w := newUpgradeWorld(t, "gitlab")
	flag := "cells/acme/home/.config/assay/STOP.worker-desk"
	w.write(flag, "the person\n")
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err)
	}
	stops, _ := filepath.Glob(filepath.Join(w.dir, "cells/acme/home/.config/assay/STOP*"))
	if w.read(flag) != "the person\n" || len(stops) != 1 {
		t.Errorf("%q, %v", w.read(flag), stops)
	}
}

func (w *upgradeWorld) binary(args ...string) (string, int) {
	cmd := exec.Command(cellctlBinary(w.t), append([]string{"upgrade", "acme"}, args...)...)
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out) + string(ee.Stderr), ee.ExitCode()
	}
	return string(out), 0
}

// plan is what `cellctl upgrade acme --plan --json` prints. The program itself would look at the cells,
// desks and tools of who runs the test.
func (w *upgradeWorld) plan() string {
	w.t.Helper()
	return captureStdout(w.t, func() {
		defer func() {
			if p := recover(); p != nil {
				if _, ok := p.(exitCode); !ok {
					panic(p)
				}
			}
		}()
		cmd := upgradeCmd()
		cmd.SetArgs([]string{"acme", "--plan", "--json"})
		_ = cmd.Execute()
	})
}

// The upgrade itself needs a person at a terminal.
func TestUpgradeApplyRefusesOffTTY(t *testing.T) {
	cellctlBinary(t) // the world has no compiler
	w := newUpgradeWorld(t, "gitlab")
	for _, args := range [][]string{nil, {"--back"}, {"--json"}} {
		if out, code := w.binary(args...); code != 5 || !strings.Contains(out, "not-interactive") {
			t.Errorf("%v off a terminal: exit %d\n%s", args, code, out)
		}
	}
	if w.steps() != "" || len(w.gl.Changes) != 0 {
		t.Errorf("it did something: %s", w.steps())
	}
}

// Nor does it run in a desk, of this cell or of another one, whose wrappers are first on the PATH there.
func TestUpgradeRefusesInADesk(t *testing.T) {
	cellctlBinary(t) // the world has no compiler
	for _, cell := range []string{"acme", "other"} {
		w := newUpgradeWorld(t, "gitlab")
		w.other()
		w.write("cells/"+cell+"/shim/cellctl", "#!/bin/sh\n# the wrapper\n")
		t.Setenv("PATH", filepath.Join(w.dir, "cells", cell, "shim")+":"+os.Getenv("PATH"))
		t.Setenv("ASSAY_CELL", cell)
		master, slave, err := openPTY()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(cellctlBinary(t), "upgrade", "acme")
		var said strings.Builder
		cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, &said
		_ = cmd.Run()
		_, _ = slave.Close(), master.Close()
		if code := cmd.ProcessState.ExitCode(); code != 5 || !strings.Contains(said.String(), "desk-session") {
			t.Errorf("in a desk of %s: exit %d\n%s", cell, code, said.String())
		}
		if w.steps() != "" || len(w.gl.Changes) != 0 || exists(filepath.Join(w.dir, "cells/acme/upgrade")) || w.read("cells/"+cell+"/shim/cellctl") != "#!/bin/sh\n# the wrapper\n" {
			t.Errorf("it did something: %s", w.steps())
		}
	}
}

// Programs get a report, an agent too.
func TestUpgradeEmitsCellOpV1(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.installed("v1.0.0")
	looked := func() (out string) {
		for _, dir := range []string{filepath.Join(w.dir, "opt"), filepath.Dir(toolsDir), toolsDir} {
			if fi, err := os.Stat(dir); err == nil {
				out += fmt.Sprint(dir, fi.ModTime().UnixNano(), " ")
			}
		}
		return out
	}
	before := looked()
	out := w.plan()
	if after := looked(); after != before {
		t.Errorf("a report wrote into the folder of the installed tools: %s, now %s", before, after)
	}
	if r := upDoc(t, out); r.Verb != "upgrade" || r.Cell != "acme" {
		t.Errorf("%+v", r)
	}
	if w.steps() != "" || len(w.gl.Changes) != 0 {
		t.Errorf("a report did something: %s", w.steps())
	}
}

// Broken off at any step, the same command goes on: one request, and each step once.
func TestUpgradeGoesOn(t *testing.T) {
	if beside(t) {
		return
	}
	for _, step := range []string{"cellctl down", "deskinstall --pinned", "cellctl up"} {
		t.Run(step, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.write("fail", step)
			err := w.types("y\n", false)
			if err == nil || !strings.Contains(err.Error(), "planted") && !strings.Contains(err.Error(), "`cellctl upgrade`") {
				t.Fatalf("it did not stop as planted: %v\n%s", err, w.said)
			}
			w.write("log", "")
			if err := w.types("", false); err != nil {
				t.Fatal(err, "\n", w.said)
			}
			w.upgraded()
			if n := strings.Count(w.steps(), "root install"); step != "cellctl down" && step != "deskinstall --pinned" && n != 0 {
				t.Errorf("the tools were placed again:\n%s", w.steps())
			}
		})
	}
	t.Run("while it waits", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.onRequest = func() { panic("window closed") }
		func() {
			defer func() { _ = recover() }()
			_ = w.types("y\n", false)
		}()
		if err := w.types("", false); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		w.upgraded()
	})
}

func TestUpgradeRequestClosed(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.close = true
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err)
	}
	if got := w.steps(); got != "cellctl-v2.0.0 down\ncellctl-v1.0.0 up" {
		t.Errorf("steps:\n%s", got)
	}
	if w.pin() != "assay v1.0.0" || releaseOf("deskboot") != "v1.0.0" || exists(toolsDir) {
		t.Error("the old version is not whole")
	}
	w.startedOld()
	w.close = false
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err)
	}
	if w.pin() != "assay v2.0.0" {
		t.Error("the second time did not go through")
	}
}

// Two commits are the same only when neither has a file, a content or a mode that the other lacks.
func TestUpgradeComparesCommits(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("app/a", "one\n")
	w.commit("a")
	for what, change := range map[string]func(){
		"added":   func() { w.write("app/b", "two\n") },
		"changed": func() { w.write("app/a", "two\n") },
		"removed": func() { _ = os.Remove(w.app + "/a") },
		"mode":    func() { _ = os.Chmod(w.app+"/a", 0o644) },
	} {
		w.sh(w.app, "git", "reset", "-q", "--hard", "origin/main")
		change()
		w.sh(w.app, "git", "add", "-A")
		w.sh(w.app, "git", "commit", "-q", "-m", what)
		if same(w.app, "origin/main", "HEAD") || same(w.app, "HEAD", "origin/main") || !same(w.app, "HEAD", "HEAD") {
			t.Errorf("%s: the two commits are taken for the same", what)
		}
	}
}

// The history of a checkout that was cut short is fetched, because the conversion of the briefs reads it.
func TestUpgradeCompletesTheHistory(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("app/README.md", "changed\n")
	w.commit("Second")
	url := w.sh(w.app, "git", "config", "remote.origin.url")
	if err := os.RemoveAll(w.app); err != nil {
		t.Fatal(err)
	}
	w.sh(w.dir, "git", "clone", "-q", "--depth", "1", "file://"+w.dir+"/origin.git", w.app)
	w.sh(w.app, "git", "remote", "set-url", "origin", strings.TrimSpace(url))
	if !exists(w.app + "/.git/shallow") {
		t.Fatal("the checkout is not shallow")
	}
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err)
	}
	w.upgraded()
	if exists(w.app + "/.git/shallow") {
		t.Error("the history is still cut short")
	}
}

// A request that still says all is left as it is when others merge something else.
func TestUpgradeMainMovesElsewhere(t *testing.T) {
	if beside(t) {
		return
	}
	w := newUpgradeWorld(t, "gitlab")
	w.onRequest = func() {
		w.write("app/README.md", "changed\n")
		w.commit("Nothing of the upgrade")
		w.merge = false
		w.onRequest = func() {}
		time.AfterFunc(time.Second, func() {
			w.gl.Lock()
			w.merge = true
			w.gl.Unlock()
		})
	}
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err, "\n", w.said)
	}
	w.upgraded()
	if strings.Contains(w.said, "Somebody changed main") {
		t.Errorf("a request that still says all is made anew:\n%s", w.said)
	}
}

// What others merge while the request waits is converted too, and the branch only moves forwards.
func TestUpgradeMainMovesWhileItWaits(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	first := ""
	w.onRequest = func() {
		first = w.gl.Head("assay-upgrade-v2.0.0")
		w.write("app/docs/streams/two/brief-01.md", "text\n")
		w.commit("Another brief")
		w.merge = false
		w.onRequest = func() {}
		go func() {
			for i := 0; i < 12000; i++ {
				time.Sleep(5 * time.Millisecond)
				if now, err := gitOut(w.dir+"/origin.git", "rev-parse", "refs/heads/assay-upgrade-v2.0.0"); err == nil && now != first {
					break
				}
			}
			w.gl.Lock()
			w.merge = true
			w.gl.Unlock()
		}()
	}
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err, "\n", w.said)
	}
	w.upgraded()
	if !strings.Contains(w.main("docs/streams/two/records/brief-01/import.jsonl"), "approval") {
		t.Error("the brief that came later is not converted")
	}
	w.sh(w.dir+"/origin.git", "git", "merge-base", "--is-ancestor", first, "main")
	if n := strings.Count(w.said, "Somebody changed main"); n != 1 {
		t.Errorf("said %d times\n%s", n, w.said)
	}
}

// The merge comes between the look at the request and the fetch of main.
func TestUpgradeMergedBetweenTwoLooks(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	for _, back := range []bool{false, true} {
		w.onRequest = func() { w.late = true }
		if err := w.types("y\n", back); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if strings.Contains(w.said, "Somebody changed main") {
			t.Errorf("back %v said:\n%s", back, w.said)
		}
		if !back {
			w.upgraded()
		}
	}
	w.startedOld()
}

func TestUpgradeBack(t *testing.T) {
	if beside(t) {
		return
	}
	old := func(w *upgradeWorld) string {
		return w.main("") + w.read("config/roster.env") + w.read("cells/acme/cell.env") + releaseOf("deskboot")
	}
	t.Run("after the end", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		before := old(w)
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.write("log", "")
		if err := w.types("y\n", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if after := old(w); after != before {
			t.Errorf("after:\n%s\nbefore:\n%s", after, before)
		}
		if got := w.sh(w.dir+"/origin.git", "git", "diff", "--name-only", "main", w.sh(w.app, "git", "rev-list", "--max-parents=0", "main")); got != "" {
			t.Errorf("main differs in %s", got)
		}
		if !strings.HasSuffix(w.steps(), "cellctl-v1.0.0 up") {
			t.Errorf("steps:\n%s", w.steps())
		}
		w.startedOld()
		if exists(filepath.Join(w.dir, "cells/acme/shim/desknew")) {
			t.Error("a program of the new release is still among the wrappers of the desks")
		}
		// The old cellctl does not know --back, so the line that does is on the screen before it comes.
		if i := strings.Index(w.said, "\n"+pasted+" --back\n"); i < 0 || i > strings.Index(w.said, "Assay v1.0.0 is back") {
			t.Errorf("said:\n%s", w.said)
		}
	})
	t.Run("the programs that come back are of another release", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.installed("v1.0.0")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.write("at-back", "sed -i.orig s/=v1.0.0/=v0.9.0/ $B/deskboot\n")
		w.write("log", "")
		err := w.types("y\n", true)
		if err == nil || !strings.Contains(err.Error(), "say that they are v0.9.0 and not v1.0.0, so the desks are not started") {
			t.Errorf("got %v\n%s", err, w.said)
		}
		if strings.Contains(w.steps(), " up") || strings.Contains(w.said, "is back") {
			t.Errorf("steps:\n%s\nsaid:\n%s", w.steps(), w.said)
		}
	})
	t.Run("a folder that others can change", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.installed("v1.0.0")
		rootOwned = func(p string) error {
			if exists(filepath.Join(p, "deskinstall")) && !exists(filepath.Join(p, "desknew")) {
				return errors.New("uid 7")
			}
			return nil
		}
		const notice = "bin.old, and this upgrade can't be undone with --back"
		if err := w.types("y\n", false); err != nil || !strings.Contains(w.said, notice) || strings.Index(w.said, notice) > strings.Index(w.said, "Go on?") {
			t.Fatalf("%v\n%s", err, w.said)
		}
		before, requests := old(w)+w.steps(), len(w.gl.Changes)
		err := w.types("y\n", true)
		if err == nil || !strings.Contains(err.Error(), "can't be undone with --back") || strings.Contains(w.said, "Go on?") {
			t.Errorf("got %v\n%s", err, w.said)
		}
		if old(w)+w.steps() != before || len(w.gl.Changes) != requests || !exists(filepath.Join(w.dir, "running")) || exists(filepath.Join(w.dir, "cells/acme/upgrade/state.json")) {
			t.Errorf("something was changed:\n%s", w.steps())
		}
	})
	t.Run("another cell was closed for it", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.other()
		closed := "The cell other is still closed: CELLS_ROOT=" + w.dir + "/cells cellctl up other"
		for _, back := range []bool{false, true} {
			if err := w.types("y\n", back); err != nil || strings.Count(w.said, closed) != 1 {
				t.Errorf("%v\n%s", err, w.said)
			}
		}
	})
	t.Run("another cell came up again", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.write("cells/other/cell.env", "CELL_KIND=k8s\n")
		w.args = []string{"acme"}
		other := &Cell{Name: "other", Dir: filepath.Join(w.dir, "cells/other")}
		w.write("cells/other/run/cadence/.DS_Store", "") // neither this nor what an ended desk left behind holds it up
		w.programs()
		startOrphan(t, other, "review-desk")
		seen, up := markedCells, false
		markedCells = func() (map[cellstop.Marker][]cellstop.Marked, error) {
			if !up && strings.Contains(w.steps(), "cellctl-v2.0.0 up") { // the tools are exchanged
				up = true
				startDesk(t, other, "worker-desk")
			}
			return seen()
		}
		if err := w.types("y\n", false); err != nil || !up {
			t.Fatal(err, "\n", w.said)
		}
		if strings.Contains(w.said, "still closed") || !strings.Contains(w.said, "wants its own upgrade") {
			t.Errorf("said:\n%s", w.said)
		}
	})
	t.Run("settings that somebody changed since stay", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.write("config/roster.env", w.read("config/roster.env")+"ASSAY_TRUSTED_LOGINS=ada:1,bob:2\n")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.write("config/roster.env", "ASSAY_ALLOWED_REPOS=acme/app:ci:private,acme/more:private\nASSAY_TRUSTED_LOGINS=ada:1\n")
		now := w.read("config/roster.env")
		if err := w.types("y\n", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if w.read("config/roster.env") != now || !strings.Contains(w.said, "I leave them as they are now: ASSAY_ALLOWED_REPOS in ") {
			t.Errorf("roster:\n%s\nsaid:\n%s", w.read("config/roster.env"), w.said)
		}
		if got := w.read("cells/acme/cell.env"); !strings.Contains(got, "DESK_TOOLS_BIN="+w.dir+"/old\n") || strings.Contains(got, "CELL_ROOTS") {
			t.Errorf("cell.env:\n%s", got)
		}
	})
	t.Run("another cell runs with the tools", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.other()
		w.installed("v1.0.0")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.write("log", "")
		w.write("other", "")
		if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "cellctl down other") || w.steps() != "" {
			t.Errorf("got %v\n%s", err, w.steps())
		}
		_ = os.Remove(filepath.Join(w.dir, "other"))
		w.onRequest = func() { w.write("other", "") }
		if err := w.types("", true); err == nil || !strings.Contains(err.Error(), "cellctl down other") || strings.Contains(w.steps(), "root back") {
			t.Errorf("got %v\n%s", err, w.steps())
		}
		_ = os.Remove(filepath.Join(w.dir, "other"))
		if err := w.types("", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if got := releaseOf(filepath.Join(toolsDir, "deskboot")); got != "v1.0.0" {
			t.Errorf("installed: %s", got)
		}
	})
	t.Run("another cell runs with the old folder", func(t *testing.T) { // nothing of the old version is in /opt
		w := newUpgradeWorld(t, "gitlab")
		w.other()
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		refused := func(answers string) {
			t.Helper()
			if err := w.types(answers, true); err == nil || !strings.Contains(err.Error(), "cellctl down other") {
				t.Errorf("got %v", err)
			}
			if got := releaseOf(filepath.Join(w.dir, "old", "deskboot")); got != "v2.0.0" {
				t.Errorf("the folder has %s", got)
			}
			_ = os.Remove(filepath.Join(w.dir, "other"))
		}
		w.write("log", "")
		w.write("other", "")
		if refused("y\n"); w.steps() != "" {
			t.Errorf("it did\n%s", w.steps())
		}
		w.onRequest = func() { w.write("other", "") }
		refused("")
		if err := w.types("", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if got := releaseOf(filepath.Join(w.dir, "old", "deskboot")); got != "v1.0.0" {
			t.Errorf("the folder has %s", got)
		}
	})
	t.Run("the desks got other tools", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.write("mixed", w.dir+"/new")
		if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "the tools of v2.0.0 and not with those of v1.0.0") || strings.Contains(w.said, "is back") {
			t.Errorf("got %v\n%s", err, w.said)
		}
	})
	t.Run("main moves while it waits", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.onRequest = func() {
			w.sh(w.app, "git", "pull", "--quiet", "--ff-only", "origin", "main")
			w.write("app/README.md", "changed\n")
			w.write("app/docs/streams/one/records/brief-01/import.jsonl", w.main("docs/streams/one/records/brief-01/import.jsonl")+"\n")
			w.commit("Work goes on")
		}
		if err := w.types("y\n", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if w.pin() != "assay v1.0.0" || w.main("README.md") != "changed" || strings.Contains(w.main(""), "records") {
			t.Errorf("main:\n%s\nsaid:\n%s", w.main(""), w.said)
		}
		w.startedOld()
	})
	t.Run("a later change stands in the way", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.sh(w.app, "git", "pull", "--quiet", "--ff-only", "origin", "main")
		w.write("app/.assay-versions", strings.ReplaceAll(w.main(".assay-versions"), "v2.0.0", "v2.0.1"))
		w.commit("Somebody pins another release")
		want := "I cannot take it back in them:\n  .assay-versions\nTake that later change back on main with a request of your own, then type `cellctl upgrade --back` again.\nThe cell stays at v2.0.0"
		if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), want) || !exists(filepath.Join(w.dir, "running")) {
			t.Fatalf("got %v", err)
		}
		w.sh(w.app, "git", "revert", "--no-edit", "HEAD")
		w.sh(w.app, "git", "push", "--quiet", "origin", "HEAD:main")
		if err := w.types("y\n", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		w.startedOld()
	})
	t.Run("another one's pin stays", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.write("app/.assay-versions", "assay v2.0.0\n"+w.read("asset"))
		w.write("app/docs/streams/one/records/brief-01/import.jsonl", "{}\n")
		w.commit("Somebody pins the new release")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		if err := w.types("y\n", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if len(w.gl.Changes) != 0 || strings.Contains(w.said, "you merge it") || !strings.Contains(w.said, "still pins v2.0.0") {
			t.Errorf("%d requests; said:\n%s", len(w.gl.Changes), w.said)
		}
		w.startedOld()
	})
	t.Run("before the merge", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		before := old(w)
		w.merge = false
		w.onRequest = func() { panic("window closed") }
		func() {
			defer func() { _ = recover() }()
			_ = w.types("y\n", false)
		}()
		if err := w.types("y\n", true); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		for _, c := range w.gl.Changes {
			if c.State != "closed" {
				t.Errorf("request %d is %s", c.IID, c.State)
			}
		}
		if after := old(w); after != before || !exists(filepath.Join(w.dir, "running")) {
			t.Errorf("after:\n%s", after)
		}
	})
	t.Run("not possible", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.sh(w.app, "git", "pull", "-q", "--ff-only", "origin", "main")
		w.write("app/.assay-versions", "assay v2.0.0\nmore\n")
		w.commit("Another pin")
		w.write("app/.assay-versions", "assay v2.0.1\n")
		w.commit("A later pin")
		if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), ".assay-versions") || !strings.Contains(err.Error(), "its desks run") {
			t.Errorf("got %v", err)
		}
		if !exists(filepath.Join(w.dir, "running")) || releaseOf("deskboot") != "v2.0.0" {
			t.Error("the new version does not run")
		}
	})
}

// The words of the first-time line, as long as the cellctl on the PATH does not know the verb.
func TestUpgradeNamesTheWayBackIn(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("old/cellctl", "#!/bin/sh\nexit 1\n")
	if got := again("Type `cellctl upgrade --back`."); got != "Type `"+pasted+" --back`." {
		t.Error(got)
	}
	named = " acme"
	if got := again("Type `cellctl upgrade` again, or `cellctl upgrade --back`."); got != "Type `"+pasted+" acme` again, or `"+pasted+" acme --back`." {
		t.Error(got)
	}
	doc, err := os.ReadFile("../../../../scripts/upgrade.sh")
	if err != nil || !strings.Contains(string(doc), "#   "+pasted+"\n") {
		t.Errorf("scripts/upgrade.sh names another line (%v)", err)
	}
}

// What is saved for the way back has no credential in it.
func TestUpgradeSavesNoToken(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("config/worker-app.pem", "glpat-worker")
	w.write("cells/acme/cell.env", w.read("cells/acme/cell.env")+"ANTHROPIC_CUSTOM_HEADERS=glpat-worker\n")
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err)
	}
	out, _ := exec.Command("grep", "-rl", "glpat-worker", filepath.Join(w.dir, "cells/acme/upgrade")).Output()
	if len(out) != 0 {
		t.Errorf("a token was copied to %s", out)
	}
	var st upgradeState
	if err := json.Unmarshal([]byte(w.read("cells/acme/upgrade/last.json")), &st); err != nil || st.From != "v1.0.0" {
		t.Errorf("last.json: %+v, %v", st, err)
	}
}

// installed puts a release into the place of the tools, as an install of root's leaves it.
func (w *upgradeWorld) installed(release string) {
	for _, name := range []string{"cellctl", "deskboot", "statusgen", "deskinstall"} {
		w.write("opt/desk-tools/bin/"+name, strings.NewReplacer("REL", release, "WORLD", w.dir).Replace(upgradeStub))
	}
	w.write("cells/acme/cell.env", strings.ReplaceAll(w.read("cells/acme/cell.env"), w.dir+"/old", toolsDir))
	if err := os.RemoveAll(filepath.Join(w.dir, "old")); err != nil {
		w.t.Fatal(err)
	}
}

// What the user can write is only read by root, and what root starts is what main pins now.
func TestUpgradeWhatRootStarts(t *testing.T) {
	if beside(t) {
		return
	}
	const cache = ".cache/assay/v2.0.0/"
	t.Run("not what stands in the cache", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.onRequest = func() {
			for _, name := range []string{"deskinstall", "cellctl"} {
				w.write(cache+"bin/"+name, "#!/bin/sh\necho planted >> "+w.dir+"/log\n")
			}
		}
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		w.upgraded()
		if strings.Contains(w.read("log")+w.read(cache+"bin/cellctl"), "planted") {
			t.Errorf("it was started or is still there:\n%s", w.read("log"))
		}
		if !regexp.MustCompile(`(?s)person merges.* --stage .* --pinned `).MatchString(w.read("log")) {
			t.Errorf("the release is not unpacked again after the merge:\n%s", w.read("log"))
		}
	})
	t.Run("the pins of the main that was fetched", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.installed("v1.0.0")
		euid = func() int { return 1000 }
		begin := w.sh(w.app, "git", "rev-parse", "HEAD")
		// While root is at work the origin lets nobody in, and the branch here is somewhere else.
		w.write("bin/sudo", "#!/bin/sh\nshift; [ $# != 0 ] || exit 0\ncd "+w.dir+"; mv origin.git shut; echo root alone >> log\n"+
			"git -C app update-ref refs/remotes/origin/main "+begin+"\n\"$@\"; r=$?; mv shut origin.git; exit $r\n")
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		placed := releaseOf(filepath.Join(toolsDir, "deskboot"))
		main := w.sh(w.dir, "git", "-C", "origin.git", "rev-parse", "main")
		if placed != "v2.0.0" || !regexp.MustCompile(`--pinned `+regexp.QuoteMeta(w.app)+` --assets \S+ --commit `+main+`\b`).MatchString(w.read("log")) || !strings.Contains(w.said, " at "+main[:12]+".") {
			t.Errorf("%s, not the commit %s:\n%s\n%s", placed, main, w.read("log"), w.said)
		}
		if err := w.types("y\n", true); err != nil || strings.Count(w.read("log"), "root alone") != 2 || releaseOf(filepath.Join(toolsDir, "deskboot")) != "v1.0.0" {
			t.Errorf("back: %v\n%s", err, w.read("log"))
		}
	})
	t.Run("an archive without the signature", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		signed = func([]byte, string, string) error { return errors.New("not signed") }
		if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "right signature") || strings.Contains(w.steps(), "root") {
			t.Errorf("got %v\n%s", err, w.steps())
		}
	})
	for name, owned := range map[string]error{"the installed one": nil, "an installed one that others can change": errors.New("uid 7")} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.installed("v1.5.0")
			rootOwned = func(p string) error {
				if p == filepath.Join(toolsDir, "deskinstall") {
					return owned
				}
				return nil
			}
			if err := w.types("y\n", false); err != nil {
				t.Fatal(err)
			}
			want := map[bool]string{true: "deskinstall-v1.5.0 --pinned", false: "deskinstall-v2.0.0 --pinned"}[owned == nil]
			if !strings.Contains(w.read("log"), want) {
				t.Errorf("want %s in:\n%s", want, w.read("log"))
			}
		})
	}
	t.Run("main pins another release by now", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.write("fail", "deskinstall --pinned")
		if err := w.types("y\n", false); err == nil {
			t.Fatal("it did not stop")
		}
		w.sh(w.app, "git", "pull", "-q", "--ff-only", "origin", "main")
		w.write("app/.assay-versions", strings.ReplaceAll(w.read("app/.assay-versions"), "desk-tools", "other-tools"))
		w.commit("Another pin")
		w.write("beside/upgrade-assay", "#!/bin/sh\nexit 0\n")
		w.write("log", "")
		if err := w.types("", false); err == nil || !strings.Contains(err.Error(), "pins no release now and not v2.0.0") || strings.Contains(w.steps(), "root") {
			t.Errorf("got %v\n%s", err, w.steps())
		}
	})
}

func TestUpgradeRootScript(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("new/deskinstall", "#!/bin/sh\necho \"started $*\"; dirname $0; exit 7\n")
	w.pack()
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(w.read("release.tar.gz"))))
	file, opt := filepath.Join(w.dir, "release.tar.gz"), filepath.Join(w.dir, "root", "opt")
	run := func(sum, in string) (string, int) {
		cmd := exec.Command("/bin/sh", "-c", asRootScript, "sh", file, sum, opt, in, "--pinned", "a b")
		out, _ := cmd.CombinedOutput()
		return string(out), cmd.ProcessState.ExitCode()
	}
	if out, code := run(sum, opt); code != 7 || !strings.HasPrefix(out, "started --pinned a b\n"+opt+"/") {
		t.Errorf("exit %d: %s", code, out)
	}
	if fi, err := os.Stat(opt); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("the folder that it made is closed to the person: %v, %v", fi, err)
	}
	if left, _ := os.ReadDir(opt); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	if out, code := run(strings.Repeat("0", 64), opt); code != 5 || strings.Contains(out, "started") {
		t.Errorf("another archive: exit %d: %s", code, out)
	}
	// 1 is what sudo says without a password.
	if out, code := run(sum, file); code != 5 || strings.Contains(out, "started") {
		t.Errorf("no place for it: exit %d: %s", code, out)
	}
}

// The password is asked for every time and counts for the one program. What runs after it has no
// terminal.
func TestUpgradeSudo(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	euid = func() int { return 1000 }
	sudo := w.read("bin/sudo")
	w.write("bin/sudo", strings.Replace(sudo, "shift;", "shift; [ $# = 0 ] || [ -f "+w.dir+"/typed ] || { touch "+w.dir+"/typed; exit 1; };", 1))
	if err := w.types("y\n\n", false); err != nil {
		t.Fatal(err)
	}
	w.upgraded()
	var got []string
	for _, l := range strings.Split(w.read("log"), "\n") {
		if strings.HasPrefix(l, "sudo") || strings.Contains(l, " --pinned") || strings.HasPrefix(l, "claude") {
			got = append(got, strings.Join(strings.Fields(l)[:2], " ")+map[bool]string{true: " and a program"}[strings.Contains(l, "/bin/sh")])
		}
	}
	if want := "sudo -k|sudo -k and a program|sudo -k and a program|deskinstall-v2.0.0 --pinned|sudo -k|claude plugin"; strings.Join(got, "|") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
	if n := strings.Count(w.said, "The password was not given."); n != 1 {
		t.Errorf("said %d times", n)
	}
	out, err := (&upgrade{}).apart(exec.Command("/bin/sh", "-c", "echo $$; ps -o pgid= -p $$; tty"))
	if f := strings.Fields(out); err == nil || len(f) < 2 || f[0] != f[1] {
		t.Errorf("not in a session of its own: %q, %v", out, err)
	}
}

func TestUpgradeNoPlaceForTheTools(t *testing.T) {
	if !isDir("/proc/self") {
		t.Skip("could-not-check: no folder here in which root cannot write")
	}
	w := newUpgradeWorld(t, "gitlab")
	toolsDir = "/proc/desk-tools/bin"
	w.unchanged("y\n", "nothing can be written there", "COPY --from=")
}

// The person is sent only to a request that brings what this program pushed.
func TestUpgradeOnlyItsOwnRequest(t *testing.T) {
	if beside(t) {
		return
	}
	const branch = "assay-upgrade-v2.0.0"
	foreign := func(w *upgradeWorld) {
		git := w.dir + "/origin.git"
		c := w.sh(git, "git", "commit-tree", "main^{tree}", "-p", branch, "-m", "something else")
		w.sh(git, "git", "update-ref", "refs/heads/"+branch, c)
	}
	t.Run("one of a fork", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.gl.Changes[50] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 50, Author: 1, State: "opened"}, Source: branch, Target: "main", Fork: true, SHA: strings.Repeat("a", 40)}
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		if w.pin() != "assay v2.0.0" || w.gl.Changes[50].State != "opened" || strings.Contains(w.said, "merge_requests/50") {
			t.Errorf("said:\n%s", w.said)
		}
	})
	t.Run("one that goes elsewhere", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.gl.Changes[50] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 50, Author: 1, State: "opened", Body: requestLead}, Source: branch, Target: "other", SHA: strings.Repeat("a", 40)}
		if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "it does not go to main") || strings.Contains(w.said, "Merge this") {
			t.Errorf("got %v\n%s", err, w.said)
		}
	})
	t.Run("another commit while it waits", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.merge = false
		w.onRequest = func() { foreign(w) }
		if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "Don't merge it.") {
			t.Errorf("got %v\n%s", err, w.said)
		}
		w.onRequest = func() { w.merge = true }
		if err := w.types("", false); err != nil {
			t.Fatal(err)
		}
		w.upgraded()
	})
	t.Run("another commit is merged", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.onRequest = func() { foreign(w) }
		if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "Look at what came into main with it.") || strings.Contains(w.steps(), "root") {
			t.Errorf("got %v\n%s", err, w.steps())
		}
		if err := w.types("", false); err != nil {
			t.Fatal(err)
		}
		if w.pin() != "assay v2.0.0" || !strings.Contains(w.said, "Assay v2.0.0 is running.") {
			t.Errorf("said:\n%s", w.said)
		}
	})
}

// Only the upgrade opens a request without a merge hold, and only for its own branch to main.
func TestUpgradeOpensReadyOnlyItsOwn(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.onRequest = func() {}
	if err := w.types("y\n", false); err != nil {
		t.Fatal(err)
	}
	c := w.gl.Changes[1]
	if len(w.gl.Changes) != 1 || c.Source != "assay-upgrade-v2.0.0" || c.Target != "main" || c.Fork || c.Draft {
		t.Errorf("the request: %+v", c)
	}
	if !strings.HasPrefix(c.Body, "Opened by `cellctl upgrade`. No reviewer has seen this request.\nMerge it only if you started the upgrade yourself") || !strings.Contains(w.said, "Merge this, number 1: ") {
		t.Errorf("its text:\n%s\nsaid:\n%s", c.Body, w.said)
	}
	w.gl.Changes[50] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 50, Author: 1, State: "opened", Body: "mine"}, Source: "assay-upgrade-v2.0.0-back", Target: "main", Draft: true, SHA: strings.Repeat("a", 40)}
	if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "did not open it") || !w.gl.Changes[50].Draft {
		t.Errorf("a draft of somebody else: %v", err)
	}
	w.gl.Changes[50].Body = requestLead + "Hold-until: #99\n"
	if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "did not open it") || !w.gl.Changes[50].Draft {
		t.Errorf("a draft of somebody else with our words: %v", err)
	}
	w.gl.Changes[50].Author = 10
	if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "holds this change until #99 merges") || !w.gl.Changes[50].Draft {
		t.Errorf("a draft with a hold: %v", err)
	}
	f, _ := w.roleForge("worker")
	for _, to := range []string{"", "v2", "v2.0.0-other", "v2.0.0/../main"} {
		if err := (&upgrade{c: &Cell{Repo: w.app}, st: upgradeState{To: to}}).openReady(f, "t", "b"); err == nil || !strings.Contains(err.Error(), "not a branch of an upgrade") {
			t.Errorf("%q: %v", to, err)
		}
	}
	// openReady <- request <- run, goBack <- whole, which the command starts behind its gate for a terminal
	for name, want := range map[string][]string{"openReady": {"request"}, "request": {"goBack", "run"}, "goBack": {"run", "whole"}} {
		var got []string
		files, _ := filepath.Glob("*.go")
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range parsed.Decls {
				fn, ok := d.(*ast.FuncDecl)
				ast.Inspect(d, func(n ast.Node) bool {
					if s, is := n.(*ast.SelectorExpr); is && s.Sel.Name == name {
						by := "a variable"
						if ok {
							by = fn.Name.Name
						}
						got = append(got, by)
					}
					return true
				})
			}
		}
		slices.Sort(got)
		if got = slices.Compact(got); !slices.Equal(got, want) {
			t.Errorf("%s is used by %q, want %q", name, got, want)
		}
	}
}

// No part of an address that is a name or a token, and nothing that moves the cursor, reaches the screen.
func TestUpgradeCleanScreen(t *testing.T) {
	if got := clean("a https://me:glpat-1@h.test/x\tb\nssh://git@github.com/y \x1b[2J\u202e"); got != `a https://h.test/x b`+"\n"+`ssh://github.com/y \x1b[2J\u202e` {
		t.Errorf("%q", got)
	}
	w := newUpgradeWorld(t, "github")
	git := w.read("bin/git")
	w.write("bin/git", strings.Replace(strings.Replace(git, "https://", "https://me:glpat-1@", 1), "case \"$*\" in", "case \"$*\" in *fetch*) echo https://me:glpat-1@github.com refuses >&2; exit 1 ;;", 1))
	if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "github.com does not let this shell fetch acme/app") || strings.Contains(again(err.Error()), "glpat-1") {
		t.Errorf("got %v", err)
	}
	if out := w.plan(); strings.Contains(out, "glpat-1") || !strings.Contains(out, "acme/app") {
		t.Errorf("the report:\n%s", out)
	}
}

// GitLab was told to merge while a check is red. Every end says so until it is strict again.
func TestUpgradeRemindsOfTheSwitch(t *testing.T) {
	if beside(t) {
		return
	}
	const words = "Switch \"Pipelines must succeed\" on again at "
	strict := func(w *upgradeWorld, on bool) {
		w.gl.Settings = map[string]any{"only_allow_merge_if_pipeline_succeeds": on}
	}
	for name, how := range map[string]struct {
		close, back bool
	}{"merged": {}, "closed": {close: true}, "taken back": {back: true}} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			strict(w, true)
			w.close = how.close
			w.onRequest = func() { strict(w, false) }
			says := func(want bool) {
				t.Helper()
				if strings.Contains(w.said, words+w.gl.URL) != want {
					t.Errorf("want %v; said:\n%s", want, w.said)
				}
			}
			if err := w.types("y\n", false); err != nil {
				t.Fatal(err)
			}
			says(true)
			if how.back {
				if err := w.types("y\n", true); err != nil {
					t.Fatal(err)
				}
				says(true)
			}
			_ = w.types("", false)
			says(true)
			strict(w, true)
			for range 2 {
				_ = w.types("", false)
				says(false)
			}
			strict(w, false)
			_ = w.types("", false)
			says(false) // the person's own choice by now
		})
	}
	t.Run("stopped", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		strict(w, true)
		w.onRequest = func() { strict(w, false) }
		w.write("fail", "deskinstall --pinned")
		if err := w.types("y\n", false); err == nil || !strings.Contains(w.said, words) {
			t.Errorf("got %v\n%s", err, w.said)
		}
	})
}

// On GitLab the job for the board records what was merged. It needs the account of the board in the
// roster and the text of the merge request in the merge commit, and only a person can see to both.
func TestUpgradeLetsTheBoardRecordMerges(t *testing.T) {
	if beside(t) {
		return
	}
	const (
		writer   = "ASSAY_TRUSTED_BOT_SLUGS=board-writer=gitlab:keeper:12\nASSAY_GITLAB_ROLE_EMAILS=board-writer=ada@example.test\n"
		noName   = "the roster has to name the account of the board"
		noText   = "One setting of the project is yours"
		noJob    = "does not record what you merge yet, so a merged brief stays at `todo` and the verify desk is not offered it. How to bring the new lines into .gitlab-ci.yml: https://github.com/medici-finance/assay/blob/main/docs/adopting-assay-gitlab.md#2f-1-how-the-board-learns-of-a-merge"
		mine     = "- push --force"
		copyThis = "/-/settings/ci_cd > Variables > STATUSGEN_ROSTER_ENV"
	)
	for name, c := range map[string]struct {
		roster, token, text, job string
		asks                     bool // before the question
		said                     string
	}{
		"nothing is there":            {"", "glpat-board", "", "", true, noText},
		"only one line of the roster": {strings.SplitAfter(writer, "\n")[0], "glpat-board", "", "", true, noText},
		"all but the text":            {writer, "glpat-board", "", "", false, noText},
		"all is there":                {writer, "", deskkit.GitLabMergeText, "", false, ""},
		"without the reference":       {writer, "", strings.TrimSuffix(deskkit.GitLabMergeText, "See merge request %{reference}"), "", false, noText},
		"with another first line":     {writer, "", "%{title}\n\n%{description}\n\nSee merge request %{reference}", "", false, noText},
		"the title right below":       {writer, "", strings.Replace(deskkit.GitLabMergeText, "\n\n%{title}", "\n%{title}", 1), "", false, noText},
		"without the description":     {writer, "", strings.Replace(deskkit.GitLabMergeText, "%{description}\n\n", "", 1), "", false, noText},
		"with lines of its own":       {writer, "", "Merge branch '%{source_branch}' into '%{target_branch}'\r\n\r\n%{title}\r\n\r\n%{description}\r\n\r\n%{co_authored_by}\r\n\r\nSee merge request %{local_reference}\r\n", "", false, ""},
		"the cell has no such token":  {"", "", deskkit.GitLabMergeText, "", false, noName},
		"the job was changed":         {"", "glpat-board", "", mine, true, noJob},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.write("config/roster.env", w.read("config/roster.env")+c.roster)
			w.gl.Users = append(w.gl.Users, gitlabtest.User{ID: 12, Username: "keeper", Email: "ada@example.test", Bot: true})
			w.gl.Tokens["glpat-board"] = 12
			w.gl.Settings = map[string]any{"merge_commit_template": c.text}
			if c.token != "" {
				w.write("config/gitlab-board-writer.token", c.token+"\n")
			}
			w.write("job-v1.0.0", jobText("v1.0.0"))
			w.write("job-v2.0.0", strings.Replace(jobText("v2.0.0"), "- push", "- |\n      statusgen reconcile --apply --repo \"${THIS}\"\n      push", 1))
			w.write("app/.gitlab-ci.yml", strings.Replace(jobText("v1.0.0"), "- push", cmp.Or(c.job, "- push"), 1))
			w.commit("Jobs")
			err := w.types("y\n", false)
			if c.asks {
				if err == nil || !strings.Contains(err.Error(), "Your token for it belongs to keeper.") || strings.Contains(err.Error(), copyThis) || !strings.Contains(err.Error(), "Nothing was changed.") || strings.Contains(err.Error(), "takes the place") {
					t.Fatalf("got %v", err)
				}
				_, line, _ := strings.Cut(err.Error(), "type:\n   ")
				line, _, _ = strings.Cut(line, "\n")
				w.sh(w.dir, "/bin/sh", "-c", line)
				err = w.types("y\n", false)
			}
			if err != nil {
				t.Fatalf("%v\n%s", err, w.said)
			}
			for again := range 2 { // it is said until it is done
				for _, s := range []string{noName, noText, noJob} {
					if strings.Contains(w.said, s) != (s == c.said) {
						t.Errorf("run %d: %q is wrong here:\n%s", again+1, s, w.said)
					}
				}
				if want := deskkit.GitLabMergeTextLacks(c.text); c.said == noText && strings.Contains(w.said, want) != (c.text != "") || strings.Contains(w.said, deskkit.GitLabMergeText) != (c.said == noText && c.text == "") {
					t.Errorf("it does not say what to do there:\n%s", w.said)
				}
				if strings.Contains(w.said, "  statusgen reconcile") {
					t.Errorf("a line that no other can make place for:\n%s", w.said)
				}
				if err := w.types("", false); err != nil || !strings.Contains(w.said, "nothing to upgrade") {
					t.Fatalf("typed again: %v\n%s", err, w.said)
				}
			}
		})
	}
}

// The board's list of work without a record can be read once the roster names its writer: the command
// that does it has nothing to fill in.
func TestUpgradeNamesTheWriterOfTheBoard(t *testing.T) {
	for name, roster := range map[string]string{
		"nothing there":    "",
		"others there":     "ASSAY_TRUSTED_BOT_SLUGS=\"worker=gitlab:worker:10\"\nASSAY_GITLAB_ROLE_EMAILS=worker=w@h.test\n",
		"without a number": "export ASSAY_TRUSTED_BOT_SLUGS=worker=gitlab:worker:10,board-writer=gitlab:keeper\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.write("config/roster.env", w.read("config/roster.env")+roster)
			w.gl.Users = append(w.gl.Users, gitlabtest.User{ID: 12, Username: "keeper", Email: "ada@example.test", Bot: true})
			w.gl.Tokens["glpat-board"] = 12
			w.write("config/gitlab-board-writer.token", "glpat-board\n")
			w.write("app/other", "x")
			w.commit("chore(board): reconcile 2030-01-01")
			forgeFor = func(_ deskkit.ForgeRepo, role string, _ ...deskkit.RequestObserver) (deskkit.Forge, error) {
				return w.roleForge(role)
			}
			w.write("fail", "statusgen migrate records-v1")
			t.Setenv("FAILS", "held-unread: the roster names no board writer")
			err := w.types("y\n", false)
			if err == nil || !strings.Contains(err.Error(), "Your token for it belongs to keeper.") || strings.Contains(err.Error(), "held-unread") {
				t.Fatalf("got %v", err)
			}
			if strings.Contains(err.Error(), "In ASSAY_TRUSTED_BOT_SLUGS it takes the place of the entry board-writer=gitlab:keeper.") != (name == "without a number") || !strings.Contains(err.Error(), "lists work that has no record") || strings.Contains(err.Error(), "In ASSAY_GITLAB") {
				t.Errorf("got %v", err)
			}
			_, line, _ := strings.Cut(err.Error(), "type:\n   ")
			line, _, _ = strings.Cut(line, "\n")
			w.sh(w.dir, "/bin/sh", "-c", line)
			vals := w.read("config/roster.env")
			bots := lineOf(vals, "ASSAY_TRUSTED_BOT_SLUGS")
			if strings.Count(vals, "board-writer=gitlab:keeper:12") != 1 || strings.Count(vals, "board-writer=gitlab") != 1 || strings.Count(vals, "board-writer=ada@example.test") != 1 || roster != "" && !strings.Contains(vals[bots[0]:bots[1]], "worker=gitlab:worker:10") {
				t.Errorf("%s\ngave\n%s", line, vals)
			}
		})
	}
	// The address of a service account is one that GitLab shows to that account alone.
	const mail = "service_account_1@noreply.h.test"
	for name, c := range map[string][3]string{
		"the cell has its token": {mail, "Your token for it belongs to keeper.", "board-writer=gitlab:keeper:12"},
		"the token is another's": {"other@h.test", "I do not know which bot account " + mail + " belongs to.", "board-writer=gitlab:NAME:NUMBER"},
		"the cell has no token":  {"", "I do not know which bot account " + mail + " belongs to.", "/acme/app/-/project_members"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.gl.Users = append(w.gl.Users, gitlabtest.User{ID: 12, Username: "keeper", Email: c[0], Private: true, Bot: true})
			w.gl.Tokens["glpat-board"] = 12
			w.write("app/other", "x")
			w.sh(w.app, "git", "config", "user.email", mail)
			w.commit("chore(board): reconcile 2030-01-01")
			sha := w.sh(w.app, "git", "rev-parse", "HEAD")
			w.gl.Commits[sha] = gitlabtest.Commit{SHA: sha, AuthorEmail: mail}
			// Who made the request with such a commit is not to be trusted with the board for that.
			w.gl.Changes[40] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 40, Author: 10, State: "merged"}, Source: "board/reconcile", Target: "main", SHA: sha, Commits: []string{sha}, Merged: time.Now(), Merge: strings.Repeat("b", 40)}
			forgeFor = func(_ deskkit.ForgeRepo, role string, _ ...deskkit.RequestObserver) (deskkit.Forge, error) {
				return w.roleForge(role)
			}
			if c[0] != "" {
				w.write("config/gitlab-board-writer.token", "glpat-board\n")
			}
			w.write("fail", "statusgen migrate records-v1")
			t.Setenv("FAILS", "held-unread: the roster names no board writer")
			err := w.types("y\n", false)
			address := "board-writer=ADDRESS" // anybody can put any address into a commit
			if c[0] == mail {
				address = "board-writer=" + mail
			}
			for _, want := range []string{c[1], c[2], address} {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("no %q in\n%v", want, err)
				}
			}
		})
	}
	// GitHub says of an account whether it is a bot.
	for kind, want := range map[string]string{"Bot": "It was keeper. If you trust that account with the board, type:\n   echo ASSAY_TRUSTED_BOT_SLUGS=board-writer=github:keeper:12", "User": "board-writer=github:NAME:NUMBER"} {
		t.Run(kind+" on GitHub", func(t *testing.T) {
			w := newUpgradeWorld(t, "github")
			w.write("config/roster.env", "ASSAY_ALLOWED_REPOS=acme/app:ci:private\n")
			w.write("app/other", "x")
			w.commit("chore(board): reconcile 2030-01-01")
			sha := w.sh(w.app, "git", "rev-parse", "HEAD")
			hub := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				rw.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/commits/"+sha) {
					_, _ = fmt.Fprintf(rw, `{"sha":%q,"commit":{"verification":{"verified":false,"reason":"unsigned"}},"author":{"login":"keeper","id":12,"type":%q}}`, sha, kind)
					return
				}
				_, _ = fmt.Fprint(rw, "[]")
			}))
			defer hub.Close()
			forgeFor = func(deskkit.ForgeRepo, string, ...deskkit.RequestObserver) (deskkit.Forge, error) {
				return &deskkit.GitHubForge{Token: "ghs_x", BaseURL: hub.URL}, nil
			}
			w.write("fail", "statusgen migrate records-v1")
			t.Setenv("FAILS", "held-unread: the roster names no board writer")
			if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("no %q in\n%v", want, err)
			}
		})
	}
}

// The history names a merged branch after the line that it was merged into, whatever their dates.
func TestUpgradeTakesTheNewestBoard(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	board := func(day, mail string) {
		w.write("app/board-"+day, "x")
		w.sh(w.app, "git", "add", "-A")
		w.sh(w.app, "/bin/sh", "-c", "GIT_COMMITTER_DATE=2030-01-"+day+"T00:00:00Z git -c user.email="+mail+" commit -q -m 'chore(board): reconcile 2030-01-"+day+"'")
	}
	w.sh(w.app, "git", "checkout", "-q", "-b", "new")
	board("09", "new@h.test")
	want := w.sh(w.app, "git", "rev-parse", "HEAD")
	w.sh(w.app, "git", "checkout", "-q", "main")
	board("02", "old@h.test")
	w.sh(w.app, "git", "merge", "-q", "--no-ff", "-m", "Merge new", "new")
	w.sh(w.app, "git", "checkout", "-q", "-b", "late", "new~1")
	board("01", "older@h.test")
	w.sh(w.app, "git", "checkout", "-q", "main")
	w.sh(w.app, "git", "merge", "-q", "--no-ff", "-m", "Merge late", "late")
	u := &upgrade{c: &Cell{Repo: w.app}, main: w.sh(w.app, "git", "rev-parse", "HEAD")}
	if sha, mail := u.lastBoard(); sha != want || mail != "new@h.test" {
		t.Errorf("got %s by %s", sha, mail)
	}
}

func TestUpgradeWritesNoFileThroughALink(t *testing.T) {
	if beside(t) {
		return
	}
	const settings = `{"extraKnownMarketplaces":{"assay":{"source":{"ref":"v1.0.0"}}}}`
	for name, plant := range map[string]func(w *upgradeWorld){
		"a new file": func(w *upgradeWorld) {
			w.write("mine/settings.json", strings.Replace(settings, "v1.0.0", "v2.0.0", 1))
			w.sh(w.app, "ln", "-s", w.dir+"/mine", ".claude")
		},
		"the file": func(w *upgradeWorld) {
			w.sh(w.app, "mkdir", "-p", ".claude")
			w.sh(w.app, "ln", "-s", w.dir+"/mine/settings.json", ".claude/settings.json")
		},
		"its folder": func(w *upgradeWorld) { w.sh(w.app, "ln", "-s", w.dir+"/mine", ".claude") },
		"no link":    func(w *upgradeWorld) { w.write("app/.claude/settings.json", settings) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.write("mine/settings.json", settings)
			plant(w)
			w.commit("Settings")
			if err := w.types("y\n", false); err != nil {
				t.Fatalf("%v\n%s", err, w.said)
			}
			if name == "a new file" {
				if strings.Contains(w.said, "is a link") {
					t.Errorf("said:\n%s", w.said)
				}
				return
			}
			if w.read("mine/settings.json") != settings {
				t.Errorf("written: %s", w.read("mine/settings.json"))
			}
			if name == "no link" {
				if !strings.Contains(w.main(".claude/settings.json"), "v2.0.0") || strings.Contains(w.said, "is a link") {
					t.Errorf("%s\n%s", w.main(".claude/settings.json"), w.said)
				}
			} else if !strings.Contains(w.said, "It names the plugin of v1.0.0; put v2.0.0 there.") {
				t.Errorf("not said:\n%s", w.said)
			}
		})
	}
}

// jobText is what a release writes for GitLab: v1.0.0 without the project's name, v2.0.0 with it.
func jobText(release string) string {
	lint, board, note := "statusgen --lint", "statusgen --root .", ""
	if release == "v2.0.0" {
		note = "  # What the lint reads.\n"
		lint, board = lint+` --repo "${THIS}"`, board+` --repo "${THIS}"`
	}
	return "# Assay\n\nlint:\n  stage: test\n  # tags: [YOURS]\n" + note + "  script:\n    - fetch\n    - " + lint + "\n\nboard:\n  stage: build\n  # tags: [YOURS]\n  script:\n    - fetch\n    - " + board + "\n    - push\n"
}

func TestUpgradeBringsTheJobFileUp(t *testing.T) {
	if beside(t) {
		return
	}
	begin := func(t *testing.T, forge, has string) *upgradeWorld {
		w := newUpgradeWorld(t, forge)
		w.write("job-v1.0.0", jobText("v1.0.0"))
		w.write("job-v2.0.0", jobText("v2.0.0"))
		if has != "" {
			w.write("app/.gitlab-ci.yml", has)
			w.commit("Jobs")
		}
		return w
	}
	const sentence, plan = "up to this version by myself", "the lines that Assay wrote"
	tagged := func(release string) string { // a comment that comes beside such a line is not worth a conflict
		return strings.NewReplacer("# tags: [YOURS]", "tags: [ours]", "  # What the lint reads.\n", "").Replace(jobText(release)) + "\nown:\n  script: make\n"
	}
	for name, c := range map[string]struct {
		has, want string
		said      []string
	}{
		"as it was written":  {jobText("v1.0.0"), jobText("v2.0.0"), []string{plan}},
		"with lines of ours": {tagged("v1.0.0"), tagged("v2.0.0"), []string{plan}},
		"with a changed line": {strings.Replace(jobText("v1.0.0"), "--lint", "--lint --strict", 1), strings.Replace(jobText("v1.0.0"), "--lint", "--lint --strict", 1),
			[]string{sentence, `- statusgen --lint --repo "${THIS}"`, `- statusgen --root . --repo "${THIS}"`}},
		"brought up by hand": {"mine:\n  script:\n    - statusgen --lint --strict --repo=a/b\n    - statusgen --root . --repo a/b\n", "mine:\n  script:\n    - statusgen --lint --strict --repo=a/b\n    - statusgen --root . --repo a/b\n", nil},
		"up to date":         {jobText("v2.0.0"), jobText("v2.0.0"), nil},
		"none":               {"", "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := begin(t, "gitlab", c.has)
			if err := w.types("y\n", false); err != nil {
				t.Fatalf("%v\n%s", err, w.said)
			}
			if got, _ := os.ReadFile(filepath.Join(w.app, ".gitlab-ci.yml")); string(got) != c.want {
				t.Errorf("the file is now\n%s", got)
			}
			for _, s := range []string{sentence, plan} {
				if strings.Contains(w.said, s) != slices.Contains(c.said, s) {
					t.Errorf("%q is wrong here:\n%s", s, w.said)
				}
			}
			for _, s := range c.said {
				if !strings.Contains(w.said, s) {
					t.Errorf("%q is not in\n%s", s, w.said)
				}
			}
			text := w.gl.Changes[1].Body
			if strings.Contains(text, ".gitlab-ci.yml") != slices.Contains(c.said, plan) {
				t.Errorf("the request says\n%s", text)
			}
			if exists(filepath.Join(w.dir, "cells/acme/upgrade/jobs")) {
				t.Error("what the releases wrote is left behind")
			}
			if err := w.types("", false); err != nil || !strings.Contains(w.said, "nothing to upgrade") || strings.Contains(w.said, sentence) != slices.Contains(c.said, sentence) {
				t.Errorf("typed again: %v\n%s", err, w.said)
			}
		})
	}
	t.Run("statusgen is not beside the tools", func(t *testing.T) {
		w := begin(t, "gitlab", jobText("v1.0.0"))
		w.sh(w.dir, "mv", "old/statusgen", "bin/statusgen")
		if err := w.types("y\n", false); err != nil || w.read("app/.gitlab-ci.yml") != jobText("v2.0.0") {
			t.Fatalf("%v\n%s", err, w.said)
		}
	})
	t.Run("the tools are new already", func(t *testing.T) { // another cell of this machine had its upgrade
		w := begin(t, "gitlab", tagged("v1.0.0"))
		w.sh(w.dir, "mkdir", "-p", "opt/desk-tools")
		w.sh(w.dir, "cp", "-r", "new", "opt/desk-tools/bin")
		w.sh(w.dir, "mv", "old", "opt/desk-tools/bin.before")
		w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), w.dir+"/old", w.dir+"/opt/desk-tools/bin", 1))
		if err := w.types("y\n", false); err != nil || w.read("app/.gitlab-ci.yml") != tagged("v2.0.0") {
			t.Fatalf("%v\n%s", err, w.said)
		}
	})
	t.Run("and back", func(t *testing.T) {
		w := begin(t, "gitlab", tagged("v1.0.0"))
		if err := errors.Join(w.types("y\n", false), w.types("y\n", true)); err != nil || w.read("app/.gitlab-ci.yml") != tagged("v1.0.0") {
			t.Fatalf("%v\n%s", err, w.said)
		}
	})
	// The file asks for a runner's tag, and many give it one after the upgrade.
	for name, c := range map[string]struct{ change, to, left string }{
		"and back after a tag of ours": {"# tags: [YOURS]", "tags: [ours]", ""},
		"and back after another line":  {"- push", "- push --force", ""},
		"and back after the same line": {`--lint --repo "${THIS}"`, `--lint --repo "${THIS}" --strict`,
			"Take out:\n      - statusgen --lint --repo \"${THIS}\"\n      - statusgen --root . --repo \"${THIS}\"\nPut in:\n      - statusgen --lint\n      - statusgen --root .\n"},
	} {
		t.Run(name, func(t *testing.T) {
			w := begin(t, "gitlab", jobText("v1.0.0"))
			if err := w.types("y\n", false); err != nil {
				t.Fatal(err)
			}
			w.sh(w.app, "git", "pull", "--quiet", "--ff-only", "origin", "main")
			w.write("app/.gitlab-ci.yml", strings.ReplaceAll(w.main(".gitlab-ci.yml")+"\n", c.change, c.to))
			w.commit("Our own change")
			mine := w.read("app/.gitlab-ci.yml")
			if err := w.types("y\n", true); err != nil {
				t.Fatalf("%v\n%s", err, w.said)
			}
			w.startedOld()
			want := strings.ReplaceAll(jobText("v1.0.0"), c.change, c.to)
			if c.left != "" {
				want = mine
			}
			got := strings.ReplaceAll(w.main(".gitlab-ci.yml")+"\n", "  # What the lint reads.\n", "")
			if got != strings.ReplaceAll(want, "  # What the lint reads.\n", "") || w.pin() != "assay v1.0.0" {
				t.Errorf("main pins %s, and the file is\n%s", w.pin(), got)
			}
			if strings.Contains(w.said, "Somebody changed the same lines") != (c.left != "") || !strings.Contains(w.said, c.left) {
				t.Errorf("said:\n%s", w.said)
			}
		})
	}
	t.Run("in another file", func(t *testing.T) {
		w := begin(t, "gitlab", "include:\n  - local: ci/assay.yml\n")
		if err := w.types("y\n", false); err != nil || !strings.Contains(w.said, "come from the files that its .gitlab-ci.yml includes") || !strings.Contains(w.said, "take the place of the line there") {
			t.Fatalf("%v\n%s", err, w.said)
		}
		if err := w.types("", false); err != nil || strings.Contains(w.said, "gitlab-ci") {
			t.Errorf("said on every run: %v\n%s", err, w.said)
		}
	})
	t.Run("not on GitHub", func(t *testing.T) {
		w := begin(t, "github", jobText("v1.0.0"))
		if err := w.types("y\n", false); err != nil || w.read("app/.gitlab-ci.yml") != jobText("v1.0.0") || strings.Contains(w.said, sentence) {
			t.Fatalf("%v\n%s", err, w.said)
		}
	})
}

// github.com may be gone after the first look; that is one sentence, and never what a program said.
func TestUpgradeWithoutGitHubAfterTheLook(t *testing.T) {
	const sentence = "github.com does not answer now, and the release comes from there. Type `cellctl upgrade` again when it answers."
	t.Run("after the merge", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.onRequest = func() {
			_ = os.Remove(filepath.Join(w.dir, "release"))
			reaches = func() bool { return false }
		}
		err := w.types("y\n", false)
		if err == nil || !strings.HasPrefix(err.Error(), sentence+"\nUntil then the desks of this cell are closed.") || strings.Contains(err.Error(), "no release") {
			t.Fatalf("got %v", err)
		}
		if err := w.types("", false); err == nil || !strings.Contains(err.Error(), "does not reach github.com") || !strings.Contains(err.Error(), "\nUntil then the desks of this cell are closed. The same command with --back at its end starts them again") {
			t.Fatalf("the second time: %v", err)
		}
		w.write("release", "")
		if err := w.types("", false); err != nil {
			t.Fatal(err)
		}
		w.upgraded()
	})
	t.Run("while it waits", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.merge = false
		w.onRequest = func() {
			w.write("app/other", "somebody's\n")
			w.commit("Other work")
			_ = os.Remove(filepath.Join(w.dir, "release"))
		}
		asked := 0
		reaches = func() bool {
			if asked++; asked == 3 {
				w.write("release", "")
				w.merge = true
			}
			return false
		}
		if err := w.types("y\n", false); err != nil || strings.Count(w.said, "github.com does not answer now. I keep trying.") != 1 {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.upgraded()
	})
}

// What the cell's check misses is named, and deskd as what it is.
func TestUpgradeSaysWhatIsMissing(t *testing.T) {
	const deskd, other = "  MISS  deskd binary: /c/bin/deskd\n  MISS  deskd up on 127.0.0.1:8787\n  MISS  deskcli binary: /c/bin/deskcli\n", "  MISS  tmux\n"
	for miss, want := range map[string][2]bool{deskd: {true, false}, other: {false, true}, deskd + other: {true, true}} {
		w := newUpgradeWorld(t, "gitlab")
		w.write("miss", miss)
		if err := w.types("y\n", false); err != nil {
			t.Fatal(err)
		}
		if got := [2]bool{strings.Contains(w.said, "There is nothing to do; DESKD=0 in "), strings.Contains(w.said, "But the cell lacks something, so not every desk may do all its work:\n  MISS  tmux\n")}; got != want || strings.Contains(w.said, "deskd binary") {
			t.Errorf("%q: %v\n%s", miss, got, w.said)
		}
	}
}

// A cell that keeps its own Go cache starts no desk below the space it is set to keep free.
func TestUpgradeCountsTheSpaceOfTheGoCache(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	was := w.read("cells/acme/cell.env")
	w.write("cells/acme/cell.env", was+"\nCELL_GO_CACHE=on\n")
	w.unchanged("y\n", "There are 8789 MB free", "need about 16288.")
	w.write("cells/acme/cell.env", was+"\nCELL_GO_CACHE=on\nCELL_GO_CACHE_BYTES=1073741824\nCELL_GO_CACHE_MIN_FREE=1073741824\n")
	if err := w.types("y\n", false); err != nil {
		t.Fatalf("%v\n%s", err, w.said)
	}
}

// A git that was cut off leaves a lock, and then no desk gets its worktree or nothing can be pushed. The
// lock files that Assay keeps in the same folder are none of these.
func TestUpgradeSeesALeftoverLock(t *testing.T) {
	if beside(t) {
		return
	}
	w := newUpgradeWorld(t, "gitlab")
	git := func(args ...string) string { // git itself, not the stand-in that names the origin
		out, _ := sh(w.app, "git", args...)
		return out
	}
	desk := filepath.Join(w.dir, "cells/acme/worktrees/worker-desk")
	git("worktree", "add", "-q", "--detach", desk)
	git("worktree", "add", "-q", "--detach", filepath.Join(w.dir, "mine"))
	git("config", "extensions.worktreeConfig", "true")
	w.write("app/.git/worktrees/mine/index.lock", "") // no business of the upgrade
	for _, own := range []string{"assay-maintenance.lock", "assay-maintenance-temprefs.lock", "assay-review-retirement.lock"} {
		f, err := gitmaintenance.OpenLock(filepath.Join(w.app, ".git", own))
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	for _, own := range []string{"app/.git/cellctl-fetch.lock", "app/.git/worktrees/worker-desk/something-else.lock"} {
		w.write(own, "")
	}
	for lock, needs := range map[string][]string{ // each with a git command that it stops
		"index":                       {"add", "-A"},
		"HEAD":                        {"update-ref", "--no-deref", "HEAD", "HEAD~0"},
		"ORIG_HEAD":                   {"update-ref", "ORIG_HEAD", "HEAD"},
		"config":                      {"config", "x.y", "z"},
		"config.worktree":             {"config", "--worktree", "x.y", "z"},
		"packed-refs":                 {"pack-refs", "--all"},
		"shallow":                     {"fetch", "-q", "--depth=1", "file://" + w.dir + "/origin.git", "main"},
		"refs/remotes/origin/main":    {"update-ref", "refs/remotes/origin/main", "HEAD"},
		"refs/heads/work/a":           {"branch", "work/a"},
		"worktrees/worker-desk/index": {"-C", desk, "add", "-A"},
		"worktrees/worker-desk/HEAD":  {"-C", desk, "update-ref", "--no-deref", "HEAD", "HEAD~0"},
	} {
		w.write("app/.git/"+lock+".lock", "")
		if out, err := sh(w.app, "git", needs...); err == nil || !strings.Contains(out, "File exists") {
			t.Errorf("git does not mind %s.lock: %v %s", lock, err, out)
		}
		w.unchanged("y\n", "When no git works there, remove it with: rm "+realPath(w.app)+"/.git/"+lock+".lock\n")
		_ = os.Remove(filepath.Join(w.app, ".git", lock+".lock"))
	}
	if err := w.types("y\n", false); err != nil {
		t.Fatalf("%v\n%s", err, w.said)
	}
	w.upgraded()
}

// The choices between cells are what the person has to type, --back included.
func TestUpgradeNamesTheCells(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.other()
	w.args = nil
	for back, want := range map[bool]string{false: "\n  cellctl upgrade acme\n  cellctl upgrade other", true: "\n  cellctl upgrade acme --back\n  cellctl upgrade other --back"} {
		if err := w.types("", back); err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("back=%t: %v", back, err)
		}
	}
}

// Desks that quit right after their start do not run, whatever `cellctl up` says.
func TestUpgradeSaysWhichDesksRun(t *testing.T) {
	if beside(t) {
		return
	}
	world := func(t *testing.T, up string) *upgradeWorld {
		w := newUpgradeWorld(t, "gitlab")
		w.write("cells/acme/cell.env", strings.NewReplacer("CELL_KIND=house", "CELL_KIND=k8s", "ROLES=worker-desk", "ROLES=\"the-desk worker-desk review-desk\"").Replace(w.read("cells/acme/cell.env")))
		w.programs()
		upgradePoll = 400 * time.Millisecond
		w.write("at-up", strings.ReplaceAll(up, "DESK", "env "+strings.Join(w.cell().stampCellMarker(nil, "worker-desk"), " ")+" sleep"))
		return w
	}
	t.Run("one", func(t *testing.T) {
		w := world(t, "DESK 300 </dev/null >/dev/null 2>&1 &\necho $! > $W/orphan; echo '[up] the-desk  failed  no model'; sleep 1; exit 1\n")
		t.Cleanup(func() { _ = syscall.Kill(w.orphan(), syscall.SIGKILL) })
		err := w.types("y\n", false)
		if err == nil || !strings.HasPrefix(err.Error(), "No desk runs:\n  the-desk  failed  no model") && !strings.HasPrefix(err.Error(), "Not every desk runs, only worker-desk. These do not:\n  the-desk  failed  no model") {
			t.Errorf("%v\n%s", err, w.said)
		}
	})
	t.Run("all quit", func(t *testing.T) {
		w := world(t, "DESK 300 </dev/null >/dev/null 2>&1 &\nuntil grep -q 'worker-desk runs' $W/out; do sleep 0.05; done; kill $!; wait\n")
		err := w.types("y\n", false)
		if err == nil || !strings.HasPrefix(err.Error(), "No desk runs:\n  worker-desk  ended again right after its start\n") || !strings.Contains(err.Error(), "The one of worker-desk: tmux attach -t '=acme-cell:=acme-worker-desk'\n") {
			t.Errorf("%v\n%s", err, w.said)
		}
	})
}

// A cell that is stopped is started at the end, and the question says so.
func TestUpgradeSaysThatItStartsTheDesks(t *testing.T) {
	const line = "The desks of this cell are closed now. They are started at the end.\n"
	w := newUpgradeWorld(t, "gitlab")
	w.unchanged("n\n", "Nothing was changed.")
	if strings.Contains(w.said, line) {
		t.Errorf("they run:\n%s", w.said)
	}
	for _, back := range []bool{false, true} {
		_ = os.Remove(filepath.Join(w.dir, "running"))
		if err := w.types("y\n", back); err != nil {
			t.Fatal(err)
		}
		if before, _, _ := strings.Cut(w.said, "[y/N]"); !strings.Contains(before, line) {
			t.Errorf("back=%t:\n%s", back, w.said)
		}
	}
}

// While the desks start, one after the other, each that runs and each that failed is named at once.
func TestUpgradeSaysWhichDeskStarts(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	c := w.cell()
	c.Env, c.Kind = newEnvFromProcess(), "k8s"
	c.Env.Put("ROLES", "the-desk worker-desk review-desk")
	w.programs()
	startDesk(t, c, "worker-desk")
	if err := writeLaunchDeath(c.cadenceDir("the-desk"), launchDeath{Role: "the-desk", At: time.Now(), Line: "no such model"}); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(w.dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = stdout }()
	done := make(chan struct{})
	go func() {
		w.said1("Still waiting for the program of review-desk to show up")
		close(done)
	}()
	(&upgrade{c: c}).watchStart(done)
	got := w.read("out")
	for _, want := range []string{"  the-desk did not start.\n", "  worker-desk runs.\n", "Still waiting for the program of review-desk to show up"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Count(got, "worker-desk runs") != 1 {
		t.Errorf("said more than once:\n%s", got)
	}
}

func TestUpgradeSeesAnAccountWithTooFewRights(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.gl.Users = append(w.gl.Users, gitlabtest.User{ID: 12, Username: "keeper", Email: "ada@example.test", Bot: true})
	w.gl.Tokens["glpat-board"] = 12
	w.write("config/gitlab-board-writer.token", "glpat-board\n")
	w.write("job-v1.0.0", jobText("v1.0.0"))
	w.write("job-v2.0.0", jobText("v2.0.0"))
	w.write("app/.gitlab-ci.yml", jobText("v1.0.0"))
	w.commit("Jobs")
	w.gl.Users = append(w.gl.Users, gitlabtest.User{ID: 13, Username: "issues", Bot: true, Level: 20}, gitlabtest.User{ID: 14, Username: "intake", Bot: true})
	for role, id := range map[string]int64{"issue-loop": 13, "intake-loop": 14} {
		w.gl.Tokens["glpat-"+role] = id
		w.write("config/gitlab-"+role+".token", "glpat-"+role+"\n")
	}
	err := w.types("y\n", false)
	if err == nil || !strings.Contains(err.Error(), "intake and issues") || !strings.Contains(err.Error(), "Developer") || !strings.Contains(err.Error(), "/acme/app/-/project_members") || !strings.Contains(err.Error(), "Nothing was changed.") {
		t.Fatalf("got %v", err)
	}
	// All that only the person can do is in one list.
	_, line, there := strings.Cut(err.Error(), "Your token for it belongs to keeper. If you trust that account with the board, type:\n   ")
	if !there {
		t.Fatalf("the roster is not in the list:\n%v", err)
	}
	line, _, _ = strings.Cut(line, "\n")
	w.sh(w.dir, "/bin/sh", "-c", line)
	if len(w.gl.Changes) != 0 {
		t.Error("it opened a request")
	}
	for i := range w.gl.Users {
		w.gl.Users[i].Level = 30
	}
	if err := w.types("y\n", false); err != nil {
		t.Fatalf("%v\n%s", err, w.said)
	}
}

// A GitLab before 17.9 does not give the whole diff of a request. The question says so and nothing stops.
func TestUpgradeNamesAnOldGitLab(t *testing.T) {
	if beside(t) {
		return
	}
	const old = " is older than 17.9: review desks can't judge merge requests that touch a brief there, as before."
	for version, said := range map[string]bool{"17.8.4-ee": true, "16.11.0": true, "17.9.0": false, "18.0.1-ee": false, "": false, "unknown": false} {
		w := newUpgradeWorld(t, "gitlab")
		w.gl.Version = version
		if err := w.types("y\n", false); err != nil || strings.Contains(w.said, "GitLab "+version+old) != said || strings.Contains(w.said, old) != said {
			t.Errorf("%q: %v\n%s", version, err, w.said)
		}
	}
}

// orphanOf is a script line that leaves a program of the cell behind, as a desk does when its window
// closes, and writes its pid to the file named orphan.
func (w *upgradeWorld) orphanOf(role string) string {
	line := ""
	for _, kv := range w.cell().stampCellMarker(nil, role) {
		k, v, _ := strings.Cut(kv, "=")
		line += k + "=" + cockpitQuote(v) + " "
	}
	return "env " + line + "sh -c 'sleep 300 </dev/null >/dev/null 2>&1 & echo $! > " + w.dir + "/orphan'\n"
}

func (w *upgradeWorld) orphan() int {
	pid, _ := strconv.Atoi(strings.TrimSpace(w.read("orphan")))
	return pid
}

func (w *upgradeWorld) said1(text string) { // waits until the screen says it
	for end := time.Now().Add(2 * time.Minute); !strings.Contains(w.read("out"), text) && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
}

// What a desk left running is ended only when the question named it.
func TestUpgradeNamesWhatItEnds(t *testing.T) {
	if beside(t) {
		return
	}
	was := orphanGrace
	orphanGrace = time.Second
	t.Cleanup(func() { orphanGrace = was })
	for _, kind := range []string{"house", "k8s"} {
		for _, back := range []bool{false, true} {
			begin := func(t *testing.T) *upgradeWorld {
				w := newUpgradeWorld(t, "gitlab")
				w.installed("v1.0.0") // so the way back has tools to exchange
				w.programs()
				w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND="+kind, 1))
				t.Cleanup(func() {
					if pid := w.orphan(); pid > 0 {
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				})
				if back {
					if err := w.types("y\n", false); err != nil {
						t.Fatalf("%v\n%s", err, w.said)
					}
				}
				return w
			}
			t.Run(fmt.Sprintf("%s before the question back=%t", kind, back), func(t *testing.T) {
				w := begin(t)
				w.sh(w.dir, "sh", "-c", w.orphanOf("worker-desk"))
				names := regexp.MustCompile(fmt.Sprintf(`your yes ends them\. [^\n]*\n  - "sleep", pid %d, since \d+ \w+ \d\d:\d\d, from worker-desk\n`, w.orphan()))
				if err := w.types("n\n", back); err == nil || !names.MatchString(w.said) || !alive(w.orphan()) {
					t.Fatalf("%v, alive %t:\n%s", err, alive(w.orphan()), w.said)
				}
				if err := w.types("y\n", back); err != nil || alive(w.orphan()) || strings.Contains(w.said, "I wait for this") {
					t.Errorf("%v, alive %t:\n%s", err, alive(w.orphan()), w.said)
				}
			})
			t.Run(fmt.Sprintf("%s after the yes back=%t", kind, back), func(t *testing.T) {
				w := begin(t)
				w.write("running", "")
				w.write("at-down", w.orphanOf("worker-desk"))
				before := strings.Count(w.steps(), "root ")
				ended := make(chan string, 1)
				go func() {
					w.said1("I wait for this")
					time.Sleep(100 * time.Millisecond)
					pid, steps := w.orphan(), strings.Count(w.steps(), "root ")
					switch said := w.read("out"); {
					case !strings.Contains(said, fmt.Sprintf("kill %d\n  - \"sleep\", pid %d, since ", pid, pid)) || strings.Count(said, "I wait for this") != 1:
						ended <- "it is not named once:\n" + said
					case !alive(pid):
						ended <- "it was ended"
					case steps != before:
						ended <- "the tools were exchanged beside it"
					default:
						ended <- ""
					}
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}()
				if err := w.types("y\n", back); err != nil {
					t.Fatalf("%v\n%s", err, w.said)
				}
				if why := <-ended; why != "" {
					t.Error(why)
				}
			})
		}
	}
}

// A k8s cell keeps no record of its desks, and with Herdr or Orca it has no session of tmux either.
func TestUpgradeClosesTheDesksOfAK8sCell(t *testing.T) {
	if beside(t) {
		return
	}
	begin := func(t *testing.T, down string) (*upgradeWorld, int) {
		w := newUpgradeWorld(t, "gitlab")
		_ = os.Remove(filepath.Join(w.dir, "running"))
		w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND=k8s", 1))
		upgradeGrace = 400 * time.Millisecond
		w.programs()
		desk := startDesk(t, w.cell(), "worker-desk")
		w.write("at-down", strings.ReplaceAll(down, "DESK", strconv.Itoa(desk)))
		return w, desk
	}
	t.Run("forward and back", func(t *testing.T) {
		w, desk := begin(t, "kill DESK\n")
		if err := w.types("y\n", false); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.upgraded()
		if alive(desk) || !strings.HasPrefix(w.steps(), "cellctl-v2.0.0 down\nperson merges") {
			t.Errorf("the desk lives: %t\n%s", alive(desk), w.steps())
		}
		desk = startDesk(t, w.cell(), "worker-desk")
		w.write("at-down", fmt.Sprintf("kill %d\n", desk))
		if err := w.types("y\n", true); err != nil || alive(desk) {
			t.Fatalf("%v, the desk lives: %t\n%s", err, alive(desk), w.said)
		}
		w.startedOld()
	})
	t.Run("it stays open", func(t *testing.T) {
		w, desk := begin(t, "echo close it by hand\n")
		err := w.types("y\n", false)
		if err == nil || !strings.Contains(err.Error(), "worker-desk still runs after `cellctl down`, so the tools stay as they are.") || !strings.Contains(w.said, "close it by hand") {
			t.Errorf("%v\n%s", err, w.said)
		}
		if !alive(desk) || strings.Contains(w.steps(), "root") {
			t.Errorf("the desk lives: %t\n%s", alive(desk), w.steps())
		}
		if stops, _ := filepath.Glob(filepath.Join(w.dir, "cells/acme/home/.config/assay/STOP*")); len(stops) > 0 {
			t.Errorf("the desk is still paused: %v", stops)
		}
	})
	t.Run("the windows without a desk do not close", func(t *testing.T) {
		w, desk := begin(t, "echo Herdr says no; exit 1\n")
		_ = syscall.Kill(desk, syscall.SIGKILL)
		w.write("bin/herdr", "#!/bin/sh\n")
		w.write("cells/acme/run/herdr/workspace.json", "{}")
		if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "Herdr says no") || strings.Contains(w.steps(), "root") {
			t.Errorf("%v\n%s", err, w.steps())
		}
	})
	t.Run("it holds a claim", func(t *testing.T) {
		w, desk := begin(t, "kill DESK\n")
		w.write("claim", "")
		w.write("new/desksupervise", "#!/bin/sh\nc=; [ ! -f "+w.dir+`/claim ] || c='{"key":"app--1","repo":"acme/app","item":"1","state":"dispatched","holder":"acme-worker"}'
echo '{"schema":"x","claims":['"$c"']}'
`)
		closed := make(chan bool, 1)
		go func() {
			w.said1("Still at work: worker-desk.")
			time.Sleep(100 * time.Millisecond)
			closed <- strings.Contains(w.steps(), "down") || !alive(desk)
			_ = os.Remove(filepath.Join(w.dir, "claim"))
		}()
		if err := w.types("y\n", false); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		if <-closed || !strings.Contains(w.said, "Still at work: worker-desk.") {
			t.Errorf("it was closed at work:\n%s", w.said)
		}
		w.upgraded()
	})
	t.Run("it ends as it is asked to finish", func(t *testing.T) {
		w, desk := begin(t, "")
		start, _, _ := deskkit.ProcessStart(desk)
		if err := writeSurfaceReceipt(w.cell().cadenceDir("worker-desk"), surfaceReceipt{Schema: surfaceReceiptSchema, Cell: "acme", Role: "worker-desk", Name: surfaceName("acme", "worker-desk"), Cockpit: "tmux", Session: "acme-cell", Surface: "@1", HarnessPID: desk, HarnessStart: start}); err != nil {
			t.Fatal(err)
		}
		w.write("new/desksupervise", fmt.Sprintf("#!/bin/sh\nkill -9 %d 2>/dev/null\necho '{\"schema\":\"x\"}'\n", desk))
		if err := w.types("y\n", false); err != nil || strings.Contains(w.said, "harness") || !strings.Contains(w.said, "worker-desk ended by itself") {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.upgraded()
	})
	t.Run("it is at work", func(t *testing.T) {
		helper := markedHelperTime
		t.Cleanup(func() { markedHelperTime = helper })
		w, desk := begin(t, "kill DESK\n")
		w.write("new/desksupervise", "#!/bin/sh\necho '{\"schema\":\"x\"}'\n")
		markedHelperTime = -time.Second
		_ = syscall.Kill(desk, syscall.SIGKILL)
		cmd := exec.Command("/bin/sh", "-c", "sleep 300 & echo $! > "+w.dir+"/work; wait; exec sleep 300")
		cmd.Env = w.cell().stampCellMarker([]string{"PATH=/usr/bin:/bin"}, "worker-desk")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = cmd.Process.Kill(), cmd.Wait() })
		w.write("at-down", fmt.Sprintf("kill %d\n", cmd.Process.Pid))
		closed := make(chan bool, 1)
		go func() {
			w.said1("Still at work: worker-desk.")
			time.Sleep(100 * time.Millisecond)
			closed <- strings.Contains(w.steps(), "down")
			pid, _ := strconv.Atoi(strings.TrimSpace(w.read("work")))
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}()
		if err := w.types("y\n", false); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		if <-closed || !strings.Contains(w.said, "Still at work: worker-desk.") {
			t.Errorf("it was closed at work:\n%s", w.said)
		}
		w.upgraded()
	})
}

// While the upgrade or the way back waits, or fetches, somebody may start a desk by hand. The tools do
// not change under it, whichever sign it gives.
func TestUpgradeChangesNoToolsUnderADesk(t *testing.T) {
	if beside(t) {
		return
	}
	for _, kind := range []string{"house", "k8s"} {
		for _, back := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s back=%t", kind, back), func(t *testing.T) {
				w := newUpgradeWorld(t, "gitlab")
				w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND="+kind, 1))
				if back {
					w.installed("v1.0.0") // so that there are tools to exchange
					if err := w.types("y\n", false); err != nil {
						t.Fatalf("%v\n%s", err, w.said)
					}
				}
				before, end := strings.Count(w.steps(), "root "), func() {}
				start := func() {
					if kind == "k8s" { // its program is the only sign
						w.programs()
						desk := startDesk(t, w.cell(), "worker-desk")
						end = func() { _ = syscall.Kill(desk, syscall.SIGKILL) }
						for live := map[string]int{}; live["worker-desk"] == 0; time.Sleep(20 * time.Millisecond) {
							live, _ = w.cell().markedRoles()
						}
						return
					}
					lease, err := cellcadence.Acquire(filepath.Join(w.dir, "cells/acme/run/cadence/worker-desk"))
					if err != nil {
						t.Error(err)
						return
					}
					end = func() { _ = lease.Close() }
				}
				if back {
					w.onRequest = start
				} else { // everything rested, and the release is fetched
					w.write("at-stage", "")
					go func() {
						for ; !exists(filepath.Join(w.dir, "staging")); time.Sleep(20 * time.Millisecond) {
							if t.Context().Err() != nil {
								return
							}
						}
						start()
						_ = os.Remove(filepath.Join(w.dir, "staging"))
					}()
				}
				err := w.types("y\n", back)
				if err == nil || !strings.Contains(err.Error(), "worker-desk still runs") || strings.Count(w.steps(), "root ") != before {
					t.Errorf("%v\n%s", err, w.steps())
				}
				end()
				for live := map[string]int{"worker-desk": 1}; live["worker-desk"] != 0; time.Sleep(20 * time.Millisecond) {
					live, _ = w.cell().markedRoles()
				}
				if err := w.types("", back); err != nil {
					t.Fatalf("%v\n%s", err, w.said)
				}
				if back {
					w.startedOld()
				} else {
					w.upgraded()
				}
			})
		}
	}
}

// A line with kill says what else would end with the program.
func TestUpgradeSaysWhatRunsInAProgram(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	table := programs{7: {1, "tmux: server", at}, 8: {7, "sleep", at}, 9: {7, "bash", at}, 10: {9, "vim", at}}
	if got, want := table.tell(7, []int{7, 8}), `"tmux: server", pid 7, since 2 Jan 03:04; these run in it and would end with it: "bash" (9) and "vim" (10)`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got, want := table.tell(8, []int{7, 8}), `"sleep", pid 8, since 2 Jan 03:04`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	table[11] = running{parent: 1, name: "x\x1b[2J", since: table[8].since}
	table[12] = running{parent: 11, name: "y\x1b[2J", since: table[8].since}
	if got := table.tell(11, []int{11}); strings.Contains(got, "\x1b") || !strings.Contains(got, `"x\x1b[2J", pid 11`) || !strings.Contains(got, `"y\x1b[2J" (12)`) {
		t.Errorf("a name is not quoted: %q", got)
	}
}
