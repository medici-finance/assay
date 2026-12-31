package deskkit

import (
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	hunkHead  = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+[0-9]+(?:,([0-9]+))? @@`)
	indexLine = regexp.MustCompile(`^index ([0-9a-f]+)\.\.([0-9a-f]+)(?: [0-7]+)?\n$`)
)

// diffSection is what one file has in a raw diff. The names are as Git spells them, see gitSpelled; a
// head without the lines that name a renamed file leaves them empty.
type diffSection struct {
	from, to       string
	added, deleted bool
	old, new       string // the ids of the two contents; empty when the content is the same
	patch          string // the hunks, as they stand there
	binary         bool
	moved, mode    bool // without ids: only the name changed, or the mode did
}

// diffSections reads a raw diff. The counts of each hunk head say where the hunk ends, so text that
// looks like a head inside one is text. whole is false when the text stops inside a hunk or a line.
func diffSections(raw string) (out []diffSection, whole bool) {
	left := [2]int{} // lines of the old and the new side that the hunk still owes
	alike := false   // a renamed file with the same content
	hunks, end := 0, 0
	for line := range strings.Lines(raw) {
		end += len(line)
		if !strings.HasSuffix(line, "\n") {
			return out, false
		}
		if names, ok := strings.CutPrefix(line, "diff --git "); ok && left == [2]int{} {
			// Both halves are the same path, unless rename or copy lines follow.
			names = strings.TrimSuffix(names, "\n")
			half := len(names) / 2
			var s diffSection
			if from, to := diffSide(names[:half], "a/"), diffSide(names[min(half+1, len(names)):], "b/"); from == to {
				s.from, s.to = from, to
			}
			out, alike = append(out, s), false
			continue
		}
		if len(out) == 0 {
			return nil, false
		}
		at := &out[len(out)-1]
		if m := hunkHead.FindStringSubmatch(line); m != nil && left == [2]int{} {
			for i, n := range m[2:] {
				if left[i] = 1; n != "" {
					left[i], _ = strconv.Atoi(n)
				}
			}
			if at.patch == "" {
				hunks = end - len(line)
			}
			at.patch = raw[hunks:end]
			continue
		}
		if at.patch != "" {
			switch line[0] {
			case '-':
				left[0]--
			case '+':
				left[1]--
			case ' ':
				left[0]--
				left[1]--
			case '\\': // "\ No newline at end of file" belongs to the line before it
			default:
				return out, false
			}
			if left[0] < 0 || left[1] < 0 {
				return out, false
			}
			at.patch = raw[hunks:end]
			continue
		}
		key, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		word, name, _ := strings.Cut(rest, " ")
		switch key + " " + word {
		case "new file":
			at.added = true
		case "deleted file":
			at.deleted = true
		case "new mode":
			at.mode = true
		case "similarity index":
			alike, at.mode = name == "100%", false
		case "rename from", "copy from":
			at.from, at.to = name, ""
		case "rename to", "copy to":
			at.to, at.moved = name, alike
		}
		if m := indexLine.FindStringSubmatch(line); m != nil {
			at.old, at.new = m[1], m[2]
		}
		at.binary = at.binary || strings.HasPrefix(line, "Binary files ")
	}
	return out, left == [2]int{}
}

// diffSide takes the prefix off one half of a head, inside the quotes if it has them.
func diffSide(half, prefix string) string {
	if rest, ok := strings.CutPrefix(half, `"`+prefix); ok {
		return `"` + rest
	}
	return strings.TrimPrefix(half, prefix)
}

// missingFromDiff says what a raw diff lacks, or "" when it lacks nothing. A forge can answer 200 and
// stop early, and nothing in the answer says so.
//
// Every file that the forge lists for the change must be there. And each file that is there must be
// whole: its hunks are exactly those of the list, or they turn the old content into one with the id that
// the diff names. The second counts where the list has no text, or pairs the files in another way than
// the diff: GitLab's list finds renames that Git shows as a deleted and a new file.
//
// content gives an old content by its id. moved says whether a file is the same under both names.
func missingFromDiff(raw string, files []ChangedFile, content func(id string) ([]byte, error), moved func(from, to string) (bool, error)) (string, error) {
	sections, whole := diffSections(raw)
	if !whole {
		return "the text stops in the middle of a change", nil
	}
	before, after := map[string]bool{}, map[string]bool{}
	for _, s := range sections {
		before[s.from] = before[s.from] || !s.added
		after[s.to] = after[s.to] || !s.deleted
	}
	listed := map[[3]string]bool{}
	edited, same := map[[2]string]bool{}, map[[2]string]bool{} // what the list says of a pair of names, if it does
	path := map[string]string{}
	for _, f := range files {
		from, to := f.Filename, f.Filename
		if f.PreviousFilename != "" {
			from = f.PreviousFilename
		}
		// GitLab can call a file renamed and deleted: it then has one name.
		gone := f.Status == "removed" || f.PreviousFilename == f.Filename
		if f.Status != "added" && !before[gitSpelled(from)] {
			return fmt.Sprintf("%q is not in it", from), nil
		}
		if !gone && !after[gitSpelled(to)] {
			return fmt.Sprintf("%q is not in it", to), nil
		}
		pair := [2]string{gitSpelled(from), gitSpelled(to)}
		path[pair[0]], path[pair[1]] = from, to
		if strings.HasPrefix(f.Patch, "@@") {
			listed[[3]string{pair[0], pair[1], f.Patch}] = true
			edited[pair] = true
		}
		same[pair] = f.Patch == "" && !f.PatchAbsent
	}
	for i, s := range sections {
		pair := [2]string{s.from, s.to}
		// After the lines of a new mode the text can stop short of the edits, so the list must have none.
		if listed[[3]string{s.from, s.to, s.patch}] || s.new == "" && s.mode && same[pair] {
			continue
		}
		ok, err := s.whole(content)
		if err != nil {
			return "", fmt.Errorf("the old content of %q: %w", s.from, err)
		}
		// The same lines in another order are 100% alike too. So after the names of a moved file the text can
		// stop short of its edits: only the last file can lack them, and only if the list does not rule it out.
		if ok && s.new == "" {
			ok = !edited[pair]
			if ok && !same[pair] && i == len(sections)-1 {
				if ok, err = moved(path[s.from], path[s.to]); err != nil {
					return "", fmt.Errorf("whether %q only moved: %w", s.to, err)
				}
			}
		}
		if !ok {
			return fmt.Sprintf("changes of %q are not in it", s.to), nil
		}
	}
	return "", nil
}

// whole says whether a file's section has everything that Git writes for it. content gives the old
// content of a file by its id.
func (s diffSection) whole(content func(id string) ([]byte, error)) (bool, error) {
	none := func(id string) bool { return strings.Trim(id, "0") == "" }
	switch {
	case s.binary:
		return true, nil // Git says no more than that it differs
	case s.new == "":
		return s.moved, nil
	case none(s.new) && submodule(s.patch, '-', s.old):
		return true, nil
	case none(s.new):
		text, ok := patched(nil, s.patch, '-')
		return ok && hasGitID(text, s.old), nil
	case s.patch == "" && !none(s.old):
		return false, nil
	}
	if submodule(s.patch, '+', s.new) {
		return true, nil
	}
	var old []byte
	if !none(s.old) {
		var err error
		if old, err = content(s.old); err != nil {
			return false, err
		}
	}
	text, ok := patched(old, s.patch, '+')
	return ok && hasGitID(text, s.new), nil
}

// submodule: it has no content here, its line is the id.
func submodule(patch string, sign byte, id string) bool {
	return strings.Contains("\n"+patch, "\n"+string(sign)+"Subproject commit "+id+"\n")
}

// patched applies hunks to a text. add is the sign of the lines that it gains: with '-' and no text,
// that is the content of a deleted file.
func patched(old []byte, patch string, add byte) (text []byte, ok bool) {
	lines := strings.SplitAfter(string(old), "\n")
	at, wrote := 0, false
	for line := range strings.Lines(patch) {
		switch sign := line[0]; sign {
		case '@':
			m := hunkHead.FindStringSubmatch(line)
			if m == nil {
				return nil, false
			}
			start, _ := strconv.Atoi(m[1])
			if m[2] != "0" { // a hunk without old lines names the line before it
				start--
			}
			if add == '-' {
				start = 0
			}
			if start < at || start > len(lines) {
				return nil, false
			}
			text = append(text, strings.Join(lines[at:start], "")...)
			at = start
		case '\\':
			if wrote {
				if len(text) == 0 { // a second such line, which Git does not write
					return nil, false
				}
				text = text[:len(text)-1]
			}
		default:
			if wrote = sign == add || sign == ' '; wrote {
				text = append(text, line[1:]...)
			}
			if sign != add {
				at++
			}
		}
	}
	if at > len(lines) {
		return nil, false
	}
	return append(text, strings.Join(lines[at:], "")...), true
}

// hasGitID says whether Git gives a content this id. The length of the id tells the hash.
func hasGitID(content []byte, id string) bool {
	switch len(id) {
	case sha1.Size * 2:
		return verifierBlobID(sha1.New, content) == id
	case sha256.Size * 2:
		return verifierBlobID(sha256.New, content) == id
	}
	return false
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
