package kit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Roster keys that code outside the parser names.
const (
	EnvBlessLogin              = "ASSAY_BLESS_LOGIN"
	EnvTrustedLogins           = "ASSAY_TRUSTED_LOGINS"
	EnvAssertedHumans          = "ASSAY_ASSERTED_HUMANS"
	EnvStampTrustedLogins      = "ASSAY_STAMP_TRUSTED_LOGINS"
	EnvTrustedBotSlugs         = "ASSAY_TRUSTED_BOT_SLUGS"
	EnvAllowedRepos            = "ASSAY_ALLOWED_REPOS"
	EnvScanRepos               = "ASSAY_SCAN_REPOS"
	EnvHumanLoginMap           = "ASSAY_HUMAN_LOGIN_MAP"
	EnvOSUserLoginMap          = "ASSAY_OS_USER_LOGIN_MAP"
	EnvRiskPathTriggersExtra   = "ASSAY_RISK_PATH_TRIGGERS_EXTRA"
	EnvRiskCallout             = "ASSAY_RISK_CALLOUT"
	EnvRepoAliases             = "ASSAY_REPO_ALIASES"
	EnvRepoForges              = "ASSAY_REPO_FORGES"
	EnvReleaseRepo             = "ASSAY_RELEASE_REPO"
	EnvHomeRepo                = "ASSAY_HOME_REPO"
	EnvWriteguardCallout       = "ASSAY_WRITEGUARD_CALLOUT"
	EnvOutboundCallout         = "ASSAY_OUTBOUND_CALLOUT"
	EnvOutboundCalloutRequired = "ASSAY_OUTBOUND_CALLOUT_REQUIRED"
	EnvOutboundCalloutTimeout  = "ASSAY_OUTBOUND_CALLOUT_TIMEOUT"
	EnvContributorLedger       = "ASSAY_CONTRIBUTOR_LEDGER"
	EnvRosterSchema            = "ASSAY_ROSTER_SCHEMA"
	EnvGitLabSessionEmails     = "ASSAY_GITLAB_SESSION_EMAILS"
	EnvGitLabRoleEmails        = "ASSAY_GITLAB_ROLE_EMAILS"
	EnvRunCredentials          = "ASSAY_RUN_CREDENTIALS"
	EnvVerifierPremergeRepos   = "ASSAY_VERIFIER_PREMERGE_REPOS"
	EnvWithheldIdentifiers     = "ASSAY_WITHHELD_IDENTIFIERS"
	EnvUsageDir                = "ASSAY_USAGE_DIR"
	EnvClaimStore              = "ASSAY_CLAIM_STORE"
	EnvClaimDir                = "ASSAY_CLAIM_DIR"
	EnvClaimSingleHost         = "ASSAY_CLAIM_SINGLE_HOST"
	EnvAutoApproveAreas        = "ASSAY_AUTOAPPROVE_AREAS"
	EnvAutoApproveEjectLine    = "ASSAY_AUTOAPPROVE_EJECT_LINE"
	EnvAutoApproveFPYFloor     = "ASSAY_AUTOAPPROVE_FPY_FLOOR"
	EnvAutoApproveDailyCap     = "ASSAY_AUTOAPPROVE_DAILY_CAP"
	EnvAutoApproveSignOff      = "ASSAY_AUTOAPPROVE_SIGNOFF_THREAD"
)

// environmentKeys are the only keys read from the environment (CI and read-only tools).
var environmentKeys = []string{
	EnvBlessLogin, EnvTrustedLogins, EnvTrustedBotSlugs, EnvAllowedRepos, EnvHumanLoginMap, EnvOSUserLoginMap,
	EnvRiskPathTriggersExtra, EnvRiskCallout, EnvRepoAliases, EnvRepoForges, EnvReleaseRepo, EnvWriteguardCallout,
	EnvOutboundCallout, EnvOutboundCalloutRequired, EnvOutboundCalloutTimeout, EnvContributorLedger, EnvRosterSchema,
	EnvStampTrustedLogins, EnvClaimStore, EnvClaimDir, EnvClaimSingleHost, EnvUsageDir, EnvAssertedHumans,
}

// knownRosterKeys are accepted in the roster file; the ones listed here by name are read by other packages.
var knownRosterKeys = append([]string{
	EnvScanRepos, EnvHomeRepo, EnvGitLabSessionEmails, EnvGitLabRoleEmails, EnvRunCredentials, EnvVerifierPremergeRepos,
	EnvWithheldIdentifiers, EnvAutoApproveAreas, EnvAutoApproveEjectLine, EnvAutoApproveFPYFloor, EnvAutoApproveDailyCap,
	EnvAutoApproveSignOff, "ASSAY_ALLOW_CLUSTER", "ASSAY_AUTHORIZED_AUTHORS", "ASSAY_CHANNEL_DRIFT_TARGET",
	"ASSAY_CRITICAL_STAMP_AUTHORITIES", "ASSAY_DETERMINISTIC_GATE_PATTERNS", "ASSAY_FORMER_HUMAN_LOGIN_MAP",
	"ASSAY_GITLAB_DISPLAY_NAMES", "ASSAY_REVIEWER_VENDOR", "ASSAY_STREAM_CAP", "ASSAY_SWEEP_WITHHELD_STREAMS",
	"ASSAY_VERIFIER_VENDOR",
}, environmentKeys...)

// ToolClass decides where a tool may read its roster from.
type ToolClass int

const (
	ClassWrite    ToolClass = iota // the owner-only file, never the environment
	ClassCI                        // the environment only
	ClassReadOnly                  // the environment, then the file
)

func (c ToolClass) String() string { return [...]string{"write", "ci", "read-only"}[c] }

type ForgeKind string

const (
	ForgeGitHub ForgeKind = "github"
	ForgeGitLab ForgeKind = "gitlab"
)

type Visibility int

const (
	VisibilityUnknown Visibility = iota
	VisibilityPublic
	VisibilityPrivate
	VisibilityInternal
)

var visibilityNames = []string{"unknown", "public", "private", "internal"}

func (v Visibility) String() string { return visibilityNames[v] }

func ParseVisibility(s string) Visibility {
	return Visibility(max(slices.Index(visibilityNames, s), 0))
}

type RepoPolicy struct {
	CIRequired bool
	Visibility Visibility
}

type RepoAlias struct{ Short, Product string }

type Identity struct {
	Login string
	ID    int64
}

// Config is the parsed roster. With any Problem nothing in it applies.
type Config struct {
	Class  ToolClass
	Source string

	Bless          Identity
	Humans         map[string]int64 // trusted human login → pinned id, 0 when unpinned
	StampLogins    map[string]int64 // trusted humans who may also stamp
	Bots           map[string]int64 // GitHub App slug → id
	BotIdents      map[string]BotIdentity
	RoleBots       map[string]string // desk role → slug
	Logins         map[string]bool   // every trusted login in every form a forge renders it
	AssertedHumans map[string]int64  // humans whose login looks like a bot's
	AssertionUses  map[string][]string

	Repos        map[string]RepoPolicy
	RepoPatterns []string // owners admitted by owner/*
	ScanRepos    []string
	HumanLogins  map[string]string
	OSUserLogins map[string]string
	RiskExtra    []string
	RepoAliases  map[string]RepoAlias
	RepoForges   map[string]string
	ReleaseRepo  string
	HomeRepo     string

	RunCredentials map[string]RunCredential
	PremergeRepos  map[string]bool

	RiskCallout, WriteguardCallout, OutboundCallout string

	OutboundCalloutRequired        bool
	OutboundCalloutRequiredInvalid bool
	OutboundCalloutTimeout         time.Duration
	OutboundCalloutProblem         string

	ContributorLedgerPath   string
	WithheldIdentifiers     []string
	GitLabSessionEmails     []string
	GitLabRoleEmails        map[string]string
	GitLabRoleEmailsProblem string
	AutoLaneRaw             map[string]string
	UsageDir                string

	UnknownKeys []string
	Invalid     map[string]string // component input name → why it was refused; only those components go inactive
	Problems    []string
	Dropped     []string
	Notices     []string
}

func (c Config) Configured() bool {
	return len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0
}

var config struct {
	sync.Mutex
	class  ToolClass
	loaded bool
	value  Config
}

func InCI() bool { return lower(os.Getenv("GITHUB_ACTIONS")) == "true" }

func ClassForTool(ciEligible bool) ToolClass {
	if ciEligible && InCI() {
		return ClassCI
	}
	return ClassWrite
}

func SetToolClass(c ToolClass) {
	config.Lock()
	defer config.Unlock()
	config.class, config.loaded = c, false
}

func ReloadConfig() {
	config.Lock()
	defer config.Unlock()
	config.loaded = false
}

// EffectiveConfig is the roster of this process, read once.
func EffectiveConfig() Config {
	config.Lock()
	defer config.Unlock()
	if !config.loaded {
		config.value, config.loaded = LoadConfig(config.class), true
	}
	return config.value
}

func LoadConfig(class ToolClass) Config {
	vals, source, problem := readRoster(class)
	cfg := parseConfig(class, source, vals)
	if problem != "" {
		problems := append([]string{problem}, cfg.Problems...)
		return Config{Class: class, Source: source, Problems: problems, Dropped: droppedKeys(vals, problems)}
	}
	return cfg
}

func readRoster(class ToolClass) (vals map[string]string, source, problem string) {
	env := map[string]string{}
	if class != ClassWrite {
		for _, k := range environmentKeys {
			if v := strings.TrimSpace(os.Getenv(k)); v != "" {
				env[k] = v
			}
		}
	}
	if class == ClassCI {
		return env, "environment (repository/organization Actions variables)", ""
	}
	path := ConfigHomePath()
	file, err := ReadRosterFile()
	switch {
	case errors.Is(err, ErrCellIdentityHome):
		return nil, "config file " + path + " (refused)", err.Error()
	case class == ClassReadOnly && errors.Is(err, fs.ErrNotExist):
		return env, "environment", ""
	case class == ClassReadOnly && err != nil:
		return env, "environment (config file unusable: " + err.Error() + ")", ""
	case class == ClassReadOnly:
		for k, v := range file {
			if _, ok := env[k]; !ok {
				env[k] = v
			}
		}
		return env, "environment, then " + path, ""
	case errors.Is(err, fs.ErrNotExist):
		return nil, "config file " + path + " (absent)", fmt.Sprintf(
			"no roster configured: %s does not exist. Write-class tools read the roster "+
				"ONLY from this file — the environment is deliberately not consulted, so "+
				"exporting %s has no effect. Create it with 0600 permissions.", path, EnvTrustedLogins)
	case err != nil:
		return nil, "config file " + path + " (unusable)", fmt.Sprintf("refusing to load the roster from %s: %v", path, err)
	}
	return file, "config file " + path, ""
}

// ConfigHomePath is the roster file. It ignores ASSAY_CONFIG_HOME: a caller's environment never picks who is trusted.
func ConfigHomePath() string { return ExpandHome("~/.config/assay/roster.env") }

// ReadRosterFile reads the raw roster values, refusing a file or directory others could write.
func ReadRosterFile() (map[string]string, error) {
	path := ConfigHomePath()
	if err := CheckCellIdentityHome(); err != nil {
		return nil, err
	}
	for _, p := range []string{filepath.Dir(path), path} {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if p != path && !fi.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", p)
		}
		if err := checkFileOwner(p, fi); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(path)
	return ParseKeyValues(string(data)), err
}

func checkFileOwner(path string, fi os.FileInfo) error {
	if mode := fi.Mode().Perm(); mode&0o022 != 0 {
		kind, fix := "file", "0600"
		if fi.IsDir() {
			kind, fix = "directory", "0700"
		}
		return fmt.Errorf("roster config %s %s is group- or world-writable (mode %04o): "+
			"anything that can write it can name the accounts this tool trusts. Fix with `chmod %s %s`",
			kind, path, mode, fix, path)
	}
	owner := fi.Sys().(*syscall.Stat_t).Uid
	if uid := os.Getuid(); int(owner) != uid {
		return fmt.Errorf("roster config %s is owned by uid %d, not by the invoking user (uid %d) — "+
			"refusing to take the trusted-identity list from a file this user does not own", path, owner, uid)
	}
	return nil
}

// droppedKeys says, for each roster key present, whether it was refused itself or only discarded with the rest.
func droppedKeys(vals map[string]string, problems []string) []string {
	var out []string
	for _, k := range SortedKeys(vals) {
		if !strings.HasPrefix(k, "ASSAY_") {
			continue
		}
		if slices.ContainsFunc(problems, func(p string) bool {
			rest, own := strings.CutPrefix(p, k)
			return own && rest != "" && strings.ContainsAny(rest[:1], ": =")
		}) {
			out = append(out, k+" — refused: its own value is named in a REFUSED line")
		} else {
			out = append(out, k+" — not applied: discarded with the refused roster (its own value "+
				"was not refused; it loads once every REFUSED line is fixed)")
		}
	}
	return out
}

// ConfigHomeDirs are the directories searched for the other config files, first match wins.
func ConfigHomeDirs() []string {
	def := ExpandHome("~/.config/assay")
	if v := strings.TrimSpace(os.Getenv(EnvConfigHome)); v != "" && ExpandHome(v) != def {
		return []string{ExpandHome(v), def}
	}
	return []string{def}
}

const EnvConfigHome = "ASSAY_CONFIG_HOME"

func FindConfigFile(name string) (path string, searched []string, found bool) {
	dirs := ConfigHomeDirs()
	if CheckCellIdentityHome() == nil {
		for _, d := range dirs {
			p := filepath.Join(d, name)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p, dirs, true
			}
		}
	}
	return filepath.Join(dirs[0], name), dirs, false
}

func ConfigHomeWritePath(name string) string { return filepath.Join(ConfigHomeDirs()[0], name) }

func ConfigHomeWritePathChecked(name string) (string, error) {
	return ConfigHomeWritePath(name), CellIdentityRefusal()
}

// EnvCellIdentityHome is set inside a cell's window and names the one config home that window may read.
const EnvCellIdentityHome = "ASSAY_CELL_IDENTITY_HOME"

var ErrCellIdentityHome = errors.New("refused: cell identity home")

type cellIdentityError struct{ marker, configHome, why string }

func (e *cellIdentityError) Error() string {
	return fmt.Sprintf("refused: cell identity home: %s (config home %q, %s=%q); the cell's own config home is the only one "+
		"this window may read — run the verb through the cell's shim, never by absolute path",
		e.why, e.configHome, EnvCellIdentityHome, e.marker)
}

func (e *cellIdentityError) Is(target error) bool { return target == ErrCellIdentityHome }

func CheckCellIdentityHomeAt(configHome string) error {
	marker, ok := os.LookupEnv(EnvCellIdentityHome)
	if !ok {
		return nil
	}
	refuse := func(why string) error { return &cellIdentityError{marker, configHome, why} }
	suffix := filepath.Join("home", ".config", "assay")
	clean := filepath.Clean(marker)
	switch {
	case !filepath.IsAbs(marker):
		return refuse("the marker is not an absolute path")
	case !strings.HasSuffix(clean, string(filepath.Separator)+suffix):
		return refuse("the marker does not end in " + suffix)
	case strings.TrimSpace(configHome) == "":
		return refuse("no config home to compare")
	}
	var real [3]string
	for i, p := range []struct{ path, name string }{{clean, "the marker"},
		{filepath.Dir(filepath.Dir(filepath.Dir(clean))), "the cell directory"}, {ExpandHome(configHome), "the config home"}} {
		var err error
		if real[i], err = filepath.EvalSymlinks(p.path); err != nil {
			return refuse(p.name + " does not resolve")
		}
	}
	if !PathInside(real[0], real[1]) {
		return refuse("the marker resolves outside the cell directory")
	}
	if real[2] != real[0] {
		return refuse("the config home does not resolve to the marker")
	}
	return nil
}

// CheckCellIdentityHome holds both the fixed config home and the overridable one to the marker.
func CheckCellIdentityHome() error {
	if err := CheckCellIdentityHomeAt(filepath.Dir(ConfigHomePath())); err != nil {
		return err
	}
	return CheckCellIdentityHomeAt(ConfigHomeDirs()[0])
}

func CellIdentityRefusal() error {
	if err := CheckCellIdentityHome(); err != nil {
		return RefusedWithCause(err.Error(), err)
	}
	return nil
}

// LoadCellIdentityConfig reads the roster of the cell that this window belongs to, whatever HOME says, and keeps it
// for this process. Without a cell it does nothing.
func LoadCellIdentityConfig() error {
	marker, ok := os.LookupEnv(EnvCellIdentityHome)
	if !ok {
		return nil
	}
	home, had := os.LookupEnv("HOME")
	os.Setenv("HOME", filepath.Dir(filepath.Dir(filepath.Clean(marker))))
	ReloadConfig()
	cfg := EffectiveConfig()
	if had {
		os.Setenv("HOME", home)
	} else {
		os.Unsetenv("HOME")
	}
	for _, p := range cfg.Problems {
		if strings.HasPrefix(p, ErrCellIdentityHome.Error()) {
			return errors.New(p)
		}
	}
	return nil
}
