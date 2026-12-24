package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/packet"
)

// The packet of a verifier: the brief up to its evidence, the commands of its rows, and the commits that may have delivered
// it. Nothing in it may pass for a result, so what earlier runs observed is left out.

const (
	commitsListed   = 6
	pathsListed     = 60
	commitsSearched = 2000
	searchBudget    = 10 * time.Second
	budgetSpent     = "the time allowed for this section ran out"
)

var (
	plainBriefID  = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	evidenceTitle = regexp.MustCompile(`(?i)^[^a-z0-9]*(?:[0-9]+[^a-z0-9]+)*evidence(?:[^a-z0-9]|$)`)
	tableRule     = regexp.MustCompile(`^\s*\|?[\s:|-]*-[\s:|-]*\|?\s*$`)
	resultWord    = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:results?|observed|actual|output|exit|status|verdict|outcome|evidence|runner|date|pass(?:ed)?|fail(?:ed)?)(?:[^a-z]|$)`)
)

func (p *plan) verifierPacket(o *options, home string) (*packet.Spec, error) {
	home = strings.TrimSpace(home)
	if home == "" {
		return nil, errors.New("no verifier home to read")
	}
	if strings.TrimSpace(o.promptFile) != "" && within(home, absolute(strings.TrimSpace(o.promptFile))) {
		return nil, errors.New("the prompt file sits inside the verifier home, and a packet beside it " +
			"would be an additional file there, which refuses the pre-work check")
	}
	root, briefHome := o.root, home
	if p.tracking != "" {
		root, briefHome = p.tracking, p.tracking
	}
	brief, err := pathInRepository(root, o.brief)
	if err != nil {
		return nil, err
	}
	repo, head, err := openAtHead(briefHome)
	if err != nil {
		return nil, err
	}
	if p.trackingAt != "" && head != p.trackingAt {
		return nil, errors.New("tracking revision differs from its attestation")
	}
	_, source, err := openAtHead(home)
	if err != nil {
		return nil, err
	}
	text, err := repo.FileAt(head, brief)
	if err != nil {
		return nil, fmt.Errorf("could not read %s at %s: %w", brief, head[:12], err)
	}
	doc := readChecked(text)
	for _, t := range tablesIn(doc.before) {
		for _, h := range t[0] {
			if resultWord.MatchString(h) {
				return nil, fmt.Errorf("the brief text this packet would carry has a table with a result-like column "+
					"(%q); this tool does not quote a table that may hold observed results", packet.Inline(h))
			}
		}
	}
	id := briefID(o.item)
	if !plainBriefID.MatchString(id) {
		id = ""
	}
	where := "read at the head commit above"
	if p.tracking != "" {
		where = "read at tracking revision " + packet.Code(head)
	}
	cut := "the brief from its first Evidence heading to its end"
	if !doc.hasEvidence {
		cut = "none of the brief (the tool found no Evidence heading at this commit, so it could not " +
			"determine whether the brief text below records an earlier result)"
	}
	preface := func() (out packet.Content, _ error) {
		out.Textf("This packet was built by the dispatcher BEFORE any row ran. The dispatcher ran no row, so "+
			"nothing in this file is a result of this run. A row's result comes only from running the row "+
			"at the verified commit; nothing in this file is evidence, and no line of it belongs in an "+
			"observed cell. Run every row yourself.\n\n"+
			"Left out: %s; the Expect cells from the command list; every commit subject, message and date. "+
			"The tool does not judge what the text it did copy says. A quoted line that reads like an "+
			"observed value or a verdict is from an earlier run.\n\n"+
			"- Brief: %s, %s.\n"+
			"- If that commit is not the one you are verifying, say so and gather yourself.\n"+
			"- Where this file and the brief at the verified commit disagree, the brief governs.",
			cut, packet.Code(brief), where)
		return out, nil
	}
	quoted := func() (out packet.Content, _ error) {
		before := strings.Join(doc.before, "\n")
		switch {
		case strings.TrimSpace(before) == "":
			return out, errors.New("the brief has no text before its Evidence heading")
		case !doc.hasEvidence:
			out.Text("The whole brief: the tool found no Evidence heading to cut at. The Expect cells in it " +
				"are the brief's pass criteria, not observations.")
			out.Untrusted(brief+" (whole file)", []byte(before))
		default:
			out.Text("Everything from the brief's first line up to, and not including, its first Evidence " +
				"heading. The Expect cells in it are the brief's pass criteria, not observations.")
			out.Untrusted(brief+" (before Evidence)", []byte(before))
		}
		return out, nil
	}
	title := "Brief text before its Evidence section"
	if !doc.hasEvidence {
		title = "Brief text, whole: no Evidence heading found"
	}
	return &packet.Spec{
		Head: source,
		CapNotes: []string{fmt.Sprintf("At most %d commits are listed, from a search of at most %d commits back, and "+
			"at most %d changed paths for one commit.", commitsListed, commitsSearched, pathsListed)},
		Sections: []packet.Section{
			{Name: "Read this first: a reading aid, never evidence", Build: preface},
			{Name: "Gate and risk (frontmatter lines, as written)", Build: doc.gateAndRisk},
			{Name: title, Build: quoted},
			{Name: "Verify rows: command text only", Build: doc.rowCommands},
			{Name: "Earlier Evidence: its size, never its rows", Build: doc.evidenceSize},
			{Name: "Commits that changed or name this brief", Build: func() (packet.Content, error) { return deliveries(repo, head, brief, id) }},
		},
		Recheck: func() error {
			_, now, err := openAtHead(briefHome)
			if err != nil {
				return fmt.Errorf("could not re-read the verifier home's commit: %w", err)
			}
			if now != head {
				return fmt.Errorf("the verifier home moved from %s to %s while the packet was being built", head[:12], packet.Inline(now))
			}
			if _, now, err := openAtHead(home); err != nil || now != source {
				return errors.New("deliverable source moved while the packet was being built")
			}
			return nil
		},
	}, nil
}

func openAtHead(home string) (*git.Repo, string, error) {
	repo, err := git.Open(home)
	if err != nil {
		return nil, "", fmt.Errorf("could not open the verifier home as a repository: %w", err)
	}
	head, err := repo.Resolve("HEAD")
	if err != nil {
		return nil, "", fmt.Errorf("could not read the verifier home's commit: %w", err)
	}
	if !fullID.MatchString(head) {
		return nil, "", fmt.Errorf("the verifier home's commit %q is not a full commit id", packet.Inline(head))
	}
	if _, err := repo.Parents(head); err != nil {
		return nil, "", fmt.Errorf("the verifier home's HEAD %s is not a readable commit: %w", head[:12], err)
	}
	return repo, head, nil
}

func pathInRepository(root, brief string) (string, error) {
	brief = strings.TrimSpace(brief)
	if brief == "" {
		return "", errors.New("the dispatch names no brief")
	}
	if filepath.IsAbs(brief) {
		rel, err := filepath.Rel(resolved(root), resolved(brief))
		if err != nil {
			return "", fmt.Errorf("the brief path does not relate to --root: %w", err)
		}
		brief = rel
	}
	brief = filepath.ToSlash(filepath.Clean(brief))
	if brief == "." || brief == ".." || strings.HasPrefix(brief, "../") || strings.HasPrefix(brief, "/") ||
		strings.HasPrefix(brief, "-") || strings.ContainsAny(brief, ":\n\r\x00") {
		return "", errors.New("the brief is not a file inside the dispatched repository, so there is nothing to " +
			"read at the verified commit")
	}
	return brief, nil
}

// checkedBrief is a brief cut at its first Evidence heading.
type checkedBrief struct {
	before, evidence []string
	hasEvidence      bool
	following        int // sections after the evidence
}

func readChecked(text string) (d checkedBrief) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	level := 0
	cut := slices.IndexFunc(lines, func(l string) bool {
		n, title := briefdoc.Heading(l)
		level = n
		return n > 0 && evidenceTitle.MatchString(title)
	})
	if cut < 0 {
		d.before = lines
		return d
	}
	d.before, d.evidence, d.hasEvidence = lines[:cut], lines[cut:], true
	for i, l := range lines[cut+1:] {
		if n, _ := briefdoc.Heading(l); n >= 1 && n <= level && (n >= 2 || level == 1) {
			if d.following == 0 {
				d.evidence = lines[cut : cut+1+i]
			}
			d.following++
		}
	}
	return d
}

func isRow(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "|") }

// tablesIn gives the rows of every table, each with its header first.
func tablesIn(lines []string) (all [][][]string) {
	for i := 0; i+1 < len(lines); i++ {
		if !isRow(lines[i]) || !tableRule.MatchString(lines[i+1]) {
			continue
		}
		t := [][]string{cellsOf(lines[i])}
		for i++; i+1 < len(lines) && isRow(lines[i+1]); i++ {
			t = append(t, cellsOf(lines[i+1]))
		}
		all = append(all, t)
	}
	return all
}

// cellsOf splits a row at its pipes and leaves an escaped one as it is written.
func cellsOf(line string) (cells []string) {
	line = strings.TrimPrefix(strings.TrimSpace(line), "|")
	from := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			i++
		} else if line[i] == '|' {
			cells = append(cells, strings.TrimSpace(line[from:i]))
			from = i + 1
		}
	}
	if last := strings.TrimSpace(line[from:]); last != "" {
		cells = append(cells, last)
	}
	return cells
}

func (d *checkedBrief) gateAndRisk() (out packet.Content, _ error) {
	var kept []string
	keep := false
	for _, l := range strings.Split(briefdoc.Frontmatter(strings.Join(d.before, "\n")), "\n") {
		if !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
			keep = strings.HasPrefix(l, "gate:") || strings.HasPrefix(l, "gate-why:") || strings.HasPrefix(l, "risk:")
		}
		if keep && strings.TrimSpace(l) != "" {
			kept = append(kept, l)
		}
	}
	if len(kept) == 0 {
		out.Text("The brief's frontmatter at this commit has no `gate:`, `gate-why:` or `risk:` line. " +
			"An absent field is not a \"no\"; the kit says what it means.")
		return out, nil
	}
	out.Text("The brief's own `gate:`, `gate-why:` and `risk:` frontmatter lines. A field not shown " +
		"is absent at this commit, and an absent field is not a \"no\".")
	out.Untrusted("frontmatter gate and risk lines", []byte(strings.Join(kept, "\n")+"\n"))
	return out, nil
}

func (d *checkedBrief) rowCommands() (out packet.Content, _ error) {
	without := func(text, reason string) (packet.Content, error) {
		out.Text(text)
		out.Omit("Verify row commands", packet.SizeUnknown, reason)
		return out, nil
	}
	start := slices.IndexFunc(d.before, briefdoc.IsVerify)
	if start < 0 {
		return without("The tool found no `## Verify` heading in the brief text it carries at this commit. Read the brief.",
			"no Verify heading found in the carried brief text")
	}
	section := d.before[start+1:]
	if end := slices.IndexFunc(section, briefdoc.IsSection); end >= 0 {
		section = section[:end]
	}
	var list strings.Builder
	count := 0
	for _, t := range tablesIn(section) {
		number, command := -1, -1
		for i, h := range t[0] {
			switch lowered(strings.Trim(strings.TrimSpace(h), "*_`")) {
			case "#":
				number = i
			case "command":
				command = i
			}
		}
		if number < 0 || command < 0 {
			continue
		}
		for _, r := range t[1:] {
			count++
			if len(r) != len(t[0]) {
				return without(fmt.Sprintf("The Verify table has a row whose cells do not match its header (row %d of the table; an "+
					"unescaped `|` inside a cell does that). The tool will not guess where a command ends, so "+
					"no command list is given. Read the table in the brief text above.", count),
					"a row's cells do not match the table header")
			}
			fmt.Fprintf(&list, "[%s] %s\n", r[number], r[command])
		}
	}
	if count == 0 {
		return without("No table with a `#` and a `Command` column was found in the Verify section at this commit. Read the brief.",
			"no row table found in the Verify section")
	}
	out.Textf("The Verify section has %d row(s) at this commit; your Evidence needs one row for each. Below is each "+
		"row's `#` cell and its Command cell, copied character for character (a pipe written `\\|` is left as the "+
		"table writes it). The dispatcher ran none of them. No Expect cell is copied here; a command quoted here "+
		"is not a command that was run.", count)
	out.Untrusted("Verify row commands (the # and Command cells only)", []byte(list.String()))
	return out, nil
}

func (d *checkedBrief) evidenceSize() (out packet.Content, _ error) {
	if !d.hasEvidence {
		out.Text("The tool found no Evidence heading in the brief at this commit, so it cut nothing. That is not a " +
			"finding that the brief records no earlier result: the tool could not determine whether it does. If " +
			"the brief text above shows an observed value or a verdict, it is from an earlier run.")
		return out, nil
	}
	size, inTables := 0, 0
	for _, l := range d.evidence {
		size += len(l) + 1
		if isRow(l) && !tableRule.MatchString(l) {
			inTables++
		}
	}
	out.Textf("The brief has an Evidence section at this commit: %d line(s), %d of them table lines. None of it is "+
		"copied here. What an earlier run observed is not a result of this run; read the section in the brief if "+
		"you need to see what was recorded or where your rows go. %d further section(s) follow it and are not "+
		"copied either.", len(d.evidence), inTables, d.following)
	out.Omit("the Evidence section and the sections after it", int64(size), "earlier observed results are never copied into a packet")
	return out, nil
}

// deliveries lists the newest commits that changed the brief, or name it if it has an id, back to the one that added it.
func deliveries(repo *git.Repo, head, brief, id string) (out packet.Content, _ error) {
	type commit struct {
		id, why string
		parents []string
	}
	var found []commit
	started := time.Now()
	late := func() bool { return time.Since(started) > searchBudget }
	searched, older, complete, stopped := 0, 0, false, ""
	err := repo.PathHistory(head, brief, func(t git.Touched) bool {
		if searched == commitsSearched {
			stopped = fmt.Sprintf("the history search stops after %d commits", searched)
			return false
		}
		if late() {
			stopped = budgetSpent
			return false
		}
		searched++
		var why []string
		if t.Changed {
			why = append(why, "changed the brief file")
		}
		if id != "" && slices.ContainsFunc(strings.Split(t.Message, "\n"), func(l string) bool {
			return strings.TrimRight(l, " \t\r") == "Brief: "+id
		}) {
			why = append(why, "its message has a "+packet.Code("Brief: "+id)+" line")
		}
		if len(why) > 0 && len(found) < commitsListed {
			found = append(found, commit{t.ID, strings.Join(why, " and "), t.Parents})
		} else if len(why) > 0 {
			older++
		}
		complete = t.Added
		return !t.Added
	})
	if err != nil {
		stopped = "the history could not be read further in this clone"
	}
	what, which, none := "changed or name the brief", "that changed the brief file, or whose message names the brief", "changed the brief file or names it"
	if id == "" {
		what, which, none = "changed the brief", "that changed the brief file", "changed the brief file"
		out.Text("No commit message was searched: the item key gives no brief id of the form `stream/number`, so a " +
			"commit that names the brief in its message without changing the brief file is not listed below.")
	}
	if older > 0 {
		count := fmt.Sprintf("%d older commits that %s", older, what)
		if older == 1 {
			count = "1 older commit that " + what
		}
		if !complete {
			count = "at least " + count
		}
		out.Omit(count, packet.SizeUnknown, fmt.Sprintf("the list holds only the newest %d", commitsListed))
	}
	if stopped != "" {
		out.Omit(fmt.Sprintf("commits older than the %d searched", searched), packet.SizeUnknown, stopped)
	}
	if len(found) == 0 {
		out.Textf("No commit searched %s. Find the change that delivered this item yourself.", none)
		return out, nil
	}
	out.Textf("The dispatcher does not know which commit delivered this item's work. These are the newest commits "+
		"reachable from the head commit %s: at most "+
		"%d, newest first, each with the paths it changed against its first parent. On a brief verified more than "+
		"once the newest are the Evidence landings, and the change that delivered the work is older: an omission "+
		"above says how many such commits are not listed. The search goes no further "+
		"back than the commit that added the brief file. No commit subject, message or date is copied, because "+
		"a message may state an earlier verdict and that is not evidence. Decide for yourself which change "+
		"delivered the work, and read its diff at the source.", which, commitsListed)
	for _, c := range found {
		kind := ""
		if len(c.parents) > 1 {
			kind = "; a merge commit"
		}
		out.Textf("- %s: %s%s", packet.Code(c.id), c.why, kind)
		label := "paths changed by " + c.id[:12]
		if len(c.parents) == 0 {
			out.Omit(label, packet.SizeUnknown, "the commit has no parent to compare against")
			continue
		}
		if late() {
			out.Omit(label, packet.SizeUnknown, budgetSpent)
			continue
		}
		changes, err := repo.Changes(c.parents[0], c.id)
		if err != nil {
			out.Omit(label, packet.SizeUnknown, "its first parent could not be read in this clone")
			continue
		}
		if len(changes) == 0 {
			out.Text("  It changed no path against its first parent.")
			continue
		}
		var paths []string
		for _, ch := range changes {
			paths = append(paths, ch.Path)
		}
		paths = slices.Compact(paths)
		names := strings.Join(paths, "\n")
		if len(paths) > pathsListed {
			out.Omit(label, int64(len(names)), fmt.Sprintf("%d paths, over the %d-path limit", len(paths), pathsListed))
			continue
		}
		out.Untrusted(label, []byte(names+"\n"))
	}
	return out, nil
}
