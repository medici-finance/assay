package worker

import (
	"context"
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/statusgen/fact"
)

// Whether a check measures the work cannot be read from its text: there is always one more way to write a check that nothing can fail. So it
// is measured. The worker makes the program files of the change wrong and runs the checks that passed. If none of them fails then, they say
// nothing about that file, and a person looks before it lands. So does a person where it could not be found out: no proof is no pass.
//
// What is planted is a wrong value and not a crash: that a program breaks off is also seen by a check that only starts it. And a check that
// fails has noticed it only if it passes with the same text in the file and right values. Otherwise it looks at the text, or the file cannot
// be built like this. That run also shows which files the checks run at all.

// All limits of this.
const (
	plantUnits = 12               // functions of one file, one by one
	plantBytes = 1 << 20          // a source
	plantFloor = 90 * time.Second // for all of it, and plantTimes what the checks took themselves, up to plantCap
	plantTimes = 3
	plantCap   = 20 * time.Minute
	plantSoft  = 2                // times what the checks took: after that nothing new is begun that is only a closer look
	plantSlow  = 20 * time.Second // a check that takes longer is not run twice for the same question
	plantEach  = 20 * time.Second // for one run of a check, and plantTimes what it took itself
)

// source is a program file that is made wrong.
type source struct {
	name  string
	ext   string // of its language
	text  string
	plans []plan
}

// planting is what became of it.
type planting struct {
	noticed map[string]string // by file: the check that noticed
	ask     string            // why a person must look
	notes   []string          // what a reviewer should know
}

type finding int

const (
	unseen   finding = iota // every check passes with it
	unclear                 // the only checks that do not pass broke off or gave no answer, or it cannot be built with it
	seen                    // a check fails with it, and with nothing else
	examiner                // no check notices, but the file is itself what looks at the work
)

// plant makes the changed program files wrong and sees which checks notice. checks passed, the quickest first. After soft it only ends
// what it has begun.
func (w *worker) plant(ctx context.Context, checks []api.Check, took map[string]time.Duration, limit, soft time.Duration) (p planting) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	p.noticed = map[string]string{}
	files, tests, err := w.sources(ctx)
	if len(files) == 0 && err == nil {
		return p
	}
	r := planter{w: w, checks: checks, took: took, same: map[string]bool{}, marks: map[string]bool{}, by: map[string]string{}, soft: time.Now().Add(soft)}
	found := r.findings(ctx, files, tests != nil)
	list := func(want ...string) (l []string) {
		for _, f := range files {
			if slices.Contains(want, found[f.name]) {
				l = append(l, f.name)
			}
		}
		return l
	}
	for _, name := range list(noticed, together) {
		p.noticed[name] = r.by[name]
	}
	var ask []string
	ids := make([]string, len(checks))
	for i, c := range checks {
		ids[i] = c.ID
	}
	these := "the checks (" + short(ids, 6) + ")"
	say := func(l []string, format string) {
		if len(l) > 0 {
			if len(l) > 1 {
				format = strings.NewReplacer("read it.", "read them.", " gives ", " give ", "its lists", "their lists").Replace(format)
			}
			ask = append(ask, fmt.Sprintf(format, shortPaths(l, 4)))
		}
	}
	if len(tests) > 0 { // the files are not of this change, and it is enough that the tests notice anything
		if len(p.noticed) > 0 {
			return p
		}
		only := "The change adds or edits only tests (" + shortPaths(tests, 4) + "), and "
		if l := list(blind, unread); len(l) == len(files) {
			say(l, only+these+" pass as well when %s gives wrong results.")
		} else {
			say(list(blind, unread, unsure, late), only+"whether "+these+" notice wrong results of %s could not be found out. Please read them.")
		}
		p.ask = strings.Join(ask, " ")
		return p
	}
	say(list(unread), "No check runs %s. Please read it.")
	say(list(blind), "T"+these[1:]+" pass as well when %s gives wrong results, so they do not show that it works.")
	say(list(unsure), "Whether "+these+" notice wrong results of %s could not be found out. Please read it.")
	say(list(late), "There was no time to see whether "+these+" notice wrong results of %s. Please read it.")
	if l := list(together); len(l) > 0 {
		p.notes = append(p.notes, "The checks notice it when all changed files give wrong results, but for each alone there was no time to see it: "+shortPaths(l, 4)+".")
	}
	if l := list(plain); len(l) > 0 {
		p.notes = append(p.notes, "Nothing could be made wrong in "+shortPaths(l, 4)+", as it gives no values: only the text shows whether it is right.")
	}
	r.closer(ctx, files, found, &p, say)
	p.ask = strings.Join(ask, " ")
	return p
}

// What is known of a file in the end.
const (
	noticed  = "noticed"
	together = "together" // when all files are wrong at once
	unread   = "unread"   // no check runs it
	blind    = "blind"
	unsure   = "unsure"
	late     = "late"
	plain    = "plain" // it is read, but gives no values, as a list of types
	itself   = "judge" // it is itself what looks at the work
)

// findings: first all files at once, as that tells most in the least time, then each alone. What was found stays found when the time ends.
func (r *planter) findings(ctx context.Context, files []source, any bool) map[string]string {
	found := map[string]string{}
	var with []source
	tried := false
	for _, f := range files {
		found[f.name] = late
		if len(f.plans) > 0 && len(f.plans[0].Units) > 0 {
			with = append(with, f)
			continue
		}
		if tried && !r.time() {
			continue
		}
		tried = true
		if got, err := r.garbage(ctx, f); err == nil {
			found[f.name] = map[finding]string{unseen: unread, unclear: unsure}[got]
			if got == unclear && len(f.plans) > 0 {
				found[f.name] = plain
			}
		}
	}
	if len(with) == 0 {
		return found
	}
	with, err := r.trace(ctx, with, found)
	if err != nil || len(with) == 0 {
		return found
	}
	all, err := r.notice(ctx, with, 0, nil, asWrong)
	if err != nil {
		return found
	}
	first := map[finding]string{unseen: blind, unclear: unsure, seen: together}[all]
	by := r.last
	for _, f := range with {
		found[f.name] = first
		if all == seen {
			r.by[f.name] = by
		}
	}
	if all == seen && any {
		return found
	}
	for _, f := range with {
		if r.idle(f) {
			found[f.name] = unread
			delete(r.by, f.name)
			continue
		}
		if !r.time() && (len(with) > 1 || all != seen) {
			continue
		}
		known := -1
		if len(with) == 1 {
			known = int(all)
		}
		got, err := r.file(ctx, f, known)
		if err != nil {
			break
		}
		found[f.name] = map[finding]string{unseen: blind, unclear: unsure, seen: noticed, examiner: itself}[got]
		if got == seen {
			r.by[f.name] = r.last
		} else {
			delete(r.by, f.name)
		}
	}
	for _, f := range with { // a test that is built with what it tests, and has no name that a test runner goes by
		if found[f.name] == blind && !scripts[f.ext] && brief.LikeTest(f.name) && r.noticedWith(f.name) {
			found[f.name] = itself
		}
	}
	return found
}

// noticedWith: a check that names this file notices when another one is wrong.
func (r *planter) noticedWith(name string) bool {
	for _, c := range r.checks {
		for f, id := range r.by {
			if f != name && id == c.ID && strings.Contains(c.Run, path.Base(name)) {
				return true
			}
		}
	}
	return false
}

// idle: with right values the checks left no mark of this file, though it would leave one.
func (r *planter) idle(f source) bool {
	return f.plans[0].Loads && !r.marks[f.name+"m"] || f.plans[0].Marks && !r.marks[f.name+"r"]
}

// time: what the checks take still fits in before soft.
func (r *planter) time() bool {
	var all time.Duration
	for _, c := range r.checks {
		all += r.took[c.ID]
	}
	return time.Now().Add(all).Before(r.soft)
}

// closer looks at what a noticed file has in it, while there is time: whether an empty list is noticed too, and each function alone.
func (r *planter) closer(ctx context.Context, files []source, found map[string]string, p *planting, say func([]string, string)) {
	text := briefText(r.w.spec.Brief)
	var empty, asked, same, untried []string
	answer := ""
	for _, f := range files {
		if s := found[f.name]; s != noticed && s != together {
			continue
		}
		if r.marks[f.name+"e"] && !r.marks[f.name+"l"] {
			empty = append(empty, f.name)
			continue
		}
		if r.marks[f.name+"t"] != r.marks[f.name+"f"] {
			same = append(same, f.name)
			answer = fmt.Sprint(r.marks[f.name+"t"])
		}
		units := f.plans[0].Units
		if len(units) < 2 && !r.marks[f.name+"l"] {
			continue
		}
		if found[f.name] == together {
			continue // said before
		}
		if r.marks[f.name+"l"] {
			if !r.time() {
				untried = append(untried, f.name)
				continue
			}
			got, err := r.notice(ctx, []source{f}, 0, nil, asHollow)
			if err != nil {
				untried = append(untried, f.name)
				continue
			}
			if got == unseen {
				empty = append(empty, f.name)
				continue
			}
		}
		if len(units) < 2 {
			continue
		}
		var none []string
		for i, u := range units[:min(len(units), plantUnits)] {
			if !r.time() {
				untried = append(untried, f.name)
				break
			}
			got, err := r.notice(ctx, []source{f}, 0, []int{i}, asWrong)
			if err != nil {
				untried = append(untried, f.name)
				break
			}
			if got != unseen {
				continue
			}
			if names(text, u) {
				asked = append(asked, u)
			} else {
				none = append(none, u)
			}
		}
		if len(none) > 0 {
			p.notes = append(p.notes, "No check notices when this part of "+brief.Names([]string{f.name})+" alone gives wrong results: "+short(none, 6)+".")
		}
	}
	say(empty, "The checks see only empty lists from %s, or pass as well when its lists are empty.")
	say(same, "In the checks the answer of %s is always "+answer+", so they do not show that it can be anything else.")
	say(asked, "The brief names %s, and no check notices when that alone gives wrong results.")
	if len(untried) > 0 {
		p.notes = append(p.notes, "There was no time to see whether a check notices wrong results of each function of "+shortPaths(untried, 4)+".")
	}
}

// briefText is what a brief says, without the fields at its top.
func briefText(s string) string {
	if parts := strings.SplitN(s, "\n---", 2); strings.HasPrefix(s, "---") && len(parts) == 2 {
		return parts[1]
	}
	return s
}

// names: a text has the name of a function in it, written as code or in a form that no plain word has.
func names(text, unit string) bool {
	name := regexp.QuoteMeta(unit[strings.LastIndex(unit, ".")+1:])
	if plainWord.MatchString(name) {
		return regexp.MustCompile("`[^`\n]*\\b" + name + "\\b[^`\n]*`|\\b" + name + `\(`).MatchString(text)
	}
	return regexp.MustCompile(`(^|[^\w$])` + name + `($|[^\w$])`).MatchString(text)
}

var plainWord = regexp.MustCompile(`^[A-Z]?[a-z]*$`)

func shortPaths(paths []string, n int) string {
	if len(paths) > n {
		return brief.Names(paths[:n]) + fmt.Sprintf(", %d more", len(paths)-n)
	}
	return brief.Names(paths)
}

func short(l []string, n int) string {
	if len(l) > n {
		l = append(slices.Clone(l[:n]), fmt.Sprintf("%d more", len(l)-n))
	}
	return strings.Join(l, ", ")
}

// sources are the changed program files in which something new stands. Where the change brings only tests, they are the files that these
// tests read, and tests names them.
func (w *worker) sources(ctx context.Context) (l []source, tests []string, err error) {
	if err := w.freshRow(ctx); err != nil {
		return nil, nil, err
	}
	old := map[string][]string{}
	var names []string
	for _, p := range w.mine.changed {
		if text, err := w.git(ctx, nil, "show", w.spec.Old.Parent+":"+p); err == nil { // it was there before
			ext := languageOf(p, text)
			old[ext] = append(old[ext], text)
		}
		if text, there := w.read(p); !there || languageOf(p, text) == "" {
			continue
		}
		if brief.IsTest(p) {
			tests = append(tests, p)
		} else {
			names = append(names, p)
		}
	}
	if len(names) > 0 {
		tests = nil
	} else {
		old = nil
		names = w.readBy(tests)
	}
	for _, p := range names {
		f := source{name: p}
		f.text, _ = w.read(p)
		f.ext = languageOf(p, f.text)
		if f.plans, err = w.plans(ctx, p, f.ext, f.text, old[f.ext]); err == nil && !f.plans[0].Same && len(f.plans[0].Units) == 0 {
			f.plans, err = w.plans(ctx, p, f.ext, f.text, nil) // what changed gives no value, such as a type: then all that uses it
		}
		if ctx.Err() != nil { // what is not read by now is not tried either
			f.plans, err = nil, nil
			l = append(l, f)
			continue
		} else if err != nil {
			f.plans = nil
		} else if f.plans[0].Same || tests != nil && len(f.plans[0].Units) == 0 {
			continue
		}
		for i := range f.plans {
			f.plans[i].mark = filepath.Join(w.cfg.Dir, fmt.Sprint(marks, len(l), "-"))
		}
		l = append(l, f)
	}
	return l, tests, nil
}

// read gives the text of a file of the checkout that is a file and not a link.
func (w *worker) read(name string) (string, bool) {
	full := filepath.Join(w.repo, name)
	if st, err := os.Lstat(full); err != nil || !st.Mode().IsRegular() || st.Size() > plantBytes {
		return "", false
	}
	b, err := os.ReadFile(full)
	return string(b), err == nil
}

var (
	pyImport = regexp.MustCompile(`(?m)^\s*(?:from\s+([\w.]+)\s+import|import\s+([\w.]+))`)
	jsImport = regexp.MustCompile(`(?:require\(|from\s+|import\s+|import\()\s*['"](\.[^'"]+)['"]`)
)

// readBy are the program files that these tests read, by what they import.
func (w *worker) readBy(tests []string) (l []string) {
	add := func(p string) {
		if p = path.Clean(p); brief.Program(p) && !brief.IsTest(p) && !slices.Contains(l, p) {
			if _, there := w.read(p); there {
				l = append(l, p)
			}
		}
	}
	for _, t := range tests {
		text, _ := w.read(t)
		dir := path.Dir(t)
		switch path.Ext(t) {
		case ".go":
			more, _ := filepath.Glob(filepath.Join(w.repo, dir, "*.go"))
			for _, m := range more {
				add(path.Join(dir, filepath.Base(m)))
			}
		case ".py":
			for _, m := range pyImport.FindAllStringSubmatch(text, -1) {
				name := strings.ReplaceAll(strings.Trim(m[1]+m[2], "."), ".", "/")
				for d := dir; ; d = path.Dir(d) {
					for _, at := range []string{name + ".py", name + "/__init__.py", "src/" + name + ".py"} {
						add(path.Join(d, at))
					}
					if d == "." {
						break
					}
				}
			}
		case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
			for _, m := range jsImport.FindAllStringSubmatch(text, -1) {
				for _, end := range []string{"", ".js", ".mjs", ".cjs", ".ts", "/index.js", "/index.ts"} {
					add(path.Join(dir, m[1]+end))
				}
			}
		}
	}
	return l
}

type planter struct {
	w      *worker
	checks []api.Check
	took   map[string]time.Duration
	same   map[string]bool   // by check and file: it does not pass with the text of what is planted and right values
	marks  map[string]bool   // by file and letter: what the file did while the checks ran with right values
	by     map[string]string // by file: the check that noticed
	last   string            // the check that noticed last
	soft   time.Time
}

// trace runs the checks with the text of everything that will be planted, but with right values. It gives back the files with which that can
// be built, and notes which checks look at the text and which files the checks run.
func (r *planter) trace(ctx context.Context, files []source, found map[string]string) ([]source, error) {
	for _, c := range r.checks {
		pass, err := r.right(ctx, c, files)
		if err != nil {
			return nil, err
		}
		if pass {
			continue
		}
		var good []source // one by one, to see which file it is
		for _, f := range files {
			alone := len(files) == 1
			if !alone {
				if alone, err = r.right(ctx, c, []source{f}); err != nil {
					return nil, err
				} else if alone {
					good = append(good, f)
					continue
				}
			}
			builds, err := r.builds(ctx, f)
			if err != nil {
				return nil, err
			}
			if !builds {
				found[f.name] = unsure
				continue
			}
			r.same[c.ID+" "+f.name] = true
			good = append(good, f)
		}
		if files = good; len(files) == 0 {
			break
		}
	}
	return files, nil
}

// right runs a check with right values, and collects the marks.
func (r *planter) right(ctx context.Context, c api.Check, files []source) (bool, error) {
	_, o, err := r.run(ctx, c, files, func(f source) string { return f.plans[0].apply(f.text, nil, asRight) })
	return o.result == fact.Pass, err
}

// file finds out whether any check notices that a file gives wrong results: first all that the change has in it at once, then one by one, as
// one fault can hide another or break the program off. known is what the first gave, if it is known.
func (r *planter) file(ctx context.Context, f source, known int) (finding, error) {
	best := unseen
	for i, p := range f.plans {
		if p.silent && (p.speaks || r.marks[f.name+"s"]) {
			continue // all that a check could see is that there is no output at all
		}
		got := finding(known)
		var err error
		if i > 0 || known < 0 {
			got, err = r.notice(ctx, []source{f}, i, nil, asWrong)
		}
		for n := 0; err == nil && got != seen && len(p.Units) > 1 && n < min(len(p.Units), plantUnits) && r.time(); n++ {
			var one finding
			one, err = r.notice(ctx, []source{f}, i, []int{n}, asWrong)
			got = max(got, one)
		}
		if err != nil || got == seen {
			return got, err
		}
		best = max(best, got)
	}
	if best == unseen {
		judges, err := r.judges(ctx, f)
		if err != nil || judges {
			return examiner, err
		}
	}
	return best, nil
}

// notice runs the checks with some functions of some files wrong, until one notices. It must do so twice, as a comparison that nobody waits
// for fails only now and then.
func (r *planter) notice(ctx context.Context, files []source, plan int, units []int, how mode) (finding, error) {
	best := unseen
	for _, c := range r.checks {
		if slices.ContainsFunc(files, func(f source) bool { return r.same[c.ID+" "+f.name] }) {
			continue // it looks at the text
		}
		got := seen
		for range 2 {
			row, o, err := r.run(ctx, c, files, func(f source) string { return f.plans[min(plan, len(f.plans)-1)].apply(f.text, units, how) })
			if err != nil {
				return best, err
			}
			switch {
			case o.result == fact.Pass:
				got = unseen
			case !o.tells() || killed(row) || !files[0].plans[min(plan, len(files[0].plans)-1)].errors && r.w.brokeOff(row.Output, files):
				got = min(got, unclear)
			}
			if got != seen || r.took[c.ID] > plantSlow {
				break
			}
		}
		if got == seen {
			r.last = c.ID
			return seen, nil
		}
		best = max(best, got)
	}
	return best, nil
}

// killed: a program that was ended from outside, or ended itself so, has given no answer. One that aborts has: that is how C asserts.
func killed(row api.RowResult) bool {
	return row.ExitCode < 0 || row.ExitCode > 128 && row.ExitCode != 134 || bySignal.MatchString(row.Output)
}

var bySignal = regexp.MustCompile(`(?m)\bsignal: (?:killed|terminated)|\b(?:Killed|Terminated)$`)

// builds: the file is sound with this text in it, so a check that does not pass with it looks at the text.
func (r *planter) builds(ctx context.Context, f source) (bool, error) {
	text := f.plans[0].apply(f.text, nil, asRight)
	how, ok := map[string]string{".go": "go build -o /dev/null", ".sh": "bash -n", ".bash": "bash -n", ".rb": "ruby -c", ".pl": "perl -c", ".pm": "perl -c", ".php": "php -l"}[f.ext]
	if !ok {
		if _, unsure := others[f.ext]; unsure {
			return false, nil
		}
		_, err := r.w.plans(ctx, f.name, f.ext, text, nil)
		return err == nil, ctx.Err()
	}
	at := "'./" + f.name + "'"
	if f.ext == ".go" {
		at = "'./" + path.Dir(f.name) + "'"
	}
	check := api.Check{ID: "build", Class: "ci", Run: how + " " + at, Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	_, o, err := r.run(ctx, check, []source{f}, func(source) string { return text })
	return o.result == fact.Pass, err
}

// garbage is for a file that cannot be made wrong in a finer way. If no check notices that nothing of it is left, none of them reads it.
func (r *planter) garbage(ctx context.Context, f source) (finding, error) {
	for _, c := range r.checks {
		_, o, err := r.run(ctx, c, []source{f}, func(source) string { return "\x01 no program\n" })
		if err != nil || o.result != fact.Pass {
			return unclear, err
		}
	}
	return unseen, nil
}

// marks are files beside the checkout, which a planted program writes: the number of its file, and a letter for what it did.
const marks = "mark-"

// run runs one check with another text in some files.
func (r *planter) run(ctx context.Context, c api.Check, files []source, text func(source) string) (row api.RowResult, o outcome, err error) {
	r.w.rowCap = plantEach + plantTimes*r.took[c.ID]
	defer func() { r.w.rowCap = 0 }()
	old, _ := filepath.Glob(filepath.Join(r.w.cfg.Dir, marks+"*"))
	for _, m := range old {
		_ = os.Remove(m)
	}
	defer func() {
		for _, f := range files {
			for _, letter := range []string{"m", "r", "l", "e", "t", "f", "s"} {
				if len(f.plans) == 0 {
					continue
				}
				if st, err := os.Stat(f.plans[0].mark + letter); err == nil && (letter != "s" || st.Size() > 0) {
					r.marks[f.name+letter] = true
				}
			}
		}
	}()
	return r.w.row(ctx, c, func() error {
		for _, f := range files {
			t := text(f)
			if f.ext == ".go" { // for a check that also looks at the form
				if b, err := format.Source([]byte(t)); err == nil {
					t = string(b)
				}
			}
			if err := os.WriteFile(filepath.Join(r.w.repo, f.name), []byte(t), 0o644); err != nil {
				return err
			}
		}
		return r.w.gitAll(ctx, []string{"commit", "-qa", "--allow-empty", "--no-verify", "-m", "the change, with wrong results"})
	})
}

// scripts are run as they are. Everything else a command only builds.
var scripts = map[string]bool{".sh": true, ".bash": true, ".py": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".mts": true, ".cts": true, ".rb": true, ".pl": true, ".php": true, ".lua": true, ".awk": true}

// judges: a check runs the file, and with it that check fails when the rest of the work is not there. So the file is itself what looks at the
// work, and that nobody looks at its own words is nothing special.
func (r *planter) judges(ctx context.Context, f source) (bool, error) {
	if !scripts[f.ext] {
		return false, nil // a command does not run it, but builds it
	}
	for _, c := range r.checks {
		if !strings.Contains(c.Run, path.Base(f.name)) {
			continue
		}
		var back, gone []string
		for _, p := range r.w.mine.changed {
			switch {
			case p == f.name || brief.IsTest(p) || strings.Contains(c.Run, path.Base(p)):
			case slices.Contains(r.w.mine.added, p):
				gone = append(gone, p)
			default:
				back = append(back, p)
			}
		}
		if len(back)+len(gone) == 0 {
			continue
		}
		row, o, err := r.w.row(ctx, c, func() error { return r.w.putBack(ctx, back, gone) })
		if err != nil || o.result == fact.Fail && !killed(row) && !broke(row.Output) {
			return err == nil, err
		}
	}
	return false, nil
}

var (
	noBuild  = regexp.MustCompile(`(?m)\[(?:build|setup) failed\]|^# \S+\n\S+\.go:\d+|^\S+\.go:\d+:\d+: |: (?:fatal )?error: |^error(?:\[E\d+\])?: `)
	goPanic  = regexp.MustCompile(`(?m)^\s*panic: |^fatal error: `)
	asserted = regexp.MustCompile(`(?mi)\bAssert\w*Error\b|ERR_ASSERTION|^E\s+assert\b|--- FAIL: |\bassertion\b.*\bfailed`)
	threw    = regexp.MustCompile(`(?m)^Traceback \(most recent call last\):|^E\s+[\w.]+(?:Error|Exception)\b|\b(?:Type|Reference|Range|Syntax|Name|Key|Index|Attribute|ModuleNotFound|Import|NoMethod)Error\b`)

	goFrame = regexp.MustCompile(`(?m)^\t(\S+\.go):\d+`)
	pyFrame = regexp.MustCompile(`(?m)^\s*File "([^"]+)", line \d+|^(\S+\.py):\d+: \w`)
	jsFrame = regexp.MustCompile(`(?m)\bat .*?(?:file://)?(/[^\s():]+):\d+:\d+\)?$`)
)

// broke: the output is that of a program which broke off or was not built, and not that of a test which found a wrong value.
func broke(out string) bool {
	return noBuild.MatchString(out) || goPanic.MatchString(out) || threw.MatchString(out) && !asserted.MatchString(out)
}

// brokeOff: what broke off is the code that is made wrong. A test that breaks off over a wrong value has noticed it.
func (w *worker) brokeOff(out string, files []source) bool {
	if !broke(out) {
		return false
	}
	if noBuild.MatchString(out) {
		return true
	}
	where := "" // the innermost place in the checkout
	ours := func(p string) bool {
		if p == "<string>" || p == "<stdin>" {
			return true
		}
		rel, err := filepath.Rel(w.repo, p)
		if !filepath.IsAbs(p) {
			rel, err = filepath.Clean(p), nil
		}
		return err == nil && !strings.HasPrefix(rel, "..") && !strings.HasPrefix(p, "<")
	}
	switch {
	case goPanic.MatchString(out):
		for _, m := range goFrame.FindAllStringSubmatch(out[goPanic.FindStringIndex(out)[0]:], -1) {
			if where == "" && ours(m[1]) {
				where = m[1]
			}
		}
	case jsFrame.MatchString(out):
		for _, m := range jsFrame.FindAllStringSubmatch(out, -1) {
			if where == "" && ours(m[1]) {
				where = m[1]
			}
		}
	default:
		for _, m := range pyFrame.FindAllStringSubmatch(out, -1) {
			if ours(m[1] + m[2]) {
				where = m[1] + m[2]
			}
		}
	}
	return where == "" || slices.ContainsFunc(files, func(f source) bool { return path.Base(f.name) == path.Base(where) })
}

// plantTime is how long all of this may take.
func plantTime(spent time.Duration) time.Duration {
	return min(plantCap, max(plantFloor, plantTimes*spent))
}
