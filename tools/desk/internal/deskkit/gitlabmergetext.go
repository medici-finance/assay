package deskkit

// GitLabMergeText is the merge commit template of a project that Assay set up. It is GitLab's own with
// the description added, whose `Brief:` line tells the board job what the merge delivered.
const GitLabMergeText = "Merge branch '%{source_branch}' into '%{target_branch}'\n\n%{title}\n\n%{description}\n\n%{issues}\n\nSee merge request %{reference}"
