---
id: DR-statusgen-54
date: "2026-12-20"
title: "check-spec-v1 and the checks lint verb (statusgen/54): one typed YAML check per Verify row, a closed set of 21 lint rules, credentials only as a grant name on lane online, and the linter delivered here rather than in the converter; proposed, not ratified"
consequence: major # The author's classification, from the brief's gate-why; not part of any ruling.
decided-by: "human:<name>"
alternatives:
  - "Option 2 of the brief's Human decision: this brief delivers the spec only and statusgen/55 delivers the linter with the converter. Not chosen: the ruling on the brief's decision issue picked option 1. Under option 2 the spec ships with no executable check of its own worked example."
  - "Option 3 of the brief's Human decision: spec only, the linter waits for an unauthored brief. Not chosen: the same ruling picked option 1. Under option 3 statusgen/55 cannot report a valid-spec fraction and waits too."
  - "No credentials on any lane in the first version. Not chosen: the same ruling said the online lane may name a grant, as proposed. Under this alternative an online check could not run until a grant design exists."
  - "Require `image` on every check that is not on lane human. Not chosen in the delivering pull request (its Desk-decided item 1): every offline check would need a lock entry before it could lint clean, including a check that only runs `go test` on the checkout."
  - "Exit 3 whenever any could-not-check occurs. Not chosen in the delivering pull request (its Desk-decided item 2): a definite refusal would read as could not decide, hiding a fixable problem behind a softer exit code."
  - "Attribute an unreadable check file to one of the 21 rule ids. Not chosen in the delivering pull request (its Desk-decided item 3): any existing rule id would name a rule that never ran on the file."
  - "Copy the spec into statusgen/testdata so the doc-example test also runs under the mutation harness. Not chosen in the delivering pull request (its Desk-decided item 4): a second copy of the spec could drift from the real one, and Verify row 1 already runs that test against the real file."
accepted:
  - "Option 1: this brief delivers `spec/check-spec-v1.md` and the validator behind `statusgen checks lint`; the converter in statusgen/55 calls the same validator, so a converted check and a hand-written one pass the same rules."
  - "A check is a YAML file at `docs/streams/<stream>/checks/<NN>/<row>.yaml`, decoded strictly. Each problem carries one rule id from a closed set of 21 (spec section 7); a check file that cannot be read is reported as could-not-check under the pseudo-label `read`, which is not a rule id."
  - "Credentials are empty except on lane online, where they may name a grant: a name, never a value. A credential-shaped environment name, or a credential-shaped value in any string field, is refused on every lane. A secret with no recognisable shape is not caught, so the rule narrows the risk; it does not close it."
  - "`witness: ci` requires lane offline with environment kind tree, the only lane CI re-runs; a check whose environment kind is not tree must say `witness: non-implementer`. A risk-bearing check must say `discriminates: base` (it fails at the delivery base), and its rendered Expect cell ends with the tag the fail-first gate reads."
  - "`image` may be empty, meaning the witness's own toolchain. A non-empty image must be a name pinned in `check-images.lock`, and an absent lock is could-not-check for a check that names an image."
  - "`checks lint` exits 0 when every file is clean, 1 when any problem is found (even beside a could-not-check), 3 only when no problem is found but something could not be checked, and 2 on a usage error."
  - "The mutation harness runs every TestCheckSpec test except TestCheckSpecDocExample, because it mutates an isolated copy of statusgen/ where the spec file is absent; Verify row 1 runs that test against the real spec."
---

## State and provenance

**Approval state: proposed, not ratified.** The `decided-by` stamp above is the public
placeholder and names nobody. This record carries no `ruling:` link, so `statusgen --corroborate`
reports it `placeholder-unratified` until the driver posts, on the brief's decision issue
[#9430](https://github.com/medici-finance/assay/issues/9430), an unedited comment from the driver's
own login that names `DR-statusgen-54` (`spec/registers-v1.md` §7.5). The `ruling:` link to that
comment is added only after it exists.

**What is already ruled.** The driver has ruled on the brief itself, choosing option 1 and the
grant-name credential rule. That ruling is linked from the brief's `ruling:` key; it does not name
this record, so it does not ratify it:

https://github.com/medici-finance/assay/issues/9430#issuecomment-7876728372

**Written with the implementation.** statusgen/54 is delivered by
[#9435](https://github.com/medici-finance/assay/pull/9435). The brief was authored after the design
gate's cutover and is risk-gated (`gate: human`, `sensitive-data: yes`), so `spec/lifecycle-v1.md`
§4.4 asks for a cited design record before the row moves. This record is written from the brief,
the ruling above and the delivering pull request; it adds no rationale those do not record.

## Basis

- [statusgen/54](../statusgen/brief-54-define-check-spec-v1-and-the-checks-lint-verb.md): its
  `## Human decision` (options 1 to 3 and the credential question) and its `gate-why`.
- The body of decision issue #9430, which restates the same text, and the ruling comment linked
  above.
- The delivering pull request: the spec, the validator in `statusgen/checkspec.go`, and its
  `## Desk-decided` section, which is the source of the last four alternatives and accepted lines.

`consequence: major` is taken from the brief's `gate-why`: a check spec is a public file whose run
environment is passed whole, so it is the one place an unreviewed secret could enter a run.

## What this record does not decide

- It does not move statusgen/54 on the board, and it does not stand in for the `gate: human`
  sign-off on the field set, the lint rules and the credential rule.
- It does not cover the converter, rendering from check files, or running them; those belong to
  statusgen/55 and later briefs.
