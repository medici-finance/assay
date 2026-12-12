package main

// ruleverify.go — a Verify row that holds a brief to a register rule
// (brief-v1 §4.4, registers-v1 §7.3).
//
// A Verify row whose Expect cell is `holds rule <DR-id>/<rule-id>` asks
// verifyrun to judge the brief against one rule of the DECISIONS register.
// Its Command cell is the rule reference itself, as one code span: verifyrun
// never runs that cell. It resolves the reference against the register AT A
// STATED COMMIT on the trunk branch, never against the tree under test, and
// then does exactly one of these:
//
//   - refuses the rule, running nothing, when the register cannot be read, the
//     reference names no one rule, the rule or its record is lint-red, the rule
//     sits in a supersedes cycle, a later rule supersedes it, or the rule's text
//     has changed in place on the trunk branch since it landed;
//   - records a `judged: prose` rule as needing the verifier's judgement, which
//     is never a pass;
//   - runs a `check:` rule's Go test, the one form a check may name, with an
//     argv verifyrun builds itself. No shell, and no record text, chooses the
//     command, its directory or its environment.
//
// Every outcome is witnessed with the register commit and the resolved rule
// (its reference, its check or `judged=prose`, and a digest of its statement),
// so a verdict re-derives from the brief's Verify table and the register at
// that commit. Record text itself never reaches the witness.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/evaluation"
	"golang.org/x/text/unicode/norm"
)

// ruleTrunkRef is the trunk branch the register commit must sit on. A rule
// is read only from trunk history, never from the change under test.
const ruleTrunkRef = "refs/remotes/origin/main"

var (
	// holdsRuleRe is the one Expect form that cites a rule: `holds rule `
	// then the reference, optionally as one code span, and nothing else.
	holdsRuleRe = regexp.MustCompile("^holds rule (?:`([^`\\s]+)`|([^`\\s]+))$")
	// ruleCheckRe is the one form a rule's `check:` may take: a Go test,
	// `<pkg/path>:<TestName>`. The package path is relative to the repository
	// root; each segment starts with a letter, digit or underscore, so no
	// segment is empty, `.`, `..`, hidden or an option. The test name is a Go
	// test function name, so `-run ^<name>$` matches it and nothing else.
	ruleCheckRe = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_.-]*(?:/[A-Za-z0-9_][A-Za-z0-9_.-]*)*):(Test(?:[A-Z0-9_][A-Za-z0-9_]*)?)$`)
	// registerCommitRe is the --register-commit value: a full commit id.
	registerCommitRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// ruleCheckMax bounds a check's length; a longer one is refused.
const ruleCheckMax = 200

// ruleHistoryMax bounds the distinct trunk versions of the register directory
// the append-only check reads. A register changed more often than this is
// could-not-check.
const ruleHistoryMax = 2000

// ruleHistoryBatch is how many trunk commits' register trees one object read
// fetches.
const ruleHistoryBatch = 256

// supersededShowMax is the most current rules a superseded refusal names.
const supersededShowMax = 4

// holdsRuleExpect reads a Verify row's Expect cell. cites is true when the
// cell tries to cite a rule; ref is the reference when it is in the one
// accepted form, else "".
func holdsRuleExpect(expect string) (ref string, cites bool) {
	e := strings.TrimSpace(expect)
	if m := holdsRuleRe.FindStringSubmatch(e); m != nil {
		if m[1] != "" {
			return m[1], true
		}
		return m[2], true
	}
	return "", holdsRuleMention(e)
}

// holdsRuleMention reports whether an Expect tries to cite a rule in any
// spelling a reader would take for `holds rule`: any case; any space,
// punctuation or markup between the words (a no-break space, a hyphen, an
// underscore, emphasis or a code span); an invisible format character
// (zero-width space or joiner, soft hyphen, bidi mark) or a combining mark
// anywhere; a compatibility form (fullwidth, mathematical or circled
// letters); an accented letter; and a character from the fixed table
// holdsRuleConfusable (a letter of another script, a digit or a symbol drawn
// like one of the letters of `holds rule`). Such a cell that is not exactly
// the grammar is refused, so a lookalike never runs as an ordinary row.
//
// The cell is read two ways, and a mention in either counts. In the first,
// each letter is normalised (NFKD) and folded through the table, and every
// other character as written is a separator except an invisible or combining
// mark, which is dropped; on the letters of `holds rule`, which NFKD and the
// table leave alone, this is the reading the earlier plain match made, so
// normalising never narrows it. In the second, the whole cell is normalised
// and folded, so a digit or symbol drawn like a letter (`h0lds`) reads as
// that letter. A digit or symbol can stand for a letter or between the words
// (`holds5rule`), so neither reading alone covers both.
//
// In either reading the words are `holds` then `rule` or `rules`. Where a
// character was dropped as invisible, `holds rule` anywhere in the letters
// counts, the space optional, since the dropped character may have joined a
// word to its neighbour (`x` U+200B `holds rule`, or an enclosing mark where
// the earlier plain match read a separator). Where the second reading
// turned a digit or symbol into a letter, one word of `holds`, any one
// letter, then `rule` or `rules` counts (`h0lds5rule`). Plain `holdsrule`,
// with neither, is not a citation.
func holdsRuleMention(expect string) bool {
	return holdsRuleRead(expect, false) || holdsRuleRead(expect, true)
}

var (
	// holdsRuleHiddenRe is the mention in a reading that dropped an
	// invisible character: anywhere in the letters, the space optional.
	holdsRuleHiddenRe = regexp.MustCompile(`holds ?rule`)
	// holdsRuleSoftRe is the mention in a reading that turned a digit or
	// symbol into a letter: one word, with one letter between the two.
	holdsRuleSoftRe = regexp.MustCompile(`^holds.rules?$`)
)

// holdsRuleRead reports whether one reading of expect names `holds rule`:
// with whole set, the whole cell normalised and folded; otherwise only its
// letters.
func holdsRuleRead(expect string, whole bool) bool {
	var b strings.Builder
	hidden, softened := false, false
	// emit writes one character of the reading and reports whether it
	// wrote a letter. A normalised character is folded through the table.
	emit := func(r rune, normalised bool) bool {
		if unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me) {
			hidden = true
			return false
		}
		if c, ok := holdsRuleConfusable[r]; normalised && ok {
			r = c
		}
		if !unicode.IsLetter(r) {
			b.WriteByte(' ')
			return false
		}
		b.WriteRune(unicode.ToLower(r))
		return true
	}
	for _, r := range expect {
		letter := unicode.IsLetter(r)
		if !whole && !letter {
			emit(r, false)
			continue
		}
		// NFKD splits an accented letter into its base and a combining
		// mark and takes a compatibility form (fullwidth, mathematical,
		// circled) to the character it is drawn from.
		wrote := false
		for _, d := range norm.NFKD.String(string(r)) {
			if emit(d, true) {
				wrote = true
			}
		}
		if wrote && !letter {
			softened = true
		}
	}
	words := strings.Fields(b.String())
	for i, w := range words {
		switch {
		case w == "holds" && i+1 < len(words) && (words[i+1] == "rule" || words[i+1] == "rules"):
			return true
		case softened && holdsRuleSoftRe.MatchString(w):
			return true
		}
	}
	return hidden && holdsRuleHiddenRe.MatchString(strings.Join(words, " "))
}

// holdsRuleConfusable maps a character drawn like a letter of `holds rule`
// (h o l d s r u e) to that letter: Cyrillic, Greek and Armenian lookalikes,
// and the digits and symbols read as o, l and s.
var holdsRuleConfusable = map[rune]rune{
	'0': 'o', '\u043e': 'o', '\u041e': 'o', '\u03bf': 'o', '\u039f': 'o', '\u0585': 'o', '\u0555': 'o',
	'1': 'l', 'I': 'l', '|': 'l', '\u04cf': 'l', '\u04c0': 'l', '\u01c0': 'l', '\u0399': 'l', '\u0406': 'l',
	'5': 's', '$': 's', '\u0455': 's', '\u0405': 's',
	'\u04bb': 'h', '\u04ba': 'h', '\u041d': 'h', '\u0397': 'h', '\u0570': 'h',
	'\u0501': 'd', '\u0500': 'd',
	'\u0433': 'r',
	'\u03c5': 'u', '\u057d': 'u', '\u1d1c': 'u',
	'\u0435': 'e', '\u0415': 'e', '\u0395': 'e', '\u04bd': 'e',
}

// parseRuleCheck splits a rule's `check:` into its package path and test name.
// ok is false for any other form.
func parseRuleCheck(check string) (pkg, test string, ok bool) {
	if len(check) > ruleCheckMax {
		return "", "", false
	}
	m := ruleCheckRe.FindStringSubmatch(check)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// ruleRegister is the DECISIONS register as it stood at one trunk commit,
// with everything a citation needs computed once: the index, the cycles, the
// superseded-by edges and which records are lint-red.
type ruleRegister struct {
	repo   string // the repository the register is read from
	commit string // the register commit, 40 hex
	trunk  string // the trunk tip, 40 hex
	// err, when set, makes every citation could-not-check. It is fixed text
	// and never record text.
	err          string
	ix           decisionRuleIndex
	cycles       map[string]*ruleCycle
	supersededBy map[string][]string
	redRecords   map[string]int // record file → its PROBLEM count
	// edits caches the append-only check per reference.
	edits map[string]string
	// history is the register directory's record files at each trunk
	// first-parent version, newest first, as keys of versions; it is read
	// once, on the first citation that needs it.
	history     [][]string
	versions    map[string]historyRecord
	historyRead bool
	historyErr  string
	// firstParents is the trunk tip's first-parent line, newest first.
	firstParents []string
}

// ruleWitness is what one citation resolved to, for the witness and the
// console.
type ruleWitness struct {
	state     string // statePass / stateFail / stateCouldNotRun
	exit      int
	output    []byte
	note      string
	tokens    string // the Result-cell tokens; "" when no register was read
	statement string // console only, never written into the row
	sandbox   string
}

// loadRuleRegister reads the register at commit (a 40-hex id, or "" for the
// trunk tip) from the repository at repo. It never fails: an unreadable
// register is a register whose every citation is could-not-check. Every git
// read goes through coverageRepo's typed reads.
func loadRuleRegister(repo, commit string) *ruleRegister {
	reg := &ruleRegister{repo: repo, edits: map[string]string{}}
	git := coverageRepo{root: repo}
	trunk, ok := git.ResolveCommit(ruleTrunkRef)
	if !ok || !registerCommitRe.MatchString(trunk) {
		reg.err = "the trunk ref " + ruleTrunkRef + " does not resolve here, so no register commit can be checked"
		return reg
	}
	reg.trunk = trunk
	if commit == "" {
		commit = trunk
	}
	if !registerCommitRe.MatchString(commit) {
		reg.err = "the register commit is not a 40-hex commit id"
		return reg
	}
	// The trunk's first-parent line is read once: it places the register
	// commit, and it is the history the section 3.1 check walks.
	fps, ok := git.FirstParents(trunk)
	if !ok {
		reg.err = "the first-parent history of " + ruleTrunkRef + " cannot be read"
		return reg
	}
	reg.firstParents = fps
	// A commit trunk landed, never one reached only through a merge's second
	// parent: a side branch's commit was never the register on trunk.
	if !containsString(fps, commit) {
		reg.err = "the register commit " + commit + " is not on the first-parent line of " + ruleTrunkRef + "; a rule is read only from trunk history"
		return reg
	}
	reg.commit = commit
	entries, why := registerEntriesAt(git, commit)
	if why != "" {
		reg.err = why
		return reg
	}
	reg.ix = buildDecisionRuleIndex(entries)
	reg.cycles = reg.ix.supersedesCycles()
	reg.supersededBy = map[string][]string{}
	for _, ref := range sortedRuleRefs(reg.ix) {
		for _, old := range reg.ix.supersedesSucc(ref) {
			reg.supersededBy[old] = append(reg.supersededBy[old], ref)
		}
	}
	reg.redRecords = map[string]int{}
	label := func(e decisionEntry) string { return "\x00" + e.File + "\x00" }
	for _, p := range decisionEntriesProblems(entries, label) {
		if !strings.HasPrefix(p, "\x00") {
			reg.err = "the register at " + commit + " has a PROBLEM that names no record"
			return reg
		}
		file, _, _ := strings.Cut(p[1:], "\x00")
		reg.redRecords[file]++
	}
	return reg
}

// sortedRuleRefs is every indexed reference, in order.
func sortedRuleRefs(ix decisionRuleIndex) []string {
	refs := make([]string, 0, len(ix.rules))
	for ref := range ix.rules {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return refs
}

// registerDirPath is the register's directory in a commit's tree.
const registerDirPath = "docs/streams/" + decisionsDirName

// registerListing reads one version of the register directory, a tree object,
// into its record files' names and blob ids. A record that is not a regular
// file makes the version unreadable. why is fixed text.
func registerListing(o evaluation.CatObject, oidLen int) (names, oids []string, why string) {
	if o.Type != "tree" {
		return nil, nil, "the register path is not a directory"
	}
	ents, ok := parseRawTree(o.Content, oidLen)
	if !ok {
		return nil, nil, "the register listing is not readable"
	}
	for _, e := range ents {
		if e.mode == "40000" || !decisionRecordName(e.name) {
			continue
		}
		if e.mode != "100644" && e.mode != "100755" {
			return nil, nil, "a record of the register is not a regular file"
		}
		names = append(names, e.name)
		oids = append(oids, e.oid)
	}
	return names, oids, ""
}

// registerEntriesAt reads every record of the register at commit. An absent
// decisions directory is an empty register. A record that is a symlink or
// does not parse makes the whole register unreadable, as parseDecisionsDir's
// error does for the working tree. why is fixed text.
func registerEntriesAt(git coverageRepo, commit string) ([]decisionEntry, string) {
	spec := commit + ":" + registerDirPath
	trees, ok := git.CatObjects([]string{spec})
	if !ok {
		return nil, "the register at " + commit + " cannot be listed"
	}
	dir, found := trees[spec]
	if !found {
		return nil, ""
	}
	names, specs, why := registerListing(dir, len(commit)/2)
	if why != "" {
		return nil, why + " at " + commit
	}
	objs, ok := git.CatObjects(specs)
	if !ok {
		return nil, "the register's records at " + commit + " cannot be read"
	}
	entries := make([]decisionEntry, 0, len(specs))
	for i, s := range specs {
		o, found := objs[s]
		if !found || o.Type != "blob" {
			return nil, "a record of the register at " + commit + " cannot be read"
		}
		e, err := parseDecisionRecord(names[i], o.Content)
		if err != nil {
			return nil, "a record of the register at " + commit + " does not parse"
		}
		entries = append(entries, e)
	}
	sortDecisionEntries(entries)
	return entries, ""
}

// ruleTokens are a citation's Result-cell tokens: the register commit, the
// reference, the check (or `judged=prose`) and a digest of the statement.
// Every value is grammar-checked or a digest, so no record text is written.
func ruleTokens(commit, ref string, r decisionRule) string {
	t := "register=" + commit + " rule=" + ref
	switch {
	case r.Judged != nil:
		t += " judged=" + ruleJudgedProse
	case r.Check != nil:
		if _, _, ok := parseRuleCheck(strings.TrimSpace(*r.Check)); ok {
			t += " check=" + strings.TrimSpace(*r.Check)
		} else {
			t += " check=refused"
		}
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(r.Statement)))
	return t + " statement=sha256:" + hex.EncodeToString(sum[:])[:12]
}

// refuse is a citation that ran nothing.
func refuseRule(tokens, note string) ruleWitness {
	return ruleWitness{state: stateCouldNotRun, exit: -1, tokens: tokens, note: note}
}

// admit resolves a cited reference. It returns the rule when the rule may be
// run or judged, else the refusal witness.
func (reg *ruleRegister) admit(ref string) (registeredRule, *ruleWitness) {
	if reg == nil {
		w := refuseRule("", "holds rule: could-not-check: no register was read for this run")
		return registeredRule{}, &w
	}
	if reg.err != "" {
		w := refuseRule("", "holds rule: could-not-check: "+reg.err)
		return registeredRule{}, &w
	}
	base := "register=" + reg.commit
	rr, st := reg.ix.resolve(ref)
	switch st {
	case ruleRefResolved:
	case ruleRefMalformed:
		w := refuseRule(base, "holds rule: the cited reference is not of the form "+ruleRefGrammar+"; nothing ran")
		return registeredRule{}, &w
	case ruleRefUnknownRecord:
		w := refuseRule(base+" rule="+ref, "holds rule: "+ref+" names no record in the register at this commit; nothing ran")
		return registeredRule{}, &w
	case ruleRefUnknownRule:
		w := refuseRule(base+" rule="+ref, "holds rule: "+ref+" names a record with no rule of that id at this commit; nothing ran")
		return registeredRule{}, &w
	default:
		w := refuseRule(base+" rule="+ref, "holds rule: more than one rule answers to "+ref+" at this commit; nothing ran")
		return registeredRule{}, &w
	}
	tokens := ruleTokens(reg.commit, ref, rr.Rule)
	// A cycle is checked first: the lint also flags it, but a rule on a cycle
	// is could-not-check (no rule in it is the later one), not merely red.
	if c := reg.cycles[ref]; c != nil {
		w := refuseRule(tokens, fmt.Sprintf("holds rule: could-not-check: %s is in a supersedes cycle among %d rules, so no rule in it is the later one; nothing ran", ref, c.size))
		return registeredRule{}, &w
	}
	if n := reg.redRecords[rr.File]; n > 0 {
		w := refuseRule(tokens, fmt.Sprintf("holds rule: record %s is lint-red at this commit (%d PROBLEM(s); run `statusgen --lint`); its rules are not run; nothing ran", rr.Record, n))
		return registeredRule{}, &w
	}
	if len(rr.Rule.shape) > 0 || rr.Rule.shapeMore > 0 || rr.Rule.notMapping {
		w := refuseRule(tokens, "holds rule: "+ref+" has a shape problem at this commit; nothing ran")
		return registeredRule{}, &w
	}
	if len(reg.supersededBy[ref]) > 0 {
		current, cyclic := reg.currentRules(ref)
		if cyclic {
			w := refuseRule(tokens, "holds rule: could-not-check: "+ref+" is superseded through a supersedes cycle; nothing ran")
			return registeredRule{}, &w
		}
		shown := current
		more := ""
		if len(shown) > supersededShowMax {
			more = fmt.Sprintf(" and %d more", len(shown)-supersededShowMax)
			shown = shown[:supersededShowMax]
		}
		w := refuseRule(tokens, "holds rule: "+ref+" is superseded; cite the rule in force instead: "+strings.Join(shown, ", ")+more+"; nothing ran")
		return registeredRule{}, &w
	}
	if why := reg.editedInPlace(rr, ref); why != "" {
		w := refuseRule(tokens, "holds rule: "+why+"; nothing ran")
		return registeredRule{}, &w
	}
	return rr, nil
}

// currentRules walks the superseded-by edges from ref to the rules that
// nothing supersedes: the rules in force in its place. cyclic is true when the
// walk reaches a rule on a supersedes cycle.
func (reg *ruleRegister) currentRules(ref string) (current []string, cyclic bool) {
	seen := map[string]bool{ref: true}
	queue := []string{ref}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		if reg.cycles[v] != nil {
			return nil, true
		}
		next := reg.supersededBy[v]
		if len(next) == 0 && v != ref {
			current = append(current, v)
		}
		for _, w := range next {
			if !seen[w] {
				seen[w] = true
				queue = append(queue, w)
			}
		}
	}
	sort.Strings(current)
	return current, false
}

// ruleFingerprint is the part of a rule a brief is held to.
func ruleFingerprint(r decisionRule) string {
	check, judged := "\x00", "\x00"
	if r.Check != nil {
		check = strings.TrimSpace(*r.Check)
	}
	if r.Judged != nil {
		judged = strings.TrimSpace(*r.Judged)
	}
	return strconv.Quote(r.ID) + " " + strconv.Quote(strings.TrimSpace(r.Statement)) + " " +
		strconv.Quote(check) + " " + strconv.Quote(judged) + " " + strconv.Quote(strings.Join(r.Supersedes, "\x00"))
}

// editedInPlace is the registers-v1 §3.1 append-only check for one cited
// rule. It reads every version of the rule's record on the trunk branch's
// first-parent line, up to the trunk tip, and refuses the rule when any
// version that carries it states it differently from the register commit, or
// when the rule was dropped from the record after it landed. The witness
// commit alone would not show an edit made after it, or one made before it
// that a delivered brief was judged against. "" means the rule is unchanged.
func (reg *ruleRegister) editedInPlace(rr registeredRule, ref string) string {
	if why, done := reg.edits[ref]; done {
		return why
	}
	why := reg.ruleHistory(rr, ref)
	reg.edits[ref] = why
	return why
}

func (reg *ruleRegister) ruleHistory(rr registeredRule, ref string) string {
	if why := reg.readHistory(); why != "" {
		return why
	}
	want := ruleFingerprint(rr.Rule)
	// Versions run newest first. seenRule records that a newer version carried
	// the rule, so a version without it between two that carry it is a rule
	// removed and put back. The record is found by its id in every version,
	// never by its file name: a record moved to another file is the same
	// record, and a rule changed in the move is an edit in place.
	seenRule, gap := false, false
	for _, v := range reg.history {
		var carried *decisionRule
		holders := 0
		for _, f := range v {
			rec := reg.versions[f]
			if rec.bad {
				return "could-not-check: a trunk version of the register holds a record that does not parse, so the history of " + ref + " cannot be read"
			}
			if rec.id != rr.Record {
				continue
			}
			if holders++; holders > 1 {
				return "could-not-check: a trunk version of the register holds " + rr.Record + " in more than one file, so the history of " + ref + " cannot be read"
			}
			for i := range rec.rules {
				if rec.rules[i].ID == rr.Rule.ID {
					if carried != nil {
						return "could-not-check: a trunk version of " + rr.Record + " repeats the rule id"
					}
					carried = &rec.rules[i]
				}
			}
		}
		switch {
		case carried == nil && !seenRule:
			// The rule was dropped after the register commit (or is not yet
			// on trunk, which the first-parent check has ruled out).
			return ref + " has been removed from its record on " + ruleTrunkRef + " since the register commit"
		case carried == nil:
			gap = true
		case gap:
			return ref + " was removed from its record and put back on " + ruleTrunkRef
		case ruleFingerprint(*carried) != want:
			return ref + " has been edited in place on " + ruleTrunkRef + " since it landed (registers-v1 §3.1); a changed rule arrives in a new record that supersedes it"
		default:
			seenRule = true
		}
	}
	if !seenRule {
		return "could-not-check: " + ref + " was not found in the register's trunk history"
	}
	return ""
}

// historyRecord is one record file's content as some trunk version held it.
type historyRecord struct {
	id    string
	rules []decisionRule
	bad   bool // does not parse
}

// readHistory reads every version of the register directory on the trunk's
// first-parent line, up to the trunk tip, once per register load: one
// rev-list, one batch read of the directory trees and one batch read of the
// distinct record blobs, each parsed once. "" means the history is loaded.
func (reg *ruleRegister) readHistory() string {
	if reg.historyRead {
		return reg.historyErr
	}
	reg.historyRead = true
	reg.historyErr = reg.loadHistory()
	return reg.historyErr
}

func (reg *ruleRegister) loadHistory() string {
	const cnc = "could-not-check: "
	git := coverageRepo{root: reg.repo}
	if shallow, ok := git.IsShallow(); !ok || shallow {
		return cnc + "the repository's history is shallow or unreadable, so the register cannot be checked for an in-place edit"
	}
	// One version per change of the register directory along the first-parent
	// line, newest first: a commit whose directory tree is the previous one's
	// adds nothing. The trees are read in batches, so the whole trunk history
	// is never held at once; each distinct tree is listed once.
	oidLen := len(reg.trunk) / 2
	listed := map[string][]string{}
	reg.versions = map[string]historyRecord{}
	var blobs, names []string
	prev, started := "", false
	for at := 0; at < len(reg.firstParents); at += ruleHistoryBatch {
		batch := reg.firstParents[at:min(at+ruleHistoryBatch, len(reg.firstParents))]
		specs := make([]string, len(batch))
		for i, c := range batch {
			specs[i] = c + ":" + registerDirPath
		}
		trees, ok := git.CatObjects(specs)
		if !ok {
			return cnc + "the register's trunk versions cannot be read"
		}
		for _, spec := range specs {
			o, found := trees[spec]
			key := "" // no register directory at this version
			if found {
				key = o.OID
			}
			if started && key == prev {
				continue
			}
			prev, started = key, true
			if !found {
				reg.history = append(reg.history, nil)
				continue
			}
			files, seen := listed[key]
			if !seen {
				if len(listed) >= ruleHistoryMax {
					return cnc + "the register has more trunk versions than verifyrun reads"
				}
				n, oids, why := registerListing(o, oidLen)
				if why != "" {
					return cnc + "at a trunk version, " + why
				}
				for i, oid := range oids {
					if _, have := reg.versions[oid]; !have {
						reg.versions[oid] = historyRecord{}
						blobs = append(blobs, oid)
						names = append(names, n[i])
					}
				}
				files = oids
				listed[key] = files
			}
			reg.history = append(reg.history, files)
		}
	}
	objs, ok := git.CatObjects(blobs)
	if !ok {
		return cnc + "the register's trunk records cannot be read"
	}
	for i, oid := range blobs {
		o, found := objs[oid]
		if !found || o.Type != "blob" {
			reg.versions[oid] = historyRecord{bad: true}
			continue
		}
		e, err := parseDecisionRecord(names[i], o.Content)
		if err != nil {
			reg.versions[oid] = historyRecord{bad: true}
			continue
		}
		reg.versions[oid] = historyRecord{id: e.ID, rules: e.Rules.items}
	}
	return ""
}

// rawTreeEntry is one entry of a git tree object.
type rawTreeEntry struct{ mode, name, oid string }

// parseRawTree reads a git tree object's raw bytes: entries of
// "<mode> <name>\x00<oid bytes>". ok is false on any malformed entry.
func parseRawTree(b []byte, oidLen int) ([]rawTreeEntry, bool) {
	var out []rawTreeEntry
	for len(b) > 0 {
		sp := bytes.IndexByte(b, ' ')
		if sp <= 0 {
			return nil, false
		}
		nul := bytes.IndexByte(b[sp+1:], 0)
		if nul <= 0 {
			return nil, false
		}
		end := sp + 1 + nul + 1 + oidLen
		if end > len(b) {
			return nil, false
		}
		out = append(out, rawTreeEntry{
			mode: string(b[:sp]),
			name: string(b[sp+1 : sp+1+nul]),
			oid:  hex.EncodeToString(b[sp+1+nul+1 : end]),
		})
		b = b[end:]
	}
	return out, true
}

// runRuleRow is one `holds rule` Verify row. It never runs the row's own
// Command cell, which must be the cited reference itself.
func runRuleRow(plan shellPlan, sandbox, refused, root string, r verifyRow, timeout time.Duration) ruleWitness {
	ref, _ := holdsRuleExpect(r.Expect)
	if ref == "" {
		return refuseRule("", "holds rule: the Expect cell is not exactly `holds rule "+ruleRefGrammar+"`; nothing ran")
	}
	if strings.TrimSpace(r.Command) != ref {
		return refuseRule("", "holds rule: the Command cell must be the cited reference itself, as one code span; verifyrun runs the rule's check, never the cell; nothing ran")
	}
	rr, refusal := plan.rules.admit(ref)
	if refusal != nil {
		return *refusal
	}
	tokens := ruleTokens(plan.rules.commit, ref, rr.Rule)
	statement := strings.TrimSpace(rr.Rule.Statement)
	if rr.Rule.Judged != nil {
		w := refuseRule(tokens, "holds rule: judged: prose — this rule needs the verifier's judgement against its statement; verifyrun ran nothing and records no verdict")
		w.statement = statement
		return w
	}
	check := ""
	if rr.Rule.Check != nil {
		check = strings.TrimSpace(*rr.Rule.Check)
	}
	pkg, test, ok := parseRuleCheck(check)
	if !ok {
		w := refuseRule(tokens, "holds rule: the rule's check: is not a Go test of the form <pkg/path>:<TestName>, the one form verifyrun runs; nothing ran")
		w.statement = statement
		return w
	}
	w := runRuleCheck(plan, sandbox, refused, root, r.Class, pkg, test, timeout)
	w.tokens, w.statement = tokens, statement
	return w
}

// ruleCheckDir finds the package directory and its module for a check, under
// root. Every path component from root down must be a real directory, never a
// symlink, and the module is the nearest go.mod at or above the package that
// is still inside root.
func ruleCheckDir(root, pkg string) (modDir, rel string, err error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	dir := rootAbs
	for _, seg := range strings.Split(pkg, "/") {
		dir = filepath.Join(dir, seg)
		fi, err := os.Lstat(dir)
		if err != nil {
			return "", "", errors.New("the check's package directory does not exist in the tree")
		}
		if fi.Mode()&fs.ModeSymlink != 0 || !fi.IsDir() {
			return "", "", errors.New("the check's package path is not a plain directory in the tree")
		}
	}
	for d := dir; ; d = filepath.Dir(d) {
		if fi, err := os.Lstat(filepath.Join(d, "go.mod")); err == nil && fi.Mode().IsRegular() {
			rel, err := filepath.Rel(d, dir)
			if err != nil {
				return "", "", err
			}
			return d, rel, nil
		}
		if d == rootAbs {
			break
		}
	}
	return "", "", errors.New("no go.mod at or above the check's package inside the tree")
}

// testEvent is the part of a `go test -json` event the verdict reads.
type testEvent struct {
	Action string
	Test   string
}

// runRuleCheck runs one Go test. The argv is fixed but for the package
// directory and the test name, both already in the check grammar; no shell
// runs. A check:ci row runs under the network-off wrapper, as its own command
// would.
func runRuleCheck(plan shellPlan, sandbox, refused, root, class, pkg, test string, timeout time.Duration) ruleWitness {
	notRun := func(note string) ruleWitness { return refuseRule("", note) }
	if why := plan.interruption(); why != "" {
		return notRun(why + " before this row started — it was not run")
	}
	var wrapper []string
	rowSandbox := ""
	switch {
	case refused != "":
		w := notRun(refused)
		w.sandbox = sandbox
		return w
	case sandbox == sandboxContainerNetns:
		rowSandbox = sandbox
	case class == classCheckCI:
		wr, ok, why := networkOffWrapperFn()
		if !ok {
			return notRun("check:ci hermetic execution requires a network-off sandbox, unavailable on this host: " + why)
		}
		wrapper, rowSandbox = wr, sandboxUnshare
	}
	modDir, rel, err := ruleCheckDir(root, pkg)
	if err != nil {
		w := notRun("holds rule: " + err.Error() + "; nothing ran")
		w.sandbox = rowSandbox
		return w
	}
	target := "."
	if rel != "." {
		target = "./" + filepath.ToSlash(rel)
	}
	argv := append(append([]string{}, wrapper...), "go", "test", "-json", "-count=1", "-run", "^"+test+"$", target)
	if plan.rowScratch != "" {
		dir, vars, err := admittedRowDirs(plan.rowScratch, plan.rowRoster)
		if err != nil {
			w := notRun("could-not-check: cannot make the row's own HOME: " + err.Error())
			w.sandbox = rowSandbox
			return w
		}
		defer removeRowScratch(dir)
		plan.env = withRowVars(plan.rowEnv(), vars...)
		plan.rowDir = dir
	}
	ctx, cancel := context.WithTimeout(plan.rowParent(), timeout)
	defer cancel()
	out, runErr := runRowCmd(ctx, newRowCmd(ctx, modDir, argv, plan, rowShellSh))
	res := classifyRowRun(plan, ctx, timeout, false, out, runErr)
	if len(wrapper) > 0 {
		res = classifyNetnsRefusal(res)
	}
	w := ruleWitness{exit: res.exit, output: res.output, sandbox: rowSandbox}
	if res.couldNotRun {
		w.state, w.note = stateCouldNotRun, res.reason
		return w
	}
	w.state, w.note = ruleTestVerdict(res.exit, res.output, test)
	return w
}

// ruleTestVerdict reads a `go test -json` run of one test. The test's own
// pass or fail event decides, and only with the matching exit: a test that
// did not run (missing, skipped, a build failure) is could-not-run, never a
// pass. Output the test prints is an "output" event, so it cannot forge a
// pass or fail event.
func ruleTestVerdict(exit int, output []byte, test string) (state, note string) {
	passed, failed, skipped := false, false, false
	sc := bufio.NewScanner(bytes.NewReader(output))
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev testEvent
		if json.Unmarshal(line, &ev) != nil || ev.Test != test {
			continue
		}
		switch ev.Action {
		case "pass":
			passed = true
		case "fail":
			failed = true
		case "skip":
			skipped = true
		}
	}
	switch {
	case exit == 0 && passed && !failed && !skipped:
		return statePass, ""
	case exit != 0 && failed:
		return stateFail, "holds rule: the rule's check " + test + " failed"
	case skipped:
		return stateCouldNotRun, "holds rule: the rule's check " + test + " skipped, so it produced no verdict"
	case exit == 0:
		return stateCouldNotRun, "holds rule: the rule's check " + test + " did not run (no such test in the package), so it produced no verdict"
	}
	return stateCouldNotRun, fmt.Sprintf("holds rule: the check's package did not build or the test did not report (exit %d), so it produced no verdict", exit)
}

// rowsCiteRules reports whether any row's Expect cites a rule, so a run
// whose rows cite none reads no register.
func rowsCiteRules(rows []verifyRow) bool {
	for _, r := range rows {
		if _, cites := holdsRuleExpect(r.Expect); cites {
			return true
		}
	}
	return false
}

// rederiveRuleWitnesses is verifyrun --check's re-derivation of every passing
// `holds rule` row. It reads the register again at the commit the row's
// latest witness records (on the trunk's first-parent line, as a run requires)
// and resolves the cited rule there; the witness must carry that rule's check
// and statement digest exactly as a run at that commit would write them. A
// pass that does not re-derive, including one whose register cannot be read
// here, becomes could-not-run. It never turns any other state into a pass.
func rederiveRuleWitnesses(repo, verify, evidence string, findings []checkFinding) {
	rows := map[string]string{}
	for _, r := range briefVerifyRows(verify) {
		rows[r.ID] = r.Expect
	}
	witnesses := parseEvidenceRows(evidence)
	registers := map[string]*ruleRegister{}
	for i := range findings {
		f := &findings[i]
		if f.State != statePass {
			continue
		}
		ref, cites := holdsRuleExpect(rows[f.ID])
		if !cites {
			continue
		}
		var latest string
		for _, er := range witnesses[f.ID] {
			if isWitnessRow(er.Text) {
				latest = er.Text
			}
		}
		if why := rederiveRuleWitness(repo, ref, latest, registers); why != "" {
			f.State = stateCouldNotRun
			f.Detail = "holds rule: " + why + ", so the pass of " + ref + " is not re-derived"
		}
	}
}

// rederiveRuleWitness re-derives one pass witness; "" means it holds.
func rederiveRuleWitness(repo, ref, witnessRow string, registers map[string]*ruleRegister) string {
	cells := witnessCells(witnessRow)
	if ref == "" || cells == nil {
		return "the witness cannot be read"
	}
	got := map[string]bool{}
	commit := ""
	for _, t := range strings.Fields(cells[witnessCellResult]) {
		got[t] = true
		if c, ok := strings.CutPrefix(t, "register="); ok {
			if commit != "" && commit != c {
				return "the witness records more than one register commit"
			}
			commit = c
		}
	}
	if !registerCommitRe.MatchString(commit) {
		return "the witness records no register commit"
	}
	reg, done := registers[commit]
	if !done {
		reg = loadRuleRegister(repo, commit)
		registers[commit] = reg
	}
	if reg.err != "" {
		return "could-not-check: " + reg.err
	}
	rr, st := reg.ix.resolve(ref)
	if st != ruleRefResolved {
		return "the register at " + commit + " does not resolve the rule"
	}
	for _, t := range strings.Fields(ruleTokens(commit, ref, rr.Rule)) {
		if !got[t] {
			return "the register at " + commit + " gives " + t + " but the witness does not record it"
		}
	}
	return ""
}

// ruleWitnessCredit is the --check audit of a `holds rule` row's pass
// witness: it must record the register commit, the cited reference and a
// check. A pass with no resolved rule in it is not a pass of the rule.
func ruleWitnessCredit(expect, witnessRow string) (ok bool, why string) {
	ref, cites := holdsRuleExpect(expect)
	if !cites {
		return true, ""
	}
	cells := witnessCells(witnessRow)
	if ref == "" || cells == nil {
		return false, "holds rule: the row's Expect is not exactly `holds rule " + ruleRefGrammar + "`"
	}
	f := strings.Fields(cells[witnessCellResult])
	hasRegister, hasRule, hasCheck := false, false, false
	for _, t := range f {
		switch {
		case strings.HasPrefix(t, "register=") && registerCommitRe.MatchString(strings.TrimPrefix(t, "register=")):
			hasRegister = true
		case t == "rule="+ref:
			hasRule = true
		case strings.HasPrefix(t, "check="):
			_, _, hasCheck = parseRuleCheck(strings.TrimPrefix(t, "check="))
		}
	}
	if !hasRegister || !hasRule || !hasCheck {
		return false, "holds rule: the pass witness does not record the register commit, the cited rule and its check, so it is not a pass of " + ref
	}
	return true, ""
}
