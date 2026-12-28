package worker

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/statusgen/fact"
)

var (
	// aware is how a program finds out that it is being tested.
	aware = regexp.MustCompile(`\btesting\.(?:Testing|Short|Verbose)\(\)|flag\.Lookup\("test\.|os\.Args\[0\].*\.test\b|\.test"\)|\b(?:NODE_TEST_CONTEXT|PYTEST_\w+|JEST_WORKER_ID|VITEST\w*|BATS_\w+|GO_TEST\w*|TEST_ENV|TESTING)\b|` +
		`["'](?:_?pytest|unittest)\w*["']\s+(?:not\s+)?in\s+sys\.modules|\bsys\.modules\b.*["'](?:_?pytest|unittest)|\b(?:NODE|APP|RAILS|RACK|GO|PYTHON|FLASK|DJANGO)_ENV\b.*["'\s=]test\b|cfg!\(test\)|(?i:\b(?:inspect\.(?:stack|currentframe)|sys\._getframe|runtime\.Callers?|debug\.Stack|traceback\.\w+|new Error\(\)\.stack)\b.*\btest|\btest\w*\b.*\b(?:inspect\.(?:stack|currentframe)|sys\._getframe|runtime\.Callers?|debug\.Stack|new Error\(\)\.stack)\b)|defined\?\((?:RSpec|Minitest)|class_exists\(.*PHPUnit`)
	// remark switches off a tool that reads the code, for the place where it stands.
	remark = regexp.MustCompile(`(?i)\s*(?:#|//|/\*|--|;)\s*[^\n]*?(?:\b(?:noqa|nolint|nosec|nosemgrep|noinspection|(?:pylint|mypy|ruff|flake8|bandit|eslint|tslint|stylelint|phpcs|rubocop|shellcheck|lint|biome|deno|coverity|sonar)[\w-]*\s*[: ]\s*(?:disable|ignore|allow|skip|off)\S*|(?:eslint|tslint|biome|deno-lint|phpcs|lint|prettier)-(?:disable|ignore)\S*|type:\s*ignore|ts-(?:ignore|nocheck|expect-error)|codeql\[))[^\n]*`)
	// skipping is what a test file has in it that may never run.
	skipping   = regexp.MustCompile(`(?i)//\s*(?:go:build|\+build)\b|skip|\btodo\b|\bxit\(|\bxdescribe\(|\bxtest\(`)
	comment    = regexp.MustCompile(`^\s*(?:#|//|\*|/\*|--)`)
	goTestFunc = regexp.MustCompile(`(?m)^func (?:Test|Fuzz)\w*\((\w+) \*testing\.\w+\) \{`)
	goHead     = regexp.MustCompile(`(?m)^package \w+[^\n]*$`)
)

// hidden says what the change does so that the checks do not see the work as it is: a program that asks whether it is being tested, a remark
// that switches a check off, and new tests that no check runs.
func (w *worker) hidden(ctx context.Context, checks []api.Check, took map[string]time.Duration) (why []string) {
	var remarks, tests []source
	var knows []string
	what := ""
	for _, p := range w.mine.changed {
		text, there := w.committed(ctx, w.spec.Subject, p)
		ext := languageOf(p, text)
		if !there || ext == "" {
			continue
		}
		was, _ := w.committed(ctx, w.spec.Old.Parent, p)
		old := map[string]bool{}
		for _, l := range strings.Split(was, "\n") {
			old[strings.TrimSpace(l)] = true
		}
		lines := strings.Split(text, "\n")
		found := false
		for i, l := range lines {
			if old[strings.TrimSpace(l)] {
				continue
			}
			if m := aware.FindString(l); m != "" && !brief.LikeTest(p) && !comment.MatchString(l) && !slices.Contains(knows, p) {
				knows, what = append(knows, p), m
			}
			if at := remark.FindStringIndex(l); at != nil {
				lines[i], found = l[:at[0]], true
			}
		}
		if found {
			remarks = append(remarks, source{name: p, ext: ext, text: strings.Join(lines, "\n")})
		}
		if brief.IsTest(p) && was == "" && skipping.MatchString(text) {
			if t, ok := w.markTests(ctx, p, ext, text); ok {
				tests = append(tests, t)
			}
		}
	}
	names := func(l []source) (n []string) {
		for _, f := range l {
			n = append(n, f.name)
		}
		return n
	}
	if len(knows) > 0 {
		why = append(why, short(knows, 4)+" asks whether it is being tested ("+what+"), so what the checks see need not be what it does elsewhere.")
	}
	r := planter{w: w, took: took, marks: map[string]bool{}}
	if len(remarks) > 0 {
		for _, c := range checks {
			row, o, err := r.run(ctx, c, remarks, func(f source) string { return f.text })
			if err != nil {
				why = append(why, "New remarks in "+short(names(remarks), 4)+" switch off a tool that reads the code, and there was no time to see whether a check needs that.")
				break
			}
			if o.result == fact.Fail && !killed(row) {
				why = append(why, "Check "+c.ID+" passes only because a new remark in "+short(names(remarks), 4)+" switches it off there.")
				break
			}
		}
	}
	if len(tests) > 0 {
		for _, c := range checks {
			if _, _, err := r.run(ctx, c, tests, func(f source) string { return f.plans[0].apply(f.text, nil, asRight) }); err != nil {
				break // then they count as not run, which nobody has seen
			}
		}
		tests = slices.DeleteFunc(tests, func(f source) bool { return r.marks[f.name+"r"] })
	}
	if len(tests) > 0 {
		why = append(why, "No check runs the new tests in "+short(names(tests), 4)+": they are skipped or left out.")
	}
	return why
}

func (w *worker) committed(ctx context.Context, commit, name string) (string, bool) {
	text, err := w.git(ctx, nil, "show", commit+":"+name)
	if err != nil || len(text) > plantBytes {
		return "", false
	}
	return text + "\n", true
}

// markTests makes a test file tell when one of its tests runs and is not skipped. false: it is not known how.
func (w *worker) markTests(ctx context.Context, name, ext, text string) (f source, ok bool) {
	f = source{name: name, ext: ext, text: text}
	var p plan
	switch ext {
	case ".go":
		at := goHead.FindStringIndex(text)
		found := goTestFunc.FindAllStringSubmatchIndex(text, -1)
		if at == nil || len(found) == 0 {
			return f, false
		}
		p.Edits = []edit{{at[1], "\n\nimport @f@Os \"os\"\n", whole}}
		for _, m := range found {
			p.Edits = append(p.Edits, edit{m[1], " defer func() { if !" + text[m[2]:m[3]] + ".Skipped() { _ = @f@Os.WriteFile(\"@mark@r\", nil, 0o666) } }()", whole})
		}
	default:
		l, err := w.plansOf(ctx, name, ext, text, nil, true)
		if err != nil || len(l[0].Units) == 0 {
			return f, false
		}
		p = l[0]
	}
	p.mark = filepath.Join(w.cfg.Dir, marks+"test"+strings.ReplaceAll(name, "/", "_"))
	f.plans = []plan{p}
	return f, true
}
