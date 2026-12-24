package board

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Three jobs on the repository itself: which lint rules fire, which flags anything passes, and links to register entries.

type auditRow struct {
	rule    string
	firings int
	tested  bool
}

// LintAudit counts how often each rule fired over a month, linting the last commit of every day.
func (v *View) LintAudit() int {
	fired, notes := map[string]int{}, ""
	count := func(root string, add int) error {
		run := ownLint(nil, "--root", root, "--lint", "--all")
		if run.gap != "" {
			gap(run.gap)
		}
		if run.err != nil {
			return fmt.Errorf("could-not-check lint: %v", run.err)
		}
		for _, l := range append(run.problems, run.notices...) {
			fired[ruleOf(l)] += add
		}
		return nil
	}
	if err := count(v.root, 0); err != nil {
		notes = fmt.Sprintf("# HEAD seed: %v\n", err)
	}
	log, err := v.git.run("log", "--since=30.days", "--format=%H %ct", "--", "docs/streams", "statusgen")
	if err != nil {
		fmt.Fprintf(os.Stderr, "statusgen: lint-audit could-not-check: git log sampler: %v\n", err)
		return 6
	}
	var days []string
	for line := range strings.Lines(log) {
		sha, at, _ := strings.Cut(strings.TrimSpace(line), " ")
		unix, err := strconv.ParseInt(at, 10, 64)
		if err != nil {
			continue
		}
		day := time.Unix(unix, 0).UTC().Format(time.DateOnly)
		if slices.Contains(days, day) {
			continue
		}
		days = append(days, day)
		dir, drop, err := v.materialise(sha)
		if err != nil {
			err = fmt.Errorf("could-not-check worktree: %v", err)
		} else {
			err = count(dir, 1)
			drop()
		}
		if err != nil {
			notes += fmt.Sprintf("# sample %s (%s): %v\n", day, sha, err)
		}
	}
	if len(days) == 0 {
		fmt.Println("no sampled commits in the 30-day window (git log --since=30.days over docs/streams and statusgen/)")
		return 0
	}
	var rows []auditRow
	tests, _ := filepath.Glob(filepath.Join(v.root, "statusgen", "*_test.go"))
	for rule, n := range fired {
		rows = append(rows, auditRow{rule, n, slices.ContainsFunc(tests, func(f string) bool {
			raw, err := v.read(f)
			return err == nil && strings.Contains(string(raw), rule)
		})})
	}
	slices.SortFunc(rows, func(a, b auditRow) int {
		if a.firings != b.firings {
			return a.firings - b.firings
		}
		return strings.Compare(a.rule, b.rule)
	})
	fmt.Printf("lint-audit: %d sampled commits over 30 days\nrule | 30-day firings | gates-a-test?\n", len(days))
	for _, r := range rows {
		tested, cold := "no", ""
		if r.tested {
			tested = "yes"
		} else if r.firings == 0 {
			cold = "  COLD — retirement candidate"
		}
		fmt.Printf("%s | %d | %s%s\n", r.rule, r.firings, tested, cold)
	}
	fmt.Print(notes)
	return 0
}

// ruleOf is the tag in brackets, else a slug of how the line starts, without a leading absolute path.
func ruleOf(line string) string {
	for _, lead := range []string{"PROBLEM:", "NOTICE:"} {
		line = strings.TrimSpace(strings.TrimPrefix(line, lead))
	}
	if _, rest, ok := strings.Cut(line, "["); ok {
		if tag, _, ok := strings.Cut(rest, "]"); ok && strings.TrimSpace(tag) != "" {
			return strings.TrimSpace(tag)
		}
	}
	if strings.HasPrefix(line, "/") {
		if file, rest, ok := strings.Cut(line, ": "); ok && len(file) < 160 && !strings.ContainsAny(file, " ,\t") {
			line = rest
		}
	}
	line = strings.ToLower(line)
	words := strings.FieldsFunc(line[:min(48, len(line))], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return "unattributed:" + strings.Join(words, "-")
}

type auditedFlag struct {
	Name  string   `json:"name"`
	State string   `json:"state"`
	Users []string `json:"consumers"`
	Age   int      `json:"declared_age_days"`
}

type flagAudit struct {
	Flags []auditedFlag `json:"flags"`
	Roots []string      `json:"consumer_roots"`
	Wired int           `json:"wired"`
	Cold  int           `json:"cold"`
	Dark  int           `json:"dark"`
}

// FlagAudit lists each flag declared in the flag source with the files that pass it.
func (v *View) FlagAudit(roots []string) int {
	src, err := os.ReadFile(v.path(flagSource))
	if err != nil {
		return couldNotAudit(fmt.Errorf("cannot read the flag source %s: %w", v.path(flagSource), err))
	}
	if len(roots) == 0 {
		for _, dir := range flagUserDirs {
			roots = append(roots, v.path(dir))
		}
	}
	files := map[string]string{}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if raw, err := v.read(p); err == nil {
					files[p] = string(raw)
				}
			}
			return nil
		})
	}
	names := slices.Sorted(maps.Keys(declaredFlags(src)))
	declared := v.firstDeclared(names)
	rep := flagAudit{Roots: roots}
	for _, name := range names {
		f := auditedFlag{Name: name, State: "WIRED", Age: -1}
		used := regexp.MustCompile("--" + regexp.QuoteMeta(name) + "([^A-Za-z0-9-]|$)")
		for file, text := range files {
			if used.MatchString(text) {
				if rel, err := filepath.Rel(v.root, file); err == nil && !strings.HasPrefix(rel, "..") {
					file = rel
				}
				f.Users = append(f.Users, file)
			}
		}
		slices.Sort(f.Users)
		if len(f.Users) > 0 {
			rep.Wired++
		} else {
			if at, ok := declared[name]; ok {
				f.Age = max(int(v.now.Sub(at).Hours()/24), 0)
			}
			if f.State = "COLD"; f.Age > 30 {
				f.State = "DARK"
				rep.Dark++
			} else {
				rep.Cold++
			}
		}
		rep.Flags = append(rep.Flags, f)
	}
	if v.JSON {
		return emitIndented(rep)
	}
	fmt.Printf("instrument-audit: %d flags — %d WIRED, %d COLD, %d DARK (consumer roots: %s)\n",
		len(rep.Flags), rep.Wired, rep.Cold, rep.Dark, strings.Join(roots, ", "))
	for _, f := range rep.Flags {
		said := fmt.Sprintf("0 consumers, declared %dd ago — retirement candidate", f.Age)
		switch {
		case f.State == "WIRED":
			said = fmt.Sprintf("%d consumer(s)", len(f.Users))
		case f.State == "COLD" && f.Age < 0:
			said = "0 consumers (declared age unknown)"
		case f.State == "COLD":
			said = fmt.Sprintf("0 consumers (declared %dd ago)", f.Age)
		}
		fmt.Printf("  %-6s --%-28s %s\n", f.State, f.Name, said)
	}
	return 0
}

func couldNotAudit(err error) int {
	fmt.Fprintln(os.Stderr, "statusgen: instrument-audit could-not-check:", err)
	return 6
}

var (
	bareEntryRe = regexp.MustCompile(`\b(F-\d+(?:-[a-z])?|I-\d+)\b`)
	oneTickRe   = regexp.MustCompile("`[^`]*`")
)

// entryLinker rewrites the briefs' mentions of register entries as links to the entries' own files.
type entryLinker struct {
	v                *View
	files            map[string][]string
	linked, repaired int
	left             []string
}

// LinkEntries runs it over every brief.
func (v *View) LinkEntries() int {
	l := entryLinker{v: v, files: map[string][]string{}}
	for _, f := range v.entryFiles("findings") {
		if e, err := readFinding(f.raw); err == nil && strings.HasPrefix(e.ID, "F-") {
			l.files[e.ID] = append(l.files[e.ID], f.rel)
		}
	}
	for _, f := range v.entryFiles("intake") {
		if e, err := readIntake(f.raw); err == nil && strings.HasPrefix(e.ID, "I-") {
			l.files[e.ID] = append(l.files[e.ID], f.rel)
		}
	}
	dirs, err := v.readDir(v.path("docs/streams"))
	if err != nil {
		err = fmt.Errorf("reading streams dir: %w", err)
	}
	for _, d := range dirs {
		if !d.IsDir() || briefdoc.ReservedRegisterNames[d.Name()] {
			continue
		}
		briefs, _ := filepath.Glob(filepath.Join(v.path("docs/streams"), d.Name(), "brief-*.md"))
		for _, at := range briefs {
			if err == nil {
				if err = l.rewrite(at); err != nil {
					err = fmt.Errorf("%s: %w", at, err)
				}
			}
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "register-links:", err)
		return 1
	}
	fmt.Printf("register-links: %d bare references linked across brief files\n", l.linked)
	fmt.Printf("register-links: %d generated-view links repaired to their unique durable entry\n", l.repaired)
	slices.Sort(l.left)
	for _, u := range l.left {
		fmt.Printf("register-links: author-owed, left unchanged: %s\n", u)
	}
	return 0
}

// rewrite leaves alone fenced text and Verify tables, and mends only broken links outside Evidence.
func (l *entryLinker) rewrite(at string) error {
	o, err := l.v.output(l.v.rel(at))
	if err != nil {
		return err
	}
	defer o.dir.Close()
	raw, err := o.dir.ReadFile(o.name)
	if err != nil {
		return err
	}
	lines, before := strings.Split(string(raw), "\n"), l.linked+l.repaired
	fence, inTable, inEvidence := "", false, false
	for i, line := range lines {
		text := strings.TrimSpace(line)
		if title, ok := strings.CutPrefix(text, "## "); ok && fence == "" {
			inEvidence = strings.EqualFold(strings.TrimSpace(title), "Evidence")
		}
		if fenceMark(text) && (fence == "" || fence == text[:3]) {
			if fence == "" {
				fence = text[:3]
			} else {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if inTable = strings.HasPrefix(text, "|") && (inTable || verifyHeader(text)); inTable || inEvidence {
			continue
		}
		lines[i] = l.link(l.mend(line, at, i+1), at)
	}
	if l.linked+l.repaired == before {
		return nil
	}
	return o.replace([]byte(strings.Join(lines, "\n")))
}

func verifyHeader(row string) bool {
	var command, expect bool
	for _, c := range briefdoc.SplitRowEscaped(row) {
		command, expect = command || lower(c) == "command", expect || lower(c) == "expect"
	}
	return command && expect
}

// mend points links to a generated view at the one entry that carries the id.
func (l *entryLinker) mend(line, at string, num int) string {
	code, out, from := oneTickRe.FindAllStringIndex(line, -1), "", 0
	for _, m := range registerLinkRe.FindAllStringSubmatchIndex(line, -1) {
		id, target := line[m[2]:m[3]], strings.TrimSpace(line[m[4]:m[5]])
		file, _, _ := strings.Cut(target, "#")
		if inside(m[0], code) || strings.HasPrefix(target, "http") || !in(path.Base(file), "FINDINGS.md", "INTAKE.md") {
			continue
		}
		why := "no durable entry carries this id"
		switch found := l.files[id]; {
		case len(found) == 1:
			out, from = out+line[from:m[4]]+l.towards(at, found[0]), m[5]
			l.repaired++
			continue
		case len(found) > 1:
			why = fmt.Sprintf("ambiguous: %d entries claim this id (%s)", len(found), strings.Join(found, ", "))
		}
		l.left = append(l.left, fmt.Sprintf("%s:%d: [%s](%s) — %s", at, num, id, target, why))
	}
	return out + line[from:]
}

func (l *entryLinker) towards(at, entry string) string {
	rel, _ := filepath.Rel(filepath.Dir(at), l.v.path(entry))
	return filepath.ToSlash(rel)
}

func (l *entryLinker) link(line, at string) string {
	spans := append(mdLinkRe.FindAllStringIndex(line, -1), oneTickRe.FindAllStringIndex(line, -1)...)
	out, from := "", 0
	for _, m := range bareEntryRe.FindAllStringIndex(line, -1) {
		entry := l.files[line[m[0]:m[1]]]
		if len(entry) == 0 || inside(m[0], spans) {
			continue
		}
		// The entry's path is taken from the root and the brief's from here, so only a root of "." links right.
		if to, err := filepath.Rel(filepath.Dir(at), entry[len(entry)-1]); err == nil {
			out += fmt.Sprintf("%s[%s](%s)", line[from:m[0]], line[m[0]:m[1]], to)
			from = m[1]
			l.linked++
		}
	}
	return out + line[from:]
}

func inside(at int, spans [][]int) bool {
	return slices.ContainsFunc(spans, func(s []int) bool { return at >= s[0] && at < s[1] })
}
