# Lifecycle hooks — `after_create` / `before_run` / `after_run` / `before_remove`

The per-run envelope every dispatched agent is asked to remember — `export
KUBECONFIG=/dev/null`, set the worktree-local credential helper and commit identity, clean
up on removal — used to be prose spread across a prompt kit, a skill body and a role-init
verb, and nothing ran at run-*end* at all. Lifecycle hooks make those four moments a
declarative, **checked** configuration (mirroring OpenAI Symphony's hook block) instead of a
sentence.

## Operator configuration

Lifecycle hooks load only from `/opt/desk-tools/etc/hooks.yaml`. The file and its
parent directories must be root-owned, with no group or other write permission.
Symbolic links are refused. Before upgrading, review the old per-user
`hooks.yaml` in the desk state directory and install the hooks you want to keep.
If you no longer need them, remove that legacy file deliberately.

When the installed file is absent, the loader checks only whether the legacy
file exists. It never executes or parses it. An unmigrated configuration or
an unreadable installed file produces a could-not-check error (exit 6 on
fatal paths and dry runs). The logged hooks below still preserve the outcome
of the operation. With neither file present, every hook is a no-op.

## The four moments and their failure classes

| Hook | Fires at | Tool | Failure class |
|------|----------|------|---------------|
| `after_create` | a **new** worktree was created | `deskwt add` | **fatal** — aborts creation; the worktree is rolled back |
| `before_run` | after the worktree is prepared, before the agent prompt is emitted | `deskdispatch` | **fatal** — aborts the attempt (exit 6), emits no prompt, **releases the claim** |
| `after_run` | an attempt ended (claim released or landed) | `desksupervise` | **logged** — the run's result stands |
| `before_remove` | before a worktree is deleted | `deskwt remove` / `prune` | **logged** — a failure does not stop the deletion |

`before_run` releases the claim on failure because it is the one lifecycle point *after* the
durable claim: a failed hook that left the claim held would wedge the item behind a
dispatcher that never dispatched.

`before_remove` runs only for a worktree that has already passed every check, the one for
[loose files](../../tools/desk/README.md#loose-files-hold-a-worktree) included. A hook meant to
delete a `.env` first therefore never runs for a worktree that holds one. The loose-file check is
repeated after the hook, so an untracked or ignored file the hook leaves in the worktree stops
the deletion and is named. Write the hook's output outside the worktree.

## Schema

```yaml
# /opt/desk-tools/etc/hooks.yaml
timeout_ms: 60000        # per-hook wall-clock budget; non-positive ⇒ 60000 (Symphony default)
after_create:  "…shell…"
before_run:    "…shell…"
after_run:     "…shell…"
before_remove: "…shell…"
```

Unknown keys are ignored (a newer file will not break an older binary). An empty or absent
field is a no-op. The file is read fresh on **every** invocation — the desk verbs are
one-shot, so an edit applies to the next run with no restart, and `desksupervise run
--interval` re-reads per tick.

## Environment

Every hook runs via `/bin/sh -c` with **cwd = the worktree**, and sees a fixed set of
variables on top of the caller's environment:

| Variable | Value |
|----------|-------|
| `ASSAY_RUN_KEY` | the item / claim key this run is for |
| `ASSAY_WORKTREE` | the worktree path (also the cwd) |
| `ASSAY_REPO` | `owner/name` |
| `ASSAY_ROLE` | the dispatched agent class / desk role |
| `ASSAY_HOOK` | the hook name that fired (so one script can dispatch on `$ASSAY_HOOK`) |

The caller's environment is passed through **minus every secret-shaped variable**: any name
containing `TOKEN`, `SECRET`, or `PEM`, or beginning `GH_`, is scrubbed. A hook is operator
shell, but it must never be the path an App token leaks into a log or a child process.
Pinned by `deskkit`'s `TestHookEnvScrubsSecrets`.

Hook stdout and stderr land (truncated) in the **audit line's detail** and **never** in an
agent's prompt.

## Dry run

`deskwt add`, `deskwt remove`, `deskwt prune`, `deskdispatch` and `desksupervise` all accept
`--dry-run`, which reports the hook plan — `HOOK <name>: would run` / `HOOK <name>: none` —
and touches nothing.

## Defaults

The shipped defaults live in [`tools/desk/hooks.example.yaml`](../../tools/desk/hooks.example.yaml).
An operator should review the example, set deployment-specific values such as
the commit identity and install the result at the path above with mode `0644`.
The containing directory should have mode `0755`.

They express: `after_create` — the worktree-local credential helper and App commit identity
(what `deskwt role-init` sets today, expressed once); `before_run` — refuse when
`KUBECONFIG` names a readable file (the checked form of the `KUBECONFIG=/dev/null` rule);
`after_run` — record the run's end to the audit line; `before_remove` — a documented empty
slot.
