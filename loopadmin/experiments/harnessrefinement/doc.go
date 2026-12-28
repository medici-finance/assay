// Package harnessrefinement is an offline experiment (agent-execution/07). It
// checks the protocol a governed harness-refinement trial would need before
// any model-backed run: proposals limited to experiment-owned prompt, skill
// and tool-guidance artifacts, isolated executors with no effect or operator
// authority, an independently owned held-out evaluator whose oracle the
// executor cannot read, selection frozen before results are revealed, and
// cost accounting that keeps every stage and every unknown figure.
//
// Everything here is a deterministic fixture. Editors, executors and the
// evaluator are fakes; no model, provider, network or live infrastructure is
// contacted. A passing run establishes that the protocol detects what it is
// meant to detect on these fixtures. It measures no model-backed benefit, it
// activates no profile, and nothing it returns is an acceptance decision or
// an authority grant. A proposed bundle stays an untrusted proposal until the
// existing review and profile-adoption owner accepts it.
//
// The package consumes the execution-profile/v1 qualified profile
// (runner.DecodeQualifiedProfile) and the prepared-environment/v1 receipt
// (workspace.Decode and Receipt.Admit) unchanged. It adds no launcher,
// scheduler, memory authority or credential path.
//
// Each named test has mutation entries in testdata/mutations.json:
//
//	cd loopadmin && GOWORK=off go run ./mutate -map testdata/mutations.json -test TestHarnessRefinementProtectedBundle
//	cd loopadmin && GOWORK=off go run ./mutate -map testdata/mutations.json -test TestHarnessRefinementHeldoutAndContamination
//	cd loopadmin && GOWORK=off go run ./mutate -map testdata/mutations.json -test TestHarnessRefinementCostAndEvidence
package harnessrefinement
