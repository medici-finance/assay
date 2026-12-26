package main

// Protected-table closure uses immutable Git snapshots, never an exemption
// inferred from a witness's prose. These reads authenticate object contents and
// ancestry, not a forge identity. The existing verifier-attribution and admission
// checks remain the authority for who produced the Evidence.
import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

const stateAuthorAdded = "author-added"

type protectedPlan struct {
	Delivery, DeliveryParent string // authenticated ordinary delivery and first parent
	Controls                 string // independently qualified head, distinct from any historical original
	Prospective              string // reviewed adoption merge, never the original table
	Verify                   string
	Evidence                 string // only the selected current run; earlier records remain on disk
	Added                    []checkFinding
	Original                 string            // authenticated immutable acceptance-definition revision
	Revisions                map[string]string // approved per-row amendments; omitted rows retain Original
	Changes                  string            // derived changed-column receipt; never approval input
}

func closureSatisfied(f checkFinding) bool {
	return f.State == statePass || f.State == stateAuthorAdded
}

// normalizedProtectedEvidence identifies a comment-removed marker-scan view.
// Comment removal is not idempotent. Selected-run auditing must preserve the
// full record's classification through closureRunWitnesses, not a raw string.
type normalizedProtectedEvidence string

func normalizeProtectedEvidence(raw string) normalizedProtectedEvidence {
	stripped, _ := stripRowComments(raw)
	return normalizedProtectedEvidence(stripped)
}

type protectedMarker struct {
	text    string
	literal bool
}

// protectedMarkers is the single scan for both classification and validation.
// Its typed input distinguishes raw Evidence from the already-normalized run.
func protectedMarkers(text normalizedProtectedEvidence) []protectedMarker {
	return protectedMarkersNamed(text, "Verification-Table:")
}

func protectedMarkersNamed(text normalizedProtectedEvidence, prefix string) []protectedMarker {
	rawLines := strings.Split(string(text), "\n")
	var markers []protectedMarker
	for i, line := range strings.Split(stripCode(string(text)), "\n") {
		if strings.HasPrefix(line, prefix) {
			markers = append(markers, protectedMarker{strings.TrimSpace(line), line == rawLines[i]})
		}
	}
	return markers
}

func hasProtectedTableMarker(evidence string) bool {
	text := normalizeProtectedEvidence(evidence)
	return len(protectedMarkers(text)) > 0 || len(protectedMarkersNamed(text, "Acceptance-Transition:")) > 0 ||
		len(protectedMarkersNamed(text, rebaselinePrefix)) > 0
}

// protectedSelectsRun reports whether the protected audit of evidence reads
// its witnesses from the latest strict PASS run alone (flipLatestPass's Run)
// rather than from the full record: it does whenever the Evidence records a
// verdict. protectedAcceptanceFor selects its run on this, and rule 3c's
// witness gate (heldCreditedAbove) reads the same answer, so the two cannot
// drift apart (#5541).
func protectedSelectsRun(evidence string) bool {
	return len(flipVerdictTokens(strings.Split(string(normalizeProtectedEvidence(evidence)), "\n"))) > 0
}

// closureRunWitnesses owns the full-record/selected-run boundary. Protected
// records retain full history for the canonical audit to select its current run.
// Ordinary records audit only normalizedRun. If that canonical audit would newly
// interpret the selected string as protected, the record is ambiguous: refuse,
// never grant an exemption or return full ordinary history to fill missing rows.
func closureRunWitnesses(verify, full, normalizedRun string, paths ...string) ([]checkFinding, string) {
	if hasProtectedTableMarker(full) {
		return closureWitnesses(verify, full, paths...)
	}
	if hasProtectedTableMarker(normalizedRun) {
		return nil, "protected table: selected run changes marker classification; record literal current provenance and re-run the audit"
	}
	return closureWitnesses(verify, normalizedRun, paths...)
}

// runSelection names the run a protected audit reads its witnesses from.
// selectPassRun is every closure, flip and lint reader: the latest strict
// PASS run (flipLatestPass). selectLatestRun is the `verifyrun --check` audit
// alone: the latest run whatever its verdict (latestAuditRun, #9248). An
// audit reports a run; only a PASS run is ever credited. noRunAudit is the
// zero value the transition and re-baseline readers take when no run is
// audited (an execution proposal).
type runSelection int

const (
	noRunAudit runSelection = iota
	selectPassRun
	selectLatestRun
)

// pick reads the run sel names out of evidence.
func (sel runSelection) pick(evidence string) (flipPass, error) {
	if sel == selectLatestRun {
		return latestAuditRun(evidence)
	}
	return flipLatestPass(evidence)
}

// protectedAcceptance returns only owed original rows plus explicit uncredited
// supplemental dispositions. Without a live marker, the ordinary table is owed
// in full. A quoted example, hash or author-added label grants no exemption.
func protectedAcceptance(verify, evidence string, paths ...string) (protectedPlan, string) {
	return protectedAcceptanceFor(verify, evidence, "", paths...)
}

// proposal is a coordinate-only execution request, never an approval or witness.
func protectedAcceptanceFor(verify, evidence, proposal string, paths ...string) (protectedPlan, string) {
	return selectPassRun.protectedAcceptance(verify, evidence, proposal, paths...)
}

// protectedAcceptance is protectedAcceptanceFor reading the run sel names.
func (sel runSelection) protectedAcceptance(verify, evidence, proposal string, paths ...string) (protectedPlan, string) {
	audit := sel
	if proposal != "" {
		audit = noRunAudit
	}
	fullEvidence := evidence
	if proposal != "" {
		evidence = proposal
	}
	text := normalizeProtectedEvidence(evidence)
	markers := protectedMarkers(text)
	coordinator := len(paths) == 1 && adoptIsCoordinator(paths[0])
	if len(markers) == 0 {
		if coordinator && (strings.Contains(verify, adoptControl) || strings.Contains(evidence, "VERIFY: PASS")) {
			return protectedPlan{}, "protected table: coordinator requires its reviewed adoption"
		}
		if proposal != "" || len(protectedMarkersNamed(text, "Acceptance-Transition:")) > 0 {
			return protectedPlan{}, "protected table: acceptance transition requires immutable delivery provenance"
		}
		// A re-baseline never stands alone: without coordinates it would be a
		// path to credit the unmarked current table (#8881).
		if len(protectedMarkersNamed(text, rebaselinePrefix)) > 0 {
			return protectedPlan{}, "protected table: a Re-Baseline line requires immutable delivery provenance"
		}
		return protectedPlan{Verify: verify, Evidence: evidence}, ""
	}
	// Selected-run callers preserve record classification through closureRunWitnesses.
	// Select its strict current run here; earlier markers establish protected
	// context but cannot supply missing current provenance or witnesses.
	if proposal == "" && protectedSelectsRun(evidence) {
		p, err := sel.pick(evidence)
		if err != nil {
			return protectedPlan{}, "protected table: " + err.Error()
		}
		evidence = p.Run
		// The selector normalized the complete Evidence once before slicing
		// this run. Scan that view directly, without another comment removal.
		markers = protectedMarkers(normalizedProtectedEvidence(p.Run))
	}
	if len(markers) == 0 {
		return protectedPlan{}, "protected table: the current run has no Verification-Table marker"
	}
	if len(markers) != 1 {
		return protectedPlan{}, "protected table: multiple Verification-Table markers in the current run"
	}
	if !markers[0].literal {
		return protectedPlan{}, "protected table: Verification-Table must be literal live text, without code spans"
	}
	marker := markers[0].text
	if strings.HasPrefix(marker, adoptMarker) || strings.HasPrefix(marker, controlsMarker) {
		if len(paths) != 1 || strings.Contains(evidence, "Acceptance-Transition:") || proposal == "" && !protectedSelectsRun(fullEvidence) {
			return protectedPlan{}, "protected table: adoption requires a single applicable run"
		}
		if strings.HasPrefix(marker, controlsMarker) {
			return controlsPlan(paths[0], verify, fullEvidence, evidence, marker, proposal == "")
		}
		return adoptionPlan(paths[0], verify, fullEvidence, evidence, marker, proposal == "")
	}
	if coordinator && (strings.Contains(verify, adoptControl) || strings.Contains(fullEvidence, adoptMarker) || strings.Contains(fullEvidence, controlsMarker)) {
		return protectedPlan{}, "protected table: cannot substitute ordinary provenance for coordinator adoption"
	}
	fields := strings.Fields(marker)
	if len(fields) != 4 || !strings.HasPrefix(fields[1], "delivery=") || !strings.HasPrefix(fields[2], "base=") || !strings.HasPrefix(fields[3], "original=") {
		return protectedPlan{}, "protected table: expected Verification-Table: delivery=<full-sha> base=<full-sha> original=<full-sha>"
	}
	delivery, base, original := strings.TrimPrefix(fields[1], "delivery="), strings.TrimPrefix(fields[2], "base="), strings.TrimPrefix(fields[3], "original=")
	if !isObjectID(delivery) || !isObjectID(base) || !isObjectID(original) || len(paths) != 1 || paths[0] == "" {
		return protectedPlan{}, "protected table: full object ids and the brief's repository path are required"
	}
	// Chain grammar is checked before even deliveryCoordinates reads Git.
	if _, why := transitionLinks(evidence); why != "" {
		return protectedPlan{}, why
	}
	dir, file := filepath.Dir(paths[0]), filepath.Base(paths[0])
	refuse := func(err any) (protectedPlan, string) { return protectedPlan{}, fmt.Sprint("protected table: ", err) }
	// Reuse the qualified source-provenance primitive. This authenticates the
	// delivery and baseline snapshots, not whether a witness applies to code:
	// that remains the independent content comparison in witnessTreeApplies.
	parents, why := deliveryCoordinates(dir, delivery, base, original)
	if why != "" {
		return refuse(why)
	}
	read := func(rev string) (string, error) {
		b, err := memoBlobAt(dir, rev, file, func() ([]byte, error) {
			return historyGit(dir, "show", "--end-of-options", rev+":./"+file).Output()
		})
		if err != nil {
			return "", err
		}
		body := strings.ReplaceAll(string(b), "\r\n", "\n")
		if first, _, _ := strings.Cut(body, "\n"); strings.TrimSpace(first) == "---" {
			if _, content, err := splitFrontmatter(body); err == nil {
				body = content
			}
		}
		section := extractSectionByPrefix(body, "Verify")
		if why := unterminatedCommentIn(section, ""); why != "" {
			return "", fmt.Errorf("%s", why)
		}
		if len(verifyUnplacedRows(section)) != 0 {
			return "", fmt.Errorf("unplaced Verify rows")
		}
		seen := map[string]bool{}
		for _, row := range briefVerifyRows(section) {
			if seen[row.ID] {
				return "", fmt.Errorf("duplicate Verify row %s", row.ID)
			}
			seen[row.ID] = true
		}
		return section, nil
	}
	baseline, err := read(base)
	if err != nil {
		return refuse("cannot read original baseline: " + err.Error())
	}
	if len(parents) == 2 {
		mainTable, err := read(parents[0])
		if err != nil || !reflect.DeepEqual(briefVerifyRows(mainTable), briefVerifyRows(baseline)) {
			return refuse("pre-delivery main acceptance differs from the divergence baseline; independent re-derivation is required")
		}
	}
	old, err := read(original)
	if err != nil {
		return refuse("cannot read original table: " + err.Error())
	}
	delivered, err := read(delivery)
	if err != nil {
		return refuse("cannot read delivered table: " + err.Error())
	}
	if !reflect.DeepEqual(briefVerifyRows(old), briefVerifyRows(baseline)) {
		return refuse("original table differs from pre-delivery baseline; independent re-derivation is required")
	}
	// A re-baselined delivery (#8881) moves the owed table to the editing
	// commit's table; a later transition chain starts from that commit.
	accepted, chainFrom := original, delivery
	versionAt := acceptanceVersions(paths[0], delivery, read)
	if mark, present, why := rebaselineLine(evidence); why != "" {
		return protectedPlan{}, why
	} else if present {
		owed, why := rebaselineAdopt(paths[0], verify, fullEvidence, evidence, delivery, base, original, mark, strings.Contains(evidence, "Acceptance-Transition:"), audit, read, versionAt)
		if why != "" {
			return protectedPlan{}, why
		}
		baseline, delivered, accepted, chainFrom = owed, owed, mark.commit, mark.commit
	}
	var revisions map[string]string
	var changes string
	if strings.Contains(evidence, "Acceptance-Transition:") {
		var why string
		originalVerify := baseline
		baseline, revisions, why = acceptanceTransition(paths[0], verify, fullEvidence, evidence, chainFrom, base, original, baseline, delivered, audit, read, versionAt)
		if why != "" {
			if strings.HasPrefix(why, "acceptance transition: link ") {
				return protectedPlan{}, why
			}
			return refuse(why)
		}
		changes = acceptanceChanges(originalVerify, baseline, revisions)
		if delivery == journalDelivery && journalTable(verify) {
			changes += ",8=Env"
			if changes != journalChanges {
				return refuse("incomplete journal Env transition")
			}
		}
		delivered = verify
	}
	if strings.TrimSpace(verify) != strings.TrimSpace(delivered) {
		return refuse("current Verify section differs from immutable delivery")
	}
	originals := briefVerifyRows(baseline)
	if len(originals) == 0 {
		return refuse("original table has no acceptance rows")
	}
	current := map[string]verifyRow{}
	for _, row := range briefVerifyRows(delivered) {
		current[row.ID] = row
	}
	for _, row := range originals {
		if got, ok := current[row.ID]; !ok || got.Class != row.Class {
			return refuse("original row " + row.ID + " was removed, renumbered or had its class changed; restore its original acceptance contract")
		}
		delete(current, row.ID)
	}
	rows := parseEvidenceRows(evidence)
	for _, row := range originals {
		var latest string
		for _, er := range rows[row.ID] {
			if isWitnessRow(er.Text) {
				latest = er.Text
			}
		}
		cells := witnessCells(latest)
		if len(cells) > 0 && strings.HasPrefix(strings.TrimSpace(cells[witnessCellResult]), stateAuthorAdded) {
			return refuse("original row " + row.ID + " cannot be reported author-added")
		}
		// Even when a delivered Expect was edited, the original process exit
		// remains owed. Output assertions retain the ordinary witness contract:
		// the committed verifier record and its output hash need independent review.
		if len(cells) > 0 && witnessStateOf(latest) == statePass {
			spec := parseExpect(row.Expect)
			if spec.invalid {
				return refuse("original row " + row.ID + " names a number too large to read (an exit code or a count floor), so the row cannot be decided and a pass witness cannot be credited")
			}
			if spec.exitUndecided() {
				return refuse("original row " + row.ID + " names its exit only in prose, so its owed exit is undecided and a pass witness cannot be credited")
			}
			exit := witnessResultRe.FindStringSubmatch(cells[witnessCellResult])
			if len(exit) != 2 || exit[1] != fmt.Sprint(spec.exitCode) {
				return refuse("original row " + row.ID + " witness exit contradicts the original Expect")
			}
		}
	}
	var added []checkFinding
	for _, row := range briefVerifyRows(delivered) {
		if _, supplemental := current[row.ID]; !supplemental {
			continue
		}
		var latest string
		for _, er := range rows[row.ID] {
			if isWitnessRow(er.Text) {
				latest = er.Text
			}
		}
		cells := witnessCells(latest)
		if proposal == "" && (len(cells) == 0 || normalizeCommandText(witnessCommandOf(latest)) != normalizeCommandText(row.Command) || witnessStateOf(latest) != "" || !strings.HasPrefix(strings.TrimSpace(cells[witnessCellResult]), "author-added;") || !strings.HasSuffix(strings.TrimSpace(cells[witnessCellResult]), "no acceptance credit")) {
			return refuse("row " + row.ID + " requires its latest matching witness to say author-added; no acceptance credit")
		}
		if proposal == "" && delivery == journalDelivery && changes == journalChanges && strings.TrimSpace(cells[witnessCellResult]) != journalGrantResult {
			return refuse("runtime grants require a separate successful witness Job execution without acceptance credit")
		}
		added = append(added, checkFinding{row.ID, stateAuthorAdded, "supplemental row; no acceptance credit (immutable original table preserved)"})
	}
	return protectedPlan{Delivery: delivery, DeliveryParent: parents[0], Verify: baseline, Evidence: evidence, Added: added, Original: accepted, Revisions: revisions, Changes: changes}, ""
}

// acceptanceRecordKind classifies a verifyrun --acceptance-record descriptor.
// One Verification-Table line is a protected record (#4499): it names the
// immutable delivery coordinates and nothing else, so which rows are original
// and which are supplemental is derived from git at those coordinates, never
// read from the record. That line plus one legacy Acceptance-Transition line
// or ordered chain lines is a transition. Any other shape, including a line that would
// carry a verifier-supplied row list, is refused.
func acceptanceRecordKind(descriptor string) (transition bool, why string) {
	lines := strings.Split(descriptor, "\n")
	// Trailing Evidence-Repair lines (#6616) follow a transition, never stand alone.
	repaired := len(lines)
	for repaired > 2 && strings.HasPrefix(lines[repaired-1], "Evidence-Repair:") {
		repaired--
	}
	if repaired < len(lines) {
		if _, why := evidenceRepairs(strings.Join(lines[repaired:], "\n")); why != "" {
			return false, "statusgen verifyrun: --acceptance-record: " + why
		}
		lines = lines[:repaired]
	}
	// A Re-Baseline line (#8881) sits directly after the Verification-Table
	// line, optionally followed by ordered chain lines. It always needs the
	// forge, so it classifies as a transition.
	if len(lines) > 1 && strings.HasPrefix(lines[0], "Verification-Table:") && strings.HasPrefix(lines[1], rebaselinePrefix) {
		if _, _, why := rebaselineLine(lines[1]); why != "" {
			return false, "statusgen verifyrun: --acceptance-record: " + why
		}
		if len(lines) == 2 {
			return true, ""
		}
		links, why := transitionLinks(strings.Join(lines[2:], "\n"))
		if why != "" {
			return false, "statusgen verifyrun: --acceptance-record: " + why
		}
		if len(links) > 0 && len(links) == len(lines)-2 {
			return true, ""
		}
		return false, "statusgen verifyrun: --acceptance-record: a Re-Baseline line may be followed only by ordered chain lines and then Evidence-Repair lines"
	}
	if len(lines) > 1 && strings.HasPrefix(lines[0], "Verification-Table:") {
		links, why := transitionLinks(strings.Join(lines[1:], "\n"))
		if why != "" {
			return false, "statusgen verifyrun: --acceptance-record: " + why
		}
		if len(links) > 0 && len(links) == len(lines)-1 {
			return true, ""
		}
	}
	switch {
	case strings.HasPrefix(lines[0], controlsMarker):
		if _, err := parseControls(descriptor); err != nil {
			return false, err.Error()
		}
		return true, ""
	case strings.HasPrefix(lines[0], "Verification-Table: adoption-"):
		if _, err := parseAdoption(descriptor); err != nil {
			return false, err.Error()
		}
		return true, ""
	case len(lines) == 1 && strings.HasPrefix(lines[0], "Verification-Table:"):
		return false, ""
	case len(lines) == 2 && strings.HasPrefix(lines[0], "Verification-Table:") && strings.HasPrefix(lines[1], "Acceptance-Transition:"):
		return true, ""
	}
	return false, "statusgen verifyrun: --acceptance-record must hold one Verification-Table line, optionally followed by one Re-Baseline line, one Acceptance-Transition line or ordered chain lines, and then Evidence-Repair lines, and nothing else"
}

// originalDefinitionDrift refuses a protected record whose original rows were
// redefined at delivery. Without a transition the closure audits an original
// row against its pre-delivery definition, so a row whose command, Expect or
// class changed at delivery would be credited on a command nobody delivered.
// Such a change is an acceptance transition, with its own approval, and stays
// on that route.
func originalDefinitionDrift(baseline, delivered string) string {
	current := map[string]verifyRow{}
	for _, row := range briefVerifyRows(delivered) {
		current[row.ID] = row
	}
	for _, row := range briefVerifyRows(baseline) {
		if got, ok := current[row.ID]; !ok || !reflect.DeepEqual(got, row) {
			return "protected table: original row " + row.ID + " differs from its delivered definition; a changed original row needs an Acceptance-Transition record and its approval"
		}
	}
	return ""
}

// deliveryCoordinates authenticates a recorded delivery/base/original triple
// against the git graph reachable from HEAD in dir and returns the delivery's
// parents. It is the one validator of those coordinates: the protected-table
// closure and the consumer-delivery derivation (consumerdelivery.go) both call
// it, so a triple that fails here fails both. It does NOT choose which marker
// supplies the triple: the closure reads the current run's marker, the
// derivation authenticates each distinct triple in the committed Evidence
// and requires them all to name one delivery. why is empty on success.
func deliveryCoordinates(dir, delivery, base, original string) (parents []string, why string) {
	parents, why = deliveryBaseCoordinates(dir, delivery, base)
	if why != "" {
		return nil, why
	}
	bases, err := flipMergeBases(dir, original, base)
	if err != nil || len(bases) != 1 || bases[0] != original {
		return nil, "base is not the exact delivery baseline, or original is not its ancestor"
	}
	return parents, ""
}

// The delivery and its parent can be established without an original definition.
func deliveryBaseCoordinates(dir, delivery, base string) (parents []string, why string) {
	head, ok := (coverageRepo{root: dir}).ResolveCommit("HEAD")
	if !ok || !isObjectID(head) {
		return nil, "cannot resolve HEAD as an immutable commit"
	}
	bases, err := flipMergeBases(dir, delivery, head)
	if err != nil || len(bases) != 1 || bases[0] != delivery {
		return nil, "delivery is absent or not an ancestor of HEAD"
	}
	parents, err = provenanceParents(dir, delivery)
	if err != nil {
		return nil, "cannot read delivery parents"
	}
	var expected string
	switch len(parents) {
	case 1:
		expected = parents[0] // squash: the exact pre-delivery main snapshot
	case 2:
		bases, err := flipMergeBases(dir, parents[0], parents[1])
		if err != nil || len(bases) != 1 {
			return nil, "delivery has no unique merge base"
		}
		expected = bases[0]
	default:
		return nil, "delivery must have one parent (squash) or two parents (merge)"
	}
	// An arbitrary ancestor can belong to a merged side branch. Only a
	// delivery on the observed HEAD's first-parent chain gives parents[0]
	// the mainline role used by the baseline checks below. Excluding that
	// parent bounds the walk without treating side-branch reachability as
	// delivery proof. historyGit retains replace/graft isolation.
	if !isObjectID(parents[0]) {
		return nil, "delivery first parent is not an immutable object id"
	}
	mainline, err := memoFirstParents(dir, head, parents[0], func() ([]byte, error) {
		return historyGit(dir, "rev-list", "--first-parent", "--end-of-options", head, "^"+parents[0]).Output()
	})
	if err != nil {
		return nil, "cannot read the immutable first-parent delivery history"
	}
	onMainline := false
	for _, id := range strings.Fields(string(mainline)) {
		onMainline = onMainline || id == delivery
	}
	if !onMainline {
		return nil, "delivery is not on the observed HEAD's first-parent chain; record the actual mainline delivery and re-derive its baseline"
	}
	if base != expected {
		return nil, "base is not the exact delivery baseline, or original is not its ancestor"
	}
	return parents, ""
}

// The lint shares exactly the same original-row audit as the closure verbs.
// This also refuses malformed or forged markers in a newly asserted closure.
// It is the unscoped form: every refusal is a PROBLEM.
func protectedClosureProblems(streams []*Stream) []string {
	problems, _ := protectedClosureScoped(streams, nil)
	return problems
}

// scopedClosureProblems is run()'s form. It is protectedClosureProblems except on
// a fork pull_request run, where the unbound-verifier could-not-check on a brief
// the pull request's diff does not touch is a NOTICE (protectedforkscope.go).
// Every other run, and every other refusal, is judged exactly as the unscoped form.
func scopedClosureProblems(root string, streams []*Stream) (problems, notices []string) {
	return protectedClosureScoped(streams, newForkProvenanceScope(root, streams))
}

func protectedClosureScoped(streams []*Stream, scope *forkProvenanceScope) (problems, notices []string) {
	for _, s := range streams {
		for _, b := range s.Briefs {
			if b.Status != "verified" && b.Status != "done" {
				continue
			}
			art, ok := loadBriefArtifacts(s, b.Num)
			if !ok || (!strings.Contains(art.Evidence, "Verification-Table:") && !strings.Contains(art.Evidence, "Acceptance-Transition:") && !strings.Contains(art.Evidence, rebaselinePrefix)) {
				continue
			}
			findings, refusal := closureWitnesses(art.Verify, art.Evidence, art.Path)
			if refusal != "" {
				if scope.untouchedUnbound(s, b, refusal) {
					notices = append(notices, s.Name+"/"+b.Num+": "+refusal+forkScopeNoticeSuffix)
					continue
				}
				problems = append(problems, s.Name+"/"+b.Num+": "+refusal)
				continue
			}
			for _, f := range findings {
				if !closureSatisfied(f) {
					problems = append(problems, fmt.Sprintf("%s/%s: protected acceptance row %s: %s", s.Name, b.Num, f.ID, f.State))
				}
			}
		}
	}
	return problems, append(notices, scope.notes()...)
}

// acceptanceChanges describes the exact approved columns from authenticated
// snapshots. It is output only: neither descriptors nor witnesses can supply it.
func acceptanceChanges(original, effective string, revisions map[string]string) string {
	// The execution projection drops Env. Compare compiled cells directly
	// so separate links on the same row yield one net receipt.
	old := map[string]briefdoc.VerificationRow{}
	for _, row := range briefdoc.CompileVerification(original) {
		old[row.ID] = row
	}
	var changes []string
	for _, row := range briefdoc.CompileVerification(effective) {
		if revisions[row.ID] == "" {
			continue
		}
		before := old[row.ID]
		var columns []string
		if row.ClassCell != before.ClassCell {
			columns = append(columns, "Class")
		}
		if row.CommandCell != before.CommandCell {
			columns = append(columns, "Command")
		}
		if row.Expect != before.Expect {
			columns = append(columns, "Expect")
		}
		if row.EnvCell != before.EnvCell {
			columns = append(columns, "Env")
		}
		if len(columns) > 0 {
			changes = append(changes, row.ID+"="+strings.Join(columns, "+"))
		}
	}
	return strings.Join(changes, ",")
}
