# Evidence verdict and held state

`verifyloop plan` decides, for each awaiting brief, whether one more verifier run is worth a
slot. The board (`statusgen`) decides which bucket the same brief sits in. They used to read
the brief's held state differently, so a brief the board showed as held could still be
re-dispatched. Each re-run reproduced the same FAIL, BLOCKED or online-only residual.

## The rule

The brief's `## Evidence` verdict is the single source of truth for held state.

- **One reader.** `briefdoc.LastVerdict` (`statusgen/briefdoc/verdict.go`) is the only reader of
  that verdict. `statusgen`'s `bucketAwaiting` reads it through `lastVerifyVerdict`, and
  `verifyloop`'s `classifyItem` reads it from the scan payload (`evidence_verdict`), which
  `resolveBrief` fills from the same call. Both share the same line rules: the last
  `VERIFY: PASS|FAIL|BLOCKED` line wins; fenced and quoted lines are ignored; struck-through
  text is ignored. The board reads PASS and FAIL only. The planner also reads BLOCKED, which a
  verifier records when no verdict was possible.
- **Held, not dispatched.** With no complete wake receipt deciding, `classifyItem` reuses the
  existing dispositions:

  | Evidence | Outcome record | Disposition |
  |---|---|---|
  | no live PASS or FAIL; every could-not-check row is an online-lane row | any | `awaiting-online-lane`, naming the rows |
  | live FAIL | none | `wait`: next is the implementer, as on the board, which puts the brief to rework |
  | live BLOCKED | none | `could-not-check`: the blocker class is unrecorded |
  | live FAIL or BLOCKED | recorded, no complete receipt | `wait`: an explicit recheck wakes it |
  | anything else | — | unchanged (dispatch, or the next rule) |

  A complete wake receipt still owns the wake decision ([Verify wake](verify-wake.md)). It
  names the blocker, the next actor and what will wake the brief. An absent or incomplete
  receipt keeps its one classification pass only when the Evidence holds nothing.
- **Receipts hold only inputs other than the brief's own Evidence.** A receipt's inputs
  record what the run depended on. The Evidence is what the run produced, not one of those
  inputs. `deskevidence` now writes a `brief:<path>` input, the sha256 of the brief with its
  `## Evidence` section removed, beside the existing `file:<path>` input. The planner compares
  `brief:<path>` and skips `file:<path>`. Editing the Verify table, the Context or any other
  section still wakes the receipt; appending Evidence does not. `file:<path>` stays on the
  receipt because the landing check (the receipt must match the brief as it lands) and the
  scope check both read it. A `brief:` key is accepted only for a stream brief path
  (`docs/streams/<stream>/brief-<n>-*.md`); for any other path the key reads as
  could-not-check, so stripping a section can never hide an edit to some other input. A
  receipt written before this change has no `brief:` key and is compared exactly as before.
  An older planner does not know the key and reads it as could-not-check, so it fails closed.

`--base-queue` behaviour is unchanged. It selects and holds by base-branch state exactly as
before. This rule changes only how an awaiting item is classified.

## Why one reader ends the recurrence

Three earlier patches each closed one path by which a held brief was re-dispatched:

1. **#1309 item 4**: per-row deferral. Verify rows whose command names an online lane are
   listed in `deferred_rows`, so the verifier records them as unrun and runs the rest.
2. **#8874**: registry and container-runtime Verify rows are classed as the online lane.
3. **#2410 / #1396**: wake receipts. A failed or blocked run lands a receipt, and the planner
   holds the brief until an input changes or its blocker closes (`docs/verify-wake.md` has
   the full table).

Each patch added a second reading of the same fact, the brief's held state, alongside the
board's. Any brief shape that one reading saw and the other missed came back as a new
re-dispatch. Three shapes still did:

- a BLOCKED or FAIL verdict with no receipt;
- an online-only residual on a brief that was not marked `verify-lane`;
- a receipt woken by the Evidence that landed beside it.

Once the planner reads the same verdict through the same function the board uses, and stops
treating its own output as an input, no brief shape can be held on the board and dispatched
by the planner. A fix to the reader reaches both sides at once.

## Tests

- `tools/desk/cmd/verifyloop/evidenceverdict_test.go`: the held-state fixtures (BLOCKED or
  FAIL with and without an outcome record, online-only residual, an Evidence edit against a
  landed receipt, a Verify edit against the same receipt) and their dispatch controls.
- `tools/desk/internal/deskkit/briefinput_test.go`: the `brief:` digest and key rules.
- `statusgen/briefdoc/verdict_test.go`: the shared verdict reader and section removal.
