package board

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

const (
	migrateRefused = 5
	migrateUsage   = 2
)

// Migrate is `statusgen migrate <target> [--dry-run] [--root DIR]`. It works offline, and a second run changes nothing.
func Migrate(args []string, stdout, stderr io.Writer) int {
	const known = "(defined: brief-v1-to-v2, gitlab-anchors)"
	if len(args) == 0 {
		fmt.Fprintln(stderr, "statusgen migrate: a migration target is required", known)
		return migrateUsage
	}
	if !in(args[0], "brief-v1-to-v2", "gitlab-anchors") {
		fmt.Fprintf(stderr, "statusgen migrate: unknown migration target %q %s\n", args[0], known)
		return migrateUsage
	}
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "tree root to migrate")
	dryRun := fs.Bool("dry-run", false, "preview only; write nothing")
	if fs.Parse(args[1:]) != nil {
		return migrateUsage
	}
	if args[0] == "gitlab-anchors" {
		return migrateAnchors(*root, *dryRun, stdout, stderr)
	}
	m := migration{root: *root, dryRun: *dryRun, out: stdout}
	if err := m.run(); err != nil {
		fmt.Fprintf(stderr, "statusgen migrate: %v\n", err)
		return migrateRefused
	}
	return 0
}

func applyOrDry(dryRun bool) string {
	if dryRun {
		return "dry-run"
	}
	return "apply"
}

// migration takes a tree from brief-v1 to brief-v2: the briefs' frontmatter and the streams' generated tables.
type migration struct {
	root       string
	dryRun     bool
	out        io.Writer
	cell, self string
	changes    []string
}

func (m *migration) run() error {
	if err := m.readRegistry(); err != nil {
		return err
	}
	fmt.Fprintf(m.out, "statusgen migrate brief-v1-to-v2 (%s) — root %s, cell %s, repo %s\n", applyOrDry(m.dryRun), m.root, m.cell, m.self)
	briefs, err := m.briefs()
	if err != nil {
		return err
	}
	for _, path := range briefs {
		if err := m.rewrite(path, "rewrite brief-v1 → brief-v2 (schema, hierarchical id, version, id)", m.brief); err != nil {
			return err
		}
	}
	readmes, err := streamReadmes(m.root)
	if err != nil {
		return err
	}
	for _, path := range readmes {
		if err := m.rewrite(path, "wrap Briefs table in generated markers + add board: generated", markTable); err != nil {
			return err
		}
	}
	if !m.dryRun {
		if err := regenerateTables(m.root); err != nil {
			return fmt.Errorf("regen readmes: %v", err)
		}
	}
	lead := "  "
	if m.dryRun {
		lead = "  WOULD "
	}
	for _, c := range m.changes {
		fmt.Fprintln(m.out, lead+c)
	}
	switch n := len(m.changes); {
	case n == 0:
		fmt.Fprintln(m.out, "statusgen migrate: nothing to do (already brief-v2) — clean no-op")
	case m.dryRun:
		fmt.Fprintf(m.out, "statusgen migrate: %d file(s) WOULD change (dry-run wrote nothing)\n", n)
	default:
		fmt.Fprintf(m.out, "statusgen migrate: %d file(s) changed\n", n)
	}
	return nil
}

const registryFile = "docs/streams/graph-repos.yaml"

// readRegistry learns the cell and the tree's own alias, which every new id starts with; it never guesses between two.
func (m *migration) readRegistry() error {
	raw, err := os.ReadFile(filepath.Join(m.root, registryFile))
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("docs/streams/graph-repos.yaml is absent — the brief-v2 id form <cell>:<repo>:<stream>:<NN> cannot be minted without the alias registry; write docs/streams/graph-repos.yaml first (see the release note)")
	}
	if err != nil {
		return fmt.Errorf("cannot read %s: %v", registryFile, err)
	}
	var doc struct {
		Schema string `yaml:"schema"`
		Cell   string `yaml:"cell"`
		Self   string `yaml:"self"`
		Repos  map[string]struct {
			Cell        string `yaml:"cell"`
			Repo        string `yaml:"repo"`
			Unpublished bool   `yaml:"unpublished"`
		} `yaml:"repos"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("cannot parse %s: %v", registryFile, err)
	}
	if doc.Schema != "graph-repos-v1" {
		return fmt.Errorf("%s schema must be graph-repos-v1, got %q", registryFile, doc.Schema)
	}
	if doc.Cell == "" {
		return fmt.Errorf("%s cell must be non-empty", registryFile)
	}
	m.cell, m.self = doc.Cell, doc.Self
	if m.self != "" {
		if _, ok := doc.Repos[m.self]; !ok {
			return fmt.Errorf("%s self alias %q is not in repos", registryFile, m.self)
		}
		return nil
	}
	var published []string
	for alias, e := range doc.Repos {
		if e.Repo != "" && !e.Unpublished {
			published = append(published, alias)
		}
	}
	switch len(published) {
	case 0:
		return errors.New("docs/streams/graph-repos.yaml names no published repo alias to use as self — add a `self: <alias>` key naming this tree's own repo")
	case 1:
		m.self = published[0]
		return nil
	}
	return fmt.Errorf("docs/streams/graph-repos.yaml names %d published repo aliases (%s) — add a `self: <alias>` key naming this tree's own repo so the migration does not guess", len(published), strings.Join(published, ", "))
}

// rewrite applies an edit to one file and notes it; an edit that leaves the text alone is no change.
func (m *migration) rewrite(path, what string, edit func(path, content string) (string, error)) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("cannot read %s: %v", path, err)
	}
	next, err := edit(path, string(raw))
	if err != nil || next == string(raw) {
		return err
	}
	if !m.dryRun {
		if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
			return fmt.Errorf("cannot write %s: %v", path, err)
		}
	}
	at, err := filepath.Rel(m.root, path)
	if err != nil {
		at = path
	}
	m.changes = append(m.changes, at+": "+what)
	return nil
}

func (m *migration) briefs() (paths []string, err error) {
	err = filepath.WalkDir(filepath.Join(m.root, "docs", "streams"), func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if name := e.Name(); !e.IsDir() && strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("cannot walk docs/streams: %v", err)
	}
	return paths, nil
}

// frontLines splits a document at its frontmatter; ok is false when it has none, or one that never ends.
func frontLines(content string) (front, rest string, opened, ok bool) {
	if opened = strings.HasPrefix(content, "---\n") || strings.HasPrefix(content, "---\r\n"); !opened {
		return "", "", false, false
	}
	_, body, _ := strings.Cut(content, "\n")
	end := strings.Index(body, "\n---")
	if end < 0 {
		return "", "", true, false
	}
	return body[:end], body[end:], true, true
}

var shortBriefIDRe = regexp.MustCompile(`^brief:\s*([a-z0-9][a-z0-9-]*)/([0-9]+[a-z]?)\s*$`)

func (m *migration) brief(path, content string) (string, error) {
	front, rest, _, ok := frontLines(content)
	if !ok {
		return content, nil
	}
	lines := strings.Split(front, "\n")
	v1, version, id := false, false, false
	for i, l := range lines {
		l = strings.TrimSpace(l)
		version = version || strings.HasPrefix(l, "version:")
		id = id || strings.HasPrefix(l, "id:")
		if l == "schema: "+schemaV1 || l == `schema: "`+schemaV1+`"` {
			lines[i], v1 = "schema: "+schemaV2, true
		} else if at := shortBriefIDRe.FindStringSubmatch(l); at != nil {
			lines[i] = fmt.Sprintf("brief: %s:%s:%s:%s", m.cell, m.self, at[1], at[2])
		}
	}
	if !v1 {
		return content, nil
	}
	if !version {
		lines = append(lines, "version: 1")
	}
	if !id {
		fresh, err := newUUID()
		if err != nil {
			return "", fmt.Errorf("cannot mint id for %s: %v", path, err)
		}
		lines = append(lines, "id: "+fresh)
	}
	return "---\n" + strings.Join(lines, "\n") + rest, nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// streamReadmes are the README files of streams; a register has one too, but no table to generate.
func streamReadmes(root string) (paths []string, err error) {
	base := filepath.Join(root, "docs", "streams")
	entries, err := os.ReadDir(base)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("cannot read docs/streams: %v", err)
	}
	for _, e := range entries {
		path := filepath.Join(base, e.Name(), "README.md")
		if !e.IsDir() || briefdoc.ReservedRegisterNames[e.Name()] || !exists(path) {
			continue
		}
		if raw, err := os.ReadFile(path); err == nil && briefdoc.RegisterDeclaration.Match(raw) {
			continue
		}
		paths = append(paths, path)
	}
	return paths, nil
}

var (
	tableHeadRe  = regexp.MustCompile(`(?m)^\|\s*#\s*\|\s*Brief\s*\|`)
	boardFieldRe = regexp.MustCompile(`(?m)^board:\s*generated\s*$`)
)

// markTable puts the markers around a stream's brief table and says in the frontmatter that it is generated.
func markTable(path, content string) (string, error) {
	declared := boardFieldRe.MatchString(content)
	marked := strings.Contains(content, tableBegin) && strings.Contains(content, tableEnd)
	if declared && marked {
		return content, nil
	}
	head := tableHeadRe.FindStringIndex(content)
	if head == nil {
		return "", fmt.Errorf("%s: stream README has no recognisable Briefs table (a `| # | Brief | … |` header) to wrap in generated markers", path)
	}
	if !marked {
		n := 0
		lines := strings.Split(content[head[0]:], "\n")
		for n < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[n]), "|") {
			n++
		}
		table := strings.Join(lines[:n], "\n")
		content = content[:head[0]] + tableBegin + "\n" + table + "\n" + tableEnd + content[head[0]+len(table):]
	}
	if declared {
		return content, nil
	}
	front, rest, opened, ok := frontLines(content)
	if !opened {
		return "", fmt.Errorf("%s: stream README has no `---` frontmatter to add board: generated to", path)
	}
	if !ok {
		return "", fmt.Errorf("%s: stream README frontmatter is not closed with `---`", path)
	}
	return "---\n" + front + "\nboard: generated" + rest, nil
}

// boardAbove is the nearest directory, from start up, that holds docs/streams.
func boardAbove(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "docs", "streams")); err == nil && info.IsDir() {
			return dir, true
		}
		if filepath.Dir(dir) == dir {
			return "", false
		}
		dir = filepath.Dir(dir)
	}
}

func regenerateTables(root string) error {
	root, found := boardAbove(root)
	if !found {
		return nil
	}
	v := NewView(root, &Config{}, Options{})
	defer v.git.close()
	if err := v.load(); err != nil {
		return err
	}
	for _, s := range v.streams {
		if s.Board == "generated" {
			if _, err := v.rewriteTable(s); err != nil {
				return err
			}
		}
	}
	return nil
}

// rewriteTable brings a stream's generated table up to date in its README.
func (v *View) rewriteTable(s *Stream) (changed bool, err error) {
	path := s.Dir + "/README.md"
	raw, err := v.read(path)
	if err != nil {
		return false, err
	}
	before, region, after, ok := between(string(raw), tableBegin, tableEnd)
	if !ok {
		return false, fmt.Errorf("%s: board: generated but no %s / %s markers around the Briefs table", path, tableBegin, tableEnd)
	}
	return v.rewriteRegion(path, string(raw), before, v.renderTable(s, region), after)
}

// rewriteRegion writes a file with a new region between its markers, unless that is what it has.
func (v *View) rewriteRegion(path, was, before, region, after string) (changed bool, err error) {
	next := before + "\n" + region + "\n" + after
	if next == was {
		return false, nil
	}
	delete(v.files, path)
	err = os.WriteFile(path, []byte(next), 0o644)
	return err == nil, err
}
