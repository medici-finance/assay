package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
	"github.com/medici-finance/assay/rebuild/internal/scan"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

const (
	tool        = "deskevidence"
	role        = "verifier"
	maxRecord   = 256 << 10
	maxEvidence = 1 << 20

	// A landing audits whole trees, which can take most of an hour.
	credentialLife = 50 * time.Minute
)

// site is a repository on its forge.
type site struct {
	forge.Forge
	repo forge.Repo
}

func (s site) slug() string { return s.repo.Slug() }

// read reads a plain file. use says what is judged by it, failed, if any, what to say when it cannot be read. Some forges
// do not say what an entry is; anyKind accepts that.
func (s site) read(file, ref, use string, anyKind bool, failed string) (*forge.FileContent, error) {
	fc, err := s.ReadFile(s.repo, forge.ReadFileInput{File: file, Ref: ref})
	if err != nil {
		if failed != "" {
			return nil, kit.Unverifiable(failed, err)
		}
		return nil, err
	}
	if fc == nil {
		return nil, kit.Unverifiablef(nil, "the forge returned no content for %s at %s on %s, so %s cannot be judged", file, ref, s.slug(), use)
	}
	if fc.Kind == forge.FileRegular || anyKind && fc.Kind == "" {
		return fc, nil
	}
	kind := cmp.Or(fc.Kind, untyped)
	if known, ok := map[string]string{forge.FileUnproven: unproven, forge.FileSymlink: "a symbolic link", forge.FileSubmodule: "a submodule"}[kind]; ok {
		kind = known
	}
	return nil, kit.Unverifiablef(nil, "%s at %s on %s is %s, not a plain file, so %s cannot be judged from it; nothing was written",
		file, ref, s.slug(), kind, use)
}

// landing is one run of the outward command, from its flags to its audit record.
type landing struct {
	window
	slug, branch, root string
	dry                bool
	gated              bool // the branch is human-gated, so nothing is written to it
	draft              bool // but to a side branch, with a draft change
	child              auditor

	at      site // answers every read of the landing from one look at the forge
	fresh   site // for what is read again in the write window
	receipt verifier.Admitted
	renews  []forge.Forge // the forges that hold the credential
	same    bool          // the second admission found the same run

	binding, upgrade string // of the admitted run, for commits and the audit record
	digest, detail   string
	noop             bool
}

type flags struct {
	set                                               *flag.FlagSet
	evidence, brief, record, superseded, supersededBy string
	only, flip, appendOnly, shrink                    bool
	rows                                              []string
}

// Each route refuses the flags that have no effect on it.
var routes = map[string][]string{
	"--evidence-file":     {"evidence-file", "brief-path", "root", "append-only", "allow-shrink", "dry-run", "row", scan.OverrideFlag},
	"--outcome-record":    {"outcome-record", "outcome-only", "flip-verified", "root", "dry-run", scan.OverrideFlag},
	"--remove-superseded": {"remove-superseded", "superseded-by", "root", "dry-run", scan.OverrideFlag},
}

func (f *flags) honoured(route string) error {
	var idle []string
	f.set.Visit(func(set *flag.Flag) {
		if !slices.Contains(routes[route], set.Name) {
			idle = append(idle, "--"+set.Name)
		}
	})
	if idle == nil {
		return nil
	}
	return kit.Refused("refused: " + strings.Join(idle, ", ") + " has no effect on the " + route + " landing shape — refusing rather than accept a " +
		"flag this route would silently ignore")
}

func outward(args []string, child auditor) (err error) {
	l := &landing{child: child, slug: args[0]}
	defer func() { l.finish(err) }()
	return l.run(args)
}

func (l *landing) run(args []string) error {
	if len(args) < 2 {
		return kit.Refused("usage: deskevidence <owner/repo> <branch> --evidence-file <repo-path> [--brief-path <repo-path>]")
	}
	l.branch = args[1]
	owner, name, ok := strings.Cut(l.slug, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return kit.Refused("repo must be owner/name, got " + l.slug)
	}
	if trim(l.branch) == "" {
		return kit.Refused("branch is required")
	}
	if !kit.IsAllowedRepo(l.slug) {
		return kit.Refused("refused: " + l.slug + " is not in the desk-tools repo set")
	}
	l.at.repo = forge.RepoOf(l.slug)
	f, roots := &flags{set: flag.NewFlagSet(tool, flag.ContinueOnError)}, 0
	f.set.SetOutput(io.Discard)
	for to, name := range map[*string]string{&f.evidence: "evidence-file", &f.brief: "brief-path", &f.record: "outcome-record",
		&f.superseded: "remove-superseded", &f.supersededBy: "superseded-by"} {
		f.set.StringVar(to, name, "", "")
	}
	for to, name := range map[*bool]string{&f.only: "outcome-only", &f.flip: "flip-verified", &f.appendOnly: "append-only",
		&f.shrink: "allow-shrink", &l.dry: "dry-run"} {
		f.set.BoolVar(to, name, false, "")
	}
	f.set.Func("root", "", func(v string) error { l.root = v; roots++; return nil })
	f.set.Func("row", "", func(v string) error { f.rows = append(f.rows, v); return nil })
	override, _ := scan.RegisterOverride(f.set, tool, "land")
	if err := f.set.Parse(args[2:]); err != nil {
		return kit.Refused("bad flags: " + err.Error())
	}
	if err := override(); err != nil {
		return err
	}
	if roots > 1 {
		return kit.Refusedf("refused: --root given %d times — name the landing root once", roots)
	}
	removes := f.superseded != "" || f.supersededBy != ""
	if err := l.gateMain(f.flip || removes); err != nil {
		return err
	}
	if err := l.prepare(l.root); err != nil {
		return err
	}
	var said strings.Builder
	if err := readercaps.RefuseTree(tool, []string{"--root", orHere(l.root)}, &said); err != nil {
		return incapable(kit.ExitCodeOf(err), said.String())
	}
	files := f.evidence != "" || f.brief != ""
	switch {
	case removes && (f.superseded == "" || f.supersededBy == ""):
		return kit.Refused("refused: --remove-superseded and --superseded-by are given together")
	case removes && (f.record != "" || files):
		return kit.Refused("refused: --remove-superseded is mutually exclusive with --outcome-record/--evidence-file/--brief-path")
	case removes:
		if err := f.honoured("--remove-superseded"); err != nil {
			return err
		}
		return l.remove(f.superseded, f.supersededBy)
	case f.record != "" && files:
		return kit.Refused("refused: --outcome-record is mutually exclusive with --evidence-file/--brief-path")
	case f.record != "":
		if err := f.honoured("--outcome-record"); err != nil {
			return err
		}
		if f.flip && f.only {
			return kit.Refused("refused: --flip-verified and --outcome-only are mutually exclusive")
		}
		return l.outcome(f)
	case f.only:
		return kit.Refused("refused: --outcome-only is valid only with --outcome-record")
	}
	if err := f.honoured("--evidence-file"); err != nil {
		return err
	}
	return l.evidence(f)
}

// gateMain sends a landing on a human-gated branch to a draft change, where one is possible.
func (l *landing) gateMain(needsBranch bool) error {
	if !humanGated(l.branch) || os.Getenv("VERIFIER_MAIN_OK") == "1" {
		return nil
	}
	refusal := "refused: branch " + l.branch + " is human-gated — a forge commit lands on the remote branch immediately; set VERIFIER_MAIN_OK=1 to " +
		"sanction a main-branch Evidence commit"
	switch {
	case needsBranch:
		refusal += "; this landing shape has no draft route, so run it on the branch that holds its Evidence"
	case l.root == "":
		refusal += ", or pass --root <dispatched verifier home> to land it as a draft change"
	default:
		l.draft, l.gated = true, true
		l.branch = strings.TrimPrefix(l.branch, "refs/heads/")
		return nil
	}
	if !l.dry {
		return kit.Refused(refusal)
	}
	l.gated = true
	fmt.Println("dry-run: a real run would be refused: " + refusal)
	return nil
}

func humanGated(branch string) bool {
	return slices.Contains([]string{"main", "master"}, strings.TrimPrefix(branch, "refs/heads/"))
}

// gatedForge never writes to a human-gated branch.
type gatedForge struct{ forge.Forge }

func (g gatedForge) WriteFile(repo forge.Repo, in forge.WriteFileInput) (*forge.WriteFileResult, error) {
	if humanGated(in.Branch) {
		return nil, kit.Refused("refused: this landing is on the draft route or a gated dry run, so nothing is written to the human-gated branch " +
			in.Branch)
	}
	return g.Forge.WriteFile(repo, in)
}

func mint(slug string) (forge.RoleCredential, error) {
	defer cred.RequireTokenLife(credentialLife)()
	return forge.VerbCredential(tool, role, slug)
}

// admit opens the forge and checks that target belongs to the verifier run that was dispatched to the root.
func (l *landing) admit(target string) (err error) {
	if l.child.cred, err = mint(l.slug); err != nil {
		return err
	}
	if l.fresh.Forge, _, err = l.child.cred.Open(role, l.slug); err != nil {
		return err
	}
	l.fresh.repo = l.at.repo
	l.at.Forge = forge.ForLanding(l.fresh.Forge, l.at.repo, target, l.branch)
	if l.receipt, err = verifier.AdmitEvidence(l.root, l.slug, target, l.at.Forge); err != nil {
		return err
	}
	l.binding, l.upgrade = l.receipt.EvidenceLine(), l.receipt.Upgrade
	l.renews = []forge.Forge{l.at.Forge, l.fresh.Forge}
	l.child.renew = l.renew
	if l.gated {
		l.at.Forge = gatedForge{l.at.Forge}
	}
	if err := l.at.refuseDone(l.branch); err != nil {
		return err
	}
	l.recheck("pre-work admission", func() error {
		again, err := verifier.AdmitEvidence(l.root, l.slug, target, l.fresh.Forge)
		l.same = err != nil || again.EvidenceLine() == l.binding && again.BriefRoot == l.receipt.BriefRoot &&
			again.SourceHome == l.receipt.SourceHome && again.Upgrade == l.upgrade
		return err
	})
	l.recheck("the admitted verifier binding", func() error {
		if !l.same {
			return errMoved
		}
		return nil
	})
	l.rechecks = append(l.rechecks, func() error { return l.fresh.refuseDone(l.branch) })
	return nil
}

// renew gives the landing a new credential when its own is about to end.
func (l *landing) renew() error {
	if l.renews == nil {
		return nil
	}
	c, err := mint(l.slug)
	if err != nil || c == l.child.cred {
		return err
	}
	next, _, err := c.Open(role, l.slug)
	if err != nil {
		return err
	}
	for _, held := range l.renews {
		if err := forge.RenewLanding(held, next); err != nil {
			return err
		}
	}
	l.child.cred = c
	return nil
}

// checkIdentity refuses commits below the admitted source that were not made as the verifier.
func (l *landing) checkIdentity() error {
	if l.receipt.Binding.Source == "" {
		return kit.Refused("publish-identity: Evidence has no admitted source")
	}
	return change.Publish{Dir: l.root, Base: "main", Source: l.receipt.Binding.Source, Role: role}.CheckIdentity()
}

// checkVisibility refuses a public repository that the roster does not state is public, now and in the write window.
func (l *landing) checkVisibility() error {
	if err := change.PublicRepoGate(l.at.Forge, l.at.repo); err != nil {
		return err
	}
	l.recheck("the repository's visibility", func() error { return change.PublicRepoGate(l.fresh.Forge, l.at.repo) })
	return nil
}

func onBehalfOf(slug string) (string, error) {
	line, err := change.OnBehalfOfLine("", slug)
	return "\n\n" + line, err
}

// signature ends a commit message; it must still be the same in the write window.
func (l *landing) signature() (string, error) {
	line, err := onBehalfOf(l.slug)
	if err != nil {
		return "", err
	}
	l.recheck("the on-behalf-of principal", func() error {
		again, err := onBehalfOf(l.slug)
		if err == nil && again != line {
			return errMoved
		}
		return err
	})
	return l.trailer() + line, nil
}

// attestation is the record of the admitted run.
func (l *landing) attestation() string {
	return strings.TrimSuffix(l.binding+"\n"+l.upgrade, "\n")
}

func (l *landing) trailer() string {
	if l.binding == "" {
		return ""
	}
	return "\n\n" + l.attestation()
}

// scanned checks what leaves for the forge: the added text, with the whole file at hand.
func (l *landing) scanned(target string, added, whole []byte) error {
	return scan.Check(scan.Write{Role: role, Repo: l.slug, Kind: scan.KindFile, Fields: []scan.Field{{Name: "path", Text: target},
		{Name: target, Text: string(added)}}, FileSources: map[string]string{target: string(whole)}})
}

func incapable(code int, reason string) error {
	reason = readercaps.Diagnostic(strings.TrimPrefix(trim(reason), tool+": "))
	if code == kit.ExitRefused {
		return kit.Refused(reason)
	}
	return kit.Unverifiable(reason, nil)
}

// capable refuses a record that asks for more than this build knows.
func capable(r readercaps.Result) error {
	if r.State == readercaps.Supported {
		return nil
	}
	code := kit.ExitUnverifiable
	if r.State == readercaps.Unsupported {
		code = kit.ExitRefused
	}
	return incapable(code, "reader capabilities: "+r.Reason)
}

func capableOf(raw []byte, source string) error {
	r := readercaps.Check(raw, readercaps.ForTool(tool))
	r.Reason = source + ": " + r.Reason
	return capable(r)
}

func orHere(root string) string { return cmp.Or(root, ".") }

// within reports p at or below dir, wherever links lead.
func within(dir, p string) bool {
	real := func(x string) string {
		x, _ = filepath.Abs(x)
		if r, err := filepath.EvalSymlinks(x); err == nil {
			return r
		}
		if r, err := filepath.EvalSymlinks(filepath.Dir(x)); err == nil {
			return filepath.Join(r, filepath.Base(x))
		}
		return x
	}
	rel, err := filepath.Rel(real(dir), real(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isBrief(p string) bool {
	p = path.Clean(filepath.ToSlash(p))
	return strings.HasPrefix(p, "docs/streams/") && strings.HasPrefix(path.Base(p), "brief-") && strings.HasSuffix(p, ".md")
}

// isRecord reports a file of outcome records: one record each, or the logs that came before.
func isRecord(p string) bool {
	p = path.Clean(p)
	if path.Dir(p) == "docs/streams" {
		log, _ := path.Match("verify-outcomes*.jsonl", path.Base(p))
		return log
	}
	return path.Dir(path.Dir(p)) == outcome.Dir && strings.HasSuffix(p, ".json")
}

func short(sha string) string { return sha[:min(12, len(sha))] }

func (l *landing) say(done string) error {
	l.detail = done
	fmt.Println(done)
	return nil
}
