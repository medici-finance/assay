---
id: DR-crossrepo-transition
date: "2026-12-02"
title: "Admit an approved acceptance transition for a cross-repository (version 2) brief on the host lane and in the container-netns bracket: every transition coordinate names the tracking repository, the receipt binds both commits and the brief digest, and the approval repository is binding.Repo (desktools-v2/83, option 1); proposed, not yet ratified"
consequence: major
decided-by: "human:<name>"
alternatives:
  - "Option 2 on #6701: admit version 2 transitions on the host lane only and keep the version 2 bracket refused. Not chosen by the ruling on #6701. It is smaller, but a host without `unshare --net` keeps every check:ci row of such a brief could-not-run, which is the case the issue exists to close."
  - "Option 3 on #6701: no mechanism change; reshape or split each affected brief so that its amended rows sit in a same-repository brief. Not chosen by the ruling on #6701. Every such reshape is itself a reviewed Verify-table change, and the next cross-repository brief with an approved transition reopens the gap."
  - "Within option 1, resolve the transition coordinates in the deliverable repository. Not chosen. The protected Verify table, its history and its Evidence live in the tracking repository; the deliverable home holds none of them, so a coordinate resolved there would authenticate a table the approval never named."
  - "Within option 1, read the approval from whichever repository the tracking checkout's `origin` names, as the same-repository path does today. Not chosen. The planner would then trust a value it never compares with the binding: an `origin` changed after the binding was made, for example to a fork or mirror carrying the same history and brief path, would supply an approval the attested tracking repository never recorded. The chosen design reads the approval from `binding.Repo` and refuses when the origin differs from it. That comparison detects an origin that drifted after the binding was made. It does not by itself decide which repository may be `binding.Repo`, because the binding producer takes `binding.Repo` from the same checkout's origin; the threat-model delta names the checks that do."
accepted:
  - "Proposed, not ruled. Every coordinate a transition record carries (`delivery`, `base` and `original` on the `Verification-Table:` line; `amendment`, and `predecessor` on a chained link) names a commit of the tracking repository, `binding.Repo`, and resolves only in the tracking checkout. No coordinate names a commit of the deliverable repository."
  - "Proposed, not ruled. The approval repository is `binding.Repo`. The tracking checkout's github.com `origin` must name that repository (owner/name, case-insensitive) or the run refuses before any forge read. The approval payload's `repo=` must equal it and its `brief=` must be the tracking brief's path. Every Evidence-Repair approval is read from the same repository under the same rule."
  - "Proposed, not ruled. The receipt's `acceptance` member keeps the deliverable `source` it binds today and gains two fields for a version 2 receipt: the tracking commit and the brief digest. Each must equal the version 2 binding's `tracking-source` and `BriefSHA256`. A version 1 member stays byte-identical to today's."
  - "Proposed, not ruled. Accepted residual: the planning-time origin comparison detects only an origin changed after the binding was made, because the version 2 binding producer takes `binding.Repo` from the same tracking checkout's fetch origin. A fork or mirror is kept out of `binding.Repo` only by that producer's own checks (a repository in the configured set with an explicitly configured visibility, distinct from the deliverable repository). A fork or mirror that is itself an explicitly configured repository would be accepted as the approval repository."
  - "Proposed, not ruled. Accepted residual: the design does not relate the tracking `delivery` coordinate to any particular deliverable commit. An approved transition is credited for rows run against whatever deliverable `Source` the version 2 binding pairs with `TrackingSource`; no cross-repository ancestry check ties the delivery commit to the deliverable code."
  - "Unchanged: rows run only in the admitted deliverable home; the container reads no Git history and no forge and still refuses `--acceptance-forge`; approval reads happen on the dispatch host at open and again at close; `--in-container` and `--check` with `--acceptance-record` keep today's refusal; desktools-v2/71's credit rule and every existing admission refusal (`crossRepoBindingProblem`, `sandboxRefusal`, the loopback precheck, the CI-lane refusal, `RunWorld.Recheck`) stay as they are."
  - "Implementation is desktools-v2/83 (#6697). This record changes no code, no rule text and no skill text."
---

**Status:** draft

**Approval state: proposed, unratified. This is not yet an approved design record.**
It was drafted by a worker under the driver's ruling A on
[#8070](https://github.com/medici-finance/assay/issues/8070#issuecomment-7352906266), which asks for
the record and the brief's `design:` edit in one draft pull request and for the driver to ratify
there before #6697 is built. `decided-by` keeps the public placeholder and the record carries no
`ruling:` link yet. Under the [register README](README.md), `statusgen --corroborate` reports a
record in this state as `placeholder-unratified`, and desktools-v2/83 Verify row 10 exits 1 until
the ruling exists.

Ratification, as the brief's "Design approval required" section states it: an unedited comment
from the driver's own account on a decision issue that carries the brief's decision-gate marker
(#6701 does), naming both `DR-crossrepo-transition` and `desktools-v2/83` and stating the
coordinate rule below. The record's `ruling:` key then links that comment. An agent, a desk or an
App identity cannot supply it.

## Context

A brief tracked in one repository and delivered in another is admitted for verification by a
version 2 binding (`deskcore/attestation`, `Binding`): `Repo` is the tracking repository that holds
the brief and its issue, `SourceRepo` the deliverable repository, `Source` the deliverable commit,
`TrackingSource` the tracking commit and `BriefSHA256` the brief's bytes. The bracket's
`crossRepoBindingProblem` (`statusgen/containerbracket.go`) already requires two different
repositories, full-hex commits, and a brief outside the home whose bytes equal `BriefSHA256`.

An approved acceptance transition (`docs/protected-paths.md`, "Explicit human-approved acceptance
transitions") cannot run under that admission today. `statusgen verifyrun` refuses
`--acceptance-record` with an admitted deliverable home, `hostAcceptance` refuses any binding whose
version is not 1, and `containerAcceptance` refuses the same before a row runs, each with
"--acceptance-record requires host execution and same-repository admission".

The planner was written for one repository. `protectedAcceptanceFor`
(`statusgen/protectedclosure.go`) resolves the `Verification-Table:` coordinates with
`deliveryCoordinates` over the brief's own directory. `acceptanceTransition`
(`statusgen/acceptancetransition.go`) takes the approval repository from
`gitcore.OriginAuthority` of that directory and writes it into the payload's `repo=`, and passes
the same repository to `corroborateEvidenceRepairs` (`statusgen/evidencerepair.go`). The
byte-identical Verify round trip (#6599) and the Evidence-Repair ancestry both walk
`transitionFirstParents` over that directory. For a version 2 brief that directory is the
tracking checkout, and nothing in this statusgen path compares its origin with `binding.Repo`.

#6701 ruled option 1, "extend both lanes", for desktools-v2/83
([ruling](https://github.com/medici-finance/assay/issues/6701#issuecomment-6932269450)). That
ruling fixes the direction. It left this record to state which repository each coordinate names,
what the receipt binds, and where the approval is read.

## Decision (proposed)

### 1. Which repository each coordinate names

| Coordinate | Where it appears | Repository it names | Resolved in |
|---|---|---|---|
| `delivery` | `Verification-Table:` line; approval payload | tracking (`binding.Repo`) | tracking checkout |
| `base` | `Verification-Table:` line; approval payload | tracking (`binding.Repo`) | tracking checkout |
| `original` | `Verification-Table:` line; approval payload | tracking (`binding.Repo`) | tracking checkout |
| `amendment` | `Acceptance-Transition:` line; approval payload | tracking (`binding.Repo`) | tracking checkout |
| `predecessor` | chained (v2) approval payload | tracking (`binding.Repo`) | tracking checkout |
| Evidence-Repair `commit=` | `Evidence-Repair:` line | tracking (`binding.Repo`) | tracking checkout |
| deliverable code | not a coordinate | deliverable (`binding.SourceRepo`) | bound by `binding.Source` only |

The protected table, its history and its Evidence are the tracking repository's. A version 2
transition is therefore planned exactly as a same-repository one is, with the tracking checkout as
the brief's repository: `deliveryCoordinates` keeps every check it makes today (delivery on the
first-parent chain of HEAD, base the exact delivery baseline, original its ancestor), run over the
tracking checkout, whose HEAD must equal `binding.TrackingSource`. The deliverable home supplies no
history to any of these checks. Its only role in planning is that its clean HEAD must equal
`binding.Source`.

### 2. What the receipt binds

- **Unchanged from the version 2 binding:** `Repo`, `SourceRepo`, `Source`, `TrackingSource`,
  `BriefSHA256` and the rest of the attestation line.
- **The `acceptance` member** keeps every field it carries today (descriptor digest, deliverable
  `source`, run set, changes, planned Verify table and its digest, original, revisions). For a
  version 2 receipt it gains two fields: the tracking commit the plan was computed at, and the
  brief digest the plan read. Each must equal the binding's `TrackingSource` and `BriefSHA256`.
  A version 2 member missing either field refuses. A version 1 member carries neither and stays
  byte-identical to today's.
- **The host** checks, before and after planning, that the brief's bytes equal `BriefSHA256`, that
  the tracking checkout is clean at `TrackingSource`, and that the deliverable home is clean at
  `Source`. The descriptor bytes are held unchanged through planning, as today.

### 3. Where the approval is read

- **Approval repository = `binding.Repo`.** The host takes the tracking checkout's origin through
  the existing `gitcore.OriginAuthority` path (github.com only, injected Git configuration refused)
  and compares its owner/name with `binding.Repo`, case-insensitively. A mismatch refuses before any
  forge contact. The repository used for the read, and written into the expected payload's `repo=`,
  is `binding.Repo`.
- **Payload.** `repo=` must equal `binding.Repo` and `brief=` must be the brief's path in the
  tracking repository, which is the binding's `Brief`. A payload naming the deliverable repository,
  or any other repository, does not match and refuses. The decision issue must be in
  `binding.Repo` and carry `<!-- acceptance-transition: <brief> -->` for that path. The mapped
  non-bot, unedited-comment rules of the existing ruling resolver apply unchanged.
- **Evidence-Repair approvals** are read through the same one origin-checked repository:
  `binding.Repo`. A repair approval on the deliverable repository, or on any other repository,
  refuses (the shared resolver's repository comparison already does this once it is handed
  `binding.Repo`).
- **When.** Approval reads run on the dispatch host only: at the open step, and again at the close
  step, which re-plans from the tracking checkout and must reach the same plan, table bytes and
  tracking fields. An approval re-read at close that is unapproved, edited or unreadable appends no
  `Admission-Bracket:` line and credits nothing.

### 4. Repair commits and the Verify round trip

- Each Evidence-Repair `commit=` resolves in the tracking checkout and must lie on its first-parent
  chain after the amendment's parent. Its commit message is read there.
- The byte-identical Verify round-trip walk (#6599) runs over the tracking checkout's first-parent
  history from `delivery`.
- The deliverable home supplies no history to either.

### 5. Lanes

- **Host lane** (`admittedHome` set): `--acceptance-record`, with `--acceptance-forge` for a
  transition, is accepted under version 2 admission. Planning runs against the tracking checkout;
  rows run only in the admitted deliverable home. `--fail-first` with `--acceptance-record` refuses
  under version 2 admission, as protected container execution already refuses `--fail-first`.
- **Bracket open** (`hostAcceptance`): accepts a version 2 binding, plans as the host lane does, and
  writes the `acceptance` member with the two tracking fields.
- **Container run** (`containerAcceptance`): accepts a version 2 receipt only when the member's
  tracking fields equal the binding's, on top of every check desktools-v2/81 makes. The container
  reads no Git history and no forge; it runs the receipt's planned table in the deliverable home.
- **Close:** re-plans from the tracking checkout and re-reads the approval from `binding.Repo`, as
  in section 3.
- `--in-container` and `--check` with `--acceptance-record` keep today's refusal and message.

### 6. Refusals the implementation must show

Each refuses at the open step or in the container before any row runs, and writes no witness:
a deliverable source other than the binding's; a tracking commit or brief digest other than the
binding's; a dirty deliverable home or tracking checkout; a tracking `origin` naming a repository
other than `binding.Repo`; an approval whose `repo=` or `brief=` names the deliverable repository or
any repository other than `binding.Repo`; an Evidence-Repair approval off `binding.Repo`, or a
repair `commit=` not on the tracking first-parent chain after the amendment's parent; an
unapproved, edited, unreadable, bot-authored or unmapped approval, or one on an issue without the
`acceptance-transition: <brief>` marker; a descriptor or planned-table digest mismatch; a version 2
`acceptance` member missing its tracking fields; and `--fail-first` with `--acceptance-record` under
version 2 admission. At close: a re-planned tracking commit that differs from the receipt's, or an
approval re-read that is unapproved, edited or unreadable, appends no `Admission-Bracket:` line.

The brief's Verify rows 1 to 3 name the tests and mutations that pin these, and rows 4 and 5 pin
same-repository behaviour as unchanged.

## Threat-model delta

Today a version 2 run cannot carry an acceptance record at all. With this design, an approved
amendment of a tracking-repository table may be credited for rows run against the deliverable
source. What binds it:

- **Table and approval come from one attested repository.** Coordinates, history, the brief bytes
  and the approval all resolve in `binding.Repo`, at `TrackingSource`, with the brief digest equal
  to `BriefSHA256`.
- **Where `binding.Repo` comes from.** The only producer of a version 2 binding today, the
  verifier's cross-repository prepare step (`tools/desk/internal/deskkit/verifiercrossrepo.go`),
  takes `Repo` from the tracking checkout's own fetch origin when the binding is made. It refuses
  unless that origin matches the checkout's configured `remote.origin.url`, names a repository in
  the configured repository set whose visibility is configured explicitly (an unknown visibility
  refuses), differs from the deliverable repository and is no more visible than it, and the
  tracking checkout's HEAD equals its fetched `origin/main`. These prepare-time checks are what
  keep a fork or mirror out of `binding.Repo`: one outside the configured set, or without an
  explicit visibility, is refused there.
- **What the origin comparison adds.** Comparing the tracking checkout's origin with
  `binding.Repo` at planning time detects an origin changed after the binding was made. It does
  not on its own establish which repository the approval may come from, because `binding.Repo`
  and that origin have one source. A fork or mirror that is itself an explicitly configured
  repository is accepted as `binding.Repo`; that residual is listed under `accepted:`. This
  planning-time comparison is the statusgen-side drift check. It is not the only one: the deskkit
  verifier already re-checks at each verifier phase, where `verifierCrossRepoCheck` calls
  `verifierRepoIdentity(tracking, b.Repo)` (`tools/desk/internal/deskkit/verifiercrossrepo.go:380`)
  to compare the tracking checkout's `remote.origin.url` with `binding.Repo`.
- **The code comes from the other attested repository.** Rows run in the clean deliverable home at
  `Source`, as every version 2 row does today.
- **The container gains no capability.** It still reads no Git and no forge; it checks the tracking
  fields as recorded values, and the host re-plans and re-reads at close.

## What this record does not decide

- It does not relate the tracking `delivery` coordinate to any particular deliverable commit.
  The version 2 binding already pairs `TrackingSource` with `Source`; this design adds no further
  cross-repository ancestry check, and none is required by #6701. The resulting residual is
  listed under `accepted:`.
- Fail-first base selection and history-pack import for version 2 briefs (delivered by #5550 and
  #5553), container and post-merge cross-repository fail-first runs (waiting on #2721), row
  retirement, class or shell changes, row add, delete or renumber, and table-layout migration all
  stay as they are.
- It does not amend [DR-transition-netns](DR-transition-netns.md) or
  [DR-cross-repo-witness](DR-cross-repo-witness.md). The host/container split of
  DR-transition-netns applies unchanged; this record only says that, for a version 2 brief, the
  host input comes from the tracking checkout.
- It is not the `gate: human` acceptance of desktools-v2/83 at done, and it verifies nothing.
