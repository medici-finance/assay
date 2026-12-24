package change

import (
	"encoding/json"
	"os"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const onBehalfOf = "On-behalf-of:"

// attended reports a session whose beacon names a role.
func attended(session string) bool {
	odd := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-_.", r)
	}
	path, err := kit.BeaconPath(session)
	if session == "" || strings.ContainsFunc(session, odd) || err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	var b struct{ Role string }
	return err == nil && json.Unmarshal(data, &b) == nil && strings.TrimSpace(b.Role) != ""
}

// neutralName is the first name the roster gives for a login.
func neutralName(login string) (best string) {
	for name, mapped := range kit.EffectiveConfig().HumanLogins {
		if mapped == login && (best == "" || name < best) {
			best = name
		}
	}
	return best
}

// Principal is the human a write is made for: by login on a private repository, by neutral name elsewhere.
func Principal(repo string) (string, error) {
	c := kit.EffectiveConfig()
	login := norm(c.Bless.Login)
	repo = strings.TrimSpace(repo)
	if !c.Configured() || login == "" {
		return "", kit.Refused("on-behalf-of principal: no roster is configured (" +
			kit.EnvBlessLogin + " unset, or the roster otherwise failed to load) at " + kit.ConfigHomePath() +
			" — an environment variable is NEVER consulted for the principal, so exporting " +
			kit.EnvBlessLogin + " (or anything else) in the shell has no effect here; configure the " +
			"roster's config-home file, or run as a session with no bless login and expect every " +
			"write verb to refuse rather than stamp an unresolvable principal")
	}
	if _, ok := c.Humans[login]; !ok {
		return "", kit.Refused("on-behalf-of principal: the bless login " + login +
			" is not in the roster's human map — the principal must be a login the roster " +
			"recognises as human; fix the roster's " + kit.EnvBlessLogin + " / " + kit.EnvHumanLoginMap +
			" entries at " + kit.ConfigHomePath())
	}
	subject := login
	if kit.RepoVisibility(repo) != kit.VisibilityPrivate {
		if subject = neutralName(login); subject == "" {
			if repo == "" {
				repo = "an unnamed target"
			}
			return "", kit.Refused("on-behalf-of principal: the write targets " + repo +
				", which the roster does not state is private, so the trailer must name the blessing " +
				"authority's NEUTRAL form rather than its login — but " + kit.EnvHumanLoginMap + " at " +
				kit.ConfigHomePath() + " carries no name:login entry for that login, so there is no neutral " +
				"form to name. Add the entry (or, if this repo really is private, state it as " +
				"`owner/name:ci:private` in " + kit.EnvAllowedRepos + "): stamping the login onto a " +
				"world-readable write cannot be undone, and writing with no trailer at all would retire " +
				"the guarantee every attribution check downstream depends on, so this verb refuses instead")
		}
	}
	return subject, nil
}

func OnBehalfOfLine(session, repo string) (string, error) {
	subject, err := Principal(repo)
	if err != nil {
		return "", err
	}
	line := onBehalfOf + " human:" + subject
	if !attended(kit.ResolveSessionName(session)) {
		line += " mode:unattended"
	}
	return line, nil
}

// WithoutOnBehalfOf drops every such line, planted ones too.
func WithoutOnBehalfOf(body string) string {
	var kept []string
	for l := range strings.SplitSeq(body, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), onBehalfOf) {
			kept = append(kept, l)
		}
	}
	return strings.TrimRight(strings.Join(kept, "\n"), "\n")
}

// WithOnBehalfOf ends a body with the one line OnBehalfOfLine gives.
func WithOnBehalfOf(body, session, repo string) (string, error) {
	line, err := OnBehalfOfLine(session, repo)
	if err != nil {
		return "", err
	}
	if body = WithoutOnBehalfOf(body); body != "" {
		body += "\n\n"
	}
	return body + line + "\n", nil
}

// WithoutOnBehalfOfSuffix drops the line only where it is the last paragraph.
func WithoutOnBehalfOfSuffix(body string) string {
	text := strings.TrimRight(body, "\n")
	i := strings.LastIndex(text, "\n\n"+onBehalfOf+" ")
	if i < 0 || strings.Contains(text[i+2:], "\n") {
		return body
	}
	return text[:i]
}
