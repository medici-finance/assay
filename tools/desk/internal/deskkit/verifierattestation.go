package deskkit

import (
	"github.com/medici-finance/assay/deskcore/attestation"

	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const VerifierAttestationTitle = attestation.Title
const verifierRecordName = "assay-verifier-attestation.json"

// VerifierAttestationRecord is the file name of a verifier home's local admission
// record, kept in the home's worktree admin dir. deskwt prune reads it, by this one
// name, to hold an admitted home until its Evidence can land.
const VerifierAttestationRecord = verifierRecordName

// VerifierBinding identifies one selected runner against one immutable source.
// This is dispatch provenance, NEVER a Verify result or evidence of execution.
// Checkout pins the line-ending conversion the home was checked out with, so
// admission renders attested blobs from the commit and this record only.
type VerifierBinding = attestation.Binding

// verifierPhase names the admission checkpoint. Before execution every source
// file, the stream index included, must hold its attested bytes; at Evidence
// time the stream index may also carry the attested brief's own lifecycle edit.
type verifierPhase int

const (
	verifierExecution verifierPhase = iota
	verifierEvidence
)

type VerifierReceipt struct {
	Binding VerifierBinding
	Issue   int
	URL     string
	// BriefRoot is local-only routing returned after admission, never part of the issue body.
	BriefRoot string `json:",omitempty"`
	// SourceHome is the admitted deliverable home a version-2 run's Verify rows
	// execute in, returned after admission and local-only like BriefRoot. The
	// executor runs its rows there and refuses any other row root: BriefRoot is
	// the tracking tree, so a root derived from the brief's location would run
	// the rows against a tree the attestation does not name.
	SourceHome string `json:",omitempty"`
	// World is the run-bound prerequisite record admitted with this run
	// (example-stream/50), local-only like BriefRoot and never part of the issue
	// body. Admission rechecks it before rows execute, and landing consumes it.
	World *RunWorld `json:",omitempty"`
	// ToolUpgrade is the desk-tools upgrade an Evidence admission accepted when
	// it rechecked World (#7353). It is never persisted: the landing that was
	// admitted records it in its own landing record (ToolUpgrade.Trailer).
	ToolUpgrade *ToolUpgrade `json:"-"`
	// NpmStaging is the run's admitted npm dependency set (#7572), bound once by
	// StageVerifierNpm and local-only like World. Admission passes over its
	// staged directories only while their bytes hash to its digest; the
	// executor writes that digest on the witness as its Npm-Staging line.
	NpmStaging *NpmStaging `json:",omitempty"`
}
type verifierLocal struct {
	VerifierReceipt
	Home         string
	TrackingHome string `json:",omitempty"`
	Attempted    bool
	// WorldRequired marks a run whose prepare step admits and binds a
	// prerequisite record (example-stream/50). It is set before the stamp is
	// issued, so a run whose admission was held or could not check carries the
	// mark and no World, and row and Evidence admission refuse it. A record
	// without the mark (written by an earlier build) keeps the earlier
	// behaviour: no record, nothing to recheck.
	WorldRequired bool `json:",omitempty"`
}

func verifierDigest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// verifierEnv is the environment for every admission git read: inherited GIT_*
// variables (which can redirect the repository, index, object store, config or
// replace-ref base) and SSH_ASKPASS are dropped by the same filter the verifier
// launch environment uses (withoutInheritedGit), replacement objects are disabled, system
// attributes and system config are ignored, and git may not prompt or run an
// askpass helper, so the reads resolve the dispatched commit's own objects, and
// the index the Verify rows read, in the home itself. An admitted run's rows
// read with the same settings, so a home admission probes is read the same way.
func verifierEnv() []string {
	return append(withoutInheritedGit(os.Environ()), "GIT_NO_REPLACE_OBJECTS=1", "GIT_ATTR_NOSYSTEM=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=")
}

// VerifierReadEnv gives outcome readers the same Git environment as admission.
// A caller cannot redirect a tracking-history read after its source check.
func VerifierReadEnv() []string { return verifierEnv() }

func verifierGitBytes(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "-C", root}, args...)...)
	cmd.Env = verifierEnv()
	return OutputProcess(cmd)
}
func verifierGit(root string, args ...string) (string, error) {
	out, err := verifierGitBytes(root, args...)
	if err != nil {
		return "", Unverifiable("cannot establish verifier source: git "+RedactRemoteArgv(args), err)
	}
	for _, arg := range args {
		if arg == "-z" {
			return string(out), nil
		}
	}
	return strings.TrimSpace(string(out)), nil
}
func verifierRecordPath(root string) (string, error) {
	return verifierGit(root, "rev-parse", "--path-format=absolute", "--git-path", verifierRecordName)
}
func verifierSave(root string, r verifierLocal) error {
	path, err := verifierRecordPath(root)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".attestation-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
func verifierLoad(root string) (verifierLocal, error) {
	var r verifierLocal
	path, err := verifierRecordPath(root)
	if err != nil {
		return r, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return r, Unverifiable("missing original pre-work verifier record: run nonce, repository/source, brief/plan, home and model provenance are unavailable; cannot recover or execute this run", err)
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return r, Unverifiable("unreadable verifier attestation", err)
	}
	return r, nil
}

// walkEvidence visits b's lines, saying which sit in a ## Evidence section (its heading
// included). One walk, so what admission digests and what a landing must not drop are exact
// complements.
func walkEvidence(b []byte, visit func(line string, inEvidence bool)) {
	inEvidence := false
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "## ") {
			inEvidence = strings.TrimSpace(strings.TrimPrefix(line, "## ")) == "Evidence"
		}
		visit(line, inEvidence)
	}
}

// withoutEvidence permits only the Evidence section to change after execution.
// Status lives in the separate stream index; Verify commands and all brief inputs
// remain bound to the dispatched source.
func withoutEvidence(b []byte) []byte {
	var out []string
	walkEvidence(b, func(line string, inEvidence bool) {
		if !inEvidence {
			out = append(out, line)
		}
	})
	return []byte(strings.TrimSpace(strings.Join(out, "\n")))
}

// EvidenceLines returns b's lines with every line outside a ## Evidence section blanked, so
// each line keeps its number.
func EvidenceLines(b []byte) []string {
	var out []string
	walkEvidence(b, func(line string, inEvidence bool) {
		if !inEvidence {
			line = ""
		}
		out = append(out, line)
	})
	return out
}

// SameOutsideEvidence reports whether two copies of a brief carry the same text outside their
// Evidence section, by the same reading the plan digest is taken over.
func SameOutsideEvidence(a, b []byte) bool {
	return string(withoutEvidence(a)) == string(withoutEvidence(b))
}
func verifierLocalCheck(root, brief string, r verifierLocal, phase verifierPhase) error {
	if r.Binding.Version == 2 {
		return verifierCrossRepoCheck(root, brief, r, phase)
	}
	given, home, err := verifierHome(root)
	if err != nil {
		return err
	}
	if home != r.Home || verifierDigest([]byte(home)) != r.Binding.HomeSHA256 {
		return Refused("verifier attestation belongs to a different worktree")
	}
	b := r.Binding
	if b.Version != 1 || len(b.Run) != 64 || len(b.Source) != 40 || b.Repo == "" || b.Brief == "" {
		return Refused("invalid verifier binding")
	}
	if b.Targeted() {
		if why := attestation.PreMergeProblem(b); why != "" {
			return Refused("invalid pre-merge verifier binding: " + why)
		}
	}
	if _, err := hex.DecodeString(b.Run); err != nil {
		return Refused("invalid verifier run identifier")
	}
	if _, err := ModelStampLabels(b.Model, b.Tier); err != nil {
		return err
	}
	checkout, err := parseVerifierCheckout(b.Checkout)
	if err != nil {
		return err
	}
	path := brief
	if !filepath.IsAbs(path) {
		path = filepath.Join(given, path)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	// given is in the home's one spelling (verifierHome); the brief is put in
	// the same one before the two are compared, whatever case the caller used.
	path = verifierSpelling(path)
	rel, err := filepath.Rel(given, path)
	if err != nil {
		return err
	}
	if filepath.ToSlash(rel) != b.Brief {
		return Refused("verifier attestation belongs to a different brief")
	}
	head, err := verifierGit(home, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	branch, err := verifierGit(home, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if head != b.Source || branch != "HEAD" {
		return Refused("verifier requires its attested detached source commit")
	}
	if err := verifierOwnWorkTree(home); err != nil {
		return err
	}
	if err := verifierRowGitReads(home); err != nil {
		return err
	}
	// Admission compares the bytes a Verify row will read, never git's own view
	// of the worktree: index flags, replacement objects, clean filters and the
	// home's own attributes or conversion config can all make that view report
	// no change. Evidence edits target the brief's Evidence section; the stream
	// index is source until Evidence time, when only the attested brief's own
	// row may move. Other outputs belong outside this home.
	if err := verifierNoReplacements(home); err != nil {
		return err
	}
	if err := verifierNoLocalAttributes(home); err != nil {
		return err
	}
	allowed := map[string]bool{b.Brief: true}
	index := filepath.ToSlash(filepath.Join(filepath.Dir(b.Brief), "README.md"))
	if phase == verifierEvidence {
		allowed[index] = true
	}
	// A run with an npm staging record (#7572) has its staged directories passed
	// over by the closure, and only then if their bytes still hash to the
	// recorded digest. Without a record nothing is passed over.
	var staged []string
	if r.NpmStaging != nil {
		staged = r.NpmStaging.stagedDirs()
	}
	if err := verifierSourceClosureStaged(home, b.Source, checkout, allowed, staged); err != nil {
		return err
	}
	if r.NpmStaging != nil {
		if err := verifierNpmCheck(home, b.Source, *r.NpmStaging); err != nil {
			return err
		}
	}
	if phase == verifierEvidence {
		_, nn, _ := r.VerifierReceipt.verifierBriefKey()
		if err := verifierIndexEdit(home, b.Source, index, nn, checkout); err != nil {
			return err
		}
	}

	source, err := verifierGitBytes(home, "cat-file", "blob", b.Source+":"+b.Brief)
	if err != nil {
		return Unverifiable("cannot read attested brief at source", err)
	}
	if verifierDigest(source) != b.BriefSHA256 || verifierDigest(withoutEvidence(source)) != b.PlanSHA256 {
		return Refused("attested source brief digest mismatch")
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if verifierDigest(withoutEvidence(current)) != b.PlanSHA256 {
		return Refused("brief inputs or Verify commands changed since dispatch")
	}
	return nil
}

// PrepareVerifierAttestation persists the nonce BEFORE the first forge write.
func PrepareVerifierAttestation(root, repo, brief, model, tier string) error {
	return PrepareVerifierAttestationAt(root, repo, brief, model, tier, "")
}

// PrepareVerifierAttestationAt repeats the dispatcher's tracking-checkout check
// against the actual brief immediately before preparing a cross-repository run.
func PrepareVerifierAttestationAt(root, repo, brief, model, tier, expectedTrackingRoot string) error {
	if filepath.IsAbs(brief) && !verifierContains(root, brief) {
		return prepareVerifierCrossRepo(root, repo, brief, model, tier, expectedTrackingRoot)
	}
	return prepareVerifierAt(root, repo, brief, model, tier, VerifierHeadTarget{}, nil)
}

// PrepareVerifierHeadAttestationAt prepares a PRE-MERGE run (#7623): the home
// is detached at t.Head, an unmerged change head, rather than at origin/main.
// The run is admitted only when AdmitVerifierHead admits t against f, and the
// binding records t, so every later admission re-reads the change and refuses
// a moved head. Cross-repository runs are refused: a pre-merge target is a
// same-repository change only.
func PrepareVerifierHeadAttestationAt(root, repo, brief, model, tier string, t VerifierHeadTarget, f Forge) error {
	if t.IsZero() {
		return Refused("a pre-merge verifier run needs a target change and head")
	}
	if filepath.IsAbs(brief) && !verifierContains(root, brief) {
		return Refused("a pre-merge verifier run is same-repository only; a cross-repository brief is refused")
	}
	return prepareVerifierAt(root, repo, brief, model, tier, t, f)
}

func prepareVerifierAt(root, repo, brief, model, tier string, t VerifierHeadTarget, f Forge) error {
	desk, _ := RoleAppLogin(DispatcherRole)
	if !verifierAuthority(desk) {
		return Refused("pre-work attestation requires distinct configured desk and verifier actors")
	}
	if !IsAllowedRepo(repo) {
		return Refused("verifier repo outside configured repo set")
	}
	labels, err := ModelStampLabels(model, tier)
	if err != nil {
		return err
	}
	stamp, _ := ModelStampOf(labels)
	given, home, err := verifierHome(root)
	if err != nil {
		return err
	}
	path := brief
	if !filepath.IsAbs(path) {
		path = filepath.Join(given, path)
	}
	path = verifierSpelling(filepath.Clean(path))
	rel, err := filepath.Rel(given, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Refused("verifier brief must be inside its source worktree")
	}
	head, err := verifierGit(home, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if t.IsZero() {
		main, err := verifierGit(home, "rev-parse", "refs/remotes/origin/main")
		if err != nil {
			return err
		}
		if head != main {
			return Refused("fresh verifier source is not origin/main")
		}
	} else {
		if head != t.Head {
			return Refused("fresh pre-merge verifier source is not the target head")
		}
		if err := AdmitVerifierHead(f, repo, t); err != nil {
			return err
		}
	}
	original, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	checkout, err := readVerifierCheckout(home)
	if err != nil {
		return err
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	r := verifierLocal{Home: home, VerifierReceipt: VerifierReceipt{Binding: VerifierBinding{Version: 1, Run: verifierDigest(nonce), HomeSHA256: verifierDigest([]byte(home)), Repo: repo, Source: head, Brief: filepath.ToSlash(rel), BriefSHA256: verifierDigest(original), PlanSHA256: verifierDigest(withoutEvidence(original)), Model: stamp.Model, Tier: stamp.Tier, Checkout: checkout.String(), TargetChange: t.Change, TargetHead: t.Head}}}
	record, err := verifierRecordPath(home)
	if err != nil {
		return err
	}
	if _, err = os.Stat(record); err == nil {
		return Refused("verifier run already prepared; recover this run instead of replacing it")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err = verifierLocalCheck(home, rel, r, verifierExecution); err != nil {
		return err
	}
	return verifierSave(home, r)
}
func verifierBody(b VerifierBinding) string { return attestation.Body(b) }
func verifierAuthority(login string) bool   { return attestationAuthority("verifier")(login) }
func verifierIssue(f Forge, repo ForgeRepo, r verifierLocal) (*Issue, error) {
	return attestationRecord(f, repo, r.Issue, VerifierAttestationTitle+r.Binding.Run, verifierBody(r.Binding), verifierAuthority, "verifier")
}
func verifierRepo(slug string) (ForgeRepo, error) {
	owner, name, ok := strings.Cut(slug, "/")
	if !ok || owner == "" || name == "" {
		return ForgeRepo{}, Refused("invalid verifier repository")
	}
	return ForgeRepo{Owner: owner, Name: name}, nil
}

// IssueVerifierAttestation recovers the persisted run without claims, allocations
// or worker launch. An uncertain create may only be recovered by finding its exact
// nonce; absence is not permission to create a duplicate.
func IssueVerifierAttestation(root string, f Forge) (VerifierReceipt, error) {
	r, err := verifierLoad(root)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if err = verifierLocalCheck(root, r.Binding.Brief, r, verifierExecution); err != nil {
		return r.VerifierReceipt, err
	}
	repo, err := verifierRepo(r.Binding.Repo)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if r.Issue == 0 && r.Attempted {
		hits, e := f.SearchIssues(repo, SearchIssuesInput{Query: r.Binding.Run})
		if e != nil {
			return r.VerifierReceipt, Unverifiable("cannot recover verifier issue creation", e)
		}
		for _, hit := range hits {
			if hit.Title == VerifierAttestationTitle+r.Binding.Run {
				if r.Issue != 0 {
					return r.VerifierReceipt, Refused("duplicate verifier records require reconciliation")
				}
				r.Issue = hit.Number
				r.URL = hit.URL
			}
		}
		if r.Issue == 0 {
			return r.VerifierReceipt, Unverifiable("previous issue creation outcome unknown; retry recovery after the exact run record becomes readable, never create another run to bypass it", nil)
		}
		if err = verifierSave(root, r); err != nil {
			return r.VerifierReceipt, err
		}
	}
	if r.Issue == 0 {
		r.Attempted = true
		if err = verifierSave(root, r); err != nil {
			return r.VerifierReceipt, err
		}
		ref, e := f.FileIssue(repo, IssueInput{Title: VerifierAttestationTitle + r.Binding.Run, Body: verifierBody(r.Binding)})
		if e != nil {
			return r.VerifierReceipt, Unverifiable("verifier issue create outcome uncertain; recover the same run", e)
		}
		if ref.Number <= 0 {
			return r.VerifierReceipt, Unverifiable("verifier issue create returned no target", nil)
		}
		r.Issue = ref.Number
		r.URL = ref.URL
		if err = verifierSave(root, r); err != nil {
			return r.VerifierReceipt, err
		}
	}
	issue, err := verifierIssue(f, repo, r)
	if err != nil {
		return r.VerifierReceipt, err
	}
	labels, _ := ModelStampLabels(r.Binding.Model, r.Binding.Tier)
	if err = ApplyVerifiedModelStamp(f, repo, r.Issue, TargetIssue, labels, verifierAuthority); err != nil {
		return r.VerifierReceipt, err
	}
	if issue.State != "closed" {
		if err = f.CloseIssueTyped(repo, r.Issue, TargetIssue, "completed"); err != nil {
			return r.VerifierReceipt, Unverifiable("cannot close attestation record (not a verification result)", err)
		}
	}
	// The stamp read-back runs before the prepare step binds its record, so it
	// does not require one; row and Evidence admission do.
	return checkVerifierRun(root, r.Binding.Brief, f, verifierExecution, false)
}

// CheckVerifierAttestationWithForge is pre-execution admission: every source
// file, the stream index included, holds its attested bytes.
func CheckVerifierAttestationWithForge(root, brief string, f Forge) (VerifierReceipt, error) {
	return checkVerifierAttestation(root, brief, f, verifierExecution)
}
func checkVerifierAttestation(root, brief string, f Forge, phase verifierPhase) (VerifierReceipt, error) {
	return checkVerifierRun(root, brief, f, phase, true)
}

// checkVerifierRun is admission of one prepared run. requireWorld is false
// only for the stamp read-back inside IssueVerifierAttestation; every
// admission that lets rows execute or Evidence land requires the record a
// marked run's prepare step bound.
func checkVerifierRun(root, brief string, f Forge, phase verifierPhase, requireWorld bool) (VerifierReceipt, error) {
	r, err := verifierLoad(root)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if err = verifierLocalCheck(root, brief, r, phase); err != nil {
		return r.VerifierReceipt, err
	}
	if r.Binding.Targeted() {
		// A pre-merge run (#7623) never lands Evidence or advances lifecycle:
		// the merged-main run is still owed. At every other use point the
		// change is read again, so a moved head voids the admission.
		if phase == verifierEvidence {
			return r.VerifierReceipt, Refused("a pre-merge verifier run never lands Evidence; verify merged main for the Evidence row")
		}
		if err = AdmitVerifierHead(f, r.Binding.Repo, bindingHeadTarget(r.Binding)); err != nil {
			return r.VerifierReceipt, err
		}
	}
	if requireWorld && r.WorldRequired && r.World == nil {
		return r.VerifierReceipt, Refused("verifier run has no admitted prerequisite record (its prepare-step admission was held or could not check); no Verify rows or Evidence admitted; recover with deskdispatch --attest-verifier --root <home>, which re-admits it")
	}
	if r.World != nil {
		if phase == verifierEvidence {
			// Evidence admission is the landing: it alone may accept a desk-tools
			// upgrade, against the pin on the tracking repo's current main, and it
			// returns what it accepted for the landing record (#7353).
			fr, rerr := verifierRepo(r.Binding.Repo)
			if rerr != nil {
				return r.VerifierReceipt, rerr
			}
			host := worldRecheckProbes.withDefaults().Runtime()
			u, werr := r.World.RecheckLanding(worldRecheckProbes, ForgeMainToolPin(f, fr, r.Binding.Repo, host))
			if werr != nil {
				return r.VerifierReceipt, werr
			}
			r.ToolUpgrade = u
		} else if err = r.World.Recheck(worldRecheckProbes); err != nil {
			return r.VerifierReceipt, err
		}
	}
	if r.Issue <= 0 {
		return r.VerifierReceipt, Refused("verifier stamp is pending; no Verify rows admitted")
	}
	repo, err := verifierRepo(r.Binding.Repo)
	if err != nil {
		return r.VerifierReceipt, err
	}
	issue, err := verifierIssue(f, repo, r)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if issue.State != "closed" {
		return r.VerifierReceipt, Refused("pre-work attestation has not completed")
	}
	tl, err := StampTimelineFor(f, repo, r.Issue, TargetIssue)
	if err != nil {
		return r.VerifierReceipt, err
	}
	stamp, state := AttestedModelStampOf(tl, verifierAuthority)
	if state != ModelStamped || stamp.Model != r.Binding.Model || stamp.Tier != r.Binding.Tier {
		return r.VerifierReceipt, Refused("missing or mismatched dispatcher stamp; no Verify rows admitted")
	}
	if r.Binding.Version == 2 {
		r.BriefRoot, r.SourceHome = r.TrackingHome, r.Home
	}
	return r.VerifierReceipt, nil
}
func CheckVerifierAttestation(root, brief string) (VerifierReceipt, error) {
	r, err := verifierLoad(root)
	if err != nil {
		return r.VerifierReceipt, err
	}
	repo, err := verifierRepo(r.Binding.Repo)
	if err != nil {
		return r.VerifierReceipt, err
	}
	f, _, err := ResolveForge(repo, "verifier")
	if err != nil {
		return r.VerifierReceipt, err
	}
	return CheckVerifierAttestationWithForge(root, brief, f)
}
func RecoverVerifierAttestation(root string) (VerifierReceipt, error) {
	r, err := verifierLoad(root)
	if err != nil {
		return r.VerifierReceipt, err
	}
	repo, err := verifierRepo(r.Binding.Repo)
	if err != nil {
		return r.VerifierReceipt, err
	}
	f, _, err := ResolveForge(repo, DispatcherRole)
	if err != nil {
		return r.VerifierReceipt, err
	}
	return IssueVerifierAttestation(root, f)
}
func (r VerifierReceipt) EvidenceBinding() string {
	if r.Binding.Version == 2 {
		return fmt.Sprintf("Verification-Attestation: %s#%d run=%s source-repo=%s source=%s tracking-source=%s brief=%s model=%s tier=%s", r.Binding.Repo, r.Issue, r.Binding.Run, r.Binding.SourceRepo, r.Binding.Source, r.Binding.TrackingSource, r.Binding.Brief, r.Binding.Model, r.Binding.Tier)
	}
	return fmt.Sprintf("Verification-Attestation: %s#%d run=%s source=%s brief=%s model=%s tier=%s", r.Binding.Repo, r.Issue, r.Binding.Run, r.Binding.Source, r.Binding.Brief, r.Binding.Model, r.Binding.Tier)
}
func IsVerifierAttestation(title, author string) bool {
	return strings.HasPrefix(title, VerifierAttestationTitle) && verifierAuthority(author)
}

// ReadVerifierAttestation admits an existing remote record without requiring the
// original local verifier home. Scheduling readers use the same immutable record
// and dispatcher stamp gates as execution and Evidence admission; this is never
// authority to execute rows, land Evidence, or advance lifecycle.
func ReadVerifierAttestation(f Forge, repo ForgeRepo, n int) (VerifierReceipt, error) {
	return readVerifierAttestation(f, repo, n)
}

// The shared validator can consume only these read capabilities. Extending it
// requires an explicit adapter change at compile time, rather than a nil-Forge
// panic or an accidental live request from a prepared observation.
type verifierAttestationReader interface {
	attestationRecordReader
	issueLabelEventReader
	GetIssueTyped(ForgeRepo, int, TargetKind) (*Issue, error)
}

func readVerifierAttestation(f verifierAttestationReader, repo ForgeRepo, n int) (VerifierReceipt, error) {
	r := VerifierReceipt{Issue: n}
	if n <= 0 {
		return r, Refused("verifier attestation number must be positive")
	}
	issue, err := f.GetIssueTyped(repo, n, TargetIssue)
	if err != nil {
		return r, Unverifiable("cannot read verifier attestation", err)
	}
	if issue == nil {
		return r, Refused("missing verifier attestation")
	}
	r.Binding, err = attestation.ParseBody(issue.Body)
	if err != nil {
		return r, Refused("verifier attestation body is not a binding")
	}

	b := r.Binding
	if why := attestation.BindingProblem(b, repo.Slug(), attestation.GeneralV1V2, IsAllowedRepo(b.SourceRepo)); why != "" {
		return r, Refused("invalid verifier attestation binding: " + why)
	}
	if _, err := VerifierSiblingSources(b); err != nil {
		return r, err
	}
	if err := r.CheckEvidenceTarget(b.Brief); err != nil {
		return r, err
	}

	title, body := VerifierAttestationTitle+b.Run, verifierBody(b)
	issue, err = attestationRecordObserved(f, repo, n, issue, title, body, verifierAuthority, "verifier")
	if err != nil {
		return r, err
	}
	if issue.State != "closed" {
		return r, Refused("verifier pre-work attestation has not completed")
	}
	// Keep a consequential current-state read AFTER body provenance. Reusing
	// the initial issue is not permission to admit an edited/reopened record or
	// moved labels. As in StampTimelineFor, current labels are read BEFORE their
	// history. Dispatch and Evidence admission retain their independent reads.
	issue, err = f.GetIssueTyped(repo, n, TargetIssue)
	if err != nil {
		return r, Unverifiable("cannot reconcile verifier attestation", err)
	}
	if err := attestationTarget(issue, title, body, verifierAuthority, "verifier"); err != nil {
		return r, err
	}
	if issue.State != "closed" {
		return r, Refused("verifier pre-work attestation has not completed")
	}
	tl, err := stampTimelineForIssue(f, repo, n, issue)
	if err != nil {
		return r, err
	}
	facts := make([]attestation.LabelEvent, 0, len(tl.Events))
	for _, e := range tl.Events {
		facts = append(facts, attestation.LabelEvent{Label: e.Name, Removed: e.Removed, Authority: verifierAuthority(e.AppliedBy)})
	}
	model, tier, why := attestation.Stamp(tl.Present, facts)
	if why != "" || model != b.Model || tier != b.Tier {
		return r, Refused("missing or mismatched dispatcher verifier stamp")
	}

	r.URL = issue.URL
	return r, nil
}

// CheckVerifierEvidence reuses pre-work admission at landing time, after the
// verifier's edit to the attested brief's Evidence section, and binds the
// landing target to the attested brief: an attestation for one brief never
// admits Evidence, a stream-index edit or an outcome record for another. Only
// at this phase may the home's stream index differ from its attested bytes,
// and then only in the attested brief's own row's lifecycle cells (the
// row-scoped landing writes them); execution-phase admission refuses any
// stream-index change.
func CheckVerifierEvidence(root, repo, target string) (VerifierReceipt, error) {
	return CheckVerifierEvidenceWithForge(root, repo, target, nil)
}

// CheckVerifierEvidenceWithForge is CheckVerifierEvidence against f; a nil f
// resolves the verifier's own forge.
func CheckVerifierEvidenceWithForge(root, repo, target string, f Forge) (VerifierReceipt, error) {
	if root == "" {
		root = "."
	}
	r, err := verifierLoad(root)
	if err != nil {
		record, perr := verifierRecordPath(root)
		if _, serr := os.Stat(record); perr != nil || serr != nil {
			return r.VerifierReceipt, Refused("no pre-work verifier attestation at " + root + "; land Evidence with --root naming the dispatched verifier home, not the desk checkout, and never dispatch another run to obtain one")
		}
		return r.VerifierReceipt, err
	}
	if r.Binding.Repo != repo {
		return r.VerifierReceipt, Refused("evidence repository differs from attested run")
	}
	if err := r.VerifierReceipt.CheckEvidenceTarget(target); err != nil {
		return r.VerifierReceipt, err
	}
	if f == nil {
		fr, err := verifierRepo(r.Binding.Repo)
		if err != nil {
			return r.VerifierReceipt, err
		}
		if f, _, err = ResolveForge(fr, "verifier"); err != nil {
			return r.VerifierReceipt, err
		}
	}
	return checkVerifierAttestation(root, r.Binding.Brief, f, verifierEvidence)
}

// verifierBriefKey returns the attested brief's <stream> and <NN> when it sits
// at docs/streams/<stream>/brief-<NN>-*.md.
func (r VerifierReceipt) verifierBriefKey() (stream, nn string, ok bool) {
	dir, base := path.Split(CleanRepoPath(r.Binding.Brief))
	stream, ok = strings.CutPrefix(strings.TrimSuffix(dir, "/"), "docs/streams/")
	if !ok || stream == "" || strings.Contains(stream, "/") || !isBriefFileName(base) {
		return "", "", false
	}
	nn, _, _ = strings.Cut(strings.TrimPrefix(base, "brief-"), "-")
	return stream, nn, true
}

// CheckEvidenceTarget admits only the attested brief itself, its stream index,
// a verify-outcome record keyed to that brief's <stream>/<NN>, or a file directly in
// that brief's own records directory.
func (r VerifierReceipt) CheckEvidenceTarget(target string) error {
	t, brief := CleanRepoPath(target), CleanRepoPath(r.Binding.Brief)
	if t == "" || brief == "" || strings.HasPrefix(t, "/") || strings.HasPrefix(t, "../") {
		return Refused("Evidence target " + target + " is not bound to the attested brief")
	}
	if t == brief || t == path.Join(path.Dir(brief), "README.md") {
		return nil
	}
	if rest, ok := strings.CutPrefix(t, OutcomeRecordsDir+"/"); ok {
		recStream, file, _ := strings.Cut(rest, "/")
		recNN, _, _ := strings.Cut(file, "-")
		if stream, nn, ok := r.verifierBriefKey(); ok && recStream == stream && recNN == nn && !strings.Contains(file, "/") {
			return nil
		}
	}
	if _, nn, ok := r.verifierBriefKey(); ok && path.Dir(t) == path.Join(path.Dir(brief), "records", nn) && path.Ext(t) == ".json" {
		return nil
	}
	return Refused("Evidence target " + target + " is not bound to the attested brief " + r.Binding.Brief)
}

// CheckEvidenceContent refuses a landing that would change the attested brief's
// inputs, and binds a stream-index landing to the attested brief's own row:
// rows names the index rows the landing may touch, and each must be that row.
func (r VerifierReceipt) CheckEvidenceContent(target string, content []byte, rows []string) error {
	if r.Binding.Brief == "" {
		return nil
	}
	t, brief := CleanRepoPath(target), CleanRepoPath(r.Binding.Brief)
	if t == brief && verifierDigest(withoutEvidence(content)) != r.Binding.PlanSHA256 {
		return Refused("Evidence landing would change attested brief inputs or Verify commands")
	}
	if t == path.Join(path.Dir(brief), "README.md") {
		_, nn, ok := r.verifierBriefKey()
		if !ok || len(rows) == 0 {
			return Refused("stream-index landing for an attested run must name the attested brief's row")
		}
		for _, row := range rows {
			if strings.TrimSpace(row) != nn {
				return Refused("stream-index row " + row + " is not the attested brief's row " + nn)
			}
		}
	}
	return nil
}

// CheckObservedBrief binds a scheduling reader's immutable source bytes to the
// exact original brief and plan admitted before this verifier run.
func (r VerifierReceipt) CheckObservedBrief(content []byte) error {
	if verifierDigest(content) != r.Binding.BriefSHA256 || verifierDigest(withoutEvidence(content)) != r.Binding.PlanSHA256 {
		return Refused("attested source brief digest mismatch")
	}
	return nil
}

// CheckVerifierSourceTree establishes unchanged source bytes for a scheduling
// hold that has no wake receipt. It reuses admission's tree/checkout checks;
// HEAD identity alone says nothing about modified, ignored or untracked bytes.
func CheckVerifierSourceTree(root, source string) error {
	checkout, err := readVerifierCheckout(root)
	if err != nil {
		return err
	}
	if err := verifierNoReplacements(root); err != nil {
		return err
	}
	if err := verifierNoLocalAttributes(root); err != nil {
		return err
	}
	return verifierSourceClosure(root, source, checkout, nil)
}

// VerifierEvidenceBindings returns real binding lines inside Evidence. Fenced
// examples and mentions elsewhere never establish an Evidence run. Shared by
// outcome admission and queue scheduling so the two read the same contract.
func VerifierEvidenceBindings(content []byte) []string {
	var lines []string
	inEvidence, fence := false, ""
	fenceLine := regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	for _, line := range strings.Split(string(content), "\n") {
		if match := fenceLine.FindStringSubmatch(line); match != nil {
			if fence == "" {
				fence = match[1]
			} else if match[1][0] == fence[0] && len(match[1]) >= len(fence) && strings.TrimSpace(match[2]) == "" {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inEvidence = strings.TrimSpace(strings.TrimPrefix(line, "## ")) == "Evidence"
		}
		line = strings.TrimRight(line, " \t\r")
		if inEvidence && strings.HasPrefix(line, "Verification-Attestation: ") {
			lines = append(lines, line)
		}
	}
	return lines
}

// worldRecheckProbes is the probe set admission rechecks a bound RunWorld with.
// Tests replace it; production reads local state only.
var worldRecheckProbes PreflightProbes

// RequireVerifierWorld marks a prepared run as one whose prepare step binds a
// prerequisite record. The shipped prepare path calls it BEFORE the stamp is
// issued, so no closed stamp from that path is admissible without a bound
// record. It is idempotent.
func RequireVerifierWorld(home string) error {
	r, err := verifierLoad(home)
	if err != nil {
		return err
	}
	if r.WorldRequired {
		return nil
	}
	r.WorldRequired = true
	return verifierSave(home, r)
}

// BindVerifierWorld persists w as the prepared run's prerequisite record. A
// run already bound to a different record refuses: the record is admitted
// once, and a changed world is a new run, never a silent rebind.
func BindVerifierWorld(home string, w RunWorld) (VerifierReceipt, error) {
	r, err := verifierLoad(home)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if r.World != nil {
		if r.World.Digest() != w.Digest() {
			return r.VerifierReceipt, Refused("verifier run is already bound to a different prerequisite record; re-admit a new run")
		}
		return r.VerifierReceipt, nil
	}
	r.World = &w
	if err = verifierSave(home, r); err != nil {
		return r.VerifierReceipt, err
	}
	return r.VerifierReceipt, nil
}

// PlanVerifierAttestation validates the existing local binding without forge access.
func PlanVerifierAttestation(root, brief string) error {
	r, err := verifierLoad(root)
	if err != nil {
		return err
	}
	if brief == "" {
		brief = r.Binding.Brief
	}
	return verifierLocalCheck(root, brief, r, verifierExecution)
}

// VerifierSiblingSources decodes a binding's further sibling sources (#4876),
// each in the configured repository set, as an outcome record's input.
func VerifierSiblingSources(b VerifierBinding) (map[string]string, error) {
	siblings, err := attestation.ParseSiblingSources(b.SiblingSources)
	if err != nil {
		return nil, Refused("invalid verifier attestation binding: " + err.Error())
	}
	for repo := range siblings {
		if !IsAllowedRepo(repo) {
			return nil, Refused("invalid verifier attestation binding: sibling source " + repo + " is outside the configured repository set")
		}
	}
	return siblings, nil
}
