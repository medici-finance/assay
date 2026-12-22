package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// The transport is deliberately unavailable until a command explicitly opts in.
// Tests inject the existing HTTP client boundary, never an approval boolean.
var transitionClient func() *ghClient
var transitionForge bool

func transitionFlags(fs *flag.FlagSet) func() {
	old := transitionForge
	fs.BoolVar(&transitionForge, "acceptance-forge", false, "explicitly corroborate acceptance transitions on the forge; otherwise transitions remain held")
	return func() { transitionForge = old }
}

// transitionWitnessTree is the execution revision a fresh witness of the
// current run names (#4299). A host transition run records the full HEAD; a
// container bracket row of the same run records the receipt's 12-hex tree
// token. The short token stands for the run's full sha only when it is at
// least treeSHALen long, an exact prefix of runSHA, and git resolves it, on
// its own, to exactly runSHA. Otherwise the token is returned unchanged and
// the caller's full-object-id check refuses it.
func transitionWitnessTree(dir, tree, runSHA string) string {
	if isObjectID(tree) || !isObjectID(runSHA) || len(tree) < treeSHALen || !strings.HasPrefix(runSHA, tree) {
		return tree
	}
	// tree is a hex prefix of runSHA here, so it can never read as an option.
	out, err := historyGit(dir, "rev-parse", "--verify", "--quiet", tree+"^{commit}").Output()
	if err != nil || strings.TrimSpace(string(out)) != runSHA {
		return tree
	}
	return runSHA
}

type transitionLink struct {
	number                           int
	amendment, approval, predecessor string
	preflight                        bool
}

// transitionLinks validates the entire chain grammar before history or authority
// reads. The legacy form continues through the unchanged single-link grammar.
func transitionLinks(run string) ([]transitionLink, string) {
	markers := protectedMarkersNamed(normalizedProtectedEvidence(run), "Acceptance-Transition:")
	chain := false
	for _, m := range markers {
		fields := strings.Fields(m.text)
		chain = chain || (len(fields) > 1 && strings.HasPrefix(fields[1], "link"))
	}
	if !chain {
		return nil, ""
	}
	links := make([]transitionLink, 0, len(markers))
	seen := map[string]bool{}
	for i, m := range markers {
		k := i + 1
		fail := func(s string) ([]transitionLink, string) {
			return nil, fmt.Sprintf("acceptance transition: link %d: %s", k, s)
		}
		f := strings.Fields(m.text)
		if !m.literal || len(f) != 4 || f[1] != fmt.Sprintf("link=%d", k) || !strings.HasPrefix(f[2], "amendment=") || !strings.HasPrefix(f[3], "approval=") {
			return fail("expected contiguous literal chain markers in link order")
		}
		a, u := strings.TrimPrefix(f[2], "amendment="), strings.TrimPrefix(f[3], "approval=")
		if !isObjectID(a) {
			return fail("a separate immutable amendment is required")
		}
		// The approval stays a GitHub comment: the transition requires a
		// github.com origin, so a GitLab note is no approval here (#7252).
		parsed, ok := parseRulingURL(u)
		if !ok || parsed.GitLab {
			return fail("a valid approval URL is required")
		}
		key := fmt.Sprintf("%s/%d", strings.ToLower(parsed.Repo), parsed.CommentID)
		if seen[key] {
			return fail("an approval URL cannot serve two links")
		}
		seen[key] = true
		links = append(links, transitionLink{number: k, amendment: a, approval: u})
	}
	return links, ""
}

// transitionFirstParents owns the ordered history read shared by chain
// enumeration and per-link ancestry membership. Membership does not depend on
// output order; both forms use the same first-parent range and error behavior.
func transitionFirstParents(dir, predecessor string) ([]byte, error) {
	return historyGit(dir, "rev-list", "--first-parent", "--reverse", "HEAD", "^"+predecessor).Output()
}

// transitionParents reads the parents of an amending or re-baselining commit.
// It is the one native seam caller both acceptance routes share.
func transitionParents(dir, rev string) ([]string, error) {
	return provenanceParents(dir, rev)
}

// transitionBriefBytes owns the raw version-source read for both record forms.
// Parsing and refusal wording remain with the existing callers.
func transitionBriefBytes(dir, file, rev string) ([]byte, error) {
	return memoBlobAt(dir, rev, file, func() ([]byte, error) {
		return historyGit(dir, "show", "--end-of-options", rev+":./"+file).Output()
	})
}

func acceptanceTransition(path, verify, full, run, delivery, base, original, baseline, delivered string, audit runSelection, read func(string) (string, error), versionAt func(string) (int, error)) (string, map[string]string, string) {
	// A relative spelling becomes exactly its absolute twin, working directory
	// plus the raw spelling uncleaned, so EvalSymlinks resolves it like the OS open.
	if !filepath.IsAbs(path) {
		wd, e := os.Getwd()
		if e != nil {
			return "", nil, "acceptance transition: cannot resolve brief path"
		}
		path = wd + string(filepath.Separator) + path
	}
	links, why := transitionLinks(run)
	if why != "" {
		return "", nil, why
	}
	if len(links) == 0 {
		return acceptanceStep(path, verify, full, run, delivery, base, original, baseline, delivered, audit, read, versionAt, nil)
	}
	fail := func(k int, s string) (string, map[string]string, string) {
		return "", nil, fmt.Sprintf("acceptance transition: link %d: %s", k, s)
	}
	dir := filepath.Dir(path)
	version := func(rev string) (int, error) {
		v, e := versionAt(rev)
		if e == nil && v < 1 {
			e = errVersionDefinition
		}
		return v, e
	}
	// Account for every Verify OR version change, including a reverted edit.
	// The one exception (#6599, human ruling there): a span that leaves the
	// accepted state (the delivery or the last link) and returns to it with
	// the Verify section and version BYTE-IDENTICAL, followed by the next
	// link, is a no-op. Byte-identical is measured on what read returns: the
	// Verify section only, after its CRLF to LF normalisation, with no other
	// trimming, so reordered rows or any other whitespace change still refuse.
	// The span collapses away: the next link's predecessor stays the accepted
	// revision, so the span never yields a version step. Any other change
	// still needs a link, and a round trip after the final link stays refused.
	history, e := transitionFirstParents(dir, delivery)
	if e != nil {
		return fail(1, "cannot read amendment ancestry")
	}
	previous, previousTable := delivery, delivered
	previousVersion, e := version(delivery)
	if e != nil {
		return fail(1, e.Error())
	}
	acceptedTable, e := read(delivery)
	if e != nil {
		return fail(1, "cannot read acceptance history")
	}
	acceptedVersion := previousVersion
	// unaccounted is the first revision of the latest unlinked span since the
	// last accepted state; open says it has not yet returned byte-identical.
	unaccounted, open := "", false
	position := 0
	for _, rev := range strings.Fields(string(history)) {
		table, e := read(rev)
		if e != nil {
			return fail(position+1, "cannot read acceptance history")
		}
		v, e := version(rev)
		if e != nil {
			return fail(position+1, e.Error())
		}
		if strings.TrimSpace(table) != strings.TrimSpace(previousTable) || v != previousVersion {
			switch {
			case !open && position < len(links) && links[position].amendment == rev:
				links[position].predecessor = previous
				previous = rev
				position++
				unaccounted, acceptedTable, acceptedVersion = "", table, v
			case open && table == acceptedTable && v == acceptedVersion:
				open = false
			case open:
				for _, link := range links[position:] {
					if link.amendment == rev {
						return fail(position+1, fmt.Sprintf("link %d missing at %.12s", position+1, unaccounted))
					}
				}
			default:
				unaccounted, open = rev, true
			}
		}
		previousTable, previousVersion = table, v
	}
	if unaccounted != "" {
		return fail(position+1, fmt.Sprintf("link %d missing at %.12s", position+1, unaccounted))
	}
	if position != len(links) {
		return fail(position+1, "amendment is not an ordered first-parent acceptance change")
	}
	final := links[len(links)-1].amendment
	finalTable, e := read(final)
	if e != nil || strings.TrimSpace(verify) != strings.TrimSpace(finalTable) {
		return fail(len(links), "current Verify differs from the approved amendment")
	}
	current, ok, e := parseBriefFile(path)
	if e != nil || !ok || current.Version != previousVersion {
		return fail(len(links), "current acceptance version differs from amendment")
	}
	// Validate all immutable structure before the first forge read. The preflight
	// projects every candidate; actual approval selection is reapplied below from
	// the original obligations, so omitted Expect drift never gains authority.
	for _, preflight := range []bool{true, false} {
		effective, prior := baseline, delivered
		revisions := map[string]string{}
		for i, link := range links {
			link.preflight = preflight
			if delivery == journalDelivery && link.predecessor == journalFirst && len(links) != 2 {
				return fail(i+1, "the journal execution amendment must be the final link")
			}
			amended, e := read(link.amendment)
			if e != nil {
				return fail(i+1, "cannot read amendment")
			}
			marker := fmt.Sprintf("Acceptance-Transition: amendment=%s approval=%s", link.amendment, link.approval)
			stepLines := strings.Split(run, "\n")
			var stepRun []string
			inserted := false
			for _, line := range stepLines {
				if strings.HasPrefix(line, "Acceptance-Transition:") {
					if !inserted {
						stepRun = append(stepRun, marker)
						inserted = true
					}
					continue
				}
				stepRun = append(stepRun, line)
			}
			stepAudit := audit
			if i != len(links)-1 {
				stepAudit = noRunAudit
			}
			next, revs, why := acceptanceStep(path, amended, full, strings.Join(stepRun, "\n"), delivery, base, original, effective, prior, stepAudit, read, versionAt, &link)
			if why != "" {
				return "", nil, why
			}
			effective, prior = next, amended
			for id, rev := range revs {
				revisions[id] = rev
			}
		}
		if !preflight {
			return effective, revisions, ""
		}
	}
	panic("unreachable transition planning phase")
}

// acceptanceStep is the shared per-link policy for both record forms. A nil
// chain retains legacy verdicts; chain preflight has no authority-read effects.
func acceptanceStep(path, verify, full, run, delivery, base, original, baseline, delivered string, audit runSelection, read func(string) (string, error), versionAt func(string) (int, error), chain *transitionLink) (string, map[string]string, string) {
	fail := func(s string) (string, map[string]string, string) {
		prefix := "acceptance transition: "
		if chain != nil {
			prefix += fmt.Sprintf("link %d: ", chain.number)
		}
		return "", nil, prefix + s
	}
	markers := protectedMarkersNamed(normalizedProtectedEvidence(run), "Acceptance-Transition:")
	if len(markers) != 1 || !markers[0].literal {
		return fail("one literal live Acceptance-Transition marker is required")
	}
	marker := markers[0].text
	fields := strings.Fields(marker)
	if len(fields) != 3 || !strings.HasPrefix(fields[1], "amendment=") || !strings.HasPrefix(fields[2], "approval=") {
		return fail("expected Acceptance-Transition: amendment=<full-sha> approval=<ruling-url>")
	}
	amendment := strings.TrimPrefix(fields[1], "amendment=")
	approval := strings.TrimPrefix(fields[2], "approval=")
	if !isObjectID(amendment) || amendment == delivery {
		return fail("a separate immutable amendment is required")
	}
	dir, file := filepath.Dir(path), filepath.Base(path)
	predecessor := delivery
	if chain != nil {
		predecessor = chain.predecessor
	}
	ancestors, e := transitionFirstParents(dir, predecessor)
	if e != nil {
		return fail("cannot read amendment ancestry")
	}
	found := false
	for _, id := range strings.Fields(string(ancestors)) {
		found = found || id == amendment
	}
	if !found {
		return fail("amendment is not after delivery on the observed first-parent chain")
	}
	pp, e := transitionParents(dir, amendment)
	if e != nil || (len(pp) != 1 && len(pp) != 2) {
		return fail("amendment must have one or two parents")
	}
	before, e := read(pp[0])
	if e != nil || strings.TrimSpace(before) != strings.TrimSpace(delivered) {
		return fail("acceptance changed between delivery and amendment")
	}
	divergence := before
	if len(pp) == 2 {
		bases, err := flipMergeBases(dir, pp[0], pp[1])
		if err != nil || len(bases) != 1 {
			return fail("amendment has no unique merge base")
		}
		divergence, err = read(bases[0])
		if err != nil || !reflect.DeepEqual(briefVerifyRows(divergence), briefVerifyRows(before)) || (chain != nil && strings.TrimSpace(divergence) != strings.TrimSpace(before)) {
			return fail("amendment divergence differs from pre-merge main acceptance")
		}
	}
	amended, e := read(amendment)
	if e != nil || strings.TrimSpace(amended) != strings.TrimSpace(verify) {
		return fail("current Verify differs from the approved amendment")
	}
	// The one admitted layout change (#8271, D7 option a): an Env link may add
	// the Env column to a table that has none. Unnamed rows keep today's empty
	// Env; any other header change still refuses.
	envAdded := false
	if chain != nil && transitionLayout(delivered) != transitionLayout(amended) {
		if !envColumnAdded(transitionLayout(delivered), transitionLayout(amended)) || transitionLayout(baseline) != transitionLayout(delivered) {
			return fail("table-layout changes are unsupported")
		}
		envAdded = true
	}
	oldRows, newRows := briefVerifyRows(delivered), briefVerifyRows(amended)
	if len(oldRows) != len(newRows) {
		return fail("row addition, deletion or renumbering is unsupported")
	}
	originals := map[string]verifyRow{}
	for _, r := range briefVerifyRows(baseline) {
		originals[r.ID] = r
	}
	candidates := map[string]verifyRow{}
	required := map[string]bool{}
	drillMarker := false
	journalEnv := false
	columns := map[string]string{}
	// verifyRow carries no Env, so Env is compared on the compiled cells.
	oldEnvs, newEnvs, sourceEnvs := transitionEnvs(delivered), transitionEnvs(amended), map[string]string{}
	for _, r := range briefdoc.CompileVerification(baseline) {
		sourceEnvs[r.ID] = r.EnvCell
	}
	envs := map[string]string{}
	var envMixed []string
	// verifyRow resolves the Class cell; the rewrite needs the authored cells.
	sourceClassCells, classCells := map[string]string{}, map[string]string{}
	for _, r := range briefdoc.CompileVerification(baseline) {
		sourceClassCells[r.ID] = r.ClassCell
	}
	newClassCells := transitionClassCells(amended)
	for i, old := range oldRows {
		next := newRows[i]
		if old.ID != next.ID {
			return fail("row order or identity changed")
		}
		source, owed := originals[old.ID]
		// An Env change is its own approval column: required, named only in a
		// v2 approval, never combined with another column in one link.
		if oldEnvs[i] != newEnvs[i] {
			if chain == nil {
				return fail("Env changes require a v2 approval chain")
			}
			prior, changed := envRowContext(delivered, old.ID), envRowContext(amended, next.ID)
			if !owed {
				if !envAdded || old.ID != "8" || !journalLink(delivery, base, original, chain, amended) || oldEnvs[i] != "" ||
					!reflect.DeepEqual(old, next) || prior == nil || !slices.Equal(prior, changed) {
					return fail("supplemental rows cannot be amended or promoted")
				}
				journalEnv = true
				candidates[old.ID], columns[old.ID], required[old.ID] = next, envApproval, true
				continue
			}
			if reflect.DeepEqual(old, next) && prior != nil && slices.Equal(prior, changed) {
				if !reflect.DeepEqual(source, old) || sourceEnvs[old.ID] != oldEnvs[i] {
					return fail("a changed Env must still carry its complete prior definition")
				}
				candidates[old.ID], columns[old.ID], required[old.ID] = next, envApproval, true
				envs[old.ID] = newEnvs[i]
				continue
			}
			// Another cell changed too. The rules below keep their own refusal
			// for that change; whatever they would admit is refused after them.
			envMixed = append(envMixed, old.ID)
		}
		if owed && expectOnlyChange(source, next) {
			// An Expect-only original change may have been delivered already or
			// be introduced by the amendment. It receives no credit unless the
			// exact human approval explicitly names this row. An older command-
			// only approval therefore still owes the original Expect.
			candidates[old.ID], columns[old.ID] = next, "Expect"
			continue
		}
		if reflect.DeepEqual(old, next) {
			continue
		}
		if !owed {
			return fail("supplemental rows cannot be amended or promoted")
		}
		// A Class change is its own v2 approval column, alone or with Expect.
		// A row whose Command or Env also changed keeps the refusals below.
		if chain != nil && source.Class != next.Class && source.CommandCell == next.CommandCell && oldEnvs[i] == newEnvs[i] {
			column, why := classTransition(source, old, next, sourceClassCells[old.ID], newClassCells[i])
			if why != "" {
				return fail(why)
			}
			candidates[old.ID], columns[old.ID], required[old.ID] = next, column, true
			classCells[old.ID] = newClassCells[i]
			continue
		}
		if chain != nil && source.CommandCell != next.CommandCell && source.Expect != next.Expect {
			comparable := next
			comparable.Command, comparable.CommandCell, comparable.ProseLed = source.Command, source.CommandCell, source.ProseLed
			comparable.Expect, comparable.RiskText = source.Expect, source.RiskText
			if !reflect.DeepEqual(source, comparable) {
				return fail("combined changes must retain row identity, class, shell and obligations")
			}
			if !reflect.DeepEqual(source, old) {
				return fail("a changed command must still carry its complete prior definition")
			}
			candidates[old.ID], columns[old.ID], required[old.ID] = next, "Command+Expect", true
			continue
		}
		if chain != nil && markerInsertion(old, next) {
			if !markerContext(baseline, delivered, amended, delivery, source, old, next) {
				return fail("command marker must retain the prior definition and all other cells")
			}
			if !reflect.DeepEqual(source, old) {
				if chain.number != markerDrill.link {
					return fail("the pinned command marker exception is bound to another link")
				}
				drillMarker = true
			}
			candidates[old.ID], columns[old.ID], required[old.ID] = next, markerApproval, true
			continue
		}
		oldContext, oldOK := transitionContext(old)
		nextContext, nextOK := transitionContext(next)
		column := "Command"
		if chain != nil && plainTransitionCommand(old) && plainTransitionCommand(next) {
			column = plainCommandApproval
			prior := plainCommandRowContext(baseline, source)
			if prior == nil || !slices.Equal(prior, plainCommandRowContext(delivered, old)) ||
				!slices.Equal(prior, plainCommandRowContext(amended, next)) {
				return fail("plain-shell replacement must retain every other original row cell")
			}
		} else if !oldOK || !nextOK || oldContext != nextContext {
			return fail("changed commands require one unambiguous code span and identical surrounding context")
		}
		comparable := next
		comparable.Command = old.Command
		comparable.CommandCell = old.CommandCell
		comparable.RiskText = old.RiskText
		if next.Command == old.Command || !reflect.DeepEqual(old, comparable) {
			return fail("only command-only or Expect-only original-row changes are supported")
		}
		if !reflect.DeepEqual(source, old) {
			return fail("a changed command must still carry its complete original delivered definition")
		}
		candidates[old.ID], columns[old.ID], required[old.ID] = next, column, true
	}
	if len(envMixed) > 0 {
		return fail("an Env change cannot combine with another cell change in one link: row " + envMixed[0])
	}
	// Unlike ordinary row matching, version-only links require exactly the
	// same Verify section bytes at every bound revision after read's CRLF
	// normalization. The approval's rows value cannot make a link version-only.
	versionOnly := chain != nil && delivered == amended && before == amended && divergence == amended
	if len(candidates) == 0 && !versionOnly {
		return fail("no changed original command or Expect")
	}
	if envAdded && len(envs) == 0 {
		return fail("table-layout changes are unsupported")
	}
	// Bind the existing brief-v2 acceptance version, not an invented counter.
	versions := map[string]int{}
	for _, rev := range []string{pp[0], amendment} {
		v, err := versionAt(rev)
		if err != nil && !errors.Is(err, errVersionDefinition) {
			return fail("cannot read acceptance version")
		}
		if err != nil || v < 1 {
			return fail(errVersionDefinition.Error())
		}
		versions[rev] = v
	}
	if versions[amendment] != versions[pp[0]]+1 {
		return fail("amendment must increment the acceptance version exactly once")
	}
	current, ok, err := parseBriefFile(path)
	if chain == nil && (err != nil || !ok || current.Version != versions[amendment]) {
		return fail("current acceptance version differs from amendment")
	}
	historical, e := flipEvidenceAt(dir, pp[0], file)
	if e != nil {
		return fail("cannot read historical Evidence")
	}
	deliveredEvidence, err := flipEvidenceAt(dir, delivery, file)
	if err != nil || !transitionDeliveredEvidencePreserved(historical, deliveredEvidence) {
		return fail("pre-amendment history lost delivered Evidence")
	}
	atAmendment, e := flipEvidenceAt(dir, amendment, file)
	if e != nil || atAmendment != historical {
		return fail("amendment changed historical Evidence")
	}
	// A verified Evidence-Repair moves the baseline, never the strictness (#6616).
	retained, repairs, why := evidenceRepairBaseline(path, historical, run, pp[0], chain == nil || chain.number == 1, read)
	if why != "" {
		return fail(why)
	}
	if !strings.HasPrefix(strings.TrimSpace(full), strings.TrimSpace(retained)) {
		return fail("historical Evidence was not preserved")
	}
	if audit != noRunAudit {
		p, e := audit.pick(full)
		if e != nil {
			return fail("a fresh completed independent run is required")
		}
		if e = flipProvenance(path, full, p.Marks, p.RunStart); e != nil {
			return fail(e.Error())
		}
		freshRows := baseline
		if journalEnv {
			freshRows = amended
		}
		for _, r := range briefVerifyRows(freshRows) {
			var latest string
			for _, er := range parseEvidenceRows(run)[r.ID] {
				if isWitnessRow(er.Text) {
					latest = er.Text
				}
			}
			tree := transitionWitnessTree(dir, witnessTreeOf(latest), p.SHA)
			if !isObjectID(tree) {
				return fail("fresh witnesses must name full immutable execution revisions")
			}
			mb, err := flipMergeBases(dir, amendment, tree)
			if err != nil || len(mb) != 1 || mb[0] != amendment {
				return fail("every original row needs a fresh witness at or after amendment")
			}
		}
	}

	if versionOnly && chain.preflight {
		return baseline, nil, ""
	}
	selected := map[string]bool{}
	rawIDs, matched, typed := "", true, false
	if chain != nil && chain.preflight {
		for _, row := range oldRows {
			if _, ok := candidates[row.ID]; ok {
				selected[row.ID] = true
				if rawIDs != "" {
					rawIDs += ","
				}
				rawIDs += row.ID
			}
		}
	} else {
		// The ruling's body itself binds every immutable coordinate and changed row.
		// A bot relay or a general APPROVED review cannot satisfy this exact act.
		repo, rel, why := approvalAuthority(path)
		if why != "" {
			return fail(why)
		}
		// Under a version-2 binding the approval repository is binding.Repo,
		// and an origin that names another repository refuses here, before
		// any forge read (DR-crossrepo-transition).
		var refusal string
		if repo, refusal = crossRepoApprovalRepo(repo, rel); refusal != "" {
			return fail(refusal)
		}
		if journalEnv && (repo != "medici-finance/assay" || rel != journalBrief) {
			return fail("the journal execution amendment is bound to another repository or brief")
		}
		if drillMarker && !markerDrill.bound(repo, rel) {
			return fail("the pinned command marker exception is bound to another repository or brief")
		}
		payloadPrefix := fmt.Sprintf("Approve acceptance-transition v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\namendment=%s\nrows=", repo, rel, delivery, base, original, amendment)
		if !transitionForge {
			return fail("could-not-check human authority: --acceptance-forge is required")
		}
		fmt.Fprintln(os.Stderr, "acceptance transition: reading approval", approval)
		client := transitionClient
		if client == nil {
			client = rulingForgeClient
		}
		rec := decisionRecordStamp{ID: "acceptance-transition", Ruling: approval}
		out := resolveRulingOn(client(), repo, rec, scanEffectiveConfig().HumanLogins, rulingIssueBinding{what: "acceptance transition for " + rel, rules: func(iss rulingIssue, _ rulingLink) bool {
			return strings.Contains(iss.Body, "<!-- acceptance-transition: "+rel+" -->")
		}})
		if !out.Present || out.Reason != rulingOK {
			if chain != nil && out.Reason == rulingUnresolvable {
				return fail("could-not-check human authority: " + out.Detail)
			}
			return fail("human approval could not be corroborated: " + out.Detail)
		}
		approvalBody := strings.TrimSpace(strings.ReplaceAll(out.Body, "\r\n", "\n"))
		if chain != nil {
			v1 := strings.HasPrefix(approvalBody, "Approve acceptance-transition v1\n")
			if v1 {
				if chain.number != 1 {
					return fail("only link 1 may cite a v1 approval")
				}
				for _, column := range columns {
					if column == markerApproval {
						return fail("command marker requires an explicit v2 CommandMarker approval")
					}
					if column == plainCommandApproval {
						return fail("plain-shell replacement requires an explicit v2 PlainCommand approval")
					}
					if column == "Command+Expect" {
						return fail("v1 approval cannot authorize combined columns")
					}
					if column == envApproval {
						return fail("v1 approval cannot authorize Env")
					}
					if column == classApproval || column == classExpectApproval {
						return fail("v1 approval cannot authorize Class")
					}
				}
			} else {
				approvalBody = strings.ReplaceAll(out.Body, "\r\n", "\n")
				payloadPrefix = fmt.Sprintf("Approve acceptance-transition v2\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nlink=%d\npredecessor=%s\namendment=%s\nrows=", repo, rel, delivery, base, original, chain.number, chain.predecessor, amendment)
				typed = true
			}
		}
		rawIDs, matched = strings.CutPrefix(approvalBody, payloadPrefix)
		items := strings.Split(rawIDs, ",")
		if versionOnly {
			if !typed || !matched || rawIDs != "none" {
				return fail("human approval does not name the exact transition payload")
			}
			items = nil
		} else if chain != nil && rawIDs == "" {
			items = nil
		}
		for _, item := range items {
			id := item
			if typed {
				var column string
				id, column, _ = strings.Cut(item, ":")
				if column != columns[id] {
					return fail("human approval does not name the exact transition payload")
				}
			}
			if _, ok := candidates[id]; !ok || selected[id] {
				return fail("human approval does not name the exact transition payload")
			}
			selected[id] = true
		}
		if why := corroborateEvidenceRepairs(repo, rel, repairs, client); why != "" {
			return fail(why)
		}
	}
	if versionOnly {
		// This link cannot adopt unapproved Expect drift or move a row's
		// acceptance revision. It only accounts for the version in the chain.
		return baseline, nil, ""
	}
	changes := map[string]verifyRow{}
	var ids []string
	for _, old := range oldRows {
		if required[old.ID] && !selected[old.ID] {
			if chain != nil {
				if columns[old.ID] == envApproval {
					return fail("human approval omits a changed Env: row " + old.ID)
				}
				if columns[old.ID] == classApproval || columns[old.ID] == classExpectApproval {
					return fail("human approval omits a changed Class: row " + old.ID)
				}
				return fail("human approval omits a changed original command: row " + old.ID)
			}
			return fail("human approval omits a changed original command")
		}
		if selected[old.ID] {
			changes[old.ID] = candidates[old.ID]
			id := old.ID
			if typed {
				id += ":" + columns[old.ID]
			}
			ids = append(ids, id)
		}
	}
	if !matched || len(ids) == 0 || strings.Join(ids, ",") != rawIDs {
		return fail("human approval does not name the exact transition payload")
	}
	if journalEnv {
		// The signed payload includes row 8. The obligation table and its
		// revision map never do. The current table supplies its execution.
		delete(changes, "8")
	}
	// Rewrite only approved columns in the original table. Unselected Expect
	// drift retains its original obligation; a command change is never optional.
	lines := strings.Split(baseline, "\n")
	if envAdded {
		var ok bool
		if lines, ok = insertEnvColumn(lines, transitionLayout(amended)); !ok {
			return fail("cannot add the Env column to the original table")
		}
	}
	commandCol, expectCol, envCol, classCol := -1, -1, -1, -1
	rewritten := map[string]bool{}
	for i, line := range lines {
		cells := briefdoc.SplitRowEscaped(strings.TrimSpace(line))
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		if len(cells) < 2 {
			continue
		}
		if cells[0] == "#" {
			for j, c := range cells {
				if c == "Command" {
					commandCol = j
				}
				if c == "Expect" {
					expectCol = j
				}
			}
			envCol = envColumnIndex(cells)
			classCol = classColumnIndex(cells)
			continue
		}
		changed, ok := changes[cells[0]]
		if !ok {
			continue
		}
		if commandCol < 0 || commandCol >= len(cells) {
			return fail("cannot locate the original command cell")
		}
		if columns[cells[0]] == "Expect" || columns[cells[0]] == "Command+Expect" || columns[cells[0]] == classExpectApproval {
			if expectCol < 0 || expectCol >= len(cells) || cells[expectCol] != originals[cells[0]].Expect {
				return fail("cannot locate the original Expect cell")
			}
			cells[expectCol] = changed.Expect
		}
		if columns[cells[0]] == envApproval {
			if envCol < 0 || envCol >= len(cells) || cells[envCol] != sourceEnvs[cells[0]] {
				return fail("cannot locate the original Env cell")
			}
			cells[envCol] = envs[cells[0]]
		}
		if columns[cells[0]] == classApproval || columns[cells[0]] == classExpectApproval {
			if classCol < 0 || classCol >= len(cells) || cells[classCol] != sourceClassCells[cells[0]] {
				return fail("cannot locate the original Class cell")
			}
			cells[classCol] = classCells[cells[0]]
		}
		switch columns[cells[0]] {
		case "Command+Expect", plainCommandApproval, markerApproval:
			cells[commandCol] = changed.CommandCell
		case "Command":
			originalCell := originals[cells[0]].CommandCell
			if cells[commandCol] != originalCell {
				return fail("original command cell does not match its parsed definition")
			}
			cells[commandCol] = strings.Replace(originalCell, codeSpanOf(originals[cells[0]].Command), codeSpanOf(changed.Command), 1)
		}
		rewritten[cells[0]] = true
		lines[i] = "| " + strings.Join(cells, " | ") + " |"
	}
	if len(rewritten) != len(changes) {
		return fail("initial transitions require an explicit first-column # header and every changed row ID")
	}
	effective := strings.Join(lines, "\n")
	effectiveRows := briefVerifyRows(effective)
	if len(effectiveRows) != len(originals) {
		return fail("effective table lost original obligations")
	}
	for _, row := range effectiveRows {
		old, ok := originals[row.ID]
		if !ok {
			return fail("effective table added an obligation")
		}
		want := old
		if changed, ok := changes[row.ID]; ok {
			want = changed
		}
		if !reflect.DeepEqual(row, want) {
			return fail("effective table changed an unchanged obligation or command context")
		}
	}
	// Every Env cell is the original (empty when the column was added) unless
	// the approval named that row's Env.
	for _, r := range briefdoc.CompileVerification(effective) {
		want := sourceEnvs[r.ID]
		if _, ok := changes[r.ID]; ok && columns[r.ID] == envApproval {
			want = envs[r.ID]
		}
		if r.EnvCell != want {
			return fail("effective table changed an unnamed Env cell")
		}
	}
	if envAdded && transitionLayout(effective) != transitionLayout(amended) {
		return fail("effective table layout differs from the approved amendment")
	}
	revisions := map[string]string{}
	for id := range changes {
		revisions[id] = amendment
	}
	return effective, revisions, ""
}

// classApproval and classExpectApproval name a row whose execution class
// changed, alone or with its Expect. They are v2 tokens only: a v1 approval or
// the legacy one-line form never carries them. Command, shell, Env and every
// obligation word stay fixed, and the change earns no witness credit.
const (
	classApproval       = "Class"
	classExpectApproval = "Class+Expect"
)

// classTransition classifies a row whose resolved class differs from its prior
// effective definition. It returns the approval column, or the refusal.
// sourceCell and nextCell are the authored Class cells, so an obligation word
// the resolver does not know still has to stay the same.
func classTransition(source, old, next verifyRow, sourceCell, nextCell string) (string, string) {
	comparable := next
	comparable.Class = source.Class
	column := classApproval
	if next.Expect != source.Expect {
		comparable.Expect, comparable.RiskText = source.Expect, source.RiskText
		column = classExpectApproval
	}
	_, before := briefdoc.SplitRowClassCell(sourceCell)
	_, after := briefdoc.SplitRowClassCell(nextCell)
	switch {
	case !reflect.DeepEqual(source, comparable) || !slices.Equal(before, after):
		return "", "a Class change must retain the row's command, shell and obligations"
	case !knownRowClasses[next.Class]:
		return "", "a Class change must name a known row class"
	case source.Class == classGateHuman:
		return "", "a gate:human row cannot change class: a human decides it"
	case !reflect.DeepEqual(source, old):
		return "", "a changed class must still carry its complete prior definition"
	}
	return column, ""
}

// transitionClassCells returns each compiled row's trimmed Class cell, index
// for index with briefVerifyRows.
func transitionClassCells(table string) []string {
	var cells []string
	for _, r := range briefdoc.CompileVerification(table) {
		cells = append(cells, r.ClassCell)
	}
	return cells
}

// classColumnIndex locates the one Class header cell, matched as VerifyTable
// matches it. A missing or repeated Class column yields -1.
func classColumnIndex(header []string) int {
	col := -1
	for j, c := range header {
		if strings.EqualFold(strings.TrimSpace(c), "class") {
			if col >= 0 {
				return -1
			}
			col = j
		}
	}
	return col
}

// envApproval names a row whose Env cell alone changed (#8271, D7). It is a v2
// token only: a v1 approval or the legacy one-line form never carries it.
const envApproval = "Env"

// transitionEnvs returns each compiled row's trimmed Env cell, index for index
// with briefVerifyRows; a table without an Env column yields empty cells.
func transitionEnvs(table string) []string {
	var envs []string
	for _, r := range briefdoc.CompileVerification(table) {
		envs = append(envs, r.EnvCell)
	}
	return envs
}

// envColumnIndex locates the one Env header cell, matched as VerifyTable
// matches it. A missing or repeated Env column yields -1.
func envColumnIndex(header []string) int {
	col := -1
	for j, c := range header {
		if strings.EqualFold(strings.TrimSpace(c), "env") {
			if col >= 0 {
				return -1
			}
			col = j
		}
	}
	return col
}

// envColumnAdded reports whether amended is prior with exactly one Env column
// inserted, where prior had none: the only admitted table-layout change.
func envColumnAdded(prior, amended string) bool {
	before, after := strings.Split(prior, "|"), strings.Split(amended, "|")
	col := envColumnIndex(after)
	// The length and prior-Env clauses are defensive: the Equal below already
	// fixes the length, and a second Env header makes envColumnIndex return -1.
	if prior == "" || col < 0 || len(after) != len(before)+1 || slices.ContainsFunc(before, func(c string) bool { return strings.EqualFold(c, "env") }) {
		return false
	}
	return slices.Equal(before, slices.Delete(slices.Clone(after), col, col+1))
}

// insertEnvColumn adds an empty Env column to the one original table at the
// approved header's position. Every row of that table must be complete, and a
// second table header fails closed.
func insertEnvColumn(lines []string, amended string) ([]string, bool) {
	header := strings.Split(amended, "|")
	col := envColumnIndex(header)
	out := slices.Clone(lines)
	found, inTable := false, false
	for i, line := range out {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") {
			inTable = false
			continue
		}
		cells := briefdoc.SplitRowEscaped(trimmed)
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		switch {
		case len(cells) > 0 && cells[0] == "#":
			if found {
				return nil, false
			}
			found, inTable = true, true
			cells = slices.Insert(cells, col, header[col])
			// Defensive: envColumnAdded and the baseline-layout check have already
			// tied the baseline header to the amended one.
			if strings.Join(cells, "|") != amended {
				return nil, false
			}
		case !inTable:
			continue
		case len(cells) != len(header)-1:
			return nil, false
		case strings.Trim(strings.Join(cells, ""), ":-") == "":
			out[i] = "|" + strings.Join(slices.Insert(cells, col, "---"), "|") + "|"
			continue
		default:
			cells = slices.Insert(cells, col, "")
		}
		out[i] = "| " + strings.Join(cells, " | ") + " |"
	}
	return out, found
}

// envRowContext is a row's every raw cell except Env, each bound to its header
// name so an added Env column does not shift the comparison. An absent, short
// or repeated row fails closed. The repeated-row arm is defensive: a repeated
// ID is already refused as a duplicate Verify row before this runs.
func envRowContext(table, id string) []string {
	header := strings.Split(transitionLayout(table), "|")
	env := envColumnIndex(header)
	var context []string
	for line := range strings.SplitSeq(table, "\n") {
		cells := briefdoc.SplitRowEscaped(strings.TrimSpace(line))
		if len(cells) == 0 || strings.TrimSpace(cells[0]) != id {
			continue
		}
		if context != nil || len(cells) != len(header) {
			return nil
		}
		context = []string{}
		for j, c := range cells {
			if j != env {
				context = append(context, header[j]+"="+strings.TrimSpace(c))
			}
		}
	}
	return context
}

// PlainCommand opts into replacing the whole executable cell. A historical
// Command approval only changes an identified code span; it cannot opt into this.
const plainCommandApproval = "PlainCommand"

func plainTransitionCommand(row verifyRow) bool {
	if !row.Classed || (row.Class != classCheck && row.Class != classCheckCI) || row.Shell != "sh" ||
		row.ProseLed != "" || row.Command == "" || row.Command != row.CommandCell {
		return false
	}
	// Exclude spans, shell comments, markup and invisible formatting. Shell
	// variables, redirections, quoted arguments and escaped table pipes stay literal.
	cell := row.CommandCell
	if strings.ContainsAny(cell, "`#") {
		return false
	}
	return strings.IndexFunc(cell, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029'
	}) < 0
}

// Compare all columns, including Env, extra columns and raw obligation tokens,
// which the execution projection need not retain. Ambiguous rows fail closed.
func plainCommandRowContext(table string, row verifyRow) []string {
	layout := transitionLayout(table)
	header := strings.Split(layout, "|")
	col := slices.Index(header, "Command")
	if col < 0 || slices.Contains(header[col+1:], "Command") {
		return nil
	}
	var context []string
	for line := range strings.SplitSeq(table, "\n") {
		cells := briefdoc.SplitRowEscaped(strings.TrimSpace(line))
		if len(cells) == 0 || strings.TrimSpace(cells[0]) != row.ID {
			continue
		}
		if context != nil || len(cells) != len(header) || strings.TrimSpace(cells[col]) != row.CommandCell {
			return nil
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		cells[col] = layout
		context = cells
	}
	return context
}

// transitionContext binds both sides of the unique executable span separately:
// concatenating them would let context move across the command. Reuse the
// renderer and execution parser; do not infer a command from surrounding prose.
func transitionContext(row verifyRow) ([2]string, bool) {
	spans, plain := briefdoc.RenderedCodeSpans(row.CommandCell)
	if !plain || len(spans) != 1 || !spans[0].CleanEnd || spans[0].Text != row.Command || row.ProseLed != "" {
		return [2]string{}, false
	}
	before, after, found := strings.Cut(row.CommandCell, codeSpanOf(row.Command))
	if !found || strings.ContainsAny(before+after, "`") {
		return [2]string{}, false
	}
	return [2]string{before, after}, true
}

// expectOnlyChange retains the complete parsed command, class, shell and
// obligations. RiskText is derived from the two authored cells, not independent
// authority; it must be recomputed whenever the Expect cell changes.
func expectOnlyChange(original, next verifyRow) bool {
	if next.Expect == original.Expect {
		return false
	}
	comparable := next
	comparable.Expect, comparable.RiskText = original.Expect, original.RiskText
	return reflect.DeepEqual(original, comparable)
}

// transitionDeliveredEvidencePreserved retains the byte-prefix rule for every
// substantive result. Only the exact generated empty-Evidence placeholder may
// instead survive as an exact Markdown quotation (#4563, human ruling
// https://github.com/medici-finance/assay/issues/4563#issuecomment-6528575948).
// Amendment and current-history preservation are checked separately, unchanged.
func transitionDeliveredEvidencePreserved(historical, delivered string) bool {
	if strings.HasPrefix(strings.TrimSpace(historical), strings.TrimSpace(delivered)) {
		return true
	}
	const placeholder = "<!-- Independent verifier appends one row per Verify command after implementation. -->"
	if strings.TrimSpace(delivered) != placeholder {
		return false
	}
	for _, line := range strings.Split(historical, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, ">") {
			continue
		}
		for strings.HasPrefix(line, ">") {
			line = strings.TrimSpace(strings.TrimPrefix(line, ">"))
		}
		if line == placeholder {
			return true
		}
	}
	return false
}

// transitionLayout binds the explicit table header, including column order.
func transitionLayout(table string) string {
	for _, line := range strings.Split(table, "\n") {
		cells := briefdoc.SplitRowEscaped(strings.TrimSpace(line))
		if len(cells) > 0 && strings.TrimSpace(cells[0]) == "#" {
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			return strings.Join(cells, "|")
		}
	}
	return ""
}

func adoptRulings(c *ghClient, logins map[string]string, d adoptDefinition, a adoptRecord, recordAt, controlAt time.Time) (time.Time, error) {
	prev := recordAt
	for i, want := range d.payloads(a) {
		var created time.Time
		out := resolveRulingOn(c, adoptRepo, decisionRecordStamp{ID: "acceptance-adoption", Ruling: a.approvals[i]}, logins, rulingIssueBinding{
			what: "coordinator adoption", rules: func(iss rulingIssue, _ rulingLink) bool {
				body := strings.ReplaceAll(iss.Body, "\r\n", "\n")
				return strings.Count(body, "<!-- acceptance-adoption:") == 1 && slices.Contains(strings.Split(body, "\n"), "<!-- acceptance-adoption: "+adoptPath+" -->")
			},
			subject: func(body, at, _ string) (rulingReason, string) {
				created, _ = time.Parse(time.RFC3339, at)
				if strings.TrimSuffix(strings.ReplaceAll(body, "\r\n", "\n"), "\n") != want {
					return rulingRecordNotNamed, "adoption payload mismatch"
				}
				return rulingOK, ""
			},
		})
		if !out.Present || out.Reason != rulingOK {
			return time.Time{}, fmt.Errorf("adoption approval %d: %s", i+1, out.Detail)
		}
		if !created.After(prev) || (i == 2 && (!controlAt.After(prev) || !created.After(controlAt))) {
			return time.Time{}, fmt.Errorf("adoption approval %d out of order", i+1)
		}
		prev = created
	}
	return prev, nil
}
