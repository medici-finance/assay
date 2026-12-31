package deskkit

import (
	"regexp"
	"strings"
)

// GitLabMergeText is the merge commit template of a project that Assay set up. It is GitLab's own with
// the description added, whose `Brief:` line tells the board job what the merge delivered.
const GitLabMergeText = "Merge branch '%{source_branch}' into '%{target_branch}'\n\n%{title}\n\n%{description}\n\n%{issues}\n\nSee merge request %{reference}"

var gitlabMergeTextEnd = regexp.MustCompile(`(?:^|\n)See merge request %\{(?:local_)?reference\}\s*$`)

// GitLabMergeTextLacks says what a project's own merge commit template is missing, or "" when the board job
// can read what it needs: the description, and the number of the merge request, which it takes from the last line only.
func GitLabMergeTextLacks(template string) string {
	switch {
	case !strings.Contains(template, "%{description}"):
		return "the project has a merge commit template of its own without %{description} — add it, or the board job records no merge"
	case !gitlabMergeTextEnd.MatchString(template):
		return "the project has a merge commit template of its own whose last line is not \"See merge request %{reference}\" — " +
			"make it so, or the board job can take a merge that is only a part of a brief for another one"
	}
	return ""
}
