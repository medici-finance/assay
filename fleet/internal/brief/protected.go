package brief

import (
	"path"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// Protected says why a change to this path needs the owner, "" when it does not. The list is the protected set of
// docs/protected-paths.md (deskpathguard) plus the board's own records. A brief file is protected as a whole: a
// path does not show whether its Verify table changed.
func Protected(p string) string {
	clean := strings.ToLower(path.Clean("/" + strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")))[1:]
	dir, name := path.Split(clean)
	in := func(d string) bool { return strings.HasPrefix(clean+"/", d+"/") }
	under := func(d string) bool { return strings.Contains("/"+clean+"/", "/"+d+"/") }
	switch {
	case clean == "" || strings.Contains("/"+p+"/", "/../"):
		return "a path that cannot be read"
	case in(".github"):
		return "continuous integration"
	case in(".claude/guardrails"), in("tools/skillslint"):
		return "a guardrail"
	case under("verify.d"):
		return "a scripted check"
	case under("testdata"):
		return "a golden fixture"
	case clean == "status.md", clean == "docs/protected-paths.md":
		return "a file only its owner writes"
	case in("docs/streams"):
		switch {
		case strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md"):
			return "a brief and its checks"
		case strings.HasPrefix(clean, "docs/streams/verify-outcomes"), in("docs/streams/witnesses"), name == ".history.jsonl":
			return "the record of runs and moves"
		case name == "readme.md" && dir != "docs/streams/":
			return "a stream board"
		}
	}
	return ""
}

// OwnCheck says which changed file the job's own checks run, "" when none. A job that rewrites the script that judges it needs the
// owner. Files that are new are not meant: a brief often asks for the script that then checks it. Test files that a check only
// reaches through `go test` are left to the review.
func OwnCheck(existing []string, checks []api.Check) string {
	for _, p := range existing {
		script := false
		switch path.Ext(p) {
		case ".sh", ".bash", ".py", ".js", ".mjs", ".pl", ".rb", ".ps1", "":
			script = true
		}
		for _, c := range checks {
			for _, w := range strings.FieldsFunc(c.Command, func(r rune) bool { return strings.ContainsRune(" \t\n;|&()<>'\"`=$", r) }) {
				w = path.Clean(w)
				if w == p || script && path.Base(w) == path.Base(p) && strings.HasSuffix("/"+p, "/"+strings.TrimLeft(w, "./")) {
					return "the change rewrites " + p + ", which its own check " + c.ID + " runs or reads"
				}
			}
		}
	}
	return ""
}

// Unread names the checks whose Expect says something that no run can settle: neither an exit status nor quoted output. Such a check
// is run, but only its exit status is judged, so a person must look before the work lands or its brief counts as verified.
func Unread(checks []api.Check) string {
	var ids []string
	for _, c := range checks {
		if strings.TrimSpace(c.Expect) == "" || c.Class != "" && !strings.HasPrefix(c.Class, "check") {
			continue
		}
		if e := parseExpect(c.Expect); !e.hasMin && e.line == "" && len(e.claims) == 0 && !e.unreadable && !exitIs.MatchString(quoted.ReplaceAllString(c.Expect, " ")) {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return "Look at check " + strings.Join(ids, ", ") + ": what it expects is written for a person, and the fleet judges only that it exits with 0."
}

// CheckPaths says why a branch with these changed paths must wait for the owner, "" when it need not. Pass both the
// old and the new path of a rename.
func CheckPaths(changed []string, ownBrief string) (hold string) {
	var why []string
	more := 0
	for _, p := range changed {
		w := Protected(p)
		if ownBrief != "" && path.Clean(p) == path.Clean(ownBrief) {
			w = "its own brief"
		}
		if w == "" {
			continue
		}
		if len(why) == 5 {
			more++
			continue
		}
		why = append(why, p+" ("+w+")")
	}
	if len(why) == 0 {
		return ""
	}
	if more > 0 {
		why = append(why, "and more")
	}
	return "the change touches " + strings.Join(why, ", ")
}
