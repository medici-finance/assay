package main

// The desk-containers/27 protected host comparison (ruling:
// https://github.com/medici-finance/assay/issues/9389#issuecomment-7869290230).
// It is the only host comparison that may record a risk-bearing row as absent
// at base, and only rows 9 and 10a are treated differently, each by a proof
// pinned to this one table and chain. Every other table, row and base keeps
// the generic rule in baselineLogsIntact. The pins identify the table; they
// do not authorize it: all three approvals are still read at every recheck.
import (
	"fmt"
	"maps"
	"strings"
)

const (
	pg27Brief     = "docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md"
	pg27Delivery  = "5cd822baba9f3eb707c60c23a0b45a98d477f412"
	pg27Parent    = "34785624361f9adda6fd6f29eeaac17a52e2a514"
	pg27Original  = "303d5def3644bca5efd7c4795fb8c84cbbcee19b"
	pg27Link1     = "e0f1dd51ddd855ad8f56574beae216ea876b2195" // row 10a
	pg27Link2     = "1871553e2a00466c89dc4c9d4da281d15b11144c" // row 9
	pg27Link3     = "995f0eeffa9941a4cb8d901959e2171c40674f23" // rows 3 and 6
	pg27VerifySHA = "66c53bcd32b3f03ec70303f7f530950482495295897c7cb9b73c26f683446e0c"
	pg27RecordSHA = "e390731162c4f292fb6e46e4e83646545b66287a63db5dddac468d3a461a4fbd"
	pg27Script    = "containers/postgres/kind-drill.sh"
	pg27Consumers = "statusgen --root . --consumers --brief desk-containers/27 --delivery " + pg27Delivery + " --base " + pg27Parent
	// The one base output row 10a may retain: the delivery is not in the base.
	pg27Refusal = "statusgen: --consumers --delivery: COULD-NOT-CHECK: delivery must be an ancestor of the checkout's HEAD"
)

// pg27Delivered judges by tree content, never by ancestry: the delivered
// script is absent from the pinned base tree and held in the pinned delivery
// tree. Both shas are pinned, so no revision is resolved and no history is
// walked.
func pg27Delivered(root string) bool {
	return !pathHeldAt(root, pg27Parent, pg27Script) && pathHeldAt(root, pg27Delivery, pg27Script)
}

// pg27Record reports whether the descriptor is the pinned record. The pin is
// the digest of the record without its one final LF, so exactly one trailing
// LF is trimmed before hashing; any other difference does not match.
func pg27Record(descriptor string) bool {
	return acceptanceSHA([]byte(strings.TrimSuffix(descriptor, "\n"))) == pg27RecordSHA
}

// pg27Pinned reports whether the comparison is the exact pinned one: a
// strong same-repository admission for the brief, the pinned descriptor, and
// the plan that descriptor yields.
func pg27Pinned(h hostBaseline) bool {
	b, err := checkBinding(h.check)
	p := h.plan
	return err == nil && b.Version == 1 && b.Tier == "strong" && b.TargetChange == 0 && b.TargetHead == "" &&
		b.Repo == "medici-finance/assay" && b.Brief == pg27Brief &&
		pg27Record(h.descriptor) &&
		p.Delivery == pg27Delivery && p.DeliveryParent == pg27Parent && p.Original == pg27Original &&
		p.Changes == "3=Command,6=Command,9=Command,10a=Command" && len(p.Added) == 0 &&
		maps.Equal(p.Revisions, map[string]string{"3": pg27Link3, "6": pg27Link3, "9": pg27Link2, "10a": pg27Link1}) &&
		acceptanceSHA([]byte(p.Verify)) == pg27VerifySHA && pg27Rows(p.Verify)
}

// pg27Rows checks the two commands the contract treats differently.
func pg27Rows(verify string) bool {
	rows, _ := numberedVerifyRows(verify)
	found := 0
	for _, r := range rows {
		switch r.ID {
		case "9":
			if r.Command != pg27Script {
				return false
			}
			found++
		case "10a":
			if r.Command != pg27Consumers {
				return false
			}
			found++
		}
	}
	return found == 2
}

// pg27Absent is row 9's proof: the shell could not find the drill script at
// the pinned base, and the base tree does not hold it while the delivery does.
func pg27Absent(root string, f failFirst) bool {
	return f.Base == ffShort(pg27Parent) && f.Exit == 127 && f.OutputDigest == "" && f.LogName == "" &&
		pg27Delivered(root)
}

// pg27Base records row 9 absent when the pinned proof holds. Nothing else
// changes, and a run that is not the pinned comparison is left as it is.
func (h hostBaseline) pg27Base(ff map[string]failFirst) {
	if !pg27Pinned(h) {
		return
	}
	if f, ok := ff["9"]; ok && f.State == baseUnproven && pg27Absent(h.root, f) {
		f.State = baseAbsent
		ff["9"] = f
	}
}

// pg27Intact replaces baselineLogsIntact for the pinned comparison. Row 9
// must be absent by the proof above, re-derived here. Row 10a must be red with
// exit 2 and must have retained the exact refusal after any configuration echo, with the delivered
// content re-read from the pinned trees. Every other risk-bearing row keeps the generic rule.
func pg27Intact(h hostBaseline, ff map[string]failFirst, risky map[string]bool) error {
	if !risky["9"] || !risky["10a"] {
		return fmt.Errorf("desk-containers/27 comparison requires rows 9 and 10a to be risk-bearing")
	}
	if f := ff["9"]; f.State != baseAbsent || !pg27Absent(h.root, f) {
		return fmt.Errorf("row 9 lacks a completed comparison with retained output")
	}
	rest := maps.Clone(risky)
	delete(rest, "9")
	if err := baselineLogsIntact(h.logs, ff, rest); err != nil {
		return err
	}
	f := ff["10a"]
	data, err := h.logs.dir.ReadFile(f.LogName)
	if err != nil || f.State != baseRed || f.Exit != 2 || f.Base != ffShort(pg27Parent) ||
		!pg27RefusalLog(string(data)) || !pg27Delivered(h.root) {
		return fmt.Errorf("row 10a base output is not the pinned delivery refusal")
	}
	return nil
}

// statusgen writes its startup configuration to stderr. Accept only a
// leading block of those lines before the exact terminal refusal. The
// complete captured bytes remain bound to the retained log digest.
func pg27RefusalLog(log string) bool {
	const prefix = "assay-config: "
	for strings.HasPrefix(log, prefix) {
		line, rest, ok := strings.Cut(log, "\n")
		if !ok || len(line) == len(prefix) || strings.ContainsAny(line, "\x00\r") {
			return false
		}
		log = rest
	}
	return log == pg27Refusal+"\n"
}
