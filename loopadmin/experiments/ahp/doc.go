// Package ahp is an offline comparator for agent-execution/12: it compares a
// minimal read-only Agent Host Protocol (AHP) subscriber with a model of the
// existing deskd terminal path, against independently written expected
// observations.
//
// It is an experiment, not a supported adapter. Nothing here opens a socket,
// starts a process, reads a credential or writes to an agent. The "host" is an
// in-memory simulation driven by a synthetic fixture (testdata/session.json)
// whose message shapes are transcribed from the public AHP specification 1.1.0
// (tag spec/v1.1.0); it is a FIXTURE, not executed interoperability with any
// AHP implementation or SDK. The terminal arm is a MODEL of the deskd ring and
// follower semantics (deskd/internal/terminal/ring.go and follow.go); the real
// baseline is exercised by the deskd module's own tests, which this module
// cannot import.
//
// Three properties are the point of the experiment:
//
//   - a snapshot is current state at a sequence number, never complete
//     history: a viewer that recovered through a snapshot, or attached
//     mid-session, reports the unobserved range as a visible gap;
//   - an answer to a pending request is bound to the desk's current
//     incarnation, not to a session URI or call id alone, so a replacement
//     desk under the same name never receives a stale answer;
//   - a fallback never fabricates a terminal and never retries a write.
//
// The comparison is reported in docs/reports/agent-execution/ahp.md.
package ahp
