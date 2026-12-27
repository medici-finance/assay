# `deskapps` — the GitHub App Manifest-flow installer

`deskapps` is the installer for Assay's GitHub App identities: one command, one browser
sitting, driving GitHub's App Manifest flow (`POST /app-manifests/{code}/conversions`) so the
adopter clicks only what GitHub reserves for a signed-in human — Create, Install, and the
avatar drop. The design of record is
[`docs/streams/apps-installer/design.md`](../streams/apps-installer/design.md); this page is
the per-verb reference plus three facts about GitHub that the installer assumes and nobody has
measured.

This brief (apps-installer/02) ships `deskapps init`. `deskapps resume`, `status` and `avatar`
are later briefs (03, 04, 06) — invoking them today prints the same "not implemented yet"
usage line `init` prints for an unknown verb.

## `deskapps init`

```
deskapps init --tier team|family [--org <login>] [--owner org|me] [--prefix <name>] [--port 41873] [--no-browser] [--dry-run]
```

- `--tier team` — two Apps, `<prefix>-read` and `<prefix>-act`.
- `--tier family` — six Apps, one per desk role: `reviewer`, `worker`, `verifier`, `desk`,
  `issue-loop`, `intake-loop`, named `<prefix>-<role>-app`.
- `--org <login>` — the org an org-owned run creates Apps under; required unless
  `--owner me`.
- `--owner org|me` — org-owned (default) or personal-owned. An App created under a personal
  account leaves with that account; org-owned is the recommended default.
- `--prefix <name>` — the App name prefix. Defaults to `--org`'s value when given, else
  `assay`.
- `--port 41873` — the loopback port to bind. On a bind failure the next free loopback port
  is used instead, and the printed URL reflects the port actually bound.
- `--no-browser` — print the URL instead of opening a browser (also every test in this
  package's mode: `deskapps` never opens a browser in CI or in a dispatched worker's
  offline run).
- `--dry-run` — print the planned URL and App rows, then exit without serving or touching
  the network. Identity (`gh api user`) is **not** resolved on this path — dry-run's whole
  job is a network-free report of what a real run would create.

### Permissions each App requests

The manifest `deskapps init --tier` posts asks for exactly these repository permissions
(`tools/desk/cmd/deskapps/manifest.go`). Nothing here requests `administration: write` or
`actions_variables: write`.

| App | Permissions |
|---|---|
| family `reviewer`, `desk` | `contents`, `issues`, `pull_requests`: write; `checks`, `statuses`, `actions`, `administration`: read |
| family `worker` | `contents`, `issues`, `pull_requests`: write; `checks`, `statuses`, `actions`: read |
| family `verifier` | `contents`, `issues`, `pull_requests`: write; `actions_variables`: read |
| family `issue-loop`, `intake-loop` | `contents`, `issues`, `pull_requests`: write |
| team `<prefix>-read` | `metadata`, `contents`, `issues`, `pull_requests`, `checks`, `statuses`, `actions`, `administration`: read |
| team `<prefix>-act` | `contents`, `issues`, `pull_requests`: write; `checks`, `statuses`, `actions`, `administration`, `actions_variables`: read |

`actions_variables: read` is there for the verifier, which reads a repository Actions
variable naming the repositories its sweep covers; without it that read gets a 403. An App
created before this permission was added does not gain it on its own: add **Variables: Read**
under the App's repository permissions in its GitHub settings, then accept the updated
permissions on each installation (GitHub asks the installing account to approve the change).

### `deskapps init --manifest`

```
deskapps init --manifest <file> [--org <login>] [--port 41873] [--no-browser] [--dry-run]
```

Registers a single arbitrary GitHub App from a manifest JSON file, instead of a tier's fixed
App set — for an App that isn't one of the six desk roles (e.g. `example-app`).
`--manifest` and `--tier` are mutually exclusive.

- The manifest file's fields: `name`, `url`, `description`, `public`,
  `default_permissions`, `default_events`, `hook_attributes`.
- `deskapps` sets its OWN `redirect_url` (the loopback callback) and state nonce, the exact
  machinery `--tier` already uses — a manifest **must not** carry its own `redirect_url`, and
  its `hook_attributes` must not carry a `url`; either is REFUSED with a clear error rather
  than silently stripped.
- This flow never sets a webhook URL, so a url-less `hook_attributes` (e.g. `{"active": true}`)
  is **accepted by the loader but then dropped** — it is not posted, because GitHub's manifest
  schema rejects a `hook_attributes` object with no `url` (assay#1260). If you need a webhook,
  set it on the App in GitHub's UI after creation; `deskapps` does not carry one through this
  flow.
- `--org <login>` selects org-owned (its presence) vs. personal-owned (its absence) — there
  is no separate `--owner` flag for this mode.
- Runs the SAME callback → conversion → PEM-write path as `--tier`, including the design.md
  §8 identity-mismatch check. The one structural difference: the `apps.state.json` row (and
  every `apps.env` write) is keyed by the manifest App's own **name**, not a desk role — no
  `<ROLE>_APP=`/`READ_APP=` binding line is written for it.

### Files written

- `~/.config/assay/apps.env` — `<APP>_APP_ID`, `<APP>_CLIENT_ID`, `<APP>_WEBHOOK_SECRET` per
  App (0600), plus the `<ROLE>_APP=` role→App bindings (brief 01) and, for the team tier,
  `READ_APP=<prefix>-read`. Writes MERGE: an existing file's unrelated lines are never
  clobbered.
- `~/.config/assay/apps.state.json` — schema `deskapps-state-v1`, one row per App: state
  (`pending → posted → keyed → avatar_ok → installed → verified`, with `posted → paused` on
  the creation throttle), the per-row state nonce, timestamps, App id, client id.
- `~/.config/assay/<app>.pem` — the App's private key, written once, mode 0600.

### Trust boundaries (design.md "Shared conventions")

- **Loopback only.** The page binds `127.0.0.1`; `bind_test.go`'s `TestBindLoopbackOnly`
  asserts `0.0.0.0`/`::` never appear on the listener, on both the direct-bind and the
  fallback-port paths.
- **The state nonce** keeps a `/callback` request from being accepted for a row it was not
  issued for: `server.go`'s callback handler looks the incoming `state` up against a pending
  row and refuses (403) before anything else happens — no conversion attempted, no row touched
  — on a miss. `callback_test.go`'s `TestCallbackBadState` is the negative case;
  `TestCallbackGoodStateConverts` is the positive control proving the check isn't refusing
  everything. The nonce is consumed once a row is keyed, so a replay carrying it changes
  nothing (`TestCallbackReplayDoesNotOverwriteKey`).
- **The genuinely independent second layer is the owner check on the conversion result.** The
  App's real owner as GitHub reports it must equal the owner the operator named — their `gh`
  login (personal-owned) or `--org` (org-owned) — before any key is written; a mismatch writes
  nothing and re-arms the row (`pem_test.go`'s `TestPemNeverWrittenOnMismatch` for the personal
  path, `TestPemNeverWrittenOnOrgOwnerMismatch` for the org path). The check fails closed: an
  empty owner on either side (no `owner.login` in the conversion response, or an empty `gh`
  login) is refused like a mismatch (`TestOwnerCheckFailsClosedOnEmptyOwner`). It trips on a different
  signal (the forge's reported owner, not the local state record) in a different component, so
  it catches exactly the fault the nonce cannot: a callback carrying a valid `state` and a
  foreign App's `code`. The loopback bind is a **precondition, not an independent layer** —
  `GET /run` serves each pending row's live nonce to any local process, so "reached the
  listener" and "knows the nonce" are one capability, not two.
- **The private key is written once, mode 0600, and never printed, logged or rendered.**
  `secrets_test.go`'s `TestNoSecretInPage` drives a real (fake) conversion and checks every
  served route's HTML for the PEM, client secret and webhook secret; `TestNoSecretInLogs`
  does the same for stdout and the `deskkit` audit line, while also asserting both carry
  `app=`/`state=` for every state change. `convert.go`'s conversion-failure path deliberately
  omits the response body from its error string for the same reason.
- **Nothing here asks for a password or a token of its own.** Identity comes from `gh auth`
  once (`identity.go`'s `ghIdentity`, a registered forge-surface exception per #1260's
  ruling — `tools/desk/internal/forgeban/allowlist.go`), never called for `--dry-run`.
- **Public tree.** This file and the code it documents are self-contained: no private repo
  names, no private issue references.

## Assumed, not measured

The installer rests on three facts about GitHub that nobody has measured. Measuring them needs a
signed-in person creating Apps on a throwaway account and, for the third, a GitHub Enterprise
Server. They stay assumptions (accepted 2026-12-24; the open issue is medici-finance/assay#2811).
For the first two the installer follows the stricter reading; the third concerns only somebody who runs such a
server. Whoever measures one changes this section.

1. **The account throttle is charged when an App is created, not when its code is converted.**
   *Accepted assumption:* `deskapps` converts every code the moment its callback lands;
   `handleCallback` never queues or batches a conversion.
   *If it is wrong:* conversions count too, so a person reaches the limit after fewer Apps. The
   next Create click then brings no callback, and the row goes to `paused` after ten minutes.
2. **Creating an App for an organization needs an org owner.**
   *Accepted assumption:* `deskapps` asks for an **org owner**, and offers personal ownership, with
   the custody trade stated, to anybody else. It does not look for an App-manager role.
   *If it is wrong:* an App manager could have created the App and is sent to an owner first.
3. **GitHub Enterprise Server accepts a redirect to a loopback address.**
   *Accepted assumption:* yes. Nothing here treats **Enterprise Server** differently; `githubAPIBase`
   and `newAppURL` are the only two places that would have to point at such a host.
   *If it is wrong:* on such a server the callback never arrives, and no App is recorded.
