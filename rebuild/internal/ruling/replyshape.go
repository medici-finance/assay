package ruling

import (
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

// gateBrief is the first brief a decision issue is marked with; a decision register entry is not one.
func gateBrief(body string) string {
	for _, m := range gateMarker.FindAllStringSubmatch(body, -1) {
		if !strings.HasPrefix(m[1], "DR-") {
			return m[1]
		}
	}
	return ""
}

var briefPath = regexp.MustCompile(`(?:^|/)([A-Za-z0-9][A-Za-z0-9._-]*)/([0-9]+[a-z]?)$`)

// ReadBrief is the brief a decision issue is about as the default branch has it, or "". The stream's README
// says which file that is. It reads nothing for an issue that prints no usable reply.
func ReadBrief(f forge.Forge, repo forge.Repo, body string) string {
	brief := gateBrief(body)
	if _, ok := PrintedVersion(body, brief); !ok {
		return ""
	}
	id := briefPath.FindStringSubmatch(refPath(brief))
	if id == nil {
		return ""
	}
	branch, err := f.RepoDefaultBranch(repo)
	if err != nil {
		return ""
	}
	read := func(name string) string {
		file, err := f.ReadFile(repo, forge.ReadFileInput{File: "docs/streams/" + id[1] + "/" + name, Ref: branch})
		if err != nil || file == nil || !file.Exists {
			return ""
		}
		return string(file.Content)
	}
	link := regexp.MustCompile(`\]\((?:\./)?(brief-` + id[2] + `-[A-Za-z0-9._-]+\.md)`)
	name := ""
	for _, m := range link.FindAllStringSubmatch(read("README.md"), -1) {
		if name != "" && name != m[1] {
			return ""
		}
		name = m[1]
	}
	if name == "" {
		return ""
	}
	return read(name)
}

var (
	versionField = regexp.MustCompile(`^version:[ \t]+([1-9][0-9]*)(?:[ \t]+#.*)?[ \t]*$`)
	briefField   = regexp.MustCompile(`^brief:[ \t]+["']?([A-Za-z0-9._:/-]+)["']?(?:[ \t]+#.*)?[ \t]*$`)
)

// versionIn is the version a brief file declares, or "" when the file is not that of brief or is not clear.
func versionIn(file, brief string) string {
	head, _, closed := strings.Cut(strings.ReplaceAll(file, "\r", "")+"\n", "\n---\n")
	lines := strings.Split(head, "\n")
	if !closed || lines[0] != "---" {
		return ""
	}
	only := func(prefix string, field *regexp.Regexp) string {
		found := ""
		for _, l := range lines[1:] {
			if !strings.HasPrefix(l, prefix) {
				continue
			}
			m := field.FindStringSubmatch(l)
			if m == nil || found != "" {
				return ""
			}
			found = m[1]
		}
		return found
	}
	version, name := only("version:", versionField), only("brief:", briefField)
	a, b := "/"+refPath(name), "/"+refPath(brief)
	if name == "" || !strings.HasSuffix(a, b) && !strings.HasSuffix(b, a) {
		return ""
	}
	return version
}

// ReplyShape tells how to answer an issue that is about a brief, "" for one that is not. briefFile is
// what ReadBrief returned.
func ReplyShape(body, briefFile string) string {
	brief := gateBrief(body)
	if brief == "" {
		return ""
	}
	why := "this issue prints no usable " + Subject + " line, and a reply without one is refused. "
	printed, ok := PrintedVersion(body, brief)
	now := versionIn(briefFile, brief)
	switch {
	case ok && now == "":
		why = "do not use the reply this issue prints yet: its " + Subject + " line names version " + printed +
			" of the brief, and the version the brief has now could not be confirmed. "
	case ok && now != printed:
		why = "do not use the reply this issue prints: its " + Subject + " line names version " + printed +
			" of the brief, which is now at version " + now + ", so a reply with that line is refused. "
	case ok:
		return `a bare letter is not accepted on this issue: comment with both lines of its "How to reply" block, ` +
			"replacing only <option> with the option as the issue numbers it and keeping the " + Subject + " line exactly, on its own line."
	}
	return why + "Ask the desk for the two-line reply for brief " + Clean(brief) +
		"; the desk prints it with: deskdecision ensure <brief-file> --at spec --dry-run"
}
