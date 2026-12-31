package deskkit

import (
	"regexp"
	"strings"
)

// GitLabMergeText is the merge commit template of a project that Assay set up. It is GitLab's own with
// the description added, whose `Brief:` line tells the board job what the merge delivered.
const GitLabMergeText = "Merge branch '%{source_branch}' into '%{target_branch}'\n\n%{title}\n\n%{description}\n\n%{issues}\n\nSee merge request %{reference}"

var (
	gitlabMergeTextStart = regexp.MustCompile(`^Merge branch '%\{source_branch\}' into '%\{target_branch\}'\s*\n\s*\n\s*%\{title\}\s*\n`)
	gitlabMergeTextBody  = regexp.MustCompile(`(?m)^%\{description\}\s*$`)
	gitlabMergeTextEnd   = regexp.MustCompile(`\nSee merge request %\{(?:local_)?reference\}\s*$`)
)

// GitLabMergeTextLacks says what a project's own merge commit template lacks for the board job, or "". The job
// reads the merge in statusgen/tree/history.go (titled, subjectPR): a `(#12)` at the end of the first line is the
// number for it, so a title there can give a wrong one, and git counts every line up to the first empty one as
// that line; it takes the title from below GitLab's own first line only, and GitLab's number from the last line
// only. A `Brief:` line must begin its line, so the description must too.
func GitLabMergeTextLacks(template string) string {
	var lacks []string
	harm := "can take a part of a brief for the whole"
	if !gitlabMergeTextBody.MatchString(template) {
		lacks, harm = append(lacks, "%{description} on a line of its own"), "records no merge"
	}
	if !gitlabMergeTextStart.MatchString(template) {
		lacks = append(lacks, "\"Merge branch '%{source_branch}' into '%{target_branch}'\" as its first line, then an empty line and %{title}")
	}
	if !gitlabMergeTextEnd.MatchString(template) {
		lacks = append(lacks, `"See merge request %{reference}" as its last line`)
	}
	if lacks == nil {
		return ""
	}
	return "the project has a merge commit template of its own without " + strings.Join(lacks, ", and without ") + " — add it, or the board job " + harm
}
