# Context handoff: retired

The `context` command of statusgen (`discover`, `recheck`, `check` and `dispose`) and its context
receipts are gone.
Nothing replaces the receipt: read the brief and what its `sources:` name.

- **Before you start or resume work**, follow the
  [implementation pickup](../plugins/assay/references/implementation-pickup.md). It is made by hand,
  and says what it did not cover.
- **To find who reads what you change**, use the brief's `consumers:` field. `statusgen --consumers`
  says whether a change did what the field promises.
- **`deskdispatch`** refuses `--context-snapshot` and `--context-receipt`.

The formats stay readable as history: [v1](../spec/context-handoff-v1.md),
[v2](../spec/context-handoff-v2.md) and [v3](../spec/context-handoff-v3.md). A receipt somebody kept
is a record of what was known then; no tool checks it any more.
