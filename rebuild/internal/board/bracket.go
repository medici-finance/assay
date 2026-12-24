package board

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// A run inside a sealed container writes its table, then lines that say what it ran on; the host closes the span with a
// bracket line that carries the table's digest.

const (
	imageLine       = "Container-Image: "
	treeLine        = "Tree-Digest: "
	trackingLine    = "Tracking-Tree-Digest: "
	modulesLine     = "Module-Cache: "
	bracketLine     = "Admission-Bracket: "
	sandboxUnshare  = "unshare"
	sandboxNetns    = "container-netns"
	witnessTable    = "| # | Command | Result | Output | Date | Runner |\n|---|---------|--------|--------|------|--------|"
	failFirstTable  = "| # | Command | Result | Output | Date | Runner | Base |\n|---|---------|--------|--------|------|--------|------|"
	notSha256Digest = "is not a sha256:<64 hex> digest"
)

var (
	prefixedSumRe  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	bracketSumRe   = regexp.MustCompile(`(?:^|\s)witness=(\S+)`)
	bracketRe      = regexp.MustCompile(`^Admission-Bracket: run=(\S+) source=(\S+) tree=(\S+) witness=(\S+) opened=(\S+) closed=(\S+) before=receipt after=check-verifier$`)
	forHumanMarkRe = regexp.MustCompile(`\(on-behalf-of human:[^\s()]+\)`)
	blanksRe       = regexp.MustCompile(`[ \t]+`)
	sandboxCellRe  = regexp.MustCompile(`\bsandbox=(` + sandboxUnshare + `|` + sandboxNetns + `)\b`)
)

// sandbox is the isolation a witness row says it ran under, "" for none.
func (w *witness) sandbox() string {
	if w == nil {
		return ""
	}
	head, _, _ := strings.Cut(w.cells[2], " — ")
	if m := sandboxCellRe.FindStringSubmatch(head); m != nil {
		return m[1]
	}
	return ""
}

func isWitnessHead(l string) bool {
	return slices.ContainsFunc([]string{witnessTable, failFirstTable}, func(table string) bool {
		head, _, _ := strings.Cut(table, "\n")
		return strings.TrimSpace(l) == head
	})
}

// labelled are the values of a span's lines that open with a label.
func labelled(span []string, label string) (vals []string) {
	for _, l := range span {
		if val, ok := strings.CutPrefix(strings.TrimSpace(l), strings.TrimSpace(label)); ok {
			vals = append(vals, strings.TrimSpace(val))
		}
	}
	return vals
}

func attestedLines(span []string) (lines []string) {
	for _, l := range span {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, attestationLead+" ") {
			lines = append(lines, l)
		}
	}
	return lines
}

// spanSum is the digest of the lines from the nearest witness table above pos, which starts at head; -1 when there is none.
// Blank lines, trailing space and the on-behalf-of mark do not count.
func spanSum(lines []string, pos int) (sum string, head int) {
	for head = pos - 1; head >= 0 && !isWitnessHead(lines[head]); head-- {
	}
	if head < 0 {
		return "", -1
	}
	col := slices.IndexFunc(briefdoc.SplitRowEscaped(lines[head]), func(c string) bool { return strings.TrimSpace(c) == "Runner" })
	var kept []string
	for i, l := range lines[head:pos] {
		if l = strings.TrimRight(l, " \t\r\v\f"); l == "" {
			continue
		}
		if i > 0 && isTableRow(l) {
			l = plainRunner(l, col)
		}
		kept = append(kept, l)
	}
	return "sha256:" + hexSum(strings.Join(kept, "\n")), head
}

// plainRunner rewrites one cell of a row without the on-behalf-of mark, single-spaced.
func plainRunner(row string, col int) string {
	var pipes []int
	for i := 0; i < len(row); i++ {
		if strings.HasPrefix(row[i:], `\|`) {
			i++
		} else if row[i] == '|' {
			pipes = append(pipes, i)
		}
	}
	if col < 0 || len(pipes) < col+2 {
		return row
	}
	cell := forHumanMarkRe.ReplaceAllString(row[pipes[col]+1:pipes[col+1]], "")
	return row[:pipes[col]+1] + " " + strings.TrimSpace(blanksRe.ReplaceAllString(cell, " ")) + " " + row[pipes[col+1]:]
}

// bracket is one closing line and what became of its span.
type bracket struct {
	at, head int // line numbers from 0; head is -1 without a table
	recorded string
	sum      string
	verdict  string // match, mismatch, no-table or shared
	why      string // the digest is right, but the span's own lines do not support it
	counts   [4]int // trees, images, attestations, tracking trees
	tracking bool
}

func (b bracket) String() string {
	head, sum, counts := "none", "none", "none"
	if b.head >= 0 {
		head, sum = fmt.Sprintf("L%d", b.head+1), b.sum
		counts = fmt.Sprintf("tree-digest:%d,container-image:%d,attestation:%d", b.counts[0], b.counts[1], b.counts[2])
	}
	if b.tracking {
		counts += fmt.Sprintf(",tracking-tree-digest:%d", b.counts[3])
	}
	return fmt.Sprintf("bracket=L%d header=%s witness=%s recorded=%s verdict=%s span-lines=%s", b.at+1, head, sum, b.recorded, b.verdict, counts)
}

func readBrackets(text string) (all []bracket) {
	lines := strings.Split(text, "\n")
	uses := map[int]int{}
	for i, l := range lines {
		if !strings.HasPrefix(strings.TrimSpace(l), strings.TrimSpace(bracketLine)) {
			continue
		}
		b := bracket{at: i, recorded: "none", verdict: "no-table"}
		if m := bracketSumRe.FindStringSubmatch(l); m != nil {
			b.recorded = m[1]
		}
		if b.sum, b.head = spanSum(lines, i); b.head >= 0 {
			span := lines[b.head:i]
			attested := attestedLines(span)
			b.counts = [4]int{len(labelled(span, treeLine)), len(labelled(span, imageLine)), len(attested), len(labelled(span, trackingLine))}
			b.tracking = b.counts[3] > 0 || slices.ContainsFunc(attested, func(l string) bool { a, ok := parseAttestation(l); return ok && a.crosses() })
			if b.verdict = "mismatch"; b.sum == b.recorded {
				if b.why = spanFault(span, l); b.why == "" {
					b.verdict = "match"
				}
			}
			uses[b.head]++
		}
		all = append(all, b)
	}
	for i, b := range all {
		if b.head >= 0 && uses[b.head] > 1 {
			all[i].verdict = "shared"
		}
	}
	return all
}

// unbracketed are the container rows (their line numbers) that no bracket's span takes in.
func unbracketed(text string, brackets []bracket) (rows []int) {
	for i, l := range strings.Split(text, "\n") {
		if isTableRow(l) && !isWitnessHead(l) &&
			(EvidenceRow{Text: l}).witness().sandbox() == sandboxNetns &&
			!slices.ContainsFunc(brackets, func(b bracket) bool { return b.head >= 0 && b.head <= i && i < b.at }) {
			rows = append(rows, i+1)
		}
	}
	return rows
}

func oneRun(span []string) (tree, attested, fault string) {
	trees, images, lines := labelled(span, treeLine), labelled(span, imageLine), attestedLines(span)
	if len(trees) != 1 || len(images) != 1 || len(lines) != 1 {
		return "", "", fmt.Sprintf("the span holds %d %s, %d %s and %d attestation lines, not one of each", len(trees), strings.TrimSpace(treeLine), len(images), strings.TrimSpace(imageLine), len(lines))
	}
	return trees[0], lines[0], ""
}

// spanFault is why a span's own lines do not bear out its bracket.
func spanFault(span []string, line string) string {
	tree, attested, fault := oneRun(span)
	if fault != "" {
		return fault
	}
	notSum := func(label, val string) string {
		if prefixedSumRe.MatchString(val) {
			return ""
		}
		return fmt.Sprintf("its own span's %s %s %s", strings.TrimSpace(label), val, notSha256Digest)
	}
	if fault = notSum(treeLine, tree); fault == "" {
		fault = notSum(imageLine, labelled(span, imageLine)[0])
	}
	if fault != "" {
		return fault
	}
	if caches := labelled(span, modulesLine); len(caches) > 1 {
		return fmt.Sprintf("its own span holds %d %s lines, not at most one", len(caches), strings.TrimSpace(modulesLine))
	} else if len(caches) == 1 && notSum(modulesLine, caches[0]) != "" {
		return notSum(modulesLine, caches[0])
	}
	b := bracketRe.FindStringSubmatch(strings.TrimSpace(line))
	if b == nil {
		return "the bracket line is not the form the close step writes (run= source= tree= witness= opened= closed= before=receipt after=check-verifier)"
	}
	if b[3] != tree {
		return fmt.Sprintf("the bracket's tree=%s is not its own span's %s %s", b[3], strings.TrimSpace(treeLine), tree)
	}
	a, ok := parseAttestation(attested)
	if !ok {
		return "its own span's attestation line is not the version-1 or version-2 form a container run records"
	}
	if b[1] != a.run || b[2] != a.source {
		return fmt.Sprintf("the bracket's run=%s source=%s are not its own span's attestation run=%s source=%s", b[1], b[2], a.run, a.source)
	}
	tracking := labelled(span, trackingLine)
	switch {
	case a.crosses() && len(tracking) != 1:
		return fmt.Sprintf("its own span holds %d %s lines; a version-2 span holds exactly one", len(tracking), strings.TrimSpace(trackingLine))
	case !a.crosses() && len(tracking) != 0:
		return fmt.Sprintf("its own span holds %d %s lines under a version-1 attestation, which records none", len(tracking), strings.TrimSpace(trackingLine))
	case len(tracking) == 1 && notSum(trackingLine, tracking[0]) != "":
		return notSum(trackingLine, tracking[0])
	}
	var at [2]time.Time
	for i, name := range []string{"opened", "closed"} {
		var err error
		if at[i], err = utcTime(b[5+i]); err != nil {
			return fmt.Sprintf("the bracket's %s=%s %v", name, b[5+i], err)
		}
	}
	if !at[1].After(at[0]) {
		return fmt.Sprintf("the bracket's opened=%s is not before its closed=%s", b[5], b[6])
	}
	return ""
}

func utcTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil || t.UTC().Format(time.RFC3339) != s {
		return time.Time{}, fmt.Errorf("is not a UTC RFC 3339 time")
	}
	return t, nil
}

const (
	controlsMark     = verificationTable + " adoption-v2"
	controlProofLine = "Control-Proof-v2: "
	observationLine  = "Kubernetes-Observation: "
	npmCacheLine     = "Npm-Cache: "
	npmStagingLine   = "Npm-Staging: "
)

// containerRun is what a run in a container wrote: its table and the lines after it.
type containerRun struct {
	lines                                        []string
	attested, brief, tree, modules, trackingTree string
	rows                                         []string // under its own header, the last first
}

func readContainerRun(text string) (r containerRun, err error) {
	no := func(format string, a ...any) (containerRun, error) { return containerRun{}, fmt.Errorf(format, a...) }
	if strings.Contains(text, "\r") {
		return no("the witness contains carriage returns; a container run writes LF lines")
	}
	body, whole := strings.CutSuffix(text, "\n")
	if !whole {
		return no("the witness does not end with a newline")
	}
	lines := strings.Split(body, "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, strings.TrimSpace(observationLine)) {
			return no("the container witness already carries a host Kubernetes observation")
		}
		if strings.HasPrefix(l, strings.TrimSpace(bracketLine)) {
			return no("this witness already carries an %sline", bracketLine)
		}
	}
	n := len(lines)
	at := n - 2
	// back takes the line above when it carries the label, whose value must then be a digest.
	back := func(label string) (sum string, there bool, err error) {
		if at < 0 || !strings.HasPrefix(lines[at], label) {
			return "", false, nil
		}
		line := lines[at]
		if sum = strings.TrimPrefix(line, label); !prefixedSumRe.MatchString(sum) {
			err = fmt.Errorf("malformed %q", line)
		}
		at--
		return sum, true, err
	}
	if r.modules, _, err = back(modulesLine); err != nil {
		return containerRun{}, err
	}
	_, hasImage, imageErr := back(imageLine)
	if !hasImage {
		at--
	}
	if r.trackingTree, _, err = back(trackingLine); err != nil {
		return containerRun{}, err
	}
	last := at
	tree, hasTree, treeErr := back(treeLine)
	if last < 1 || !hasTree || !hasImage || !strings.HasPrefix(lines[n-1], attestationLead+" ") {
		return no("the witness does not end with the %s, %sand attestation lines a container run records", strings.TrimSpace(treeLine), imageLine)
	}
	if treeErr != nil {
		return containerRun{}, treeErr
	}
	if imageErr != nil {
		return containerRun{}, imageErr
	}
	a, ok := parseAttestation(lines[n-1])
	if !ok {
		return no("the witness's attestation line is not the version-1 or version-2 form a container run records: %q", lines[n-1])
	}
	_, head := spanSum(lines, n)
	if head >= 0 {
		if _, _, fault := oneRun(lines[head:n]); fault != "" {
			return no("the span that ends at the append position is not bound to one run: %s", fault)
		}
	}
	if at >= 0 && strings.HasPrefix(lines[at], controlProofLine) {
		if !strings.HasPrefix(lines[0], controlsMark) {
			return no("orphan controls proof")
		}
		at--
	}
	sealed, own := 0, false
	for ; at >= 0 && strings.HasPrefix(lines[at], "|"); at-- {
		if own = isWitnessHead(lines[at]); own {
			break
		}
		r.rows = append(r.rows, lines[at])
		if (EvidenceRow{Text: lines[at]}).witness().sandbox() == sandboxNetns {
			sealed++
		}
	}
	switch {
	case sealed == 0:
		return no("no witness row with sandbox=%s sits directly above the %sline", sandboxNetns, treeLine)
	case !own && head < 0:
		return no("no witness table header lies above the append position, so the bracket would have no span")
	case !own:
		return no("the container rows above the %sline carry no witness table header of their own, so the bracket's span would start at another table", treeLine)
	}
	r.lines, r.attested, r.brief, r.tree = lines, lines[n-1], a.brief, tree
	return r, nil
}
