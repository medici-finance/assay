package importer

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
)

// typed reads a check of the front matter. An amended expectation is written as a table's cell is.
func (im *Importer) typed(c fact.Check, a Amendment) question {
	q := question{command: c.Run, intent: c.Text}
	if a.Command != "" {
		q.command = a.Command
	}
	switch c.Class {
	case "ci", "host":
	case "human":
		q.no("person", "class human: a person decides")
	case "model":
		q.no("model", "class model: a model decides")
	case "service", "cluster":
		q.no("live", "class %s: needs one that is running", c.Class)
	default:
		q.no("command", "unknown class %q", c.Class)
	}
	if e, ok := fact.ParseEnv(c.Env); !ok || e.Kind != "" && e.Kind != "tree" && (e.Kind != "host" || e.Name != "" || len(e.Inputs) > 0) {
		q.no("live", "env asks for %s", c.Env)
	}
	if len(c.Needs) > 0 {
		q.no("live", "needs %s", strings.Join(c.Needs, ", "))
	}
	for _, t := range c.Tags {
		if sh, ok := strings.CutPrefix(t, "shell:"); ok {
			q.no("tool", "needs the shell %s", sh)
		}
	}
	if c.In != "" {
		q.no("repository", "starts in %s, and a run starts in the repository of its brief", c.In)
	}
	for _, entry := range c.Repos {
		name, commit, ok := fact.ParseRepo(entry)
		slug := fact.RepoSlug(entry)
		switch s, known := im.Siblings[name]; {
		case !ok:
			q.no("repository", "%q names no repository", entry)
		case commit != "":
			q.no("repository", "reads %s at a fixed commit, which a source cannot say", entry)
		case known && slug != "" && !strings.EqualFold(slug, s.Repo):
			q.no("repository", "reads %s, and the import was told of %s", entry, s.Repo)
		default:
			q.repos = append(q.repos, name)
		}
	}
	if c.Timeout != "" {
		var err error
		if q.timeout, err = time.ParseDuration(c.Timeout); err != nil {
			q.no("invalid", "timeout: %v", err)
		}
	}
	if strings.TrimSpace(q.command) == "" {
		q.no("command", "it has no command")
	}
	if a.Expect != "" {
		q.expect(a.Expect)
		return q
	}
	q.want.exit = -1
	for _, x := range c.Expect {
		if !q.want.matcher(x) {
			q.no("expect", "no matcher here for %s", strings.Join(strings.Fields(strings.Join([]string{x.Kind, x.Path, x.Op, strconv.Quote(x.Value)}, " ")), " "))
		}
	}
	for _, words := range c.Unmatched {
		q.no("expect", "no matcher covers %q", words)
	}
	if len(c.Expect) == 0 {
		q.no("expect", "it does not say what a pass is")
	}
	q.want.exit = max(q.want.exit, 0)
	return q
}

var (
	digitsRE = regexp.MustCompile(`^[0-9]+$`)
	fieldRE  = regexp.MustCompile(`^\$?\.?([A-Za-z0-9_]+|\[[0-9]+\])(\.[A-Za-z0-9_]+|\[[0-9]+\])*$`)
)

// filled counts the lines that are not blank, as the author's own runner does. The Lines matcher
// counts every line, so a blank one could turn a FAIL into a PASS.
func (e *expectation) filled(op, n string) bool {
	v, err := strconv.Atoi(n)
	if err != nil || v > 1000 { // more repeats than a regexp may have
		return false
	}
	n = strconv.Itoa(v) // {03} would be plain text
	const line = `(?:\S[^\n]*(?:\n|\z)\s*)`
	switch op {
	case ">=":
		return e.regex(line + "{" + n + "}")
	case "<=":
		return e.regex(`\A\s*` + line + "{0," + n + `}\z`)
	}
	return e.regex(`\A\s*` + line + "{" + n + `}\z`)
}

// matcher adds what a typed matcher asks. It returns false for one that would mean something else
// here. The log holds stdout and stderr together, so a matcher of stdout reads both, as a cell of
// a table does, and one of stderr alone cannot be told.
func (e *expectation) matcher(x fact.Expect) bool {
	op := x.Op
	if op == "" {
		op = "=="
	}
	bound := map[string]string{"==": "", ">=": ">=", "<=": "<="}
	limit, counts := bound[op]
	counts = counts && digitsRE.MatchString(x.Value)
	switch x.Kind {
	case "exit":
		n, err := strconv.Atoi(x.Value)
		// See clauses: above 125 the kubelet reports something else.
		if err != nil || op != "==" || n < 0 || n > 125 || e.exit >= 0 && e.exit != int32(n) {
			return false
		}
		e.exit = int32(n)
		return true
	case "stdout", "output":
		switch op {
		case "==":
			want := strings.TrimSpace(x.Value)
			return e.regex(`\A\s*` + regexp.QuoteMeta(want) + `\s*\z`)
		case "regex":
			return e.regex(`(?-m:` + x.Value + `)`)
		case "contains":
			e.out.Contains = append(e.out.Contains, x.Value)
			return x.Value != ""
		case "excludes":
			e.out.Absent = append(e.out.Absent, x.Value)
			return x.Value != ""
		}
		return counts && e.number(limit+x.Value)
	case "lines":
		switch {
		case x.Path != "" && x.Path != "stdout" && x.Path != "output":
			return false
		case op == "contains":
			return e.line(strings.TrimSpace(x.Value))
		}
		return counts && e.filled(op, x.Value)
	case "jsonpath":
		if op != "==" || !fieldRE.MatchString(x.Path) {
			return false
		}
		p := strings.TrimPrefix(strings.TrimPrefix(x.Path, "$"), ".")
		if !strings.HasPrefix(p, "[") {
			p = "." + p
		}
		e.out.JSONPath = append(e.out.JSONPath, v1alpha1.JSONPathMatch{Path: "{" + p + "}", Equals: strings.TrimSpace(x.Value)})
		return true
	case "digest":
		other := e.out.Digest != "" && e.out.Digest != x.Value
		e.out.Digest = x.Value
		return op == "==" && x.Path == "" && !other
	}
	return false
}
