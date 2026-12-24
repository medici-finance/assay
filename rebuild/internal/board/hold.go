package board

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// The decision-gate hold: a "gate: human" brief may not reach implemented, lose its gate or leave the board
// in a change unless the ruling of a human is recorded. It compares the board on disk with the base's.

const gateSpec = "lifecycle-v1 §4.5"

// entryKind says what stands at a board path; its text completes "PATH is …".
type entryKind string

const (
	plainFile entryKind = "a plain file"
	directory entryKind = "a directory"
	symlink   entryKind = "a symbolic link"
	nested    entryKind = "a submodule or nested repository"
	strange   entryKind = "not a plain file"
	inertLink entryKind = "a symbolic link to something that is not a directory"
)

type boardEntry struct {
	path string
	kind entryKind
}

// gateRecord is all one board says of one brief number, or of a path that cannot be read ("!path").
type gateRecord struct {
	key, board, path, readme string
	status, gate, ruling     string
	issue                    int
	garbled                  bool // frontmatter present but unparseable
	hasRow, archived, active bool
	ids                      []string // permanent ids
	names                    []string // every spelling of its number
	brief                    string   // the global id it declares
	version                  uint64
	links                    []string // the ruling of each of its files
	prints                   []string // everything read, to tell an unchanged record
	ambiguous, unreadable    string

	pr    int    // the pull request that moves its row on merge
	stood string // where that row stands until then

	rows, files         int
	trees               []string
	rowNames, fileNames []string
}

func (g *gateRecord) print() string {
	slices.Sort(g.prints)
	return strings.Join(g.prints, "\n")
}

func (g *gateRecord) scope() bool { return strings.HasPrefix(g.key, "!") }

type gateBoard map[string]*gateRecord

func (b gateBoard) keys() []string {
	keys := make([]string, 0, len(b))
	for k := range b {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (b gateBoard) unreadable(p, why string) {
	if b["!"+p] == nil {
		u := p + " is " + why
		b["!"+p] = &gateRecord{key: "!" + p, board: p, path: p, gate: "human", unreadable: u, prints: []string{"unreadable " + u}}
	}
}

var (
	gateRootRe  = regexp.MustCompile(`^docs(/(streams|archive))?$`)
	gateDirRe   = regexp.MustCompile(`^docs/(streams|archive)/([^/]+)(/done)?$`)
	gateBoardRe = regexp.MustCompile(`^docs/(streams|archive)/([^/]+)/(README\.md|brief-[^/]+\.md|done/brief-[^/]+\.md)$`)
	numberRe    = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)
)

func unpadded(num string) string {
	if num = strings.TrimLeft(num, "0"); num == "" {
		return "0"
	}
	return num
}

// readGates builds a board from its paths. Active streams come first, so their rows are the ones a double is judged by.
func (v *View) readGates(entries []boardEntry, read func(string) ([]byte, error)) gateBoard {
	board, kinds := gateBoard{}, map[string]entryKind{}
	dirs := map[string][]string{}
	for _, e := range entries {
		p, kind := e.path, e.kind
		kinds[p] = kind
		if gateRootRe.MatchString(p) {
			if kind != directory {
				board.unreadable(p, string(kind)+", not a plain directory, where the board reads its streams")
			}
		} else if m := gateDirRe.FindStringSubmatch(p); m != nil {
			if briefdoc.ReservedRegisterNames[m[2]] {
				continue
			}
			if m[3] == "" && in(string(kind), string(symlink), string(nested)) {
				board.unreadable(p, string(kind)+" in place of a stream directory")
			} else if m[3] != "" && !in(string(kind), string(directory), string(plainFile), string(inertLink)) {
				board.unreadable(p, string(kind)+" in place of the stream's done/ folder")
			}
		} else if m := gateBoardRe.FindStringSubmatch(p); m != nil && !briefdoc.ReservedRegisterNames[m[2]] {
			dir := m[1] + "/" + m[2]
			dirs[dir] = append(dirs[dir], p)
		}
	}
	names := make([]string, 0, len(dirs))
	for d := range dirs {
		names = append(names, d)
	}
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(treeFirst(a, "streams/"), treeFirst(b, "streams/")) })
	for _, dir := range names {
		tree, stream, _ := strings.Cut(dir, "/")
		paths := dirs[dir]
		slices.SortFunc(paths, func(a, b string) int { return strings.Compare(doneLast(a), doneLast(b)) })
		readme := "docs/" + dir + "/README.md"
		if kinds[readme] == "" {
			readme = ""
		}
		for _, p := range paths {
			if m := numberRe.FindStringSubmatch(path.Base(p)); m != nil {
				board.addFile(v, tree, stream, m[1], p, readme, kinds[p], read)
			}
		}
		if readme != "" {
			board.addRows(tree, stream, readme, kinds[readme], read)
		}
	}
	for _, g := range board {
		g.settle()
	}
	return board
}

func treeFirst(p, first string) string {
	if strings.HasPrefix(p, first) {
		return "0" + p
	}
	return "1" + p
}

func doneLast(p string) string {
	if strings.Contains(p, "/done/") {
		return "1" + p
	}
	return "0" + p
}

func (b gateBoard) at(key, tree string) *gateRecord {
	g := b[key]
	if g == nil {
		g = &gateRecord{key: key}
		b[key] = g
	}
	addOnce(&g.trees, tree)
	return g
}

func (b gateBoard) addFile(v *View, tree, stream, num, p, readme string, kind entryKind, read func(string) ([]byte, error)) {
	var front gateFront
	unreadable := ""
	if kind != plainFile {
		unreadable = fmt.Sprintf("%s is %s", p, kind)
	} else if raw, err := read(p); err != nil {
		unreadable = fmt.Sprintf("%s could not be read (%v)", p, err)
	} else {
		front = v.gateFront(string(raw))
	}
	g := b.at(stream+"/"+unpadded(num), tree)
	addOnce(&g.names, stream+"/"+num)
	g.files++
	g.fileNames = append(g.fileNames, p)
	if unreadable != "" {
		g.prints = append(g.prints, "unreadable "+unreadable)
		if g.unreadable == "" {
			g.unreadable = unreadable
		} else if !strings.Contains(g.unreadable, unreadable) {
			g.unreadable += "; " + unreadable
		}
	} else {
		printed := front
		printed.version = 0
		g.prints = append(g.prints, fmt.Sprintf("file %s %+v", p, printed))
		if front.ruling != "" {
			g.links = append(g.links, front.ruling)
		}
	}
	if g.path == "" {
		g.path, g.gate, g.issue, g.ruling, g.brief, g.version = p, front.gate, front.issue, front.ruling, front.brief, front.version
		if g.board == "" {
			g.board = stream + "/" + num
		}
	} else if front.gate == "human" {
		g.gate = "human"
	}
	if g.readme == "" {
		g.readme = readme
	}
	g.garbled = g.garbled || front.garbled
	if front.id != "" {
		addOnce(&g.ids, front.id)
	}
}

func (b gateBoard) addRows(tree, stream, readme string, kind entryKind, read func(string) ([]byte, error)) {
	if kind != plainFile {
		b.unreadable(readme, string(kind)+", not a plain file")
		return
	}
	raw, err := read(readme)
	if err != nil {
		b.unreadable(readme, fmt.Sprintf("could not be read (%v)", err))
		return
	}
	body, whole := string(raw), false
	var rows []Brief
	if front, rest, err := briefdoc.Split(body); err == nil {
		body = rest
		if rows, err = parseBriefTable(body); err == nil {
			whole = yaml.Unmarshal([]byte(front), new(streamFront)) == nil
		}
	}
	if !whole {
		if tree == "archive" || briefdoc.RegisterDeclaration.Match(raw) {
			return
		}
		rows, _ = parseBriefTable(body)
	}
	for _, r := range rows {
		name := stream + "/" + r.Num
		g := b.at(stream+"/"+unpadded(r.Num), tree)
		addOnce(&g.names, name)
		g.rows++
		g.rowNames = append(g.rowNames, name)
		if g.readme == "" {
			g.readme = readme
		}
		if g.rows == 1 && g.status == "" {
			g.status, g.board = r.Status, name
		} else if gateRank(r.Status) < gateRank(g.status) {
			g.status = r.Status
		}
		g.hasRow, g.archived, g.active = true, g.archived || tree == "archive", g.active || tree != "archive"
		g.prints = append(g.prints, fmt.Sprintf("row %s %s status=%s", readme, r.Num, r.Status))
	}
}

// settle decides whether the records collected under one number are one brief, and one that can be read.
func (g *gateRecord) settle() {
	var why []string
	if g.rows > 1 {
		why = append(why, fmt.Sprintf("%d README rows (%s)", g.rows, strings.Join(g.rowNames, ", ")))
	}
	if g.files > 1 {
		why = append(why, fmt.Sprintf("%d brief files (%s)", g.files, strings.Join(g.fileNames, ", ")))
	}
	if len(g.trees) > 1 {
		why = append(why, "records under both docs/streams and docs/archive")
	}
	if g.ambiguous = strings.Join(why, " and "); g.ambiguous != "" {
		g.issue, g.ruling = 0, ""
	}
	if g.unreadable != "" {
		g.gate, g.issue, g.ruling = "human", 0, ""
	}
}

type gateFront struct {
	gate, id, brief, ruling string
	issue                   int
	version                 uint64
	garbled                 bool
}

func (v *View) gateFront(raw string) gateFront {
	front, _, err := briefdoc.Split(raw)
	if err != nil {
		return gateFront{}
	}
	return once(v, "gate front "+front, func() (f gateFront) {
		var data map[string]any
		if yaml.Unmarshal([]byte(front), &data) != nil {
			return gateFront{garbled: true}
		}
		text := func(key string) string {
			s, _ := data[key].(string)
			return strings.TrimSpace(s)
		}
		f = gateFront{gate: lower(text("gate")), id: text("id"), brief: text("brief"), ruling: text("ruling")}
		if n, ok := data["version"].(int); ok && n > 0 {
			f.version = uint64(n)
		} else if n, ok := data["version"].(uint64); ok {
			f.version = n
		}
		switch n := data["decision-issue"].(type) {
		case int:
			f.issue = n
		case string:
			f.issue, _ = strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(n), "#"))
		}
		f.issue = max(f.issue, 0)
		return f
	})
}

// gatesOnDisk reads the board as it stands, or as it would with one file rewritten.
func (v *View) gatesOnDisk(rewritten string, text []byte) gateBoard {
	var entries []boardEntry
	add := func(rel string, mode fs.FileMode) bool {
		kind := strange
		switch {
		case mode&fs.ModeSymlink != 0:
			if kind = symlink; gateDirRe.MatchString(rel) && v.linkIsInert(rel) {
				kind = inertLink
			}
		case mode.IsDir() && exists(v.path(rel+"/.git")):
			kind = nested
		case mode.IsDir():
			kind = directory
		case mode.IsRegular():
			kind = plainFile
		}
		entries = append(entries, boardEntry{rel, kind})
		return kind == directory
	}
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		files, _ := v.readDir(v.path(rel))
		for _, f := range files {
			sub := rel + "/" + f.Name()
			if depth == 0 && !in(f.Name(), "streams", "archive") {
				continue
			}
			if add(sub, f.Type()) && (depth < 2 || depth == 2 && f.Name() == "done") {
				walk(sub, depth+1)
			}
		}
	}
	if fi, err := os.Lstat(v.path("docs")); err == nil && add("docs", fi.Mode()) {
		walk("docs", 0)
	}
	return v.readGates(entries, func(rel string) ([]byte, error) {
		if rel == rewritten {
			return text, nil
		}
		return v.read(filepath.Join(v.root, filepath.FromSlash(rel)))
	})
}

func (v *View) gatesAt(rev string) (gateBoard, error) {
	type result struct {
		board gateBoard
		err   error
	}
	r := once(v, "gates at "+rev, func() (r result) {
		var entries []boardEntry
		for _, args := range [][]string{{"ls-tree", "-z", rev, "--", "docs"}, {"ls-tree", "-r", "-t", "-z", rev, "--", "docs/streams", "docs/archive"}} {
			out, err := v.git.run(args...)
			if err != nil {
				return result{nil, fmt.Errorf("git ls-tree %s: %w", rev, err)}
			}
			for line := range strings.SplitSeq(strings.TrimRight(out, "\x00"), "\x00") {
				meta, p, ok := strings.Cut(line, "\t")
				if !ok {
					continue
				}
				mode, _, _ := strings.Cut(meta, " ")
				kind, known := map[string]entryKind{"100644": plainFile, "100755": plainFile, "040000": directory, "120000": symlink, "160000": nested}[mode]
				if !known {
					kind = strange
				}
				if kind == symlink && gateDirRe.MatchString(p) && v.linkWasInert(rev, p) {
					kind = inertLink
				}
				entries = append(entries, boardEntry{p, kind})
			}
			if len(entries) == 0 || entries[0].kind != directory {
				break
			}
		}
		r.board = v.readGates(entries, func(p string) ([]byte, error) { return v.git.show(rev, p) })
		return r
	})
	return r.board, r.err
}

// linkTarget is where a link at p leads, "" when that is outside the repository.
func linkTarget(p, target string) string {
	t := filepath.ToSlash(target)
	if t == "" || strings.HasPrefix(t, "/") || filepath.IsAbs(target) {
		return ""
	}
	if t = path.Join(path.Dir(p), t); t == "." || t == ".." || strings.HasPrefix(t, "../") {
		return ""
	}
	return t
}

// linkIsInert is whether a link surely leads to no directory, so nothing can be read through it.
func (v *View) linkIsInert(p string) bool {
	at := v.path(p)
	if target, err := os.Readlink(at); err != nil || linkTarget(p, target) == "" {
		return false
	}
	fi, err := os.Stat(at)
	return err != nil || !fi.IsDir()
}

// linkWasInert is the same of a link in a commit.
func (v *View) linkWasInert(rev, p string) bool {
	text, err := v.git.show(rev, p)
	target := linkTarget(p, strings.TrimRight(string(text), "\n"))
	if err != nil || target == "" {
		return false
	}
	for i := range len(target) + 1 {
		if i < len(target) && target[i] != '/' {
			continue
		}
		out, err := v.git.run("ls-tree", "-z", rev, "--", target[:i])
		if err != nil {
			return false
		}
		meta, name, _ := strings.Cut(strings.TrimRight(out, "\x00"), "\t")
		mode, _, _ := strings.Cut(meta, " ")
		if name != target[:i] || in(mode, "100644", "100755") {
			return true
		} else if mode != "040000" {
			return false
		}
	}
	return false
}

func gateRank(status string) int {
	return 1 + slices.Index([]string{"implemented", "verified", "done", statusWithdrawn}, lower(strings.TrimSpace(status)))
}

// baseRank reads a withdrawn brief that comes back as starting over.
func baseRank(status, head string) int {
	if isWithdrawn(lower(strings.TrimSpace(status))) && !isWithdrawn(lower(strings.TrimSpace(head))) {
		return 0
	}
	return gateRank(status)
}

// samePairs matches each head record with the base records that are the same brief: the same number, or a renumbering
// onto a new number that one permanent id proves and nobody else claims.
func samePairs(base, head gateBoard, byID map[string][]*gateRecord) map[*gateRecord][]*gateRecord {
	same := map[*gateRecord][]*gateRecord{}
	claims := map[*gateRecord]int{}
	donors := map[*gateRecord][]*gateRecord{}
	for _, k := range head.keys() {
		h := head[k]
		if b := base[k]; b != nil {
			same[h] = append(same[h], b)
			continue
		}
		for _, id := range h.ids {
			for _, b := range byID[id] {
				if head[b.key] == nil && !slices.Contains(donors[h], b) {
					donors[h] = append(donors[h], b)
					claims[b]++
				}
			}
		}
	}
	for h, from := range donors {
		if len(from) == 1 && claims[from[0]] == 1 {
			same[h] = append(same[h], from[0])
		}
	}
	return same
}

// gateFault is a brief the change moves, ungates, drops or blurs: the ruling it records for that, or what is missing.
type gateFault struct {
	*gateRecord
	was     []*gateRecord // the same brief at the base
	where   string
	what    string
	ruled   *gateRecord // whose ruling covers it
	missing string
}

// refusal is what an offline check can say of it; "" when a ruling is recorded.
func (f gateFault) refusal() string {
	if f.missing == "" {
		return ""
	}
	subject := " is gate: human"
	if f.scope() {
		subject = " is a board path"
	}
	return fmt.Sprintf("%s: decision-gate hold (%s): %s and this change %s, but %s. %s", f.where, gateSpec, f.board+subject, f.what, f.missing,
		"This offline check looked only for a well-formed ruling link; it cannot tell who wrote the linked comment — the network pass (statusgen --decision-gate, also run by --corroborate) checks that.")
}

func judgeGates(base, head gateBoard) (faults []gateFault) {
	byID := map[string][]*gateRecord{}
	for _, k := range base.keys() {
		for _, id := range base[k].ids {
			byID[id] = append(byID[id], base[k])
		}
	}
	same, kept := samePairs(base, head, byID), map[*gateRecord]bool{}
	fault := func(g *gateRecord, was []*gateRecord, readmeFirst bool, what string) *gateFault {
		where := g.path
		if readmeFirst && g.readme != "" || where == "" {
			where = g.readme
		}
		faults = append(faults, gateFault{gateRecord: g, was: was, where: where, what: what})
		return &faults[len(faults)-1]
	}
	refuse := func(g *gateRecord, what, missing string) { fault(g, nil, false, what).missing = missing }
	for _, k := range head.keys() {
		h, b := head[k], base[k]
		wasHuman := b != nil && b.gate == "human"
		for _, id := range h.ids {
			wasHuman = wasHuman || slices.ContainsFunc(byID[id], func(g *gateRecord) bool { return g.gate == "human" })
		}
		for _, g := range same[h] {
			kept[g] = kept[g] || h.hasRow || !g.hasRow
		}
		unchanged := b != nil && b.print() == h.print()
		if h.unreadable != "" {
			kept[b] = true
			refuse(h, fmt.Sprintf("leaves a board record the hold cannot read the way the board reads it (%s), so its gate, status and ruling cannot be judged — it is refused, never taken as carrying no gate", h.unreadable), noRulingForUnreadable(h))
			if h.scope() {
				continue
			}
		}
		if h.gate != "human" && !wasHuman {
			continue
		}
		if h.unreadable == "" && h.archived && !h.active && lower(strings.TrimSpace(h.status)) != "done" && !unchanged {
			kept[b] = true
			refuse(h, fmt.Sprintf("leaves it only as a row in an archived stream index at status %q — archived work is completed work, so a brief whose decision is still owed is off the active board there", h.status), "no recorded ruling can stand for archiving a brief that is not done — keep its stream under docs/streams until the brief is done (a stream directory moves to docs/archive only when every gate: human brief in it is done), then archive it in a change of its own")
			continue
		}
		if h.ambiguous != "" && !unchanged {
			kept[b] = true
			refuse(h, fmt.Sprintf("leaves its board id resolving to more than one record (%s), so no single status move can be judged", h.ambiguous), "no recorded ruling can stand for a board id that resolves to more than one record — give each brief its own board number (and each stream its own name across docs/streams and docs/archive), then make the status move in a change of its own")
			continue
		}
		moved, from := gateMove(h, same[h])
		var what []string
		if moved {
			was := "it was not on the board at the base"
			if from != "" {
				was = fmt.Sprintf("it was %s at the base", from)
			}
			if h.pr != 0 {
				what = append(what, fmt.Sprintf("delivers it — PR #%d's body names it in a Brief: trailer, so reconcile moves its row from %s to %s when the PR merges (%s)", h.pr, h.stood, h.status, was))
			} else {
				what = append(what, fmt.Sprintf("moves it to %s (%s)", h.status, was))
			}
		}
		if wasHuman && h.gate != "human" {
			what = append(what, relabelled(h))
		}
		if len(what) > 0 {
			f := fault(h, same[h], moved && h.pr == 0, strings.Join(what, "; and "))
			f.ruled, f.missing = recordedRuling(h, same[h])
		}
	}
	for _, k := range base.keys() {
		b := base[k]
		if b.gate != "human" || kept[b] {
			continue
		}
		if b.scope() {
			refuse(b, fmt.Sprintf("is judged against a base board record the hold could not read the way the board reads it (%s), and no brief after the change stands for it, so what the change does to it cannot be judged", b.unreadable), noRulingForUnreadable(b))
			continue
		}
		why := "and it has no permanent id:"
		if len(b.ids) > 0 {
			why = "nor its permanent id: as the same brief (only a renumber onto a NEW board id, with no other claimant, keeps a brief — a permanent id: parked on a brief already on the board does not)"
		}
		what := fmt.Sprintf("drops it — no brief after the change carries its board id %s, %s", b.board, why)
		if h := head[k]; h != nil && b.hasRow && !h.hasRow {
			what = fmt.Sprintf("drops it — its README row for board id %s is gone, and a brief file left behind (at the stream root, under done/ or in the archive tree) is not a brief on the board", b.board)
		}
		f := fault(b, nil, false, what)
		f.ruled, f.missing = recordedRuling(b, nil)
	}
	return faults
}

// gateMove says whether h stands higher than any base record of the same brief did, and where that one stood.
func gateMove(h *gateRecord, was []*gateRecord) (moved bool, from string) {
	rank := gateRank(h.status)
	if rank == 0 {
		return false, ""
	}
	if len(was) == 0 {
		return true, ""
	}
	low := slices.MinFunc(was, func(a, b *gateRecord) int { return baseRank(a.status, h.status) - baseRank(b.status, h.status) })
	if from = low.status; from == "" {
		from = "not on the board"
	}
	return baseRank(low.status, h.status) < rank, from
}

func relabelled(h *gateRecord) string {
	switch {
	case h.garbled:
		return "leaves its frontmatter unparseable, so its gate: human can no longer be read"
	case h.gate == "" && h.path == "":
		return "removes its brief file, leaving no gate: human behind the row"
	case h.gate == "":
		return "deletes its gate: key (it was human)"
	}
	return fmt.Sprintf("relabels its gate from human to %q", h.gate)
}

func noRulingForUnreadable(g *gateRecord) string {
	if g.scope() {
		return "no recorded ruling can stand for a board path the hold cannot read the way the board reads it, and this hold has no in-band way to lift it: it cannot see what a symbolic link to a directory, a linked stream index, or a submodule or nested repository on the board stands for, so a change that leaves one, replaces it or removes it cannot be judged. That needs a human decision (needs-decision), not another edit. A symbolic link to a file, or to nothing, where a stream directory or done/ folder would be is not a board path and is not refused"
	}
	return "no recorded ruling can stand for a brief file the hold cannot read the way the board reads it — replace the link, submodule or unreadable file with a plain file holding the brief (the hold then reads the base's record as gate: human with no ruling), and make any status move in a change of its own"
}

// recordedRuling is the record, of the brief or of the same brief at the base, that links a ruling on its decision issue, or why none does.
func recordedRuling(g *gateRecord, was []*gateRecord) (ruled *gateRecord, missing string) {
	for _, c := range append([]*gateRecord{g}, was...) {
		if link, ok := parseRuling(c.ruling); c.ambiguous == "" && c.unreadable == "" && c.issue != 0 && ok && link.issue == c.issue {
			return c, ""
		}
	}
	link, ok := parseRuling(g.ruling)
	switch {
	case g.unreadable != "":
		missing = fmt.Sprintf("its brief file is a record the hold cannot read the way the board reads it (%s), so no recorded ruling can be read off it — replace it with a plain file first", g.unreadable)
	case g.ambiguous != "":
		missing = fmt.Sprintf("its board id resolves to more than one record (%s), so no single recorded ruling can stand for it — give each brief its own board number first", g.ambiguous)
	case g.issue == 0:
		missing = "no decision issue is recorded (frontmatter decision-issue: is absent) — no decision issue at all is a refusal, not a pass; file the brief's decision issue, record its number in decision-issue:, and record the ruling once given"
	case g.ruling == "":
		missing = fmt.Sprintf("decision issue #%d has no recorded ruling (frontmatter ruling: is absent) — once a human rules on #%d, link the ruling comment in ruling:", g.issue, g.issue)
	case !ok:
		missing = fmt.Sprintf("ruling: %q is not an issue-comment URL of the form %s", g.ruling, rulingForms)
	default:
		missing = fmt.Sprintf("ruling: links a comment on #%d, not on the recorded decision issue #%d", link.issue, g.issue)
	}
	return nil, missing
}

func decisionHold(v *View) (r report) {
	merging, why := v.delivering()
	if why != "" {
		r.prob("decision-gate hold (%s) refused (fail-closed): this lint runs on a pull_request event, but what the pull request delivers could not be read: %s. A brief its Brief: trailer names would move to implemented on merge unjudged", gateSpec, why)
		return r
	}
	if merging.undecided != "" {
		r.note("decision-gate hold (%s) and design-approval gate (spec/lifecycle-v1.md §4.4) judge no delivery for PR #%d: %s; reconcile moves no row for it either", gateSpec, merging.pr, merging.undecided)
	}
	if v.hasNoGitDir() {
		r.note("decision-gate hold (%s) did not run: .git is absent, so there is no base to judge a status move against", gateSpec)
		return r
	}
	head, base := merging.moved(v.gatesOnDisk("", nil)), v.git.mergeBase(remoteMain)
	guarded := guardedList(head)
	if base == "" {
		if guarded != "" {
			r.prob("decision-gate hold (%s) refused (fail-closed): the exact ref %s could not be resolved to a merge-base with HEAD, so %s — gate: human at implemented or later — cannot be judged against the board it merges onto, and a committed move would compare with itself and pass. Fetch the base branch into %s (actions/checkout fetch-depth: 0, or `git fetch origin main`) and re-run; a clone with no origin remote cannot pass this check", gateSpec, remoteMain, guarded, remoteMain)
		} else {
			r.note("decision-gate hold (%s) did not run: %s", gateSpec, "origin/main could not be resolved, so a gate: human brief's status move cannot be judged against its base; "+
				"no gate: human brief is at implemented or later, so there is nothing to refuse. If this is CI, fetch origin/main before the lint step")
		}
		return r
	}
	was, err := v.gatesAt(base)
	if err != nil && guarded != "" {
		r.prob("decision-gate hold (%s) refused (fail-closed): the board at the base %s could not be read (%v), so %s — gate: human at implemented or later — cannot be judged against it", gateSpec, base, err, guarded)
	} else if err != nil {
		r.note("decision-gate hold (%s) could not check: the board at the base %s could not be read (%v); no gate: human brief is at implemented or later, so there is nothing to refuse", gateSpec, base, err)
	} else {
		for _, f := range judgeGates(was, head) {
			if why := f.refusal(); why != "" {
				r.P = append(r.P, why)
			}
		}
	}
	return r
}

// guardedList names the gate: human briefs at implemented or later; "" when there are none.
func guardedList(board gateBoard) string {
	const show = 5
	var names []string
	for _, k := range board.keys() {
		if g := board[k]; g.gate == "human" && gateRank(g.status) >= 1 {
			names = append(names, g.board)
		}
	}
	switch n := len(names); {
	case n == 0:
		return ""
	case n == 1:
		return "brief " + names[0]
	case n > show:
		return fmt.Sprintf("%d briefs (%s and %d more)", n, strings.Join(names[:show], ", "), n-show)
	default:
		return fmt.Sprintf("%d briefs (%s)", n, strings.Join(names, ", "))
	}
}
