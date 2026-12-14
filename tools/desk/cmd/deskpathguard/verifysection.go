package main

// verifysection.go — best-effort detection of whether a unified diff touches a brief's
// `## Verify` table specifically, from the diff TEXT alone.
//
// The forge seam's structured file list (ListChangedFiles → ChangedFile) carries no patch/
// hunk field — only the raw path and status — so this reads deskkit.Forge.ChangeDiff's raw
// unified-diff text instead, the same read `deskboard diff` uses for its human display. Two
// signals decide, either sufficient: (a) a hunk header's own trailing context
// (`@@ -a,b +c,d @@ <context>`, the line git's own function-context heuristic already
// attaches for many text file types) naming a heading, and (b) walking every context and
// changed line in the file's hunks and tracking which markdown ATX heading (`## ...`) they
// fall under. A CHANGED (+/-) line while the tracked heading matches the Verify prefix
// marks the section touched; a heading LINE ITSELF being added or removed also updates the
// tracked heading before that line is tested, so opening or closing the section is itself a
// touch of whichever heading it opens.
//
// This is a heuristic, not a byte-exact section parse: a hunk whose limited context window
// includes neither the enclosing heading nor a git-supplied trailing-context heading cannot
// be attributed. That bound is accepted for this brief (effort: S) — the LOWER layer this
// brief documents as the safety net (README "single-point-of-failure") is verify-desk's
// merge-base re-derivation (rederive.go), which reads the FULL table content rather than a
// diff hunk and so does not share this approximation.
import (
	"strconv"
	"strings"
)

// An unrecognized rename or a rename edit with no enclosing heading
// needs review. Unchanged paths retain the ordinary heading heuristic.
func verifySectionTouched(diffText, path, previous string) bool {
	renamed := previous != "" && previous != path
	inFile, matched, inHunk := false, false, false
	section := ""
	for line := range strings.SplitSeq(diffText, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			inFile, inHunk, section = false, false, ""
		}
		if !inHunk && headerNamesBrief(line, path, previous) {
			inFile, matched = true, true
			continue
		}
		if !inFile {
			continue
		}
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			if renamed {
				section = ""
			}
			if idx := strings.LastIndex(line, "@@"); idx > 1 {
				trailing := strings.TrimSpace(line[idx+2:])
				if h, ok := headingText(trailing); ok {
					section = h
				}
			}
			continue
		}
		if !inHunk || line == "" {
			continue
		}
		marker := line[0]
		if marker != '+' && marker != '-' && marker != ' ' {
			continue // e.g. "\ No newline at end of file"
		}
		content := line[1:]
		if h, ok := headingText(content); ok {
			section = h
		}
		if (marker == '+' || marker == '-') && (isVerifyHeading("## "+section) || (renamed && section == "")) {
			return true
		}
	}
	return renamed && !matched
}

// Git may C-quote either path independently. The file headers use a/
// and b/ prefixes, while the extended rename headers use bare paths.
func headerNamesBrief(line, path, previous string) bool {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		pair := strings.TrimPrefix(line, "diff --git ")
		for _, sep := range []string{" b/", " \"b/"} {
			if i := strings.Index(pair, sep); i >= 0 &&
				(headerPathMatches(pair[:i], "a/", previous) || headerPathMatches(pair[i+1:], "b/", path)) {
				return true
			}
		}
	case strings.HasPrefix(line, "rename from "):
		return headerPathMatches(strings.TrimPrefix(line, "rename from "), "", previous)
	case strings.HasPrefix(line, "rename to "):
		return headerPathMatches(strings.TrimPrefix(line, "rename to "), "", path)
	case strings.HasPrefix(line, "--- "):
		return headerPathMatches(strings.TrimPrefix(line, "--- "), "a/", previous)
	case strings.HasPrefix(line, "+++ "):
		return headerPathMatches(strings.TrimPrefix(line, "+++ "), "b/", path)
	}
	return false
}

func headerPathMatches(value, prefix, path string) bool {
	if path == "" {
		return false
	}
	value, _, _ = strings.Cut(value, "\t")
	if strings.HasPrefix(value, "\"") {
		decoded, err := strconv.Unquote(value)
		if err != nil {
			return false
		}
		value = decoded
	}
	return strings.TrimPrefix(value, prefix) == path
}

// headingText reports whether s (a line with its 1-char diff marker already stripped) is a
// markdown ATX heading, returning its trimmed text.
func headingText(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "#") {
		return "", false
	}
	i := 0
	for i < len(t) && t[i] == '#' {
		i++
	}
	if i == 0 || i > 6 || i >= len(t) {
		return "", false
	}
	rest := strings.TrimSpace(t[i:])
	return rest, rest != ""
}
