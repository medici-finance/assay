package board

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/readers"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// verbEnd ends a subcommand with a code and a line on stderr.
type verbEnd struct {
	code int
	text string
}

func (e *verbEnd) Error() string { return e.text }

func usage(format string, a ...any) error  { return &verbEnd{2, fmt.Sprintf(format, a...)} }
func broken(format string, a ...any) error { return &verbEnd{1, fmt.Sprintf(format, a...)} }

// filledList is a repeatable flag that takes no empty value.
type filledList struct {
	name   string
	values []string
}

func (l *filledList) String() string { return strings.Join(l.values, ", ") }

func (l *filledList) Set(s string) error {
	if s = strings.TrimSpace(s); s == "" {
		return fmt.Errorf("empty --%s value", l.name)
	}
	l.values = append(l.values, s)
	return nil
}

// draft is the brief being written.
type draft struct {
	*View
	stdout, stderr io.Writer
	stream, dir    string
	home           *Stream
	schema         string
	number, num    string // as asked for, and as given out
	title, effort  string
	risk           map[string]string
	gate           string
	wave           int
	depends        []string // as the brief will write them
	id             string
	keys           string // the frontmatter only brief-v4 has
	shell, command string
	fresh          string
	offline        bool
}

func (d *draft) say(format string, a ...any) {
	fmt.Fprintf(d.stderr, "statusgen newbrief: "+format+"\n", a...)
}

// NewBrief writes the skeleton of a brief, its table row and the edge back from each brief it depends on, or nothing.
func NewBrief(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("newbrief", stderr)
	d := &draft{stdout: stdout, stderr: stderr, risk: map[string]string{}}
	root := fs.String("root", ".", "repository root (the streams tree lives under docs/streams/)")
	fs.StringVar(&d.stream, "stream", "", "the stream this brief belongs to (its docs/streams/<stream>/ must exist)")
	fs.StringVar(&d.number, "number", "", "the brief number NN (default: the next free number in the stream, past every brief number an open pull request from this repository already touches, up to 9999; a fork's pull request is not counted; an explicit number that a stream file or an open PR holds is refused; `statusgen --lint` also refuses two brief files carrying one brief ID, which CI checks on the PR merged with main)")
	fs.StringVar(&d.title, "title", "", "the one-line brief title")
	fs.StringVar(&d.effort, "effort", "M", "effort class: S, M or L")
	deps, caps, milestones := filledList{name: "depends"}, filledList{name: "reader-caps"}, filledList{name: "requires-milestone"}
	fs.Var(&deps, "depends", "a typed dependency id <stream>/<NN> (repeatable); the wave is derived from these and the inverse edge is written into each")
	interactive := fs.Bool("interactive", false, "prompt for each of the four risk questions instead of taking them as flags")
	answers := map[string]*string{}
	for i, key := range briefdoc.RiskKeys() {
		text := "risk answer: yes|no"
		if i == 0 {
			text += " (non-interactive mode; unanswered is a REFUSAL, never a default)"
		}
		answers[key] = fs.String(key, "", text)
	}
	gate := fs.String("gate", "", "REFUSED: the gate is DERIVED from the risk answers, never supplied — this flag exists only to refuse a supplied value with a clear message")
	command := fs.String("verify-command", "", "the first Verify row's command (optional; validated — an uncommand-spanned, untokenizable, or placeholder-carrying value is refused). Default: a `go test ./...` starter row")
	shell := fs.String("shell", "sh", "the shell the first Verify row runs under: sh (POSIX bash, the DEFAULT — portable across Git-bash and `--in-container`), cmd (Windows cmd.exe) or pwsh (PowerShell). A native-Windows command (e.g. `findstr`) MUST declare cmd/pwsh here so the marker is attached at authoring time; the default POSIX row carries no Shell column (issues #1466 / #1424).")
	fs.BoolVar(&d.offline, "offline", false, "skip the freshness fetch and the open-pull-request read (no stamp is written, and the brief number is allotted from the local tree only, reported as could-not-check; use when there is deliberately no network)")
	dryRun := fs.Bool("dry-run", false, "print every file that would be written and its rendered body, and write NOTHING")
	schema := fs.String("schema", "", "the brief schema to write: empty keeps the stream's detected legacy schema; `legacy` selects it explicitly; `brief-v4` writes the prefixed id/schema pair only after every required reader is assessed Supported (milestone-support/04)")
	fs.Var(&caps, "reader-caps", "a required reader's capability advertisement (reader-capabilities-v1 JSON, or a `--version --json` document carrying readerCapabilities); repeatable, one per required consumer; needed by --schema brief-v4")
	fs.Var(&milestones, "requires-milestone", "an exact versioned milestone start requirement <stream>:m-<NN>@<version> (repeatable; needs --schema brief-v4)")
	if fs.Parse(args) != nil {
		return 2
	}
	d.View = NewView(*root, nil, Options{})
	defer d.git.close()
	stop := func(err error) int {
		d.say("%v", err)
		var end *verbEnd
		errors.As(err, &end)
		return end.code
	}
	switch {
	case strings.TrimSpace(*gate) != "":
		return stop(usage("--gate is not accepted — the gate is DERIVED from the four risk answers (any yes => human, all no => model). Answer the risk questions instead."))
	case strings.TrimSpace(d.stream) == "":
		return stop(usage("--stream is required"))
	case strings.TrimSpace(d.title) == "":
		return stop(usage("--title is required"))
	case !in(d.effort, "S", "M", "L"):
		return stop(usage("invalid --effort %q (want S, M or L)", d.effort))
	}
	if !*interactive {
		for key, given := range answers {
			d.risk[key] = *given
		}
	}
	writes, on, err := d.plan(plan{deps.values, caps.values, milestones.values, *schema, *shell, *command, *interactive})
	if err != nil {
		return stop(err)
	}
	if *dryRun {
		for _, w := range writes {
			verb := "would create"
			if w.was != nil {
				verb = "would update"
			}
			const rule = "----------------------------------------"
			fmt.Fprintf(stdout, "%s  %s\n%s\n%s\n%s\n", verb, w.path, rule, w.text, rule)
		}
		return 0
	}
	if err := d.commit(writes); err != nil {
		return stop(err)
	}
	fmt.Fprintf(stdout, "created  %s\nupdated  %s (brief %s row)\n", writes[0].path, writes[1].path, d.num)
	for _, dep := range on {
		fmt.Fprintf(stdout, "updated  %s (unblocks: += %s)\n", dep.path, d.inverse(dep.schema))
	}
	fmt.Fprintf(stdout, "\nbrief %s — gate: %s (derived from risk), wave: %d\n", d.id, d.gate, d.wave)
	if d.fresh == "" && !d.offline {
		fmt.Fprintln(stdout, "note: no freshness stamp (fetch could not be checked) — re-run with network to stamp it, or dereference-check the brief's Verify rows by hand.")
	}
	return 0
}

// plan is what the command line asks of a draft beyond the draft's own fields.
type plan struct {
	deps, caps, milestones []string
	schema, shell, command string
	interactive            bool
}

// fileWrite is one file to write; was is nil for a new one.
type fileWrite struct {
	path, text string
	was        []byte
}

type dependency struct{ id, path, schema string }

// plan works out every file, without writing one.
func (d *draft) plan(p plan) (writes []fileWrite, on []dependency, err error) {
	bad := func(err error) ([]fileWrite, []dependency, error) { return nil, nil, err }
	d.dir = filepath.Join(d.root, "docs", "streams", d.stream)
	readme := filepath.Join(d.dir, "README.md")
	if !exists(readme) {
		return bad(usage("stream %q has no README at %s — a brief is added to an existing stream (scaffold the stream with `statusgen init` first)", d.stream, readme))
	}
	if d.home, err = d.parseStream(readme); err != nil {
		return bad(usage("%s: %v", readme, err))
	}
	if d.schema, err = d.pickSchema(p); err != nil {
		return bad(err)
	}
	v4 := d.schema == schemaV4
	deps := p.deps
	for _, dep := range deps {
		d.depends = append(d.depends, strings.TrimSpace(dep))
	}
	if v4 {
		if deps, d.depends, err = typedDeps(p.deps); err != nil {
			return bad(err)
		}
	}
	if err := d.askRisk(p.interactive); err != nil {
		return bad(err)
	}
	if d.gate = "model"; slices.Contains(slices.Collect(maps.Values(d.risk)), "yes") {
		d.gate = "human"
	}
	if err := d.allot(d.heldNumbers()); err != nil {
		return bad(err)
	}
	slug := cmp.Or(strings.Trim(notInNameRe.ReplaceAllString(strings.ToLower(d.title), "-"), "-"), "brief")
	path := filepath.Join(d.dir, "brief-"+d.num+"-"+slug+".md")
	if exists(path) {
		return bad(usage("%s already exists — newbrief never overwrites an existing file", path))
	}
	if on, err = d.waveAfter(deps); err != nil {
		return bad(err)
	}
	if err := d.firstRow(p.shell, p.command); err != nil {
		return bad(err)
	}
	if d.offline {
		d.say("--offline — no freshness stamp written")
	} else if d.fresh, err = d.stamp(); err != nil {
		d.say("could-not-check: freshness fetch failed (%v) — no stamp written (an absent stamp is honest; an invented one is the defect)", err)
	}
	if d.id = d.stream + "/" + d.num; d.schema != schemaV1 {
		if err := d.globalID(); err != nil {
			return bad(err)
		}
	}
	if v4 {
		if err := d.typedKeys(p.milestones); err != nil {
			return bad(err)
		}
	}
	writes = []fileWrite{{path: path, text: d.render()}}
	was, err := os.ReadFile(readme)
	if err != nil {
		return bad(broken("reading %s: %v", readme, err))
	}
	table, err := d.addRow(string(was), filepath.Base(path))
	if err != nil {
		return bad(usage("%s: %v", readme, err))
	}
	writes = append(writes, fileWrite{readme, table, was})
	for _, dep := range on {
		was, err := os.ReadFile(dep.path)
		if err != nil {
			return bad(broken("reading dependency %s: %v", dep.path, err))
		}
		text, err := addUnblocks(string(was), d.inverse(dep.schema))
		if err != nil {
			return bad(usage("cannot write inverse edge into %s (%s): %v", dep.id, dep.path, err))
		}
		writes = append(writes, fileWrite{dep.path, text, was})
	}
	return writes, on, d.tryOut(writes)
}

// inverse is how a brief of that schema names the draft.
func (d *draft) inverse(schema string) string {
	if schema == schemaV4 {
		return d.stream + ":b-" + d.num
	}
	return d.stream + "/" + d.num
}

func (d *draft) askRisk(interactive bool) error {
	in := bufio.NewReader(os.Stdin)
	for _, key := range briefdoc.RiskKeys() {
		if !interactive {
			given := d.risk[key]
			switch d.risk[key] = lower(given); d.risk[key] {
			case "yes", "no":
			case "":
				return usage("risk question %q is unanswered — in non-interactive mode every risk question must be answered yes or no (the gate is DERIVED, never defaulted). Pass --%s yes|no or use --interactive.", key, key)
			default:
				return usage("risk question %q got %q — answer exactly yes or no", key, given)
			}
			continue
		}
		for d.risk[key] == "" {
			fmt.Fprintf(d.stdout, "risk — %s? [yes/no]: ", key)
			line, err := in.ReadString('\n')
			switch ans := lower(line); {
			case ans == "yes" || ans == "y":
				d.risk[key] = "yes"
			case ans == "no" || ans == "n":
				d.risk[key] = "no"
			case err != nil:
				return usage("no answer for risk question %q — the gate cannot be derived without all four answers", key)
			default:
				fmt.Fprintln(d.stderr, "  answer yes or no")
			}
		}
	}
	return nil
}

// maxBriefNumber bounds the numbers given out, so that a stray file name in a pull request cannot use the space up.
const maxBriefNumber = 9999

func briefNumValue(key string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimRight(key, "abcdefghijklmnopqrstuvwxyz"))
	return n, err == nil && n <= maxBriefNumber
}

var numberArgRe = regexp.MustCompile(`^[0-9]+[a-z]?$`)

// allot takes the number asked for, or the next free one, given the numbers open pull requests hold.
func (d *draft) allot(held map[string][]int) error {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return broken("reading %s: %v", d.dir, err)
	}
	local, last := map[string]string{}, 0
	for _, e := range entries {
		if num, ok := briefNum(e.Name()); ok {
			key := briefNumKey(num)
			if local[key] == "" {
				local[key] = e.Name()
			}
			if n, ok := briefNumValue(key); ok {
				last = max(last, n)
			}
		}
	}
	if num := strings.TrimSpace(d.number); num != "" {
		if !numberArgRe.MatchString(num) {
			return usage("--number %q is not a brief number (NN, e.g. 07 or 12a)", d.number)
		}
		if len(num) == 1 {
			num = "0" + num
		}
		key := briefNumKey(num)
		if _, ok := briefNumValue(key); !ok {
			return usage("--number %s is past the largest brief number newbrief allots (%d)", num, maxBriefNumber)
		}
		if name := local[key]; name != "" {
			return usage("--number %s is taken — %s already carries it in %s; two briefs would share the ID. Pick a free number or omit --number for the next free one.", num, name, d.dir)
		}
		if len(held[key]) > 0 {
			return usage("--number %s is taken — open PR %s already touches a brief-%s-*.md file in this stream; two briefs would share the ID. Pick a free number or omit --number for the next free one.", num, changeRefs(held[key]), num)
		}
		d.num = num
		return nil
	}
	top := last
	var skipped []string
	for key, prs := range held {
		if n, ok := briefNumValue(key); ok && n > last {
			skipped = append(skipped, fmt.Sprintf("%s (%s)", key, changeRefs(prs)))
			top = max(top, n)
		}
	}
	if len(skipped) > 0 {
		slices.Sort(skipped)
		d.say("numbered past brief number(s) held only by open PRs: %s", strings.Join(skipped, ", "))
	}
	if top >= maxBriefNumber {
		return usage("brief number %d is taken, and newbrief allots no number past %d; pick a free lower number with --number", top, maxBriefNumber)
	}
	d.num = fmt.Sprintf("%02d", top+1)
	return nil
}

// waveAfter sets the wave: one past the latest dependency, or without any the earliest of the stream.
func (d *draft) waveAfter(deps []string) (on []dependency, err error) {
	if len(deps) == 0 {
		first := true
		for _, bf := range d.siblings() {
			if first || bf.Wave < d.wave {
				d.wave, first = bf.Wave, false
			}
		}
		return nil, nil
	}
	d.wave = -1
	for _, dep := range deps {
		stream, num, _ := strings.Cut(strings.TrimSpace(dep), "/")
		if stream == "" || num == "" {
			return nil, usage("dependency %q is not a typed id <stream>/<NN>", dep)
		}
		dir := filepath.Join(d.root, "docs", "streams", stream)
		entries, _ := os.ReadDir(dir)
		at := slices.IndexFunc(entries, func(e os.DirEntry) bool { n, ok := briefNum(e.Name()); return ok && n == num })
		if at < 0 {
			return nil, usage("dependency %s does not exist (no brief-%s-*.md under docs/streams/%s/) — refusing rather than writing a dangling edge", dep, num, stream)
		}
		path := filepath.Join(dir, entries[at].Name())
		bf, err := d.brief(path)
		if err != nil {
			return nil, usage("dependency %s (%s) does not parse: %v", dep, path, err)
		}
		if bf == nil {
			return nil, usage("dependency %s (%s) is not a schema'd brief — cannot read its wave", dep, path)
		}
		d.wave = max(d.wave, bf.Wave)
		on = append(on, dependency{stream + "/" + num, path, bf.Schema})
	}
	d.wave++
	return on, nil
}

// siblings are the readable briefs of the stream.
func (d *draft) siblings() (out []*BriefFile) {
	entries, _ := os.ReadDir(d.dir)
	for _, e := range entries {
		if _, ok := briefNum(e.Name()); ok && !e.IsDir() {
			if bf, err := d.brief(filepath.Join(d.dir, e.Name())); err == nil && bf != nil {
				out = append(out, bf)
			}
		}
	}
	return out
}

// firstRow settles the first Verify row.
func (d *draft) firstRow(shell, command string) error {
	d.shell = cmp.Or(lower(shell), "sh")
	d.command = strings.TrimSpace(command)
	switch {
	case !in(d.shell, rowShells...):
		return usage("invalid --shell %q (want sh, cmd or pwsh)", shell)
	case d.command == "" && d.shell != "sh":
		return usage("--shell %s needs a --verify-command — the default `go test ./...` starter row is POSIX and runs under sh", d.shell)
	case d.command == "":
		d.command = "go test ./..."
		return nil
	}
	const unusable = "--verify-command is not a usable Verify row: "
	runs := briefdoc.VerifyCommand(d.command)
	if strings.TrimSpace(runs) == "" {
		return usage(unusable + "the command carries no code span (wrap it in backticks so a verifier can lift the literal command)")
	}
	l := readLine(runs)
	first := slices.IndexFunc(l.words, func(w word) bool { return !w.op })
	if first < 0 {
		return usage(unusable+"the code span %q tokenizes to no command word", runs)
	}
	if open := l.placeholders(); len(open) > 0 {
		return usage(unusable+"the command carries the unsubstituted placeholder(s) %s — substitute a concrete value or derive it in the command", strings.Join(open, ", "))
	}
	if d.shell == "sh" && strings.EqualFold(strings.TrimSpace(l.words[first].text), "findstr") {
		return usage("--verify-command %q is a native-Windows command that cannot run under the default POSIX shell — POSIX-ize it (e.g. `grep -F` and forward-slash paths) so Git-bash and `--in-container` both run it, or declare `--shell cmd`/`--shell pwsh` so the row is marked at authoring time, never left for a later Evidence edit (issues #1466 / #1424)", d.command)
	}
	return nil
}

// stamp fetches main and names its head.
func (d *draft) stamp() (string, error) {
	if out, err := exec.Command("git", "-C", d.root, "fetch", "origin", "main").CombinedOutput(); err != nil {
		return "", fmt.Errorf("`git fetch origin main` failed: %s", firstLine(string(out)))
	}
	sha, err := d.git.run("rev-parse", "--short", remoteMain)
	if err != nil {
		return "", fmt.Errorf("`git rev-parse --short %s` failed: %v", remoteMain, err)
	}
	day, err := d.git.run("show", "-s", "--format=%cs", remoteMain)
	if err != nil {
		return "", fmt.Errorf("`git show -s --format=%%cs %s` failed: %v", remoteMain, err)
	}
	sha, day = strings.TrimSpace(sha), strings.TrimSpace(day)
	if sha == "" || day == "" {
		return "", errors.New("origin/main resolved to an empty sha/date")
	}
	return "freshness-checked " + day + " @ " + sha + " (origin/main)", nil
}

// globalID is the four-part id of the newer schemas, whose parts come from the repository registry.
func (d *draft) globalID() error {
	reg, err := d.aliases()
	if err != nil {
		return usage("docs/streams/graph-repos.yaml: %v", err)
	}
	if reg == nil {
		return usage("the target stream is brief-v2 but docs/streams/graph-repos.yaml (schema graph-repos-v1) is absent — a v2 tree requires the alias registry (see docs/dependency-graph-design.md §3.3)")
	}
	if d.home.Repo == "" {
		return usage("the target stream is brief-v2 but its README carries no `repo:` field — a v2 id needs the repo alias to resolve from docs/streams/graph-repos.yaml, and that resolution is keyed on the stream's own repo")
	}
	var own []string
	for _, alias := range slices.Sorted(maps.Keys(reg.Repos)) {
		if e := reg.Repos[alias]; !e.Unpublished && e.Repo == d.home.Repo {
			own = append(own, alias)
		}
	}
	switch len(own) {
	case 0:
		return usage("docs/streams/graph-repos.yaml has no published alias for this stream's repo %q — add one before authoring a brief-v2 brief here", d.home.Repo)
	case 1:
		d.id = strings.Join([]string{reg.Cell, own[0], d.stream, d.num}, ":")
		return nil
	}
	return usage("docs/streams/graph-repos.yaml declares more than one alias for repo %q (at least %q and %q) — newbrief cannot pick one; author the `brief:` id by hand", d.home.Repo, own[0], own[1])
}

// pickSchema keeps what the stream uses, unless brief-v4 is asked for and every reader named can read it.
func (d *draft) pickSchema(p plan) (string, error) {
	switch p.schema {
	case schemaV4:
		if r := v4Readers(p.caps); r.State != readers.Supported {
			return "", usage("--schema brief-v4 refused (%s): %s — nothing was written; select --schema legacy to write the stream's supported legacy schema instead", r.State, r.Reason)
		}
		return schemaV4, nil
	case "", "legacy":
	default:
		return "", usage("invalid --schema %q (want legacy or brief-v4; empty keeps the stream's detected legacy schema)", p.schema)
	}
	if len(p.milestones) > 0 {
		return "", usage("--requires-milestone needs --schema brief-v4 — a legacy schema cannot carry a milestone start requirement, and newbrief never silently drops a requested gate")
	}
	if len(p.caps) > 0 {
		return "", usage("--reader-caps is only meaningful with --schema brief-v4")
	}
	found := schemaV1
	for _, bf := range d.siblings() {
		if bf.Schema == schemaV4 && p.schema == "" {
			return "", usage("this stream already carries brief-v4 briefs — select --schema brief-v4 (negotiated against every required reader) or --schema legacy (the supported brief-v2 form) explicitly")
		}
		if v2Family(bf.Schema) {
			found = schemaV2
		}
	}
	return found, nil
}

var readsV4 = readers.Operation{Operation: "syntax", Schemas: []string{schemaV4}, Semantics: []string{}}

// v4Readers says whether this build and every reader whose advertisement is given can read brief-v4.
func v4Readers(files []string) readers.Result {
	unclear := func(why string) readers.Result { return readers.Result{State: readers.CouldNotCheck, Reason: why} }
	need := readers.Require(readsV4)
	if r := readers.Assess(need, reads()); r.State != readers.Supported {
		return readers.Result{State: r.State, Reason: "statusgen: " + r.Reason}
	}
	if len(files) == 0 {
		return unclear("no required reader advertisement supplied (--reader-caps FILE, one per required consumer) — statusgen alone does not establish that the other readers support brief-v4")
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return unclear(file + ": unreadable advertisement: " + err.Error())
		}
		have, err := readers.DecodeAnyAdvertisement(raw)
		if err != nil {
			return unclear(file + ": malformed advertisement: " + err.Error())
		}
		if r := readers.Assess(need, have); r.State != readers.Supported {
			return readers.Result{State: r.State, Reason: file + " (" + have.Provider + "): " + r.Reason}
		}
	}
	return readers.Result{State: readers.Supported}
}

// typedDeps are the dependencies of a brief-v4, as <stream>/<NN> and as <stream>:b-<NN>.
func typedDeps(deps []string) (short, typed []string, err error) {
	bad := func(format string, a ...any) ([]string, []string, error) {
		return nil, nil, usage("dependency "+format, a...)
	}
	for _, dep := range deps {
		ref, err := workref.Parse(dep, "")
		key := ref.Stream + "/" + ref.Number
		switch {
		case err != nil:
			return bad("%q is not a brief reference: %v", dep, err)
		case ref.Kind != workref.Brief:
			return bad("%q names a milestone — use --requires-milestone for a milestone start requirement", dep)
		case ref.Cell != "" || ref.Repo != "":
			return bad("%q is qualified — --depends names a brief in this root as <stream>:b-<NN> (or <stream>/<NN>)", dep)
		case ref.Revision != 0:
			return bad("%q pins a revision — newbrief binds the dependency at the selected snapshot; pin by editing the brief", dep)
		case in(key, short...):
			return bad("%q names brief %s twice", dep, key)
		}
		short, typed = append(short, key), append(typed, ref.Stream+":b-"+ref.Number)
	}
	return short, typed, nil
}

// typedRegistry knows every alias in this cell, and in its own where that is another.
func (reg *aliasRegistry) typedRegistry() (workref.Registry, error) {
	var roots []workref.Root
	for _, alias := range slices.Sorted(maps.Keys(reg.Repos)) {
		roots = append(roots, workref.Root{Cell: reg.Cell, Repo: alias})
		if cell := reg.Repos[alias].Cell; cell != "" && cell != reg.Cell {
			roots = append(roots, workref.Root{Cell: cell, Repo: alias})
		}
	}
	return workref.NewRegistry(roots, nil)
}

// typedKeys turns the id into its prefixed form and renders the keys that come with it.
func (d *draft) typedKeys(milestones []string) error {
	part := strings.Split(d.id, ":")
	reg, _ := d.aliases()
	known, err := reg.typedRegistry()
	if err != nil && len(milestones) > 0 {
		return usage("docs/streams/graph-repos.yaml cannot serve as a typed-reference registry: %v", err)
	}
	seen := map[string]bool{}
	var quoted []string
	for _, m := range milestones {
		if strings.Contains(m, "/") {
			return usage("--requires-milestone %q must be colon-only (<stream>:m-<NN>@<version>)", m)
		}
		at, err := workref.Resolve(m, &workref.Context{Cell: part[0], Repo: part[1]}, known, workref.Milestone)
		if err != nil {
			return usage("--requires-milestone %q: %v", m, err)
		}
		if seen[at.LogicalKey] {
			return usage("--requires-milestone names milestone %s more than once", at.LogicalKey)
		}
		seen[at.LogicalKey] = true
		quoted = append(quoted, strconv.Quote(m))
	}
	id, err := newUUID()
	if err != nil {
		return broken("cannot mint the brief-v4 id: %v", err)
	}
	d.id = strings.Join(part[:3], ":") + ":b-" + d.num
	d.keys = "id: " + id + "\n"
	if len(quoted) > 0 {
		d.keys += "requires-milestones: [" + strings.Join(quoted, ", ") + "]\n"
	}
	d.keys += "reader-requirements:\n  schema: " + readers.RequirementsSchema + "\n  required:\n    - operation: " + readsV4.Operation +
		"\n      schemas: [" + schemaV4 + "]\n      semantics: []\n"
	return nil
}

func yamlText(s string) string {
	out, err := yaml.Marshal(s)
	if err != nil {
		return strconv.Quote(s)
	}
	return strings.TrimRight(string(out), "\n")
}

const (
	draftMiddle = `## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at ´implemented´ — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
1. ` + `

## Verify (executable — no prose-only DoD items)
`
	draftEnd = `<!-- Obligation classes this brief's change SHAPE may owe (brief-rules.md):
     - adds a CHECK/guard  -> a MUTATION-TEST row: break the guarded thing, confirm RED (rule 16, D1)
     - a lister/flag/query used elsewhere -> a NEIGHBOUR row exercising the adjacent reader (rule 17)
     - changes a value another component reads -> the consumers: field + a FLOW-level end-to-end row (rule 9)
     - asserts a checkable FACT -> at least one DEREFERENCING row, not only presence counts (rule 43)
     Presence is the control; adequacy stays the review gate (D7). -->

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: %s (from frontmatter — %s Reviewer records verdict + date in the stream README table.
`
	draftDecision = `## Human decision
<!-- A human-gated brief owes a self-contained decision section: what must be
     decided, the options, and the recommendation. Fill this before dispatch. -->

`
)

func (d *draft) render() string {
	var b strings.Builder
	put := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	quoted := []string{}
	for _, dep := range d.depends {
		quoted = append(quoted, strconv.Quote(dep))
	}
	put("---\nbrief: %s\ntitle: %s\nwhy: \"\"\nwave: %d\ndepends: [%s]\nunblocks: []\neffort: %s\ngate: %s\n", d.id, yamlText(d.title), d.wave,
		strings.Join(quoted, ", "), d.effort, d.gate)
	put("risk: {regulatory: %s, customer: %s, irreversible: %s, sensitive-data: %s}\n", d.risk["regulatory"], d.risk["customer"],
		d.risk["irreversible"], d.risk["sensitive-data"])
	why, decision, version := "all four risk answers no).", "", ""
	if d.gate == "human" {
		why, decision = "a risk answer is yes). Human gate is MANDATORY.", draftDecision
		put("gate-why: \"\"\n")
	}
	if d.schema != schemaV1 {
		version = "version: 1\n"
	}
	put("issues: []\nschema: %s\n%s%sauthored: %s by statusgen newbrief\nsources:\n  - %s\n", d.schema, version, d.keys,
		d.now.UTC().Format("2006-01-02"), yamlText(d.stream+": "+d.title))
	if d.fresh != "" {
		put("  - %s\n", yamlText(d.fresh))
	}
	put("---\n\n# Brief %s — %s\n\n## Context\nfiles: \nfacts:\n- \n\n%s%s", d.num, d.title, decision, strings.ReplaceAll(draftMiddle, "´", "`"))
	if d.shell == "sh" {
		put("| # | Command | Expect |\n|---|---------|--------|\n| 1 | `%s` | exit 0 |\n", d.command)
	} else {
		put("| # | Shell | Command | Expect |\n|---|-------|---------|--------|\n| 1 | %s | `%s` | exit 0 |\n", d.shell, d.command)
	}
	put(draftEnd, d.gate, why)
	return b.String()
}

// addRow puts the brief in the stream's table: by rendering a generated one again, else after the last row.
func (d *draft) addRow(readme, file string) (string, error) {
	if d.home.Board == "generated" {
		before, region, after, ok := between(readme, tableBegin, tableEnd)
		if !ok {
			return "", fmt.Errorf("board: generated but no %s / %s markers around the Briefs table", tableBegin, tableEnd)
		}
		self := Card{File: &BriefFile{Path: file, Title: d.title, Wave: d.wave, Effort: d.effort}, Num: d.num}
		return before + "\n" + d.renderTable(&Stream{Dir: d.dir}, region, self) + "\n" + after, nil
	}
	lines := strings.Split(readme, "\n")
	head := slices.IndexFunc(lines, func(l string) bool {
		l = lower(l)
		return isTableRow(l) && strings.Contains(l, "| brief ") && strings.Contains(l, "| wave ") && strings.Contains(l, "| status ")
	})
	if head < 0 {
		return "", errors.New("no Briefs table found (a `| # | Brief | Wave | ... |` header)")
	}
	end := head + 2
	for end < len(lines) && isTableRow(lines[end]) {
		end++
	}
	row := fmt.Sprintf("| %s | [%s](./%s) | %d | %s | todo | — | — |", d.num, d.title, file, d.wave, d.effort)
	return strings.Join(slices.Insert(lines, end, row), "\n"), nil
}

var inlineUnblocksRe = regexp.MustCompile(`^(\s*unblocks:\s*)\[(.*)\]\s*$`)

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// addUnblocks adds an id to a brief's unblocks list, touching no other byte.
func addUnblocks(content, id string) (string, error) {
	if _, _, err := briefdoc.Split(content); err != nil {
		return "", fmt.Errorf("frontmatter: %v", err)
	}
	lines := strings.Split(content, "\n")
	end := 1 + slices.IndexFunc(lines[1:], func(l string) bool { return strings.TrimSpace(l) == "---" })
	at := slices.IndexFunc(lines[:end], func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "unblocks:") })
	if at < 0 {
		return "", errors.New("no unblocks: key in frontmatter")
	}
	if m := inlineUnblocksRe.FindStringSubmatch(lines[at]); m != nil {
		var items []string
		for item := range strings.SplitSeq(m[2], ",") {
			if item = strings.TrimSpace(item); unquote(item) == id {
				return content, nil
			} else if item != "" {
				items = append(items, item)
			}
		}
		lines[at] = m[1] + "[" + strings.Join(append(items, strconv.Quote(id)), ", ") + "]"
		return strings.Join(lines, "\n"), nil
	}
	if strings.TrimSpace(lines[at]) != "unblocks:" {
		return "", fmt.Errorf("unblocks: is neither an inline list nor a block list this tool can edit — add %q by hand", id)
	}
	lead := "  "
	for at++; at < end; at++ {
		item := strings.TrimSpace(lines[at])
		if item != "-" && !strings.HasPrefix(item, "- ") {
			break
		}
		if unquote(strings.TrimPrefix(item, "-")) == id {
			return content, nil
		}
		lead = lines[at][:len(lines[at])-len(strings.TrimLeft(lines[at], " "))]
	}
	return strings.Join(slices.Insert(lines, at, lead+"- "+strconv.Quote(id)), "\n"), nil
}

// tryOut parses every planned file before any is written.
func (d *draft) tryOut(writes []fileWrite) error {
	dir, err := os.MkdirTemp("", "newbrief-validate-")
	if err != nil {
		return broken("cannot stage validation: %v", err)
	}
	defer os.RemoveAll(dir)
	for _, w := range writes {
		name := filepath.Base(w.path)
		if name == "README.md" {
			body := w.text
			if _, after, err := briefdoc.Split(w.text); err == nil {
				body = after
			}
			if _, err := parseBriefTable(body); err != nil {
				return usage("the edited README table would not parse: %v — writing nothing", err)
			}
			continue
		}
		staged := filepath.Join(dir, name)
		if err := os.WriteFile(staged, []byte(w.text), 0o644); err != nil {
			return broken("cannot stage %s: %v", name, err)
		}
		if _, err := parseBrief(staged, w.text, d.pinnedVersion); err != nil {
			return usage("the edited brief %s would not parse: %v — writing nothing", w.path, err)
		}
	}
	return nil
}

// commit writes every file, or puts back what it wrote.
func (d *draft) commit(writes []fileWrite) error {
	for i, w := range writes {
		what := ""
		err := os.MkdirAll(filepath.Dir(w.path), 0o755)
		if err == nil {
			what = "writing " + w.path + ": "
			err = os.WriteFile(w.path, []byte(w.text), 0o644)
		}
		if err == nil {
			continue
		}
		for _, done := range slices.Backward(writes[:i]) {
			undo := os.Remove
			if done.was != nil {
				undo = func(path string) error { return os.WriteFile(path, done.was, 0o644) }
			}
			if err := undo(done.path); err != nil {
				d.say("WARNING rollback of %s failed: %v", done.path, err)
			}
		}
		return broken("%s%v — rolled back, wrote nothing", what, err)
	}
	return nil
}
