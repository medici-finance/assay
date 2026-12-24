package board

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

var (
	// gateWords are the phrases that state one thing waits for another; the first in this order places the hit.
	gateWords = compileAll(
		`(?i)\bstarts?\s+before\b`,
		`(?i)\b(?:must|should|has to|needs? to)\s+land\s+before\b`,
		`(?i)\bland(?:s|ed)?\s+before\b`,
		`(?i)\bbefore\s+(?:this|it|that|which)\s+lands?\b`,
		`(?i)\bblocked\s+on\b`,
		`(?i)\bgated\s+on\b`,
		`(?i)\bwaits?\s+on\b`,
		`(?i)\bdepends?\s+on\b`,
		`(?i)\bnever\b[^.]{0,40}\buntil\b`,
		`(?i)\bgates?\s+[^.\n]{0,30}?(?:[a-z][a-z0-9-]*/\d+[a-z]?|#\d+|brief[-\s]?\d+)`,
		`(?i)\[BLOCKED[:\s\]]`)
	// gateStems are in every line gateWords can match; looking for them first spares most lines eleven searches.
	gateStems   = []string{"start", "land", "block", "gate", "wait", "depend", "never"}
	notAGateRe  = regexp.MustCompile(`(?i)\bnever\s+blocks?\b|\b(?:does\s+not|doesn't|do\s+not|don't|won't|will\s+not|no\s+longer|cannot|can't|never)\s+block|\bnot\s+blocked\b`)
	briefIDRe   = regexp.MustCompile(`\b([a-z][a-z0-9]*(?:-[a-z0-9]+)*)/(\d+[a-z]?)\b`)
	briefWordRe = regexp.MustCompile(`(?i)\bbrief[-\s]?(\d+[a-z]?)\b`)
	numRangeRe  = regexp.MustCompile(`\b(\d{1,2})\s*(?:→|–|—|-|to)\s*(\d{1,2})\b`)
	waiverRe    = regexp.MustCompile(`<!--\s*graph:\s*(.*?)\s*-->`)
	graphViewRe = regexp.MustCompile(`<!--\s*graph:.*:(begin|end)`)
)

func compileAll(exprs ...string) (out []*regexp.Regexp) {
	for _, e := range exprs {
		out = append(out, regexp.MustCompile(e))
	}
	return out
}

func isASCII(s string) bool { return strings.IndexFunc(s, func(r rune) bool { return r >= 128 }) < 0 }

func gatePhrase(line string) []int {
	lowered := strings.ToLower(line)
	if isASCII(line) && !slices.ContainsFunc(gateStems, func(s string) bool { return strings.Contains(lowered, s) }) || notAGateRe.MatchString(line) {
		return nil
	}
	for _, re := range gateWords {
		if m := re.FindStringIndex(line); m != nil {
			return m
		}
	}
	return nil
}

// briefRefs are the briefs a stretch of prose names.
func briefRefs(text, stream string) (out []string) {
	for _, m := range briefIDRe.FindAllStringSubmatch(text, -1) {
		addOnce(&out, m[1]+"/"+m[2])
	}
	for _, m := range briefWordRe.FindAllStringSubmatch(text, -1) {
		addOnce(&out, stream+"/"+m[1])
	}
	for _, m := range numRangeRe.FindAllStringSubmatch(text, -1) {
		if lo, hi := atoi(m[1]), atoi(m[2]); hi-lo <= 30 {
			for i := lo; i <= hi; i++ {
				addOnce(&out, stream+"/"+fmt.Sprintf("%0*d", len(m[1]), i))
			}
		}
	}
	return out
}

func snippet(line string) string {
	if s := strings.TrimSpace(line); len(s) > 70 {
		return s[:70] + "…"
	} else {
		return s
	}
}

// fromStreams is a path from docs/streams on, which is how several rules name files.
func fromStreams(path string) string {
	path = strings.ReplaceAll(path, `\`, "/")
	return path[max(strings.Index(path, streamsPrefix), 0):]
}

// proseGates finds an order stated in prose that no typed edge carries.
func proseGates(v *View) (r report) {
	linked := map[[2]string]bool{}
	for c := range v.cards(v.checked) {
		self := filepath.Base(filepath.Dir(c.File.Path)) + "/" + c.Num
		for _, to := range slices.Concat(c.File.Depends, c.File.Unblocks) {
			if c.Num != "" && to != "" && to != self {
				linked[[2]string{self, to}], linked[[2]string{to, self}] = true, true
			}
		}
	}
	for _, s := range v.checked {
		for _, path := range append([]string{filepath.Join(s.Dir, "README.md")}, v.briefPaths(s)...) {
			raw, err := v.read(path)
			if err != nil {
				continue
			}
			rel := fromStreams(filepath.Dir(path)) + "/" + filepath.Base(path)
			generated := false
			for i, line := range strings.Split(string(raw), "\n") {
				if m := graphViewRe.FindStringSubmatch(line); m != nil {
					generated = m[1] == "begin"
					continue
				}
				if generated {
					continue
				}
				if m := waiverRe.FindStringSubmatch(line); m != nil {
					if strings.TrimSpace(m[1]) == "" {
						r.note("ordering-gate: %s:%d bare `<!-- graph: -->` waiver states neither a reason-class nor an edge — write `<!-- graph: not-a-gate -->` or `<!-- graph: encoded <a>→<b> -->` (#1250)", rel, i+1)
					}
					continue
				}
				if isTableRow(line) {
					continue
				}
				at := gatePhrase(line)
				if at == nil {
					continue
				}
				left, right := briefRefs(line[:at[0]], s.Name), briefRefs(line[at[1]:], s.Name)
				refs := append(slices.Clone(left), right...)
				switch {
				case len(refs) == 0:
				case len(left) == 0 || len(right) == 0:
					r.note("ordering-gate: %s:%d prose %q names %s on one side but its gate target/subject is prose (an issue, a spec section, \"this\") — give the prerequisite an owning brief with a depends:/unblocks: edge, or waive with `<!-- graph: ... -->` (#1250)", rel, i+1, snippet(line), strings.Join(refs, ","))
				case !slices.ContainsFunc(left, func(a string) bool {
					return slices.ContainsFunc(right, func(b string) bool { return linked[[2]string{a, b}] })
				}):
					r.note("ordering-gate: %s:%d prose %q relates %s and %s but no typed edge (depends:/unblocks:) encodes it — encode the prerequisite on the owning brief, or waive with `<!-- graph: not-a-gate -->` if it is not a real gate (#1250)", rel, i+1, snippet(line), strings.Join(left, ","), strings.Join(right, ","))
				}
			}
		}
	}
	return r
}

var (
	followUpRe    = regexp.MustCompile(`follow-up\s+([a-z][a-z0-9]*(?:-[a-z0-9]+)*/[0-9]+[a-z]?)\b`)
	routingRe     = regexp.MustCompile(`(?i):[ \t]*(fixed-here|follow-up|out-of-scope)(?:[^A-Za-z0-9_-]|$)`)
	sharedPhrases = []string{"shared value", "shared surface", "every consumer", "consumers of", "downstream consumer", "wire format",
		"breaking change to the schema"}
)

// consumerEntry is one routed reader of a shared value: "<site>: <routing> <detail>".
type consumerEntry struct {
	raw, site, routing, detail string
	targets                    []string // the briefs a follow-up names
}

func readConsumer(raw string) consumerEntry {
	e := consumerEntry{raw: raw, site: strings.TrimSpace(raw)}
	all := routingRe.FindAllStringSubmatchIndex(raw, -1)
	if len(all) == 0 {
		return e
	}
	m := all[len(all)-1]
	e.routing, e.site, e.detail = strings.ToLower(raw[m[2]:m[3]]), strings.TrimSpace(raw[:m[0]]), strings.TrimSpace(raw[m[2]:])
	if e.routing == "follow-up" {
		for _, t := range followUpRe.FindAllStringSubmatch(e.detail, -1) {
			e.targets = append(e.targets, t[1])
		}
	}
	return e
}

// reason is what the entry's parentheses hold.
func (e consumerEntry) reason() string {
	from, to := strings.Index(e.detail, "("), strings.LastIndex(e.detail, ")")
	if from < 0 || to <= from {
		return ""
	}
	return strings.TrimSpace(e.detail[from+1 : to])
}

func consumers(v *View) (r report) {
	for c := range v.cards(v.checked) {
		bf, path := c.File, c.File.Path
		open := c.Num == "" || c.Row == nil || !settled(c.Row.Status) && !isWithdrawn(c.Row.Status)
		if bf.ConsumersProse != "" {
			r.note("%s: consumers: is a prose paragraph, not a routed list — nothing can corroborate it; use `- \"<site>: fixed-here|follow-up <stream>/<NN>|out-of-scope (<why>)\"` items (brief-rule 9)", path)
			continue
		}
		if len(bf.Consumers) == 0 {
			body := strings.ToLower(bf.Body)
			if i := slices.IndexFunc(sharedPhrases, func(p string) bool { return strings.Contains(body, p) }); open && i >= 0 {
				r.note("%s: brief %s reads as changing a shared surface (%q) but enumerates no consumers: — list each reader and route it, or say why the phrase does not apply (brief-rule 9; heuristic prompt, never a verdict)", path, bf.Brief, sharedPhrases[i])
			}
			continue
		}
		if open && !strings.Contains(bf.Verify, "--consumers") {
			r.note("%s: brief %s carries consumers: but no Verify row runs `statusgen --consumers` — the routing claims are asserted in frontmatter with nothing corroborating them (for same-repository post-merge verification use `statusgen --consumers --brief %s --delivery \"$ASSAY_DELIVERY_SHA\" --base \"$ASSAY_DELIVERY_BASE_SHA\"` with verifyrun --fail-first --delivering-commit)", path, bf.Brief, bf.Brief)
		}
		for _, raw := range bf.Consumers {
			switch e := readConsumer(raw); {
			case e.routing == "":
				r.note("%s: consumers entry %q names no routing — end it with `: fixed-here`, `: follow-up <stream>/<NN>` or `: out-of-scope (<why>)` (brief-rule 9)", path, raw)
			case e.routing == "follow-up" && len(e.targets) == 0:
				r.note("%s: consumers entry %q routes to a follow-up but names no <stream>/<NN> target — a follow-up nobody owns is a deferral with no holder", path, raw)
			case e.routing == "out-of-scope" && len(e.reason()) < 12:
				r.note("%s: consumers entry %q is routed out-of-scope with no substantive reason — an exclusion no machine can check must at least state why, for the reviewer who can", path, raw)
			default:
				for _, t := range e.targets {
					if stream, num, _ := strings.Cut(t, "/"); !slices.ContainsFunc(v.checked, func(s *Stream) bool { return s.Name == stream && s.row(num) != nil }) {
						r.prob("%s: consumers entry %q routes to follow-up %s, which is not a brief in any stream README — the routing claim is false", path, raw, t)
					} else if !v.mentions(t, bf.Brief, path) {
						r.note("%s: consumers entry %q routes to follow-up %s, but %s never references %s — the coverage claim is one-way and unverified", path, raw, t, t, bf.Brief)
					}
				}
			}
		}
	}
	return r.sorted()
}

// mentions is whether the target brief's file names the brief that defers to it, in full or short form.
func (v *View) mentions(target, brief, from string) bool {
	stream, num, _ := strings.Cut(target, "/")
	for _, s := range v.checked {
		if s.Name != stream {
			continue
		}
		for _, path := range v.briefPaths(s) {
			if n, ok := briefNum(path); !ok || n != num || filepath.Base(filepath.Dir(path)) != stream {
				continue
			}
			raw, err := v.read(path)
			short, ok := briefNum(from)
			return err == nil && (strings.Contains(string(raw), brief) ||
				ok && strings.Contains(string(raw), filepath.Base(filepath.Dir(from))+"/"+short))
		}
	}
	return false
}

// flagOf is what a split must conserve of a brief: who gates it and which risks it carries.
type flagOf struct {
	gate string
	risk map[string]string
}

func (child flagOf) weaker(parent flagOf) (out []string) {
	if child.gate != "human" && parent.gate == "human" {
		out = append(out, fmt.Sprintf("gate is %q but the parent's is %q", child.gate, parent.gate))
	}
	for _, k := range briefdoc.RiskKeys() {
		if parent.risk[k] == "yes" && child.risk[k] != "yes" {
			out = append(out, fmt.Sprintf("risk.%s is %q but the parent's is \"yes\"", k, child.risk[k]))
		}
	}
	return out
}

const conserveWhy = "a split may not carry a weaker risk/gate flag than the brief it was split from (gate = the stricter of parent and child; risk = MAX(parent, child) per key). Raise the child's flags to conserve the parent's — never lower a flag to pass this check"

func splitFlags(v *View) (r report) {
	flags := map[string]flagOf{}
	for c := range v.cards(v.universe) {
		if c.Num != "" {
			flags[filepath.Base(filepath.Dir(c.File.Path))+"/"+c.Num] = flagOf{c.File.Gate, c.File.Risk}
		}
	}
	for c := range v.cards(v.checked) {
		if c.Num == "" {
			continue
		}
		path, id, child := c.File.Path, filepath.Base(filepath.Dir(c.File.Path))+"/"+c.Num, flagOf{c.File.Gate, c.File.Risk}
		if from := c.File.SplitFrom; from != "" {
			parent, known := flags[from]
			switch {
			case !refInRepoBrief.MatchString(from):
				r.prob("%s: brief %s has split-from %q, which is not a <stream>/<NN> brief id", path, id, from)
			case from == id:
				r.prob("%s: brief %s declares split-from of itself", path, id)
			case !known:
				r.note("%s: brief %s declares split-from %s, which is not a brief in the tree — if the parent was retired in this change, split-flag conservation could not be verified against it", path, id, from)
			default:
				for _, d := range child.weaker(parent) {
					r.prob("%s: brief %s was split from %s but its %s — %s", path, id, from, d, conserveWhy)
				}
			}
		}
		stem := strings.TrimRight(c.Num, "abcdefghijklmnopqrstuvwxyz")
		if stem == c.Num {
			continue
		}
		if parent, ok := flags[c.Name+"/"+stem]; ok {
			for _, d := range child.weaker(parent) {
				r.prob("%s: brief %s is a shard of %s but its %s — %s", path, id, c.Name+"/"+stem, d, conserveWhy)
			}
			continue
		}
		floor := flagOf{"model", map[string]string{}}
		for sib := range v.cards(v.universe) {
			if sib.Name != c.Name || sib.Num == stem || strings.TrimRight(sib.Num, "abcdefghijklmnopqrstuvwxyz") != stem {
				continue
			}
			if sib.File.Gate == "human" {
				floor.gate = "human"
			}
			for k, answer := range sib.File.Risk {
				if answer == "yes" {
					floor.risk[k] = "yes"
				}
			}
		}
		for _, d := range child.weaker(floor) {
			r.prob("%s: brief %s is a shard split from %s (retired in this change) but its %s — a sibling shard carries that flag, so the split downgraded it; %s", path, id, c.Name+"/"+stem, d, conserveWhy)
		}
	}
	return r.sorted()
}
