package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
)

// The pilot enrolls exactly one Verify row. A local observation can stop a
// pickup but cannot satisfy a handoff, publish evidence or grant a claim.
const (
	openShellPair           = "--openshell-proof and --openshell-bundle-sha256 require two nonempty values"
	openShellEnrollmentPath = "containers/openshell/enrollment.json"
)

var (
	openShellNamespace = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*$`)
	openShellSlug      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*[.]md$`)
	openShellDigest    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	openShellImage     = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(?::[0-9]+)?(?:/[a-z0-9][a-z0-9._-]*)+(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?@sha256:[0-9a-f]{64}$`)
)

func openShellPickupAdmit(o dispatchOpts) error {
	if !o.openShellRequested && o.openShellProof == "" && o.openShellBundle == "" {
		return nil
	}
	if o.openShellProof == "" || o.openShellBundle == "" {
		return refusePickup(openShellPair)
	}
	if !workerKit(o.kit) || o.pr != 0 || o.crossRepo {
		return refusePickup("OpenShell pickup requires a fresh same-repository worker")
	}
	if !openShellDigest.MatchString(o.openShellBundle) {
		return refusePickup("expected a lowercase SHA-256 digest for --openshell-bundle-sha256")
	}
	info, err := os.Lstat(o.openShellProof)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
		return refusePickup("OpenShell observation must be a regular file of at most 16384 bytes")
	}
	raw, err := readPickupFile(o.openShellProof)
	if err != nil || len(raw) > 16384 {
		return refusePickup("cannot read the OpenShell observation")
	}
	p, err := evaluation.DecodeOpenShellObservation(raw)
	if err != nil || p.Schema != "assay-openshell-observation-v1" || p.Bundle != o.openShellBundle ||
		!openShellImage.MatchString(p.Image) || p.Artifact != evaluation.ReadSetDigest([]byte(p.Output)) {
		return refusePickup("invalid OpenShell observation, result or bundle digest")
	}
	if !openShellMatchesMain(o, p) {
		return refusePickup("cannot confirm the OpenShell enrollment, Verify row, consumer or result against local origin/main")
	}
	now := dispatchClock().Unix()
	if p.Observed <= 0 || p.Observed > now || p.Expires != p.Observed+900 || now >= p.Expires {
		return refusePickup("OpenShell observation is outside its 900-second validity window")
	}
	return nil
}

// Read the enrollment and both briefs from the same local origin/main.
// Neither a dirty enrollment nor the observation can select the paths to read.
func openShellMatchesMain(o dispatchOpts, p evaluation.OpenShellObservation) bool {
	repo, err := gitcore.Open(o.root)
	if err != nil {
		return false
	}
	main, found, err := repo.LocalRefHash("refs/remotes/origin/main")
	if err != nil || !found || main != p.Revision {
		return false
	}
	raw, large, err := repo.FileAtBounded(main, openShellEnrollmentPath, 16384)
	if err != nil || large {
		return false
	}
	e, err := evaluation.DecodeOpenShellEnrollment([]byte(raw))
	if err != nil || !openShellMatchesEnrollment(e, p) || briefIDFromItem(o.item) != e.Consumer {
		return false
	}

	brief := o.brief
	if !filepath.IsAbs(brief) {
		brief = filepath.Join(o.root, brief)
	}
	if absOr(brief) != filepath.Join(absOr(o.root), filepath.FromSlash(e.ConsumerPath)) {
		return false
	}
	producer, large, err := repo.FileAtBounded(main, e.ProducerPath, pickupMaxReceipt)
	if err != nil || large || !openShellRow(e, producer) {
		return false
	}
	consumer, large, err := repo.FileAtBounded(main, e.ConsumerPath, pickupMaxReceipt)
	if err != nil || large || !openShellDependency(e, consumer) {
		return false
	}
	info, err := os.Lstat(brief)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	local, err := readPickupFile(brief)
	return err == nil && string(local) == consumer
}

func openShellMatchesEnrollment(e evaluation.OpenShellEnrollment, p evaluation.OpenShellObservation) bool {
	return e.Schema == "assay-openshell-enrollment-v1" && openShellNamespace.MatchString(e.Namespace) &&
		e.Producer != e.Consumer && openShellPath(e.Producer, e.ProducerPath) && openShellPath(e.Consumer, e.ConsumerPath) &&
		e.Producer == p.Producer && e.Consumer == p.Consumer && e.Row > 0 && e.Row == p.Row && e.Class != "" &&
		openShellDigest.MatchString(e.Command) && e.Command == p.Command && strings.TrimSpace(e.Output) != "" && e.Output == p.Output
}

func openShellPath(id, path string) bool {
	stream, num, err := evaluation.SplitBriefKey(id)
	if err != nil {
		return false
	}
	slug, ok := strings.CutPrefix(path, "docs/streams/"+stream+"/brief-"+num+"-")
	return ok && openShellSlug.MatchString(slug)
}

func openShellDependency(e evaluation.OpenShellEnrollment, consumer string) bool {
	fields, err := briefdoc.ParseMapping(briefdoc.Frontmatter(consumer))
	if err != nil || fields["brief"] != e.Namespace+":"+strings.ReplaceAll(e.Consumer, "/", ":") {
		return false
	}
	deps, _ := fields["depends"].([]any)
	seen := make(map[string]bool)
	for _, dep := range deps {
		key, ok := dep.(string)
		if _, _, err := evaluation.SplitBriefKey(key); !ok || err != nil || seen[key] || key == e.Consumer {
			return false
		}
		seen[key] = true
	}
	return seen[e.Producer]
}

func openShellRow(e evaluation.OpenShellEnrollment, producer string) bool {
	front, body, err := briefdoc.Split(producer)
	if err != nil {
		return false
	}
	fields, err := briefdoc.ParseMapping(front)
	if err != nil || fields["brief"] != e.Namespace+":"+strings.ReplaceAll(e.Producer, "/", ":") {
		return false
	}
	if rows, native, err := briefstore.Rows(producer); native {
		return err == nil && openShellCheck(e, rows)
	}
	found := false
	for _, row := range briefdoc.CompileVerification(briefdoc.Section(body, "Verify", true)) {
		if row.ID != strconv.Itoa(e.Row) {
			continue
		}
		// The enrollment hashes the exact command, including quoted whitespace.
		if found || !row.Numbered || row.ExecClass != "check" || row.ClassCell != e.Class || row.ProseLed != "" ||
			row.EnvCell != "" || row.ShellCell != "" || row.Command == "" || evaluation.ReadSetDigest([]byte(row.Command)) != e.Command {
			return false
		}
		found = true
	}
	return found
}

func openShellCheck(e evaluation.OpenShellEnrollment, rows []briefstore.Row) bool {
	for _, r := range rows {
		if r.ID == strconv.Itoa(e.Row) {
			return r.Class == "check" && r.Class == e.Class && r.Command != "" && r.Refused == "" && r.Check.Env == "" &&
				evaluation.ReadSetDigest([]byte(r.Command)) == e.Command
		}
	}
	return false // ids are unique: a list with a repeated one does not read
}
