// Package importer converts what a brief asks into check files: the checks in its front
// matter or, where it has none there, the rows of its Verify table. It converts only what it
// understands in full; every other row is listed with a reason. Below, a row is either.
package importer

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/fact"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
)

// DeliveryAPIVersion is the format of delivery.yaml.
const DeliveryAPIVersion = "assay.dev/delivery/v1"

// Unconverted is the file, beside a brief's checks, that lists the rows with no check.
// While it exists the checks do not cover the brief.
const Unconverted = "unconverted.json"

// DefaultTools is the list of programs in the runner image.
//
//go:embed tools.txt
var DefaultTools string

// ParseTools reads a tool list.
func ParseTools(text string) map[string]bool {
	tools := map[string]bool{}
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			tools[l] = true
		}
	}
	return tools
}

// Sibling is a repository a check may read beside its own.
type Sibling struct {
	Repo string // owner/name
	At   string // pin:<file> or main
	Dir  string // a checkout, read for go.mod files only
}

// Importer holds what the briefs themselves do not say.
type Importer struct {
	Repo     string // owner/name of the repository the brief is in
	Root     string // its checkout
	Siblings map[string]Sibling
	Tools    map[string]bool
	Image    string
	Timeout  time.Duration
	Guards   map[string]string // row -> why its check may already pass at the base
	Amend    map[string]Amendment

	// textOnly reads nothing but the row: no go.mod files, and no list of tools.
	textOnly bool
}

// Amendment replaces a row's command or expectation, for a row that is wrong or
// cannot be read as it stands. The check says that it was amended, and why.
type Amendment struct {
	Command string `json:"command,omitempty"`
	Expect  string `json:"expect,omitempty"`
	Reason  string `json:"reason"`
}

// Reason is why a row was not converted.
type Reason struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// Row is a Verify row with no check.
type Row struct {
	ID      string   `json:"row"`
	Digest  string   `json:"digest"`
	Reasons []Reason `json:"reasons"`
}

// Result is what one brief gave.
type Result struct {
	Dir     string            // where the files belong, relative to the repository root
	Files   map[string][]byte // check files by name
	Skipped []Row
	Main    []string // check ids with a source at main, for want of a pin
}

var (
	briefRE = regexp.MustCompile(`^docs/streams/([A-Za-z0-9][A-Za-z0-9._-]*)/brief-([0-9]+[a-z]*)-[^/]*\.md$`)
	rowRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	shaRE   = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// tableRow is one line of a numbered table, or of a table statusgen's reader knows.
type tableRow struct {
	id     string // "" if the line has none
	digest string
	parsed *briefdoc.VerificationRow // nil if that reader leaves the line out
	typed  *fact.Check               // set instead when the row is a check in the front matter
}

// verifyRows reads the checks of the front matter or the table of the Verify section. A brief
// with both is refused: nobody could tell which of the two decides.
func verifyRows(text string) ([]tableRow, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var checks []fact.Check
	typed := false
	if first, _, _ := strings.Cut(text, "\n"); strings.TrimSpace(first) == "---" {
		var err error
		if checks, typed, err = briefdoc.Checks(text); err != nil {
			return nil, fmt.Errorf("the front matter cannot be read: %w", err)
		}
		_, text, _ = briefdoc.Split(text)
	}
	rows := tableRows(text)
	switch {
	case typed && slices.ContainsFunc(rows, func(r tableRow) bool { return r.parsed != nil }):
		return nil, errors.New("the brief has checks in its front matter and in a Verify table: keep one")
	case typed:
		rows = nil
		for _, c := range checks {
			rows = append(rows, tableRow{id: c.ID, digest: digest("check", c.Hash()), typed: &c})
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("the brief has no checks in its front matter and no row in a Verify section")
	}
	return rows, nil
}

// tableRows reads the Verify section with statusgen's own reader, one line at a time, so
// that a line the reader leaves out is still seen: one with no command and no expectation,
// or one in a numbered table whose columns have other names.
func tableRows(text string) (rows []tableRow) {
	header, num := "", -1
	for _, line := range strings.Split(briefdoc.Section(text, "Verify", true), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case !strings.HasPrefix(line, "|"):
			header = ""
			continue
		case header == "":
			header = line
			num = slices.IndexFunc(briefdoc.SplitRowEscaped(line), func(c string) bool { return strings.TrimSpace(c) == "#" })
			continue
		case strings.Trim(line, "|:- \t") == "":
			continue
		}
		if known := briefdoc.CompileVerification(header + "\n" + line); len(known) == 1 {
			r := known[0]
			row := tableRow{digest: digest(r.CommandCell, r.Expect, r.ClassCell, r.EnvCell, r.ShellCell), parsed: &r}
			if r.Numbered {
				row.id = r.ID
			}
			rows = append(rows, row)
		} else if cells := briefdoc.SplitRowEscaped(line); num >= 0 {
			row := tableRow{digest: digest(line)}
			if num < len(cells) {
				row.id = briefdoc.NormalizeRowID(cells[num])
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func digest(cells ...string) string {
	h := sha256.New()
	for _, c := range cells {
		_, _ = fmt.Fprintf(h, "%q\n", c)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// identified returns the rows of a brief whose every row can be told apart.
func identified(text string) ([]tableRow, error) {
	rows, err := verifyRows(text)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, r := range rows {
		switch {
		case !rowRE.MatchString(r.id):
			return nil, fmt.Errorf("row %d of the Verify table: its number %q is missing or not a plain name", i+1, r.id)
		case seen[r.id]:
			return nil, fmt.Errorf("two Verify rows have the number %q", r.id)
		}
		seen[r.id] = true
	}
	return rows, nil
}

// RowIDs returns the id of every Verify row of a brief, in order. text is the whole file.
func RowIDs(text string) ([]string, error) {
	rows, err := identified(text)
	var ids []string
	for _, r := range rows {
		ids = append(ids, r.id)
	}
	return ids, err
}

// RowDigests returns the digest of every Verify row of a brief by id. It covers the
// Command, Expect, Class, Env and Shell cells: a row that becomes a person's to judge
// has changed too.
func RowDigests(text string) (map[string]string, error) {
	rows, err := identified(text)
	if err != nil {
		return nil, err
	}
	digests := map[string]string{}
	for _, r := range rows {
		digests[r.id] = r.digest
	}
	return digests, nil
}

// Origin is a check's converted-from. A check whose own value differs from the one its
// brief gives today was made from another text.
func Origin(brief, row, digest string) string { return brief + "#" + row + "@" + digest }

// Import converts the brief at file, a path relative to the repository root.
func (im *Importer) Import(file, text string) (Result, error) {
	m := briefRE.FindStringSubmatch(file)
	if m == nil {
		return Result{}, fmt.Errorf("%s is not docs/streams/<stream>/brief-<NN>-<name>.md", file)
	}
	rows, err := verifyRows(text)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", file, err)
	}
	res := Result{Dir: "docs/streams/" + m[1] + "/checks/" + m[2], Files: map[string][]byte{}}
	uses := map[string]int{}
	for _, r := range rows {
		uses[r.id]++
	}
	for id, a := range im.Amend {
		if uses[id] == 0 || strings.TrimSpace(a.Reason) == "" || a.Command == "" && a.Expect == "" {
			return Result{}, fmt.Errorf("%s: the amendment of row %q names no such row, gives no reason, or changes nothing", file, id)
		}
	}
	for _, r := range rows {
		c, why := im.convert(r)
		switch {
		case !rowRE.MatchString(r.id) || uses[r.id] > 1:
			why = []Reason{{"id", "the row's number is missing, used twice, or not a plain name"}}
		case len(why) == 0:
			c.ID, c.RowDigest, c.ConvertedFrom = m[1]+"/"+m[2]+"#"+r.id, r.digest, Origin(file, r.id, r.digest)
			if err := lint(c); err != nil {
				why = []Reason{{"invalid", strings.ReplaceAll(err.Error(), "\n", "; ")}}
			}
		}
		if len(why) > 0 {
			res.Skipped = append(res.Skipped, Row{r.id, r.digest, why})
			continue
		}
		raw, err := yaml.Marshal(c)
		if err != nil {
			return Result{}, err
		}
		res.Files[r.id+".yaml"] = raw
		if slices.ContainsFunc(c.Sources, func(s v1alpha1.CheckSource) bool { return s.At == "main" }) {
			res.Main = append(res.Main, c.ID)
		}
	}
	return res, nil
}

// Differs converts a check's row again, with the code Import uses, and says what in the
// check is not what the row gives; "" if nothing is. Not compared is what a row does not
// say: the image, timeout, resources, triggers and Go modules, and where a sibling's commit
// comes from. A changed importer can make a check differ until it is imported again.
func Differs(c v1alpha1.Check, brief string) (string, error) {
	rows, err := identified(brief)
	if err != nil {
		return "", err
	}
	_, id, _ := strings.Cut(c.ID, "#")
	i := slices.IndexFunc(rows, func(r tableRow) bool { return r.id == id })
	if i < 0 || len(c.Sources) == 0 {
		return "", fmt.Errorf("the brief has no row %q, or the check no source", id)
	}
	im := &Importer{Repo: c.Sources[0].Repo, Siblings: map[string]Sibling{}, Guards: map[string]string{id: c.GuardReason}, textOnly: true}
	for _, s := range c.Sources[1:] {
		im.Siblings[path.Base(s.Repo)] = Sibling{Repo: s.Repo, At: s.At}
	}
	again, why := im.convert(rows[i])
	if len(why) > 0 {
		return "the row cannot be converted: " + why[0].Detail, nil
	}
	var parts []string
	for _, p := range []struct {
		name string
		of   func(v1alpha1.Check) any
	}{
		{"lane", func(c v1alpha1.Check) any { return c.Lane }},
		{"run", func(c v1alpha1.Check) any {
			return v1alpha1.CheckRun{Argv: c.Run.Argv, Shell: c.Run.Shell, Env: c.Run.Env}
		}},
		{"expect", func(c v1alpha1.Check) any { return c.Expect }},
		{"discriminates", func(c v1alpha1.Check) any { return c.Discriminates }},
		{"fixtures", func(c v1alpha1.Check) any { return append([]v1alpha1.Fixture{}, c.Fixtures...) }},
		{"sources", func(c v1alpha1.Check) any {
			s := slices.Clone(c.Sources)
			for i := range s {
				s[i].Modules = nil
			}
			return s
		}},
	} {
		// As JSON, so that an absent list and an empty one are the same.
		a, errA := json.Marshal(p.of(c))
		b, errB := json.Marshal(p.of(again))
		if err := errors.Join(errA, errB); err != nil {
			return "", err
		}
		if !bytes.Equal(a, b) {
			parts = append(parts, p.name)
		}
	}
	return strings.Join(parts, ", "), nil
}

// convert applies the row's amendment, if there is one, and reads the result.
func (im *Importer) convert(t tableRow) (v1alpha1.Check, []Reason) {
	if t.parsed == nil && t.typed == nil {
		return v1alpha1.Check{}, []Reason{{"command", "the row is empty, or its table has no Command column"}}
	}
	var amended []string
	a := im.Amend[t.id]
	if a.Command != "" {
		amended = append(amended, "command")
	}
	if a.Expect != "" {
		amended = append(amended, "expect")
	}
	var q question
	if t.typed != nil {
		q = im.typed(*t.typed, a)
	} else {
		q = cells(*t.parsed, a)
	}
	c, why := im.build(t.id, q)
	c.Intent = strings.TrimSpace(q.intent)
	if len(amended) > 0 {
		c.Amended = strings.Join(amended, " and ") + ": " + strings.TrimSpace(a.Reason)
	}
	return c, why
}

// lint runs the controller's own validation with stand-in commits.
func lint(c v1alpha1.Check) error {
	sha := strings.Repeat("a", 40)
	s := v1alpha1.VerifyRunSpec{Check: c, Image: c.Image + "@sha256:" + strings.Repeat("0", 64), Purpose: credit.BackfillMain,
		Delivery: v1alpha1.Delivery{Base: strings.Repeat("b", 40), Head: sha}}
	for _, src := range c.Sources {
		s.Sources = append(s.Sources, v1alpha1.ResolvedSource{Repo: src.Repo, Commit: sha})
	}
	var err error
	if s.SpecDigest, err = check.Digest(c); err != nil {
		return err
	}
	name, err := check.Name(s)
	if err != nil {
		return err
	}
	return check.Validate(name, s)
}

// question is a row in the terms of a check. command is empty when the row has none to run.
type question struct {
	command, intent string
	want            expectation
	repos           []string // directories under /src that it says it reads
	timeout         time.Duration
	why             []Reason // why it cannot be converted
}

func (q *question) no(kind, format string, a ...any) {
	q.why = append(q.why, Reason{kind, fmt.Sprintf(format, a...)})
}

func (q *question) expect(cell string) {
	var err error
	if q.want, err = readExpect(cell); err != nil {
		q.no("expect", "%v", err)
	}
}

// cells reads a row of a table.
func cells(r briefdoc.VerificationRow, a Amendment) question {
	q := question{command: strings.ReplaceAll(r.Command, `\|`, "|"), intent: strings.ReplaceAll(r.Expect, `\|`, "|")}
	expect := cmp.Or(a.Expect, q.intent)
	if a.Command != "" {
		q.command, r.ProseLed = a.Command, ""
	}
	switch r.ExecClass {
	case "", "check", "check:ci":
	case "gate:human":
		q.no("person", "class %s: a person decides", r.ExecClass)
	case "gate:model":
		q.no("model", "class %s: a model decides", r.ExecClass)
	case "check:cluster":
		q.no("live", "class %s: needs a live cluster", r.ExecClass)
	default:
		q.no("command", "unknown class %q", r.ExecClass)
	}
	if env := briefdoc.NormalizeRowID(r.EnvCell); env != "" && env != "tree" {
		q.no("live", "the Env cell asks for %s", env)
	}
	if sh := briefdoc.NormalizeRowID(r.ShellCell); sh != "" && sh != "sh" {
		q.no("tool", "needs the shell %s", sh)
	}
	switch {
	case strings.TrimSpace(q.command) == "":
		q.no("command", "the Command cell has no single command")
	case r.ProseLed != "":
		q.no("command", "%s", r.ProseLed)
		q.command = ""
	}
	q.expect(expect)
	return q
}

func (im *Importer) build(id string, q question) (v1alpha1.Check, []Reason) {
	command, want, why := q.command, q.want, q.why
	add := func(kind, format string, a ...any) { why = append(why, Reason{kind, fmt.Sprintf(format, a...)}) }
	if strings.TrimSpace(command) == "" {
		return v1alpha1.Check{}, why
	}

	name := path.Base(im.Repo)
	home := "/src/" + name
	a := im.analyse(command, home)
	why = append(why, a.problems...)

	c := v1alpha1.Check{APIVersion: v1alpha1.CheckAPIVersion, Lane: "offline", Image: im.Image,
		Sources: []v1alpha1.CheckSource{{Repo: im.Repo, At: "subject", Path: home}}, Discriminates: "base"}
	c.Run.Timeout = metav1.Duration{Duration: cmp.Or(q.timeout, im.Timeout)}
	if argv, env, ok := literal(command); ok {
		c.Run.Argv, c.Run.Env, c.Run.Shell = argv, env, check.Inline(argv)
	} else {
		c.Run.Argv, c.Run.Shell = []string{"bash", "-o", "pipefail", "-c", command}, true
	}

	for _, repo := range q.repos {
		a.repos[repo] = true
	}
	delete(a.repos, name)
	for _, repo := range slices.Sorted(maps.Keys(a.repos)) {
		s, ok := im.Siblings[repo]
		if !ok {
			add("repository", "reads /src/%s, a repository the import was not told about", repo)
			continue
		}
		c.Sources = append(c.Sources, v1alpha1.CheckSource{Repo: s.Repo, At: s.At, Path: "/src/" + repo})
	}
	for _, dir := range slices.Sorted(maps.Keys(a.goDirs)) {
		if im.textOnly {
			break
		}
		repo, _ := sourceName(dir)
		i := slices.IndexFunc(c.Sources, func(s v1alpha1.CheckSource) bool { return s.Path == "/src/"+repo })
		if i < 0 {
			continue // already reported
		}
		checkout := im.Root
		if i > 0 {
			checkout = im.Siblings[repo].Dir
		}
		mods, err := modules(checkout, strings.TrimPrefix(strings.TrimPrefix(dir, "/src/"+repo), "/"), a.goDirs[dir])
		if err != nil {
			add("module", "%v", err)
		}
		for _, m := range mods {
			if !slices.Contains(c.Sources[i].Modules, m) {
				c.Sources[i].Modules = append(c.Sources[i].Modules, m)
			}
		}
	}

	if want.count > 0 && want.count != len(a.tests) {
		add("expect", "the Expect cell speaks of %d tests and the command names %d", want.count, len(a.tests))
	}
	if want.named && len(a.tests) == 0 {
		add("expect", "the Expect cell speaks of named tests and the command names none")
	}
	for _, t := range a.tests {
		line := "--- PASS: " + t + " ("
		switch {
		case a.proven[t] || slices.Contains(want.out.Contains, line):
		case a.direct:
			want.out.Contains = append(want.out.Contains, line)
		default:
			add("go-test", "nothing fails when %s does not exist: go test exits 0 when -run matches nothing", t)
		}
	}
	c.Expect.Exit = want.exit
	out := want.out
	if !reflect.ValueOf(out).IsZero() {
		c.Expect.Output = &out
	} else if a.echoes && want.exit == 0 {
		add("command", "the command ends in an echo, so it exits 0 whatever happened, and the Expect cell names no output")
	}

	if g := strings.TrimSpace(im.Guards[id]); g != "" {
		c.Discriminates, c.GuardReason = "guard", g
	} else if a.pinned {
		add("guard", "is about fixed commits: at the base it fails only because they are not there yet, which proves nothing. Give it a -guard reason")
	}
	return c, why
}

var useRE = regexp.MustCompile(`(?m)^\s*(?:use\s+)?(\./[^\s/)][^\s)]*|\.)\s*(?://.*)?$`)

// modules finds the Go modules whose dependencies go needs when it runs in dir: the
// one dir is in, or every module of the workspace around it.
func modules(checkout, dir string, workspaceOff bool) ([]string, error) {
	for d := dir; !workspaceOff; d = path.Dir(d) {
		raw, err := os.ReadFile(filepath.Join(checkout, d, "go.work"))
		if err == nil {
			var mods []string
			for _, m := range useRE.FindAllStringSubmatch(string(raw), -1) {
				mods = append(mods, path.Join(d, m[1]))
			}
			return mods, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if d == "" || d == "." {
			break
		}
	}
	for d := dir; ; d = path.Dir(d) {
		if _, err := os.Stat(filepath.Join(checkout, d, "go.mod")); err == nil {
			return []string{path.Join(".", d)}, nil
		}
		if d == "" || d == "." {
			return nil, fmt.Errorf("runs go in %q, which is in no module of %s", dir, filepath.Base(checkout))
		}
	}
}

// Delivery is the content of delivery.yaml.
type Delivery struct {
	APIVersion string `json:"apiVersion"`
	Base       string `json:"base,omitempty"`
	Head       string `json:"head"`
}

// Write puts the result into the checkout at root. delivery may be nil: then the
// delivering change is not known and an existing delivery.yaml is left alone. It
// returns check files of the same brief that this import no longer gives; dropping a
// check is a reviewer's decision, so they are not deleted.
func (r Result) Write(root string, delivery *Delivery) (stale []string, err error) {
	dir := filepath.Join(root, filepath.FromSlash(r.Dir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	files := maps.Clone(r.Files)
	if delivery != nil {
		delivery.APIVersion = DeliveryAPIVersion
		if !shaRE.MatchString(delivery.Head) || delivery.Base != "" && !shaRE.MatchString(delivery.Base) {
			return nil, errors.New("delivery base and head must be full shas")
		}
		if files["delivery.yaml"], err = yaml.Marshal(delivery); err != nil {
			return nil, err
		}
	}
	if len(r.Skipped) > 0 {
		raw, err := json.MarshalIndent(r.Skipped, "", "  ")
		if err != nil {
			return nil, err
		}
		files[Unconverted] = append(raw, '\n')
	} else if err := os.Remove(filepath.Join(dir, Unconverted)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(dir, name), files[name], 0o644); err != nil {
			return nil, err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if n := e.Name(); strings.HasSuffix(n, ".yaml") && n != "delivery.yaml" && files[n] == nil {
			stale = append(stale, path.Join(r.Dir, n))
		}
	}
	return stale, nil
}
