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
// is measured. The worker makes the program files of the change wrong, one after the other, and runs the checks that passed. If none of them
// fails then, they say nothing about that file, and a person looks before it lands.
//
// What is planted is a wrong value and not a crash: that a program breaks off is also seen by a check that only starts it. And a check that
// fails has noticed it only if it passes with the same text in the file and right values. Otherwise it looks at the text, or the file cannot
// be built like this.

// All limits of this.
const (
	plantFiles = 20              // files of one change
	plantUnits = 12              // functions of one file, one by one
	plantBytes = 1 << 20         // a source
	plantFloor = 2 * time.Minute // for all of it, and plantTimes what the checks took themselves, up to plantCap
	plantTimes = 3
	plantCap   = 20 * time.Minute
	plantEach  = 30 * time.Second // for one run of a check, and plantTimes what it took itself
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
	unclear                 // the only checks that do not pass broke off or gave no answer
	unbuilt                 // it cannot be built with it
	seen                    // a check fails with it, and with nothing else
	examiner                // no check notices, but the file is itself what looks at the work
)

// plant makes the changed program files wrong and sees which checks notice. checks passed, the quickest first.
func (w *worker) plant(ctx context.Context, checks []api.Check, took map[string]time.Duration, limit time.Duration) (p planting) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	p.noticed = map[string]string{}
	files, tests, err := w.sources(ctx)
	var blind, unknown, late []string
	run := planter{w: w, checks: checks, took: took, same: map[string]bool{}, spoke: map[string]bool{}}
	for _, f := range files[:min(len(files), plantFiles)] {
		var got finding
		if got, err = run.file(ctx, f); err != nil {
			late = append(late, f.name)
			continue
		}
		if len(tests) > 0 && got == seen {
			blind = nil
			p.noticed[f.name] = run.by
			break // it is enough that they notice anything
		}
		switch got {
		case examiner:
		case seen:
			p.noticed[f.name] = run.by
		case unseen:
			blind = append(blind, f.name)
		default:
			unknown = append(unknown, f.name)
		}
	}
	for _, f := range files[min(len(files), plantFiles):] {
		late = append(late, f.name)
	}
	ids := make([]string, len(checks))
	for i, c := range checks {
		ids[i] = c.ID
	}
	switch {
	case len(blind) == 0:
	case len(tests) > 0:
		if len(blind) == len(files) {
			p.ask = "The change adds or edits only tests (" + short(tests, 4) + "), and the checks (" + short(ids, 6) + ") pass as well when " + short(blind, 4) + " gives wrong results."
		}
	default:
		p.ask = "The checks (" + short(ids, 6) + ") pass as well when " + short(blind, 4) + " gives wrong results, so they do not show that it works."
	}
	if len(unknown) > 0 {
		p.notes = append(p.notes, "Whether a check notices wrong results of "+short(unknown, 4)+" could not be found out.")
	}
	if len(tests) > 0 { // the files are not of this change
		return p
	}
	for _, f := range files {
		if err != nil || p.noticed[f.name] == "" || len(f.plans[0].Units) < 2 {
			continue
		}
		var none []string
		for i, u := range f.plans[0].Units[:min(len(f.plans[0].Units), plantUnits)] {
			var got finding
			if got, err = run.units(ctx, f, 0, []int{i}); err != nil {
				late = append(late, "some functions of "+f.name)
				break
			}
			if got == unseen {
				none = append(none, u)
			}
		}
		if len(none) > 0 {
			p.notes = append(p.notes, "No check notices when this part of "+f.name+" alone gives wrong results: "+short(none, 6)+".")
		}
	}
	if len(late) > 0 {
		p.notes = append(p.notes, "There was no time to see whether a check notices wrong results of "+short(late, 4)+".")
	}
	return p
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
		if ctx.Err() != nil {
			return l, tests, ctx.Err()
		} else if err != nil {
			f.plans = nil
		} else if f.plans[0].Same || tests != nil && len(f.plans[0].Units) == 0 {
			continue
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
	same   map[string]bool // by check and file: it passes with the text of what is planted and right values
	spoke  map[string]bool // by file: as a script, it had something to say
	by     string          // the check that noticed last
}

// file finds out whether any check notices that a file gives wrong results: first all that the change has in it at once, then one by one, as
// one fault can hide another or break the program off.
func (r *planter) file(ctx context.Context, f source) (finding, error) {
	if len(f.plans) == 0 || len(f.plans[0].Units) == 0 {
		return r.garbage(ctx, f)
	}
	best := unseen
	for i, p := range f.plans {
		got, err := r.units(ctx, f, i, nil)
		for n := 0; err == nil && got != seen && len(p.Units) > 1 && n < min(len(p.Units), plantUnits); n++ {
			var one finding
			one, err = r.units(ctx, f, i, []int{n})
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

// units runs the checks with some functions of a file wrong, until one notices.
func (r *planter) units(ctx context.Context, f source, i int, units []int) (finding, error) {
	p := f.plans[i]
	best := unseen
	for _, c := range r.checks {
		row, o, err := r.run(ctx, c, f, p.apply(f.text, units, true))
		if err != nil {
			return best, err
		}
		if o.result == fact.Pass {
			continue
		}
		if !o.tells() {
			best = max(best, unclear)
			continue
		}
		key := c.ID + " " + f.name + " " + fmt.Sprint(i)
		same, known := r.same[key]
		if !known {
			text := p.apply(f.text, units, false)
			was, right, err := r.run(ctx, c, f, text)
			if err != nil {
				return best, err
			}
			if same = right.result == fact.Pass; !same {
				if builds, err := r.builds(ctx, f, text); err != nil {
					return best, err
				} else if !builds || brokeOff(was.Output) {
					return max(best, unbuilt), nil
				}
			}
			r.same[key] = same
		}
		switch {
		case !same: // it looks at the text
		case !p.errors && brokeOff(row.Output):
			best = max(best, unclear)
		case p.silent && (p.speaks || r.spoke[f.name]):
			// all it sees is that there is some output
		default:
			r.by = c.ID
			return seen, nil
		}
	}
	return best, nil
}

// builds: the file is sound with this text in it, so a check that does not pass with it looks at the text.
func (r *planter) builds(ctx context.Context, f source, text string) (bool, error) {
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
	_, o, err := r.run(ctx, api.Check{ID: "build", Class: "ci", Run: how + " " + at, Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}}, f, text)
	return o.result == fact.Pass, err
}

// garbage is for a file that cannot be made wrong in a finer way. If no check notices that nothing of it is left, none of them reads it.
func (r *planter) garbage(ctx context.Context, f source) (finding, error) {
	for _, c := range r.checks {
		_, o, err := r.run(ctx, c, f, "\x01 no program\n")
		if err != nil || o.result != fact.Pass {
			return unclear, err
		}
	}
	return unseen, nil
}

// run runs one check with another text in one file.
func (r *planter) run(ctx context.Context, c api.Check, f source, text string) (row api.RowResult, o outcome, err error) {
	if f.ext == ".go" { // for a check that also looks at the form
		if b, err := format.Source([]byte(text)); err == nil {
			text = string(b)
		}
	}
	r.w.rowCap = plantEach + plantTimes*r.took[c.ID]
	defer func() { r.w.rowCap = 0 }()
	defer func() {
		if st, err := os.Stat(filepath.Join(r.w.cfg.Dir, spoke)); err == nil && st.Size() > 0 {
			r.spoke[f.name] = true
		}
	}()
	return r.w.row(ctx, c, func() error {
		if err := os.WriteFile(filepath.Join(r.w.repo, f.name), []byte(text), 0o644); err != nil {
			return err
		}
		return r.w.gitAll(ctx, []string{"commit", "-qa", "--allow-empty", "--no-verify", "-m", "the change, with wrong results"})
	})
}

// judges: a check runs the file, and with it that check fails when the rest of the work is not there. So the file is itself what looks at the
// work, and that nobody looks at its own words is nothing special.
func (r *planter) judges(ctx context.Context, f source) (bool, error) {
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
		if err != nil || o.result == fact.Fail && !brokeOff(row.Output) {
			return err == nil, err
		}
	}
	return false, nil
}

var (
	noBuild  = regexp.MustCompile(`(?m)\[(?:build|setup) failed\]|^# \S+\n\S+\.go:\d+|^\S+\.go:\d+:\d+: `)
	goPanic  = regexp.MustCompile(`(?m)^\s*panic: |^fatal error: `)
	asserted = regexp.MustCompile(`(?m)\bAssert\w*Error\b|ERR_ASSERTION|^E\s+assert\b|--- FAIL: `)
	threw    = regexp.MustCompile(`(?m)^Traceback \(most recent call last\):|^E\s+[\w.]+(?:Error|Exception)\b|\b(?:Type|Reference|Range|Syntax|Name|Key|Index|Attribute|ModuleNotFound|Import|NoMethod)Error\b`)
)

// brokeOff: the output is that of a program which broke off or was not built, and not that of a test which found a wrong value.
func brokeOff(out string) bool {
	return noBuild.MatchString(out) || goPanic.MatchString(out) || threw.MatchString(out) && !asserted.MatchString(out)
}

// plantTime is how long all of this may take.
func plantTime(spent time.Duration) time.Duration {
	return min(plantCap, max(plantFloor, plantTimes*spent))
}
