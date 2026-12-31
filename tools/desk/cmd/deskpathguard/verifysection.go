package main

import (
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type verifyImpact int

const (
	verifyUnclear verifyImpact = iota
	verifyUntouched
	verifyChanged
)

// verifyDiff uses only the heading context of the current hunk. Missing
// context needs a full table comparison unless a definite edit already wins.
func verifyDiff(diffText, path, previous string) verifyImpact {
	renamed := previous != "" && previous != path
	inFile, matched, inHunk := false, false, false
	section := ""
	edited, ambiguous := false, false
	for line := range strings.SplitSeq(diffText, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			inFile, inHunk = false, false
		}
		if strings.HasPrefix(line, "@@") {
			// Hunk content in any file can resemble a file header.
			inHunk = true
			section = ""
			if idx := strings.LastIndex(line, "@@"); idx > 1 {
				if h, ok := headingText(line[idx+2:]); ok {
					section = h
				}
			}
			continue
		}
		if !inHunk && headerNamesBrief(line, path, previous) {
			inFile, matched = true, true
			continue
		}
		if inFile && !inHunk && (strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch") {
			ambiguous = true
		}
		if !inFile || !inHunk || line == "" {
			continue
		}
		marker := line[0]
		if marker != '+' && marker != '-' && marker != ' ' {
			continue
		}
		before := section
		h, heading := headingText(line[1:])
		if heading {
			section = h
		}
		if marker == ' ' {
			continue
		}
		edited = true
		if isVerifyHeading("## "+section) || isVerifyHeading("## "+before) {
			return verifyChanged
		}
		if section == "" || heading {
			ambiguous = true
		}
	}
	if !matched || ambiguous || (!edited && !renamed) {
		return verifyUnclear
	}
	return verifyUntouched
}

// briefsWithoutPatch names the briefs in the file list that carry no hunks: an absent patch is
// empty, and an empty one does not show that the file is unchanged.
func briefsWithoutPatch(files []deskkit.ChangedFile) (paths []string) {
	for _, f := range files {
		path := f.Filename
		if !isBriefPath(path) {
			path = f.PreviousFilename
		}
		if isBriefPath(path) && !strings.HasPrefix(f.Patch, "@@") {
			paths = append(paths, path)
		}
	}
	return paths
}

// patchDiff puts the header verifyDiff looks for in front of one file's patch, which starts at
// its first hunk. The path is quoted, so no character in it can end the header line.
func patchDiff(f deskkit.ChangedFile) string {
	return "+++ " + strconv.Quote("b/"+f.Filename) + "\n" + f.Patch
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
