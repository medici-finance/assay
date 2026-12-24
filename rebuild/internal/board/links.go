package board

import (
	"bytes"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	docLinkRe  = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)
	codePathRe = regexp.MustCompile("`([A-Za-z0-9_./-]+\\.(?:md|yaml|yml|go|ts|sh))`")
	plannedRe  = regexp.MustCompile(`^ \((?:planned|new|future[^)]*)\)`)
	codeNameRe = regexp.MustCompile("`(" + `[A-Za-z0-9_.-]+_test\.go|Test[A-Za-z0-9_]+|func [A-Za-z0-9_]+` + ")`")
	funcDeclRe = regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)`)
)

func notAFile(target string) bool {
	return target == "" || strings.HasPrefix(target, "http") || target[0] == '#' || target[0] == '/' || strings.ContainsAny(target, "<>* ")
}

func (v *View) inside(path string) bool {
	rel, err := filepath.Rel(v.root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// checkedForPaths is whether a document's code spans are read as names of files and tests.
func (v *View) checkedForPaths(f string) bool {
	rel := v.rel(f)
	return rel == "CLAUDE.md" || strings.HasPrefix(rel, streamsPrefix) && !v.fixturePath(rel)
}

// movedToArchive is whether a path under docs/streams now exists under docs/archive.
func (v *View) movedToArchive(path string) bool {
	below, ok := strings.CutPrefix(v.rel(path), streamsPrefix)
	return ok && exists(v.path("docs/archive/"+below))
}

// nestedRoot is the nearest directory above f, below the root, that is itself a root of this program.
func (v *View) nestedRoot(f string) string {
	for dir := filepath.Dir(f); dir != filepath.Clean(v.root) && v.inside(dir) && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if exists(filepath.Join(dir, ".assay-versions")) || exists(filepath.Join(dir, "STATUS.md")) {
			return dir
		}
	}
	return ""
}

// releasedFragment is whether a changelog fragment was consumed by a release; unknown says why history could not tell.
func (v *View) releasedFragment(target string) (released bool, unknown string) {
	slug, ok := strings.CutPrefix(target, "changelog/")
	if !ok || !strings.HasSuffix(slug, ".md") || slug == "README.md" || strings.Contains(slug, "/") ||
		!exists(v.path("changelog/README.md")) || !exists(v.path("CHANGELOG.md")) {
		return false, ""
	}
	type history struct {
		names   string
		unknown string
	}
	h := once(v, "changelog history", func() history {
		unread := " — NOTE: this repo's git history was unreadable, so the consumed-release-fragment exemption (#722) could NOT be evaluated for this path; that is could-not-check, not a verdict"
		switch shallow, err := v.git.run("rev-parse", "--is-shallow-repository"); {
		case err == nil && strings.TrimSpace(shallow) == "true":
			return history{unknown: ` — NOTE: this checkout is a SHALLOW clone, so the consumed-release-fragment exemption (#722) could NOT be evaluated for this path; that is could-not-check, not a verdict — run on full history (actions/checkout fetch-depth: 0, or GIT_DEPTH "0" on GitLab) before treating the path as an authoring defect`}
		case err != nil || strings.TrimSpace(shallow) != "false":
			return history{unknown: unread}
		}
		names, err := v.git.run("log", "--pretty=format:", "--name-only", "--", "changelog/")
		if err != nil {
			return history{unknown: unread}
		}
		return history{names: "\n" + names + "\n"}
	})
	return strings.Contains(h.names, "\n"+target+"\n"), h.unknown
}

func links(v *View) (r report) {
	files, unread := v.docFiles()
	r.P = append(r.P, unread...)
	for _, f := range files {
		raw, err := v.read(f)
		if err != nil {
			r.prob("%s: %v", f, err)
			continue
		}
		rel, content := v.rel(f), string(raw)
		for _, m := range docLinkRe.FindAllStringSubmatch(withoutCode(content), -1) {
			target := strings.TrimSpace(m[1])
			if i := strings.Index(target, "#"); i > 0 {
				target = target[:i]
			}
			to := filepath.Join(filepath.Dir(f), target)
			if !notAFile(target) && v.inside(to) && !exists(to) && !v.movedToArchive(to) {
				r.prob("%s: dead link %q", rel, m[1])
			}
		}
		if !v.checkedForPaths(f) {
			continue
		}
		for _, m := range codePathRe.FindAllStringSubmatchIndex(content, -1) {
			target := content[m[2]:m[3]]
			if notAFile(target) || strings.HasPrefix(target, "../") || !strings.Contains(target, "/") ||
				plannedRe.MatchString(content[m[1]:]) || inRecord(content, m[0]) ||
				exists(v.path(target)) || exists(filepath.Join(filepath.Dir(f), target)) {
				continue
			}
			if nested := v.nestedRoot(f); nested != "" && exists(filepath.Join(nested, target)) || v.movedToArchive(v.path(target)) {
				continue
			}
			if released, unknown := v.releasedFragment(target); !released {
				r.prob("%s: backticked path %q does not exist — for a deliverable this brief will create, mark it `%s` (planned); for a sibling-repo file, prefix it ../<repo>/%s", rel, target, target, unknown)
			}
		}
	}
	return r
}

// inRecord is whether an offset lies in the first Evidence or proof section, which record the past.
func inRecord(content string, at int) bool {
	for _, heading := range []string{"## Evidence", "## Proof it can fail"} {
		inside, done := false, false
		for pos := 0; pos <= at && !done; {
			end := len(content)
			if i := strings.IndexByte(content[pos:], '\n'); i >= 0 {
				end = pos + i
			}
			line := strings.TrimSpace(content[pos:end])
			switch {
			case inside && strings.HasPrefix(line, "## "):
				done = true
			case inside && at <= end:
				return true
			case !inside && (line == heading || heading != "## Evidence" && strings.HasPrefix(line, heading+" ")):
				inside = true
			}
			pos = end + 1
		}
	}
	return false
}

// sourceNames are the file names of the tree and the functions its Go files declare.
type sourceNames struct {
	files, funcs map[string]bool
	err          error
}

func (v *View) sourceNames() *sourceNames {
	return once(v, "source names", func() *sourceNames {
		n := &sourceNames{files: map[string]bool{}, funcs: map[string]bool{}}
		n.err = filepath.WalkDir(v.root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			n.files[d.Name()] = true
			if !strings.HasSuffix(p, ".go") {
				return nil
			}
			src, err := v.read(p)
			for rest := src; ; {
				if m := funcDeclRe.FindSubmatch(rest); m != nil {
					n.funcs[string(m[1])] = true
				}
				i := bytes.Index(rest, []byte("\nfunc"))
				if i < 0 {
					return err
				}
				rest = rest[i+1:]
			}
		})
		return n
	})
}

func deadNames(v *View) (r report) {
	names := v.sourceNames()
	if names.err != nil {
		r.note("[id-dereference] "+"identifier dereference COULD-NOT-CHECK: the source tree could not be indexed (%v) — the check declines rather than passing; absence of evidence is not evidence of absence (docs/three-state-instrument-rule.md)", names.err)
		return r
	}
	files, _ := v.docFiles()
	for _, f := range files {
		if !v.checkedForPaths(f) {
			continue
		}
		raw, err := v.read(f)
		if err != nil {
			r.note("[id-dereference] "+"%v: identifier dereference COULD-NOT-CHECK: %v", f, err)
			continue
		}
		content := string(raw)
		for _, m := range codeNameRe.FindAllStringSubmatchIndex(content, -1) {
			name := content[m[2]:m[3]]
			known := names.funcs[strings.TrimPrefix(name, "func ")]
			if strings.HasSuffix(name, "_test.go") {
				known = names.files[name]
			}
			if !known && !plannedRe.MatchString(content[m[1]:]) {
				r.note("[id-dereference] "+"%s: named identifier `%s` resolves against no file or declaration in the tree — this check resolves the NAME only (not that the test passes or the function behaves as described). If this is a name the brief is about to create, mark it `%s` (planned)", v.rel(f), name, name)
			}
		}
	}
	return r
}
