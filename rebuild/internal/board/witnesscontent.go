package board

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// What a version 2 witness holds a row to: the files the brief says it reads, or every file when it says nothing.

const (
	scopeDeclared = "declared"
	scopeWhole    = "whole-tree"
	absentInput   = "absent"
	pinFile       = "plugins/assay/paired-versions.yaml"
)

var (
	inputsPathRe = regexp.MustCompile(`^[A-Za-z0-9._@+-]+(/[A-Za-z0-9._@+-]+)*/?$`)
	spanRe       = regexp.MustCompile("`([^`]*)`")
	moduleFiles  = strings.Fields("go.mod go.sum go.work go.work.sum package.json package-lock.json pnpm-lock.yaml yarn.lock " +
		"Cargo.toml Cargo.lock pyproject.toml uv.lock poetry.lock")
)

// declaredInputs reads a Context section's `inputs:` list. A list it cannot read in full counts as none.
func declaredInputs(context string) (entries []string, found bool, problem string) {
	lines := strings.Split(normalizeLF([]byte(context)), "\n")
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "inputs:") })
	if at < 0 {
		return nil, false, ""
	}
	var values []string
	inline := strings.TrimSpace(strings.TrimPrefix(lines[at], "inputs:"))
	if inline != "" {
		values = append(values, inline)
	}
	for _, l := range lines[at+1:] {
		text := strings.TrimSpace(l)
		item := strings.HasPrefix(text, "- ") || strings.HasPrefix(text, "* ")
		switch {
		case item && inline != "":
			return nil, false, "`inputs:` has both an inline value and list items"
		case item:
			values = append(values, text[2:])
			continue
		case text != "" && l != text && len(values) > 0:
			values[len(values)-1] += " " + text
			continue
		}
		break
	}
	if len(values) == 0 {
		return nil, false, "`inputs:` names no entry"
	}
	var board []string
	for _, val := range values {
		val, _, _ = strings.Cut(val, "—")
		if strings.Count(val, "`")%2 != 0 {
			return nil, false, "`inputs:` has an unclosed backtick"
		}
		var words []string
		for _, m := range spanRe.FindAllStringSubmatch(val, -1) {
			words = append(words, m[1])
		}
		words = append(words, strings.FieldsFunc(spanRe.ReplaceAllString(val, " "), func(r rune) bool { return strings.ContainsRune(",; \t", r) })...)
		for _, word := range words {
			if word = strings.TrimSpace(word); word == "" {
				continue
			}
			word = strings.TrimPrefix(word, "./")
			bare := strings.TrimSuffix(word, "/")
			switch {
			case !inputsPathRe.MatchString(word):
				return nil, false, fmt.Sprintf("`inputs:` entry %q is not a literal repo-relative path (globs, braces, backslashes, absolute paths and prose are not read)", word)
			case slices.ContainsFunc(strings.Split(bare, "/"), func(seg string) bool { return in(seg, ".", "..") }):
				return nil, false, fmt.Sprintf("`inputs:` entry %q climbs out of or names its own directory", word)
			case bookkeeping(word) || bookkeeping(bare):
				board = append(board, word)
			default:
				addOnce(&entries, word)
			}
		}
	}
	slices.Sort(entries)
	if len(board) > 0 {
		problem = "`inputs:` names bookkeeping path(s) " + strings.Join(board, ", ") + " (STATUS.md and docs/streams/** are never inputs)"
	}
	return entries, len(entries) > 0, problem
}

// fileTree is a listing: every blob, link and submodule by path.
type fileTree map[string]treeEntry

func (g *gitReader) files(tree, under string, out fileTree) {
	for name, e := range g.entries(tree) {
		if e.dir {
			g.files(e.id, under+name+"/", out)
		} else {
			out[under+name] = e
		}
	}
}

// treeAt lists a commit; ok is false when it cannot be read whole.
func (g *gitReader) treeAt(commit string) (t fileTree, ok bool) {
	c := g.commit(commit)
	if c == nil {
		return nil, false
	}
	t = fileTree{}
	if g.damaged(func() { g.files(c.tree, "", t) }) {
		return nil, false
	}
	return t, true
}

func (t fileTree) isDir(p string) bool {
	for name := range t {
		if strings.HasPrefix(name, strings.TrimSuffix(p, "/")+"/") {
			return true
		}
	}
	return false
}

// sum is a digest of the whole tree but the board's own files.
func (t fileTree) sum() string {
	var b strings.Builder
	for _, p := range sortedPaths(t) {
		if !bookkeeping(p) {
			b.WriteString(t[p].mode + " " + t[p].id + " " + p + "\n")
		}
	}
	return hexSum(b.String())
}

// heldPaths are the files a witness must name: the declared ones, and those that shape any build of them.
func (t fileTree) heldPaths(declared []string) (inputs, implicit []string) {
	read, shape, dirs := map[string]bool{}, map[string]bool{pinFile: true}, map[string]bool{}
	for _, d := range declared {
		if !strings.HasSuffix(d, "/") {
			read[d] = true
			continue
		}
		for p := range t {
			if strings.HasPrefix(p, d) && !bookkeeping(p) {
				read[p] = true
			}
		}
	}
	for p := range read {
		for d := path.Dir(p); ; d = path.Dir(d) {
			if dirs[d] = true; d == "." {
				break
			}
		}
	}
	for p := range t {
		name := path.Base(p)
		if dirs[path.Dir(p)] && (slices.Contains(moduleFiles, name) || strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt")) {
			shape[p] = true
		}
	}
	return sortedPaths(read), sortedPaths(shape)
}

func attributeSum(lines []string) string {
	text := ""
	for _, l := range slices.Sorted(slices.Values(lines)) {
		text += l + "\n"
	}
	return hexSum(text)
}

// attributes is what gitattributes say of each path at a commit.
func (g *gitReader) attributes(rev string, paths []string) (map[string][]string, bool) {
	attrs := map[string][]string{}
	if len(paths) == 0 {
		return attrs, true
	}
	cmd := g.command("-c", "core.attributesFile="+os.DevNull, "check-attr", "-a", "-z", "--stdin", "--source="+rev)
	cmd.Env = append(cmd.Environ(), "GIT_ATTR_NOSYSTEM=1")
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	out, err := cmd.Output()
	f := nulFields(string(out))
	if err != nil || len(f)%3 != 0 {
		return nil, false
	}
	for ; len(f) > 0; f = f[3:] {
		attrs[f[0]] = append(attrs[f[0]], f[1]+": "+f[2])
	}
	return attrs, true
}

func nulFields(s string) []string { return strings.FieldsFunc(s, func(r rune) bool { return r == 0 }) }

// digests is what a witness made of this tree would record.
type digests struct {
	Scope      string            `json:"scope"`
	Inputs     map[string]string `json:"inputs"`
	Implicit   map[string]string `json:"implicit"`
	Attributes map[string]string `json:"attributes"`
	TreeDigest string            `json:"tree_digest,omitempty"`
}

type rowDigest struct {
	Schema int    `json:"schema"`
	Brief  string `json:"brief"`
	Rev    string `json:"rev"`
	digests
	Dirty   []string `json:"dirty_paths,omitempty"`
	Row     string   `json:"row,omitempty"`
	Command string   `json:"command_sha256,omitempty"`
	Expect  string   `json:"expect_sha256,omitempty"`
	Class   string   `json:"class_sha256,omitempty"`
	Note    string   `json:"inputs_note,omitempty"`
}

// overlay is the listing as the working tree has it, with the paths that are not as committed.
func (g *gitReader) overlay(committed fileTree) (t fileTree, dirty []string, err error) {
	var paths []string
	for _, p := range sortedPaths(committed) {
		if _, gone := os.Lstat(filepath.Join(g.root, filepath.FromSlash(p))); gone == nil {
			paths = append(paths, p)
		}
	}
	untracked, err := g.asked("ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, nil, fmt.Errorf("cannot list untracked files: %v", err)
	}
	paths = append(paths, nulFields(untracked)...)
	var hashes []byte
	if len(paths) > 0 {
		cmd := g.command("-c", "core.attributesFile="+os.DevNull, "hash-object", "--stdin-paths")
		cmd.Env = append(cmd.Environ(), "GIT_ATTR_NOSYSTEM=1")
		cmd.Stdin = strings.NewReader(strings.Join(paths, "\n") + "\n")
		hashes, err = cmd.Output()
	}
	ids := strings.Fields(string(hashes))
	if err != nil || len(ids) != len(paths) || slices.ContainsFunc(paths, func(p string) bool { return strings.Contains(p, "\n") }) {
		return nil, nil, fmt.Errorf("cannot hash the working tree")
	}
	t = fileTree{}
	for i, p := range paths {
		was, tracked := committed[p]
		if was.id != ids[i] {
			dirty = append(dirty, p)
		}
		if !tracked {
			was.mode = "100644"
		}
		t[p] = treeEntry{id: ids[i], mode: was.mode}
	}
	for p := range committed {
		if _, there := t[p]; !there {
			dirty = append(dirty, p)
		}
	}
	slices.Sort(dirty)
	return t, slices.Compact(dirty), nil
}

// asked runs a git command whose failure is told with git's own words.
func (g *gitReader) asked(args ...string) (string, error) {
	var said bytes.Buffer
	cmd := g.command(args...)
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(said.String()))
	}
	return string(out), nil
}

// WitnessDigest prints the digests a version 2 witness of a brief's row would carry.
func WitnessDigest(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("witnessdigest", stderr)
	brief := flags.String("brief", "", "brief file whose declared inputs are digested (a relative path resolves against --root)")
	root := flags.String("root", ".", "repository root")
	rev := flags.String("rev", "", "revision to digest (default HEAD); the brief is read at the same revision")
	worktree := flags.Bool("worktree", false, "digest the working tree (HEAD overlaid with working-tree blob ids) and report dirty_paths; the brief is read from its working file")
	row := flags.String("row", "", "Verify row id: also print that row's command/expect/class digests")
	asJSON := flags.Bool("json", false, "print the JSON document (required)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	out, err := func() (*rowDigest, error) {
		switch {
		case !*asJSON:
			return nil, fmt.Errorf("--json is required (the only output form)")
		case *brief == "":
			return nil, fmt.Errorf("--brief <path> is required")
		case *worktree && *rev != "":
			return nil, fmt.Errorf("--rev and --worktree are alternatives; pass one")
		}
		return digestRow(*root, *brief, *rev, *row, *worktree)
	}()
	if err != nil {
		fmt.Fprintf(stderr, "statusgen witnessdigest: could-not-check: %v\n", err)
		return 2
	}
	text, _ := json.MarshalIndent(out, "", "  ")
	fmt.Fprintln(stdout, string(text))
	return 0
}

func digestRow(root, brief, rev, row string, worktree bool) (*rowDigest, error) {
	v := NewView(root, LoadConfig(false), Options{})
	git := v.strict()
	defer git.close()
	if rev == "" {
		rev = "HEAD"
	}
	sha, err := git.asked("rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("revision %q does not name a commit: %v", rev, err)
	}
	sha = strings.TrimSpace(sha)
	file := brief
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	if !worktree {
		abs, err1 := filepath.Abs(file)
		top, err2 := filepath.Abs(root)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("cannot resolve %s against %s", brief, root)
		}
		rel, err := filepath.Rel(top, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil, fmt.Errorf("%s lies outside the root", brief)
		}
		kind, text, err := git.object(sha + ":" + filepath.ToSlash(rel))
		if err != nil || kind != "blob" {
			return nil, fmt.Errorf("%s does not exist at %s", filepath.ToSlash(rel), rev)
		}
		file = abs
		v.files[file] = fileRead{data: text}
	}
	bf, err := v.brief(file)
	if err != nil {
		return nil, err
	}
	if bf == nil {
		return nil, fmt.Errorf("%s is not a schema: brief-v1 file", brief)
	}
	num, named := briefNum(file)
	if !named {
		return nil, fmt.Errorf("%s is not a brief-<NN>[-slug].md file", brief)
	}
	out := &rowDigest{Schema: 2, Brief: filepath.Base(filepath.Dir(file)) + "/" + num, Rev: sha}
	declared, found, note := declaredInputs(briefdoc.Section(bf.Body, "Context", true))
	tree, ok := git.treeAt(sha)
	if !ok {
		return nil, fmt.Errorf("cannot list the tree at %s", sha)
	}
	if out.Note = note; worktree {
		out.Rev = "worktree"
		if tree, out.Dirty, err = git.overlay(tree); err != nil {
			return nil, err
		}
	}
	out.digests = digests{scopeDeclared, map[string]string{}, map[string]string{}, map[string]string{}, ""}
	if !found {
		out.Scope, out.TreeDigest = scopeWhole, tree.sum()
	}
	id := func(p string) string {
		if e, there := tree[p]; there {
			return e.id
		}
		return absentInput
	}
	inputs, implicit := tree.heldPaths(declared)
	attrs, ok := git.attributes(sha, inputs)
	if !ok {
		return nil, fmt.Errorf("cannot read attributes at %s", sha)
	}
	for _, p := range inputs {
		out.Inputs[p], out.Attributes[p] = id(p), attributeSum(attrs[p])
	}
	for _, p := range implicit {
		out.Implicit[p] = id(p)
	}
	if row == "" {
		return out, nil
	}
	for _, r := range compileRows(bf.Verify) {
		if r.ID == row {
			out.Row, out.Command, out.Expect, out.Class = r.ID, textSum(r.Command), textSum(r.Expect), textSum(r.ClassCell)
		}
	}
	if out.Row == "" {
		return nil, fmt.Errorf("%s has no Verify row %q", out.Brief, row)
	}
	return out, nil
}
