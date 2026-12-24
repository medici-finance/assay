package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type recording struct {
	cfg    Config
	rec    Record
	clean  *cleaner
	proxy  *Proxy
	bundle string
	top    string // the checkout
}

var caFiles = []string{"/etc/ssl/certs/ca-certificates.crt", "/etc/pki/tls/certs/ca-bundle.crt", "/etc/ssl/ca-bundle.pem", "/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem", "/etc/ssl/cert.pem"}

// prepare looks at the caller's situation without changing it. An error means that this run goes unrecorded.
func prepare(cfg Config, name string) (*recording, error) {
	k, err := readSalt()
	if err != nil {
		return nil, errors.New("the store is damaged; install again")
	}
	cfg.owners = &[]string{}
	for _, n := range cfg.Repos {
		o, _, _ := strings.Cut(n, "/")
		*cfg.owners = append(*cfg.owners, o)
	}
	r := &recording{cfg: cfg, clean: &cleaner{salt: k, cfg: cfg}}
	r.rec = Record{ID: newID(name), Tool: name, Args: append([]string{}, os.Args[1:]...), Env: map[string]string{}, Home: map[string]string{}, Source: "real", Clock: time.Now().Unix()}
	for _, kv := range os.Environ() {
		n, v, _ := strings.Cut(kv, "=")
		if secretName(n) {
			r.clean.learnFrom(v)
			if (n == "GH_TOKEN" || n == "GITHUB_TOKEN") && v != "" {
				r.rec.Env[n] = "$LAB_TOKEN"
			}
			continue
		}
		if savedKey(n) || n == "CLAUDE_PROJECT_DIR" {
			r.rec.Env[n] = v
		} else if ours.MatchString(n) && !strings.HasPrefix(n, "ASSAY_RECORD_") {
			r.rec.Live.Omitted++
		}
		r.clean.others(n+"="+v, cfg.Repos)
	}
	for i, a := range os.Args[1:] {
		f, v, ok := strings.Cut(a, "=")
		if !strings.HasPrefix(a, "-") || !secretName(strings.TrimLeft(f, "-")) {
			continue
		}
		if !ok && i+2 < len(os.Args) {
			v = os.Args[i+2]
		}
		r.clean.learnFrom(v)
	}
	r.home()
	where := make(chan error, 1)
	go func() { where <- r.checkout() }()
	roots, err := network(cfg)
	if at := <-where; at != nil {
		return nil, at
	}
	if err != nil {
		return nil, err
	}
	ca, err := os.ReadFile(roots)
	if err != nil {
		return nil, errors.New("no certificate file")
	}
	if r.proxy, err = newProxy(cfg, r.clean); err != nil {
		return nil, errors.New("no proxy")
	}
	r.bundle = filepath.Join(store(), "tmp", r.rec.ID+".pem") // public certificates only
	if err := os.WriteFile(r.bundle, append(append(ca, '\n'), r.proxy.pem()...), 0o600); err != nil {
		return nil, errors.New("no certificate copy")
	}
	return r, nil
}

// network finds the caller's certificate file, and refuses any setup in which the recorder would change how the command connects.
func network(cfg Config) (string, error) {
	roots := os.Getenv("SSL_CERT_FILE")
	for _, n := range []string{"CURL_CA_BUNDLE", "GIT_SSL_CAINFO"} {
		if v := os.Getenv(n); v != "" && v != roots {
			return "", errors.New("the certificate settings differ between programs")
		}
	}
	for _, n := range []string{"ALL_PROXY", "all_proxy", "SSL_CERT_DIR", "GIT_SSL_NO_VERIFY", "GIT_SSL_CAPATH", "GIT_SSL_CERT", "GIT_PROXY_SSL_CAINFO"} {
		if os.Getenv(n) != "" {
			return "", errors.New("a network setting the recorder does not support")
		}
	}
	for _, n := range []string{"HTTPS_PROXY", "https_proxy"} {
		if v := os.Getenv(n); v != "" && !strings.HasPrefix(v, "http://") {
			return "", errors.New("a network setting the recorder does not support")
		}
	}
	if a, b := os.Getenv("HTTPS_PROXY"), os.Getenv("https_proxy"); a != "" && b != "" && a != b {
		return "", errors.New("two different proxies")
	}
	for _, n := range []string{"NO_PROXY", "no_proxy"} {
		for _, h := range strings.Split(os.Getenv(n), ",") {
			h = strings.ToLower(strings.TrimSpace(h))
			all := h == "*"
			h = strings.TrimPrefix(strings.TrimPrefix(h, "*"), ".")
			if all || h != "" && slices.ContainsFunc(cfg.Hosts, func(f string) bool { return f == h || strings.HasSuffix(f, "."+h) }) {
				return "", errors.New("the forge is exempt from the proxy")
			}
		}
	}
	out, _ := exec.Command("git", "config", "--get-regexp", `^http\..*(proxy|sslca|sslverify|sslcert|extraheader)|^core\.sshcommand$|^url\.`).Output()
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		k, v, _ := strings.Cut(l, " ")
		same := strings.HasSuffix(k, "sslcainfo") && v == roots || strings.HasSuffix(k, "proxy") && v == os.Getenv("HTTPS_PROXY")
		web := strings.HasPrefix(k, "url.https://") && !strings.Contains(k, "@") // git over https in place of ssh, and no password in it
		if k == "" || k == "http.proxyauthmethod" || web || same && v != "" {
			continue
		}
		return "", errors.New("git has network settings of its own")
	}
	if roots != "" {
		return roots, nil
	}
	for _, f := range caFiles {
		if _, err := os.Stat(f); err == nil {
			return f, nil
		}
	}
	return "", errors.New("no certificate file")
}

// Only these settings are saved. Everything else in the settings directory is counted, and searched for secrets to remove.
var (
	savedFile = regexp.MustCompile(`^(roster\.env|apps\.env|deskkube\.env|audit\.jsonl|config-echo\.state|DISABLED|STOP[A-Za-z0-9._-]*|claims/[^/]+|roster/[^/]+\.json|[a-z0-9-]+-token-[0-9]+(\.(perms|owner|expires|lock))?|[a-z0-9-]+-app-install-[A-Za-z0-9_-]+)$`)
	sidecar   = regexp.MustCompile(`\.(perms|owner|expires|lock)$|-app-install-`) // what is noted beside a cached token, none of it secret
	ours      = regexp.MustCompile(`^(ASSAY|DESK|WRITEGUARD)_`)
	fieldRE   = regexp.MustCompile(`"([^"]+)"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	repoField = regexp.MustCompile(`"[A-Za-z_]*[rR]epo[A-Za-z_]*"\s*:\s*"([^"]*/[^"]*)"`)
)

// savedKeys are the settings that steer a command and hold neither names of people nor withheld ones.
var savedKeys = strings.Fields(`ALLOWED_REPOS ALLOW_CLUSTER AUTHORIZED_AUTHORS AUTOAPPROVE_AREAS AUTOAPPROVE_DAILY_CAP AUTOAPPROVE_EJECT_LINE
	AUTOAPPROVE_FPY_FLOOR AUTOAPPROVE_SIGNOFF_THREAD BLESS_LOGIN CELL CELL_ROLE CHANNEL_DRIFT_TARGET CLAIM_DIR CLAIM_SINGLE_HOST CLAIM_STORE COCKPIT
	CONFIG_ECHO CONTRIBUTOR_LEDGER CRITICAL_STAMP_AUTHORITIES DELIVERY_BASE_SHA DELIVERY_SHA DESK DESKBOARD DESKFILE_NEW_RATE DESKFILE_NEW_WINDOW
	DETERMINISTIC_GATE_PATTERNS GO_CACHE_POLICY HARNESS HOME_REPO INVOCATION_CALLER INVOCATION_ID ISSUE_LOOP_PUBKEY MAINTENANCE_ENTRY_LIMIT
	MONITOR_MAX_REPOS_PER_CYCLE MONITOR_PACE_SECONDS OPERATOR_GENERATION PERF_AGENT_ID PERF_PARENT_AGENT_ID PERF_PARENT_INVOCATION_ID PERF_PROFILE
	PERF_ROLE PERF_SESSION_ID PERF_WORK PREPARATION PROFILE_DIGEST RECEIPT_DIGEST RELEASE_REPO REPAIR_ADMISSION REPO_FORGES
	REVIEWER_VENDOR RISK_PATH_TRIGGERS_EXTRA ROSTER_SCHEMA SCAN_REPOS SCRATCH_CELL SCRATCH_ID SCRATCH_ROOT SIBLING_MERGE SOURCE_REVISION SOURCE_ROOT
	STAMP_TRUSTED_LOGINS STATUSGEN STREAM_CAP TELEMETRY TICK TICK_DEADLINE TRUSTED_BOT_SLUGS TRUSTED_LOGINS USAGE_DIR
	VERIFIER_PREMERGE_REPOS VERIFIER_PUBKEY VERIFIER_VENDOR WORKSPACE`)

var deskKeys = strings.Fields(`DESK_CELL DESK_CHECKOUTS DESK_DECIDE_DISABLED DESK_HOTFIX_FALLBACK DESK_LOOP DESK_MIN_FREE_BYTES DESK_MODEL_DEFAULT
	DESK_MODEL_FLOOR_OVERRIDE DESK_MODEL_OVERRIDE DESK_ROLE DESK_ROOTS DESK_SESSION DESK_TOOLS_BIN DESK_TOOLS_DISABLED DESK_TOOLS_HOTFIX DESK_TRACE
	WRITEGUARD_SHARED_OK WRITEGUARD_SHARED_OK_FILE WRITEGUARD_SHARED_OK_TTL`)

func savedKey(k string) bool {
	a, ok := strings.CutPrefix(k, "ASSAY_")
	return ok && slices.Contains(savedKeys, a) || slices.Contains(deskKeys, k) || strings.HasSuffix(k, "APP_ID") || strings.HasSuffix(k, "INSTALLATION_ID")
}

func (r *recording) home() {
	h, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dirs := []string{filepath.Join(h, ".config/assay")}
	if d := os.Getenv("ASSAY_CONFIG_HOME"); d != "" {
		if s, ok := strings.CutPrefix(d, "~/"); ok {
			d = filepath.Join(h, s)
		}
		dirs = append([]string{d}, dirs...)
	}
	delete(r.rec.Env, "ASSAY_CONFIG_HOME") // its files are laid down in the default place
	for _, root := range dirs {
		if p, err := filepath.EvalSymlinks(root); err == nil {
			root = p
		}
		filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			r.setting(p, filepath.ToSlash(rel))
			return nil
		})
	}
	r.clean.paths = append(r.clean.paths, h, "/w/home")
}

func (r *recording) setting(p, rel string) {
	keep := savedFile.MatchString(rel)
	if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() || strings.HasPrefix(rel, "perf") {
		return
	} else if fi.Size() > 1<<20 {
		r.rec.Live.Omitted++
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	s, ext := string(b), strings.ToLower(filepath.Ext(p))
	token := tokenRE.Match(b) && !pemRE.Match(b)
	if side := sidecar.MatchString(rel); side {
		// A cached token's owner, or the owner in the file's name, says which organisation it is for.
		of := strings.ToLower(s[strings.LastIndexByte(strings.TrimSpace(s), ' ')+1:])
		of = strings.TrimSpace(of)
		if _, o, ok := strings.Cut(rel, "-app-install-"); ok {
			of = strings.ToLower(o)
		}
		keep = keep && !token && len(s) < 4096 && (!strings.HasSuffix(rel, ".owner") && !strings.Contains(rel, "-app-install-") ||
			slices.ContainsFunc(r.cfg.Repos, func(n string) bool { return strings.HasPrefix(n, of+"/") }))
	} else if secretName(rel) || slices.Contains([]string{".pem", ".key", ".p12", ".jwt", ".age"}, ext) || pemRE.Match(b) || token {
		r.clean.learnFile(s)
		keep = keep && token
	} else {
		r.clean.learnFields(s)
	}
	if ext == ".env" {
		r.clean.others(s, r.cfg.Repos)
		s = strings.Join(slices.DeleteFunc(strings.SplitAfter(s, "\n"), func(l string) bool {
			k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "export "), "=")
			if !ok || secretName(k) {
				return true
			}
			if savedKey(k) {
				return false
			}
			if v = strings.Trim(strings.TrimSpace(v), `"'`); len(v) >= 16 && !strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "~") {
				r.clean.learn(v) // not a setting we know, so it is treated as a secret
			}
			return true
		}), "")
	}
	switch {
	case !keep:
	case rel == "DISABLED" || strings.HasPrefix(rel, "STOP"):
		s = "stopped\n" // that it is there counts; the words are somebody's own
	case strings.HasPrefix(rel, "claims/"):
		n := strings.NewReplacer("/", "_", "#", "_", "-", "_")
		keep = r.clean.only(rel+" "+s) && slices.ContainsFunc(r.cfg.Repos, func(o string) bool {
			return strings.Contains(n.Replace(strings.ToLower(rel)), n.Replace(o))
		})
	case ext == ".jsonl":
		s = strings.Join(slices.DeleteFunc(strings.SplitAfter(r.quiet(s), "\n"), func(l string) bool {
			var e struct{ Repo string }
			return json.Unmarshal([]byte(l), &e) != nil || !slices.Contains(r.cfg.Repos, strings.ToLower(e.Repo)) || !r.clean.only(l)
		}), "")
	case ext == ".json":
		keep = r.clean.only(s)
	}
	name := ".config/assay/" + rel
	if keep && utf8.ValidString(s) && r.rec.Home[name] == "" {
		r.rec.Home[name] = s
		return
	}
	r.rec.Live.Omitted++
}

var detailRE = regexp.MustCompile(`"detail":"((?:[^"\\]|\\.)*)"`)

// quiet empties the remarks of a log that may name something other than a listed repository.
func (r *recording) quiet(s string) string {
	return detailRE.ReplaceAllStringFunc(s, func(m string) string {
		l := strings.ToLower(m)
		for _, n := range r.cfg.Repos {
			for _, h := range r.cfg.Hosts {
				l = strings.ReplaceAll(l, "https://"+h+"/"+n+"/pull/", "")
				l = strings.ReplaceAll(l, "https://"+h+"/"+n+"/issues/", "")
			}
			l = strings.ReplaceAll(l, n, "")
		}
		if strings.Contains(l, "/") {
			return `"detail":""`
		}
		return m
	})
}

// checkout notes which commit the command ran at. Local changes are never saved, only the fact that there were some.
func (r *recording) checkout() error {
	dir, err := os.Getwd()
	if err != nil {
		return errors.New("no working directory")
	}
	r.rec.Dir = "home"
	top, head, err := r.listed(dir)
	if err != nil {
		return err
	}
	for _, d := range r.places() {
		if d == dir {
			continue
		}
		if _, _, err := r.listed(d); err != nil {
			return err
		}
	}
	if top == "" {
		return nil
	}
	if r.rec.Commit = head; head == "" {
		return errors.New("the checkout has no commit")
	}
	r.top = top
	st, err := git(top, "status", "--porcelain")
	r.rec.Live.Dirty = err != nil || st != ""
	rel, err := filepath.Rel(top, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = "."
	}
	r.rec.Dir = filepath.ToSlash(filepath.Join("assay", rel))
	r.clean.paths = append([]string{top, "/w/assay"}, r.clean.paths...)
	return nil
}

func git(dir string, args ...string) (string, error) {
	c := exec.Command("git", append([]string{"-c", "core.fsmonitor=false", "-C", dir}, args...)...)
	c.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	b, err := c.Output()
	return strings.TrimSpace(string(b)), err
}

// listed gives the top of the checkout that holds dir and its commit, or nothing when there is no checkout. One that is not of a listed
// repository, or that cannot be read, stops the recording.
func (r *recording) listed(dir string) (top, head string, err error) {
	out, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil || out == "" {
		var x *exec.ExitError
		if errors.As(err, &x) && strings.Contains(string(x.Stderr), "not a git repository (or any") {
			return "", "", nil
		}
		return "", "", errors.New("a checkout that cannot be read")
	}
	top = out
	head, _ = git(top, "rev-parse", "--verify", "-q", "HEAD")
	remote, err := git(top, "config", "--get", "remote.origin.url")
	if err != nil {
		return "", "", errors.New("the checkout has no origin")
	}
	remote = strings.TrimSuffix(strings.ToLower(remote), ".git")
	if !slices.ContainsFunc(r.cfg.Repos, func(n string) bool { return strings.HasSuffix(remote, "/"+n) || strings.HasSuffix(remote, ":"+n) }) {
		return "", "", errors.New("a checkout of a repository not on the list")
	}
	return top, head, nil
}

// places are the other directories the command was pointed at.
func (r *recording) places() (out []string) {
	add := func(s string) {
		if fi, err := os.Stat(s); err == nil && fi.IsDir() && s != "" {
			out = append(out, s)
		}
	}
	add(os.Getenv("CLAUDE_PROJECT_DIR"))
	for _, a := range os.Args[1:] {
		if _, v, ok := strings.Cut(a, "="); ok && strings.HasPrefix(a, "-") {
			a = v
		}
		if strings.ContainsAny(a, "/.") {
			add(a)
		}
	}
	return out
}

var (
	numbered = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])([A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9_.-]+)[#!]\d+`)
	plainRE  = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9_.-]*[A-Za-z0-9_-])`)
	forgeRE  = regexp.MustCompile(`^(www|api|raw|codeload|uploads|gist)\.github\.com$|^(raw|gist)\.githubusercontent\.com$`)
	unescape = strings.NewReplacer(`\/`, "/", "%2F", "/", "%2f", "/", "%3A", ":", "%3a", ":", "%23", "#", "%40", "@")
	addrRE   = regexp.MustCompile(`([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)(?::\d+/|[:/]+)(?:repos/)?([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
	slashed  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9_.-]+$`)
	notRepo  = regexp.MustCompile(`(?i)branch|base|head|ref|path|file|dir|label|prefix|model|title|body|scope|stream|brief|glob|area`)
)

// Pages of a forge that are not repositories.
var pages = []string{"apps", "users", "orgs", "organizations", "settings", "app", "marketplace", "enterprises", "search", "sponsors", "advisories", "repositories", "user", "api", "licenses", "gists", "teams", "codes_of_conduct", "notifications", "installation", "in", "u"}

func (c Config) other(n string) bool {
	return !slices.Contains(c.Repos, strings.ToLower(strings.TrimSuffix(n, ".git")))
}

// refs gives every repository not on the list that a text names: by address, by number, or plainly when its owner is known from the list or
// the settings.
func (c Config) refs(s string) (out []string) {
	s = unescape.Replace(s)
	if c.owners != nil {
		for _, m := range plainRE.FindAllStringSubmatch(s, -1) {
			if n := m[1] + "/" + m[2]; slices.Contains(*c.owners, strings.ToLower(m[1])) && c.other(n) {
				out = append(out, n)
			}
		}
	}
	for _, m := range numbered.FindAllStringSubmatch(s, -1) {
		if c.other(m[1]) {
			out = append(out, m[1])
		}
	}
	for _, m := range addrRE.FindAllStringSubmatch(s, -1) {
		h, n := strings.ToLower(m[1]), strings.TrimRight(m[2], ".")
		first, _, _ := strings.Cut(strings.ToLower(n), "/")
		if (slices.Contains(c.Hosts, h) || forgeRE.MatchString(h)) && !slices.Contains(pages, first) && c.other(n) {
			out = append(out, n)
		}
	}
	return out
}

// only reports whether a text names no repository but the listed ones.
func (c *cleaner) only(s string) bool {
	return !c.named(s) && len(c.cfg.refs(s)) == 0 &&
		!slices.ContainsFunc(repoField.FindAllStringSubmatch(s, -1), func(m []string) bool { return c.cfg.other(m[1]) })
}

// foreign looks for repositories not on the list in the call itself. A word like a/b counts as one unless it is a file, or belongs to an
// option that takes something else.
func (r *recording) foreign(stdin string) string {
	const why = "the call named a repository not on the list"
	word := func(flag, v string) bool {
		v, _, _ = strings.Cut(v, ":")
		if !slashed.MatchString(v) || !r.cfg.other(v) || notRepo.MatchString(flag) {
			return false
		}
		_, err := os.Stat(v)
		return err != nil
	}
	args := os.Args[1:]
	for i, a := range args {
		flag, v, eq := strings.Cut(a, "=")
		if !eq || !strings.HasPrefix(a, "-") {
			flag, v = "", a
			if i > 0 && strings.HasPrefix(args[i-1], "-") && !strings.Contains(args[i-1], "=") {
				flag = args[i-1]
			}
		}
		if word(flag, v) {
			return why
		}
	}
	all := append(slices.Clone(args), stdin)
	for _, kv := range os.Environ() {
		n, v, _ := strings.Cut(kv, "=")
		if !ours.MatchString(n) || strings.Contains(n, "REPO") || strings.Contains(n, "ROOTS") || strings.Contains(n, "CHECKOUTS") {
			continue // lists of repositories are given made-up names instead
		}
		if word(n, v) {
			return why
		}
		all = append(all, v)
	}
	if slices.ContainsFunc(all, func(s string) bool { return !r.clean.only(s) }) {
		return why
	}
	var hook struct{ Cwd string }
	if json.Unmarshal([]byte(stdin), &hook) == nil && hook.Cwd != "" {
		if _, _, err := r.listed(hook.Cwd); err != nil {
			return err.Error()
		}
	}
	return ""
}
