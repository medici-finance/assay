package deskkit

import (
	"regexp"
	"strings"
)

// GitLabText is a text as it is sent to GitLab, so that every line of it stays text. A line that
// starts with a slash gets a backslash, which GitLab does not show. A second pass changes nothing.
//
// Every write of free text to GitLab goes through it (TestGitLabTextGoesThroughOneHelper). Whoever
// compares a text with one that was read back puts both through it, since the forge then holds this
// form.
//
// Lines in a fenced code block stay as they are, as GitLab shows a backslash there. That is only done
// for a fence that every version of GitLab reads the same way: three backticks at the start of the
// line, closed by a line of exactly three, and nothing before it that could hold it in another block.
func GitLabText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if kept := gitlabText(s, true); !gitlabOldCommand(kept) {
		return kept
	}
	return gitlabText(s, false)
}

func gitlabText(s string, keepFences bool) string {
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines); i++ {
		if keepFences {
			if end := plainFenceEnd(lines, i); end > 0 {
				i = end
				continue
			}
		}
		text := strings.TrimLeft(lines[i], " ")
		if indent := len(lines[i]) - len(text); indent <= 3 && strings.HasPrefix(text, "/") {
			lines[i] = lines[i][:indent] + `\` + text
		}
		keepFences = keepFences && !opensOtherBlock(text)
	}
	return strings.Join(lines, "\n")
}

// plainFenceEnd is the line that closes the fence that line i opens, or 0.
func plainFenceEnd(lines []string, i int) int {
	info, ok := strings.CutPrefix(lines[i], "```")
	if !ok || strings.Contains(info, "`") {
		return 0
	}
	for j := i + 1; j < len(lines); j++ {
		if lines[j] == "```" {
			return j
		}
		if strings.HasPrefix(strings.TrimSpace(lines[j]), "```") {
			return 0
		}
	}
	return 0
}

// opensOtherBlock says that a line may open a block that goes on over the next lines, so a fence after
// it may not be one. A comment that ends on its own line, as the markers of the desk do, is none.
func opensOtherBlock(text string) bool {
	if strings.HasPrefix(text, "<!--") && strings.Contains(text, "-->") {
		return false
	}
	for _, p := range []string{"```", "~~~", "<", ">>>", "$$", "---", "+++", ";;;"} {
		if strings.HasPrefix(text, p) {
			return true
		}
	}
	return false
}

// gitlabOldCommands finds commands as GitLab did before it read them out of the parsed Markdown: a
// line with a slash outside a code block, inline code, an HTML block and a quote, whichever starts
// first. Those older servers can see another fence than the one that plainFenceEnd sees.
var gitlabOldCommands = regexp.MustCompile("(?ms)^```.+?\n```$|`.+?`|^<[^>]+?>\n.+?\n</[^>]+?>$|^>>>.+?\n>>>$|(^/)")

func gitlabOldCommand(s string) bool {
	for _, m := range gitlabOldCommands.FindAllStringSubmatchIndex(s, -1) {
		if m[2] >= 0 {
			return true
		}
	}
	return false
}
