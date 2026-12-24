package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/handoff"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/strict"
)

// What a worker's brief was written from is checked before its claim: a context receipt, the receipts of the producers it
// consumes from, and an OpenShell observation.

const nothingYet = "Nothing was claimed and no worktree was created"

func pickupRefusal(why string) error { return refuse(stepClaim, "%s. "+nothingYet+".", why) }

func (p *plan) pickUp(o *options) (err error) {
	if p.context, err = o.contextPickup(); err != nil {
		return err
	}
	sourced := p.sourced(o)
	if p.receipts, err = sourced.producerReceipts(); err != nil {
		return err
	}
	return sourced.shellPickup()
}

// pickup is a context receipt that was found current.
type pickup struct {
	prior, merged, schema, coverage, scope string
	findings                               []handoff.Finding
}

func (o *options) contextPickup() (*pickup, error) {
	snapshot, receipt := strings.TrimSpace(o.snapshot), strings.TrimSpace(o.receipt)
	hold := func(format string, a ...any) (*pickup, error) {
		return nil, kit.Refusedf("dispatch HELD on context pickup — step %s: %s. "+nothingYet+"; this is a delay, "+
			"not a verdict. Reconcile or restore the context, then dispatch again.", stepClaim, fmt.Sprintf(format, a...))
	}
	switch {
	case snapshot == "" && receipt == "":
		return nil, nil
	case snapshot == "" || receipt == "":
		return nil, pickupRefusal("--context-snapshot and --context-receipt are given together or not at all")
	case !o.worker():
		return nil, pickupRefusal("context pickup admission applies to the implementer kits, not --kit " + o.kit)
	}
	raw, err := readLimited(receipt)
	if err != nil {
		return hold("the context receipt could not be read (%v): could-not-check", err)
	}
	prior, err := handoff.Decode(raw)
	if handoff.RuleOf(err) == handoff.RuleSchemaVersion {
		return nil, pickupRefusal(fmt.Sprintf("the context receipt's schema is not one this deskdispatch validates (%s, %s, %s): %v. "+
			"It is not admitted unchecked. Dispatch without --context-receipt and follow the manual bootstrap "+
			"(implementation-pickup.md), or upgrade to an Assay release that ships that schema.",
			handoff.SchemaV1, handoff.SchemaV2, handoff.SchemaV3, err))
	} else if err != nil {
		return nil, pickupRefusal(fmt.Sprintf("the context receipt does not validate: %v", err))
	}
	root, err := os.OpenRoot(snapshot)
	if err != nil {
		return hold("the context snapshot could not be opened (%v): could-not-check", err)
	}
	defer root.Close()
	now, err := handoff.Load(root.FS())
	if err != nil {
		return hold("the context snapshot could not be read (%v): could-not-check", err)
	}
	merged, findings, err := handoff.Recheck(prior, now)
	if err != nil {
		return hold("the recheck could not run (%v): could-not-check", err)
	}
	for _, class := range [][2]string{{handoff.Reconcile, "must be reconciled before implementation"}, {handoff.Hold, "cannot be confirmed current"}} {
		var found []string
		for _, f := range findings {
			if f.Class == class[0] {
				found = append(found, f.Scope+": "+f.Reason)
			}
		}
		if len(found) > 0 {
			return hold("receipt %s %s: %s", prior.Digest(), class[1], strings.Join(found, "; "))
		}
	}
	p := &pickup{prior.Digest(), merged.Digest(), merged.Schema, merged.Discovery.Coverage.State, handoff.ArchitectureOnly, findings}
	if merged.Product != nil {
		p.scope = handoff.ProductAssessed
	}
	return p, nil
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, handoff.MaxInputBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > handoff.MaxInputBytes {
		return nil, fmt.Errorf("larger than %d bytes", handoff.MaxInputBytes)
	}
	return b, nil
}

func (p *pickup) write(b *strings.Builder) {
	if p == nil {
		return
	}
	fmt.Fprintf(b, "\n## Context pickup receipt\n\ndeskdispatch rechecked context receipt `%s` against the current snapshot before the claim "+
		"(statusgen context recheck semantics) and admitted it. Start your Architecture pickup assessment from it; "+
		"do not create a second register.\n\n", p.prior)
	fmt.Fprintf(b, "- **Merged receipt:** `%s` (%s)\n", p.merged, p.schema)
	fmt.Fprintf(b, "- **Coverage:** %s; scope: %s\n", p.coverage, p.scope)
	if len(p.findings) == 0 {
		b.WriteString("- **Findings:** none: the receipt is current\n")
	}
	for _, f := range p.findings {
		fmt.Fprintf(b, "- **%s:** %s: %s\n", f.Class, f.Scope, f.Reason)
	}
	b.WriteString("\nRecheck it with `statusgen context recheck` on resume and after a material scope or target change.\n")
}

// receiptHandoff is what statusgen says of one producer's delivery to this brief. Its name shows in a decoding error.
type receiptHandoff struct {
	Producer string `json:"producer"`
	Consumer string `json:"consumer"`
	Contract string `json:"contract"`
	State    string `json:"state"`
	Hold     string `json:"hold"`
	Owner    string `json:"owner"`
	Reason   string `json:"reason"`
	Digest   string `json:"digest"`
	Landing  string `json:"landing_commit"`
	Result   string `json:"result"`
	Next     string `json:"next"`
}

var (
	receiptDigest = regexp.MustCompile(`^cr1-[0-9a-f]{24}$`)
	briefFile     = regexp.MustCompile(`^brief-([0-9]+[a-z]?)(?:-.*)?\.md$`)
)

func receiptHold(format string, a ...any) error {
	return kit.Refusedf("dispatch HELD on consumer receipt — step %s: %s. "+nothingYet+"; this is a delay, "+
		"not a verdict. The receipt was derived again against main as this checkout last fetched it; a receipt or "+
		"digest supplied with the request is never read.", stepClaim, fmt.Sprintf(format, a...))
}

// producerReceipts has statusgen derive the receipts that the brief starts from, and refuses one that is not current.
func (o *options) producerReceipts() ([]receiptHandoff, error) {
	if !o.worker() || o.pr > 0 || strings.TrimSpace(o.brief) == "" {
		return nil, nil
	}
	stream := filepath.Dir(o.briefPath())
	streams := filepath.Dir(stream)
	docs := filepath.Dir(streams)
	m := briefFile.FindStringSubmatch(filepath.Base(o.brief))
	if m == nil || filepath.Base(streams) != "streams" || filepath.Base(docs) != "docs" || !declaresHandoffs(streams) {
		return nil, nil
	}
	root, consumer := filepath.Dir(docs), filepath.Base(stream)+"/"+m[1]
	underived := func(why string) ([]receiptHandoff, error) {
		return nil, receiptHold("the receipts for %s could not be derived (%s): could-not-check", consumer, why)
	}
	bin, err := installed(statusgen)
	if err != nil {
		return underived(statusgen + " is not on PATH")
	}
	r := call(root, nil, bin, "--root", root, "--eligibility", "--consumer-receipts", "--forge", "--json")
	if r.Failed() {
		return underived("statusgen --eligibility failed: " + r.Said())
	}
	var rows []struct {
		ID       string           `json:"id"`
		Handoffs []receiptHandoff `json:"handoffs"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &rows); err != nil {
		return nil, receiptHold("the eligibility output for %s could not be read (%v): could-not-check", consumer, err)
	}
	found := false
	var admitted []receiptHandoff
	for _, row := range rows {
		if row.ID != consumer {
			continue
		}
		found = true
		for _, h := range row.Handoffs {
			switch {
			case h.Consumer != consumer:
				return nil, receiptHold("the receipt from %s names consumer %s, not %s: receipt-wrong-consumer (owner: producer's author)",
					h.Producer, h.Consumer, consumer)
			case h.State == "satisfied" && receiptDigest.MatchString(h.Digest) && fullID.MatchString(h.Landing):
				admitted = append(admitted, h)
			case h.Hold != "":
				return nil, receiptHold("the receipt from %s is not current: %s (owner: %s; next: %s)", h.Producer, h.Hold, h.Owner, h.Next)
			case h.Reason != "":
				return nil, receiptHold("the receipt from %s cannot be confirmed: %s: could-not-check", h.Producer, h.Reason)
			default:
				return nil, receiptHold("the receipt from %s cannot be confirmed: no receipt: could-not-check", h.Producer)
			}
		}
	}
	if !found {
		return nil, receiptHold("statusgen reported no eligibility for %s, so its handoff edges cannot be confirmed: could-not-check", consumer)
	}
	slices.SortStableFunc(admitted, func(a, b receiptHandoff) int { return strings.Compare(a.Producer, b.Producer) })
	return admitted, nil
}

// declaresHandoffs says whether any brief has a handoffs key; only then is the forge asked.
func declaresHandoffs(streams string) bool {
	paths, _ := filepath.Glob(filepath.Join(streams, "*", "brief-*.md"))
	return slices.ContainsFunc(paths, func(path string) bool {
		f, err := os.Open(path)
		if err != nil {
			return false
		}
		defer f.Close()
		in := bufio.NewScanner(f)
		in.Buffer(make([]byte, 64<<10), 1<<20)
		for first := true; in.Scan(); first = false {
			line := strings.TrimRight(in.Text(), "\r")
			if first != (line == "---") {
				return false
			}
			if strings.HasPrefix(line, "handoffs:") {
				return true
			}
		}
		return false
	})
}

func writeReceipts(b *strings.Builder, all []receiptHandoff) {
	if len(all) == 0 {
		return
	}
	b.WriteString("\n## Consumer receipt\n\nThis brief starts from a producer's landed delivery before that producer is verified. deskdispatch " +
		"derived each receipt again before the claim, against main as its checkout last fetched it, and admitted it.\n\n")
	for _, r := range all {
		fmt.Fprintf(b, "- `%s`: producer %s, landing commit `%s`, contract row %s %s\n", r.Digest, r.Producer, r.Landing, r.Contract, r.Result)
	}
	b.WriteString("\nRun your first test against the landing commit above, before any other change. The producer is not " +
		"verified: if its verification fails or its delivery is reverted, the receipt goes stale and this work waits.\n")
}

const shellCap = 16384

var (
	shellNamespace = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*$`)
	shellFile      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*[.]md$`)
	shellImage     = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(?::[0-9]+)?(?:/[a-z0-9][a-z0-9._-]*)+(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?@sha256:[0-9a-f]{64}$`)
)

type shellObservation struct {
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

type shellEnrollment struct {
	Schema       string `json:"schema"`
	Namespace    string `json:"namespace"`
	Producer     string `json:"producer"`
	ProducerPath string `json:"producer_path"`
	Consumer     string `json:"consumer"`
	ConsumerPath string `json:"consumer_path"`
	Row          int    `json:"row"`
	Class        string `json:"class"`
	Command      string `json:"command_sha256"`
	Output       string `json:"output"`
}

// decodeAll decodes an object that must have every field.
func decodeAll(raw []byte, to any) error {
	if err := strict.Decode(raw, to); err != nil {
		return err
	}
	var given map[string]*json.RawMessage
	if err := json.Unmarshal(raw, &given); err != nil {
		return err
	}
	for _, v := range given {
		if v == nil {
			return errors.New("null field")
		}
	}
	if len(given) != reflect.TypeOf(to).Elem().NumField() {
		return errors.New("missing field")
	}
	return nil
}

// shellPickup admits an observation of the enrolled producer's row, checked against main as it is here.
func (o *options) shellPickup() error {
	if !o.shellAsked && o.shellProof == "" && o.shellBundle == "" {
		return nil
	}
	if o.shellProof == "" || o.shellBundle == "" {
		return pickupRefusal("--openshell-proof and --openshell-bundle-sha256 require two nonempty values")
	}
	if !o.worker() || o.pr != 0 || o.crossRepo {
		return pickupRefusal("OpenShell pickup requires a fresh same-repository worker")
	}
	if !sha256Text.MatchString(o.shellBundle) {
		return pickupRefusal("expected a lowercase SHA-256 digest for --openshell-bundle-sha256")
	}
	fi, err := os.Lstat(o.shellProof)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > shellCap {
		return pickupRefusal("OpenShell observation must be a regular file of at most 16384 bytes")
	}
	raw, err := readLimited(o.shellProof)
	if err != nil || len(raw) > shellCap {
		return pickupRefusal("cannot read the OpenShell observation")
	}
	var seen shellObservation
	if err := decodeAll(raw, &seen); err != nil || seen.Schema != "assay-openshell-observation-v1" || seen.Bundle != o.shellBundle ||
		!shellImage.MatchString(seen.Image) || seen.Artifact != kit.Sha256Hex([]byte(seen.Output)) {
		return pickupRefusal("invalid OpenShell observation, result or bundle digest")
	}
	if !o.enrolled(seen) {
		return pickupRefusal("cannot confirm the OpenShell enrollment, Verify row, consumer or result against local origin/main")
	}
	if now := time.Now().Unix(); seen.Observed <= 0 || seen.Observed > now || seen.Expires != seen.Observed+900 || now >= seen.Expires {
		return pickupRefusal("OpenShell observation is outside its 900-second validity window")
	}
	return nil
}

func (o *options) enrolled(seen shellObservation) bool {
	repo, err := git.Open(o.root)
	if err != nil {
		return false
	}
	main, found, err := repo.DirectRef("refs/remotes/origin/main")
	if err != nil || !found || main != seen.Revision {
		return false
	}
	read := func(path string, limit int64) (string, bool) {
		text, large, err := repo.BoundedFileAt(main, path, limit)
		return text, err == nil && !large
	}
	var e shellEnrollment
	raw, ok := read("containers/openshell/enrollment.json", shellCap)
	if !ok || decodeAll([]byte(raw), &e) != nil || !e.matches(seen) || briefID(o.item) != e.Consumer {
		return false
	}
	path := absolute(o.briefPath())
	if path != filepath.Join(absolute(o.root), filepath.FromSlash(e.ConsumerPath)) {
		return false
	}
	producer, ok := read(e.ProducerPath, handoff.MaxInputBytes)
	if !ok || !e.hasRow(producer) {
		return false
	}
	consumer, ok := read(e.ConsumerPath, handoff.MaxInputBytes)
	if !ok || !e.isNeeded(consumer) {
		return false
	}
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	local, err := readLimited(path)
	return err == nil && string(local) == consumer
}

func (e shellEnrollment) matches(seen shellObservation) bool {
	at := func(id, path string) bool {
		stream, number, err := outcome.SplitBrief(id)
		name, ok := strings.CutPrefix(path, "docs/streams/"+stream+"/brief-"+number+"-")
		return err == nil && ok && shellFile.MatchString(name)
	}
	return e.Schema == "assay-openshell-enrollment-v1" && shellNamespace.MatchString(e.Namespace) && e.Producer != e.Consumer &&
		at(e.Producer, e.ProducerPath) && at(e.Consumer, e.ConsumerPath) && e.Producer == seen.Producer && e.Consumer == seen.Consumer &&
		e.Row > 0 && e.Row == seen.Row && e.Class != "" && sha256Text.MatchString(e.Command) && e.Command == seen.Command &&
		strings.TrimSpace(e.Output) != "" && e.Output == seen.Output
}

func (e shellEnrollment) names(id string) string {
	return e.Namespace + ":" + strings.ReplaceAll(id, "/", ":")
}

// isNeeded says whether the consumer's brief depends on the producer.
func (e shellEnrollment) isNeeded(consumer string) bool {
	fields, err := briefdoc.ParseMapping(briefdoc.Frontmatter(consumer))
	if err != nil || fields["brief"] != e.names(e.Consumer) {
		return false
	}
	depends, _ := fields["depends"].([]any)
	seen := map[string]bool{}
	for _, d := range depends {
		key, _ := d.(string)
		if _, _, err := outcome.SplitBrief(key); err != nil || seen[key] || key == e.Consumer {
			return false
		}
		seen[key] = true
	}
	return seen[e.Producer]
}

// hasRow says whether the producer's brief has the enrolled Verify row, once and with nothing special about it.
func (e shellEnrollment) hasRow(producer string) bool {
	front, body, err := briefdoc.Split(producer)
	if err != nil {
		return false
	}
	fields, err := briefdoc.ParseMapping(front)
	if err != nil || fields["brief"] != e.names(e.Producer) {
		return false
	}
	found := false
	for _, r := range briefdoc.CompileVerification(briefdoc.Section(body, "Verify", true)) {
		if r.ID != strconv.Itoa(e.Row) {
			continue
		}
		if found || !r.Numbered || r.ExecClass != "check" || r.ClassCell != e.Class || r.ProseLed != "" || r.EnvCell != "" ||
			r.ShellCell != "" || r.Command == "" || kit.Sha256Hex([]byte(r.Command)) != e.Command {
			return false
		}
		found = true
	}
	return found
}
