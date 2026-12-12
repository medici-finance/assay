package main

import (
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// The pilot enrolls exactly one Verify row. A local observation can stop a
// pickup but cannot satisfy a handoff, publish evidence or grant a claim.
const (
	openShellPair     = "--openshell-proof and --openshell-bundle-sha256 require two nonempty values"
	openShellProducer = "docs/streams/forge-neutral/brief-53-qualified-native-mirror-attempt-accounting-and-retry-metadata.md"
	openShellConsumer = "docs/streams/forge-neutral/brief-54-canonical-postgresql-refresh-gate-and-admitted-read-through-integration.md"
	openShellCommand  = "cdd2670370df43100d6da4f208cbd16a61c65b3f8c9e2180e005d158eb92172f"
	openShellSummary  = "11 coordinator receipt cases passed: complete, partial, failure, cancelled, admission, caller-budget, unknown-budget, unknown-count, aged-empty, missing-native-bound, future-native-bound"
)

var (
	openShellDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
	openShellImage  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(?::[0-9]+)?(?:/[a-z0-9][a-z0-9._-]*)+(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?@sha256:[0-9a-f]{64}$`)
)

type openShellObservation struct {
	Schema   string `json:"schema"`
	Revision string `json:"revision"`
	Producer string `json:"producer"`
	Row      int    `json:"row"`
	Consumer string `json:"consumer"`
	Command  string `json:"command_sha256"`
	Bundle   string `json:"bundle_sha256"`
	Output   string `json:"output"`
	Artifact string `json:"artifact_sha256"`
	Observed int64  `json:"observed_at"`
	Expires  int64  `json:"expires_at"`
	Image    string `json:"image"`
}

func openShellPickupAdmit(o dispatchOpts) error {
	if !o.openShellRequested && o.openShellProof == "" && o.openShellBundle == "" {
		return nil
	}
	if o.openShellProof == "" || o.openShellBundle == "" {
		return refusePickup(openShellPair)
	}
	brief := o.brief
	if !filepath.IsAbs(brief) {
		brief = filepath.Join(o.root, brief)
	}
	if !workerKit(o.kit) || o.pr != 0 || o.crossRepo || briefIDFromItem(o.item) != "forge-neutral/54" ||
		absOr(brief) != filepath.Join(absOr(o.root), openShellConsumer) {
		return refusePickup("OpenShell pickup requires a fresh same-repository worker for forge-neutral/54")
	}
	if !openShellDigest.MatchString(o.openShellBundle) {
		return refusePickup("expected a lowercase SHA-256 digest for --openshell-bundle-sha256")
	}
	info, err := os.Lstat(o.openShellProof)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
		return refusePickup("OpenShell observation must be a regular file of at most 16384 bytes")
	}
	raw, err := readPickupFile(o.openShellProof)
	var p openShellObservation
	// json/v2 rejects duplicate and case-mismatched names. Every field must
	// have a nonzero value, so an omitted or null field also fails validation.
	if err != nil || len(raw) > 16384 || json.Unmarshal(raw, &p, json.RejectUnknownMembers(true)) != nil {
		return refusePickup("cannot read a strict OpenShell observation")
	}
	if p.Schema != "assay-openshell-observation-v1" || p.Producer != "forge-neutral/53" || p.Row != 4 ||
		p.Consumer != "forge-neutral/54" || p.Command != openShellCommand || p.Bundle != o.openShellBundle ||
		!openShellImage.MatchString(p.Image) || p.Output != openShellSummary || p.Artifact != fmt.Sprintf("%x", sha256.Sum256([]byte(p.Output))) {
		return refusePickup("OpenShell observation differs from the enrolled check, expected bundle or complete result")
	}
	if !openShellEnrollment(o.root, brief, p.Revision) {
		return refusePickup("cannot confirm the OpenShell revision, Verify row or consumer against local origin/main")
	}
	now := dispatchClock().Unix()
	if p.Observed <= 0 || p.Observed > now || p.Expires != p.Observed+900 || now >= p.Expires {
		return refusePickup("OpenShell observation is outside its 900-second validity window")
	}
	return nil
}

// Use the locally fetched main commit for both reads. Neither a dirty
// producer brief nor the proof itself can supply the command to verify.
func openShellEnrollment(root, brief, revision string) bool {
	repo, err := gitcore.Open(root)
	if err != nil {
		return false
	}
	main, found, err := repo.LocalRefHash("refs/remotes/origin/main")
	if err != nil || !found || main != revision {
		return false
	}
	producer, large, err := repo.FileAtBounded(main, openShellProducer, pickupMaxReceipt)
	if err != nil || large || !openShellRow(producer) {
		return false
	}
	consumer, large, err := repo.FileAtBounded(main, openShellConsumer, pickupMaxReceipt)
	if err != nil || large {
		return false
	}
	info, err := os.Lstat(brief)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	local, err := readPickupFile(brief)
	if err != nil || string(local) != consumer {
		return false
	}
	fields, err := briefdoc.ParseMapping(briefdoc.Frontmatter(consumer))
	deps, _ := fields["depends"].([]any)
	return err == nil && fields["brief"] == "assay:assay:forge-neutral:54" && slices.Contains(deps, any("forge-neutral/53"))
}

func openShellRow(producer string) bool {
	front, body, err := briefdoc.Split(producer)
	if err != nil {
		return false
	}
	fields, err := briefdoc.ParseMapping(front)
	if err != nil || fields["brief"] != "assay:assay:forge-neutral:53" {
		return false
	}
	found := false
	for _, row := range briefdoc.CompileVerification(briefdoc.Section(body, "Verify", true)) {
		if row.ID != "4" {
			continue
		}
		if found || !row.Numbered || row.ClassCell != "check +flow +mutation" || row.ProseLed != "" || row.EnvCell != "" || row.ShellCell != "" ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(row.Command))) != openShellCommand {
			return false
		}
		found = true
	}
	return found
}
