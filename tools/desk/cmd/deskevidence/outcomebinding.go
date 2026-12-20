package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

var outcomeEvidenceBindingFn = validateOutcomeEvidenceBinding
var outcomeObservationBindingFn = validateOutcomeObservationBinding

// A cross-repository receipt binds a conservative whole-deliverable commit
// input as well as the tracking repository's ordinary file inputs. Old readers
// do not recognize repo-source keys and therefore cannot claim unchangedness.
func admittedOutcomeReceipt(raw []byte, root string, fg deskkit.Forge, fr deskkit.ForgeRepo, branch string, receipt deskkit.VerifierReceipt) ([]byte, error) {
	if receipt.Binding.Version != 2 {
		return outcomeReceiptFn(raw, root, fg, fr, branch, receipt.Binding.Source)
	}
	var record deskkit.WakeReceipt
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	if !record.IsFailedOrBlocked() {
		return raw, nil
	}
	if record.Schema == deskkit.SchemaWakeV1 {
		if err := deskkit.CheckSuppliedReceipt(record); err != nil {
			return nil, err
		}
		return raw, nil
	}
	b := receipt.Binding
	landed, err := fg.ReadFile(fr, deskkit.ReadFileInput{File: b.Brief, Ref: branch})
	if err != nil {
		return nil, err
	}
	if kerr := plainFileRead(landed, fr, b.Brief, branch, "the outcome receipt's landed brief", true); kerr != nil {
		return nil, kerr
	}
	tree, err := newGitOutcomeTree(root, b.TrackingSource)
	if err != nil {
		return nil, err
	}
	siblings, err := deskkit.VerifierSiblingSources(b)
	if err != nil {
		return nil, err
	}
	return deskkit.BuildOutcomeRecord(raw, deskkit.OutcomeReceiptInput{
		BriefPath: b.Brief, LandedBrief: landed.Content, ToolVersion: deskkit.ReleaseTagOrDev(),
		Repo: b.Repo, SourceRepo: b.SourceRepo, Source: b.Source, SiblingSources: siblings,
	}, tree)
}

// admittedRunComplete is the receipt-completeness clause every NEW outcome record
// carries, whether it names landed Evidence (validateOutcomeEvidenceBinding) or
// withholds it (checkOutcomeOnly): the admitted binding names this repo and a brief,
// a full hex source and run, an issue, and a brief the receipt admits as its
// Evidence target. One function, so the two record kinds cannot drift apart.
func admittedRunComplete(fr deskkit.ForgeRepo, receipt deskkit.VerifierReceipt) error {
	b := receipt.Binding
	if b.Repo != fr.Slug() || b.Brief == "" || len(b.Source) != 40 || len(b.Run) != 64 || receipt.Issue < 1 {
		return deskkit.Refused("refused: outcome record has no complete admitted Evidence run")
	}
	for _, value := range []string{b.Source, b.Run} {
		if _, err := hex.DecodeString(value); err != nil {
			return deskkit.Refused("refused: outcome record has an invalid Evidence revision or run")
		}
	}
	return receipt.CheckEvidenceTarget(b.Brief)
}

// outcomeEvidenceInRoot makes an outcome record's Evidence commit readable in a
// cross-repository read root before anything reads it locally. That root is the
// verifier's own tracking clone, cut at the admitted tracking source; the
// Evidence then lands through the forge, so the clone's object store never
// holds the commit the record names. Both local reads of it, the Evidence
// binding (gitShowAt) and the observation's input shape (newGitOutcomeTree),
// would otherwise refuse every cross-repository record. The landed
// repository's main and the landing branch are fetched into the same private
// refs the landed closure uses (landedBaseline), so nothing another worktree
// reads moves. A same-repository root is left exactly as it is.
func outcomeEvidenceInRoot(root string, receipt deskkit.VerifierReceipt, fr deskkit.ForgeRepo, branch, sha string) error {
	if receipt.Binding.Version != 2 || len(sha) != 40 {
		return nil // the binding itself refuses a malformed sha
	}
	if _, err := hex.DecodeString(sha); err != nil || localCommit(root, sha) {
		return nil
	}
	if _, err := landedBaselineFn(root, receipt, fr, branch); err != nil {
		return err
	}
	if !localCommit(root, sha) {
		return deskkit.Unverifiable("could-not-check: the outcome record's Evidence commit "+sha+
			" is not on "+fr.Slug()+" main or "+branch, nil)
	}
	return nil
}

func localCommit(root, sha string) bool {
	return outcomeGit(root, "cat-file", "-e", sha+"^{commit}").Run() == nil
}

// checkEvidenceSHA refuses a record sha that cannot name an Evidence commit.
func checkEvidenceSHA(sha string) error {
	if _, err := hex.DecodeString(sha); err != nil || sha == "" {
		return deskkit.Refused("refused: outcome record has an invalid Evidence revision or run")
	}
	if len(sha) != 40 {
		return deskkit.Refused("refused: outcome record must name the full Evidence commit SHA")
	}
	return nil
}

// An outcome may hold future verification work. Admission alone does not prove
// that this run's Evidence landed: its earlier write may have been refused.
// Read both the named commit and target branch before publishing a new receipt.
func validateOutcomeEvidenceBinding(root string, fg deskkit.Forge, fr deskkit.ForgeRepo, branch string, receipt deskkit.VerifierReceipt, sha string) error {
	b := receipt.Binding
	if err := admittedRunComplete(fr, receipt); err != nil {
		return err
	}
	if err := checkEvidenceSHA(sha); err != nil {
		return err
	}
	atCommit, err := gitShowAt(root, sha, b.Brief)
	if err != nil {
		return deskkit.Unverifiable("cannot read the outcome record's Evidence commit", err)
	}
	landed, err := fg.ReadFile(fr, deskkit.ReadFileInput{File: b.Brief, Ref: branch})
	if err != nil {
		return deskkit.Unverifiable("cannot read landed Evidence for the outcome record", err)
	}
	if kerr := plainFileRead(landed, fr, b.Brief, branch, "the outcome record's landed Evidence", true); kerr != nil {
		return kerr
	}
	if !landed.Exists || !bytes.Equal(atCommit, landed.Content) {
		return deskkit.Refused("refused: outcome record does not name the Evidence as landed on its target branch")
	}
	if err := receipt.CheckEvidenceContent(b.Brief, atCommit, nil); err != nil {
		return err
	}
	// The binding must be a real line inside Evidence, not a mention in Context,
	// a code example, or a previous run's stamp. Historical Evidence is allowed
	// alongside it, but cannot substitute for this exact admitted run.
	for _, line := range deskkit.VerifierEvidenceBindings(atCommit) {
		if line == receipt.EvidenceBinding() {
			return nil
		}
	}
	return deskkit.Refused("refused: outcome record has no landed Evidence for the current admitted run; land the Evidence successfully before writing its outcome")
}

// Supplied receipts must obey the same observed-input contract as derived ones.
// Keep the Evidence commit binding and landed brief hash, while preventing a
// later repair from being substituted for the admitted observation's inputs.
func validateOutcomeObservationBinding(root string, fg deskkit.Forge, fr deskkit.ForgeRepo, branch string, receipt deskkit.VerifierReceipt, outcome deskkit.WakeReceipt) error {
	if !outcome.IsFailedOrBlocked() || outcome.WakePredicate != deskkit.WakeRelevantInputChanged {
		return nil
	}
	if err := validateOutcomeInputShape(root, receipt, outcome.SHA); err != nil {
		return err
	}
	observed := outcome
	observed.Schema = "" // rederive even a caller-supplied complete receipt
	raw, err := json.Marshal(observed)
	if err != nil {
		return err
	}
	expected, err := admittedOutcomeReceipt(raw, root, fg, fr, branch, receipt)
	if err != nil {
		return err
	}
	var binding deskkit.WakeReceipt
	if err := json.Unmarshal(expected, &binding); err != nil {
		return err
	}
	// Retain the supplied tool-version contract; the new binding concerns
	// observed deliverables and the Evidence brief, not a tool upgrade.
	binding.Inputs["tool"] = outcome.ToolVersion
	if !maps.Equal(outcome.Inputs, binding.Inputs) {
		return deskkit.Refused("refused: outcome receipt inputs do not describe the admitted observation and landed Evidence")
	}
	return nil
}

// Scope keys retain absence and membership at the observation. Changed
// membership/kinds between Source and Evidence still require a new admission.
// The one exemption is another brief's outcome record that landed after Source
// in the shared record directory (foreignRecordsHidden, #9439).
func validateOutcomeInputShape(root string, receipt deskkit.VerifierReceipt, evidenceSHA string) error {
	source, err := newGitOutcomeTree(root, receipt.BriefSource())
	if err != nil {
		return err
	}
	evidence, err := newGitOutcomeTree(root, evidenceSHA)
	if err != nil {
		return err
	}
	sourceBrief, err := source.ReadFile(receipt.Binding.Brief)
	if err != nil {
		return deskkit.Unverifiable("cannot read observed input declarations", err)
	}
	evidenceBrief, err := evidence.ReadFile(receipt.Binding.Brief)
	if err != nil {
		return deskkit.Unverifiable("cannot read Evidence input declarations", err)
	}
	sourceDecl, err := deskkit.BriefDeclaredFiles(string(sourceBrief))
	if err != nil {
		return err
	}
	evidenceDecl, err := deskkit.BriefDeclaredFiles(string(evidenceBrief))
	if err != nil {
		return err
	}
	// Sibling-repository declarations never resolve against this tree; the
	// set itself must not change between Source and Evidence.
	sourceLocal, sourceSiblings := deskkit.SplitSiblingDeclarations(sourceDecl)
	evidenceLocal, evidenceSiblings := deskkit.SplitSiblingDeclarations(evidenceDecl)
	before, err := deskkit.ResolveDeclaredScope(sourceLocal, source)
	if err != nil {
		return err
	}
	after, err := deskkit.ResolveDeclaredScope(evidenceLocal, foreignRecordsHidden{evidence, source, briefRecordKey(receipt.Binding.Brief)})
	if err != nil {
		return err
	}
	// Other PRs' new changelog fragments are not this brief's change (#9442).
	if err := hideNewFragments(&after, evidenceLocal, evidence, source); err != nil {
		return err
	}
	changed := func() error {
		return deskkit.Refused("refused: declared deliverables changed shape between admitted Source and Evidence; fresh independent verification on the current target branch is required before recording an outcome")
	}
	slices.Sort(sourceSiblings)
	slices.Sort(evidenceSiblings)
	if !maps.Equal(before.Shapes, after.Shapes) || !slices.Equal(sourceSiblings, evidenceSiblings) {
		return changed()
	}
	return nil
}

// outcomeRecordNameRe is a record file's name under OutcomeRecordsDir/<stream>/, as
// outcomerecord.RecordName writes it: <NN>-<YYYYMMDDTHHMMSSZ>-<digest12>.json.
var outcomeRecordNameRe = regexp.MustCompile(`^([0-9]+[a-z]?)-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{12}\.json$`)

// briefFileNumRe is the <NN> of a brief-<NN>-<slug>.md file name.
var briefFileNumRe = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)

// briefRecordKey is the normalised <stream>/<NN> key of the brief at briefPath, or ""
// when the path is not a docs/streams/<stream>/brief-<NN>-*.md file.
func briefRecordKey(briefPath string) string {
	if !isBriefFile(briefPath) {
		return ""
	}
	m := briefFileNumRe.FindStringSubmatch(path.Base(briefPath))
	if m == nil {
		return ""
	}
	return briefKey(path.Base(path.Dir(briefPath)) + "/" + m[1])
}

// outcomeRecordKey is the normalised brief key a verify-outcome record path belongs
// to, or "" when p is not a record file directly under OutcomeRecordsDir/<stream>/.
func outcomeRecordKey(p string) string {
	rest, ok := strings.CutPrefix(p, deskkit.OutcomeRecordsDir+"/")
	if !ok || path.Clean(p) != p {
		return ""
	}
	stream, name, ok := strings.Cut(rest, "/")
	if !ok || strings.Contains(name, "/") {
		return ""
	}
	m := outcomeRecordNameRe.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return briefKey(stream + "/" + m[1])
}

// foreignRecordsHidden is the Evidence tree as the shape comparison reads it (#9439).
// The verify-outcome record directory is shared by every brief: each landing adds a
// record there, so a brief declaring that directory would otherwise see its shape
// change whenever ANY brief lands an outcome between Source and Evidence, and no fresh
// run could ever outpace that. Its listings omit exactly the records that are another
// brief's (a well-formed record name keyed to a different brief) AND were absent at
// Source. Everything else keeps the exact comparison: a record observed at Source that
// is removed or changes kind, this brief's own new record, any non-record member, and
// every literal declaration's kind (PathKind is not filtered).
type foreignRecordsHidden struct {
	evidence deskkit.OutcomeTree
	source   deskkit.OutcomeTree
	ownKey   string
}

func (t foreignRecordsHidden) PathKind(rel string) (string, error) { return t.evidence.PathKind(rel) }

func (t foreignRecordsHidden) ReadFile(rel string) ([]byte, error) { return t.evidence.ReadFile(rel) }

func (t foreignRecordsHidden) ListFiles(rel string) ([]string, error) {
	all, err := t.evidence.ListFiles(rel)
	if err != nil || t.ownKey == "" {
		return all, err
	}
	kept := make([]string, 0, len(all))
	for _, f := range all {
		if key := outcomeRecordKey(f); key != "" && key != t.ownKey {
			kind, err := t.source.PathKind(f)
			if err != nil {
				return nil, err
			}
			if kind == "" {
				continue
			}
		}
		kept = append(kept, f)
	}
	return kept, nil
}

// Cross-repository delivery joins must also belong to the observed source,
// rather than merely to a newer default branch at Evidence landing time.
// Each bound sibling repository's delivery PRs answer to that sibling's own
// admitted source (#4876), never to another repository's.
func checkAdmittedDeliveryPRs(fg deskkit.Forge, receipt deskkit.VerifierReceipt, facts joinFacts) error {
	if receipt.Binding.Version != 2 {
		return nil
	}
	sources, err := deskkit.VerifierSiblingSources(receipt.Binding)
	if err != nil {
		return err
	}
	sources[receipt.Binding.SourceRepo] = receipt.Binding.Source
	for _, entry := range facts.Entries {
		source := ""
		for bound, commit := range sources {
			if strings.EqualFold(entry.Repo, bound) {
				source = commit
			}
		}
		if source == "" {
			continue
		}
		// A merge commit that IS the admitted source is contained in it: the compare
		// would say "identical". Full ids only (sameCommit), never a prefix.
		if sameCommit(entry.MergeSHA, source) {
			continue
		}
		repo, _ := entryForgeRepo(entry.Repo)
		compared, err := fg.CompareRefs(repo, entry.MergeSHA, source)
		if err != nil {
			return deskkit.Unverifiable("cannot compare delivery PR with admitted deliverable source", err)
		}
		if compared == nil || (compared.Status != "identical" && compared.Status != "ahead") {
			return deskkit.Refused(fmt.Sprintf("delivery PR is not in the admitted deliverable source: %s merge %s is not contained in %s@%s; fetch that root's origin/main before preparing the run", entry.Repo, entry.MergeSHA, entry.Repo, source))
		}
	}
	return nil
}
