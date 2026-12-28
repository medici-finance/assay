package deskkit

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// standalonelandinggit.go: what differs between the forges when a service runs git itself.

// StandaloneGitAccess is what one git command needs to reach the repository. Ask for a new one for every command: a credential may have ended.
type StandaloneGitAccess struct {
	URL string // address to fetch from and push to, without a credential
	// Config are git settings, each for this address alone. They hold the credential: hand them over in the environment
	// (GIT_CONFIG_COUNT, GIT_CONFIG_KEY_n, GIT_CONFIG_VALUE_n), never as arguments.
	Config [][2]string
	kind   ForgeKind
	secret landingSecret
}

// Git gives the access for one git command.
func (c *StandaloneLanding) Git(ctx context.Context) (StandaloneGitAccess, error) {
	_, secret, err := c.token(ctx)
	if err != nil {
		return StandaloneGitAccess{}, err
	}
	a := StandaloneGitAccess{URL: c.web + "/" + c.repo.Slug() + ".git", kind: c.kind, secret: secret}
	a.Config = [][2]string{
		{"http." + a.URL + ".extraHeader", "Authorization: Basic " + secret.basic(c.kind)},
		{"http." + a.URL + ".followRedirects", "false"}, // git would send the header along
	}
	if c.caFile != "" {
		a.Config = append(a.Config, [2]string{"http." + a.URL + ".sslCAInfo", c.caFile})
	}
	return a, nil
}

// String leaves the credential out.
func (a StandaloneGitAccess) String() string { return a.URL }

// Redact hides the credential of this access in what git printed, and whatever else looks like one.
func (a StandaloneGitAccess) Redact(s string) string { return a.secret.hide(s) }

var (
	landingGitStatus = regexp.MustCompile(`(?:returned error:|HTTP) (\d{3})`)
	landingBadKey    = regexp.MustCompile(`Authentication failed|could not read (Username|Password)|(returned error:|HTTP) 401`)
	landingNoAccess  = regexp.MustCompile(`(?i)repository .*not found`)
	// landingPolicy are the words of a rule. What else stands behind "[remote rejected]" may be the server failing, or curl having
	// silently sent a push again whose first copy was applied.
	landingPolicy = regexp.MustCompile(`(?i)declined|protected|prohibited|denied|deny|refusing|not allowed|permission`)

	// GitLab asks its own API before it takes a push. "pre-receive hook declined" is said for its no, for a limit and for an API that
	// doesn't answer. Only what the server says beside it tells them apart.
	gitlabTooMany = regexp.MustCompile(`(?i)too many|retry later|API error \(429\)`)
	gitlabOutage  = regexp.MustCompile(`(?i)API unreachable|API is not accessible|API error \(5\d\d\)|API returned redirect|push operation timed out|` +
		`maintenance mode|temporarily read-only|read-only GitLab instance|not available at this time`)
)

// remoteSays is what the server itself wrote. The rest of the output has names in it.
func remoteSays(stderr string) string {
	var said []string
	for _, l := range strings.Split(stderr, "\n") {
		if text, ok := strings.CutPrefix(l, "remote:"); ok && strings.TrimSpace(text) != "" {
			said = append(said, strings.TrimSpace(text))
		}
	}
	return strings.Join(said, "\n")
}

// Outcome sorts the answer of a git command that failed with err: moved, refused, rate limited, or unknown. git must have run with
// LC_ALL=C and a push with --porcelain. No secret of this access is in the error.
func (a StandaloneGitAccess) Outcome(what, stdout, stderr string, err error) error {
	e := &landingError{text: what + ": " + a.secret.text(err.Error()+": "+stdout+"\n"+stderr), cause: err}
	limited := StandaloneRateLimited{After: landingPause} // git shows no headers
	lab, says := a.kind == ForgeGitLab, remoteSays(stderr)
	refused := func() error { e.kind = ErrStandaloneRefused; return e }
	for _, line := range strings.Split(stdout, "\n") {
		if !strings.HasPrefix(line, "!") {
			continue
		}
		_, reason, _ := strings.Cut(line, "[") // behind the name of the ref, which could contain any of these words
		remote := strings.HasPrefix(reason, "remote rejected]")
		switch {
		case strings.Contains(reason, "(stale info)"): // decided from the forge's list of refs, before anything was sent
			e.kind = ErrStandaloneMoved
			return e
		case strings.HasPrefix(reason, "rejected]"):
			return refused()
		case lab && remote && gitlabTooMany.MatchString(says):
			return limited
		case lab && remote && (gitlabOutage.MatchString(says) || strings.Contains(reason, "reference-transaction")):
			return e
		case remote && landingPolicy.MatchString(reason):
			return refused()
		}
		return e
	}
	if landingBadKey.MatchString(stderr) {
		return e // says nothing about this write: wait until the credential is mended
	}
	if landingNoAccess.MatchString(stderr) {
		return refused()
	}
	m := landingGitStatus.FindStringSubmatch(stderr)
	if m == nil {
		return e
	}
	code, _ := strconv.Atoi(m[1])
	switch {
	case code == http.StatusTooManyRequests:
		return limited
	case lab && code == http.StatusForbidden:
		switch {
		case gitlabTooMany.MatchString(says): // also an address that failed to log in too often
			return limited
		case says == "", strings.EqualFold(says, "forbidden"), gitlabOutage.MatchString(says):
			return e // GitLab gives a reason with its own no. Without one it may be what stands before it.
		}
	case code == http.StatusForbidden && (landingLimitText.MatchString(stderr) || strings.Contains(stderr, "RPC failed")):
		return limited // missing rights are answered before the upload starts
	}
	if code >= 300 && code < 500 && code != http.StatusRequestTimeout {
		return refused()
	}
	return e
}
