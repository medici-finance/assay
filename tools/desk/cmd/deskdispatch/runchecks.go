package main

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// checkRun is what a verifier may choose about the run of a brief's checks.
type checkRun struct{ rows, sandbox, image string }

var checkVerifierFn = deskkit.CheckVerifierAttestation

// executeRunChecks runs the checks of an admitted brief that keeps records. The model, the tier
// and the person it is run for come from the dispatcher's stamped admission and the roster,
// never from the verifier: a verifier can neither forget them nor choose them.
func executeRunChecks(o dispatchOpts) error {
	if o.root == "" || o.brief == "" {
		return deskkit.Refused("--run-checks requires --root and --brief")
	}
	if o.dryRun {
		fmt.Println("PLAN: check the admission of", o.root, "and run the checks of", o.brief, "through statusgen verifyrun")
		return nil
	}
	receipt, err := checkVerifierFn(o.root, o.brief)
	if err != nil {
		return err
	}
	b := receipt.Binding
	if b.Version == 2 {
		return deskkit.Unverifiable("the checks of a brief whose delivery is in another repository cannot be recorded yet", nil)
	}
	if !briefstore.Converted(o.root, briefstore.Stream(b.Brief)) {
		return deskkit.Refused("stream " + briefstore.Stream(b.Brief) + " keeps no records; run its Verify table as the dispatch prompt says")
	}
	person, err := deskkit.ResolvePrincipal("", b.Repo)
	if err != nil {
		return err
	}
	num, _, _ := strings.Cut(strings.TrimPrefix(path.Base(b.Brief), "brief-"), "-")
	args := []string{"verifyrun", briefstore.Stream(b.Brief) + "/" + num, "--root", o.root, "--for", person.Subject()}
	for flag, v := range map[string]string{"--rows": o.checks.rows, "--sandbox": o.checks.sandbox, "--image": o.checks.image} {
		if v != "" {
			args = append(args, flag, v)
		}
	}
	bin, err := lookPath(statusgenBinary)
	if err != nil {
		return deskkit.Unverifiable("statusgen is not installed here", err)
	}
	// The checks need the tools of this host, so PATH stays; runCmd would replace it.
	cmd := execCommand(bin, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = o.root, os.Stdout, os.Stderr
	cmd.Env = deskkit.VerifierRunEnv(deskkit.VerifierGitEnv(deskkit.StripRoleSecretEnv(os.Environ())), b.Model, b.Tier)
	err = cmd.Run()
	switch {
	case err == nil:
		return nil
	case exitCodeOf(err) == 1:
		return deskkit.Refused("the checks did not pass; land the record that was written, it is the answer")
	}
	return deskkit.Unverifiable("the checks have no answer; what statusgen printed above says why", err)
}
