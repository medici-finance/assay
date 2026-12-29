package deskkit

import (
	"regexp"
	"strings"
)

// gitlabSlash is a slash with nothing visible before it on its line.
var gitlabSlash = regexp.MustCompile(`(?m)^([\s\pZ\pC]*)/`)

// GitLabText is a text as it is sent to GitLab, so that every line of it stays text. A line that
// starts with a slash gets a backslash, wherever the line stands: what is a code block is left to
// GitLab. It doesn't show the backslash, except in code. A second pass changes nothing.
//
// Every write of free text through the GitLab adapter goes through it (TestGitLabTextGoesThroughOneHelper);
// StandaloneLanding, which writes without the adapter, has gitlabPlainText for this. Whoever
// compares a text with one that was read back puts both through it, since the forge then holds this
// form, or an older one in which some of these lines have no backslash.
func GitLabText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return gitlabSlash.ReplaceAllString(s, `${1}\/`)
}
