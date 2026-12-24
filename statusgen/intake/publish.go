package intake

import (
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/issueflow"
)

// Publish carries the judgments a desk made about issues to their placeholders.
type Publish struct {
	Log     []byte // one intake-handoff-v1 record a line
	Absent  bool   // there is no log yet
	Missing string // why the log could not be read
	Public  bool   // the root is, or may be, a public repository
	Fix     string // how to show that it is not
}

type judgment struct {
	issueflow.IntakeHandoff
	at time.Time
}

// newer orders judgments by the event they are about, then by revision.
func (j judgment) newer(o judgment) bool {
	return j.at.After(o.at) || j.at.Equal(o.at) && j.Revision > o.Revision
}

func judged(raw []byte) (j judgment, err error) {
	if j.IntakeHandoff, err = issueflow.DecodeIntakeHandoff(raw); err == nil {
		j.at, err = time.Parse(time.RFC3339, j.Opened)
	}
	return j, err
}

func (s *scan) publish() {
	pub := s.Publish
	switch {
	case pub.Missing != "":
		s.notice("handoffs: the judgment log could not be read: %s", pub.Missing)
		s.p.Exit = Refused
		return
	case pub.Absent:
		s.p.Say("scan-issues: handoffs: no judgment log recorded — nothing to publish")
		return
	}
	latest := map[string]judgment{}
	count := map[string]int{}
	n := 0
	for l := range strings.SplitSeq(string(pub.Log), "\n") {
		if n++; strings.TrimSpace(l) == "" {
			continue
		}
		j, err := judged([]byte(strings.TrimSpace(l)))
		if err != nil {
			count["unpublished"]++
			s.notice("handoff unpublished — line %d of the judgment log is no intake handoff with a time", n)
			continue
		}
		if k := strings.ToLower(j.Item); latest[k].Item == "" || j.newer(latest[k]) {
			latest[k] = j
		}
	}
	for _, file := range s.live() {
		text, err := s.current(file)
		if err != nil {
			continue
		}
		m, r := fields(text)
		j, ok := latest[strings.ToLower(r.String())]
		if status, _ := m["status"].(string); !ok || status == "done" {
			continue
		}
		fresh, why := s.publishOne(file, text, m, j)
		switch {
		case why != "":
			count["unpublished"]++
			s.notice("handoff unpublished — %s: %s", r, why)
		case fresh:
			count["published"]++
			verb := "published"
			if s.DryRun {
				verb = "would publish"
			}
			s.p.Say("%s %s  (%s, revision %d)", verb, companionOf(file), r, j.Revision)
		default:
			count["unchanged"]++
		}
	}
	s.p.Say("scan-issues: handoffs: %d published, %d unchanged, %d unpublished", count["published"], count["unchanged"], count["unpublished"])
}

// live lists the placeholder files there will be outside the archive.
func (s *scan) live() (out []string) {
	for _, h := range onFile(s.t) {
		if raw, planned := s.p.Files[h.Path]; !h.archived && (raw != nil || !planned) {
			out = append(out, h.Path)
		}
	}
	for f, raw := range s.p.Files {
		if raw != nil && f != readme && path.Dir(f) == dir && strings.HasSuffix(f, ".md") {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func fields(text string) (map[string]any, ref) {
	_, rest, _ := strings.Cut(strings.ReplaceAll(text, "\r\n", "\n"), "---\n")
	head, _, _ := strings.Cut(rest, "\n---")
	m, err := front([]string{head})
	if err != nil {
		return nil, ref{}
	}
	var r ref
	r.repo, _ = m["repo"].(string)
	r.n, _ = m["issue"].(int)
	return m, r
}

func companionOf(file string) string {
	return strings.TrimSuffix(path.Base(file), ".md") + ".handoff.json"
}

func (s *scan) publishOne(file, text string, m map[string]any, j judgment) (fresh bool, why string) {
	name := companionOf(file)
	if s.Publish.Public {
		if why := closed(j.IntakeHandoff); why != "" {
			return false, why + "; the text stays local, because this repository may be public" + s.Publish.Fix
		}
	}
	at := path.Join(path.Dir(file), name)
	was, _ := m["handoff"].(string)
	opened, _ := m["handoff-opened"].(string)
	switch was {
	case name:
		raw, err := s.t.Read(at)
		cur, err2 := judged(raw)
		if err != nil || err2 != nil {
			break
		}
		if cur.newer(j) {
			return false, "a later judgment is published already"
		}
		if opened == j.Opened && reflect.DeepEqual(cur.IntakeHandoff, j.IntakeHandoff) {
			return false, ""
		}
	case "":
		// The placeholder was reopened, or is new: a judgment about the event before does not count again.
		for _, old := range []string{at, path.Join(done, name)} {
			if raw, err := s.t.Read(old); err == nil {
				if cur, err := judged(raw); err == nil && !cur.at.Before(j.at) {
					return false, "this event's judgment was used before the issue was opened again: judge the new event"
				}
			}
		}
	default:
		return false, "the placeholder points at another companion, which is not replaced"
	}
	raw, err := json.Marshal(j.IntakeHandoff)
	if err == nil {
		text, err = edit(text, nil, field{"handoff", name}, field{"handoff-opened", fmt.Sprintf("%q", j.Opened)})
	}
	if err != nil {
		return false, err.Error()
	}
	s.p.Files[file], s.p.Files[at] = []byte(text), append(raw, '\n')
	return true, ""
}

// closed says which field of a judgment could carry somebody's text into a public repository. Only
// fixed words, numbers, times and references pass.
func closed(h issueflow.IntakeHandoff) string {
	known := issueflow.IntakeHandoff{Schema: h.Schema, Item: h.Item, Opened: h.Opened, Revision: h.Revision, DecidingRole: h.DecidingRole,
		Disposition: h.Disposition, Delivered: h.Delivered, Route: h.Route, Successor: h.Successor, AuthorTier: h.AuthorTier, ExternalRole: h.ExternalRole, Evidence: h.Evidence}
	type want struct {
		name, val string
		ok        func(string) bool
	}
	dispositions := oneOf(string(issueflow.Unresolved), string(issueflow.NeedsScoping), string(issueflow.Repair), string(issueflow.External), string(issueflow.Duplicate))
	external := maybe(oneOf("human", "operator", "brief-author", "verifier"))
	time3339 := func(s string) bool { _, err := time.Parse(time.RFC3339, s); return err == nil }
	checks := []want{
		{"schema", h.Schema, oneOf(issueflow.IntakeHandoffSchema)}, {"item", h.Item, fullIssue}, {"opened", h.Opened, time3339},
		{"deciding_role", h.DecidingRole, word}, {"disposition", string(h.Disposition), dispositions},
		{"route", h.Route, maybe(oneOf("authoring", "repair", "qualification", "duplicate", "external"))},
		{"successor", h.Successor, maybe(successor)}, {"author_tier", h.AuthorTier, maybe(oneOf("any", "strong"))},
		{"external_role", h.ExternalRole, external}, {"evidence", h.Evidence, func(s string) bool {
			return successor(s) || strings.HasPrefix(s, "F-") && opaque(s) && !strings.ContainsAny(s, "/._")
		}},
	}
	if v := h.Verification; v != nil {
		src := v.Source
		known.Verification = &issueflow.Handoff{Schema: v.Schema, Source: issueflow.HandoffSource{Repo: src.Repo, Brief: src.Brief, SourceVersion: src.SourceVersion,
			SourceRevision: src.SourceRevision, ReceiptID: src.ReceiptID, CaseID: src.CaseID, Rows: src.Rows, BlockerRef: src.BlockerRef},
			Disposition: v.Disposition, DecidingRole: v.DecidingRole, Successor: v.Successor, ExternalRole: v.ExternalRole, ObservedAt: v.ObservedAt, FreshUntil: v.FreshUntil}
		checks = append(checks, []want{
			{"verification.schema", v.Schema, oneOf(issueflow.HandoffSchema)}, {"verification.source.repo", src.Repo, repoName},
			{"verification.source.brief", src.Brief, successor}, {"verification.source.source_version", src.SourceVersion, func(s string) bool { return opaque(s) && len(s) <= 32 && !strings.Contains(s, "/") }},
			{"verification.source.source_revision", src.SourceRevision, opaque}, {"verification.source.receipt_id", src.ReceiptID, opaque},
			{"verification.source.case_id", src.CaseID, opaque}, {"verification.source.blocker_ref", src.BlockerRef, successor},
			{"verification.source.rows", fmt.Sprint(len(src.Rows)), func(string) bool { return len(src.Rows) <= 64 }},
			{"verification.disposition", string(v.Disposition), dispositions}, {"verification.deciding_role", v.DecidingRole, word},
			{"verification.successor", v.Successor, maybe(successor)}, {"verification.external_role", v.ExternalRole, external},
		}...)
	}
	if !reflect.DeepEqual(h, known) {
		return "required_action, wake_condition or a field this version does not know holds free text"
	}
	for _, c := range checks {
		if !c.ok(c.val) {
			return c.name + " is not one of the closed forms"
		}
	}
	return ""
}

func maybe(f func(string) bool) func(string) bool {
	return func(s string) bool { return s == "" || f(s) }
}

func oneOf(vals ...string) func(string) bool {
	return func(s string) bool { return slices.Contains(vals, s) }
}

const (
	digits = "0123456789"
	lower  = "abcdefghijklmnopqrstuvwxyz" + digits
	alnum  = lower + "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

// made reports whether s has 1 to most bytes, all from set, the first a letter or digit.
func made(s, set string, most int) bool {
	return s != "" && len(s) <= most && strings.Trim(s, set) == "" && strings.Contains(alnum, s[:1])
}

func word(s string) bool   { return made(s, lower+"-", 40) }
func opaque(s string) bool { return made(s, alnum+"._/-", 64) }

func repoName(s string) bool {
	owner, name, ok := strings.Cut(s, "/")
	part := func(p string) bool { return p != "" && len(p) <= 64 && strings.Trim(p, alnum+"_.-") == "" }
	return ok && part(owner) && part(name)
}

func fullIssue(s string) bool {
	repo, n, ok := strings.Cut(s, "#")
	return ok && repoName(repo) && made(n, digits, 9) && n[0] != '0'
}

// successor is an issue, with or without its repository, or a brief.
func successor(s string) bool {
	if stream, num, ok := strings.Cut(s, "/"); ok && word(stream) && made(num, digits, 4) {
		return true
	}
	return fullIssue(s) || strings.HasPrefix(s, "#") && fullIssue("o/n"+s)
}
