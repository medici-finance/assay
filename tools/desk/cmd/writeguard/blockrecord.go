package main

import (
	"github.com/medici-finance/assay/deskcore/writepolicy"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Every block leaves two local traces: the call's performance row says refused and
// names the rule, and the audit ledger gets one row. Before this a block was recorded
// as exit 0 and "ok", since the hook must exit 0 for the harness to read its answer,
// and thousands went unseen.
//
// Neither trace holds any part of the call: a rule name from blockRules, and nothing
// else. An allowed call writes no audit row. The ledger's result is "refused", which
// no write budget counts, and the row sits under writeguard's own name, whose budget
// and breaker no verb asks for.

const (
	ruleForgeCredential = "forge-credential"
	ruleGhFilter        = "gh-output-filter"
	ruleStrongModels    = "strong-models"
	ruleMergeSettings   = "merge-settings"
	ruleCellIdentity    = "cell-identity"
	ruleHooksConfig     = "hooks-config"
)

// blockRules is every rule name a record may hold: the adapter's own rules, then the
// core's refusal codes. Anything else is recorded as "other".
var blockRules = []string{ruleForgeCredential, ruleGhFilter, ruleStrongModels, ruleMergeSettings, ruleCellIdentity, ruleHooksConfig,
	string(writepolicy.SharedDenied), string(writepolicy.SentinelDenied), string(writepolicy.HookPolicyDenied), string(writepolicy.CalloutDenied),
	string(writepolicy.MissingObservation), string(writepolicy.InvalidObservation), string(writepolicy.ManagedHold), string(writepolicy.Unsupported)}

// by names the rule behind a block.
func (v Verdict) by(rule string) Verdict {
	if v.Block {
		v.Rule = rule
	}
	return v
}

// blocked is set once this run has printed a refusal the harness will read.
var blocked bool

// block prints the refusal, then records it. The harness has its answer before
// anything is written, and a record that fails changes nothing. The code it returns is
// for the performance row; hookExit turns it back into the 0 the harness needs.
func block(rule, reason string) int {
	if code := emitDeny(reason); code != 0 {
		return code
	}
	blocked = true
	name := "other"
	for _, r := range blockRules {
		if r == rule {
			name = r
		}
	}
	deskkit.PerfCommand(blockRules, name)
	_ = deskkit.Log(deskkit.Entry{Tool: "writeguard", Verb: "block", ArgsDigest: deskkit.ArgsDigest(nil),
		Result: deskkit.ResultRefused, Detail: "rule=" + name})
	return deskkit.ExitRefused
}

// hookExit is the exit code the harness gets.
func hookExit(code int) int {
	if blocked && code == deskkit.ExitRefused {
		return 0
	}
	return code
}
