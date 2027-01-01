package contract

import (
	"fmt"
	"io"
	"sort"
)

type rule struct{ Tag, Checks string }

// rules is every rule the three validators apply; each one makes its command exit nonzero.
var rules = []rule{
	{rulePatternEffectExceedsRole, "a pattern node whose declared effect kind is not permitted for its role, per the role-to-effect-kind table in spec/workflow-pattern-v1.md §7 — a generated instance would carry a permission its role does not hold"},
	{rulePatternReviewSameRole, "a pattern node whose evidence includes a review claim but shares its role with the node that produced its input — the implementer<->reviewer separation is not machine-checked"},
	{rulePatternJoinNotCheck, "a pattern's `join` names a node whose kind is not `check` — the pattern has no independent integration check"},
	{rulePatternRiskInputMissing, "a pattern's `risk-input` omits one of the four risk-class verdicts (low/standard/elevated/human) — an instance of that risk class has no declared mandatory gates"},
	{rulePatternHumanFloor, "a pattern node that outputs a human-floor artifact (`merge-commit`, `release`, `deployment`) without being a human decision, or any effect targeting one — an automated node could take an act reserved to a person"},
	{rulePatternHumanRole, "a pattern node with `role: human` that is not a `kind: decision` or that declares effects — human ownership could become an automated act"},
	{rulePatternSchemaViolation, "a pattern file that breaks workflow-pattern-v1's shape (an unknown key, a missing field, a value outside its enum, a node id declared twice) — a generated instance would read a pattern the schema does not describe"},
	{rulePatternEffectTargetUnowned, "a non-effect-kind pattern node declares an effect whose target is not among its own outputs — a node claiming a consequence outside its own declared output boundary"},
	{rulePatternSignalInput, "a signal pattern whose signal input is malformed or off an entry node, whose input classes differ from the declared signal classes, that has a node unreachable from the signal input, or whose class names a missing exit or an incomplete gate-red record — a class could escape the rules that range over the input"},
	{rulePatternReplayMandatory, "a signal pattern with no node producing the reserved `replay-fixture` artifact, or a producer that owes it under no mandatory command claim — a fix could land with no reproduction of the failure"},
	{rulePatternAdmissionOpen, "a signal class admitting a trigger outside schedule/push, push from a ref other than refs/heads/main, or no admission at all while any node in the pattern declares effects — a run of unchecked provenance could reach an automated effect"},
	{rulePatternRemedySetOpen, "a signal class listing a remedy outside the closed remedy set, a mechanical exit with no remedy or not kind effect, or no `.github/` refused-path while any node declares effects — an automated fix could touch gate configuration"},
	{rulePatternJudgementDefault, "a signal class whose judgement exit is not a human decision with options and a default among them — the person closing the decision gets no recommended next step"},
	{rulePatternCulpritRecord, "a culprit record whose fields are not the fixed six, or whose default or withheld class is not judgement, or whose withheld file is not null — a withheld or unresolved culprit could route to the mechanical exit"},
	{rulePatternDecisionOptions, "`options`, `default` or `containment` on a node that is not a decision, a default outside the node's options, or a duplicate option — a non-decision node would carry a person's choice"},
	{rulePatternContainmentSet, "a containment list that is not exactly the five containment values, on a node that is not an effect-free human decision, with a pre-selected default, a signal pattern without exactly one containment node, or an effect that a path from the signal input reaches without passing that node — containment could become an automated act, or an effect could come before it"},
	{ruleRRSchemaViolation, "a runtime resource record that breaks runtime-resource-v1's shape, repeats an effect id, or carries a ttl, lifetime or timestamp the rules cannot evaluate"},
	{ruleRRUnknownAdapter, "a runtime resource record whose adapter is not in the adapter registry, is not registered for the record's class, or does not implement a verb the record uses"},
	{ruleRRTTLExceedsBound, "a runtime resource requested for longer than its adapter's registered max-ttl"},
	{ruleRRExpired, "an unclaimed runtime resource past its ttl, or a claimed one past its retention, still recorded as live"},
	{ruleRRClaimWithoutPrincipal, "a runtime resource claim (or a release of a claimed resource) not authorized by a human or organization principal, or ownership no succeeded claim backs"},
	{ruleRRUnreconciledRelease, "a runtime resource release counted done with no later reconcile receipt observing the resource absent"},
	{ruleRRUnreconciledEffect, "a runtime resource effect with outcome unknown left unreconciled, or another effect issued while one is pending"},
	{ruleRRReceiptMissing, "a runtime resource effect recorded succeeded with no adapter receipt"},
	{ruleRRStateUnsupported, "a runtime resource record whose state is not the one its receipts support, read in order (the latest authoritative observation wins), or whose receipt time is outside its effect's window"},
	{ruleRRCredentialNotRotated, "a runtime resource claim with no recorded rotation of the agent credential, or a release with no recorded revocation"},
	{ruleRRCredentialOutlivesTTL, "a runtime resource whose agent credential lifetime exceeds the resource's ttl"},
	{ruleInstanceHumanNode, "a node with `role: human` that carries an actor, effects or attempts"},
	{ruleInstanceSchema, "an instance that breaks workflow-instance-v1's shape"},
	{ruleInstanceCapability, "an instance that requires a capability this reader does not implement"},
	{ruleInstanceProjection, "an execution-state projection version this reader does not understand"},
	{ruleInstanceCredential, "credential-shaped content anywhere in an instance"},
	{ruleInstanceIdentity, "an instance, node or attempt id that does not follow from the one above it"},
	{ruleInstanceCrossCell, "an instance, or an actor in it, that belongs to another Cell"},
	{ruleInstanceCapMinted, "an actor capability its role does not hold"},
	{ruleInstanceEffectActor, "an effect its node's actor may not perform"},
	{ruleInstanceEffectPattern, "an effect the pattern node does not declare"},
	{ruleInstanceNodeMismatch, "a node set, kind, role or edge that differs from the pattern"},
	{ruleInstancePatternUnbound, "an instance whose pattern is not in the root, or cannot be read"},
	{ruleInstancePatternInvalid, "an instance whose pattern does not pass the pattern lint"},
	{ruleInstancePatternDrift, "an instance pinned to another version or digest of its pattern"},
	{ruleInstanceAcceptStale, "an instance bound to an acceptance version the work item has left"},
	{ruleInstanceAcceptUnknown, "a work item whose acceptance version cannot be read"},
	{ruleInstanceTrust, "a reporter's statement standing as a disposition, or trust raised without an authority"},
	{ruleInstanceGeneration, "a record from an assignment generation that has been replaced"},
	{ruleInstanceTruncation, "an input that was cut short and does not say so"},
	{ruleInstanceDecisionNode, "a decision that names no node of the instance"},
	{ruleInstanceRewrite, "the same instance id with a changed contract"},
	{ruleInstanceRecordRewritten, "an attempt or decision that was changed or dropped in a later revision"},
	{ruleInstanceSupersession, "a superseding instance that does not match the one it replaces"},
	{ruleInstanceSubstituted, "an assignment changed without a new generation"},
	{ruleInstanceSeal, "an exported instance altered after its export"},
	{ruleInstanceUnreadable, "an instance that cannot be read or parsed"},
}

// Rules prints one table row for each rule.
func Rules(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintf(stderr, "assay-workflow rules: unexpected argument %q\n", args[0])
		return 2
	}
	sorted := append([]rule(nil), rules...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Tag < sorted[j].Tag })
	for _, r := range sorted {
		_, _ = fmt.Fprintf(stdout, "| `%s` | %s | fatal |\n", r.Tag, r.Checks)
	}
	return 0
}
