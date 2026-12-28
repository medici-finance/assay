package axcompat

import (
	"fmt"
	"slices"

	"github.com/medici-finance/assay/loopadmin/runner"
)

// LaunchState is what one CreateTask exchange establishes about a launch.
type LaunchState string

const (
	// LaunchCreated: a task with this mapping's exact spec exists under its
	// name. Creation is not preparation, and neither is completed work.
	LaunchCreated LaunchState = "created"
	// LaunchPartial: a readback found this mapping's exact spec under its
	// name in phase Pending, which a transient provisioning failure leaves
	// when its best-effort status write succeeds (claim partial-creation). A
	// retry with the same spec is accepted while it stays Pending.
	LaunchPartial LaunchState = "partial"
	// LaunchConflict: another spec holds the name.
	LaunchConflict LaunchState = "conflict"
	// LaunchRefused: the server definitely rejected the request.
	LaunchRefused LaunchState = "refused"
	// LaunchUnknown: the exchange does not establish whether the launch
	// exists. It is never read as "not launched".
	LaunchUnknown LaunchState = "unknown"
)

// Readback is a later read of the task by atespace and name, with the phase
// the read reported.
type Readback struct {
	Found bool
	Task  Task
	Phase string
}

// ReconcileCreate classifies one create exchange. code is the gRPC status code
// name of the reply, or "" when no reply arrived. A FailedPrecondition is the
// same answer for this invocation's own earlier success and for a foreign
// task under the name (claim lost-acknowledgment), so it and every other
// ambiguous reply need a readback whose spec is compared with the mapping's.
// Unavailable is one of them (claim partial-creation): it is also the
// transport code for a request that never reached the server, and the
// server's Pending status write discards its error, so the reply alone
// establishes neither a record nor a retryable phase. A task that is not
// found after an ambiguous reply is still unknown: AX has no idempotency
// key, and an earlier create may still be in flight.
func ReconcileCreate(mine Task, code string, read *Readback) LaunchState {
	switch code {
	case "OK":
		return LaunchCreated
	case "InvalidArgument":
		return LaunchRefused
	}
	if read == nil || !read.Found {
		return LaunchUnknown
	}
	if read.Task.Metadata != mine.Metadata || !sameSpec(read.Task.Spec, mine.Spec) {
		return LaunchConflict
	}
	if read.Phase == "Pending" {
		return LaunchPartial
	}
	return LaunchCreated
}

func sameSpec(a, b TaskSpec) bool {
	return a.Image == b.Image && a.Debug == b.Debug &&
		slices.Equal(a.Command, b.Command) && slices.Equal(a.Env, b.Env) &&
		slices.Equal(a.Workspaces, b.Workspaces)
}

// Status is a task's control-plane status: its phase and the reason on its
// Ready condition.
type Status struct {
	Phase       string
	ReadyReason string
}

// WorkCompleted reports whether a control-plane status establishes that the
// task's command completed its work. At the pinned revision it never does
// (claim process-completion): the control plane does not read the command's
// exit status, Ready with reason TaskRunning means the sandbox is up and its
// workspace reported ready, a Failed phase records a provisioning failure,
// and nothing in the server sets a Completed phase. Every status is unknown.
func WorkCompleted(s Status) error {
	return fmt.Errorf("%w: task command completion (phase %q)", runner.ErrCapabilityUnknown, phaseName(s.Phase))
}

// phaseName keeps a status value out of an error unless it is one of the
// phases the pinned source names.
func phaseName(p string) string {
	switch p {
	case "Pending", "Suspended", "Running", "Failed", "Terminating", "Completed":
		return p
	}
	return "other"
}
