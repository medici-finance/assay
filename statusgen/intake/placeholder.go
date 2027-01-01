// Package intake turns outside events into files and records: open issues into placeholders on the
// board, and signed verdicts into check runs. An issue's text decides nothing here. What decides is
// who acted, by numeric id, and what the forge says about labels, state and times.
package intake

import (
	"cmp"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"gopkg.in/yaml.v3"
)

// Exit codes.
const (
	OK      = 0
	Failed  = 1
	Refused = 2 // or done only in part
	Flood   = 3
)

const (
	dir    = "docs/streams/issue-loop"
	done   = dir + "/done"
	readme = dir + "/README.md"
)

const readmeText = "---\nstream: issue-loop\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# issue-loop\n\n" +
	"Placeholders for open issues, written by the `statusgen` issue scan. Each\n" +
	"placeholder file stands for one issue, and the issue body is the spec. Retired\n" +
	"placeholders move to `done/`. The scanner writes this README only when it is absent\n" +
	"and never rewrites it, so it may be edited freely.\n\n" +
	"## Briefs\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|-------|------|--------|--------|----------|----------|\n"

// nativeReadme is the README where the repository keeps records: its board is generated, as in
// every stream `statusgen` creates there. A stream of tables may not come in (gate-not-records).
func nativeReadme() string {
	text := strings.Replace(readmeText, "track: platform\n", "track: platform\nboard: generated\n", 1)
	table := strings.Index(text, "| # | Brief |")
	return text[:table] + tree.BoardBegin + "\n" + text[table:] + tree.BoardEnd + "\n"
}

// ref is one issue: owner/name#number.
type ref struct {
	repo string
	n    int
}

func (r ref) String() string { return fmt.Sprintf("%s#%d", r.repo, r.n) }

// stem names an issue's placeholder. An issue of the home repository needs no repository name.
func stem(home string, r ref) string {
	if r.repo == home {
		return fmt.Sprintf("issue-%d", r.n)
	}
	return fmt.Sprintf("%s-issue-%d", path.Base(r.repo), r.n)
}

// placeholder is the whole file. Of the issue it carries numbers and labels, never its text.
func placeholder(home string, r ref, gate string, labels []string) string {
	line := ""
	if len(labels) > 0 {
		line = "labels: " + flow(labels) + "\n"
	}
	return fmt.Sprintf("---\nschema: placeholder-v1\nbrief: issue-loop/%s\nissue: %d\nrepo: %s\nwave: 0\nstatus: todo\ngate: %s\n%s---\n"+
		"See issue #%d — the issue body is the spec.\n\nIntake: classification-needed until an accountable handoff companion is recorded.\n",
		stem(home, r), r.n, r.repo, gate, line, r.n)
}

// flow writes strings as a one-line YAML list. A label is outside text: the encoder quotes it.
func flow(items []string) string {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, s := range items {
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s})
	}
	b, err := yaml.Marshal(seq)
	if out := strings.TrimSuffix(string(b), "\n"); err == nil && !strings.Contains(out, "\n") {
		return out
	}
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = fmt.Sprintf("%q", s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

type field struct{ key, val string }

// edit sets and drops frontmatter fields and leaves every other line alone. It reads the result
// back: if any other field changed, the file is written in a way this does not understand.
func edit(text string, drop []string, set ...field) (string, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	end := fact.FrontEnd(lines)
	if end == 0 {
		return "", fmt.Errorf("it has no frontmatter")
	}
	out, left, skip := lines[:1:1], slices.Clone(set), false
	for _, l := range lines[1:end] {
		if key, _, ok := strings.Cut(l, ":"); ok && l[0] != ' ' && l[0] != '\t' && l[0] != '-' && l[0] != '#' {
			key = strings.Trim(strings.TrimSpace(key), `"'`)
			i := slices.IndexFunc(left, func(f field) bool { return f.key == key })
			if skip = i >= 0 || slices.Contains(drop, key); i >= 0 {
				out = append(out, key+": "+left[i].val)
				left = slices.Delete(left, i, i+1)
			}
		}
		if !skip {
			out = append(out, l)
		}
	}
	for _, f := range left {
		out = append(out, f.key+": "+f.val)
	}
	out = append(out, lines[end:]...)

	was, err := front(lines[1:end])
	if err != nil {
		return "", err
	}
	now, err := front(out[1 : len(out)-len(lines)+end])
	if err != nil {
		return "", err
	}
	for _, k := range drop {
		delete(was, k)
	}
	for _, f := range set {
		var v any
		if err := yaml.Unmarshal([]byte(f.val), &v); err != nil {
			return "", err
		}
		was[f.key] = v
	}
	if !reflect.DeepEqual(was, now) {
		return "", fmt.Errorf("its frontmatter cannot be edited line by line: change it by hand")
	}
	return strings.Join(out, "\n"), nil
}

func front(lines []string) (map[string]any, error) {
	m := map[string]any{}
	err := yaml.Unmarshal([]byte(strings.Join(lines, "\n")), &m)
	return m, err
}

// held is a placeholder on file.
type held struct {
	*tree.Brief
	ref
	done     bool // finished
	archived bool // in done/
}

func (h held) text(k string) string { s, _ := h.Meta[k].(string); return s }

// onFile lists the placeholders, in order of their issue.
func onFile(t *tree.Tree) (out []held) {
	for _, b := range t.ByID {
		if !b.Placeholder || b.Path == "" {
			continue
		}
		repo, n := b.Meta["repo"], b.Meta["issue"]
		h := held{Brief: b, archived: path.Base(path.Dir(b.Path)) == "done"}
		h.repo, _ = repo.(string)
		h.n, _ = n.(int)
		s := strings.ToLower(strings.TrimSpace(h.text("status")))
		if h.done = s == string(fact.Done) || s == string(fact.Withdrawn); h.repo != "" && h.n > 0 {
			out = append(out, h)
		}
	}
	slices.SortFunc(out, func(a, b held) int {
		return cmp.Or(cmp.Compare(a.repo, b.repo), a.n-b.n, cmp.Compare(a.Path, b.Path))
	})
	return out
}
