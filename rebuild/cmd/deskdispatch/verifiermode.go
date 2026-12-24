package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// The modes that admit a verifier's run in a worktree that a dispatch made before.

// admission runs one of them: it plans in a dry run, prints the receipt and leaves an audit line otherwise.
func (o *options) admission(plan string, run func() (verifier.Receipt, error)) (err error) {
	if o.dryRun {
		if err := verifier.Plan(o.root, o.brief); err != nil {
			return err
		}
		fmt.Println("PLAN: " + plan)
		return nil
	}
	receipt, err := run()
	verb := strings.TrimPrefix(o.mode, "--")
	e := kit.Entry{Tool: tool, Verb: verb, Result: kit.ResultOK, Detail: o.mode + " " + receipt.EvidenceLine()}
	if o.mode == modeNpm {
		e.Detail = verb + " " + receipt.EvidenceLine()
	}
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(receipt)
	}
	if err != nil {
		e.Result, e.Detail = failure(err), firstLine(err.Error())
	}
	_ = kit.Log(e)
	return err
}

func verifierMode(o *options) error {
	if o.root == "" || o.mode == modeCheck && o.brief == "" {
		return kit.Refused(o.mode + " requires --root and check requires --brief")
	}
	if o.mode == modeAttest {
		role, _, err := cred.SessionRole(tool)
		if err != nil {
			return err
		}
		if role != dispatcherRole {
			return kit.Refused("verifier attestation recovery requires the coordinator desk; the verifier returns its original dispatch record for recovery")
		}
	}
	return o.admission("validate/recover the existing verifier run; no claim, allocation, launch or mutation", func() (verifier.Receipt, error) {
		if o.mode == modeCheck {
			return verifier.Check(o.root, o.brief)
		}
		return admitRun(o.root)
	})
}

func npmMode(o *options) error {
	if o.root == "" || o.npmPackage == "" || o.npmCache == "" {
		return kit.Refused("--stage-npm requires --root, --package and --cache")
	}
	return o.admission("stage the package's npm dependencies offline into the verifier home and bind their digest; no forge access",
		func() (verifier.Receipt, error) {
			return verifier.StageNpm(o.root, o.brief, o.npmPackage, o.npmCache, o.npmBuild)
		})
}

// admitRun stamps the record of the run that a home was prepared for, and binds the tools it will use.
func admitRun(home string) (r verifier.Receipt, err error) {
	if err := verifier.RequireWorld(home); err != nil {
		return r, err
	}
	if r, err = verifier.Issue(home); err != nil {
		return r, err
	}
	return verifier.AdmitWorld(home)
}

// attestVerifier prepares and admits the run of a fresh dispatch.
func (p *plan) attestVerifier(o *options, home string) (string, error) {
	order := verifier.Order{Home: home, Repo: p.repo, Brief: o.brief, Model: o.model, Tier: o.tier, Target: o.target()}
	if filepath.IsAbs(o.brief) && within(o.root, o.brief) {
		rel, err := filepath.Rel(o.root, o.brief)
		if err != nil {
			return "", err
		}
		order.Brief = rel
	} else if filepath.IsAbs(o.brief) {
		dl, err := o.deliverable()
		if err != nil {
			return "", err
		}
		if _, err := trackingTarget(o, &dl); err != nil {
			return "", err
		}
		order.TrackingRoot = dl.trackingRoot
	}
	var f forge.Forge
	if o.targeted() {
		if order.TrackingRoot != "" {
			return "", kit.Refused("a pre-merge verifier target is never admitted for a cross-repository brief")
		}
		var err error
		if f, _, err = openForge(p.repo, dispatcherRole); err != nil {
			return "", err
		}
	}
	if err := verifier.Prepare(order, f); err != nil {
		return "", err
	}
	receipt, err := admitRun(home)
	if err != nil {
		return "", err
	}
	return "OK: pre-work stamp applied and verified; " + receipt.EvidenceLine(), nil
}

// trackingTarget is the forge of the repository that holds the brief of a cross-repository run.
func trackingTarget(o *options, d *deliverable) (forge.Resolution, error) {
	target, err := verifier.TrackingForge(d.trackingRoot, o.brief)
	if err != nil {
		return forge.Resolution{}, err
	}
	if !d.crosses(o.root) || !strings.EqualFold(target.Repo.Slug(), d.tracking) || !within(d.trackingRoot, o.brief) {
		return forge.Resolution{}, kit.Refused("cross-repository verifier requires the resolved tracking repository and its brief under --claim-root")
	}
	return target, nil
}
