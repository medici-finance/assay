package board

import (
	"archive/tar"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// --consumers: whether the changes really touch the places a brief's consumers: list says they fixed. The changes are either
// this branch's, or those of one landed commit read from a copy of its tree.

const (
	shown     = "CORROBORATED"
	disproved = "DISPROVED"
	unchecked = "UNCHECKED"
)

type routeVerdict struct{ brief, entry, state, reason string }

// changeSet is a set of changed paths and the tree they are looked up in.
type changeSet struct {
	paths map[string]bool
	glob  func(pattern string) []string
	isDir func(rel string) bool
}

type ConsumerQuery struct {
	Base, Brief, Delivery string
	Derive                bool // no base was named, so a brief outside the diff may be judged by the commit that landed it
}

func consumersUnread(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, strings.TrimSuffix(format, "\n")+"\n", a...)
	return 2
}

// Consumers judges the branch, or the delivery named.
func (v *View) Consumers(q ConsumerQuery) int {
	if q.Delivery != "" {
		code, err := v.deliveredConsumers(q)
		if err != nil {
			return consumersUnread("statusgen: --consumers --delivery: COULD-NOT-CHECK: %v", err)
		}
		return code
	}
	if err := v.load(); err != nil {
		return consumersUnread("statusgen: --consumers: %v", err)
	}
	v.checked = v.streams
	base := q.Base
	if at := v.git.line("merge-base", base, "HEAD"); at != "" {
		base = at
	}
	committed, err := v.committedSince(base)
	if err != nil {
		if q.Derive {
			return v.deriveConsumers(q, base, fmt.Sprintf("%v (base %q)", err, base))
		}
		return consumersUnread("statusgen: --consumers: COULD-NOT-CHECK: %v (base %q) — no diff, so no routing claim was corroborated", err, base)
	}
	all := changeSet{paths: map[string]bool{}, glob: v.globSite, isDir: func(rel string) bool {
		info, err := os.Stat(v.path(rel))
		return err == nil && info.IsDir()
	}}
	for p := range committed {
		all.paths[p] = true
	}
	status, _ := v.git.run("status", "--porcelain", "--untracked-files=all")
	for line := range strings.SplitSeq(status, "\n") {
		if len(line) < 4 {
			continue
		}
		for p := range strings.SplitSeq(strings.TrimSpace(line[3:]), " -> ") {
			if p = strings.Trim(strings.TrimSpace(p), `"`); p != "" {
				all.paths[p] = true
			}
		}
	}
	briefs := v.briefsNamed(q.Brief, all.paths)
	if len(briefs) == 0 {
		if q.Brief != "" {
			return consumersUnread("statusgen: --consumers: COULD-NOT-CHECK: no brief file for %q (matched neither a brief-v1 <stream>/<NN> nor a brief-v2 <cell>:<repo>:<stream>:<NN> brief)\n", q.Brief)
		}
		fmt.Printf("consumers: no brief files in the diff against %s — nothing to corroborate\n", base)
		return 0
	}
	for _, bf := range briefs {
		rel := v.rel(bf.Path)
		if q.Brief == "" || committed[rel] || !q.Derive && all.paths[rel] && !v.onlyEvidenceEdited(rel) {
			continue
		}
		if q.Derive {
			return v.deriveConsumers(q, base, bf.Brief+" is not in the diff")
		}
		consumersUnread("statusgen: --consumers: COULD-NOT-CHECK: %s is not in the diff against %s, so this run carries no evidence about its claims — no entry was corroborated and none was disproved.\n", bf.Brief, base)
		if all.paths[rel] {
			fmt.Fprint(os.Stderr, "  Its only uncommitted change is inside its ## Evidence section, which records a run and is not part of the branch's work.\n")
		}
		fmt.Fprintf(os.Stderr, "  To corroborate a MERGED brief, use statusgen --consumers --brief %s --delivery <full-sha> --base <its first parent>.\n", bf.Brief)
		return 2
	}
	var verdicts []routeVerdict
	var claimless []string
	for _, bf := range briefs {
		if bf.ConsumersProse == "" && len(bf.Consumers) == 0 {
			claimless = append(claimless, bf.Brief)
			continue
		}
		verdicts = append(verdicts, v.judgeRoutes(bf, all, v.routedAt(base, v.rel(bf.Path)))...)
	}
	return printRoutes(base, len(briefs), verdicts, claimless, false)
}

func (v *View) committedSince(base string) (map[string]bool, error) {
	out, err := exec.Command("git", "-C", v.root, "diff", "--name-only", base+"...HEAD").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git diff --name-only %s...HEAD: %v: %s", base, err, strings.TrimSpace(string(out)))
	}
	paths := map[string]bool{}
	for line := range strings.SplitSeq(string(out), "\n") {
		if p := strings.TrimSpace(line); p != "" {
			paths[p] = true
		}
	}
	return paths, nil
}

// briefsNamed are the briefs with this id, or without one those whose file changed.
func (v *View) briefsNamed(id string, changed map[string]bool) (out []*BriefFile) {
	short := func(id string) string {
		id = strings.TrimSpace(id)
		if _, _, stream, num, ok := splitGlobalID(id); ok {
			return stream + "/" + num
		}
		return id
	}
	for c := range v.cards(v.streams) {
		if id != "" && short(c.File.Brief) == short(id) || id == "" && changed[v.rel(c.File.Path)] {
			out = append(out, c.File)
		}
	}
	return out
}

func (v *View) onlyEvidenceEdited(rel string) bool {
	head, err := v.git.show("HEAD", rel)
	now, readErr := v.read(v.path(rel))
	if err != nil || readErr != nil {
		return false
	}
	a, okA := besidesEvidence(string(head))
	b, okB := besidesEvidence(string(now))
	return okA && okB && a == b
}

func besidesEvidence(text string) (string, bool) {
	lines, body := strings.Split(text, "\n"), 0
	if strings.TrimSpace(lines[0]) == "---" {
		end := slices.IndexFunc(lines[1:], func(l string) bool { return strings.TrimSpace(l) == "---" })
		if end < 0 {
			return "", false
		}
		body = end + 2
	}
	from, to, ok := briefdoc.SectionBounds(lines[body:], "Evidence", false)
	if !ok || strings.Contains(text, "\r") {
		return "", false
	}
	return strings.Join(lines[:body+from], "\n") + "\x00" + strings.Join(lines[body+to:], "\n"), true
}

// routedAt are the entries the brief had where the branch began: claims this branch did not make.
func (v *View) routedAt(base, rel string) map[string]bool {
	began := v.git.line("merge-base", base, "HEAD")
	raw, err := v.git.show(began, rel)
	if began == "" || err != nil {
		return nil
	}
	front, _, err := briefdoc.Split(normalizeLF(raw))
	var data map[string]any
	if err != nil || yaml.Unmarshal([]byte(front), &data) != nil {
		return nil
	}
	set := map[string]bool{}
	list, _ := data["consumers"].([]any)
	for _, it := range list {
		s, ok := it.(string)
		if !ok {
			return nil
		}
		set[strings.TrimSpace(s)] = true
	}
	return set
}

// siteOf is where an entry points: a path pattern, or why it is none this tree can show.
func siteOf(raw string) (pattern, why string) {
	if strings.HasPrefix(raw, "[") {
		return "", "tagged for another repo/tree — not visible from this root"
	}
	if raw == "" {
		return "", "empty site"
	}
	at := strings.TrimRight(strings.Fields(raw)[0], ",;:")
	for wrapped := true; wrapped; {
		wrapped = false
		for _, d := range []string{"**", "__", "~~", "`", "*", "_"} {
			if len(at) > 2*len(d) && strings.HasPrefix(at, d) && strings.HasSuffix(at, d) {
				at, wrapped = at[len(d):len(at)-len(d)], true
				break
			}
		}
	}
	if strings.HasPrefix(at, "~") || strings.HasPrefix(at, "/") {
		return "", "out-of-repo path — not visible from this root"
	}
	if dot := strings.LastIndex(at, "."); !strings.Contains(at, "/") && (dot <= 0 || dot == len(at)-1) {
		return "", "names a component in prose, not a path this root can resolve"
	}
	for _, alt := range alternatives(strings.TrimSuffix(at, "/")) {
		if rel := filepath.Clean(alt); rel == ".." || strings.HasPrefix(rel, "../") {
			return "", "path escapes the repo root"
		}
	}
	return at, ""
}

// alternatives spells out {a,b} groups.
func alternatives(s string) (out []string) {
	open := strings.Index(s, "{")
	if open < 0 {
		return []string{s}
	}
	depth, from := 0, open+1
	var parts []string
	for i := open; i < len(s); i++ {
		switch {
		case s[i] == '{':
			depth++
		case s[i] == ',' && depth == 1:
			parts, from = append(parts, s[from:i]), i+1
		case s[i] == '}':
			if depth--; depth > 0 {
				continue
			}
			for _, part := range append(parts, s[from:i]) {
				for _, tail := range alternatives(s[i+1:]) {
					out = append(out, s[:open]+part+tail)
				}
			}
			return out
		}
	}
	return []string{s}
}

func (v *View) globSite(pattern string) (out []string) {
	hits, _ := filepath.Glob(filepath.Join(v.root, pattern))
	for _, h := range hits {
		out = append(out, v.rel(h))
	}
	return out
}

func (c changeSet) resolve(site string) (out []string) {
	for _, alt := range alternatives(strings.TrimSuffix(site, "/")) {
		for _, hit := range c.glob(filepath.Clean(alt)) {
			addOnce(&out, hit)
		}
	}
	slices.Sort(out)
	return out
}

// touching are the changed paths that touch a path: itself, or anything under a directory.
func (c changeSet) touching(rel string) (out []string) {
	if c.paths[rel] {
		return []string{rel}
	}
	if c.isDir(rel) {
		for p := range c.paths {
			if strings.HasPrefix(p, rel+"/") {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (c changeSet) untouched(paths []string) (out []string) {
	for _, p := range paths {
		if len(c.touching(p)) == 0 {
			out = append(out, p)
		}
	}
	return out
}

func (c changeSet) directories(paths []string) string {
	var parts []string
	for _, p := range paths {
		if hits := c.touching(p); !c.paths[p] && len(hits) > 0 {
			more := ""
			if len(hits) > 5 {
				more = fmt.Sprintf(", +%d more", len(hits)-5)
			}
			parts = append(parts, fmt.Sprintf("%s/ is a directory, corroborated by %d path(s) under it (%s%s)", p, len(hits), strings.Join(hits[:min(5, len(hits))], ", "), more))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + " — a directory site is touched when anything under it is, so a narrower site would claim less"
}

func (v *View) judgeRoutes(bf *BriefFile, c changeSet, inherited map[string]bool) (out []routeVerdict) {
	if bf.ConsumersProse != "" {
		return []routeVerdict{{bf.Brief, "consumers: (prose paragraph)", unchecked, "not a routed list — no entry to corroborate"}}
	}
	for _, raw := range bf.Consumers {
		say := func(state, reason string) { out = append(out, routeVerdict{bf.Brief, raw, state, reason}) }
		if inherited[strings.TrimSpace(raw)] {
			say(unchecked, "unchanged since the merge-base — this branch did not make this claim, so this branch's diff is not evidence about it")
			continue
		}
		e := readConsumer(raw)
		site, why := siteOf(e.site)
		var found []string
		if why == "" {
			found = c.resolve(site)
		}
		switch {
		case e.routing == "":
			say(disproved, "no routing token — end the entry with `: fixed-here`, `: follow-up <stream>/<NN>` or `: out-of-scope (<why>)`; an entry stating no routing claims nothing and can corroborate nothing")
		case e.routing == "fixed-here":
			say(c.fixedHere(site, why, found))
		case e.routing == "out-of-scope":
			if i := slices.IndexFunc(found, func(p string) bool { return c.paths[p] }); i >= 0 {
				say(disproved, fmt.Sprintf("claims out-of-scope but this diff changes %s — the branch contradicts its own exclusion", found[i]))
			} else if len(e.reason()) < 12 {
				say(unchecked, "out-of-scope with no substantive reason — a judgement stated without grounds")
			} else {
				say(unchecked, "out-of-scope is a judgement no diff can settle — the reviewer weighs the stated reason")
			}
		case len(e.targets) == 0:
			say(unchecked, "follow-up names no <stream>/<NN> target — no brief to check")
		}
		for _, t := range e.targets {
			stream, num, _ := strings.Cut(t, "/")
			own, named := briefNum(bf.Path)
			switch {
			case !slices.ContainsFunc(v.streams, func(s *Stream) bool { return s.Name == stream && s.row(num) != nil }):
				say(disproved, fmt.Sprintf("routes to follow-up %s, which is not a brief in any stream README", t))
			case bf.Brief == t || named && filepath.Base(filepath.Dir(bf.Path))+"/"+own == t:
				say(c.carried(site, why, found))
			case !v.mentions(t, bf.Brief, bf.Path):
				say(unchecked, fmt.Sprintf("%s exists but never references %s — coverage is claimed, not shown", t, bf.Brief))
			default:
				say(shown, "")
			}
		}
	}
	return out
}

func (c changeSet) fixedHere(site, why string, found []string) (state, reason string) {
	missing := c.untouched(found)
	switch {
	case why != "":
		return unchecked, why
	case len(found) == 0 && c.paths[strings.TrimSuffix(site, "/")]:
		return shown, "path is absent from the tree but present in the diff (deleted/renamed here)"
	case len(found) == 0:
		return disproved, fmt.Sprintf("claims fixed-here but %q fails BOTH checks — tree-lookup: FAILED (no file or directory under the root matches this path/glob) — diff-deletion-lookup: FAILED (no diff entry equals %q exactly, so this is not a delete/rename either) — if this is an authoring PR that only declares a path its implementation will create, route it `follow-up <stream>/<NN>` at the brief itself (the deferred disposition) and flip it to fixed-here in the change that adds the path", site, site)
	case len(missing) == 0:
		return shown, c.directories(found)
	case len(missing) == len(found):
		return disproved, fmt.Sprintf("claims fixed-here but fails the diff-lookup check — tree-lookup: OK (resolves to %s) — diff-lookup: FAILED (none of those path(s) appear in the diff) — if this is an authoring PR that only declares the path, route it `follow-up <stream>/<NN>` at the brief itself (the deferred disposition) and flip it to fixed-here in the change that edits the path", strings.Join(found, ", "))
	}
	return disproved, fmt.Sprintf("claims fixed-here for %d path(s) but fails the diff-lookup check for %d of them — tree-lookup: OK (all %d resolve) — diff-lookup: FAILED for %s — a site naming a set claims the whole set; split the entry if only part of it was fixed", len(found), len(missing), len(found), strings.Join(missing, ", "))
}

// carried judges an entry deferred to the very brief it stands in: shown once the brief's own delivery touches the site.
func (c changeSet) carried(site, why string, found []string) (state, reason string) {
	missing := c.untouched(found)
	switch {
	case why != "":
		return unchecked, "self-route: " + why + " — the diff cannot show this brief carried it"
	case len(found) == 0 && c.paths[strings.TrimSuffix(site, "/")]:
		return shown, "self-route: path is absent from the tree but present in the diff (deleted/renamed here)"
	case len(found) == 0:
		return unchecked, fmt.Sprintf("self-route: %q resolves to nothing under the root and the diff does not name it — the deferral is still open, not carried", site)
	case len(missing) == 0:
		if reason = c.directories(found); reason == "" {
			reason = "carried by this diff"
		}
		return shown, "self-route: " + reason
	case len(missing) == len(found):
		return unchecked, fmt.Sprintf("self-route to this brief, but the diff touches none of %s — the target brief and its reference-back are the entry itself, so nothing shows this delivery carried the site", strings.Join(found, ", "))
	}
	return unchecked, fmt.Sprintf("self-route to this brief, but the diff leaves %d of %d path(s) untouched: %s — a site naming a set claims the whole set", len(missing), len(found), strings.Join(missing, ", "))
}

func printRoutes(base string, briefs int, verdicts []routeVerdict, claimless []string, landed bool) int {
	label := base
	if !landed {
		label += " (committed diff + uncommitted working tree)"
	}
	fmt.Printf("consumers corroboration — base %s, %d brief(s)\n", label, briefs)
	count, current := map[string]int{}, ""
	for _, r := range verdicts {
		if r.brief != current {
			current = r.brief
			fmt.Printf("\n%s\n", current)
		}
		count[r.state]++
		fmt.Printf("  %-13s %s\n", r.state, r.entry)
		if r.reason != "" {
			fmt.Printf("  %-13s   ↳ %s\n", "", r.reason)
		}
	}
	if len(claimless) > 0 {
		slices.Sort(claimless)
		fmt.Printf("\nno consumers: entries — the gate had nothing to check here, which is NOT a clean check:\n")
		for _, b := range claimless {
			fmt.Printf("  NO-CLAIM       %s\n", b)
		}
	}
	fmt.Printf("\nsummary: %d corroborated, %d disproved, %d unchecked, %d brief(s) claiming nothing\n", count[shown], count[disproved], count[unchecked], len(claimless))
	if count[unchecked] > 0 {
		fmt.Print("UNCHECKED entries are NOT passes — each one's truth is the reviewer's call, stated in the brief's Verify Expect column (brief-rule 9).\n")
	}
	fmt.Print("LIMIT: only the entries written above were judged — an OMITTED consumer is invisible to this gate.\n")
	if count[disproved] > 0 {
		fmt.Fprintf(os.Stderr, "statusgen: --consumers: %d routing claim(s) DISPROVED by the diff against %s\n", count[disproved], base)
		return 1
	}
	if landed && count[shown] == 0 {
		return consumersUnread("statusgen: --consumers: COULD-NOT-CHECK: delivery corroborated no routing claims or contains a claimless brief")
	}
	return 0
}

func (v *View) deriveConsumers(q ConsumerQuery, base, missed string) int {
	delivery, parent, err := v.landedBy(q.Brief)
	if err != nil {
		consumersUnread("statusgen: --consumers: COULD-NOT-CHECK: %s against %s, and the brief's delivery could not be derived: %s. No routing claim was corroborated and none was disproved.\n", missed, base, err)
		fmt.Fprintf(os.Stderr, "  Pass the delivery explicitly: statusgen --consumers --brief %s --delivery <full-sha> --base <its first parent>\n", q.Brief)
		return 2
	}
	return v.Consumers(ConsumerQuery{Base: parent, Brief: q.Brief, Delivery: delivery})
}

// landedBy is the commit that delivered a brief and its first parent: as its Evidence says, else as the history does.
func (v *View) landedBy(id string) (delivery, base string, err error) {
	briefs := v.briefsNamed(id, nil)
	if len(briefs) != 1 {
		return "", "", errors.New("the brief must resolve to exactly one file")
	}
	raw, err := v.git.show("HEAD", v.rel(briefs[0].Path))
	if err != nil {
		return "", "", errors.New("the brief is not committed at HEAD, so no committed Evidence can name its delivery")
	}
	_, evidence := sectionsOf(string(raw))
	evidence, _ = stripComments(evidence)
	named := markers(evidence, verificationTable)
	if len(named) == 0 {
		return v.landedInHistory(briefs[0].Brief)
	}
	var parents []string
	var first coordinates
	for i, m := range named {
		if !m.literal {
			return "", "", errors.New("Verification-Table must be literal live text, without code spans")
		}
		f := strings.Fields(m.text)
		if len(f) != 4 || !strings.HasPrefix(f[1], "delivery=") || !strings.HasPrefix(f[2], "base=") || !strings.HasPrefix(f[3], "original=") {
			return "", "", errors.New("expected Verification-Table: delivery=<full-sha> base=<full-sha> original=<full-sha>")
		}
		at := coordinates{f[1][len("delivery="):], f[2][len("base="):], f[3][len("original="):]}
		if !fullSHARe.MatchString(at.delivery) || !fullSHARe.MatchString(at.base) || !fullSHARe.MatchString(at.original) {
			return "", "", errors.New("the Verification-Table marker needs full 40-hex commit ids")
		}
		if i > 0 && at.delivery != first.delivery {
			return "", "", errors.New("the committed Evidence names more than one delivery; this instrument does not choose between them")
		}
		var why string
		if parents, why = v.deliveryParents(at); why != "" {
			return "", "", errors.New(why)
		}
		first = at
	}
	if _, err := v.git.run("merge-base", "--is-ancestor", first.delivery, remoteMain); err != nil {
		return "", "", errors.New("the delivery is not reachable from the fetched mainline ref " + remoteMain + " (absent, or a local commit that has not landed)")
	}
	if len(parents) == 0 || !fullSHARe.MatchString(parents[0]) {
		return "", "", errors.New("the delivery's first parent is not a full immutable commit id")
	}
	return first.delivery, parents[0], nil
}

var fullSHARe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// landedInHistory finds the one commit on HEAD's first-parent line that names the brief, or merged a commit that does.
func (v *View) landedInHistory(id string) (delivery, base string, err error) {
	missing := func(format string, a ...any) (string, string, error) {
		return "", "", fmt.Errorf("the committed Evidence has no Verification-Table marker naming the delivery, and "+format, a...)
	}
	want := canonicalKey(id)
	if _, _, ok := briefKey(want); !ok {
		return missing("the brief id %s is not a <stream>/<NN> key the history can be searched for", want)
	}
	if !v.git.complete() {
		return missing("the history cannot be searched: complete local Git history is required (no fetch is attempted)")
	}
	log, err := v.git.run("log", "--format=%H%x00%P%x00%B%x01", "HEAD")
	if err != nil {
		return missing("the first-parent history of HEAD cannot be read")
	}
	parents, names := map[string][]string{}, map[string]bool{}
	var line []string
	for rec := range strings.SplitSeq(log, "\x01") {
		f := strings.SplitN(strings.TrimPrefix(rec, "\n"), "\x00", 3)
		if len(f) < 3 {
			continue
		}
		parents[f[0]] = strings.Fields(f[1])
		var pr landedPR
		pr.readTrailers(f[2])
		names[f[0]] = slices.Contains(pr.delivers, want)
		if line == nil {
			line = []string{f[0]}
		}
	}
	for tip := line; len(tip) > 0 && len(parents[tip[0]]) > 0; {
		tip = parents[tip[0]][:1]
		line = append(line, tip[0])
	}
	// From the oldest on, each commit of the line brings in what no earlier one reached.
	seen, found := map[string]bool{}, []string{}
	for _, at := range slices.Backward(line) {
		brought := false
		for todo := []string{at}; len(todo) > 0; {
			c := todo[len(todo)-1]
			if todo = todo[:len(todo)-1]; !seen[c] {
				seen[c] = true
				brought = brought || names[c]
				todo = append(todo, parents[c]...)
			}
		}
		if brought {
			found = append([]string{at}, found...)
		}
	}
	if len(found) == 0 {
		return missing("no first-parent commit of HEAD names `Brief: %s` in its own message or in a commit it merged (searched %d first-parent commits)", want, len(line))
	}
	if len(found) > 1 {
		var short []string
		for _, c := range found {
			short = append(short, c[:12])
		}
		return missing("the delivery is ambiguous: %d first-parent commits of HEAD name `Brief: %s` (%s); this instrument does not choose between them",
			len(found), want, strings.Join(short, ", "))
	}
	delivery = found[0]
	if p := parents[delivery]; len(p) < 1 || len(p) > 2 || !fullSHARe.MatchString(p[0]) {
		return missing("the history-derived delivery %s is not a single- or two-parent commit", delivery)
	}
	if !v.isAncestor(delivery, remoteMain) {
		return missing("the history-derived delivery %s is not reachable from the fetched mainline ref %s (absent, or a local commit that has not landed)", delivery, remoteMain)
	}
	base = parents[delivery][0]
	source := "its own message names Brief: " + want
	if !names[delivery] {
		source = "a commit it merged names Brief: " + want
	}
	consumersUnread("statusgen: --consumers: no Verification-Table marker; delivery derived from history: %s (%s), pinned to its first parent %s", delivery, source, base)
	return delivery, base, nil
}

// landedTree is the tree of a delivery, copied out so that its board can be read as it was.
type landedTree struct {
	modes, links map[string]string
	dirs         map[string]bool
}

const (
	linkMode   = "120000"
	longestRef = 4096
)

func (v *View) deliveredConsumers(q ConsumerQuery) (int, error) {
	if q.Brief == "" || !fullSHARe.MatchString(q.Delivery) || !fullSHARe.MatchString(q.Base) {
		return 0, errors.New("requires a named --brief and full immutable commit SHAs for --delivery and --base")
	}
	if prefix, err := v.git.run("rev-parse", "--show-prefix"); err != nil || strings.TrimSpace(prefix) != "" {
		return 0, errors.New("--root must name the repository root")
	}
	if !v.git.complete() {
		return 0, errors.New("complete local Git history is required (no fetch is attempted)")
	}
	at := v.git.commit(q.Delivery)
	if at == nil {
		return 0, errors.New("delivery is not a commit in local history")
	}
	if len(at.parents) == 0 || at.parents[0] != q.Base {
		return 0, errors.New("base must be the delivery's first parent; wider or empty history ranges are refused")
	}
	if _, err := v.git.run("merge-base", "--is-ancestor", q.Delivery, "HEAD"); err != nil {
		return 0, errors.New("delivery must be an ancestor of the checkout's HEAD")
	}
	names, err := v.git.run("diff", "--name-only", "--no-renames", "-z", q.Base, q.Delivery, "--")
	if err != nil || names == "" {
		return 0, errors.New("delivery diff is absent or empty")
	}
	changes := changeSet{paths: map[string]bool{}}
	for p := range strings.SplitSeq(strings.TrimSuffix(names, "\x00"), "\x00") {
		changes.paths[p] = true
	}
	dir, err := os.MkdirTemp("", "consumers-delivery-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(dir)
	t := &landedTree{modes: map[string]string{}, links: map[string]string{}, dirs: map[string]bool{".": true}}
	v.git.modes(at.tree, "", t.modes)
	if len(t.modes) == 0 {
		return 0, errors.New("cannot enumerate delivered tree entries")
	}
	if err := t.admit(changes.paths); err != nil {
		return 0, err
	}
	if err := t.copyOut(exec.Command("git", "--no-replace-objects", "-C", v.root, "archive", "--format=tar", q.Delivery+"^{tree}"), dir); err != nil {
		return 0, err
	}
	then := NewView(dir, v.cfg, v.Options)
	if err := then.load(); err != nil {
		return 0, err
	}
	then.checked = then.streams
	briefs := then.briefsNamed(q.Brief, nil)
	if len(briefs) != 1 {
		return 0, errors.New("brief must resolve uniquely in the delivered snapshot")
	}
	if briefs[0].ConsumersProse == "" && len(briefs[0].Consumers) == 0 {
		return 0, errors.New("delivered brief declares no consumer routes")
	}
	changes.glob, changes.isDir = t.glob, func(rel string) bool { return t.dirs[rel] }
	verdicts := then.judgeRoutes(briefs[0], changes, nil)
	fmt.Fprintln(os.Stderr, "PRODUCER-DELIVERY: COULD-NOT-CHECK — producer identity and implementation completeness are not evaluated; a follow-up route to another brief proves target existence and reference-back only, and a self-route corroborates only where this delivery's diff touches its site. Independently establish the actual producer delivery. Routing counts on stdout and the exit status concern declared consumer routes only.")
	return printRoutes(q.Base+".."+q.Delivery+" (immutable delivered snapshot)", 1, verdicts, nil, true), nil
}

// modes lists every blob, link and submodule below a tree.
func (g *gitReader) modes(tree, under string, out map[string]string) {
	for name, e := range g.entries(tree) {
		if e.dir {
			g.modes(e.id, under+name+"/", out)
		} else {
			out[under+name] = e.mode
		}
	}
}

func plainPath(p string) bool {
	return p != "." && path.Clean(p) == p && filepath.IsLocal(filepath.FromSlash(p)) && !strings.ContainsAny(p, "\\\x00") &&
		!slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool { return part == "" || strings.EqualFold(part, ".git") })
}

// admit takes only trees of plain files, with links nowhere that matters to the board or the change.
func (t *landedTree) admit(changed map[string]bool) error {
	for _, p := range sortedPaths(t.modes) {
		if !plainPath(p) {
			return fmt.Errorf("invalid or duplicate delivered path: %q", p)
		}
		low := strings.ToLower(p) + "/"
		switch t.modes[p] {
		case "100644", "100755":
		case linkMode:
			if changed[p] || low == "docs/" || strings.HasPrefix(low, "docs/streams/") || strings.HasPrefix(low, "docs/archive/") {
				return fmt.Errorf("delivery snapshot link is changed or on a board input: %s", p)
			}
		default:
			return fmt.Errorf("delivery snapshot contains an unsupported entry or submodule: %s", p)
		}
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			t.dirs[d] = true
		}
	}
	return nil
}

func sortedPaths(modes map[string]string) []string { return slices.Sorted(maps.Keys(modes)) }

func (t *landedTree) glob(pattern string) (out []string) {
	match := func(name string) {
		if ok, err := filepath.Match(pattern, filepath.FromSlash(name)); err == nil && ok && (name != "." || pattern == ".") {
			out = append(out, name)
		}
	}
	for d := range t.dirs {
		match(d)
	}
	for p := range t.modes {
		match(p)
	}
	return out
}

func (t *landedTree) copyOut(archive *exec.Cmd, dir string) error {
	var said bytes.Buffer
	archive.Stderr = &said
	stream, err := archive.StdoutPipe()
	if err != nil {
		return err
	}
	if err := archive.Start(); err != nil {
		return err
	}
	err = t.extract(stream, dir)
	if err != nil {
		_ = archive.Process.Kill()
	}
	_ = stream.Close()
	if failed := archive.Wait(); err == nil && failed != nil {
		err = fmt.Errorf("git archive failed: %s", strings.TrimSpace(said.String()))
	}
	return err
}

func (t *landedTree) extract(in io.Reader, dir string) error {
	seen := map[string]bool{}
	for tr := tar.NewReader(in); ; {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name, mode := strings.TrimSuffix(h.Name, "/"), t.modes[h.Name]
		switch {
		case h.Typeflag == tar.TypeXGlobalHeader:
			continue
		case !plainPath(name) || h.Typeflag != tar.TypeDir && name != h.Name:
			return fmt.Errorf("unsafe delivery archive path: %q", h.Name)
		case h.Typeflag == tar.TypeDir && !t.dirs[name]:
			return fmt.Errorf("untracked archive directory: %s", name)
		case h.Typeflag == tar.TypeDir:
			continue
		case mode == "" || seen[name]:
			return fmt.Errorf("untracked or duplicate archive entry: %s", name)
		case h.Typeflag == tar.TypeReg && mode == linkMode:
			return fmt.Errorf("archive type differs from delivered mode: %s", name)
		case h.Typeflag == tar.TypeReg:
			if err := writeNew(filepath.Join(dir, filepath.FromSlash(name)), mode, tr); err != nil {
				return err
			}
		case h.Typeflag != tar.TypeSymlink:
			return fmt.Errorf("unsupported delivery archive entry: %s", name)
		case mode != linkMode || h.Size != 0:
			return fmt.Errorf("archive link differs from delivered mode: %s", name)
		case len(h.Linkname) > longestRef:
			return fmt.Errorf("delivery link target exceeds the length limit: %s", name)
		default:
			t.links[name] = h.Linkname
		}
		seen[name] = true
	}
	if _, err := io.Copy(io.Discard, in); err != nil {
		return err
	}
	for _, p := range sortedPaths(t.modes) {
		if !seen[p] {
			return fmt.Errorf("delivery archive omitted a tracked blob (for example export-ignore): %s", p)
		}
	}
	for _, link := range sortedPaths(t.links) {
		if err := t.follow(link); err != nil {
			return err
		}
	}
	return t.sameOnDisk(dir)
}

func writeNew(at, mode string, from io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if mode == "100755" {
		perm = 0o755
	}
	f, err := os.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, from)
	return cmp.Or(err, f.Close())
}

// follow walks a link inside the tree, to refuse one that leaves it, loops or leads nowhere. Nothing is linked on disk.
func (t *landedTree) follow(link string) error {
	todo, at := strings.Split(link, "/"), []string(nil)
	parts, hops := len(todo), 0
	for len(todo) > 0 {
		part := todo[0]
		if todo = todo[1:]; part == "" || part == "." {
			continue
		}
		if part == ".." {
			if len(at) == 0 {
				return fmt.Errorf("delivery link escapes snapshot: %s", link)
			}
			at = at[:len(at)-1]
			continue
		}
		here := strings.Join(append(slices.Clone(at), part), "/")
		switch {
		case t.modes[here] == linkMode:
			if hops++; hops > 255 {
				return fmt.Errorf("cyclic or excessive-depth delivery link: %s", link)
			}
			to := t.links[here]
			if to == "" || to[0] == '/' || filepath.IsAbs(to) || filepath.VolumeName(to) != "" || strings.ContainsAny(to, "\\\x00") || len(to) > 1 && to[1] == ':' {
				return fmt.Errorf("absolute or unsupported delivery link target: %s", link)
			}
			next := strings.Split(to, "/")
			if parts += len(next); parts > longestRef {
				return fmt.Errorf("delivery link expansion exceeds the component limit: %s", link)
			}
			todo = append(next, todo...)
			continue
		case !t.dirs[here] && t.modes[here] == "":
			return fmt.Errorf("missing delivery link target: %s", link)
		case !t.dirs[here] && len(todo) > 0:
			return fmt.Errorf("delivery link traverses a non-directory: %s", link)
		}
		at = append(at, part)
	}
	return nil
}

// sameOnDisk refuses a file system that folded or renamed paths of the tree.
func (t *landedTree) sameOnDisk(dir string) error {
	isDir := map[string]bool{}
	for name, mode := range t.modes {
		if mode == linkMode {
			continue
		}
		isDir[name] = false
		for d := path.Dir(name); d != "."; d = path.Dir(d) {
			isDir[d] = true
		}
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if want, ok := isDir[rel]; !ok || d.IsDir() != want || !want && !d.Type().IsRegular() {
			return fmt.Errorf("filesystem differs from delivered tree: %s", rel)
		}
		delete(isDir, rel)
		return nil
	})
	if err != nil {
		return err
	}
	if len(isDir) > 0 {
		return errors.New("filesystem cannot represent delivered tree exactly")
	}
	board := []string{"docs", "docs/streams", "docs/archive"}
	for d := range t.dirs {
		if path.Dir(d) == "docs/streams" {
			board = append(board, d+"/README.md")
		}
	}
	for _, name := range board {
		if t.dirs[name] || t.modes[name] != "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name))); err == nil {
			return fmt.Errorf("filesystem aliases an absent board input: %s", name)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
