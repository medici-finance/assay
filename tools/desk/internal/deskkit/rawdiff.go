package deskkit

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var hunkHead = regexp.MustCompile(`^@@ -[0-9]+(?:,([0-9]+))? \+[0-9]+(?:,([0-9]+))? @@`)

// diffSection is what one file has in a raw diff. The names are as Git spells them, see gitSpelled; a
// head without the lines that name a renamed file leaves them empty.
type diffSection struct {
	from, to       string
	hunks, changed int // blocks, and lines added or removed in them
	binary, bare   bool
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
			out = append(out, diffSection{bare: true})
			// Both halves are the same path, unless rename or copy lines follow.
			names = strings.TrimSuffix(names, "\n")
			half := len(names) / 2
			from, to := diffSide(names[:half], "a/"), diffSide(names[min(half+1, len(names)):], "b/")
			if from == to {
				out[len(out)-1].from, out[len(out)-1].to = from, to
			}
			continue
		}
		if len(out) == 0 {
			return nil, false
		}
		at := &out[len(out)-1]
		at.bare = false
		for _, how := range []string{"rename", "copy"} {
			if name, ok := strings.CutPrefix(line, how+" from "); ok {
				at.from, at.to = strings.TrimSuffix(name, "\n"), ""
			}
			if name, ok := strings.CutPrefix(line, how+" to "); ok {
				at.to = strings.TrimSuffix(name, "\n")
			}
		}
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
	return out, left == [2]int{} && !out[len(out)-1].bare
}

// diffSide takes the prefix off one half of a head, inside the quotes if it has them.
func diffSide(half, prefix string) string {
	if rest, ok := strings.CutPrefix(half, `"`+prefix); ok {
		return `"` + rest
	}
	return strings.TrimPrefix(half, prefix)
}

// missingFromDiff says what a raw diff lacks of the files that the forge lists for the same change, or
// "" when it lacks nothing. A forge can answer 200 and stop early, and only the list shows it.
//
// The two can pair files differently: GitLab's list finds renames that Git shows as a deleted and a new
// file. Those two then have at least the lines of the one in the list. Where the text pairs a file with
// another one than the list does, their lines cannot be compared, and it only has to name the file.
func missingFromDiff(raw string, files []ChangedFile) string {
	sections, whole := diffSections(raw)
	if !whole {
		return "the text stops in the middle of a change"
	}
	named := map[string][]diffSection{}
	for _, s := range sections {
		if named[s.to] = append(named[s.to], s); s.from != s.to {
			named[s.from] = append(named[s.from], s)
		}
	}
	for _, f := range files {
		paths := []string{f.Filename}
		if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
			paths = append(paths, f.PreviousFilename)
		}
		var got diffSection
		comparable := true
		for i, path := range paths {
			of := named[gitSpelled(path)]
			if len(of) == 0 {
				return fmt.Sprintf("%q is not in it", path)
			}
			for _, s := range of {
				if s.from != s.to {
					if s.to != gitSpelled(f.Filename) || s.from != gitSpelled(paths[len(paths)-1]) {
						comparable = false
					} else if i > 0 {
						continue // the same rename in both, counted under its new name
					}
				}
				got.hunks, got.changed, got.binary = got.hunks+s.hunks, got.changed+s.changed, got.binary || s.binary
			}
		}
		listed, _ := diffSections("diff --git -\n" + strings.TrimSuffix(f.Patch, "\n") + "\n")
		if comparable && (got.changed < listed[0].changed || (f.PatchAbsent || strings.TrimSpace(f.Patch) != "") && got.hunks == 0 && !got.binary) {
			return fmt.Sprintf("changes of %q are not in it", f.Filename)
		}
	}
	return ""
}

// gitSpelled is a path as Git writes it in a diff: as it is, or in quotes where gitQuoted has to change it.
func gitSpelled(path string) string {
	if q := gitQuoted(path); q != `"`+path+`"` {
		return q
	}
	return path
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
