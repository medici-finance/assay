# Assay distribution — install and upgrade are one story

Assay is distributed as a versioned Claude Code plugin plus a set of version-pinned tool binaries.
There is exactly **one mechanism** underneath both installing and upgrading: a repo records which
release it runs in a `.assay-versions` pin file, and a single umbrella version names the composition
of per-artifact tags that pin should hold. Install writes that pin for the first time; upgrade moves
it. This document is the contract for the pin file and the umbrella, and the map from install to
upgrade.

The step-by-step install runbook lives in [`adopting-assay.md`](adopting-assay.md); this file is the
distribution model those steps implement. The two are one story with one mechanism, not two
implementations.

Installing changes nothing about what leaves your machine: `statusgen` and the desk tools send **no
telemetry**, and there is no switch that makes them. What does leave your machine, and the local
performance log you may switch on, are in [`telemetry.md`](telemetry.md).

## The umbrella version

The release home `medici-finance/assay` cuts a **bare `vX.Y.Z`** umbrella tag (e.g. `v0.13.0`) —
never a component-prefixed `assay/vX.Y.Z`. One umbrella version names a **composition**: the exact
per-artifact tag each shipped component was built at. The release records it in its published
`checksums.txt` (every asset is built at the umbrella tag), and the version marker and upgrade verb
**derive** the composition from that file — materialised as `releases/<umbrella>.checksums.txt`, or,
only under an explicit `--fetch` (each URL printed to stderr before contact; never by default),
fetched from the release home for the tag — unless a hand-authored composition manifest
(`releases/<umbrella>.yaml`) is present, which wins. "Latest stable" means the highest
**umbrella** release — never the highest per-artifact tag.

Every umbrella release also carries `sbom.spdx.json`, an SPDX 2.3 JSON software bill of materials.
It lists every Go module and the Go toolchain linked into each statusgen and qualgen binary and
each desk-tools tarball, with each asset's sha256 and a `pkg:golang` purl per module. It is listed in
`checksums.txt` and attested like the binaries. To list what an asset links:
`jq -r '.packages[].externalRefs[]?.referenceLocator' sbom.spdx.json | sort -u`.

**Which file hashes what.** Two checksum files, two artifacts, never mixed:

- `checksums.txt` (a release asset) hashes the **release assets as downloaded**: every
  `desk-tools-<platform>.tar.gz`, every standalone `statusgen-<platform>` and
  `qualgen-<platform>` binary, and the SBOM. Verify a download with
  `sha256sum -c --ignore-missing checksums.txt` beside the downloaded files.
- `MANIFEST.sha256` (inside each desk-tools tarball, at its root) hashes the **tarball's
  members**: every desk-tools binary and `hooks/pre-push`, by their path in the tarball. It is
  written by the release from the bytes it then tars, so after `tar -xzf` it verifies the
  extracted files: `cd <extracted dir> && sha256sum -c MANIFEST.sha256`. statusgen and qualgen are
  not members of the tarball and are not in it; a copy placed beside the extracted files is
  covered by `checksums.txt`, not by this manifest. Releases cut before the release workflow's
  manifest step (#6604) carry none. The first install of a release that carries one, run by a
  `deskinstall` from before that step, flattens the tarball and leaves its manifest in `--dest`,
  where the `hooks/pre-push` line fails; running `deskinstall` again (now the new one) rewrites it
  from the files it placed.

Trust runs in one order. Check the tarball first, against `checksums.txt` and its build
attestation; only a tarball that passed both carries a `MANIFEST.sha256` worth reading, because
the manifest travels inside the bytes it describes and anyone who could alter the tarball could
rewrite it to match. After that it says which extracted file is which and catches a member
changed or lost after extraction; it adds no authority of its own.

`sha256sum -c` checks only the lines present, so it does not notice a file the manifest leaves
out. Run `deskrelease manifest check <dir>` to report unlisted files as well.
From a checkout with Go installed, `python3 -B -m tools.release.desk_manifest check <dir>`
builds and runs the same command.

Per-artifact tags (`statusgen/v0.8.2`, `desk-tools/v0.2.6`) are how the source repo cuts individual
tools; they are **not** upgrade targets. An adopter moves the whole umbrella, never a single
artifact.

**A plugin bump is not cut until the pairing is re-pinned.** `assay:install` resolves the binary an
adopter gets from `plugins/assay/paired-versions.yaml`, so bumping
`plugins/assay/.claude-plugin/plugin.json` without re-pinning that manifest — same plugin version,
the paired release tag, and every per-platform `sha256` refreshed from that release's published
`checksums.txt` — ships the *previous* plugin's tool to every clean install. `make paired-versions`
(`tools/pairedversions`) asserts all three and fails closed; it is intended as a required check, so
a bump that skips the re-pin is red before it lands. It also fails once a newer release has gone
un-pinned for more than seven days, so a re-pin that never happens turns red instead of leaving
adopters on old tools.

**The Assay methodology plugin version follows the umbrella tag.** Since #789 the release workflow stamps
`plugins/assay/.claude-plugin/plugin.json` — and with it the marketplace entry, `paired-versions.yaml`'s
`plugin:`, and the generated Codex / Cursor / hook artifacts — to `X.Y.Z` in the tree that tag `vX.Y.Z` is
cut from (`plugins/assay/scripts/stamp-plugin-version.sh`), and its gate refuses a tag whose
`plugins/assay/**` changed since the previous tag without that version moving: Claude Code keys its
plugin cache on the string, so an unchanged version is an update adopters never receive. Between
releases the default branch carries the next patch version, so a dispatch of exactly that version finds
the tree already stamped. The pairing above is unchanged by the stamp: `plugin:` moves with the
manifest, the paired `tag`/`sha256` lines move only with a re-pin.

The Editorial plugin has its own version. When `plugins/editorial/` changes after its first
release, the next umbrella release requires a higher version in the Editorial manifest.
The release stamp only updates the methodology plugin.

## The `.assay-versions` pin file

The pin file lives at the consumer repo root and is the single record of which release a consumer
runs. It has two kinds of line:

- **Per-artifact lines** — `<artifact> <tag> <sha256>`, one per installed tool/platform. The tag is
  a bare `vX.Y.Z` (or a legacy `<component>/vX.Y.Z`); the third field is the sha256 of the published
  release asset (or, for a `-source` line, a 40-hex commit sha). Selection is a **trailing-space
  prefix match**: `statusgen ` never matches `statusgen-linux-amd64 `.
- **The optional umbrella line** — `assay <vX.Y.Z>`. It names a suite composition, not a
  downloadable asset, so it is the one line with no sha256. Its absence is a valid state (the
  per-artifact lines stay authoritative); a repo simply is not recorded against a suite version,
  so the version marker reads it as could-not-determine. The installer's `pin` writes the line
  when it writes a pin from a bare `vX.Y.Z` release and every per-artifact line pins that tag. A
  file without the line adopts one through `upgrade-assay --adopt-umbrella-from-pins` (below).

A consumer that cannot read its pin cannot claim to be pinned: a missing or malformed pin file is
**fail-closed** (could-not-check), never silently defaulted. `deskpins --check` validates a pin file
against this contract.

### One tag, one tree — and the exemption marker

`statusgen --lint` enforces **one tag, one tree**: the artifacts share a release tag so a single
tree is never read by tools cut from different releases. Every per-artifact line participates in
that comparison (the umbrella line does not — it names a composition, not an asset); if two
artifacts carry different tags the lint PROBLEMs.

Two legitimate states need to opt one line out of the comparison without hiding it:

- a **guard binary frozen on an earlier tag** of the same tool family by a recorded maintainer
  ruling — still a `desk-tools`-family artifact, just an older tag; and
- a **separate-repository artifact on its own release cadence** that the umbrella release never
  ships.

Declare the exemption **per line** with a trailing comment:

```
example-reconciler v2.4.1 <sha256>  # same-tag: exempt — separate release cadence
desk-tools-guard v0.13.0 <sha256>  # same-tag: exempt — frozen by maintainer ruling
```

The marker is the token `same-tag: exempt` in the line's trailing comment; the text after it is a
free-form reason kept for the human record. An exempt line stays a fully valid, lint-visible pin
(`deskpins --check` still validates its shape and sha256) — it is only removed from the same-tag
grouping. Every **non-exempt** artifact must still share one tag: a genuine, undeclared mixed-tag
state still PROBLEMs, and the exempt line's off-tag never appears in that message.

## Report packs

Some released tools are **report packs** — periodic reporting instruments (the board view, the
quality trend view, and more to come) that an adopter installs exactly like the board
generator: pin a `<artifact>-<platform>` line, run one `<tool> init`, and obtain a committed
report without building anything from source. A report pack is a member of the umbrella release
(criterion 1 above), emits its own generated workflow and config via `init`, keeps its committed
output single-writer (a pull request renders and discards; only push-to-main writes, behind a
writer env var the tool enforces), and loads every operator value from configuration. The one
exception the contract admits is the **producing repository**, which self-hosts the tool from its
own source because a released binary would lag the pull request changing it. The normative
contract — the four criteria, the producing-repo seam, and how the conformance sweep reads a pack
— is [`report-packs.md`](report-packs.md); `qualgen` (the quality view) is the reference pack.

## The version marker (`deskversion`)

`deskversion --root <repo>` answers, three-state, which umbrella version a repo is on and which
artifact versions that is made of. It assembles the answer from the pin file cross-checked against
the composition manifest — it invents no fourth source of truth — and reports one of:

- **known** (exit 0) — one umbrella version, consistent composition.
- **known-inconsistent** (exit 5) — records disagree; the report names the pair.
- **could-not-determine** (exit 6) — no/unreadable pin, no umbrella line, or an unreadable
  composition. Never "assume latest". `deskversion` never infers a missing umbrella line; the one
  supported way to record it is `upgrade-assay --adopt-umbrella-from-pins`, which first proves it.

## The migration runner (`deskmigrate`)

A migration carries an adopter's repository across one version step. Migration files are
human-and-agent readable: YAML frontmatter (`id`, `from`, `to`, idempotent `apply:` steps) plus a
markdown "what changed" body that is the release note. `deskmigrate` selects the migrations whose
span lies within a requested `[from,to]` and applies them idempotently, or previews them under
`--dry-run`. Most releases ship **no** migration; the common upgrade path is empty and silent.

## Upgrading — the `assay:upgrade-assay` skill

Upgrading is a single verb: **`assay:upgrade-assay`** (the `upgrade-assay` skill), which drives the
marker and the runner above through the `upgrade-assay` binary. It moves an adopter to latest stable
or a named umbrella version, previews the change dry-run-first, runs the migrations the step
implies, and shows the release notes — then prints the `/plugin` re-resolve command for the adopter
to run. It is the **only** supported upgrade path: hand-editing pins and reading a release page is
exactly the drift the pin/umbrella model removes.

`upgrade-assay` refuses rather than guesses — on an undetermined version, on inconsistent records,
on a per-artifact tag where an umbrella version was required, and on a target that names no
published release (never a nearest-match guess).

**Adopting the umbrella line.** A pin file with per-artifact lines and no `assay` line (what a
stock install wrote before the installer recorded the line) is could-not-determine, so a plain
`upgrade-assay` refuses with exit 6 and names the flag. `upgrade-assay --adopt-umbrella-from-pins`
is the supported way through. It reads the current umbrella from the pins only when it can prove
it:

- every eligible line (not a `-source` line, not a `same-tag: exempt` line) pins ONE bare tag `T`;
- `T`'s `checksums.txt` loads (materialised under `releases/`, or fetched under `--fetch`);
- every pinned sha256 equals the digest `T` publishes for that asset. A bare `<artifact>` line
  compares with `<artifact>-linux-amd64`, and a platform line with its own asset.

It prints the evidence ("N pin(s) verified against <source>") and continues as from `T`, in dry-run
and apply alike. The apply writes `assay <target>` along with the re-pinned lines. A pinned digest
that differs from the published one refuses as known-inconsistent (exit 5), naming the line and
both digests. Mixed tags, a legacy `<component>/vX.Y.Z` tag, an asset `checksums.txt` does not
list, no eligible line, or no loadable `checksums.txt` refuse as could-not-determine (exit 6).
Every other could-not-determine cause refuses as before. The flag is opt-in: without it, nothing
is inferred.

### There is no rollback

**This is a statement about Assay's OWN release/distribution mechanism.** It is unchanged by
[`deploy-model.md`](deploy-model.md), which specifies a DIFFERENT rollback obligation for an
adopter's own DEPLOYMENTS (their own change, to their own environment). The two are unrelated
operations that share a word — see `deploy-model.md` § "Rollback" for the distinction. Nothing
below is reconciled away by that document; it stands exactly as written.

The platform has no downgrade verb: `/plugin` can update but cannot downgrade, and cached prior
versions are pruned after about 14 days. Moving to an older named version is a re-point and
re-resolve — it is **not a rollback**, and `upgrade-assay` never calls it one. An artifact older
than roughly two weeks may be a fresh fetch rather than a cache hit and is not available if the
release home no longer serves it; the verb refuses cleanly rather than pretending otherwise.

## From install to upgrade — one line moves

1. **Install** writes `.assay-versions` (per-artifact pins, and optionally the umbrella line) and
   acquires the sha256-verified binaries — see [`adopting-assay.md`](adopting-assay.md).
2. **Upgrade** (`assay:upgrade-assay`) moves the umbrella line and re-pins the artifact tags to the
   target composition, runs migrations, and shows release notes.
3. **Verify** with `deskversion --root <repo>` (known at the new umbrella) and `deskpins --check`
   (the pin file still conforms).
