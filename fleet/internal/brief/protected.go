package brief

import (
	"path"
	"strings"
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
