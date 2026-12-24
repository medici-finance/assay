package board

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	fixtureMarker = ".statusgen-fixtures"
	streamsPrefix = "docs/streams/"
)

// fixtureScope is whether a directory may declare itself a fixture corpus: strictly below docs/streams.
func fixtureScope(dir string) bool {
	return strings.HasPrefix(dir, streamsPrefix) && len(dir) > len(streamsPrefix)
}

// fixturePath is whether a path lies in a directory that declares itself a fixture corpus.
func (v *View) fixturePath(rel string) bool {
	return fixtureUnder(rel, func(marker string) bool {
		return once(v, "fixture "+marker, func() bool { return exists(v.path(marker)) })
	})
}

func fixtureUnder(rel string, marked func(marker string) bool) bool {
	for dir := filepath.ToSlash(filepath.Dir(rel)); fixtureScope(dir); dir = filepath.ToSlash(filepath.Dir(dir)) {
		if marked(dir + "/" + fixtureMarker) {
			return true
		}
	}
	return false
}

// docFiles are the markdown files whose links are checked, and what the walk could not read.
func (v *View) docFiles() (files, unread []string) {
	type result struct{ files, unread []string }
	r := once(v, "docFiles", func() (r result) {
		if p := v.path("CLAUDE.md"); exists(p) {
			r.files = append(r.files, p)
		}
		_ = filepath.WalkDir(v.path("docs"), func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil && !os.IsNotExist(err):
				r.unread = append(r.unread, fmt.Sprintf("docs walk: %s: %v — could-not-check, the link lint's file set is a floor, not a total", p, err))
			case err != nil:
			case d.IsDir():
				if v.fixturePath(v.rel(p) + "/x") {
					return filepath.SkipDir
				}
			case strings.HasSuffix(p, ".md") && !v.generatedView(p):
				r.files = append(r.files, p)
			}
			return nil
		})
		return r
	})
	return r.files, r.unread
}

// generatedView is whether p is a register view this program writes, and so not a source.
func (v *View) generatedView(p string) bool {
	switch v.rel(p) {
	case "docs/streams/INTAKE.md":
		return v.intakeView() != ""
	case "docs/streams/FINDINGS.md":
		return v.findingsView() != ""
	}
	return false
}

// repoFiles are every file under the root but git's and vendored trees, by path.
func (v *View) repoFiles() ([]string, error) {
	type result struct {
		files []string
		err   error
	}
	r := once(v, "repoFiles", func() (r result) {
		r.err = filepath.WalkDir(v.root, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case !d.IsDir():
				r.files = append(r.files, v.rel(p))
			case d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == "vendor":
				return fs.SkipDir
			}
			return nil
		})
		slices.Sort(r.files)
		return r
	})
	return r.files, r.err
}

var fenceOpenRe = regexp.MustCompile("^(?:`{3,}|~{3,})")

// withoutCode blanks fenced blocks and inline code, keeping the lines.
func withoutCode(content string) string {
	lines := strings.Split(content, "\n")
	fence := ""
	for i, l := range lines {
		trimmed := strings.TrimLeft(l, " \t")
		if fence != "" {
			if rest, ok := strings.CutPrefix(trimmed, fence); ok && strings.Trim(rest, fence[:1]+" \t") == "" {
				fence = ""
			}
			lines[i] = ""
		} else if fence = fenceOpenRe.FindString(trimmed); fence != "" {
			lines[i] = ""
		} else {
			lines[i] = inlineCodeRe.ReplaceAllString(l, "")
		}
	}
	return strings.Join(lines, "\n")
}
