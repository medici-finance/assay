package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// checkRun is what a verifier may choose about the run of a brief's checks.
type checkRun struct{ rows, sandbox, image, answers, delivery, inputRoot, timeout string }

var checkVerifierFn = deskkit.CheckVerifierAttestation

// executeRunChecks runs the checks of an admitted brief that keeps records. The model, the tier
// and the person it is run for come from the dispatcher's stamped admission and the roster,
// never from the verifier: a verifier can neither forget them nor choose them.
func executeRunChecks(o dispatchOpts) error {
	if o.root == "" || o.brief == "" {
		return deskkit.Refused("--run-checks requires --root and --brief")
	}
	receipt, err := checkVerifierFn(o.root, o.brief)
	if err != nil {
		return err
	}
	b := receipt.Binding
	root := receipt.EvidenceRoot(o.root) // the brief's repository leads, wherever the work landed
	if !briefstore.Converted(root, b.Brief) {
		return deskkit.Unverifiable(briefstore.NotConverted(b.Brief), nil)
	}
	person, err := deskkit.ResolvePrincipal("", b.Repo)
	if err != nil {
		return err
	}
	home, err := filepath.Abs(o.root)
	if err != nil {
		return deskkit.Unverifiable("--root", err)
	}
	// statusgen asks for the admission itself too, in the home, and finds the brief's checkout by it.
	var more []string
	neighbour, work := "", ""
	if b.Version == 2 { // the work is read beside the brief, at the admitted commit
		neighbour, work = b.SourceRepo, receipt.SourceHome
		more = append(more, "--beside", path.Base(neighbour)+"@"+b.Source)
	}
	roots, err := deskkit.NeighbourRoots(neighbour, work)
	if err != nil {
		return err
	}
	if o.dryRun {
		more = append(more, "--dry-run")
	}
	for flag, v := range map[string]string{"--rows": o.checks.rows, "--sandbox": o.checks.sandbox, "--image": o.checks.image, "--delivering-commit": o.checks.delivery, "--timeout": o.checks.timeout} {
		if v != "" {
			more = append(more, flag, v)
		}
	}
	for flag, v := range map[string]string{"--answers": o.checks.answers, "--input-root": o.checks.inputRoot} {
		if v == "" {
			continue
		}
		at, err := filepath.Abs(v) // statusgen starts elsewhere
		if err != nil {
			return deskkit.Unverifiable(flag, err)
		}
		more = append(more, flag, at)
	}
	bin, err := lookPath(statusgenBinary)
	if err != nil {
		return deskkit.Unverifiable("statusgen cannot be started", err)
	}
	// The checks need the tools of this host, so PATH stays; runCmd would replace it.
	cmd := execCommand(bin, append([]string{"verifyrun", "--root", home, "--brief", b.Brief, "--for", person.Subject()}, more...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, os.Stdout, os.Stderr
	cmd.Env = deskkit.VerifierRunEnv(deskkit.VerifierGitEnv(deskkit.StripRoleSecretEnv(os.Environ())), b.Model, b.Tier)
	if roots != "" {
		cmd.Env = append(cmd.Env, deskkit.RootsEnv+"="+roots)
	}
	if root != o.root && !o.dryRun {
		fmt.Println("the record is written in the brief's checkout,", root)
	}
	err = cmd.Run()
	switch {
	case err == nil:
		return nil
	case exitCodeOf(err) == 1:
		return deskkit.Refused("the checks did not pass; land the record that was written, it is the answer")
	}
	return deskkit.Unverifiable("the checks have no answer; what statusgen printed above says why", err)
}
