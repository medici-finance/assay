---
id: DR-desk-containers-35
date: "2026-12-10"
title: "One coordinator-written dev-env file per cell, kept away from every role-secret holder, with the coordinator-only writer proven per surface and the launcher pin kept in one install file"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/6615#issuecomment-7599120535"
alternatives:
  - "Mount the file read-only into every reading role, holders included, and remove the role-secret variables from a row that declares names (brief option 2). Ruled out: the coordinator's writable mount would be shared with a holding container, which the write-path clause of DR-desk-containers-34 forbids, and the row could still open a role secret by its literal path, which that record's unable-not-unaware clause forbids. Choosing it would have needed this record to amend DR-desk-containers-34."
  - "Accept a single-user cell with an advisory write-deny (brief option 3). Ruled out: the deny is client-side and advisory, so the verifier's refusal of a file another role can write would rest on nothing it can check."
  - "Hold (brief option 4): no shared file, and per-desk .env files stay. Ruled out by the driver's choice of option 1; it stays the behaviour of any cell that cannot meet option 1."
  - "Compile the pin (the launcher identity and the anchor directory's path) into the verifier and the launcher. Ruled out in this draft: brief 35 calls the pinned identity and the anchor path install-time facts, and a compiled-in value is either the same in every published binary or needs a build per install, which gives up the published checksums that installs verify."
accepted:
  - "One dev-env file per cell, named by the cell key CELL_DEV_ENV_FILE. The coordinator role owns and maintains it and is the only role that may write it. Implementer, reviewer and verifier roles read it only, and intake neither reads nor writes it. The file sits outside every checkout and holds development values only. The verifier refuses a file any other role can write. Every change records the file's sha256 and the names added or removed, never values."
  - "The verifier admits into a Verify row only the names that row declares, and records the names plus the file's sha256, never values. Admitted values are redacted from captured output. Per-desk .env files retire."
  - "The file reaches only windows that can open no role secret, and a row that declares names is admitted only in such a window. On a container cell the file is mounted read-write only into the coordinator container, and read-only only into containers that mount no role secret; a worker or verifier container with a role secret mounted gets no dev-env mount and no path. On a host cell the coordinator role's OS identity owns the file, and no other role identity can write it or its directory by mode, owner or access-control list; a host window that can open a role-secret file gets no dev-env path."
  - "The launcher records, per window, the coordinator identity, the dev-env mount mode and the role-secret files the window can reach. It writes the record as an identity that is none of the role identities, the coordinator's included. The verifier trusts the record only through the launcher anchor (brief 35, Interface contract), admits a row that declares names only when the record says its window binds no role secret and an open of every role-secret path the record lists fails from the row's environment, and refuses on a missing, unreadable or unanchored record."
  - "A cell whose role windows share one OS user binds no dev-env file, and rows that declare names stay could-not-check. A cell that cannot both keep the file away from every holder and prove the coordinator-only writer on its surface binds no file."
  - "Role secrets bind on the container surface only today. Before any host surface binds a role secret, the file must also be made unreadable to every holder identity on that host by mode or access-control list; withholding the path alone is not enough there."
  - "The pin is kept in one install file, never compiled in. The install file holds the launcher identity and the launcher anchor directory's fixed absolute path, and is the one source both the verifier and the launcher read. Its own path is fixed and compiled into both from one definition: /etc/assay/launcher-pin on Linux, and /private/etc/assay/launcher-pin on macOS, where /etc is a symlink. On a container cell it reaches only the verifier container, as a read-only file mount at /run/assay/launcher-pin. A platform this record names no path for binds no dev-env file. The file must pass every install-file check in brief 35's Interface contract; one that fails, or is missing, refuses. The filesystem allow-list stays compiled in."
---

**Status:** draft — the pull request that adds this record does not mark it approved. Approving a
design record on a `gate: human` brief is the driver's act; a model or a worker cannot set it.

**The ruling link does not corroborate yet.** The comment linked in `ruling:` above is the
driver's choice of option 1 on brief 35, posted from the driver's own account on 2026-12-10.
It does not name this record's id, and #6615 carries no decision-gate marker. The
registers-v1 §7.5 check therefore fails on it (`record-not-named`). That failure is intended:
a record whose ruling does not name it is not an approved record. The driver corroborates it
by posting a new comment that names `DR-desk-containers-35`, on an issue whose body carries the
decision-gate marker for this record or for brief 35. This record then links that comment
instead.

**Routes-to:** docs/streams/desk-containers/

Brief 35 cites this record in `design:` and `sources:`. Briefs 36 and 37 are written against
option 1 and need no re-derivation.

## Basis

The decision text above comes from
[desk-containers/35](../desk-containers/brief-35-cell-dev-env-file-contract.md)
(`## Human decision`, `## Task`, `## Interface contract`) and from three comments by the
driver on #6615.

The first chose the shape of the file and what the verifier records
(https://github.com/medici-finance/assay/issues/6615#issuecomment-6921966886). The second
amended it to make the coordinator role the only writer
(https://github.com/medici-finance/assay/issues/6615#issuecomment-6922038844). Brief 35
records both in `## Human decision`, and the first two `accepted:` entries restate them.

The third answers the one question brief 35 left open: how a cell proves that only the
coordinator role can write the file, and how the file stays clear of role-secret holders. It
is the ruling `ruling:` links. Relayed as given, it reads:

> 1 — option 1: keep the dev-env file away from every role-secret holder and prove the coordinator-only writer per surface; a cell that cannot do both binds no file.

Brief 35 says this record names the launcher identity, the launcher anchor directory's path,
and whether the pin is compiled in or kept in one install file. The driver's comments do not
decide that. This draft chooses the install file, for the reason given in `alternatives:`, and
the driver's approval by name is what settles it.

## What this record does not decide

It does not stand in for the `gate: human` acceptance at done. It does not record the launcher
identity or the anchor path of any particular install. Those are install-time facts that each
install writes into its install file, and this public record names only where they are kept
and the checks they must pass. It does not choose the install file's format, or how an
operator provisions the launcher identity; briefs 36 and 37 build both. It names no install
file path for Windows, so a Windows cell binds no dev-env file until a later record does.

It loosens no custody control of DR-desk-containers-34. Option 1 meets that record's
write-path and unable-not-unaware clauses as written, so this record does not amend it.
