package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A run admitted by deskdispatch: its rows get an allow-listed environment, a home of their own, and the forge only
// through a read-only credential made for the run.

var (
	sumRe     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	passNames = strings.Fields(`PATH USER LOGNAME SHELL LANG LANGUAGE TERM COLORTERM NO_COLOR TZ COLUMNS LINES CI
		GOROOT GOPATH GOCACHE GOMODCACHE GOFLAGS GOTOOLCHAIN GOPROXY GOSUMDB GONOSUMDB GONOPROXY GOPRIVATE GOINSECURE GOVCS
		GODEBUG GOEXPERIMENT GOOS GOARCH GOAMD64 GOARM GOARM64 GO386 GOWORK GOTMPDIR GOMAXPROCS GOGC GOMEMLIMIT
		GOTRACEBACK GORACE GOCOVERDIR GOFIPS140 CGO_ENABLED CC CXX HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY
		SSL_CERT_FILE SSL_CERT_DIR SYSTEMROOT SYSTEMDRIVE WINDIR COMSPEC PATHEXT TEMP TMP OS PROCESSOR_ARCHITECTURE
		NUMBER_OF_PROCESSORS PROGRAMFILES PROGRAMFILES(X86) PROGRAMW6432 COMMONPROGRAMFILES COMMONPROGRAMFILES(X86)
		COMMONPROGRAMW6432 PROGRAMDATA`)
	// shellVars are set by the shell itself, or by the run.
	shellVars = strings.Fields(`PWD OLDPWD SHLVL IFS RANDOM SECONDS LINENO UID EUID PPID BASHPID HOSTNAME HOSTTYPE MACHTYPE
		OSTYPE FUNCNAME PIPESTATUS REPLY OPTIND OPTARG OPTERR MAPFILE BASH BASH_VERSION BASH_SOURCE BASH_LINENO
		BASH_REMATCH BASH_ARGV BASH_ARGC BASH_COMMAND BASH_SUBSHELL GROUPS PS1 PS2 PS3 PS4 LASTEXITCODE PID TMPDIR`)
	startupVars = []string{"BASH_ENV", "ENV", "SHELLOPTS", "BASHOPTS", "PS4"}
	credVars    = []string{"HOME", "XDG_CONFIG_HOME", "DESK_LOOP", "CELLCTL_GH_AMBIENT", runTokenEnv, rowReadSocket}
	fixedVars   = []string{"GIT_NO_REPLACE_OBJECTS=1", "GIT_ATTR_NOSYSTEM=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=",
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=grep.patternType", "GIT_CONFIG_VALUE_0=default",
		"GIT_CONFIG_KEY_1=grep.extendedRegexp", "GIT_CONFIG_VALUE_1=false"}
)

const replayVar = "ASSAY_COHORT_REPLAY"

// admission is what deskdispatch vouches for.
type admission struct {
	line    string // the witness's attestation; "" when the run is not admitted
	brief   string
	home    string // where the rows must run, for a brief of another repository
	staging string
	raw     []byte
}

type dispatchReceipt struct {
	Issue                 int
	BriefRoot, SourceHome string
	Binding               receiptBinding
	NpmStaging            *struct{ Digest, Cache string }
}

type receiptBinding struct {
	Version                                                           int
	Run, Repo, Source, SourceRepo, TrackingSource, Brief, Model, Tier string
}

func admissionNeeded(root string) bool {
	if strings.Contains(strings.ToLower(os.Getenv("DESK_LOOP")), "verify") {
		return true
	}
	at, err := exec.Command("git", "-C", root, "rev-parse", "--path-format=absolute", "--git-path", "assay-verifier-attestation.json").Output()
	return err == nil && exists(strings.TrimSpace(string(at)))
}

func checkAdmission(root, brief string) (a admission, err error) {
	if a.brief = brief; !admissionNeeded(root) {
		return a, nil
	}
	out, err := exec.Command("deskdispatch", "--check-verifier", "--root", root, "--brief", brief).Output()
	if err != nil {
		var exit *exec.ExitError
		said := ""
		if errors.As(err, &exit) {
			said = strings.TrimSpace(string(exit.Stderr))
		}
		return a, fmt.Errorf("pre-work verifier admission failed; no Verify rows executed: %w: %s", err, said)
	}
	return readAdmission(out, brief)
}

func readAdmission(raw []byte, brief string) (a admission, err error) {
	var r dispatchReceipt
	if err := json.Unmarshal(raw, &r); err != nil {
		return a, fmt.Errorf("unreadable pre-work verifier receipt: %w", err)
	}
	b := r.Binding
	if r.Issue <= 0 || in("", b.Run, b.Source, b.Model, b.Tier) {
		return a, errors.New("incomplete pre-work verifier receipt")
	}
	a = admission{brief: brief, raw: raw}
	sources := "source=" + b.Source
	switch b.Version {
	case 1:
	case 2:
		if in("", b.Repo, b.SourceRepo, b.TrackingSource) || !filepath.IsAbs(r.BriefRoot) || !filepath.IsAbs(r.SourceHome) ||
			!filepath.IsLocal(b.Brief) || filepath.ToSlash(filepath.Clean(b.Brief)) != b.Brief || b.Brief == "." {
			return admission{}, errors.New("incomplete cross-repository pre-work verifier receipt")
		}
		sources = "source-repo=" + b.SourceRepo + " " + sources + " tracking-source=" + b.TrackingSource
		a.brief, a.home = filepath.Join(r.BriefRoot, b.Brief), r.SourceHome
	default:
		return admission{}, errors.New("unsupported pre-work verifier receipt version")
	}
	a.line = fmt.Sprintf("Verification-Attestation: %s#%d run=%s %s brief=%s model=%s tier=%s", b.Repo, r.Issue, b.Run, sources, b.Brief, b.Model, b.Tier)
	if npm := r.NpmStaging; npm != nil {
		if !sumRe.MatchString(npm.Digest) {
			return admission{}, errors.New("pre-work verifier receipt carries a malformed npm staging digest")
		}
		if !sumRe.MatchString(npm.Cache) {
			return admission{}, errors.New("pre-work verifier receipt carries a missing or malformed npm cache digest")
		}
		a.staging = "Npm-Cache: " + npm.Cache + "\nNpm-Staging: " + npm.Digest
	}
	return a, nil
}

// wrongRoot is why the rows of a brief of another repository cannot run where they would.
func (a admission) wrongRoot(given, checked string) string {
	switch {
	case !filepath.IsAbs(a.home) || !sameDir(a.home, a.home):
		return fmt.Sprintf("refusing to run: the admitted deliverable home %q is not an existing absolute directory, so no row root can be bound to it", a.home)
	case given != "" && !sameDir(given, a.home):
		return fmt.Sprintf("refusing --root %s: a cross-repository verifier run executes its Verify rows only in the admitted deliverable home %s, and its witness binds that home's commit. Omit --root, or pass that home.", given, a.home)
	case !sameDir(checked, a.home):
		return fmt.Sprintf("refusing to run: admission was checked at %s, which is not the admitted deliverable home %s that the Verify rows would run in", checked, a.home)
	}
	return ""
}

func sameDir(a, b string) bool {
	at, err := os.Stat(a)
	bt, err2 := os.Stat(b)
	return err == nil && err2 == nil && at.IsDir() && bt.IsDir() && os.SameFile(at, bt)
}

// admittedRun is what the rows of an admitted run share.
type admittedRun struct {
	inherited   []string // the caller's own environment
	scratch     string
	row         string // the current row's own directory
	roster      []byte
	forgeRoster []byte // for the lint that is run again with the forge at hand
	inputRoot   *inputRoot
	cred        *runCredential
	again       bool // this is that second lint
}

func varName(kv string) string {
	name, _, _ := strings.Cut(kv, "=")
	return name
}

// deliveryInput are the revisions a row may be told of.
func deliveryInput(kv string) bool {
	name, value, _ := strings.Cut(kv, "=")
	return in(name, "ASSAY_DELIVERY_SHA", "ASSAY_DELIVERY_BASE_SHA", "DELIVERY_HEAD", "DELIVERY_BASE") && objectIDRe.MatchString(value)
}

var nullConfig = "GIT_CONFIG_GLOBAL=" + os.DevNull

func deniedVar(kv string) bool {
	u := strings.ToUpper(varName(kv))
	has := func(prefix string) bool { return strings.HasPrefix(u, prefix) }
	return has("BASH_FUNC_") || has("GH_") || has("ASSAY_") || has("GIT_") && kv != nullConfig ||
		in(u, startupVars...) || in(u, credVars...) || in(u, dotcomTokens...) || in(u, enterpriseTokens...)
}

func passedVar(kv string) bool {
	name, value, _ := strings.Cut(kv, "=")
	u := strings.ToUpper(name)
	switch {
	case deliveryInput(kv) || kv == nullConfig:
		return true
	case deniedVar(kv):
		return false
	case in(u, "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "GOPROXY", "GOSUMDB") && strings.Contains(value, "@"):
		return false // it holds a password
	}
	return strings.HasPrefix(u, "LC_") || in(u, passNames...)
}

func admittedEnv(environ []string) []string {
	return append(slices.DeleteFunc(slices.Clone(environ), func(kv string) bool { return !passedVar(kv) }), fixedVars...)
}

// goDirs keeps Go's caches where they were, though the rows get another home.
func goDirs(environ []string) (add []string) {
	set := func(name string, dir func() (string, error), below string) {
		if at, err := dir(); len(settingsOf(environ, name)) == 0 && err == nil {
			add = append(add, name+"="+filepath.Join(at, below))
		}
	}
	set("GOCACHE", os.UserCacheDir, "go-build")
	set("GOPATH", os.UserHomeDir, "go")
	return add
}

// setVars replaces variables, whatever the case of their names.
func setVars(env []string, vars ...string) []string {
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return slices.ContainsFunc(vars, func(v string) bool { return strings.EqualFold(varName(v), varName(kv)) })
	})
	return append(env, vars...)
}

// replayInput is the recorded cohort the rows may read, or why it is held back.
func replayInput(environ []string, root string) (kv, why string) {
	found := settingsOf(environ, replayVar)
	if len(found) == 0 {
		return "", ""
	}
	value := found[len(found)-1]
	if value == "" {
		return "", "it is set but empty"
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", "it cannot be made absolute: " + err.Error()
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "it cannot be resolved: " + err.Error()
	}
	if info, err := os.Stat(real); err != nil || !info.Mode().IsRegular() {
		return "", real + " is not an existing regular file"
	}
	if _, ok := withinDir(root, real); ok {
		return "", fmt.Sprintf("%s resolves inside the working tree %s; replay bytes never live in the tree", real, root)
	}
	return replayVar + "=" + real, ""
}

// tellDelivery tells the rows which commit delivered the change.
func (p *rowRunner) tellDelivery(delivery, base string) error {
	if !objectIDRe.MatchString(delivery) || !objectIDRe.MatchString(base) {
		return errors.New("delivery and first parent must be full commit IDs")
	}
	before := p.environ()
	if p.admitted != nil {
		before = p.admitted.inherited
	}
	for _, kv := range before {
		name, value, _ := strings.Cut(kv, "=")
		if strings.EqualFold(name, "ASSAY_DELIVERY_SHA") && value != delivery {
			return errors.New("ASSAY_DELIVERY_SHA conflicts with --delivering-commit")
		}
		if strings.EqualFold(name, "ASSAY_DELIVERY_BASE_SHA") && value != base {
			return errors.New("ASSAY_DELIVERY_BASE_SHA conflicts with the first parent of --delivering-commit")
		}
	}
	p.env = setVars(p.environ(), "ASSAY_DELIVERY_SHA="+delivery, "ASSAY_DELIVERY_BASE_SHA="+base)
	return nil
}

// missingVars are the variables a command reads that the run took away and the command does not set.
func missingVars(command string, env []string) (names []string) {
	for _, m := range varRefRe.FindAllStringSubmatch(command, -1) {
		name := m[1] + m[2] + m[3]
		probe := name + "=" + strings.Repeat("0", 40)
		held := slices.ContainsFunc(env, func(kv string) bool { return strings.EqualFold(varName(kv), name) })
		if in(name, names...) || held || passedVar(probe) || bindsItself(command, name) {
			continue
		}
		if !strings.HasPrefix(strings.ToUpper(name), "ASSAY_") {
			likeEnv := name == strings.ToUpper(name) && !strings.HasPrefix(name, "_")
			if deniedVar(probe) || in(strings.ToUpper(name), shellVars...) || m[2] != "" && !likeEnv || !onlyRead(command, name) {
				continue
			}
		}
		names = append(names, name)
	}
	return names
}

// onlyRead is whether a command mentions a name nowhere but where it reads it.
func onlyRead(command, name string) bool {
	isWord := func(i int) bool { return i >= 0 && i < len(command) && wordByteRe.MatchString(command[i:i+1]) }
	mentions, reads := 0, 0
	for i := 0; i < len(command); i++ {
		if strings.HasPrefix(command[i:], name) && !isWord(i-1) && !isWord(i+len(name)) {
			mentions++
		}
	}
	for _, m := range varRefRe.FindAllStringSubmatch(command, -1) {
		if m[1]+m[2]+m[3] == name {
			reads++
		}
	}
	return mentions == reads
}

var wordByteRe = regexp.MustCompile(`^[A-Za-z0-9_]$`)

// runAdmitted gives a row its lanes: the forge, a database server of its own, and what it declares.
func (p *rowRunner) runAdmitted(root string, r VerifyRow, wrapper []string) rowResult {
	run := func(p *rowRunner) rowResult {
		if e := readRowEnv(r.EnvCell); e.env == envPostgres && in(envPostgresDSN, e.names...) {
			return p.runWithServer(root, r, wrapper)
		}
		return p.runGiven(root, r, wrapper, nil, nil)
	}
	return p.throughForge(r, run)
}

func (p *rowRunner) runGiven(root string, r VerifyRow, wrapper, server []string, secrets []hiddenText) rowResult {
	g, why := p.admitted.given(r, server, secrets)
	if why != "" {
		return unrun("%s", why)
	}
	env := setVars(p.environ(), g.env...)
	if names := missingVars(r.Command, env); len(names) > 0 {
		return unrun("the row reads %s, which an admitted run removes from every row's environment unless the row's own service tag declares it, so it cannot run as written here."+
			" This note is not permission to run it outside admission, where the row sees the full environment"+
			" admission removes: do that only once the row itself has been reviewed for what it reads", strings.Join(names, ", "))
	}
	dir, err := p.admitted.newHome()
	if err != nil {
		return unrun("could-not-check: cannot make the row's own HOME: %v", err)
	}
	defer removeScratch(dir)
	own := *p.admitted
	own.row = dir
	inner := p.with(setVars(env, "HOME="+filepath.Join(dir, "home"), "TMPDIR="+filepath.Join(dir, "tmp")))
	inner.admitted = &own
	inner.reads = inner.reads.hiding(g.redactor())
	res := inner.start(root, r, wrapper)
	if hide := g.redactor(); hide != nil {
		res.output, res.why, res.redact = []byte(hide.Replace(string(res.output))), hide.Replace(res.why), hide
	}
	res.origin = g.note()
	return res
}

// newHome makes a row's directory, with a home that holds only the roster.
func (a *admittedRun) newHome() (dir string, err error) {
	if dir, err = os.MkdirTemp(a.scratch, "row-"); err != nil {
		return "", err
	}
	config := filepath.Join(dir, "home", ".config", "assay")
	for _, d := range []string{filepath.Join(dir, "home"), filepath.Join(dir, "tmp")} {
		if err == nil {
			err = os.Mkdir(d, 0o700)
		}
	}
	if err == nil && a.roster != nil {
		if err = os.MkdirAll(config, 0o700); err == nil {
			err = writePrivate(filepath.Join(config, "roster.env"), a.roster)
		}
	}
	if err != nil {
		removeScratch(dir)
		return "", err
	}
	return dir, nil
}

// writePrivate writes a private file that did not exist.
func writePrivate(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
