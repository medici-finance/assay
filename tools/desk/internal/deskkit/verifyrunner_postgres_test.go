package deskkit

import (
	"bytes"
	"context"
	"errors"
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
	"time"
)

// PostgreSQL server binaries in the verify-runner image (#8392). The witness
// probe and the in-namespace row lane start a throwaway PostgreSQL server, so
// the image carries postgresql-15 and exactly the 13 bookworm packages it pulls
// in, each with an exact pin, and nothing else from the server: no cluster, no
// data directory, no service. The PR CI runners have no Docker daemon, so these
// tests prove what can be proven on every PR: the Dockerfile's install step,
// its record in docs/release-images.md, and the probe's start-and-stop flow
// with stand-ins for the server programs.

const (
	verifyRunnerWitnessPath = fixtureRepoRoot + "/images/verify-runner/witness.sh"
	releaseImagesDocPath    = fixtureRepoRoot + "/docs/release-images.md"
	// pgRiskIssue is the issue holding the packages' risk summary and the
	// maintainer's confirmation of exactly this set.
	pgRiskIssue    = "8392"
	pgRiskIssueURL = "https://github.com/medici-finance/assay/issues/" + pgRiskIssue
	// pgProbeOK is the probe's line for a server that started and stopped as
	// required.
	pgProbeOK = "postgres server=ok uid=100 listen=127.0.0.1:54329 auth=scram-sha-256 stop=immediate data=removed"
)

// pgPins is the reviewed set: the exact versions #8392 admits on linux/amd64
// and linux/arm64. A pin change is a new assessment; it updates this list,
// the Dockerfile and the docs/release-images.md paragraph together.
var pgPins = []string{
	"postgresql-15=15.20-0+deb12u1",
	"postgresql-client-15=15.20-0+deb12u1",
	"libpq5=15.20-0+deb12u1",
	"postgresql-common=248+deb12u2",
	"postgresql-client-common=248+deb12u2",
	"ssl-cert=1.1.2",
	"libjson-perl=4.10000-1",
	"libc-l10n=2.36-9+deb12u14",
	"locales=2.36-9+deb12u14",
	"libicu72=72.1-3+deb12u1",
	"libxml2=2.9.14+dfsg-1.3~deb12u6",
	"libz3-4=4.8.12-3.1",
	"libllvm14=1:14.0.6-12",
	"libxslt1.1=1.1.35-1+deb12u4",
}

// pgBeforeInstall must run, chained with &&, before the packages are
// configured: no default cluster, and no service start.
var pgBeforeInstall = []string{
	"mkdir -p /etc/postgresql-common/createcluster.d",
	"echo 'create_main_cluster = false' > /etc/postgresql-common/createcluster.d/no-main-cluster.conf",
	`printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d`,
	"chmod 0755 /usr/sbin/policy-rc.d",
}

// pgAfterInstall must run, chained with &&, after the install in the same
// layer: the policy file, the enable links and the snakeoil key, certificate
// and hash link go, and the build fails if any of them, a cluster or a data
// directory is left.
var pgAfterInstall = []string{
	"rm -f /usr/sbin/policy-rc.d /etc/ssl/private/ssl-cert-snakeoil.key /etc/ssl/certs/ssl-cert-snakeoil.pem " +
		"/etc/systemd/system/multi-user.target.wants/postgresql.service /etc/rc?.d/[KS][0-9][0-9]postgresql",
	"find /etc/ssl/certs -maxdepth 1 -lname ssl-cert-snakeoil.pem -delete",
	"test ! -e /usr/sbin/policy-rc.d",
	"test ! -e /etc/postgresql/15",
	"test ! -e /var/lib/postgresql/15",
	`test -z "$(find /etc/postgresql /var/lib/postgresql -mindepth 1)"`,
	`test -z "$(find /etc/ssl/private -type f)"`,
	`test -z "$(find /etc/ssl -xtype l)"`,
	`test -z "$(find /etc/systemd/system /etc/rc?.d -name '*postgresql*')"`,
}

const pgInstallCmd = "apt-get install -y --no-install-recommends"

// pgBuildTimeServer matches a word that would create or start a cluster at
// build time.
var pgBuildTimeServer = regexp.MustCompile(`(^|[/"'(=])(initdb|pg_createcluster|pg_ctlcluster|pg_ctl|pg_dropcluster)([)"';]|$)`)

func pgPinName(pin string) string {
	name, _, _ := strings.Cut(pin, "=")
	return name
}

// isPgPackage reports whether a Debian package name belongs to the
// PostgreSQL set: one of the reviewed pins, or any postgresql*/libpq* package.
func isPgPackage(name string) bool {
	for _, p := range pgPins {
		if pgPinName(p) == name {
			return true
		}
	}
	return strings.HasPrefix(name, "postgresql") || strings.HasPrefix(name, "libpq")
}

// aptInstallWords returns the package words of every `apt-get install` in a
// RUN's words; a list ends at the next `&&`, `apt-get` or `rm`.
func aptInstallWords(args []string) []string {
	var out []string
	installing := false
	for i, a := range args {
		switch {
		case a == "install" && i > 0 && args[i-1] == "apt-get":
			installing = true
		case a == "&&" || a == "apt-get" || a == "rm":
			installing = false
		case installing && !strings.HasPrefix(a, "-"):
			out = append(out, a)
		}
	}
	return out
}

// verifyRunnerPgRun returns the index of the one RUN that installs the
// PostgreSQL set, or why there is not exactly one in the final stage.
func verifyRunnerPgRun(ins []dfInstr) (int, string) {
	lastFrom := -1
	for i, in := range ins {
		if in.op == "FROM" {
			lastFrom = i
		}
	}
	if lastFrom < 0 {
		return -1, "no FROM"
	}
	run := -1
	for i, in := range ins {
		if in.op != "RUN" {
			continue
		}
		pg := false
		for _, w := range aptInstallWords(in.args) {
			pg = pg || isPgPackage(pgPinName(w))
		}
		switch {
		case !pg:
			continue
		case i < lastFrom:
			return -1, "an earlier stage installs PostgreSQL packages, outside the checked RUN"
		case run >= 0:
			return -1, "more than one RUN installs PostgreSQL packages, so the checked one need not be the one that ships"
		}
		run = i
	}
	if run < 0 {
		return -1, "the final stage installs no PostgreSQL server package (#" + pgRiskIssue + "), so the probe and the row lane have no initdb or postgres"
	}
	return run, ""
}

// verifyRunnerPgCommentProblem returns why the comment block directly above
// the PostgreSQL install RUN does not cite the risk-summary issue.
func verifyRunnerPgCommentProblem(dockerfile string) string {
	lines := strings.Split(dockerfile, "\n")
	at := -1
	for i, l := range lines {
		if strings.Contains(l, "postgresql-15=") && !strings.HasPrefix(strings.TrimSpace(l), "#") {
			at = i
			break
		}
	}
	for at > 0 && !strings.HasPrefix(lines[at], "RUN ") {
		at--
	}
	if at <= 0 {
		return "no RUN line found above the postgresql-15 pin"
	}
	for i := at - 1; i >= 0 && strings.HasPrefix(lines[i], "#"); i-- {
		if strings.Contains(lines[i], "#"+pgRiskIssue) {
			return ""
		}
	}
	return "the comment above the PostgreSQL install step does not cite #" + pgRiskIssue + ", the packages' risk summary"
}

// verifyRunnerPostgresProblem returns why the Dockerfile does not install the
// reviewed PostgreSQL set as binaries only, or "".
func verifyRunnerPostgresProblem(dockerfile string) string {
	ins := parseDockerfile(dockerfile)
	for _, in := range ins {
		if in.op != "RUN" {
			continue
		}
		for _, a := range in.args {
			if pgBuildTimeServer.MatchString(a) {
				return "a RUN runs `" + a + "` at build time, so the image could carry a cluster a row can reach"
			}
		}
	}
	run, p := verifyRunnerPgRun(ins)
	if p != "" {
		return p
	}
	in := ins[run]
	have := map[string]string{}
	for _, w := range aptInstallWords(in.args) {
		name, ver, ok := strings.Cut(w, "=")
		if !ok || ver == "" {
			return "the PostgreSQL RUN installs `" + w + "` with no exact `=<version>` pin, so the archive chooses the version"
		}
		if _, dup := have[name]; dup {
			return "the PostgreSQL RUN installs " + name + " twice"
		}
		have[name] = ver
	}
	reviewed := map[string]bool{}
	for _, pin := range pgPins {
		name, ver, _ := strings.Cut(pin, "=")
		reviewed[name] = true
		got, ok := have[name]
		switch {
		case !ok:
			return "the PostgreSQL RUN does not pin " + pin + ", one of the 14 packages #" + pgRiskIssue + " admits, so apt chooses its version"
		case got != ver:
			return "the PostgreSQL RUN pins " + name + "=" + got + ", not the reviewed " + pin + "; another version needs a new assessment on #" + pgRiskIssue
		}
	}
	for name := range have {
		if isPgPackage(name) && !reviewed[name] {
			return "the PostgreSQL RUN installs " + name + ", which #" + pgRiskIssue + " does not admit"
		}
	}
	if len(in.segs) != 1 {
		return "the PostgreSQL RUN separates commands with `;`, so a failing step need not fail the build"
	}
	joined := strings.Join(in.args, " ")
	if strings.Contains(joined, "||") {
		return "the PostgreSQL RUN masks a status with ||"
	}
	install := strings.Index(joined, "&& "+pgInstallCmd+" ")
	if install < 0 || strings.Count(joined, pgInstallCmd) != 1 {
		return "the PostgreSQL RUN does not run exactly one chained `" + pgInstallCmd + "`"
	}
	for _, f := range pgBeforeInstall {
		at := strings.Index(joined, "&& "+f+" &&")
		switch {
		case at < 0 || strings.Count(joined, f) != 1:
			return "the PostgreSQL RUN does not run `" + f + "` once, chained with &&"
		case at > install:
			return "the PostgreSQL RUN runs `" + f + "` after the install, when the packages are already configured"
		}
	}
	for _, f := range pgAfterInstall {
		at := strings.Index(joined, "&& "+f+" &&")
		switch {
		case at < 0 || strings.Count(joined, f) != 1:
			return "the PostgreSQL RUN does not run `" + f + "` once, chained with &&, so a cluster, service or key could reach the image"
		case at < install:
			return "the PostgreSQL RUN runs `" + f + "` before the install, where it checks nothing"
		}
	}
	return verifyRunnerPgCommentProblem(dockerfile)
}

// verifyRunnerPostgresRecordProblem returns why docs/release-images.md does
// not record the Dockerfile's PostgreSQL pins and their risk summary, or "".
func verifyRunnerPostgresRecordProblem(dockerfile, doc string) string {
	ins := parseDockerfile(dockerfile)
	run, p := verifyRunnerPgRun(ins)
	if p != "" {
		return p
	}
	pinned := map[string]string{}
	for _, w := range aptInstallWords(ins[run].args) {
		if isPgPackage(pgPinName(w)) {
			pinned[pgPinName(w)] = w
		}
	}
	for _, pin := range pgPins {
		w, ok := pinned[pgPinName(pin)]
		switch {
		case !ok:
			return "the Dockerfile does not install " + pgPinName(pin)
		case !strings.Contains(doc, "`"+w+"`"):
			return "docs/release-images.md does not record the Dockerfile's pin `" + w + "`"
		}
	}
	for name, w := range pinned {
		for _, m := range regexp.MustCompile("`"+regexp.QuoteMeta(name)+"=[^`]*`").FindAllString(doc, -1) {
			if m != "`"+w+"`" {
				return "docs/release-images.md records " + m + ", but the Dockerfile pins `" + w + "`"
			}
		}
	}
	if !strings.Contains(doc, "("+pgRiskIssueURL+")") {
		return "docs/release-images.md does not link the risk summary " + pgRiskIssueURL
	}
	return verifyRunnerPgCommentProblem(dockerfile)
}

func readVerifyRunnerFixture(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func requireAnchors(t *testing.T, text, file string, anchors ...string) {
	t.Helper()
	for _, a := range anchors {
		if strings.Count(text, a) != 1 {
			t.Fatalf("the mutants below need %q exactly once in %s", a, file)
		}
	}
}

// regression: #8392
func TestVerifyRunnerImageInstallsPostgres(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Dockerfile is a Linux build input; its mutant anchors assume an LF checkout")
	}
	skipIfFixtureAbsent(t, verifyRunnerDockerfilePath, "images/ is not part of this repository's published file set")
	text := readVerifyRunnerFixture(t, verifyRunnerDockerfilePath)
	if p := verifyRunnerPostgresProblem(text); p != "" {
		t.Fatalf("images/verify-runner/Dockerfile: %s", p)
	}

	pgLine := "      postgresql-15=15.20-0+deb12u1 \\\n"
	llvmLine := "      libllvm14=1:14.0.6-12 \\\n"
	icuLine := "      libicu72=72.1-3+deb12u1 \\\n"
	ccLine := " && echo 'create_main_cluster = false' \\\n"
	policyLine := " && printf '#!/bin/sh\\nexit 101\\n' > /usr/sbin/policy-rc.d \\\n"
	rmLine := " && rm -f /usr/sbin/policy-rc.d \\\n"
	clusterGate := " && test ! -e /etc/postgresql/15 \\\n"
	linkGate := " && test -z \"$(find /etc/ssl -xtype l)\" \\\n"
	privGate := " && test -z \"$(find /etc/ssl/private -type f)\" \\\n"
	commentRef := "Their risk summary is issue #8392,"
	requireAnchors(t, text, "the Dockerfile", pgLine, llvmLine, icuLine, ccLine, policyLine, rmLine, clusterGate, linkGate, privGate, commentRef)
	swap := func(old, repl string) string { return strings.Replace(text, old, repl, 1) }

	mutants := map[string]string{
		// The brief's mutation: the server package without its version pin.
		"postgresql-15 pin dropped":   swap(pgLine, "      postgresql-15 \\\n"),
		"postgresql-15 removed":       swap(pgLine, ""),
		"postgresql-15 other version": swap(pgLine, "      postgresql-15=15.21-0+deb12u1 \\\n"),
		"transitive pin dropped":      swap(llvmLine, "      libllvm14 \\\n"),
		"transitive pin removed":      swap(icuLine, ""),
		"unreviewed server package":   swap(pgLine, pgLine+"      postgresql-contrib-15=15.20-0+deb12u1 \\\n"),
		"second PostgreSQL RUN":       text + "RUN apt-get update && apt-get install -y postgresql-16\n",
		"createcluster.d dropped":     swap(ccLine+"      > /etc/postgresql-common/createcluster.d/no-main-cluster.conf \\\n", ""),
		"default cluster turned on":   swap(ccLine, " && echo 'create_main_cluster = true' \\\n"),
		"policy-rc.d not written":     swap(policyLine, ""),
		"policy-rc.d left":            swap(rmLine, " && rm -f \\\n"),
		"cluster gate dropped":        swap(clusterGate, ""),
		"dangling-link gate masked":   swap(linkGate, " && test -z \"$(find /etc/ssl -xtype l)\" || true \\\n"),
		"private-key gate dropped":    swap(privGate, ""),
		"gate split with ;":           swap(clusterGate, " && test ! -e /etc/postgresql/15; \\\n"),
		"comment link dropped":        swap(commentRef, "Their risk summary is an issue,"),
		"plant: initdb at build":      text + "RUN /usr/lib/postgresql/15/bin/initdb -D /var/lib/postgresql/data\n",
		"plant: pg_createcluster":     swap(rmLine, " && pg_createcluster 15 main \\\n"+rmLine),
	}
	wantRule := map[string]string{
		"postgresql-15 pin dropped":   "no exact `=<version>` pin",
		"postgresql-15 removed":       "does not pin postgresql-15=",
		"postgresql-15 other version": "not the reviewed postgresql-15=",
		"transitive pin dropped":      "no exact `=<version>` pin",
		"transitive pin removed":      "does not pin libicu72=",
		"unreviewed server package":   "does not admit",
		"second PostgreSQL RUN":       "more than one RUN",
		"createcluster.d dropped":     "create_main_cluster = false",
		"default cluster turned on":   "create_main_cluster = false",
		"policy-rc.d not written":     "exit 101",
		"policy-rc.d left":            "rm -f /usr/sbin/policy-rc.d",
		"cluster gate dropped":        "test ! -e /etc/postgresql/15",
		"dangling-link gate masked":   "masks a status",
		"private-key gate dropped":    "find /etc/ssl/private",
		"gate split with ;":           "separates commands",
		"comment link dropped":        "does not cite #8392",
		"plant: initdb at build":      "at build time",
		"plant: pg_createcluster":     "at build time",
	}
	for name, df := range mutants {
		p := verifyRunnerPostgresProblem(df)
		if p == "" {
			t.Errorf("mutant %q passed; want it refused", name)
		} else if !strings.Contains(p, wantRule[name]) {
			t.Errorf("mutant %q refused for %q, want the rule containing %q", name, p, wantRule[name])
		}
	}
}

// regression: #8392
func TestVerifyRunnerPostgresRecord(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Dockerfile is a Linux build input; its mutant anchors assume an LF checkout")
	}
	skipIfFixtureAbsent(t, verifyRunnerDockerfilePath, "images/ is not part of this repository's published file set")
	skipIfFixtureAbsent(t, releaseImagesDocPath, "docs/ is not part of this repository's published file set")
	df := readVerifyRunnerFixture(t, verifyRunnerDockerfilePath)
	doc := readVerifyRunnerFixture(t, releaseImagesDocPath)
	if p := verifyRunnerPostgresRecordProblem(df, doc); p != "" {
		t.Fatalf("%s", p)
	}

	pgLine := "      postgresql-15=15.20-0+deb12u1 \\\n"
	commentRef := "Their risk summary is issue #8392,"
	requireAnchors(t, df, "the Dockerfile", pgLine, commentRef)
	requireAnchors(t, doc, "docs/release-images.md", "`libz3-4=4.8.12-3.1`, ", "`libpq5=15.20-0+deb12u1`")
	if strings.Count(doc, "("+pgRiskIssueURL+")") != 1 {
		t.Fatalf("the mutants below need the link (%s) exactly once in docs/release-images.md", pgRiskIssueURL)
	}
	type pair struct{ df, doc string }
	mutants := map[string]pair{
		// The brief's mutation: the Dockerfile moves, the record does not.
		"Dockerfile version changed alone": {strings.Replace(df, pgLine, "      postgresql-15=15.21-0+deb12u1 \\\n", 1), doc},
		"doc pin dropped":                  {df, strings.Replace(doc, "`libz3-4=4.8.12-3.1`, ", "", 1)},
		"doc pin stale":                    {df, strings.Replace(doc, "`libpq5=15.20-0+deb12u1`", "`libpq5=15.20-0+deb12u1`, `libpq5=15.19-0+deb12u1`", 1)},
		"doc link dropped":                 {df, strings.Replace(doc, "("+pgRiskIssueURL+")", "(https://github.com/medici-finance/assay/issues/1)", 1)},
		"Dockerfile issue dropped":         {strings.Replace(df, commentRef, "Their risk summary is an issue,", 1), doc},
	}
	wantRule := map[string]string{
		"Dockerfile version changed alone": "`postgresql-15=15.21-0+deb12u1`",
		"doc pin dropped":                  "`libz3-4=4.8.12-3.1`",
		"doc pin stale":                    "records `libpq5=15.19-0+deb12u1`",
		"doc link dropped":                 "does not link",
		"Dockerfile issue dropped":         "does not cite #8392",
	}
	for name, m := range mutants {
		p := verifyRunnerPostgresRecordProblem(m.df, m.doc)
		if p == "" {
			t.Errorf("mutant %q passed; want it refused", name)
		} else if !strings.Contains(p, wantRule[name]) {
			t.Errorf("mutant %q refused for %q, want the rule containing %q", name, p, wantRule[name])
		}
	}
}

// --- the probe's PostgreSQL start, with stand-ins for the server programs ---

// pgRec is one recorded call of a stand-in: its name, whether it ran inside
// netns_run's namespace ("1"), the uid its user namespace maps, its pid and
// its arguments.
type pgRec struct{ name, netns, uid, pid, args string }

type pgProbeRun struct {
	key     string
	code    int
	out     string
	recs    []pgRec
	pgDir   string // the probe's $FX/pg
	alive   []string
	scratch string
}

func (r pgProbeRun) calls(name string) []pgRec {
	var out []pgRec
	for _, c := range r.recs {
		if c.name == name {
			out = append(out, c)
		}
	}
	return out
}

func (r pgProbeRun) has(line string) bool {
	return strings.Contains("\n"+r.out+"\n", "\n"+line+"\n")
}

// pidAlive reports whether pid is a live process; a zombie is not.
func pidAlive(pid int) bool {
	if raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		s := string(raw)
		if i := strings.LastIndex(s, ") "); i >= 0 {
			return !strings.HasPrefix(s[i+2:], "Z")
		}
		return true
	} else if _, serr := os.Stat("/proc/self"); serr == nil {
		return false
	}
	// os.Process rather than syscall.Kill, which the windows build lacks; the
	// probe tests skip there, but the package must still compile.
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// pgProbeFakes writes the stand-ins the probe finds first on PATH. Each
// records `<name> netns=<n> uid=<n> pid=<n> <args>` in rec. The scenario's
// switches are files in ctl, because the probe passes its children no
// variable of the caller's.
func pgProbeFakes(t *testing.T, bin, rec, ctl string) {
	t.Helper()
	record := func(name string) string {
		return `printf '%s netns=%s uid=%s pid=%s %s\n' ` + name + ` "${FAKE_NETNS:-0}" "${FAKE_UID:-0}" "$$" "$*" >> ` + shQuote(rec) + "\n"
	}
	c := func(f string) string { return shQuote(filepath.Join(ctl, f)) }
	alive := `alive() { if [ -d /proc/self ]; then s=$(cat "/proc/$1/stat" 2>/dev/null) || return 1; s=${s##*) }; [ "${s%% *}" != Z ]; else kill -0 "$1" 2>/dev/null; fi; }` + "\n"
	fakes := map[string]string{
		"readlink": "echo 'net:[1]'\n",
		// unshare: the outer boundary maps root; the nested one maps the given uid.
		"unshare": record("unshare") +
			`case $2 in --map-user=*) FAKE_UID=${2#*=} ;; --map-root-user) FAKE_UID=0 ;; *) exit 1 ;; esac` + "\n" +
			"case $2 in --map-user=*) [ ! -e " + c("nested-fails") + " ] || exit 1 ;; esac\n" +
			"export FAKE_UID\nshift 3\nexec \"$@\"\n",
		// The step into the namespace: python3 -I -c <code> <outer id> <command...>.
		"python3": record("python3") + "FAKE_NETNS=1; export FAKE_NETNS; shift 4; exec \"$@\"\n",
		// statusgen: one check at two commits, each with the service it was told to start.
		"statusgen": record("statusgen") + "echo \"inherited ${ASSAY_TEST_POSTGRES_DSN-none}\"\n" +
			`h=; while [ $# -gt 0 ]; do [ "$1" != --service-hook ] || h=$2; shift; done; [ -n "$h" ] || exit 1` + "\n" +
			`for n in 1 2; do if a=$("$h" up); then echo "address $a"; "$h" down || { echo stuck; exit 1; }; else echo "no address"; fi; done` + "\nexit 1\n",
		// psql: the bootstrap role needs its password; it answers whether the made role is a superuser.
		"psql": record("psql") + "[ -n \"$PGPASSWORD\" ] || exit 1\n" +
			"case $* in *rolsuper*) if [ -e " + c("role-super") + " ]; then echo t; else echo f; fi ;; *) grep -q '^CREATE ROLE check_run LOGIN CREATEDB CREATEROLE NOSUPERUSER PASSWORD ' || exit 1 ;; esac\n",
		"timeout": "exit 1\n",
		"getent":  "exit 1\n",
		"go":      "exit 1\n",
		"id":      `case $* in '-u postgres') echo 100 ;; '-g postgres') echo 103 ;; -u) echo "${FAKE_UID:-0}" ;; *) exit 1 ;; esac` + "\n",
		// initdb: refuses uid 0 and a password method with no password file, like
		// the real one, and writes the pg_hba.conf its -A asks for (trust when none).
		"initdb": record("initdb") +
			"d= m= pw= p=\n" +
			`for a; do case $p in -D) d=$a ;; -A) m=$a ;; esac; case $a in --pwfile=*) pw=${a#*=} ;; --auth=*) m=${a#*=} ;; esac; p=$a; done` + "\n" +
			"[ ! -e " + c("initdb-fails") + " ] || exit 1\n" +
			`[ "${FAKE_UID:-0}" != 0 ] || { echo 'initdb: cannot be run as root' >&2; exit 1; }` + "\n" +
			`case ${m:-trust} in scram-sha-256|md5|password) [ -s "$pw" ] || exit 1 ;; esac` + "\n" +
			`mkdir -p "$d" || exit 1` + "\n" +
			"if [ -e " + c("hba-only") + " ]; then cat " + c("hba-only") + ` > "$d/pg_hba.conf"; exit; fi` + "\n" +
			`{ for l in 'local all all' 'host all all 127.0.0.1/32' 'host all all ::1/128'; do echo "$l ${m:-trust}"; done; cat ` + c("hba-extra") + ` 2>/dev/null || :; } > "$d/pg_hba.conf"` + "\n",
		// postgres: records its start, says it is ready, then waits to be stopped.
		"postgres": record("postgres") +
			"d= p=\n" + `for a; do [ "$p" != -D ] || d=$a; p=$a; done` + "\n" +
			"trap 'exit 0' TERM\n" + `: > "$d/fake.ready"` + "\nwhile :; do sleep 0.1; done\n",
		// pg_ctl: start runs the fake server and writes postmaster.pid from what it
		// was told; stop stops it, unless the scenario makes it survive.
		"pg_ctl": record("pg_ctl") + alive +
			"d= o= p=\n" + `for a; do case $p in -D) d=$a ;; -o) o=$a ;; esac; p=$a; done` + "\n" +
			"case $p in\n" +
			"start)\n" +
			"  [ ! -e " + c("start-fails") + " ] || exit 1\n" +
			`  l=${o#*listen_addresses=}; l=${l%% *}; port=${o#*port=}; port=${port%% *}` + "\n" +
			"  [ ! -s " + c("pid-port") + " ] || port=$(cat " + c("pid-port") + ")\n" +
			`  postgres -D "$d" $o </dev/null >/dev/null 2>&1 &` + "\n" +
			`  pid=$!; i=0; until [ -e "$d/fake.ready" ] || [ $i -ge 200 ]; do sleep 0.05; i=$((i+1)); done` + "\n" +
			`  [ -e "$d/fake.ready" ] || exit 1` + "\n" +
			`  printf '%s\n' "$pid" "$d" 0 "$port" /tmp "$l" 0 'ready   ' > "$d/postmaster.pid" ;;` + "\n" +
			"stop)\n" +
			`  pid=$(sed -n 1p "$d/postmaster.pid" 2>/dev/null); [ -n "$pid" ] || exit 1` + "\n" +
			"  if [ ! -e " + c("survives") + " ]; then\n" +
			`    kill "$pid" 2>/dev/null; i=0; while alive "$pid" && [ $i -lt 200 ]; do sleep 0.05; i=$((i+1)); done` + "\n" +
			"  fi\n" +
			`  rm -f "$d/postmaster.pid" ;;` + "\n" +
			"*) exit 1 ;;\nesac\n",
	}
	for name, body := range fakes {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// runPgProbe runs `witness.sh probe` from script with the stand-ins and the
// scenario's switches (file name to content), and stops any fake server left.
func runPgProbe(t *testing.T, script string, ctl map[string]string) pgProbeRun {
	t.Helper()
	return runPgEntry(t, script, "probe", ctl)
}

// runPgEntry runs witness.sh with key as its argument. A brief run finds the brief fx/01 and an
// order for it with the grants in ctl's file "grant".
func runPgEntry(t *testing.T, script, key string, ctl map[string]string) pgProbeRun {
	t.Helper()
	dir := t.TempDir()
	bin, ctlDir := filepath.Join(dir, "bin"), filepath.Join(dir, "ctl")
	scratch, work, admit := filepath.Join(dir, "scratch"), filepath.Join(dir, "work"), filepath.Join(dir, "admit")
	rec := filepath.Join(dir, "calls")
	for _, d := range []string{bin, ctlDir, scratch, work, admit} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for f, body := range ctl {
		if err := os.WriteFile(filepath.Join(ctlDir, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pgProbeFakes(t, bin, rec, ctlDir)
	brief := filepath.Join(work, "docs", "streams", "fx", "brief-01-fixture.md")
	if err := os.MkdirAll(filepath.Dir(brief), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{brief: "# Fixture\n", filepath.Join(admit, "order.json"): `{"brief":"fx/01","grant":[` + ctl["grant"] + `]}`} {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws := filepath.Join(dir, "witness.sh")
	if err := os.WriteFile(ws, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, ws, key)
	cmd.Env = []string{
		"PATH=" + bin + ":/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + scratch,
		"VR_SCRATCH_DIR=" + scratch,
		"VR_WORK_DIR=" + work,
		"VR_ADMISSION_DIR=" + admit,
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 10 * time.Second
	r := pgProbeRun{key: key, pgDir: filepath.Join(scratch, "vr-fx", "pg"), scratch: scratch}
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee) && ee.ExitCode() > 0:
		r.code = ee.ExitCode()
	default:
		t.Fatalf("witness.sh "+key+": %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	r.out = stdout.String()
	raw, _ := os.ReadFile(rec)
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		f := strings.SplitN(l, " ", 5)
		if len(f) < 4 {
			continue
		}
		c := pgRec{name: f[0], netns: strings.TrimPrefix(f[1], "netns="), uid: strings.TrimPrefix(f[2], "uid="), pid: strings.TrimPrefix(f[3], "pid=")}
		if len(f) == 5 {
			c.args = f[4]
		}
		r.recs = append(r.recs, c)
	}
	for _, c := range r.calls("postgres") {
		pid, err := strconv.Atoi(c.pid)
		if err != nil || pid <= 1 {
			continue
		}
		if pidAlive(pid) {
			r.alive = append(r.alive, c.pid)
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
		}
	}
	return r
}

// leftover names the server data directory or password file a probe run
// left in its fixture, or "".
func (r pgProbeRun) leftover() string {
	if r.key != "probe" {
		if _, err := os.Stat(r.pgDir); !errors.Is(err, os.ErrNotExist) {
			return "its folder"
		}
	}
	for _, f := range []string{"data", "pw", "dsn"} {
		if _, err := os.Stat(filepath.Join(r.pgDir, f)); !errors.Is(err, os.ErrNotExist) {
			return f
		}
	}
	return ""
}

func requireProbeShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only: witness.sh is a bash script")
	}
	skipIfFixtureAbsent(t, verifyRunnerWitnessPath, "images/ is not part of this repository's published file set")
	if _, err := os.Stat("/bin/bash"); err != nil {
		t.Skip("SKIP (could-not-check, not a pass): no /bin/bash, witness.sh's interpreter, on this host")
	}
}

// pgProbeStartProblem returns why the probe does not start one server inside
// netns_run under a nested non-root uid, listening on 127.0.0.1 only, stop it
// with -m immediate and remove its data, or does not fail when initdb fails or
// a server survives; "" when it does all of it.
func pgProbeStartProblem(t *testing.T, script string) string {
	t.Helper()
	r := runPgProbe(t, script, nil)
	if len(r.alive) > 0 {
		return "a fake server was still running after the probe returned: pid " + strings.Join(r.alive, " ")
	}
	for _, name := range []string{"initdb", "pg_ctl", "postgres"} {
		for _, c := range r.calls(name) {
			if c.netns != "1" {
				return name + " ran outside netns_run's namespace: " + c.args
			}
		}
	}
	nested := false
	for _, c := range r.calls("unshare") {
		nested = nested || (c.netns == "1" && strings.HasPrefix(c.args, "--user --map-user=100 --map-group=103 "))
	}
	if !nested {
		return "the probe does not start the server under a nested user namespace mapped to the postgres account (uid 100)"
	}
	pg := r.calls("postgres")
	if len(pg) != 1 {
		return "the probe started " + strconv.Itoa(len(pg)) + " servers, want exactly 1\n" + r.out
	}
	for _, name := range []string{"initdb", "pg_ctl", "postgres"} {
		for _, c := range r.calls(name) {
			if c.uid != "100" {
				return name + " ran as uid " + c.uid + ", not the postgres account's 100 in the nested namespace"
			}
		}
	}
	if !strings.Contains(" "+pg[0].args+" ", " -c listen_addresses=127.0.0.1 ") || strings.Count(pg[0].args, "listen_addresses=") != 1 {
		return "the server was not told to listen on 127.0.0.1 only: " + pg[0].args
	}
	if !strings.Contains(" "+pg[0].args+" ", " -c port=54329 ") || strings.Count(pg[0].args, "port=") != 1 {
		return "the server was not told to use port 54329 only: " + pg[0].args
	}
	stops := 0
	for _, c := range r.calls("pg_ctl") {
		if strings.HasSuffix(c.args, " stop") {
			stops++
			if !strings.Contains(" "+c.args+" ", " -m immediate ") {
				return "the server was stopped without -m immediate: " + c.args
			}
		}
	}
	if stops == 0 {
		return "the probe never stopped the server"
	}
	if _, err := os.Stat(filepath.Join(r.pgDir, "data")); !errors.Is(err, os.ErrNotExist) {
		return "the probe left the server's data directory"
	}
	if !r.has(pgProbeOK) || r.code != 0 {
		return "the probe did not report `" + pgProbeOK + "` and exit 0 (exit " + strconv.Itoa(r.code) + "):\n" + r.out
	}

	r = runPgProbe(t, script, map[string]string{"initdb-fails": ""})
	if r.code == 0 || !r.has("postgres server=failed at=initdb") || len(r.calls("postgres")) != 0 {
		return "the probe did not fail with `postgres server=failed at=initdb` when initdb failed (exit " + strconv.Itoa(r.code) + "):\n" + r.out
	}
	if f := r.leftover(); f != "" {
		return "a failed initdb left the probe's " + f + " in the fixture"
	}

	r = runPgProbe(t, script, map[string]string{"nested-fails": ""})
	if r.code == 0 || !r.has("postgres server=failed at=server") || len(r.calls("postgres")) != 0 {
		return "the probe did not fail with `postgres server=failed at=server` when the nested namespace failed (exit " + strconv.Itoa(r.code) + "):\n" + r.out
	}
	if f := r.leftover(); f != "" {
		return "a failed nested namespace left the probe's " + f + " in the fixture"
	}

	r = runPgProbe(t, script, map[string]string{"pid-port": "54330\n"})
	if r.code == 0 || !r.has("postgres server=failed at=ready") {
		return "the probe did not fail with `postgres server=failed at=ready` when the server recorded port 54330 (exit " + strconv.Itoa(r.code) + "):\n" + r.out
	}

	r = runPgProbe(t, script, map[string]string{"survives": ""})
	if r.code == 0 || !strings.Contains(r.out, "\npostgres server=failed at=survivor pid=") {
		return "the probe did not fail with `postgres server=failed at=survivor` when the server outlived its stop (exit " + strconv.Itoa(r.code) + "):\n" + r.out
	}
	return ""
}

// pgProbePasswordProblem returns why the probe does not create its cluster
// with a password method for the socket and loopback, or does not refuse a
// pg_hba.conf entry that admits a connection without one; "" otherwise.
func pgProbePasswordProblem(t *testing.T, script string) string {
	t.Helper()
	r := runPgProbe(t, script, nil)
	in := r.calls("initdb")
	if len(in) != 1 {
		return "the probe ran initdb " + strconv.Itoa(len(in)) + " times, want once\n" + r.out
	}
	a := " " + in[0].args + " "
	if (!strings.Contains(a, " -A scram-sha-256 ") && !strings.Contains(a, " --auth=scram-sha-256 ")) || !strings.Contains(a, " --pwfile=") {
		return "initdb was not given -A scram-sha-256 and a --pwfile, so its default method applies: " + in[0].args
	}
	if !r.has(pgProbeOK) || r.code != 0 {
		return "the probe did not report `" + pgProbeOK + "` and exit 0 (exit " + strconv.Itoa(r.code) + "):\n" + r.out
	}
	for _, extra := range []string{
		"local all all trust",
		"host all all 127.0.0.1/32 trust",
		"local all all peer",
		"host all all 127.0.0.1/32 ident",
		"host all all 0.0.0.0/0 trust",
	} {
		r := runPgProbe(t, script, map[string]string{"hba-extra": extra + "\n"})
		if r.code == 0 || !r.has("postgres server=failed at=hba") || len(r.calls("postgres")) != 0 {
			return "the probe started a server whose pg_hba.conf holds `" + extra + "` (exit " + strconv.Itoa(r.code) + "):\n" + r.out
		}
		if f := r.leftover(); f != "" {
			return "a refused pg_hba.conf left the probe's " + f + " in the fixture"
		}
	}
	// Every entry names scram-sha-256, but the socket or 127.0.0.1 has none.
	for want, only := range map[string]string{
		"socket":       "host all all 127.0.0.1/32 scram-sha-256\n",
		"127.0.0.1/32": "local all all scram-sha-256\nhost all all ::1/128 scram-sha-256\n",
	} {
		r := runPgProbe(t, script, map[string]string{"hba-only": only})
		if r.code == 0 || !r.has("postgres server=failed at=hba") || len(r.calls("postgres")) != 0 {
			return "the probe started a server whose pg_hba.conf has no " + want + " entry (exit " + strconv.Itoa(r.code) + "):\n" + r.out
		}
	}
	return ""
}

// regression: #8392
func TestVerifyRunnerProbeStartsPostgres(t *testing.T) {
	requireProbeShell(t)
	text := readVerifyRunnerFixture(t, verifyRunnerWitnessPath)
	if p := pgProbeStartProblem(t, text); p != "" {
		t.Fatalf("images/verify-runner/witness.sh: %s", p)
	}

	survivor := `  left=$(pg_survivor "$2" "$pid")` + "\n"
	nested := `    unshare --user --map-user="$uid" --map-group="$gid" sh "$0" server "$fx" "$mode" ||` + "\n"
	listen := `-c listen_addresses=127.0.0.1 `
	stop := `    pg_ctl -D "$pg/data" -m immediate -w -t 60 stop > "$pg/stop.log" 2>&1 || fail stop ;;` + "\n"
	cleanup := `    rm -rf "$pg/data" "$pg/pw" || fail cleanup` + "\n" + `    [ ! -e "$pg/data" ] || fail cleanup` + "\n"
	netns := `  ( netns_run sh "$FX/pg.sh" run "$FX" ) > "$FX/pg.log" 2>&1` + "\n"
	portArg := `-c port=$port `
	portCheck := `[ "$(sed -n 4p "$pg/data/postmaster.pid")" = "$port" ] || stop_fail ready`
	failScrub := `[ "$mode" = server ] || scrub; `
	nestedScrub := `|| fail server; scrub; exit 1; }`
	requireAnchors(t, text, "witness.sh", survivor, nested, listen, stop, cleanup, netns, portArg, portCheck, failScrub, nestedScrub)
	swap := func(old, repl string) string { return strings.Replace(text, old, repl, 1) }

	mutants := map[string]string{
		// The brief's mutation: the survivor check skipped.
		"survivor check skipped":   swap(survivor, "  left=\n"),
		"nested namespace dropped": swap(nested, `    sh "$0" server "$fx" "$mode" ||`+"\n"),
		"listens on every address": swap(listen, `-c listen_addresses=* `),
		"stopped -m fast":          swap(stop, strings.Replace(stop, "-m immediate", "-m fast", 1)),
		"data directory left":      swap(cleanup, `    rm -f "$pg/pw" || fail cleanup`+"\n"),
		"netns_run bypassed":       swap(netns, `  ( sh "$FX/pg.sh" run "$FX" ) > "$FX/pg.log" 2>&1`+"\n"),
		"port not passed":          swap(portArg, ""),
		"port check skipped":       swap(portCheck, ":"),
		"fail keeps password":      swap(failScrub, ""),
		"server fail keeps files":  swap(nestedScrub, "|| fail server; exit 1; }"),
	}
	wantRule := map[string]string{
		"survivor check skipped":   "at=survivor",
		"nested namespace dropped": "nested user namespace",
		"listens on every address": "127.0.0.1 only",
		"stopped -m fast":          "-m immediate",
		"data directory left":      "",
		"netns_run bypassed":       "outside netns_run",
		"port not passed":          "port 54329",
		"port check skipped":       "at=ready",
		"fail keeps password":      "nested namespace left the probe's pw",
		"server fail keeps files":  "failed initdb left the probe's pw",
	}
	for name, script := range mutants {
		p := pgProbeStartProblem(t, script)
		if p == "" {
			t.Errorf("mutant %q passed; want it refused", name)
		} else if !strings.Contains(p, wantRule[name]) {
			t.Errorf("mutant %q refused for %q, want the rule containing %q", name, p, wantRule[name])
		}
	}
}

// regression: #8392
func TestVerifyRunnerProbeRequiresPassword(t *testing.T) {
	requireProbeShell(t)
	text := readVerifyRunnerFixture(t, verifyRunnerWitnessPath)
	if p := pgProbePasswordProblem(t, text); p != "" {
		t.Fatalf("images/verify-runner/witness.sh: %s", p)
	}

	method := ` -A scram-sha-256 `
	hba := `"$pg/data/pg_hba.conf" || fail hba` + "\n"
	sites := `END { exit !(n && !bad && l && h) }`
	requireAnchors(t, text, "witness.sh", method, hba, sites)
	mutants := map[string]string{
		// The brief's mutation: no method, so initdb's default applies.
		"method dropped":    strings.Replace(text, method, " ", 1),
		"hba check skipped": strings.Replace(text, hba, `"$pg/data/pg_hba.conf" || :`+"\n", 1),
		"hba sites dropped": strings.Replace(text, sites, `END { exit !(n && !bad) }`, 1),
	}
	wantRule := map[string]string{
		"method dropped":    "-A scram-sha-256",
		"hba check skipped": "pg_hba.conf holds",
		"hba sites dropped": "pg_hba.conf has no ",
	}
	for name, script := range mutants {
		p := pgProbePasswordProblem(t, script)
		if p == "" {
			t.Errorf("mutant %q passed; want it refused", name)
		} else if !strings.Contains(p, wantRule[name]) {
			t.Errorf("mutant %q refused for %q, want the rule containing %q", name, p, wantRule[name])
		}
	}
}

// A brief run starts PostgreSQL only where the order grants its address, inside the run's namespace,
// and gives the address to statusgen alone. Without a server that serves it, nothing runs.
func TestVerifyRunnerServesPostgres(t *testing.T) {
	requireProbeShell(t)
	text := readVerifyRunnerFixture(t, verifyRunnerWitnessPath)
	const grant = `"ASSAY_TEST_POSTGRES_DSN"`
	for _, c := range []struct {
		name               string
		ctl                map[string]string
		servers, addresses int
	}{
		{"not granted", nil, 0, 0},
		{"another grant", map[string]string{"grant": `"OTHER"`}, 0, 0},
		{"granted", map[string]string{"grant": grant}, 2, 2},
		{"nested namespace refused", map[string]string{"grant": grant, "nested-fails": ""}, 0, 0},
		{"start fails", map[string]string{"grant": grant, "start-fails": ""}, 0, 0},
		{"wrong port at readiness", map[string]string{"grant": grant, "pid-port": "54330"}, 2, 0},
		{"initdb fails", map[string]string{"grant": grant, "initdb-fails": ""}, 0, 0},
		{"a line without a password", map[string]string{"grant": grant, "hba-extra": "host all all 127.0.0.1/32 trust\n"}, 0, 0},
		{"the role is a superuser", map[string]string{"grant": grant, "role-super": ""}, 2, 0},
	} {
		r := runPgEntry(t, text, "fx/01", c.ctl)
		if r.code != 1 || len(r.calls("statusgen")) != 1 || !strings.Contains(r.out, "inherited none") {
			t.Errorf("%s: exit %d, statusgen ran %d times", c.name, r.code, len(r.calls("statusgen")))
		}
		if len(r.calls("postgres")) != c.servers || len(r.calls("initdb")) < c.servers || len(r.alive) != 0 || strings.Contains(r.out, "stuck") {
			t.Errorf("%s: %d servers, alive %v", c.name, len(r.calls("postgres")), r.alive)
		}
		shape := regexp.MustCompile(`^address postgresql://check_run:[0-9a-f]{48}@127[.]0[.]0[.]1:54329/postgres[?]sslmode=disable$`)
		given := map[string]bool{} // each server has a password of its own
		for l := range strings.Lines(r.out) {
			if strings.HasPrefix(l, "address postgresql://check_run:") {
				if !shape.MatchString(strings.TrimSuffix(l, "\n")) {
					t.Errorf("%s: invalid service address", c.name)
				}
				given[l] = true
			}
		}
		if len(given) != c.addresses {
			t.Errorf("%s: %d different addresses, want %d", c.name, len(given), c.addresses)
		}
		if f := r.leftover(); f != "" {
			t.Errorf("%s: %s is left", c.name, f)
		}
		for _, folder := range []string{r.scratch, filepath.Dir(r.scratch)} { // the second holds the clone
			if !strings.Contains(r.calls("statusgen")[0].args+" ", " --swept "+folder+" ") {
				t.Errorf("%s: what a check leaves in %s would meet the next one", c.name, folder)
			}
		}
		for _, call := range r.recs {
			if slices.Contains([]string{"initdb", "postgres", "psql", "statusgen"}, call.name) && call.netns != "1" {
				t.Errorf("%s: %s ran outside the namespace", c.name, call.name)
			}
			if strings.Contains(call.args, "PASSWORD") {
				t.Errorf("%s: %s has a password among its arguments", c.name, call.name)
			}
		}
	}
}

// pg_ctl can report success while the process is still there. The entry
// point must refuse the next check even if postmaster.pid has gone.
// regression: #10160
func TestServiceLaneSurvivor(t *testing.T) {
	requireProbeShell(t)
	script := readVerifyRunnerFixture(t, verifyRunnerWitnessPath)
	r := runPgEntry(t, script, "fx/01", map[string]string{"grant": `"ASSAY_TEST_POSTGRES_DSN"`, "survives": ""})
	if len(r.alive) != 1 || len(r.calls("postgres")) != 1 || !r.has("stuck") {
		t.Fatalf("servers started=%d alive=%d teardown refusal=%t", len(r.calls("postgres")), len(r.alive), r.has("stuck"))
	}
}
