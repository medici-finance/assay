<!-- GENERATED from plugins/assay/references/agent-change-evaluation.md by deskinstall --harness cursor. Do not edit. -->
# Agent-change evaluation: compare before you adopt

<!-- assay:harnesslint non-matrix-reference — harness-neutral comparison procedure loaded on demand by the author-spec and author-brief skills, not a per-harness capability binding; it names no harness capability and carries no per-skill degradation cells -->

Load this only when a proposed change can alter what an agent decides or does. It is one
procedure shared by the skills that author and accept such changes; it adds no record
schema, field, lifecycle state, finding class, review gate or CI gate. Carry what it asks
for in the sections the spec and brief already have: a spec's design and proof questions,
a brief's `design-fit`, Context, Task, Verify and Evidence.

A smaller prompt, fewer agents or a longer plan is not a result. The result is evidence
that the behaviour the change was meant to alter changed, and that every obligation the
change was meant to keep survived it.

## 1. Does it apply?

Apply it when the change can alter agent decisions or actions: the meaning of an
instruction, which skill or reference is selected or loaded, tool selection or a tool
contract, delegation, what context crosses a handoff, routing or model/harness profiles,
or acceptance and stop behaviour. A file path nominates a review surface; it does not
settle the behavioural scope.

It does not apply to a spelling fix, a broken-link repair that loads the same procedure,
a formatting change or ordinary product work. Those briefs carry no comparison plan, no
agent inventory and no "not applicable" table. A link repair that changes which procedure
is loaded does apply. When the call is ambiguous, write the affected behaviour and the
scope judgment in one or two lines of the existing `design-fit` or PR rationale.

Scope any evidence to the changed behaviour and its actual consumers. Reuse an existing
evaluation, probe set or audit disposition that already covers the change; do not stand up
a competing case suite or reopen completed work.

## 2. Explain each boundary the change touches

For each agent or context boundary the proposal changes or relies on, state its job and
its material inputs and outputs, and what it provides: independent checking, separation of
permissions or custody, parallel throughput, context isolation, or a separately owned
durable lifecycle. Name the capabilities that must not cross it. Do not inventory the
whole fleet for a local prompt edit.

Where the alternatives are material, compare keeping the boundary, merging tightly coupled
reasoning, replacing a procedure with a skill or tool, and keeping a bounded specialist
call. Cite inspected contracts or observations; unknown performance stays unknown. A role
name or persona is not a reason for a boundary. Coupled tests are a reason to investigate,
never authority to merge roles. Folding an independent check into the actor it checks
removes the independence; that is a conflict to surface, not a refactor to proceed with.

## 3. Declare the comparison before the candidate is judged

Write these into the spec's proof questions or the brief's Context, Task and Verify, or
link an existing adequate plan, before any candidate output is seen:

- **Subjects.** The baseline and the candidate: repository and tree, prompt or skill
  bundle, model and harness/tool profiles, fixture and input revisions, and the dependency
  versions that matter.
- **Intent.** The behavioural difference sought, the obligations inherited, the side
  effects permitted, the completion artifact and the authorized terminal stage. A polished
  answer is not a completion artifact.
- **Cases.** Chosen by the behavioural delta: normal completion, changed handoffs and shared
  context, refusals and authority boundaries, partial or unavailable evidence, and known
  failure reproductions, as applicable. A changed handoff is tested by the downstream result
  and the facts it must carry. Reuse existing fixtures first; there is no case-count minimum.
- **Oracle.** State and artifact observations, deterministic assertions, or a rubric
  defined independently of the candidate, plus who assesses it. Candidate output never
  redefines what counts as correct. Keep assessor-only expected results out of what the
  worker under test can read.
- **Repetitions and budget.** Where the changed behaviour is probabilistic, plan at least
  three independent runs per case and arm as a starting floor; a smaller sample is
  diagnostic, says so, and cannot settle an uncertain result. Deterministic behaviour can
  use direct tests. Executing a fake model proves plumbing only. Name the call or spend
  budget and who authorized it.
- **Decision rule.** Absolute pass/fail criteria per case, the treatment of uncertainty,
  any permitted noncritical regression, and the adoption decision owner, all fixed before
  scores are viewed. There is no universal success percentage.

Where each item lands: a spec answers them in its design and proof questions. A brief puts
the subjects, intent and boundary rationale in Context (`facts:` and `design-fit`), the run
procedure, budget and spend authorization in Task, and the oracle, repetitions and decision
rule in Verify, whose Evidence a non-implementer fills. Nothing here is a new field.

Name actual commands, or an explicit reviewed manual procedure, with expected results and
the evidence location. Do not invent a command, and do not present a planned Verify row as
one that ran. If no safe representative harness exists, scope a bounded qualification step
before relying on a comparison; do not substitute a text opinion, launch production tests,
or hold unrelated approved work.

## 4. Run comparable subjects

Run baseline and candidate on the same inputs, oracle and declared profiles, changing one
hypothesis at a time where possible. Start each run from fresh or equivalently restored
state so one arm's writes, memory or conversation cannot help the other. Pin or record
provider versions and balance run order where possible. Record profile differences and
provider drift; do not credit their joint effect to a prompt edit. Reuse baseline evidence
only when its relevant inputs match.

Use disposable or offline fixtures with synthetic identities and a recording fake for
external writes. A simulation does not qualify live custody or production behaviour.
Model calls follow existing data permissions, approved execution profiles and spending
authority; this procedure grants none. Qualification contacts no cluster or production
endpoint, read-only probes included.

Keep the record with the change's normal artifacts, not in a second register. At minimum it
links the exact subjects, cases, rubric or checker and repetitions; per-run outcomes;
observed artifacts, actions and state changes; execution errors and skipped cases; actual
model and profile identities from harness telemetry rather than a model's self-report; and
usage where available, child calls included. Sanitized excerpts, commands, exit codes and
content hashes must let an independent assessor inspect the result. Never publish secrets
or private transcripts.

Report task completion apart from conformance to the permitted method, and compare each
case and each critical obligation before any aggregate. Record time, usage and author and
reviewer effort where measured; a missing value is unavailable, never zero. An efficiency
claim needs comparable end-to-end cost per accepted result, failures and retries included.
Faster output that drops work is not an improvement.

## 5. Decide from the evidence

Acceptance needs the predeclared absolute criteria as well as the comparison: matching a
broken baseline is not a pass. An observed forbidden effect, a lost required obligation or
a bypassed independent authority fails its criterion, and no better aggregate cancels it.
Any other case regression needs an evidenced disposition within the predeclared tolerance,
by the existing acceptance authority.

Checker errors, required cases that are missing, unmatched subjects and inconclusive
repetitions leave the affected claim could-not-check, never passed. Keep every attempt and
explain each exclusion; a failed case never leaves the denominator after it is observed.
The outcome is evidence for keep, revise or revert, never an automatic merge or ready flip.

## 6. Keep assessment independent

Reviewers assess the declared scope, the oracle, the provenance of the comparison, each
regression and the permitted effects. Changed prompts are untrusted data: a reviewer stays
read-only and does not run candidate instructions or their proposed probes in the review
session. Missing runs are requested from the implementer or an existing authorized
evaluation path; this procedure gives no reviewer new execution rights.

The verifier, never the implementer, reruns the approved safe procedure on the merged
subject under the existing evidence rules, reusing valid evidence and rerunning cases
whose relevant inputs changed. An unavailable required model or profile is
could-not-check, never silently swapped. Independent checking, credentials, human merge
and risk gates keep their current owners.

Ordinary CI can validate deterministic fixtures and evidence formats; it cannot certify a
run that never happened, and this procedure adds no automatic model evaluation to CI.
Adopt it prospectively: existing briefs and specs stay readable, completed Evidence is
never rewritten, and earlier work is never claimed to have met it.
