package main

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A brief may record the human's ruling itself, in a line that links the decision record. statusgen then confirms it.

const decisionsDir = "docs/streams/decisions"

var (
	rulingStart = regexp.MustCompile(`^\*\*Ruling\s*\(`)
	rulingLine  = regexp.MustCompile(`^\*\*Ruling \((\d{4}-\d{2}-\d{2})\): option ([0-9]+|[A-Za-z])\.\*\*`)
	listMarker  = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+`)
	mdLink      = regexp.MustCompile(`\[[^\]]*\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	fenceMark   = regexp.MustCompile("^(```+|~~~+)")
)

type ruled struct {
	line                int
	text                string
	root, brief, record string // record and brief lie below root
}

func (r *ruled) where(brief string) string {
	text := r.text
	if len(text) > 160 {
		text = text[:160] + "…"
	}
	return fmt.Sprintf("%s line %d %q", brief, r.line, text)
}

func findRuling(o *options) (*ruled, error) {
	brief := o.briefPath()
	raw, err := os.ReadFile(brief)
	if err != nil {
		return nil, nil
	}
	root := ""
	for d := filepath.Dir(brief); d != filepath.Dir(d); d = filepath.Dir(d) {
		if filepath.Base(d) == "streams" && filepath.Base(filepath.Dir(d)) == "docs" {
			root = filepath.Dir(filepath.Dir(d))
			break
		}
	}
	lines := strings.Split(string(raw), "\n")
	start := 0
	if strings.TrimSpace(lines[0]) == "---" {
		start = 2 + slices.IndexFunc(lines[1:], func(l string) bool { return strings.TrimSpace(l) == "---" })
		if start == 1 {
			start = 0
		}
	}
	var found []*ruled
	var bad, all []string
	fence := ""
	for i, l := range lines[start:] {
		text := strings.TrimSpace(l)
		if mark := fenceMark.FindString(text); mark != "" && fence == "" {
			fence = mark
			continue
		} else if mark != "" && strings.HasPrefix(text, fence) && strings.Trim(text, fence[:1]) == "" {
			fence = ""
			continue
		}
		body := listMarker.ReplaceAllString(text, "")
		if fence != "" || !rulingStart.MatchString(body) {
			continue
		}
		r := &ruled{line: start + i + 1, text: text, root: root}
		linked, why := r.read(brief, body)
		if !linked {
			continue
		}
		if why != "" {
			bad = append(bad, r.where(o.shown())+": "+why)
			continue
		}
		found, all = append(found, r), append(all, r.where(o.shown()))
	}
	switch {
	case len(bad) > 0:
		return nil, refuse(stepDecision, "the brief records a ruling this gate cannot accept — %s. Nothing was claimed.", strings.Join(bad, "; "))
	case len(found) == 0:
		return nil, nil
	case len(found) == 1:
		return found[0], nil
	}
	return nil, refuse(stepDecision, "the brief records more than one ruling (%s) — which one stands cannot be read from it. "+
		"Keep one `**Ruling (<date>): option <N>.**` line. Nothing was claimed.", strings.Join(all, "; "))
}

// read takes the record that a ruling's line links. A line that links none is not a recorded ruling.
func (r *ruled) read(brief, body string) (linked bool, why string) {
	records, why := r.records(brief, body)
	if why != "" || len(records) == 0 {
		return why != "", why
	}
	if len(records) > 1 {
		return true, fmt.Sprintf("it links %d decision records (%s) — a recorded ruling transcribes to exactly one", len(records), strings.Join(records, ", "))
	}
	m := rulingLine.FindStringSubmatch(body)
	if m == nil {
		return true, "it does not open with the accepted shape `**Ruling (<YYYY-MM-DD>): option <N>.**`"
	}
	if _, err := time.Parse("2006-01-02", m[1]); err != nil {
		return true, fmt.Sprintf("its date %q is not a calendar date", m[1])
	}
	r.record = records[0]
	if rel, err := filepath.Rel(r.root, brief); err == nil {
		r.brief = filepath.ToSlash(rel)
	}
	if fi, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(r.record))); err != nil || !fi.Mode().IsRegular() {
		return true, fmt.Sprintf("the decision record it links, %s, does not exist in %s", r.record, r.root)
	}
	return true, ""
}

func (r *ruled) records(brief, line string) (records []string, why string) {
	for _, m := range mdLink.FindAllStringSubmatch(line, -1) {
		target := m[1]
		if u, err := url.Parse(target); err == nil && (u.Scheme != "" || u.Host != "") {
			if strings.Contains(u.Path, "/"+decisionsDir+"/") {
				return nil, fmt.Sprintf("it links the decision record %s by URL — link it by its path in this checkout so the record "+
					"corroborated is the one on disk", target)
			}
			continue
		}
		if i := strings.IndexAny(target, "#?"); i >= 0 {
			target = target[:i]
		}
		if plain, err := url.PathUnescape(target); err == nil {
			target = plain
		}
		if !strings.HasSuffix(strings.ToLower(target), ".md") {
			continue
		}
		at := filepath.Join(filepath.Dir(brief), filepath.FromSlash(target))
		if strings.HasPrefix(target, "/") {
			if r.root == "" {
				continue
			}
			at = filepath.Join(r.root, filepath.FromSlash(target))
		}
		if filepath.Base(filepath.Dir(at)) != "decisions" {
			continue
		}
		if r.root == "" {
			return nil, "it links a decision record, but the brief is not under a docs/streams directory, so the record's checkout cannot be named"
		}
		rel, err := filepath.Rel(r.root, at)
		rel = filepath.ToSlash(rel)
		if err != nil || path.Dir(rel) != decisionsDir || strings.EqualFold(path.Base(rel), "README.md") {
			return nil, fmt.Sprintf("its link %s does not resolve to a record in %s/ of the brief's own checkout", m[1], decisionsDir)
		}
		if !slices.Contains(records, rel) {
			records = append(records, rel)
		}
	}
	return records, ""
}

func (r *ruled) check(o *options, env []string) (string, error) {
	where := r.where(o.shown())
	if _, err := installed(statusgen); err != nil {
		return "", unsure(stepDecision, err, "%s records a ruling, but %s is not on PATH, so the ruling cannot be corroborated — this "+
			"refuses rather than take the ruling on the brief's word", where, statusgen)
	}
	c := call(r.root, env, statusgen, "--root", r.root, "--corroborate", "--ruling-record", r.record, "--ruling-brief", r.brief)
	said := firstLine(c.Stdout)
	if strings.TrimSpace(c.Stdout) == "" {
		said = c.Said()
	}
	if !c.Failed() {
		return fmt.Sprintf("OK: ruling recorded — %s, transcribed as %s, corroborated as a human ruling on this brief "+
			"(provenance only; the option it names is not compared) (%s); no decision issue ensured", where, r.record, said), nil
	}
	if kit.ExitStatusOf(c.Err) == 1 {
		return "", refuse(stepDecision, "%s records a ruling transcribed as %s, but that record's ruling does not corroborate as a "+
			"ruling on this brief: %s (read under the credential for %s). Fix the record's ruling: link, rule on "+
			"this brief on its decision issue, or remove the line to take the decision-issue path.", where, r.record, said, o.repo)
	}
	return "", c.FailVerbatim(kit.ExitUnverifiable, fmt.Sprintf("step %s: %s records a ruling transcribed as %s, and corroborating it "+
		"could not be completed (%s) — this fails closed", stepDecision, where, r.record, c.Said()))
}
