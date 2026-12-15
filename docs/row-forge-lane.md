# The row forge lane: one decider, one credential

How a row of an admitted `statusgen verifyrun` reads the forge. The design closes
an instance of the two-deciders class (medici-finance/assay#4274): two code paths
each decided, on their own terms, whether an admitted row may read the forge and
with which credential.

## What was there

Two paths gave an admitted row forge access:

1. **The run credential.** A row whose command passed `--acceptance-forge` was
   handed the path of the run's read-only credential (`runcredential.go`). That
   credential is minted once per run for the attested repository, carries a
   read-only grant, and is revoked when the run ends.
2. **The row-read broker.** Every admitted row was handed the run's row-read
   socket (`rowreadbroker.go`), the lane the medici-finance/assay#4700 ruling
   set up so a row reads forge comments without holding a credential. The run
   answered that socket through `deskread` under the invoking process's
   `DESK_LOOP` role. That minted a second credential, with that role's reach.

Neither path consulted the other. A row could read through the broker with a
credential other than the run credential, and the broker was open to every row
whether it read the forge or not.

## What this change does

**One decider.** `admittedRowForgeLane` (`statusgen/rowforgelane.go`) is the
only place that decides whether a row of an admitted run gets the row-read
socket, the run credential's path, both, or neither. It is default-deny:

| Row | Socket | Credential path |
|---|---|---|
| Env cell `host:forge-read` | yes | if the command passes `--acceptance-forge` |
| the run's own rule-51 companion | no | yes |
| undeclared, command passes `--acceptance-forge` (transition, below) | no | yes |
| any other row | no | no |
| any row of an unadmitted run | no | no |

**One credential.** The broker reads only through `admittedForgeClient`, the
existing single source of a forge credential in an admitted context, which
inside a run is the run credential. There is no fallback: with no usable run
credential every brokered read is a could-not-check. The `deskread` reader is
no longer started inside a run. The broker also reads only the run credential's
own repository.

**No reader of a row's own.** `statusgen rowread` inside an admitted row that
was handed no socket exits could-not-check (6). It does not fall back to
`deskread`, which would be a second source.

**Per-row declaration.** A row declares the read in its existing Env cell as
`host:forge-read`. The Env grammar already accepts it as a well-formed host
name, so no lint change is needed for it to parse.

**Witness.** A row the lane served carries one line at the head of its witness
note:

```
forge-read: lane=<declared|acceptance-forge|rule-51> declared=<yes|no> cred=verifier-run-read repo=<owner/name> grant=<sorted permission names> cred-digest=sha256:<12 hex> reads=<n> could-not=<n>
```

`reads` and `could-not` appear for a row that had the socket. If the socket's
directory could not be removed after the row, the line ends with
`socket-cleanup=failed`. The line names the
credential by class and a digest prefix. It never carries the value.

**Actions excluded.** The broker's read kinds stay the closed set
(`comments`). The lane also refuses a run credential whose recorded grant names
`actions`: such a row is could-not-run. The minter's requested grant has no
Actions permission today, so this refusal costs nothing now and keeps the lane
shut if the grant ever widens.

**Never ambient.** Neither path reads a forge token variable or a stored login.
Both already refused those inside an admitted row; this change removes the one
remaining credential that came from the invoking process (the role behind
`deskread`).

## Transition and what remains

- **Undeclared `--acceptance-forge` rows.** Existing briefs carry such rows
  without an Env declaration. The decider still hands them the credential path,
  so they keep running, and their witness line says `declared=no`. Once those
  rows declare `host:forge-read` in their own briefs, delete the
  `rowReadsForge(command)` case in `admittedRowForgeLane` and the row becomes
  default-denied.
- **Undeclared `statusgen rowread` rows.** These are default-denied now. A brief
  row that uses `statusgen rowread` needs `host:forge-read` in its Env cell to
  keep reading. Rewording those rows belongs to their own briefs.
- **Lint.** A notice for an undeclared host row that calls the forge CLI is not
  part of this change.
- **Container lane.** The socket lives on the host. A row in the network-none
  container lane cannot reach it, as before.

## Alternatives considered

- Hand the credential value to the row (in its environment or a file it reads
  directly). Not pursued: the medici-finance/assay#4700 ruling keeps the
  credential out of the row.
- Keep both credentials and document the difference. Not pursued: two deciders
  is the class this change removes.

## Tests

`statusgen/rowforgelane_test.go` runs each case through a real admitted
`verifyrun`, with a fake minter, a fake forge, and a stub `deskread` that
records whether it started:

- a declared row reads with the run credential, and `deskread` never starts;
- an undeclared row gets no socket, and `statusgen rowread` in it exits 6;
- a grant naming `actions` makes the row could-not-run;
- the witness line is present and never carries the value;
- an Actions read kind is refused (a control that also holds before the change).

`statusgen/rowread-mutations.json` plants a second credential source and the
other weakenings as mutants, which these tests must kill.
