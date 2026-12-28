---
id: DR-row-path-inputs
date: "2026-12-19"
title: "Admit declared directory and alias-map path inputs to admitted verify rows"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/9407#issuecomment-7874825144"
alternatives:
  - "Admit single directories only: the second offered option; each row that uses an alias map would be rewritten to read one variable per alias. The human selected option 1 instead."
  - "Do not admit path inputs: the third offered option; each held row would be rewritten to work without them or stay unrunnable under admission. The human selected option 1 instead."
accepted:
  - "A row declares each path input in its own reviewed Env cell, by name and kind (one directory, or a JSON object of at most eight short lower-case aliases to directories); a map never carries a file path or an upper-case key."
  - "Only names in the ASSAY_INPUT_<NAME> namespace can be declared; every other name, a credential-shaped name and every name the run already passes are refused, and a structural test over every Go module and tracked .sh file keeps the namespace unread."
  - "A value is passed only when it resolves, symbolic links followed, to an existing directory inside the operator-named input root; the root is not the filesystem root and is not and does not contain the home directory from HOME or from the user database, and a failed database lookup refuses every declared path input."
  - "Rows that did not declare a name never see its value, and both forms of the root read as a placeholder in row output and the recorded origin."
  - "The host lane has no filesystem confinement, so a row can still print any other path it can reach; inputs whose file content would be trusted as a fetched copy of a live page are not admitted."
---

The human accepted this record as option 1 on the decision issue for statusgen/50 on
2026-12-19:

https://github.com/medici-finance/assay/issues/9407#issuecomment-7874825144

The comment reads `statusgen/50: 1 - accept DR-row-path-inputs.` and its last line is
`Ruling-Subject: assay:assay:statusgen:b-50@1 card=none`. It restates an earlier comment
on the same issue that chose option 1 but carried no `Ruling-Subject:` line and did not
name this record. The issue offered three options: admit directories and alias maps,
admit single directories only, or admit no path inputs. This record transcribes that
choice and the issue's description of option 1 as the design statusgen/50 cites in
`design:`. It records the human act above and makes no independent verification
claim.

The declaration grammar, the name rule and the input-root rule are specified in
[brief rules](../../brief-rules.md) and [brief-v1](../../../spec/brief-v1.md). A wrong
rule here would hand a verify row an input nobody reviewed, in rows whose output
lands in public Evidence, hence `consequence: major`.

Not decided here: an input whose file content would be trusted as a fetched copy of a
live page, which needs its own provenance design.
