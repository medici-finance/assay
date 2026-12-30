package deskkit

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var hunkHead = regexp.MustCompile(`^@@ -[0-9]+(?:,([0-9]+))? \+[0-9]+(?:,([0-9]+))? @@`)

// diffSection is what one file has in a raw diff.
type diffSection struct {
	names          string // what follows "diff --git "
	hunks, changed int    // blocks, and lines added or removed in them
	binary         bool
}

// diffSections reads a raw diff. The counts of each hunk head say where the hunk ends, so text that
// looks like a head inside one is text. whole is false when the text stops inside a hunk or a line.
func diffSections(raw string) (out []diffSection, whole bool) {
	if raw == "" {
		return nil, true
	}
	left := [2]int{} // lines of the old and the new side that the hunk still owes
	for line := range strings.Lines(raw) {
		if !strings.HasSuffix(line, "\n") {
			return out, false
		}
		if left[0] > 0 || left[1] > 0 {
			at := &out[len(out)-1]
			switch line[0] {
			case '-':
				left[0]--
				at.changed++
			case '+':
				left[1]--
				at.changed++
			case ' ', '\n':
				left[0]--
				left[1]--
			case '\\': // "\ No newline at end of file" belongs to the line before it
			default:
				return out, false
			}
			if left[0] < 0 || left[1] < 0 {
				return out, false
			}
			continue
		}
		if names, ok := strings.CutPrefix(line, "diff --git "); ok {
			out = append(out, diffSection{names: strings.TrimSuffix(names, "\n")})
			continue
		}
		if len(out) == 0 {
			return nil, false
		}
		at := &out[len(out)-1]
		if m := hunkHead.FindStringSubmatch(line); m != nil {
			at.hunks++
			for i, n := range m[1:] {
				if left[i] = 1; n != "" {
					left[i], _ = strconv.Atoi(n)
				}
			}
		}
		at.binary = at.binary || strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "GIT binary patch")
	}
	return out, left == [2]int{}
}

// missingFromDiff says what a raw diff lacks of the files that the forge lists for the same change, or
// "" when it lacks nothing. A forge can answer 200 and stop early, and only the list shows it. Lines are
// compared as "at least": the list may show as one rename what Git shows as two files.
func missingFromDiff(raw string, files []ChangedFile) string {
	sections, whole := diffSections(raw)
	if !whole {
		return "the text stops in the middle of a change"
	}
	for _, f := range files {
		var got diffSection
		found := false
		for _, s := range sections {
			if s.names == "a/"+f.Filename+" b/"+f.Filename || strings.HasSuffix(s.names, " b/"+f.Filename) || strings.HasPrefix(s.names, "a/"+f.Filename+" ") ||
				strings.HasSuffix(s.names, " "+gitQuoted("b/"+f.Filename)) || strings.HasPrefix(s.names, gitQuoted("a/"+f.Filename)+" ") {
				found = true
				got.hunks, got.changed, got.binary = got.hunks+s.hunks, got.changed+s.changed, got.binary || s.binary
			}
		}
		if !found {
			return fmt.Sprintf("%q is not in it", f.Filename)
		}
		listed, _ := diffSections("diff --git -\n" + strings.TrimSuffix(f.Patch, "\n") + "\n")
		if got.changed < listed[0].changed || (f.PatchAbsent || strings.TrimSpace(f.Patch) != "") && got.hunks == 0 && !got.binary {
			return fmt.Sprintf("changes of %q are not in it", f.Filename)
		}
	}
	return ""
}

// gitQuoted is how Git writes a path that has a byte outside printable ASCII, a quote or a backslash.
func gitQuoted(path string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range []byte(path) {
		switch i := strings.IndexByte("\a\b\t\n\v\f\r\"\\", c); {
		case i >= 0:
			b.WriteByte('\\')
			b.WriteByte(`abtnvfr"\`[i])
		case c < 0x20 || c >= 0x7f:
			fmt.Fprintf(&b, `\%03o`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}
