package kit

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

func sorted(s []string) []string {
	slices.Sort(s)
	return s
}

// ResolveSessionName is the session a command acts for: its flag, then the environment.
func ResolveSessionName(flagValue string) string {
	return or(or(strings.TrimSpace(flagValue), strings.TrimSpace(os.Getenv("DESK_SESSION"))),
		strings.TrimSpace(os.Getenv("CLAUDE_SESSION_ID")))
}

func ValidSessionSegment(name string) bool {
	return name != "" && name != "." && !strings.ContainsAny(name, `/\`) && !strings.Contains(name, "..")
}

// CellMarker is the cell this session runs in, or "" when the marker is unusable.
func CellMarker() string {
	c := strings.TrimSpace(os.Getenv(CellMarkerEnv))
	if strings.ContainsFunc(c, unicode.IsSpace) || strings.Contains(c, "=") {
		return ""
	}
	return c
}

var retiredReview = regexp.MustCompile(`^-pr-review(-desk-\d{8}T\d{6}Z)?(-codex)?$`)

// ForeignRetiredReviewSession reports a "-pr-review" session name that is not this cell's own.
func ForeignRetiredReviewSession(name, cell string) bool {
	if own, ok := strings.CutPrefix(name, cell); ok && cell != "" && retiredReview.MatchString(own) {
		return false
	}
	return strings.HasSuffix(name, "-pr-review") || strings.Contains(name, "-pr-review-")
}

var slugSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func ValidRepoSlug(s string) bool {
	owner, name, ok := strings.Cut(s, "/")
	valid := func(seg string) bool { return !in(seg, ".", "..") && slugSegment.MatchString(seg) }
	return ok && valid(owner) && valid(name)
}

type TargetKind string

const (
	TargetIssue  TargetKind = "issue"
	TargetChange TargetKind = "change"
)

func ParseTargetKind(s string) (TargetKind, error) {
	switch lower(s) {
	case "issue":
		return TargetIssue, nil
	case "change", "pr", "mr":
		return TargetChange, nil
	}
	return "", Refusedf("refused: unknown target kind %q (want one of: issue, mr; pr is an alias of mr)", s)
}

// RequireLoopIdentity refuses a session whose loop no stop flag could match.
func RequireLoopIdentity(verb string) error {
	loop := strings.TrimSpace(os.Getenv(EnvLoop))
	known := strings.Join(KnownLoopNames(), ", ")
	if loop == "" {
		return Refusedf("%s: $%s is unset, so a STOP.<loop> flag a human is holding would never match this session "+
			"and the stop would silently fail. Run `export %s=<loop>` in THIS shell — one of: %s — "+
			"then re-run %s. (%s is a child process; it cannot export into your shell.)", verb, EnvLoop, EnvLoop, known, verb, verb)
	}
	if !IsKnownLoopName(loop) {
		return Unverifiable(fmt.Sprintf("%s: $%s=%q is not a loop name the kill switch recognises, so whether a stop flag is held for "+
			"this session CANNOT be established — that is could-not-check, never 'no stop held'. Known loop names: %s.",
			verb, EnvLoop, loop, known), nil)
	}
	return nil
}

// apps.env maps desk roles and Apps to their ids; the environment wins over the file.
const appsFile = "apps.env"

func AppConfigPath() string {
	p, _, _ := FindConfigFile(appsFile)
	return p
}

func appsValue(key string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	data, err := os.ReadFile(AppConfigPath())
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export ")), "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(strings.Trim(strings.TrimSpace(v), `"'`))
		}
	}
	return ""
}

func envName(s string) string { return strings.ToUpper(strings.ReplaceAll(s, "-", "_")) }

func AppID(role string) (string, error) {
	if err := CellIdentityRefusal(); err != nil {
		return "", err
	}
	key := envName(role) + "_APP_ID"
	if v := appsValue(key); v != "" {
		return v, nil
	}
	_, searched, _ := FindConfigFile(appsFile)
	return "", fmt.Errorf("no App ID for role %q: set %s, or add it to %s in one of: %s", role, key, appsFile, strings.Join(searched, ", "))
}

// AppBinding is the App a role acts as.
func AppBinding(role string) string { return or(appsValue(envName(role)+"_APP"), role+"-app") }

// AppEnvPrefix is the prefix of an App's keys in apps.env.
func AppEnvPrefix(app string) string {
	return strings.TrimSuffix(envName(strings.TrimSpace(app)), "_APP")
}

func InstallID(role, owner string) (string, error) {
	single := envName(role) + "_INSTALL_ID"
	perOwner := single + "_" + envName(owner)
	if v := or(appsValue(single), appsValue(perOwner)); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("no installation id for role %q owner %q: set %s (single installation) "+
		"or %s (per-owner), in the environment or %s", role, owner, single, perOwner, AppConfigPath())
}

// Exit is an error that only carries an exit code; whatever there was to say has been said.
type Exit int

func (e Exit) Error() string { return "" }
func (e Exit) ExitCode() int { return int(e) }

func exitOf(err error) (int, bool) {
	var e Exit
	ok := errors.As(err, &e)
	return int(e), ok
}
