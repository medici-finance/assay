package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
)

// statusgen is a separate module. Admission delegates to the installed shared
// reader, never duplicates forge custody or accepts a caller-supplied receipt.
// It returns the attestation line, the brief to read and, for a version-2
// (cross-repository) receipt, the admitted deliverable home the rows must run
// in; a version-1 or unadmitted run returns no home. The last value is the
// admission receipt itself, from which a cross-repository acceptance plan
// takes its binding (transitioncrossrepo.go); nil for an unadmitted run.
func verifierAdmission(root, brief string) (string, string, string, string, []byte, error) {
	if !verifierAdmissionMarked(root) {
		return "", brief, "", "", nil, nil
	}
	out, err := exec.Command("deskdispatch", "--check-verifier", "--root", root, "--brief", brief).Output()
	if err != nil {
		detail := ""
		if exit, ok := err.(*exec.ExitError); ok {
			detail = strings.TrimSpace(string(exit.Stderr))
		}
		return "", "", "", "", nil, fmt.Errorf("pre-work verifier admission failed; no Verify rows executed: %w: %s", err, detail)
	}
	line, path, home, err := verifierAdmissionReceipt(out, brief)
	if err != nil {
		return "", "", "", "", nil, err
	}
	npm, err := verifierNpmStagingLine(out)
	if err != nil {
		return "", "", "", "", nil, err
	}
	return line, path, home, npm, out, nil
}

// npmStagingPrefix opens the witness line an admitted run with an npm staging
// record carries (#7572): the npm counterpart of the container bracket's
// Module-Cache line, written directly above the attestation line.
const npmStagingPrefix = "Npm-Staging: "

// npmCachePrefix opens the witness line naming the digest of the npm cache the
// staging step installed from (#9193), written directly above the Npm-Staging
// line, the way Module-Cache names the Go module cache.
const npmCachePrefix = "Npm-Cache: "

var npmStagingDigestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// verifierNpmStagingLine is the witness's npm lines for an admission receipt:
// the Npm-Cache line, a newline, then the Npm-Staging line; or "" when the run
// has no npm staging record. Admission has re-hashed the staged directories
// against the Npm-Staging digest. The Npm-Cache digest is only a record of the
// cache staging saw (compared before and after npm, inside the staging step):
// admission checks its shape and compares it with nothing. A malformed or
// missing digest refuses.
func verifierNpmStagingLine(out []byte) (string, error) {
	var receipt struct {
		NpmStaging *struct{ Digest, Cache string }
	}
	if err := json.Unmarshal(out, &receipt); err != nil {
		return "", fmt.Errorf("unreadable pre-work verifier receipt: %w", err)
	}
	if receipt.NpmStaging == nil {
		return "", nil
	}
	if !npmStagingDigestRe.MatchString(receipt.NpmStaging.Digest) {
		return "", fmt.Errorf("pre-work verifier receipt carries a malformed npm staging digest")
	}
	if !npmStagingDigestRe.MatchString(receipt.NpmStaging.Cache) {
		return "", fmt.Errorf("pre-work verifier receipt carries a missing or malformed npm cache digest")
	}
	return npmCachePrefix + receipt.NpmStaging.Cache + "\n" + npmStagingPrefix + receipt.NpmStaging.Digest, nil
}

func verifierAdmissionReceipt(out []byte, brief string) (string, string, string, error) {
	var receipt struct {
		Issue      int
		BriefRoot  string
		SourceHome string
		Binding    struct {
			Version                                                           int
			Run, Repo, Source, SourceRepo, TrackingSource, Brief, Model, Tier string
		}
	}
	if err := json.Unmarshal(out, &receipt); err != nil {
		return "", "", "", fmt.Errorf("unreadable pre-work verifier receipt: %w", err)
	}
	b := receipt.Binding
	if receipt.Issue <= 0 || b.Run == "" || b.Source == "" || b.Model == "" || b.Tier == "" {
		return "", "", "", fmt.Errorf("incomplete pre-work verifier receipt")
	}
	if b.Version == 2 {
		if receipt.BriefRoot == "" || receipt.SourceHome == "" || b.Repo == "" || b.SourceRepo == "" || b.TrackingSource == "" || !filepath.IsAbs(receipt.BriefRoot) || !filepath.IsAbs(receipt.SourceHome) || !filepath.IsLocal(b.Brief) || filepath.ToSlash(filepath.Clean(b.Brief)) != b.Brief || b.Brief == "." {
			return "", "", "", fmt.Errorf("incomplete cross-repository pre-work verifier receipt")
		}
		return fmt.Sprintf("Verification-Attestation: %s#%d run=%s source-repo=%s source=%s tracking-source=%s brief=%s model=%s tier=%s", b.Repo, receipt.Issue, b.Run, b.SourceRepo, b.Source, b.TrackingSource, b.Brief, b.Model, b.Tier), filepath.Join(receipt.BriefRoot, b.Brief), receipt.SourceHome, nil
	}
	if b.Version != 1 {
		return "", "", "", fmt.Errorf("unsupported pre-work verifier receipt version")
	}
	return fmt.Sprintf("Verification-Attestation: %s#%d run=%s source=%s brief=%s model=%s tier=%s", b.Repo, receipt.Issue, b.Run, b.Source, b.Brief, b.Model, b.Tier), brief, "", nil
}

// admittedRowRootRefusal is the row-root rule for a version-2 (cross-repository)
// run. Admission swaps the brief to the isolated tracking checkout, so a row
// root derived from the brief's location would be the TRACKING tree, while the
// witness carries an attestation naming the deliverable commit. The rows run in
// the admitted deliverable home and nowhere else: an explicit --root, and the
// root admission was asked about, must each be that directory, or the run is
// refused before any row executes. Directories are compared by file-system
// identity after resolving symlinks, not by spelling.
func admittedRowRootRefusal(explicitRoot, admissionRoot, home string) string {
	if !filepath.IsAbs(home) || !sameDirectory(home, home) {
		return fmt.Sprintf("refusing to run: the admitted deliverable home %q is not an existing absolute directory, so no row root can be bound to it", home)
	}
	if explicitRoot != "" && !sameDirectory(explicitRoot, home) {
		return fmt.Sprintf("refusing --root %s: a cross-repository verifier run executes its Verify rows only in the admitted deliverable home %s, and its witness binds that home's commit. Omit --root, or pass that home.", explicitRoot, home)
	}
	if !sameDirectory(admissionRoot, home) {
		return fmt.Sprintf("refusing to run: admission was checked at %s, which is not the admitted deliverable home %s that the Verify rows would run in", admissionRoot, home)
	}
	return ""
}

// sameDirectory reports whether a and b resolve to one existing directory.
func sameDirectory(a, b string) bool {
	resolve := func(p string) (os.FileInfo, bool) {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, false
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, false
		}
		info, err := os.Stat(real)
		return info, err == nil && info.IsDir()
	}
	ai, ok := resolve(a)
	if !ok {
		return false
	}
	bi, ok := resolve(b)
	return ok && os.SameFile(ai, bi)
}

// admittedRowEnv is the environment an admitted run's Verify rows execute in.
// Admission compares the home with every inherited GIT_* variable removed, so
// the rows must read it the same way: a caller's GIT_DIR, GIT_WORK_TREE or
// GIT_INDEX_FILE (or config injected through GIT_CONFIG_*) would otherwise
// point a row's git at bytes admission never compared, and the run would still
// carry the attestation. The settings admission reads with are added: no
// replacement objects, no system attributes, no system config, no terminal
// prompt and no askpass helper, the last three being what a launch narrows git
// with on purpose. Grep's pattern settings are pinned to git's defaults, so
// neither the home's nor the caller's config can change what a row's git grep
// or git log --grep matches. One inherited GIT_* variable survives, and only in
// a form that narrows what git reads (admittedRowGlobal). Variables the row's
// shell would run or act on at startup are removed (admittedRowShellStartup),
// since they can set any of the above before the row's own command runs.
//
// The scrub is an allow-list. An inherited variable reaches a row only when it
// is on the pass list (admittedRowPass): the search path, the account and
// shell names (USER, LOGNAME, SHELL), the bare CI flag, locale and terminal
// settings, the Go toolchain settings, proxy and trust-root settings and the
// Windows system locations, each by exact name, and the named delivery
// coordinates while each holds a full commit id (admittedRowInput: the
// ASSAY_DELIVERY_* pair and the unprefixed DELIVERY_HEAD/DELIVERY_BASE pair).
// Every other variable is dropped, whatever its family, so a credential pointer nobody has thought to
// name (another forge's or another tool's, an agent socket, a runtime
// directory, a profile location) does not reach a row by default. A listed
// proxy or module proxy whose URL carries a user name is dropped as well. A row
// that reads a dropped variable by name is could-not-run, not fail
// (admittedRowScrubbedRefs), unless the row binds that name itself
// (admittedRowSelfBound): the scrub has still removed the inherited value.
//
// The named refusals below (admittedRowDenied) are checked first, so a name
// added to the pass list later cannot carry one of them through.
// Every variable that leads a row to a stored credential is refused
// (admittedRowCredential): HOME and XDG_CONFIG_HOME (where the forge CLI keeps
// its stored login, a git credential helper is configured and a role key is
// found), DESK_LOOP (the role a minter resolves), every GH_* variable
// (GH_CONFIG_DIR, the forge CLI's config directory, and that CLI's token
// variables among them), every ASSAY_* variable (the methodology's own
// configuration, role key paths included) except the two named delivery
// coordinates when they hold a commit id (admittedRowInput; the run adds one
// checked replay path back after this function, admittedReplayInput), CELLCTL_GH_AMBIENT (a cell's copy
// of the stored login) and the GITHUB_* token variables (admittedRowForgeToken).
// An inherited row-read socket variable is removed as well: the run names its
// own socket after this function, and no other. The caller gives each row a
// fresh HOME and TMPDIR of its own, the HOME holding only the run's keys-only
// roster copy when it has one (admittedRowDirs, admittedRowRoster). This
// function only builds the rows' copy. A row reads
// forge state through the run's own read-only lanes: statusgen rowread, which
// the run answers from its own process (rowreadbroker.go), or the run's
// read-only credential file for a row that passes --acceptance-forge. It never
// reads with a credential of its own.
// The invoking process keeps them in its own environment but no longer
// reads them while admitted: its forge reads and those of a statusgen
// started inside a row use only the verifier's run-scoped read-only
// credential (runcredential.go), never a variable and never a stored forge
// login (storedLoginRefusal, forgecredential.go). Without that credential
// such a read is a could-not-check. An inherited runCredentialEnv is
// removed too (it is an ASSAY_* variable): the run hands its own
// credential path to the one row that needs it, after this function.
//
// Out of scope, stated so it is not overclaimed: the listed variables pass
// with their values, PATH among them (which git and which tools a row runs).
// The scrub removes the pointers, not the files: a row runs as the same user
// and can still open a stored login or a key file by an absolute path it
// already knows. Several paths stay reachable without any variable: a
// credential helper configured in the checkout's own git config, a home that
// a tool resolves from the user's account record rather than from HOME (ssh
// resolves ~ that way), and the same user's local endpoints (an agent or
// another run's socket) at a path a row already knows or can list. The
// invoking process's own environment also stays reachable: a same-user
// process can generally read another's startup environment (ps -E on macOS,
// /proc/<pid>/environ on Linux), which keeps every variable removed here. A
// row that looks for a credential on purpose can therefore still find one;
// this removal stops one being found by default. Containment is a runner that
// holds no credential but the verifier's own (docs/verify-row-strength.md,
// "What an admitted row can reach"). An unadmitted run keeps the caller's
// environment.
func admittedRowEnv(environ []string) []string {
	var env []string
	for _, kv := range environ {
		switch {
		case admittedRowInput(kv):
			env = append(env, kv)
		case admittedRowDenied(kv):
		case admittedRowGlobal(kv), admittedRowPass(kv):
			env = append(env, kv)
		}
	}
	// The grep pins come from gitcore, the owner that qualifies exactly them
	// for its library reads, so a row's own scoped origin reads accept them.
	env = append(env,
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_ATTR_NOSYSTEM=1",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=")
	return append(env, gitcore.GrepPinEnv()...)
}

// admittedRowPassNames are the inherited variables an admitted row keeps,
// matched by exact name whatever its case, besides the named row inputs, the
// narrowing global git setting and the locale's LC_* settings. Each is a
// search path, an account or shell name (USER, LOGNAME, SHELL), the bare CI
// flag, a locale or terminal setting, a Go toolchain setting the
// container run's module controls depend on, a proxy or trust-root setting, or
// a Windows system location. None names a credential: GOAUTH (a credential
// command), GOENV (a settings file that can set one), the Windows profile
// locations and every family not listed here are dropped.
var admittedRowPassNames = []string{
	"PATH", "USER", "LOGNAME", "SHELL",
	"LANG", "LANGUAGE", "TERM", "COLORTERM", "NO_COLOR", "TZ", "COLUMNS", "LINES", "CI",
	"GOROOT", "GOPATH", "GOCACHE", "GOMODCACHE", "GOFLAGS", "GOTOOLCHAIN", "GOPROXY", "GOSUMDB",
	"GONOSUMDB", "GONOPROXY", "GOPRIVATE", "GOINSECURE", "GOVCS", "GODEBUG", "GOEXPERIMENT",
	"GOOS", "GOARCH", "GOAMD64", "GOARM", "GOARM64", "GO386", "GOWORK", "GOTMPDIR", "GOMAXPROCS",
	"GOGC", "GOMEMLIMIT", "GOTRACEBACK", "GORACE", "GOCOVERDIR", "GOFIPS140", "CGO_ENABLED", "CC", "CXX",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR",
	"SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT", "TEMP", "TMP", "OS",
	"PROCESSOR_ARCHITECTURE", "NUMBER_OF_PROCESSORS", "PROGRAMFILES", "PROGRAMFILES(X86)",
	"PROGRAMW6432", "COMMONPROGRAMFILES", "COMMONPROGRAMFILES(X86)", "COMMONPROGRAMW6432", "PROGRAMDATA",
}

// admittedRowURLNames are the listed variables whose value is a URL a client
// authenticates with when it carries a user name. One that carries any '@'
// is dropped, so a proxy or module-proxy login never rides through on a
// listed name.
var admittedRowURLNames = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "GOPROXY", "GOSUMDB"}

// admittedRowPass reports whether an inherited variable is on the pass list
// (admittedRowPassNames, or LC_*), and, for a URL-valued one, carries no user
// name. Everything else is dropped: the scrub is an allow-list, so a variable
// family nobody listed never reaches a row by default.
func admittedRowPass(kv string) bool {
	key, value, _ := strings.Cut(kv, "=")
	key = strings.ToUpper(key)
	if slices.Contains(admittedRowURLNames, key) && strings.Contains(value, "@") {
		return false
	}
	return strings.HasPrefix(key, "LC_") || slices.Contains(admittedRowPassNames, key)
}

// admittedRowDenied reports whether an inherited variable is one the scrub
// refuses by name: a shell startup variable, a forge token, a credential
// pointer, an inherited run credential or row-read socket, or a GIT_* variable
// other than the narrowing global setting. It is checked before the pass list,
// so a pass-list entry can never carry one of these through.
func admittedRowDenied(kv string) bool {
	key, _, _ := strings.Cut(kv, "=")
	switch {
	case admittedRowShellStartup(key):
	case admittedRowForgeToken(key):
	case admittedRowCredential(key):
	case strings.EqualFold(key, runCredentialEnv):
	case strings.EqualFold(key, rowreadSocketVar):
	case strings.HasPrefix(strings.ToUpper(key), "GIT_") && !admittedRowGlobal(kv):
	default:
		return false
	}
	return true
}

// admittedRowGlobal reports whether an inherited GIT_* variable is a global
// config setting that only narrows what a row's git reads: none at all. Any
// other value (the invoking home's own ~/.gitconfig, which can name a
// credential helper, or another file) is removed with the rest.
func admittedRowGlobal(kv string) bool {
	key, value, _ := strings.Cut(kv, "=")
	return key == "GIT_CONFIG_GLOBAL" && value == os.DevNull
}

// admittedRowCredential reports whether a variable leads a row to a stored
// credential or names the role one is minted for: HOME, XDG_CONFIG_HOME,
// DESK_LOOP, CELLCTL_GH_AMBIENT and every GH_* and ASSAY_* variable. Matched
// whatever its case.
func admittedRowCredential(key string) bool {
	key = strings.ToUpper(key)
	return strings.HasPrefix(key, "GH_") || strings.HasPrefix(key, "ASSAY_") ||
		slices.Contains([]string{"HOME", "XDG_CONFIG_HOME", "DESK_LOOP", "CELLCTL_GH_AMBIENT"}, key)
}

// admittedRowInputs are the delivery coordinates an admitted row receives as
// named row inputs. The ASSAY_* pair are the only ASSAY_* variables a row still
// gets: the container verify runner (images/verify-runner/witness.sh) exports
// them from its own argv before it starts an admitted run. DELIVERY_HEAD and
// DELIVERY_BASE are the unprefixed pair older consumer-diff Verify rows read
// (the desk-tools briefs' "Consumer-diff provenance" rows); they are on no
// family's deny list, so before the allow-list they passed through, and they
// are kept here under the same rule rather than dropped. All four are commit
// ids, not credentials. Each is named exactly: no prefix, no other case.
var admittedRowInputs = []string{"ASSAY_DELIVERY_SHA", "ASSAY_DELIVERY_BASE_SHA", "DELIVERY_HEAD", "DELIVERY_BASE"}

// admittedRowInput reports whether an inherited variable is one of the named
// row inputs (admittedRowInputs) holding a full commit id, the shape the runner
// itself accepts. Any other value under one of those names is scrubbed with the
// rest of the ASSAY_* family, so no other value rides through under the name.
func admittedRowInput(kv string) bool {
	key, value, _ := strings.Cut(kv, "=")
	return slices.Contains(admittedRowInputs, key) && fullObjectIDRe.MatchString(value)
}

// bindRowDelivery supplies the same authenticated coordinates to both
// fail-first passes. Only failFirstBaseRev resolves the delivery. Never use
// an inherited value to choose the range or restore other scrubbed inputs.
func (p *shellPlan) bindRowDelivery(delivery, base string) error {
	if !isObjectID(delivery) || !isObjectID(base) {
		return fmt.Errorf("delivery and first parent must be full commit IDs")
	}
	env := p.rowEnv()
	// Admission may already have dropped a malformed value. Look for
	// conflicts in the original input, but add the pair to the row env only.
	original := p.inherited
	if original == nil {
		original = env
	}
	for _, kv := range original {
		key, value, _ := strings.Cut(kv, "=")
		switch {
		case strings.EqualFold(key, "ASSAY_DELIVERY_SHA"):
			if value != delivery {
				return fmt.Errorf("ASSAY_DELIVERY_SHA conflicts with --delivering-commit")
			}
		case strings.EqualFold(key, "ASSAY_DELIVERY_BASE_SHA"):
			if value != base {
				return fmt.Errorf("ASSAY_DELIVERY_BASE_SHA conflicts with the first parent of --delivering-commit")
			}
		}
	}
	p.env = withRowVars(env, "ASSAY_DELIVERY_SHA="+delivery, "ASSAY_DELIVERY_BASE_SHA="+base)
	return nil
}

// admittedReplayInputVar names the one file path an admitted row still
// receives: the read-only cohort replay that derived-board/10 Verify row 14
// reads (ruling A on medici-finance/assay#7454). It is not a commit id, so it
// is not one of admittedRowInputs. admittedRowEnv scrubs it with the rest of
// the ASSAY_* family, and the run adds it back after the scrub, only in the
// checked form admittedReplayInput returns.
const admittedReplayInputVar = "ASSAY_COHORT_REPLAY"

// admittedReplayInput returns the replay input an admitted run hands to rows
// that run in root, read from the invoking environment environ by exact name.
// The path is made absolute, its symlinks are resolved, and it must name an
// existing regular file that does not resolve inside root (relWithin). The
// derived-board/10 brief's amendment A sets the same rules for its replay
// paths, and root is the working tree the rows run in. The row receives the resolved path,
// so a relative value cannot read differently from the row's directory and a
// symlink cannot be re-pointed after the check.
//
// With the variable unset it returns neither. With a value that fails a check
// it returns a refusal and no input. The row then reads a scrubbed name and is
// could-not-run (admittedRowScrubbedRefs), never run without its input. The
// file is not opened. Read-only means that admission passes only the path:
// the row runs as the same user, so nothing stops a row from writing to the
// file. A row that does so has to be caught by review of the row's text.
func admittedReplayInput(environ []string, root string) (kv, refusal string) {
	value, found := "", false
	for _, e := range environ {
		if k, v, _ := strings.Cut(e, "="); k == admittedReplayInputVar {
			value, found = v, true
		}
	}
	if !found {
		return "", ""
	}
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
		return "", fmt.Sprintf("%s is not an existing regular file", real)
	}
	if _, inside := relWithin(root, real); inside {
		return "", fmt.Sprintf("%s resolves inside the working tree %s; replay bytes never live in the tree", real, root)
	}
	return admittedReplayInputVar + "=" + real, ""
}

// admittedRowRefRe matches a row command's reads of a variable by name:
// $env:NAME (pwsh, whatever its case), $NAME, ${NAME}, ${NAME...} (a default,
// a length or an indirection: ${NAME:-x}, ${#NAME}, ${!NAME}) and %NAME% (cmd).
// The pwsh form comes first so $env is not read as a name of its own.
var admittedRowRefRe = regexp.MustCompile(`(?i:\$env:)([A-Za-z_][A-Za-z0-9_]*)|\$\{?[#!]?([A-Za-z_][A-Za-z0-9_]*)|%([A-Za-z_][A-Za-z0-9_]*)%`)

// admittedRowShellVars are the variables a row's own shell (or the run) sets,
// so a row that reads one is not reading an inherited input the scrub removed:
// bash and POSIX shell specials and pwsh's automatic variables that are spelt in
// capitals, plus TMPDIR, which the run sets per row after the scrub.
var admittedRowShellVars = []string{
	"PWD", "OLDPWD", "SHLVL", "IFS", "RANDOM", "SECONDS", "LINENO", "UID", "EUID", "PPID", "BASHPID",
	"HOSTNAME", "HOSTTYPE", "MACHTYPE", "OSTYPE", "FUNCNAME", "PIPESTATUS", "REPLY", "OPTIND", "OPTARG",
	"OPTERR", "MAPFILE", "BASH", "BASH_VERSION", "BASH_SOURCE", "BASH_LINENO", "BASH_REMATCH", "BASH_ARGV",
	"BASH_ARGC", "BASH_COMMAND", "BASH_SUBSHELL", "GROUPS", "PS1", "PS2", "PS3", "PS4", "LASTEXITCODE", "PID",
	"TMPDIR",
}

// admittedRowOnlyReads reports whether every mention of name in the command is
// a read of it (admittedRowRefRe), counting a whole-word mention spelt exactly
// as name is (an English word in a message is not the capitalised name). A
// bare mention beside it (NAME=x, for NAME in, read NAME, printenv NAME) means
// the row may set the name itself, and it is not counted.
func admittedRowOnlyReads(command, name string) bool {
	word := func(b byte) bool {
		return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	text := command
	mentions := 0
	for i := 0; i < len(text); {
		j := strings.Index(text[i:], name)
		if j < 0 {
			break
		}
		j += i
		end := j + len(name)
		if (j == 0 || !word(text[j-1])) && (end == len(text) || !word(text[end])) {
			mentions++
		}
		i = j + 1
	}
	reads := 0
	for _, m := range admittedRowRefRe.FindAllStringSubmatch(command, -1) {
		if m[1]+m[2]+m[3] == name {
			reads++
		}
	}
	return mentions == reads
}

// admittedRowEnvShaped reports whether a $NAME or ${NAME} read is spelt like an
// inherited variable: capitals, digits and underscores only. A lower-case or
// mixed-case $name is the row's own local, or a pwsh variable such as $true.
func admittedRowEnvShaped(name string) bool {
	return name == strings.ToUpper(name) && !strings.HasPrefix(name, "_")
}

// admittedRowScrubbedRefs returns, in the order first read, the variables a
// row's command reads that its admitted environment env cannot carry, so the
// row cannot run as written under admission (desk decisions 10 and 11 on #6773,
// and the same rule widened to every dropped input on #6802). Two sets count:
//
//   - every ASSAY_* variable the scrub drops, wherever it is read;
//   - any other variable the allow-list drops that a base without it would
//     have passed: not one of the named refusals (admittedRowDenied, dropped
//     before the allow-list too), not a shell or run variable
//     (admittedRowShellVars), spelt in capitals unless read through $env: or
//     %NAME%, and only read, never also assigned or named bare in the row
//     (admittedRowOnlyReads).
//
// A name counts only when admittedRowEnv itself drops it, whatever its value:
// it is probed with a full commit id, the one value a named row input
// (admittedRowInputs) keeps, so the delivery coordinates never count, and an
// abbreviated coordinate still gets the row's own failure. A name the run sets
// after the scrub (its run credential path, for a forge row) is in env and does
// not count.
//
// A name the row binds for itself does not count in either set
// (admittedRowSelfBound, #7134): every read of it supplies its own non-empty
// default or follows the row's own assignment, so the row sees its own value
// and never an inherited one. The scrub still removes the inherited value; this
// only stops the refusal of a row that does not need it.
//
// The rule reads the command's text, not the shell's parse. Any other $NAME,
// ${NAME or %NAME% counts, wherever it sits: inside single quotes, in an echo
// or comment, in a grep pattern, or with an empty default (${NAME:-}). That
// errs to could-not-run. A read written without that syntax (printenv NAME,
// env | grep NAME, or a program the row starts reading the variable itself)
// does not count, and the row runs as before, seeing the variable unset.
func admittedRowScrubbedRefs(command string, env []string) []string {
	var names []string
	for _, m := range admittedRowRefRe.FindAllStringSubmatch(command, -1) {
		name := m[1] + m[2] + m[3]
		if slices.Contains(names, name) {
			continue
		}
		if slices.ContainsFunc(env, func(kv string) bool {
			key, _, _ := strings.Cut(kv, "=")
			return strings.EqualFold(key, name)
		}) {
			continue
		}
		probe := name + "=" + strings.Repeat("0", 40)
		if slices.Contains(admittedRowEnv([]string{probe}), probe) {
			continue
		}
		if admittedRowSelfBound(command, name) {
			continue
		}
		if !strings.HasPrefix(strings.ToUpper(name), "ASSAY_") {
			if admittedRowDenied(probe) || slices.Contains(admittedRowShellVars, strings.ToUpper(name)) ||
				m[2] != "" && !admittedRowEnvShaped(name) || !admittedRowOnlyReads(command, name) {
				continue
			}
		}
		names = append(names, name)
	}
	return names
}

// admittedRowDirs makes one admitted row's own HOME and TMPDIR: fresh, empty
// 0700 directories under a new directory in the run's scratch, so a row's git
// and tools find no user config and no stored login there, and nothing an
// earlier row of the same run left behind. It returns that directory, which
// the caller removes when the row ends, and the two variables to set.
//
// With roster (admittedRowRoster: a container run's receipted copy, or a host
// run's keys-only copy of the host roster, rostercopy.go) the fresh HOME also
// holds that copy as its config-home roster, and nothing else.
func admittedRowDirs(scratch string, roster []byte) (string, []string, error) {
	dir, err := os.MkdirTemp(scratch, "row-")
	if err != nil {
		return "", nil, err
	}
	home, tmp := filepath.Join(dir, "home"), filepath.Join(dir, "tmp")
	for _, d := range []string{home, tmp} {
		if err := os.Mkdir(d, 0o700); err != nil {
			removeRowScratch(dir)
			return "", nil, err
		}
	}
	if roster != nil {
		if err := installRowRoster(home, roster); err != nil {
			removeRowScratch(dir)
			return "", nil, err
		}
	}
	return dir, []string{"HOME=" + home, "TMPDIR=" + tmp}, nil
}

// withRowVars returns env with each of vars set, replacing any entry of the
// same name, whatever its case.
func withRowVars(env []string, vars ...string) []string {
	out := make([]string, 0, len(env)+len(vars))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc(vars, func(v string) bool {
			k, _, _ := strings.Cut(v, "=")
			return strings.EqualFold(k, key)
		}) {
			out = append(out, kv)
		}
	}
	return append(out, vars...)
}

// rowDeclaredInputs is one admitted row's declared-name add-back
// (verifyrun-services/02, D1 amendment on #8271): the inherited value of each
// ASSAY_TEST_* name the row's own `service:<name>` Env cell declares, and the
// two controls that must exist before any of it reaches the row. Only
// admittedRowDeclaredInputs builds one, and it builds the redaction set and
// the origin record first: a value is in env only if it is in both.
type rowDeclaredInputs struct {
	// redact replaces every value in env with its placeholder
	// (rowRedactPlaceholder). nil when the row receives nothing.
	redact *strings.Replacer
	// origins is the origin record: NAME=<origin> for each value in env, in
	// the order the cell declares them. Never a value.
	origins []string
	// env is the add-back itself, NAME=value.
	env []string
	// unset names each declared name the run has no value for.
	unset []string
	// pairs is the redaction set redact is built from, value then
	// placeholder, longest value first; withPaths extends it.
	pairs []string
}

// The origins a declared value can have: inherited from the run's invoking
// environment (verifyrun-services/02), or generated for the row by the
// disposable-PostgreSQL lane (verifyrun-services/03).
const (
	rowOriginInherited = "inherited"
	rowOriginGenerated = "generated"
)

// rowSecret is a value the row never receives under a name of its own but
// that its redaction set must still cover (the lane's passwords), with the
// label its placeholder names.
type rowSecret struct{ label, value string }

// rowRedactMinLen is the shortest value the redaction set takes. A shorter
// literal matches ordinary text (a digit, a word), so replacing it would
// rewrite unrelated output and the set cannot be built.
const rowRedactMinLen = 4

// rowRedactPlaceholder is what a redacted value reads as in everything
// verifyrun writes for the row.
func rowRedactPlaceholder(name string) string { return "[redacted " + name + "]" }

// admittedRowDeclaredAddBack reports whether an admitted run may add back an
// inherited value under a declared name: a well-formed ASSAY_TEST_* name
// outside ASSAY_TEST_DOCKER_, which is never handed to a row, declared or not.
// A declared DEVENV_ name comes from the cell dev-env file, never from here.
func admittedRowDeclaredAddBack(name string) bool {
	return rowEnvVarNameRe.MatchString(name) && strings.HasPrefix(name, rowEnvTestPrefix) &&
		!strings.HasPrefix(name, rowEnvDockerPrefix)
}

// admittedRowDeclaredInputs builds a row's declared-name add-back from the
// names its Env cell declares and the run's inherited environment. A name set
// to a non-empty value is received; an unset or empty one is listed in unset.
// It returns a refusal, and nothing to add, when the redaction set or the
// origin record cannot be built: a value too short to redact literally, a
// value its own placeholder would show again, a name declared twice, or a
// name the inherited environment carries more than once.
//
// Redaction is a literal match. It protects against an accidental echo of a
// value, never against a row that re-encodes one (base64, split, reversed):
// it is not containment (docs/verify-row-strength.md, "What an admitted row
// can reach").
func admittedRowDeclaredInputs(declared, inherited []string) (rowDeclaredInputs, string) {
	return admittedRowDeclaredInputsWith(declared, inherited, nil, nil)
}

// admittedRowDeclaredInputsWith is admittedRowDeclaredInputs for a row the
// disposable-PostgreSQL lane serves (verifyrun-services/03). A declared name
// generated holds (NAME=value) receives the generated value with origin
// `generated`, and its inherited value, if any, is never read. Each of
// secrets joins the redaction set under its own label, with the same checks
// as a received value.
func admittedRowDeclaredInputsWith(declared, inherited, generated []string, secrets []rowSecret) (rowDeclaredInputs, string) {
	var in rowDeclaredInputs
	var names, values, origins []string
	for _, name := range declared {
		if !admittedRowDeclaredAddBack(name) {
			continue
		}
		if slices.Contains(names, name) || slices.Contains(in.unset, name) {
			return rowDeclaredInputs{}, "the row's service tag declares " + name + " twice, so its origin record cannot be built"
		}
		origin, source := rowOriginGenerated, generated
		if !slices.ContainsFunc(generated, func(kv string) bool { return strings.HasPrefix(kv, name+"=") }) {
			origin, source = rowOriginInherited, inherited
		}
		var found []string
		for _, kv := range source {
			if k, v, _ := strings.Cut(kv, "="); k == name {
				found = append(found, v)
			}
		}
		if len(found) > 1 {
			return rowDeclaredInputs{}, "the " + origin + " environment carries " + name + " more than once, so the origin record cannot say which value the row received"
		}
		if len(found) == 0 || found[0] == "" {
			in.unset = append(in.unset, name)
			continue
		}
		names, values, origins = append(names, name), append(values, found[0]), append(origins, origin)
	}
	// Each secret is redacted like a received value, under its label.
	placeholders := slices.Clone(names)
	for _, sec := range secrets {
		placeholders, values = append(placeholders, sec.label), append(values, sec.value)
	}
	// (1) The redaction set, longest value first, so a value that contains
	// another is replaced whole.
	order := make([]int, len(values))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return len(values[b]) - len(values[a]) })
	var pairs []string
	for _, i := range order {
		v := values[i]
		if len(v) < rowRedactMinLen {
			return rowDeclaredInputs{}, "the value of " + placeholders[i] + " is shorter than " + strconv.Itoa(rowRedactMinLen) + " bytes, so the row's redaction set cannot be built"
		}
		if strings.Contains(rowRedactPlaceholder(placeholders[i]), v) {
			return rowDeclaredInputs{}, "the value of " + placeholders[i] + " appears in its own redaction placeholder, so the row's redaction set cannot be built"
		}
		pairs = append(pairs, v, rowRedactPlaceholder(placeholders[i]))
	}
	if len(pairs) > 0 {
		in.redact = strings.NewReplacer(pairs...)
		in.pairs = pairs
	}
	// (2) The origin record: one entry per received name.
	for i, name := range names {
		in.origins = append(in.origins, name+"="+origins[i])
	}
	// (3) The add-back, only for what (1) and (2) cover.
	for i, name := range names {
		in.env = append(in.env, name+"="+values[i])
	}
	return in, ""
}

// addBack returns env with the row's received values set.
func (in rowDeclaredInputs) addBack(env []string) []string {
	if len(in.env) == 0 {
		return env
	}
	return withRowVars(env, in.env...)
}

// seal applies the row's redaction set to everything verifyrun keeps of a
// row's run (its output, the output-hash input and the reason), and attaches
// the origin record for the witness note.
func (in rowDeclaredInputs) seal(res runResult) runResult {
	if in.redact != nil {
		res.output = []byte(in.redact.Replace(string(res.output)))
		res.reason = in.redact.Replace(res.reason)
	}
	res.redact = in.redact
	if len(in.origins) > 0 {
		res.origin = "origin: " + strings.Join(in.origins, ", ")
	}
	return res
}

// admittedRowGo pins the Go toolchain's build cache and module path where the
// invoking user's already are (unless the caller set them), so a row that
// builds or tests Go code neither starts cold nor downloads modules into its
// own HOME, where their read-only files would outlive the row. Both are
// resolved in the invoking process, which still holds the original HOME. They
// name a directory under that HOME, so a row can learn its path; a row runs as
// the same user, and PATH usually names it too.
func admittedRowGo(environ []string) []string {
	var add []string
	set := func(key string) bool {
		return slices.ContainsFunc(environ, func(kv string) bool { return strings.HasPrefix(kv, key+"=") })
	}
	if !set("GOCACHE") {
		if dir, err := os.UserCacheDir(); err == nil {
			add = append(add, "GOCACHE="+filepath.Join(dir, "go-build"))
		}
	}
	if !set("GOPATH") {
		if dir, err := os.UserHomeDir(); err == nil {
			add = append(add, "GOPATH="+filepath.Join(dir, "go"))
		}
	}
	return add
}

// admittedRowShellStartup reports whether a variable is one a row's shell runs
// or acts on at startup: the file bash sources (BASH_ENV, and ENV in POSIX
// mode), exported functions (BASH_FUNC_*), the options it imports (SHELLOPTS,
// BASHOPTS) and the trace prompt it expands (PS4).
func admittedRowShellStartup(key string) bool {
	key = strings.ToUpper(key)
	return strings.HasPrefix(key, "BASH_FUNC_") || slices.Contains([]string{"BASH_ENV", "ENV", "SHELLOPTS", "BASHOPTS", "PS4"}, key)
}

// admittedRowForgeToken reports whether a variable is one the forge CLI reads
// as a credential: GH_TOKEN and GITHUB_TOKEN for github.com, GH_ENTERPRISE_TOKEN
// and GITHUB_ENTERPRISE_TOKEN for an enterprise host (the two GH_* ones are
// also covered by admittedRowCredential). Matched whatever its case, as the
// GIT_* and shell startup variables are.
func admittedRowForgeToken(key string) bool {
	return slices.Contains([]string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}, strings.ToUpper(key))
}

// ---------------------------------------------------------------------------
// Declared path inputs (statusgen/50)
// ---------------------------------------------------------------------------
//
// A `host:<name>:<NAME>=<kind>[,<NAME>=<kind>…]` Env cell declares the path
// inputs its row needs. An admitted run passes the inherited value of each
// declared name to that row only, after the scrub, and only once the name is
// in the ASSAY_INPUT_ namespace (rowInputNameRefusal) and the value resolves
// to a directory inside the root the operator named with --input-root
// (admittedInputRoot, admittedRowPathInputs). Both forms of the root join
// the row's redaction set as rowInputRootPlaceholder, and the origin record
// names each received value relative to the root. Every refusal leaves the
// row could-not-run, never pass or fail, and no note carries the value or
// the root.

// The kinds a path input can be declared with: one directory, or a JSON
// object mapping short lower-case aliases to directories.
const (
	rowInputKindDir = "dir"
	rowInputKindMap = "map"
)

// rowInputSuffixRe is what follows the namespace prefix in a path input
// name: `^ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}$` in full.
var rowInputSuffixRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,31}$`)

// rowInputCredentialParts are the credential-shaped parts a path input name
// may not hold anywhere in it; a name ending in `_KEY` is refused too.
var rowInputCredentialParts = []string{"TOKEN", "SECRET", "PASSWORD", "CREDENTIAL", "PRIVATE"}

// rowInputNameRefusal is the name rule of the path-input channel, read by the
// lint (rowEnvHostDeclProblems) and again by admission at run time
// (admittedRowPathInputs), whatever the brief's lint state: "" for a name the
// channel may pass, else why it refuses. A name must be in the one
// allow-listed namespace, hold no credential-shaped part, and be none of the
// names an admitted run already passes, so a declaration can never shadow or
// duplicate one of them.
func rowInputNameRefusal(name string) string {
	suffix, ok := strings.CutPrefix(name, "ASSAY_INPUT_")
	if !ok || !rowInputSuffixRe.MatchString(suffix) {
		return "it is outside the path-input namespace: a path input name matches `ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}` and nothing else"
	}
	for _, part := range rowInputCredentialParts {
		if strings.Contains(suffix, part) {
			return "it holds the credential-shaped part " + part + ", and a path input never names a credential"
		}
	}
	if strings.HasSuffix(name, "_KEY") {
		return "it ends in the credential-shaped part _KEY, and a path input never names a credential"
	}
	if slices.Contains(admittedRowPassNames, name) || slices.Contains(admittedRowInputs, name) || name == admittedReplayInputVar {
		return "an admitted run already passes it through another channel"
	}
	return ""
}

// rowPathDecl is one `NAME=kind` entry of a host Env cell's declaration, as
// written. The lint and admission each judge it; rowEnvPathInputs only reads.
type rowPathDecl struct{ name, kind string }

// rowInputContainerNote is the could-not-run note for a row declaring path
// inputs in the container-netns lane, which mounts no host path for them.
const rowInputContainerNote = "the row's host tag declares path inputs, which are admitted on the host lane only; the container-netns lane passes none, so the row cannot run as written here"

// rowInputRootPlaceholder is what both forms of the input root read as in
// everything verifyrun writes for a row that received a path input.
const rowInputRootPlaceholder = "<input-root>"

// rowInputMapMax is the most entries a map input may carry, and
// rowInputAliasRe the shape of each of its keys.
const rowInputMapMax = 8

var rowInputAliasRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,15}$`)

// rowInputRoot is the run's checked --input-root: the given form
// (filepath.Abs of the flag) and the resolved form (filepath.EvalSymlinks of
// that). refusal is set when the root may not be used; couldNotCheck when
// that is because the account's user-database home could not be determined.
type rowInputRoot struct {
	given, resolved string
	homes           []string
	refusal         string
	couldNotCheck   bool
}

// rowInputGetent is where the Linux user-database lookup looks for getent,
// in order. It is never searched for on PATH.
var rowInputGetent = []string{"/usr/bin/getent", "/bin/getent"}

// rowInputDBHome returns the account's user-database home, looked up by its
// numeric uid through a route that never reads the environment. A test
// replaces it.
var rowInputDBHome = rowInputDBHomeLookup

// rowInputSameFile reports whether two paths name one file (os.SameFile), so
// a directory with two spellings (a case-insensitive volume, a bind mount)
// still reads as one. a is a path the check has just resolved (the root, a
// value, a directory between them), so a stat error on it is returned and
// the caller refuses; b is a home form or one of its ancestors, which need
// not exist, so a stat error on it reads as not the same file. A test
// replaces it.
var rowInputSameFile = func(a, b string) (bool, error) {
	fa, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	fb, err := os.Stat(b)
	if err != nil {
		return false, nil
	}
	return os.SameFile(fa, fb), nil
}

// rowInputDataVolume is darwin's data volume. The system volume firmlinks
// /Users (and the other writable directories) to the same directories below
// it, so every home has a second spelling there, which rowInputHomeForms
// adds. It is "" on every other platform. A test replaces it.
var rowInputDataVolume = func() string {
	if runtime.GOOS == "darwin" {
		return "/System/Volumes/Data"
	}
	return ""
}()

// rowInputHomeForms is a home's forms (rowInputPathForms) and, where there
// is a data volume, each form's spelling through it: the form below the data
// volume, or the form with the data volume taken off when it is already
// spelled through it.
func rowInputHomeForms(p string) []string {
	forms := rowInputPathForms(p)
	if rowInputDataVolume == "" {
		return forms
	}
	out := slices.Clone(forms)
	for _, f := range forms {
		if rest, ok := strings.CutPrefix(f, rowInputDataVolume+"/"); ok {
			out = append(out, "/"+rest)
		} else {
			out = append(out, filepath.Join(rowInputDataVolume, f))
		}
	}
	return out
}

// rowInputDBHomeLookup is the user-database lookup by uid. On Linux it runs
// getent (rowInputLinuxHome): os/user is not used there, because a build
// without cgo, as the release build is, reads /etc/passwd alone and so
// cannot see an account the name service (NSS, a directory) supplies;
// getent asks the configured name services. On darwin os/user.LookupId
// reaches getpwuid_r through the system library, unless the build carries
// the osusergo tag (rowInputOSUserGo), whose pure-Go lookup also reads
// /etc/passwd alone. Neither route falls back to HOME (that is
// os/user.Current, not used here). No other platform has an accepted lookup.
func rowInputDBHomeLookup() (string, error) {
	uid := os.Getuid()
	switch runtime.GOOS {
	case "linux":
		return rowInputLinuxHome(uid)
	case "darwin":
		if rowInputOSUserGo {
			return "", errors.New("this build carries the osusergo tag, whose user lookup reads /etc/passwd alone and not the system's directory services")
		}
		u, err := user.LookupId(strconv.Itoa(uid))
		if err != nil {
			return "", err
		}
		if u.HomeDir == "" || !filepath.IsAbs(u.HomeDir) {
			return "", errors.New("the user database gives no absolute home")
		}
		return u.HomeDir, nil
	}
	return "", errors.New("there is no accepted user-database lookup on " + runtime.GOOS)
}

// rowInputLinuxHome looks uid up with `getent passwd <uid>`, run by absolute
// path from rowInputGetent (rowInputGetentRun), and accepts only a passwd
// line for that uid with an absolute home (rowInputParsePasswd).
func rowInputLinuxHome(uid int) (string, error) {
	for _, p := range rowInputGetent {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		out, err := rowInputGetentRun(p, uid)
		if err != nil {
			return "", fmt.Errorf("getent passwd %d failed: %v", uid, err)
		}
		return rowInputParsePasswd(out, uid)
	}
	return "", errors.New("no getent at " + strings.Join(rowInputGetent, " or "))
}

// rowInputGetentTimeout bounds one getent lookup (a hung name service), and
// rowInputGetentCap bounds what it may print; either limit reached fails the
// lookup, so the root is could-not-check. A test shortens the timeout.
var rowInputGetentTimeout = 5 * time.Second

const rowInputGetentCap = 64 << 10

// rowInputCappedBuffer keeps the first rowInputGetentCap bytes written to it
// and records, without blocking the writer, that more arrived.
type rowInputCappedBuffer struct {
	b    bytes.Buffer
	over bool
}

func (c *rowInputCappedBuffer) Write(p []byte) (int, error) {
	if room := rowInputGetentCap - c.b.Len(); len(p) > room {
		c.over = true
		c.b.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return c.b.Write(p)
}

// rowInputGetentRun runs getent at path with a fixed environment, LC_ALL=C
// and nothing else, so no inherited loader, locale or service setting can
// change what it prints, within rowInputGetentTimeout and rowInputGetentCap.
func rowInputGetentRun(path string, uid int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), rowInputGetentTimeout)
	defer cancel()
	cmd := rowInputGetentCommand(ctx, path, "passwd", strconv.Itoa(uid))
	if cmd == nil {
		return nil, errors.New(path + " is not one of the fixed getent paths")
	}
	cmd.Env = []string{"LC_ALL=C"}
	cmd.WaitDelay = time.Second
	var out rowInputCappedBuffer
	cmd.Stdout = &out
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("getent did not finish within %s", rowInputGetentTimeout)
	case out.over:
		return nil, fmt.Errorf("getent printed more than %d bytes", rowInputGetentCap)
	case err != nil:
		return nil, err
	}
	return out.b.Bytes(), nil
}

// rowInputGetentCommand builds the command for one of the fixed getent paths
// in rowInputGetent, each spelled as a literal so the executable is known
// where the command is built; any other path builds nothing. A test replaces
// it to run a fixture getent.
var rowInputGetentCommand = func(ctx context.Context, path string, args ...string) *exec.Cmd {
	switch path {
	case "/usr/bin/getent":
		return exec.CommandContext(ctx, "/usr/bin/getent", args...)
	case "/bin/getent":
		return exec.CommandContext(ctx, "/bin/getent", args...)
	}
	return nil
}

// rowInputParsePasswd accepts exactly one passwd line of seven fields whose
// third is uid and whose sixth, the home, is a non-empty absolute path.
func rowInputParsePasswd(out []byte, uid int) (string, error) {
	line, _ := strings.CutSuffix(string(out), "\n")
	if line == "" || strings.ContainsAny(line, "\n\r") {
		return "", errors.New("getent did not print exactly one line")
	}
	f := strings.Split(line, ":")
	if len(f) != 7 {
		return "", errors.New("getent printed a line that is not seven passwd fields")
	}
	if f[2] != strconv.Itoa(uid) {
		return "", errors.New("getent printed another uid's line")
	}
	if f[5] == "" || !filepath.IsAbs(f[5]) {
		return "", errors.New("getent printed no absolute home")
	}
	return f[5], nil
}

// rowInputEncodes reports whether s survives the map encoder byte for byte:
// written as a JSON string with HTML escaping off, the text between the
// quotes is s. A root that does not survive would reach a row's map value
// re-written, and the literal redaction would miss it.
func rowInputEncodes(s string) bool {
	var b bytes.Buffer
	renc := json.NewEncoder(&b)
	renc.SetEscapeHTML(false)
	if renc.Encode(s) != nil {
		return false
	}
	return b.String() == `"`+s+`"`+"\n"
}

// rowInputPathForms is a path's given form and, when it resolves, its
// resolved form.
func rowInputPathForms(p string) []string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return []string{filepath.Clean(p)}
	}
	forms := []string{abs}
	if real, err := filepath.EvalSymlinks(abs); err == nil && real != abs {
		forms = append(forms, real)
	}
	return forms
}

// admittedInputRoot checks the run's --input-root flag once. It refuses a
// root that does not exist or is not a directory, either form of which is
// the filesystem root, does not survive the map encoder, or equals or
// contains a home directory (HOME when set and the user-database home, each
// in both forms and, on darwin, also spelled through the data volume
// (rowInputHomeForms), by spelling, and the resolved root against each home
// form and each of its ancestors by file identity, refusing a root that
// cannot be read to compare). A user-database home that
// cannot be determined refuses the root as could-not-check: the check never
// falls back to HOME alone. No refusal names the root.
func admittedInputRoot(flag string) rowInputRoot {
	refuse := func(why string) rowInputRoot { return rowInputRoot{refusal: why} }
	given, err := filepath.Abs(flag)
	if err != nil {
		return refuse("the input root cannot be made absolute")
	}
	resolved, err := filepath.EvalSymlinks(given)
	if err != nil {
		return refuse("the input root does not exist")
	}
	if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
		return refuse("the input root is not a directory")
	}
	forms := []string{given, resolved}
	for _, f := range forms {
		if filepath.Dir(f) == f {
			return refuse("the input root is the filesystem root")
		}
	}
	for _, f := range forms {
		if !rowInputEncodes(f) {
			return refuse("the input root holds a character the map encoder does not write as itself (a quote, a backslash, a control character, U+2028, U+2029 or invalid UTF-8)")
		}
	}
	var homes []string
	if h := os.Getenv("HOME"); h != "" {
		homes = append(homes, rowInputHomeForms(h)...)
	}
	db, err := rowInputDBHome()
	if err != nil {
		return rowInputRoot{couldNotCheck: true,
			refusal: "the account's user-database home could not be determined, so the input root cannot be checked against it: " + err.Error()}
	}
	homes = append(homes, rowInputHomeForms(db)...)
	for _, f := range forms {
		for _, h := range homes {
			if _, inside := relWithin(f, h); inside {
				return refuse("the input root is or contains a home directory")
			}
		}
	}
	for _, h := range homes {
		for a := h; ; a = filepath.Dir(a) {
			same, err := rowInputSameFile(resolved, a)
			if err != nil {
				return refuse("the input root could not be read to compare it with a home directory")
			}
			if same {
				return refuse("the input root is the same directory as a home directory or one of its ancestors")
			}
			if filepath.Dir(a) == a {
				break
			}
		}
	}
	return rowInputRoot{given: given, resolved: resolved, homes: homes}
}

// rowInputHomeIdentity returns why the resolved value p is refused when p,
// or a directory between it and the resolved root, the root included, is the
// same file as a home form or one of its ancestors (a home reached by a
// spelling relWithin sees as unrelated, such as a bind mount), or cannot be
// read to compare; else "". p is inside the root (relWithin), so the walk
// ends there.
func rowInputHomeIdentity(p string, root rowInputRoot) string {
	for a := p; ; a = filepath.Dir(a) {
		for _, h := range root.homes {
			for b := h; ; b = filepath.Dir(b) {
				same, err := rowInputSameFile(a, b)
				if err != nil {
					return "its value, or a directory between it and the input root, could not be read to compare it with a home directory"
				}
				if same {
					return "its value, or a directory between it and the input root, is the same directory as a home directory or one of its ancestors"
				}
				if filepath.Dir(b) == b {
					break
				}
			}
		}
		if a == root.resolved || filepath.Dir(a) == a {
			break
		}
	}
	return ""
}

// rowInputDir checks one directory value against the root: not empty, no
// NUL, newline or carriage return, resolving (symbolic links followed) to an
// existing directory inside the resolved root, with no `|` in the resolved
// path, and neither it nor a directory between it and the root, the root
// included, the same file as a home or a home's ancestor, each readable
// (rowInputHomeIdentity). It returns the resolved path
// and its path relative to the root, or why it refuses.
func rowInputDir(value string, root rowInputRoot) (resolved, rel, why string) {
	if value == "" {
		return "", "", "its value is empty"
	}
	if strings.ContainsAny(value, "\x00\n\r") {
		return "", "", "its value holds a NUL, newline or carriage return"
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", "", "its value cannot be made absolute"
	}
	resolved, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", "its value does not resolve to an existing path"
	}
	if strings.ContainsAny(resolved, "\x00\n\r|") {
		return "", "", "its value resolves to a path holding a NUL, newline, carriage return or a | character (which would split a witness table cell)"
	}
	if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
		return "", "", "its value is not a directory"
	}
	rel, inside := relWithin(root.resolved, resolved)
	if !inside {
		return "", "", "its value is not inside the input root"
	}
	if why := rowInputHomeIdentity(resolved, root); why != "" {
		return "", "", why
	}
	return resolved, rel, ""
}

// rowInputOrigin is a value's place in the origin record: the root's
// placeholder and the path below it, as it is.
func rowInputOrigin(rel string) string {
	if rel == "." {
		return rowInputRootPlaceholder
	}
	return rowInputRootPlaceholder + "/" + rel
}

// rowInputMap checks one map value: exactly one JSON object, no duplicate
// key, at most rowInputMapMax entries, each key an alias, each value a
// string that rowInputDir passes. It returns the object re-serialised with
// sorted keys and resolved paths, HTML escaping off, and its origin record.
func rowInputMap(value string, root rowInputRoot) (out, origin, why string) {
	dec := json.NewDecoder(strings.NewReader(value))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return "", "", "its value is not one JSON object"
	}
	entries := map[string]string{}
	for dec.More() {
		tok, err := dec.Token()
		key, isKey := tok.(string)
		if err != nil || !isKey {
			return "", "", "its value is not one JSON object"
		}
		if _, dup := entries[key]; dup {
			return "", "", "its map names one key twice"
		}
		tok, err = dec.Token()
		v, isString := tok.(string)
		if err != nil || !isString {
			return "", "", "its map holds a value that is not a string"
		}
		entries[key] = v
		if len(entries) > rowInputMapMax {
			return "", "", "its map holds more than " + strconv.Itoa(rowInputMapMax) + " entries"
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return "", "", "its value is not one JSON object"
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", "", "its value is not one JSON object"
	}
	resolved := map[string]string{}
	var origins []string
	for _, k := range slices.Sorted(maps.Keys(entries)) {
		if !rowInputAliasRe.MatchString(k) {
			return "", "", "its map holds a key that is not a lower-case alias (`[a-z][a-z0-9-]{0,15}`)"
		}
		real, rel, bad := rowInputDir(entries[k], root)
		if bad != "" {
			return "", "", "an entry of its map refuses: " + bad
		}
		resolved[k] = real
		origins = append(origins, k+":"+rowInputOrigin(rel))
	}
	var b bytes.Buffer
	menc := json.NewEncoder(&b)
	menc.SetEscapeHTML(false)
	if err := menc.Encode(resolved); err != nil {
		return "", "", "its map cannot be re-serialised"
	}
	return strings.TrimSuffix(b.String(), "\n"), "{" + strings.Join(origins, ",") + "}", ""
}

// rowPathInputs is what admittedRowPathInputs admits for one row: the
// add-back, its origin record and the root's redaction pairs; or the names
// the run has no value for; or a refusal.
type rowPathInputs struct {
	env, origins, pairs, unset []string
	refusal                    string
	couldNotCheck              bool
}

// admittedRowPathInputs checks one row's path-input declarations against
// the run's inherited environment and its checked root (nil when the run
// names no --input-root). One refusal refuses every path input of the row.
func admittedRowPathInputs(decls []rowPathDecl, inherited []string, root *rowInputRoot) rowPathInputs {
	refuse := func(name, why string) rowPathInputs {
		return rowPathInputs{refusal: "the row's host tag declares " + name + ", which this run refuses: " + why}
	}
	var seen, unset []string
	values := map[string]string{}
	for _, d := range decls {
		if why := rowInputNameRefusal(d.name); why != "" {
			return refuse(d.name, why)
		}
		if d.kind != rowInputKindDir && d.kind != rowInputKindMap {
			return refuse(d.name, "it is declared without the kind `dir` or `map`")
		}
		if slices.Contains(seen, d.name) {
			return refuse(d.name, "it is declared twice")
		}
		seen = append(seen, d.name)
		var found []string
		for _, kv := range inherited {
			if k, v, _ := strings.Cut(kv, "="); k == d.name {
				found = append(found, v)
			}
		}
		switch len(found) {
		case 0:
			unset = append(unset, d.name)
		case 1:
			values[d.name] = found[0]
		default:
			return refuse(d.name, "the inherited environment carries it more than once")
		}
	}
	if len(unset) > 0 {
		return rowPathInputs{unset: unset}
	}
	if len(decls) == 0 {
		return rowPathInputs{}
	}
	if root == nil {
		return refuse(decls[0].name, "the run names no --input-root")
	}
	if root.refusal != "" {
		p := refuse(decls[0].name, root.refusal)
		p.couldNotCheck = root.couldNotCheck
		return p
	}
	var in rowPathInputs
	for _, d := range decls {
		if d.kind == rowInputKindDir {
			real, rel, why := rowInputDir(values[d.name], *root)
			if why != "" {
				return refuse(d.name, why)
			}
			in.env = append(in.env, d.name+"="+real)
			in.origins = append(in.origins, d.name+"="+rowInputKindDir+":"+rowInputOrigin(rel))
			continue
		}
		out, origin, why := rowInputMap(values[d.name], *root)
		if why != "" {
			return refuse(d.name, why)
		}
		in.env = append(in.env, d.name+"="+out)
		in.origins = append(in.origins, d.name+"="+rowInputKindMap+":"+origin)
	}
	// Both forms of the root, each written as the placeholder; withPaths
	// orders them longest first. A form shorter than the redaction floor
	// cannot be redacted literally.
	for _, f := range []string{root.given, root.resolved} {
		if slices.Contains(in.pairs, f) {
			continue
		}
		if len(f) < rowRedactMinLen {
			return rowPathInputs{couldNotCheck: true, refusal: "the input root is shorter than " + strconv.Itoa(rowRedactMinLen) + " bytes, so the row's redaction set cannot be built"}
		}
		in.pairs = append(in.pairs, f, rowInputRootPlaceholder)
	}
	return in
}

// withPaths returns in with a row's admitted path inputs added: their
// values in the add-back, their origin lines after the declared names', and
// the root's two forms in the redaction set, the whole set rebuilt longest
// value first.
func (in rowDeclaredInputs) withPaths(p rowPathInputs) rowDeclaredInputs {
	if len(p.env) == 0 {
		return in
	}
	in.env = append(slices.Clone(in.env), p.env...)
	in.origins = append(slices.Clone(in.origins), p.origins...)
	pairs := append(slices.Clone(in.pairs), p.pairs...)
	order := make([]int, len(pairs)/2)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return len(pairs[2*b]) - len(pairs[2*a]) })
	in.pairs = nil
	for _, i := range order {
		in.pairs = append(in.pairs, pairs[2*i], pairs[2*i+1])
	}
	in.redact = strings.NewReplacer(in.pairs...)
	return in
}
