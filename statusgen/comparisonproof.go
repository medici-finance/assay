package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

const proofMarker = "Comparison-v1: "
const proofRuling = "https://github.com/medici-finance/assay/issues/9527#issuecomment-8001121024"

type proofRef struct {
	Row, Merge, Review, URL string
}

// The enrollment is in the admitted source, before either verification.
// It identifies the independently merged program, never bytes from a row.
func proofReference(evidence, row string) (proofRef, error) {
	var r proofRef
	for _, line := range strings.Split(evidence, "\n") {
		data, ok := strings.CutPrefix(line, proofMarker)
		if !ok {
			continue
		}
		parts := strings.Split(data, " ")
		if len(parts) != 4 || !isObjectID(parts[1]) || !adoptReviewRE.MatchString(parts[2]) {
			return r, fmt.Errorf("invalid comparison reference")
		}
		if parts[0] != row {
			continue
		}
		link, ok := parseRulingURL(parts[3])
		if r.Row != "" || !ok || link.GitLab || link.Repo != adoptRepo || link.CommentID <= 0 || link.Issue <= 0 || parts[3] != fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", adoptRepo, link.Issue, link.CommentID) {
			return r, fmt.Errorf("ambiguous comparison approval")
		}
		r = proofRef{row, parts[1], parts[2], parts[3]}
	}
	return r, nil
}

type proofDefinition struct {
	Program           proofProgram
	Ref               proofRef
	Path, Source, Rel string
	Issue             int
}

func proofCheck(row verifyRow) string {
	return proofHash([]any{row.ID, row.CommandCell, row.Command, row.Expect, row.Shell, row.Class, row.Classed, row.Obligations})
}

func proofBlob(r gitCoreRead, rev, path string) (string, error) {
	if r.err != nil || r.native != "" || !isObjectID(rev) {
		return "", fmt.Errorf("unavailable comparison history")
	}
	entries, err := r.repo.TreeEntries(rev, true, false)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.Path == path && entry.Mode == "100644" {
			raw, large, err := r.repo.FileAtBounded(rev, path, 1<<20)
			if err == nil && !large && controlBlob(raw) == entry.Hash {
				return raw, nil
			}
			break
		}
	}
	return "", fmt.Errorf("comparison needs an immutable regular blob")
}

// Read a single canonical, closed-schema program, identical at the
// independently reviewed merge and the admitted source. No sidecar executable.
func loadProof(root, source, rel, verify string, row verifyRow, ref proofRef) (proofDefinition, error) {
	var d proofDefinition
	fail := func() (proofDefinition, error) {
		return proofDefinition{}, fmt.Errorf("unbound proof for row %s", row.ID)
	}
	if !isObjectID(source) || ref.Row != row.ID || rel == adoptPath || rel == contractBrief || !regexp.MustCompile("^[0-9]+[a-z]?$").MatchString(row.ID) {
		return fail()
	}
	read := ordinaryGitCore(root)
	raw, err := proofBlob(read, source, rel)
	if err != nil {
		return fail()
	}
	bf, ok, err := parseBriefFileBytes(rel, []byte(raw))
	key, _, named := expectedBriefID(rel)
	if err != nil || !ok || !named || bf.Version < 1 || bf.DecisionIssue <= 0 || !regexp.MustCompile("^[a-z0-9-]+/[0-9]+$").MatchString(key) {
		return fail()
	}
	v, e := briefSectionsOf(raw)
	registered, err := proofReference(e, row.ID)
	link, valid := parseRulingURL(ref.URL)
	if err != nil || registered != ref || !valid || link.Issue != bf.DecisionIssue || v != verify {
		return fail()
	}
	path := "docs/acceptance/" + strings.ReplaceAll(key, "/", "-") + "-" + row.ID + ".proof.json"
	reviewed, err := proofBlob(read, ref.Merge, path)
	if err != nil {
		return fail()
	}
	current, err := proofBlob(read, source, path)
	if err != nil || current != reviewed {
		return fail()
	}
	var p proofProgram
	if json.Unmarshal([]byte(reviewed), &p) != nil {
		return fail()
	}
	canonical, err := json.Marshal(p)
	if err != nil || string(canonical)+"\n" != reviewed || p.Brief != key || p.Row != row.ID || p.Version != bf.Version || p.CheckDigest != proofCheck(row) || p.Marked != hasProtectedTableMarker(e) || !sha256DigestRe.MatchString(p.Image) {
		return fail()
	}
	if p.Kind == "delivery-range" && !p.exactRange(row.Command) {
		return fail()
	}
	if p.Kind != "delivery-range" && mayRunConsumers(row.Command) {
		return fail()
	}
	for _, pair := range [][2]string{{p.Delivery, ref.Merge}, {ref.Merge, source}} {
		if ok, err := historyAncestor(coverageRepo{root: root}, pair[0], pair[1]); err != nil || !ok {
			return fail()
		}
	}
	d = proofDefinition{p, ref, path, source, rel, bf.DecisionIssue}
	return d, nil
}

func (d proofDefinition) subject(t proofTrace) evaluation.ComparisonSubject {
	p := d.Program
	return evaluation.ComparisonSubject{Repo: adoptRepo, Brief: p.Brief, Row: p.Row, Version: p.Version, Marked: p.Marked,
		Kind: p.Kind, Fault: p.Fault, Assertion: p.Assertion, Parent: p.Parent, Delivery: p.Delivery, Source: d.Source,
		Ruling: proofRuling, FaultMerge: d.Ref.Merge, CheckDigest: p.CheckDigest, RunnerDigest: proofHash(p),
		CleanDigest: t.Steps[0].InputDigest, FaultDigest: t.Steps[1].InputDigest}
}

func (d proofDefinition) payload() string {
	p := d.Program
	return fmt.Sprintf("Approve DR-fail-first-proof option 1b\nrepo=%s\nbrief=%s@%d\nrow=%s\nkind=%s\nfault=%q\nrunner=%s\ncheck=%s\nparent=%s\ndelivery=%s\nmerge=%s\nreview=%s", adoptRepo, p.Brief, p.Version, p.Row, p.Kind, p.Fault, proofHash(p), p.CheckDigest, p.Parent, p.Delivery, d.Ref.Merge, d.Ref.Review)
}

func (d proofDefinition) authority(root string, s evaluation.ComparisonSubject) (evaluation.ComparisonAuthority, error) {
	var a evaluation.ComparisonAuthority
	reviewers := modelReviewer()
	if !transitionForge || !reviewers.configured() || reviewers.Forge != forgeGitHub {
		return a, fmt.Errorf("comparison needs live authority")
	}
	get := transitionClient
	if get == nil {
		get = rulingForgeClient
	}
	c := get()
	if c == nil {
		return a, fmt.Errorf("missing comparison reader")
	}
	merged, err := adoptReview(c, root, d.Ref.Review, d.Ref.Merge, d.Path, reviewers.Logins)
	if err != nil || merged.IsZero() {
		return a, fmt.Errorf("unconfirmed comparison merge")
	}
	return d.confirmComment(c, s, merged, scanEffectiveConfig().HumanLogins)
}

func (d proofDefinition) confirmComment(c *ghClient, s evaluation.ComparisonSubject, merged time.Time, humans map[string]string) (evaluation.ComparisonAuthority, error) {
	var a evaluation.ComparisonAuthority
	strict := *c
	comments := controlsComments{httpDoer: c.doer, bodies: make(map[string]*bytes.Buffer)}
	strict.doer = comments
	var approved time.Time
	decision := resolveRulingOn(&strict, adoptRepo, decisionRecordStamp{ID: "DR-fail-first-proof", Ruling: d.Ref.URL}, humans, rulingIssueBinding{
		what: "comparison row", rules: func(_ rulingIssue, l rulingLink) bool { return l.Issue == d.Issue },
		subject: func(body, created, _ string) (rulingReason, string) {
			approved, _ = time.Parse(time.RFC3339, created)
			if strings.TrimSuffix(strings.ReplaceAll(body, "\r\n", "\n"), "\n") != d.payload() {
				return rulingRecordNotNamed, "comparison approval differs"
			}
			return rulingOK, ""
		},
	})
	if !decision.Present || decision.Reason != rulingOK || comments.check(d.Ref.URL) != nil || !approved.After(merged) {
		return a, fmt.Errorf("unconfirmed comparison approval")
	}
	return evaluation.ComparisonAuthority{Policy: "1b", Reviewed: s, Approved: s, IndependentReview: true, MappedHuman: true, MergedAt: merged.Unix(), ApprovedAt: approved.Unix(), Approval: d.Ref.URL}, nil
}

func (d proofDefinition) binding(att containerAttestation) string {
	return proofHash([]any{proofRuling, d, att.values()})
}

func (d proofDefinition) replay(root, scratch string, att containerAttestation, image string, timeout time.Duration) (proofTrace, error) {
	if att.version != 1 || att.source != d.Source || att.repo != adoptRepo || att.brief != d.Rel || image != d.Program.Image || timeout <= 0 {
		return proofTrace{}, fmt.Errorf("wrong comparison admission")
	}
	return d.Program.execute(root, scratch, d.binding(att), time.Now().Add(timeout))
}

func (d proofDefinition) cell(t proofTrace, name string) string {
	return failFirstCell(ffShort(d.Program.Parent), baseUnproven, -1, d.Source) + " · comparison=" + d.Source + ":" + proofHash(t.Seal) + " historical=" + evaluation.BaseProofState(t.Parent) + " · delivering=" + ffShort(d.Program.Delivery) + " output=sha256:" + proofHash(t.Seal) + " log=" + name
}

// Neither the opener nor the program can nominate the credited role.
func currentProofWitness(text string, row verifyRow, att containerAttestation, lane, runner string) bool {
	cells := witnessCells(text)
	if len(cells) != witnessCellBase+1 || strings.TrimSpace(cells[0]) != row.ID || witnessCommandOf(text) != row.Command || witnessStateOf(text) != statePass {
		return false
	}
	actor := evaluation.ParseRunnerCell(cells[witnessCellRunner])
	if runner == "" || actor.Identity != strings.TrimSuffix(runner, "[bot]")+"[bot]" || actor.Schema != evaluation.WitnessSchemaV1 || actor.Tree != att.source && actor.Tree != ffShort(att.source) {
		return false
	}
	expected := parseExpect(row.Expect)
	if expected.invalid || expected.exitUndecided() {
		return false
	}
	result := strings.TrimSpace(cells[witnessCellResult])
	prefix := fmt.Sprintf("pass exit=%d sandbox=%s", expected.exitCode, lane)
	return result == prefix || strings.HasPrefix(result, prefix+" service-lane=")
}

// New cells are always holds for legacy readers. A digest is not authority.
// Reproduce the outputs from the frozen inputs, then authenticate each span.
func comparisonCredit(root string, art briefArtifacts, plan protectedPlan, row verifyRow, ff failFirst) bool {
	if ff.Comparison == "" || !transitionForge || plan.Controls != "" || !isObjectID(ff.Head) {
		return false
	}
	rel, ok := relWithin(root, art.Path)
	if !ok {
		return false
	}
	ref, err := proofReference(art.Evidence, row.ID)
	if err != nil || ref.Row == "" {
		return false
	}
	d, err := loadProof(root, ff.Head, rel, plan.Verify, row, ref)
	if err != nil || d.Program.Marked != (plan.Delivery != "") || d.Program.Marked && (d.Program.Parent != plan.DeliveryParent || d.Program.Delivery != plan.Delivery) {
		return false
	}
	head, ok := (coverageRepo{root: root}).ResolveCommit("HEAD")
	if !ok {
		return false
	}
	_, raw, err := readAcceptanceBlob(root, head, rel)
	if err != nil {
		return false
	}
	v, full := briefSectionsOf(string(raw))
	if full != art.Evidence || v != art.Verify {
		return false
	}
	original, err := proofBlob(ordinaryGitCore(root), ff.Head, rel)
	if err != nil {
		return false
	}
	_, before := briefSectionsOf(original)
	if ancestor, err := historyAncestor(coverageRepo{root: root}, ff.Head, head); err != nil || !ancestor {
		return false
	}
	candidate, ok, err := parseBriefFileBytes(rel, raw)
	if err != nil || !ok || candidate.Version != d.Program.Version || candidate.DecisionIssue != d.Issue {
		return false
	}
	if !adoptPreserved(before, full) {
		return false
	}
	tail := strings.TrimPrefix(full, before)
	cc := newCreditContext(art.Path, ff.Head, string(raw))
	var runs []evaluation.ComparisonRun
	var t proofTrace
	var current bool
	spans, eligible := d.admittedSpans(cc, string(raw), tail)
	if !eligible || len(spans) < 2 {
		return false
	}
	for _, sealed := range spans {
		span, att := sealed.span, sealed.att
		var text string
		for _, line := range span {
			if cells := witnessCells(line); len(cells) > witnessCellBase && strings.TrimSpace(cells[0]) == row.ID {
				if text != "" {
					return false
				}
				text = line
			}
		}
		if text == "" {
			continue
		}
		f, ok := failFirstOf(text)
		if !ok || f.Comparison == "" || !currentProofWitness(text, row, att, d.Program.Lane, scanEffectiveConfig().RoleBots["verifier"]) || strings.Contains(before, att.run) {
			return false
		}
		t, err = d.replay(root, "", att, sealed.image, 2*time.Minute)
		if err != nil || strings.TrimSpace(witnessCells(text)[witnessCellBase]) != d.cell(t, f.LogName) {
			return false
		}
		current = f == ff && strings.Contains(plan.Evidence, text)
		runs = append(runs, evaluation.ComparisonRun{Subject: d.subject(t), Approval: ref.URL, Verifier: att.controlAdmission(), AdmittedAt: sealed.admitted.Unix(), Steps: t.Steps})
	}
	if !current || len(runs) != 2 {
		return false
	}
	subject := d.subject(t)
	a, err := d.authority(root, subject)
	return err == nil && evaluation.ComparisonProblem(subject, t.Parent, t.Delivery, a, runs) == ""
}

// Only enrolled rows use the external program. Their reviewed head command
// still runs unchanged. A missing prerequisite aborts instead of falling back.
func prepareProofs(root, verify, evidence, base, delivery, line, image, scratch string, rows []verifyRow, risky map[string]bool, logs *baseOutputLog, timeout time.Duration) (map[string]failFirst, error) {
	out := map[string]failFirst{}
	if !strings.Contains(evidence, proofMarker) {
		return out, nil
	}
	att, ok := parseContainerAttestation(line)
	lane := sandboxContainerNetns
	if image == "" {
		lane = sandboxUnshare
		digest, err := hostProofDigest(root)
		if err != nil {
			return nil, err
		}
		image = digest
	}
	for _, row := range rows {
		if !risky[row.ID] {
			continue
		}
		ref, err := proofReference(evidence, row.ID)
		if err != nil {
			return nil, err
		}
		if ref.Row == "" {
			continue
		}
		if !ok || logs == nil || base == "" || delivery == "" || scratch == "" {
			return nil, fmt.Errorf("comparison requires admitted history, runner and private logs")
		}
		d, err := loadProof(root, att.source, att.brief, verify, row, ref)
		if err != nil || lane != d.Program.Lane || base != d.Program.Parent || delivery != d.Program.Delivery {
			return nil, fmt.Errorf("comparison definition does not match the admitted row")
		}
		t, err := d.replay(root, scratch, att, image, timeout)
		if err != nil {
			return nil, err
		}
		if lane == sandboxUnshare {
			if after, err := hostProofDigest(root); err != nil || after != image {
				return nil, fmt.Errorf("host comparison runner changed")
			}
		}
		data, err := json.Marshal(t.Seal)
		if err != nil {
			return nil, err
		}
		if err := logs.record(row.ID, data); err != nil {
			return nil, err
		}
		entry := logs.rows[row.ID]
		out[row.ID] = failFirst{Base: ffShort(base), Head: d.Source, State: baseUnproven, Exit: -1, Delivering: ffShort(delivery), Comparison: proofHash(t.Seal), Historical: evaluation.BaseProofState(t.Parent), OutputDigest: entry.digest, LogName: entry.name}
	}
	return out, nil
}

func (f failFirst) proofCell() string {
	return failFirstCell(f.Base, baseUnproven, -1, f.Head) + " · comparison=" + f.Head + ":" + f.Comparison + " historical=" + f.Historical + " · delivering=" + f.Delivering + " output=" + f.OutputDigest + " log=" + f.LogName
}

// A host uses the installed interpreter itself as its image. A mutable
// executable in the subject or a path that changes under the reader cannot
// supply the reviewed digest. No executable path is taken from the manifest.
func hostProofDigest(root string) (string, error) {
	name, err := os.Executable()
	if err != nil {
		return "", err
	}
	name, err = filepath.EvalSymlinks(name)
	if err != nil {
		return "", err
	}
	if _, inside := relWithin(root, name); inside {
		return "", fmt.Errorf("runner inside subject")
	}
	before, err := os.Lstat(name)
	if err != nil || !before.Mode().IsRegular() {
		return "", fmt.Errorf("missing installed runner")
	}
	hash, err := sgFileDigest(name)
	after, statErr := os.Lstat(name)
	if err != nil || statErr != nil || !os.SameFile(before, after) || before.ModTime() != after.ModTime() {
		return "", fmt.Errorf("runner changed")
	}
	return "sha256:" + hash, nil
}

// Opening time alone is supplied by the witness. Independently check that
// the dispatcher's actual issue was created after the approved definition.
func proofAdmissionTime(att containerAttestation) (time.Time, error) {
	get := transitionClient
	if get == nil {
		get = rulingForgeClient
	}
	c := get()
	var record struct {
		Created time.Time `json:"created_at"`
		Number  int       `json:"number"`
	}
	if c == nil || att.repo != adoptRepo || !regexp.MustCompile("^[1-9][0-9]*$").MatchString(att.issue) {
		return time.Time{}, fmt.Errorf("unavailable admission")
	}
	raw, status, err := c.get(c.base + "/repos/" + adoptRepo + "/issues/" + att.issue)
	if err != nil || status != 200 || json.Unmarshal(raw, &record) != nil || record.Created.IsZero() || strconv.Itoa(record.Number) != att.issue {
		return time.Time{}, fmt.Errorf("unconfirmed admission")
	}
	return record.Created, nil
}

type proofSpan struct {
	span     []string
	att      containerAttestation
	image    string
	admitted time.Time
}

// A host table ends at its own attestation. Container tables additionally
// require a matched bracket. Neither lane may borrow the other's provenance.
func (d proofDefinition) admittedSpans(cc *creditContext, raw, tail string) ([]proofSpan, bool) {
	if cc.place.verdict != creditCredited {
		return nil, false
	}
	var spans []proofSpan
	if d.Program.Lane == sandboxUnshare {
		for i, line := range cc.lines {
			att, ok := parseContainerAttestation(line)
			if !ok || att.source != d.Source {
				continue
			}
			start := i - 1
			for start >= 0 && strings.TrimSpace(cc.lines[start]) == "" {
				start--
			}
			for start >= 0 && strings.HasPrefix(cc.lines[start], "|") {
				start--
			}
			start++
			if start+2 >= i || strings.Join(cc.lines[start:start+2], "\n") != witnessHeaderFailFirst {
				continue
			}
			block := strings.Join(cc.lines[start:i+1], "\n")
			if !strings.Contains(tail, block) || !strings.Contains(block, " · comparison="+d.Source+":") {
				continue
			}
			if cc.binding(att).verdict != creditCredited || cc.provenanceLines(start+1, i+1).verdict != creditCredited || cc.record(att, line).verdict != creditCredited {
				return nil, false
			}
			at, err := proofAdmissionTime(att)
			if err != nil {
				return nil, false
			}
			spans = append(spans, proofSpan{cc.lines[start:i], att, d.Program.Image, at})
		}
		return spans, true
	}
	if d.Program.Lane != sandboxContainerNetns {
		return nil, false
	}
	for _, b := range bracketChecks(raw) {
		if b.header < 1 || b.bracket <= b.header || b.bracket > len(cc.lines) {
			continue
		}
		span := cc.lines[b.header-1 : b.bracket-1]
		block := strings.Join(cc.lines[b.header-1:b.bracket], "\n")
		if !strings.Contains(tail, block) || !strings.Contains(block, " · comparison="+d.Source+":") {
			continue
		}
		_, line, why := spanOwnLines(span)
		att, ok := parseContainerAttestation(line)
		if !ok || why != "" || cc.credit(b).verdict != creditCredited {
			return nil, false
		}
		m := bracketLineRe.FindStringSubmatch(cc.lines[b.bracket-1])
		if len(m) != 7 {
			return nil, false
		}
		opened, err := parseBracketTime(m[5])
		if err != nil {
			return nil, false
		}
		at, err := proofAdmissionTime(att)
		if err != nil || opened.Before(at) {
			return nil, false
		}
		spans = append(spans, proofSpan{span, att, spanImage(span), at})
	}
	return spans, true
}
