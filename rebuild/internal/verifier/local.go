package verifier

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	gitrepo "github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
)

const recordName = "assay-verifier-attestation.json"

// record is the copy of the attestation that lies in the git directory of the run's home.
type record struct {
	Receipt
	Home          string
	TrackingHome  string `json:",omitempty"`
	Attempted     bool   // the forge record may exist although its number is not known
	WorldRequired bool   `json:",omitempty"`

	landing bool   // the run is over and its Evidence is to land
	upgrade string // the release trailer that the landing then carries
}

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

func load(root string) (r record, err error) {
	path, err := gitPath(root, recordName)
	if err != nil {
		return r, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return r, kit.Unverifiable("missing original pre-work verifier record: run nonce, repository/source, brief/plan, home and model provenance "+
			"are unavailable; cannot recover or execute this run", err)
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return r, kit.Unverifiable("unreadable verifier attestation", err)
	}
	return r, nil
}

func (r record) save(root string) error {
	path, err := gitPath(root, recordName)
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
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (b Binding) premergeProblem() string {
	switch {
	case !b.targeted():
		return ""
	case b.Version != 1:
		return "a pre-merge binding must be a same-repository (version 1) binding"
	case b.TargetChange <= 0:
		return "a pre-merge binding needs a positive change number"
	case !commit40.MatchString(b.TargetHead):
		return "a pre-merge binding's head is not a 40-hex commit"
	case b.TargetHead != b.Source:
		return "a pre-merge binding's head is not its bound source commit"
	}
	return ""
}

const elsewhere = "verifier attestation belongs to a different worktree"

// check refuses a home that is not, in every file, as the run was dispatched.
func (r record) check(root, brief string) error {
	if r.Binding.Version == 2 {
		return r.checkCrossRepo(root, brief)
	}
	given, home, err := locate(root)
	if err != nil {
		return err
	}
	b := r.Binding
	if home != r.Home || kit.Sha256Hex([]byte(home)) != b.HomeSHA256 {
		return kit.Refused(elsewhere)
	}
	if b.Version != 1 || len(b.Run) != 64 || len(b.Source) != 40 || b.Repo == "" || b.Brief == "" {
		return kit.Refused("invalid verifier binding")
	}
	if why := b.premergeProblem(); why != "" {
		return kit.Refused("invalid pre-merge verifier binding: " + why)
	}
	if _, err := hex.DecodeString(b.Run); err != nil {
		return kit.Refused("invalid verifier run identifier")
	}
	if _, err := change.Dispatched.Labels(b.Model, b.Tier); err != nil {
		return err
	}
	c, err := parseConversion(b.Checkout)
	if err != nil {
		return err
	}
	file := brief
	if !filepath.IsAbs(file) {
		file = filepath.Join(given, file)
	}
	if file, err = filepath.EvalSymlinks(file); err != nil {
		return err
	}
	file = spelling(file)
	rel, err := filepath.Rel(given, file)
	if err != nil {
		return err
	}
	if filepath.ToSlash(rel) != b.Brief {
		return kit.Refused("verifier attestation belongs to a different brief")
	}
	if err := checkHome(home, b.Source); err != nil {
		return err
	}
	var staged []string
	if r.NpmStaging != nil {
		staged = r.NpmStaging.dirs()
	}
	index, allowed := path.Join(path.Dir(b.Brief), "README.md"), []string{b.Brief}
	if r.landing {
		allowed = append(allowed, index)
	}
	if err := closure(home, b.Source, c, allowed, staged); err != nil {
		return err
	}
	if r.NpmStaging != nil {
		if err := r.NpmStaging.check(home, b.Source); err != nil {
			return err
		}
	}
	if r.landing {
		if err := b.ownRowOnly(home, index, c); err != nil {
			return err
		}
	}
	source, err := gitBytes(home, "cat-file", "blob", b.Source+":"+b.Brief)
	if err != nil {
		return kit.Unverifiable("cannot read attested brief at source", err)
	}
	if err := b.SameBrief(source); err != nil {
		return err
	}
	current, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if b.SamePlan(current) != nil {
		return kit.Refused("brief inputs or Verify commands changed since dispatch")
	}
	return nil
}

// checkHome refuses a home that is not detached at the commit, or in which a Verify row would read something else.
func checkHome(home, commit string) error {
	head, err := git(home, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	branch, err := git(home, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if head != commit || branch != "HEAD" {
		return kit.Refused("verifier requires its attested detached source commit")
	}
	for _, check := range []func(string) error{ownWorkTree, rowGitReads, noReplacements, noLocalAttributes} {
		if err := check(home); err != nil {
			return err
		}
	}
	return nil
}

func (r record) checkCrossRepo(root, brief string) error {
	b := r.Binding
	if b.SourceRepo == "" || b.TrackingSource == "" || b.TrackingHomeSHA256 == "" || r.TrackingHome == "" || b.TrackingCheckout == "" {
		return kit.Unverifiable("cross-repository verifier record lacks tracking/source repository, revision, checkout or home provenance; "+
			"original run cannot be reconstructed", nil)
	}
	_, home, err := locate(root)
	if err != nil {
		return err
	}
	if home != r.Home || kit.Sha256Hex([]byte(home)) != b.HomeSHA256 {
		return kit.Refused(elsewhere)
	}
	if err := checkIdentity(home, b.SourceRepo); err != nil {
		return err
	}
	_, tracking, err := locate(r.TrackingHome)
	if err != nil {
		return err
	}
	if tracking != r.TrackingHome || kit.Sha256Hex([]byte(tracking)) != b.TrackingHomeSHA256 || contains(home, tracking) || contains(tracking, home) {
		return kit.Refused("tracking checkout differs from the attested isolated home")
	}
	if err := checkIdentity(tracking, b.Repo); err != nil {
		return err
	}
	if err := mayName(b.Repo, b.SourceRepo); err != nil {
		return err
	}
	if strings.EqualFold(b.Repo, b.SourceRepo) {
		return kit.Refused("cross-repository binding names only one repository")
	}
	siblings, err := b.Siblings()
	if err != nil {
		return err
	}
	for repo := range siblings {
		if err := mayName(b.Repo, repo); err != nil {
			return err
		}
	}
	repos, err := Deliverables(tracking, b.TrackingSource, b.Brief)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(repos, func(repo string) bool { return strings.EqualFold(repo, b.SourceRepo) }) {
		return kit.Refused("immutable tracking brief does not declare the bound deliverable repository")
	}
	if err := checkHome(home, b.Source); err != nil {
		return err
	}
	c, err := parseConversion(b.Checkout)
	if err != nil {
		return err
	}
	if err := closure(home, b.Source, c, nil, nil); err != nil {
		return err
	}
	// The brief's own checkout is judged like the home of a run in one repository.
	r.Home, r.TrackingHome = tracking, ""
	r.Binding.Version, r.Binding.Source, r.Binding.SiblingSources = 1, b.TrackingSource, ""
	r.Binding.HomeSHA256, r.Binding.Checkout = b.TrackingHomeSHA256, b.TrackingCheckout
	return r.check(tracking, brief)
}

// mayName refuses to write down a repository where more people can read it than can read that repository.
func mayName(tracking, source string) error {
	exposure := []kit.Visibility{kit.VisibilityPrivate, kit.VisibilityInternal, kit.VisibilityPublic}
	t, s := slices.Index(exposure, kit.RepoVisibility(tracking)), slices.Index(exposure, kit.RepoVisibility(source))
	if t < 0 || s < 0 || t > s {
		return kit.Refused("verifier tracking destination cannot publish the deliverable repository binding")
	}
	return nil
}

// Order is what a new run is prepared for.
type Order struct {
	Home, Repo, Brief, Model, Tier string
	TrackingRoot                   string // where a brief of another repository must lie
	Target                         HeadTarget
}

// Prepare writes the record of a new run into its home. The forge is read only for a run before the merge.
func Prepare(o Order, f forge.Forge) error {
	otherRepo := filepath.IsAbs(o.Brief) && !contains(o.Home, o.Brief)
	if o.Target.given() && otherRepo {
		return kit.Refused("a pre-merge verifier run is same-repository only; a cross-repository brief is refused")
	}
	if desk, _ := kit.RoleAppLogin("desk"); !Authority(desk) {
		return kit.Refused("pre-work attestation requires distinct configured desk and verifier actors")
	}
	if !otherRepo && !kit.IsAllowedRepo(o.Repo) {
		return kit.Refused("verifier repo outside configured repo set")
	}
	labels, err := change.Dispatched.Labels(o.Model, o.Tier)
	if err != nil {
		return err
	}
	stamp, _ := change.Dispatched.Read(labels)
	o.Model, o.Tier = stamp.Model, stamp.Tier
	if otherRepo {
		return o.prepareCrossRepo()
	}
	given, home, err := locate(o.Home)
	if err != nil {
		return err
	}
	path := o.Brief
	if !filepath.IsAbs(path) {
		path = filepath.Join(given, path)
	}
	path = spelling(filepath.Clean(path))
	rel, err := filepath.Rel(given, path)
	if err != nil || outside(rel) {
		return kit.Refused("verifier brief must be inside its source worktree")
	}
	head, err := git(home, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if o.Target.given() {
		if head != o.Target.Head {
			return kit.Refused("fresh pre-merge verifier source is not the target head")
		}
		if err := o.Target.admit(f, o.Repo); err != nil {
			return err
		}
	} else if main, err := git(home, "rev-parse", "refs/remotes/origin/main"); err != nil {
		return err
	} else if head != main {
		return kit.Refused("fresh verifier source is not origin/main")
	}
	original, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	c, err := readConversion(home)
	if err != nil {
		return err
	}
	b, err := o.binding(home, head, filepath.ToSlash(rel), original)
	if err != nil {
		return err
	}
	b.Version, b.Repo, b.Checkout, b.TargetChange, b.TargetHead = 1, o.Repo, c.String(), o.Target.Change, o.Target.Head
	if err := unprepared(home, "verifier run already prepared; recover this run instead of replacing it"); err != nil {
		return err
	}
	r := record{Home: home, Receipt: Receipt{Binding: b}}
	if err := r.check(home, rel); err != nil {
		return err
	}
	return r.save(home)
}

func (o Order) binding(home, head, brief string, original []byte) (b Binding, err error) {
	nonce := make([]byte, 16)
	_, err = rand.Read(nonce)
	return Binding{Run: kit.Sha256Hex(nonce), Source: head, Brief: brief, BriefSHA256: kit.Sha256Hex(original),
		PlanSHA256: kit.Sha256Hex(withoutEvidence(original)), HomeSHA256: kit.Sha256Hex([]byte(home)), Model: o.Model, Tier: o.Tier}, err
}

func unprepared(home, refusal string) error {
	path, err := gitPath(home, recordName)
	if err != nil {
		return err
	}
	if _, err = os.Stat(path); err == nil {
		return kit.Refused(refusal)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

// trackingBrief gives a brief of another repository as the disk spells it, and the checkout it lies in.
func trackingBrief(brief, expected string) (real, tracking string, err error) {
	abs, err := filepath.Abs(brief)
	if err == nil {
		real, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return "", "", err
	}
	if parent, err := filepath.EvalSymlinks(filepath.Dir(abs)); err != nil || filepath.Join(parent, filepath.Base(abs)) != real {
		return "", "", kit.Refused("verifier tracking brief must not be a symlink")
	}
	real = spelling(real)
	top, err := git(filepath.Dir(real), "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", kit.Unverifiable("missing tracking repository provenance", err)
	}
	if _, tracking, err = locate(top); err != nil {
		return "", "", err
	}
	if expected != "" && !sameDir(expected, tracking) {
		return "", "", kit.Refused("verifier brief belongs to a different tracking checkout than --claim-root")
	}
	return real, tracking, nil
}

// trackingOrigin names the repository a checkout fetches from, which must also be the one it says it is.
func trackingOrigin(root string) (repo, url string, err error) {
	at, err := gitrepo.Open(root)
	if err == nil {
		url, err = forge.SlugURL(at, "origin", false)
	}
	if err != nil {
		return "", "", kit.Unverifiable("cannot read the tracking checkout's fetch origin", nil)
	}
	if repo, err = forge.RemoteSlug(url); err != nil {
		return "", "", kit.Refused("tracking fetch origin must identify a repository")
	}
	declared, err := origin(root)
	if err != nil {
		return "", "", kit.Unverifiable("cannot read the tracking checkout's declared identity", nil)
	}
	if declared != repo {
		return "", "", kit.Refused("tracking fetch origin differs from the declared repository")
	}
	return repo, url, nil
}

// TrackingForge finds the forge of the repository a brief lies in.
func TrackingForge(root, brief string) (forge.Resolution, error) {
	_, tracking, err := trackingBrief(brief, root)
	if err != nil {
		return forge.Resolution{}, err
	}
	repo, url, err := trackingOrigin(tracking)
	if err != nil {
		return forge.Resolution{}, err
	}
	return forge.KindForRemote(forge.RepoOf(repo), url)
}

// atMain gives the commit of a checkout, which must be the fetched main.
func atMain(root, refusal string) (string, error) {
	head, err := git(root, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if main, err := git(root, "rev-parse", "refs/remotes/origin/main"); err != nil || main != head {
		return "", kit.Refused(refusal)
	}
	return head, nil
}

func (o Order) prepareCrossRepo() error {
	_, home, err := locate(o.Home)
	if err != nil {
		return err
	}
	if err := unprepared(home, "verifier run already exists; recover the same run rather than replacing its provenance"); err != nil {
		return err
	}
	if err := checkIdentity(home, o.Repo); err != nil {
		return err
	}
	real, tracking, err := trackingBrief(o.Brief, o.TrackingRoot)
	if err != nil {
		return err
	}
	trackingRepo, url, err := trackingOrigin(tracking)
	if err != nil {
		return err
	}
	if !kit.IsAllowedRepo(trackingRepo) || strings.EqualFold(o.Repo, trackingRepo) {
		return kit.Refused("external verifier brief must belong to a distinct allowed tracking repository")
	}
	if err := mayName(trackingRepo, o.Repo); err != nil {
		return err
	}
	rel, err := filepath.Rel(tracking, real)
	if err != nil || !contains(tracking, real) {
		return kit.Refused("tracking brief escapes its repository")
	}
	head, err := atMain(home, "verifier source is not fetched origin/main")
	if err != nil {
		return err
	}
	trackingHead, err := atMain(tracking, "verifier tracking source is not fetched origin/main")
	if err != nil {
		return err
	}
	original, err := gitBytes(tracking, "cat-file", "blob", trackingHead+":"+filepath.ToSlash(rel))
	if err != nil {
		return kit.Unverifiable("tracking brief is unavailable at its immutable revision", err)
	}
	if current, err := os.ReadFile(real); err != nil || string(current) != string(original) {
		return kit.Refused("tracking brief differs from its immutable revision")
	}
	c, err := readConversion(home)
	if err != nil {
		return err
	}
	base, err := os.MkdirTemp("", "assay-verifier-tracking-")
	if err != nil {
		return err
	}
	kept := false
	defer func() {
		if !kept {
			_ = os.RemoveAll(base)
		}
	}()
	resolved, err := filepath.EvalSymlinks(base)
	if err != nil {
		return err
	}
	clone, tc, err := cloneTracking(tracking, filepath.Join(resolved, "tree"), url, trackingHead)
	if err != nil {
		return err
	}
	b, err := o.binding(home, head, filepath.ToSlash(rel), original)
	if err != nil {
		return err
	}
	b.Version, b.Repo, b.SourceRepo, b.TrackingSource, b.Checkout = 2, trackingRepo, o.Repo, trackingHead, c.String()
	b.TrackingHomeSHA256, b.TrackingCheckout = kit.Sha256Hex([]byte(clone)), tc.String()
	b.SiblingSources = siblingSources(trackingRepo, o.Repo, string(original))
	r := record{Home: home, TrackingHome: clone, Receipt: Receipt{Binding: b}}
	if err := r.check(home, b.Brief); err != nil {
		return err
	}
	if err := r.save(home); err != nil {
		return err
	}
	kept = true
	return nil
}

func cloneTracking(from, to, url, commit string) (home string, c conversion, err error) {
	if _, err := git(from, "clone", "--no-hardlinks", "--no-checkout", "--", from, to); err != nil {
		return "", c, err
	}
	if _, err := git(to, "remote", "set-url", "origin", url); err != nil {
		return "", c, kit.Unverifiable("cannot set the admitted tracking origin on the verifier checkout", nil)
	}
	if err := checkOutTracking(to, commit); err != nil {
		return "", c, err
	}
	if _, home, err = locate(to); err == nil {
		c, err = readConversion(home)
	}
	return home, c, err
}

// siblingSources binds each further repository the brief declares to the clean main of its configured root. One that
// cannot be bound is left out, and named on stderr.
func siblingSources(trackingRepo, sourceRepo, brief string) string {
	_, declared, err := outcome.Declared(brief)
	if err != nil || len(declared) == 0 {
		return ""
	}
	notice := func(format string, a ...any) { fmt.Fprintf(os.Stderr, "NOTICE: declared sibling "+format+"\n", a...) }
	roots, err := kit.Roots()
	if err != nil {
		notice("repositories left unbound: configured roots unreadable: %s", err)
		return ""
	}
	bound, seen := map[string]string{}, map[string]bool{}
	for _, d := range declared {
		name, _, _ := briefdoc.SiblingDeclaration(d)
		if key := strings.ToLower(name); seen[key] || outcome.NamesRepo(d, sourceRepo) || outcome.NamesRepo(d, trackingRepo) {
			continue
		} else {
			seen[key] = true
		}
		match := slices.DeleteFunc(slices.Clone(roots), func(r kit.Root) bool { return !outcome.NamesRepo(d, r.Repo) })
		if len(match) != 1 {
			notice("../%s/ left unbound: %d configured roots carry that name, want exactly one", name, len(match))
			continue
		}
		head, why := siblingHead(trackingRepo, match[0])
		if why != "" {
			notice("%s left unbound: %s", match[0].Repo, why)
			continue
		}
		bound[match[0].Repo] = head
	}
	return formatSiblings(bound)
}

func siblingHead(trackingRepo string, r kit.Root) (head, why string) {
	if mayName(trackingRepo, r.Repo) != nil {
		return "", "the tracking repository cannot publish it"
	}
	_, root, err := locate(r.Path)
	if err != nil || checkIdentity(root, r.Repo) != nil {
		return "", "its configured root is not a checkout whose origin is " + r.Repo
	}
	if head, err = git(root, "rev-parse", "HEAD"); err != nil {
		return "", "its HEAD is unreadable"
	}
	if main, err := git(root, "rev-parse", "refs/remotes/origin/main"); err != nil || main != head {
		return "", "its HEAD is not the fetched origin/main; fetch and check out origin/main, then prepare again"
	}
	if ownWorkTree(root) != nil || CheckSourceTree(root, head) != nil {
		return "", "its checkout is not clean"
	}
	return head, ""
}

// Issue files the record on the forge, or finds it again, stamps it and closes it.
func Issue(root string) (Receipt, error) {
	r, err := load(root)
	if err != nil {
		return r.Receipt, err
	}
	f, repo, err := r.forge("desk")
	if err != nil {
		return r.Receipt, err
	}
	if err := r.check(root, r.Binding.Brief); err != nil {
		return r.Receipt, err
	}
	if r.Issue == 0 {
		if err := r.file(root, f, repo); err != nil {
			return r.Receipt, err
		}
	}
	issue, err := f.GetIssueTyped(repo, r.Issue, kit.TargetIssue)
	if err != nil {
		return r.Receipt, kit.Unverifiable("cannot read verifier attestation target", err)
	}
	if err := checkHistory(f, repo, r.Issue, issue, r.Binding); err != nil {
		return r.Receipt, err
	}
	labels, _ := change.Dispatched.Labels(r.Binding.Model, r.Binding.Tier)
	if err := change.Dispatched.Apply(f, repo, r.Issue, kit.TargetIssue, labels, Authority); err != nil {
		return r.Receipt, err
	}
	if issue.State != "closed" {
		if err := f.CloseIssueTyped(repo, r.Issue, kit.TargetIssue, "completed"); err != nil {
			return r.Receipt, kit.Unverifiable("cannot close attestation record (not a verification result)", err)
		}
	}
	return checkRun(root, r.Binding.Brief, f, false)
}

func (r record) forge(role string) (forge.Forge, forge.Repo, error) {
	owner, name, ok := strings.Cut(r.Binding.Repo, "/")
	if !ok || owner == "" || name == "" {
		return nil, forge.Repo{}, kit.Refused("invalid verifier repository")
	}
	repo := forge.Repo{Owner: owner, Name: name}
	f, _, err := forge.Open(repo, role)
	return f, repo, err
}

// file creates the forge record once. After a failure it is searched for by its run id, and never created again.
func (r *record) file(root string, f forge.Forge, repo forge.Repo) error {
	title := recordTitle + r.Binding.Run
	if r.Attempted {
		hits, err := f.SearchIssues(repo, forge.SearchIssuesInput{Query: r.Binding.Run})
		if err != nil {
			return kit.Unverifiable("cannot recover verifier issue creation", err)
		}
		for _, hit := range hits {
			if hit.Title != title {
				continue
			}
			if r.Issue != 0 {
				return kit.Refused("duplicate verifier records require reconciliation")
			}
			r.Issue, r.URL = hit.Number, hit.URL
		}
		if r.Issue == 0 {
			return kit.Unverifiable("previous issue creation outcome unknown; retry recovery after the exact run record becomes readable, "+
				"never create another run to bypass it", nil)
		}
		return r.save(root)
	}
	r.Attempted = true
	if err := r.save(root); err != nil {
		return err
	}
	ref, err := f.FileIssue(repo, forge.IssueInput{Title: title, Body: r.Binding.body()})
	if err != nil {
		return kit.Unverifiable("verifier issue create outcome uncertain; recover the same run", err)
	}
	if ref.Number <= 0 {
		return kit.Unverifiable("verifier issue create returned no target", nil)
	}
	r.Issue, r.URL = ref.Number, ref.URL
	return r.save(root)
}

// Check answers whether a run may execute Verify rows now.
func Check(root, brief string) (Receipt, error) {
	r, err := load(root)
	if err != nil {
		return r.Receipt, err
	}
	f, _, err := r.forge("verifier")
	if err != nil {
		return r.Receipt, err
	}
	return checkRun(root, brief, f, true)
}

func checkRun(root, brief string, f forge.Forge, requireWorld bool) (Receipt, error) {
	r, err := load(root)
	if err != nil {
		return r.Receipt, err
	}
	return r.admit(root, brief, f, requireWorld)
}

func (r *record) admit(root, brief string, f forge.Forge, requireWorld bool) (Receipt, error) {
	if err := r.check(root, brief); err != nil {
		return r.Receipt, err
	}
	b := r.Binding
	if b.targeted() {
		if r.landing {
			return r.Receipt, kit.Refused("a pre-merge verifier run never lands Evidence; verify merged main for the Evidence row")
		}
		if err := (HeadTarget{b.TargetChange, b.TargetHead}).admit(f, b.Repo); err != nil {
			return r.Receipt, err
		}
	}
	if requireWorld && r.WorldRequired && r.World == nil {
		return r.Receipt, kit.Refused("verifier run has no admitted prerequisite record (its prepare-step admission was held or could not check); " +
			"no Verify rows or Evidence admitted; recover with deskdispatch --attest-verifier --root <home>, which re-admits it")
	}
	if r.World != nil && r.landing {
		main := preflight.ForgeMainPin(f, forge.RepoOf(b.Repo), b.Repo, runtime.GOOS+"-"+runtime.GOARCH)
		if u, err := r.World.RecheckLanding(main); err != nil {
			return r.Receipt, err
		} else if u != nil {
			r.upgrade = u.Trailer()
		}
	} else if r.World != nil {
		if err := r.World.Recheck(); err != nil {
			return r.Receipt, err
		}
	}
	if r.Issue <= 0 {
		return r.Receipt, kit.Refused("verifier stamp is pending; no Verify rows admitted")
	}
	repo := forge.RepoOf(b.Repo)
	issue, err := f.GetIssueTyped(repo, r.Issue, kit.TargetIssue)
	if err != nil {
		return r.Receipt, kit.Unverifiable("cannot read verifier attestation target", err)
	}
	if err := checkHistory(f, repo, r.Issue, issue, b); err != nil {
		return r.Receipt, err
	}
	if issue.State != "closed" {
		return r.Receipt, kit.Refused("pre-work attestation has not completed")
	}
	tl, err := change.ReadTimeline(f, repo, r.Issue, kit.TargetIssue)
	if err != nil {
		return r.Receipt, err
	}
	if !b.stamped(tl.Present, tl.Events) {
		return r.Receipt, kit.Refused("missing or mismatched dispatcher stamp; no Verify rows admitted")
	}
	if b.Version == 2 {
		r.BriefRoot, r.SourceHome = r.TrackingHome, r.Home
	}
	return r.Receipt, nil
}

// Plan checks the home alone, without the forge.
func Plan(root, brief string) error {
	r, err := load(root)
	if err != nil {
		return err
	}
	return r.check(root, or(brief, r.Binding.Brief))
}

// RequireWorld makes the run wait for a record of its prerequisites.
func RequireWorld(home string) error {
	r, err := load(home)
	if err != nil || r.WorldRequired {
		return err
	}
	r.WorldRequired = true
	return r.save(home)
}

// AdmitWorld reads the run's prerequisites and binds them to it.
func AdmitWorld(home string) (Receipt, error) {
	r, err := load(home)
	if err != nil {
		return r.Receipt, err
	}
	brief, err := os.ReadFile(filepath.Join(or(map[int]string{2: r.TrackingHome}[r.Binding.Version], r.Home), filepath.FromSlash(r.Binding.Brief)))
	if err != nil {
		return r.Receipt, kit.Unverifiable("environment could-not-check: cannot read the brief's prerequisites: "+kit.OneLine(err.Error()), nil)
	}
	spec := preflight.SpecFromBrief(r.Home, string(brief), runnerCommands(string(brief)))
	spec.Repo, spec.Source = r.Binding.Repo, r.Binding.Source
	spec.Capability = preflight.Check{Name: "verifier-attestation", State: preflight.Clean, Detail: "stamp created, closed and read back"}
	a := preflight.Admit(spec)
	if err := a.Err(); err != nil {
		return r.Receipt, err
	}
	if r.World != nil {
		if r.World.Digest() != a.World.Digest() {
			return r.Receipt, kit.Refused("verifier run is already bound to a different prerequisite record; re-admit a new run")
		}
		return r.Receipt, nil
	}
	r.World = &a.World
	return r.Receipt, r.save(home)
}

// BriefLocation says where the brief of a prepared run lies: its checkout, its path there, and the commit.
func BriefLocation(root, trackingRepo string) (briefRoot, brief, commit string, err error) {
	r, err := load(root)
	if err != nil {
		return "", "", "", err
	}
	b := r.Binding
	if err := r.check(root, b.Brief); err != nil {
		return "", "", "", err
	}
	if b.Repo != trackingRepo {
		why := "verifier outcome destination differs from the admitted tracking repository"
		if kit.ValidRepoSlug(trackingRepo) && kit.ValidRepoSlug(b.Repo) {
			why += fmt.Sprintf(": planned %q, admitted %q", trackingRepo, b.Repo)
		}
		return "", "", "", kit.Refused(why)
	}
	if b.Version == 2 {
		return r.TrackingHome, b.Brief, b.TrackingSource, nil
	}
	return r.Home, b.Brief, b.Source, nil
}

// checkOutTracking checks the commit out in a fresh clone, after making sure that no hook and no filter would run.
func checkOutTracking(root, commit string) error {
	_, root, err := locate(root)
	if err != nil {
		return err
	}
	for _, check := range []func(string) error{ownWorkTree, noReplacements, noLocalAttributes} {
		if err := check(root); err != nil {
			return err
		}
	}
	hook, err := gitPath(root, "hooks/post-checkout")
	if err != nil {
		return err
	}
	if info, err := os.Stat(hook); err == nil {
		if runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0 {
			return kit.Refused("tracking checkout has an executable post-checkout hook")
		}
	} else if !os.IsNotExist(err) {
		return kit.Unverifiable("cannot inspect tracking checkout hook", err)
	}
	tree, err := readTree(root, commit)
	if err != nil {
		return err
	}
	paths := kit.SortedKeys(tree)
	for _, e := range tree {
		if e.mode == "160000" {
			return kit.Refused("tracking source contains an unattested submodule")
		}
	}
	c, err := readConversion(root)
	if err != nil {
		return err
	}
	c.source = commit
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "-C", root}, c.args("check-attr", "-z", "--stdin", "filter")...)...)
	cmd.Env, cmd.Stdin = kit.IsolatedGitEnv(), strings.NewReader(strings.Join(paths, "\x00")+"\x00")
	raw, err := kit.OutputProcess(cmd)
	if err != nil {
		return kit.Unverifiable("cannot inspect immutable tracking attributes before checkout (Git 2.41 or later required)", err)
	}
	fields := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	if len(fields) != 3*len(paths) {
		return kit.Unverifiable("incomplete immutable tracking attribute read", nil)
	}
	for i, path := range paths {
		f := fields[3*i : 3*i+3]
		if f[0] != path || f[1] != "filter" {
			return kit.Unverifiable("unexpected immutable tracking attribute read", nil)
		}
		if f[2] != "unspecified" && f[2] != "unset" {
			return kit.Refused("tracking source requires a Git filter before admission")
		}
	}
	_, err = git(root, c.args("checkout", "--detach", commit)...)
	return err
}

var tableRule = regexp.MustCompile(`^\s*\|?\s*-{2,}`)

// runnerCommands lists the commands that a runner takes from the first table of a brief's Verify section that has
// the columns "#" and "Command".
func runnerCommands(brief string) (out []string) {
	in := false
	var col map[string]int
	for line := range strings.SplitSeq(brief, "\n") {
		text := strings.TrimSpace(line)
		switch {
		case !in:
			in = text == "## Verify"
			continue
		case strings.HasPrefix(text, "## "):
			return out
		case !strings.HasPrefix(text, "|"):
			if col != nil {
				return out
			}
			continue
		}
		cells := briefdoc.PipeCells(text[1:])
		if col == nil {
			names := map[string]int{}
			for i, c := range cells {
				names[strings.ToLower(strings.TrimSpace(c))] = i
			}
			_, number := names["#"]
			if _, command := names["command"]; number && command {
				col = names
			}
			continue
		}
		cell := func(name string) string {
			if i, ok := col[name]; ok && i < len(cells) {
				return strings.TrimSpace(cells[i])
			}
			return ""
		}
		_, err := strconv.Atoi(cell("#"))
		class := cell("class")
		if err != nil || tableRule.MatchString(line) || class != "" && class != "check" && class != "check:ci" {
			continue
		}
		command := briefdoc.VerifyCommand(cell("command"))
		if _, why := briefdoc.ProseLedCommandWhy(cell("command")); why == "" && strings.TrimSpace(command) != "" {
			out = append(out, strings.ReplaceAll(command, `\|`, "|"))
		}
	}
	return out
}
