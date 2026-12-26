---
brief: assay:assay:desk-tools:71
title: 'upgrade-assay --to-installed: catch-up re-pin to the installed release'
why: >-
  When a second cell on the same machine installs a newer desk-tools release, this cell's desks
  already run it, but this cell's repo still pins the old one. Moving the pin is hand work today.
  Someone copies hashes out of `checksums.txt`, edits the pin lines and the plugin ref, then opens
  a PR. One verb that takes the target from the installed binary's own release stamp and the
  digests from the attested `checksums.txt` removes every typed hash and every hand edit.
wave: 2
depends: ["desk-tools/69", "desk-tools/70"]
unblocks: ["desk-tools/72"]
effort: L
gate: human
risk: {regulatory: no, customer: yes, irreversible: no, sensitive-data: no}
gate-why: >-
  It writes an adopter's supply-chain pins from a fetched release file and adds a reader to the
  shared hotfix matrix in deskkit, the desk's own gate package. A human confirms the refusals, the
  mandatory attestation and tag binding, and the byte-exact edits before it ships.
issues: [9460]
schema: brief-v2
version: 3
authored: 2026-12-21 by a scoping session for issue 9460
sources:
  - "medici-finance/assay#9460 — item 1 of the catch-up proposal (read the installed tag, verify the attested checksums.txt, rewrite every pin line and the plugin ref, run the pin check, open a draft PR with the receipt; refuse dev, hotfix and a failed attestation)"
  - "tools/desk/cmd/upgrade-assay/main.go (run, apply, repin, repinContent, digestFor, splitTrailingComment, printReresolve, bareUmbrella, cmpSemver, the exit-code block) and hotfixreaders_test.go, read at c21c198038"
  - "tools/desk/internal/deskkit/version.go (ReleaseTag, ReleaseTagOrDev, IsHotfix), pins.go (CheckPins), testdata/hotfix-readers.json, read at c21c198038"
  - "tools/desk/cmd/cellctl/cycle.go marketplacePin — reads extraKnownMarketplaces.assay.source.ref from .claude/settings.json and accepts only a release version, read at c21c198038"
  - "plugins/assay/skills/upgrade-assay/SKILL.md steps 4-5 (the verb never re-points the marketplace install and never pushes or opens a PR) and plugins/assay/skills/cut-release/SKILL.md section 5 (the marketplace ref moves in the same PR as the pin file), read at c21c198038"
  - freshness-checked 2026-12-21 @ c21c198038 (origin/main)
exec-tier: strong
exec-tier-why: "It writes supply-chain pins from a fetched file. The refusals (dev, hotfix, behind, unattested) and the byte-exact edits are what keep a wrong digest or a wrong target out of the PR."
consumers:
  - "tools/desk/cmd/upgrade-assay/main.go: follow-up desk-tools/71 (this brief; --to-installed, --receipt, the settings.json ref edit, the pin check, exit 12)"
  - "tools/desk/cmd/upgrade-assay/catchup.go: follow-up desk-tools/71 (this brief; new file for the catch-up path, if the implementer splits it out)"
  - "tools/desk/internal/deskkit/testdata/hotfix-readers.json: follow-up desk-tools/71 (this brief; new reader upgrade-assay-installed with a verdict on every case)"
  - "tools/desk/cmd/deskboot/binarypin.go: follow-up desk-tools/71 (this brief; the ahead remedy names --to-installed)"
  - "plugins/assay/skills/upgrade-assay/SKILL.md: follow-up desk-tools/71 (this brief; a Catch-up section, exit 12, the ref edit as a limit of this mode only)"
  - ".cursor/skills/upgrade-assay/SKILL.md: follow-up desk-tools/71 (this brief; generated copy)"
  - "plugins/assay/skills/cut-release/SKILL.md: follow-up desk-tools/71 (this brief; section 5 names the catch-up as the re-pin for a cell whose desks already run the release)"
  - ".cursor/skills/cut-release/SKILL.md: follow-up desk-tools/71 (this brief; generated copy)"
files:
    - tools/desk/cmd/upgrade-assay/main.go
    - tools/desk/cmd/upgrade-assay/catchup.go
    - tools/desk/cmd/upgrade-assay/hotfixreaders_test.go
    - tools/desk/internal/deskkit/testdata/hotfix-readers.json
    - tools/desk/cmd/deskboot/binarypin.go
    - plugins/assay/skills/upgrade-assay/SKILL.md
    - plugins/assay/skills/cut-release/SKILL.md
    - changelog/upgrade-assay-to-installed.md
    - tools/desk/cmd/upgrade-assay/catchup_test.go
checks:
  - id: "1"
    class: ci
    tags: [flow]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && go test ./cmd/upgrade-assay/ -run ''^TestToInstalledRepins$'' -count=1 -v -timeout 300s > "$L" 2>&1; grep -F -e ''--- PASS: TestToInstalledRepins '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'With `deskkit.ReleaseTag` set to a newer bare tag, a test release home that serves `checksums.txt` plus a test-signed bundle, and a fixture repo, every pin line carries the new tag and its digest from the file. Comment lines and trailing comments are byte-identical. The settings ref reads the new tag, every other settings byte is unchanged, CheckPins is clean, and the receipt has each field in Task 5. Red at base: the test does not exist'
  - id: "2"
    class: ci
    tags: [mutation]
    run: 'cd tools/desk && L=$(mktemp) && trap ''rm -f "$L"'' 0 && for t in TestToInstalledRefusals TestToInstalledAtPinNoop TestToInstalledHotfixReaders; do go test ./cmd/upgrade-assay/ -run "^$t\$" -count=1 -v -timeout 300s >> "$L" 2>&1; done; grep -F -e ''--- PASS: TestToInstalledRefusals '' "$L" && grep -F -e ''--- PASS: TestToInstalledRefusals/hotfix_message '' "$L" && grep -F -e ''--- PASS: TestToInstalledAtPinNoop '' "$L" && grep -F -e ''--- PASS: TestToInstalledHotfixReaders '' "$L" && ! grep -F -e ''--- FAIL'' "$L"'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'These exit 12: dev, hotfix, malformed stamp, an install behind the pin, and a span with a migration in the fixture''s `migrations/`. The migration subtest also asserts that the message names the migration and `--to`, that the file the migration would edit is byte-identical, and that the fake release home saw no request. `--to-installed` with `--harness` is refused. No `--fetch` exits 8. A missing or invalid bundle exits 11. A `checksums.txt` not bound to the target tag exits 11. A non-default `--release-home` exits 11 before any fetch. A disagreeing local `releases/<tag>.checksums.txt` exits 5. A non-release settings ref exits 5. A failed CheckPins exits 5 with both files restored. In each case `.assay-versions` and `.claude/settings.json` are byte-identical to before. At the pin: exit 0, nothing written, and a settings ref at another tag is named. The `hotfix_message` subtest (planned) stamps a hotfix tag and asserts exit 12 and the hotfix-specific message, not only the exit code. Red at base: the tests do not exist. Mutation: delete the `IsHotfix` refusal. The stamp then falls through to the not-`bareUmbrella` refusal, which still exits 12, so the `hotfix_message` subtest must fail on the message. A second mutation: skip the migration refusal, and the migration subtest must fail'
  - id: "3"
    class: host
    tags: [flow]
    run: cd tools/desk && D=$(mktemp -d) && trap 'rm -rf "$D"' 0 && go build -o "$D/ua" ./cmd/upgrade-assay && go build -ldflags "-X github.com/medici-finance/assay/tools/desk/internal/deskkit.ReleaseTag=v1.0.41+build.7" -o "$D/uam" ./cmd/upgrade-assay && mkdir "$D/r" && printf 'assay v1.0.40\n' > "$D/r/.assay-versions" && "$D/ua" --root "$D/r" --to-installed --fetch --release-home example.invalid/none --dry-run 2> "$D/e1"; c1=$?; "$D/uam" --root "$D/r" --to-installed --fetch --release-home example.invalid/none --dry-run 2> "$D/e2"; c2=$?; [ "$c1" -eq 12 ] && [ "$c2" -eq 12 ] && grep -q -e dev "$D/e1" && grep -q -e 'v1.0.41+build.7' "$D/e2"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'A real unstamped build and a real build stamped with a non-release tag both refuse with exit 12, and each names its stamp. Both refuse before the release-home check and before any fetch. The home given is not the default one, so reaching the release-home check would exit 11, never 12. A hotfix-stamped build is covered by row 2 only, because the hotfix self-check in `deskkit` init stops a hotfix binary with no expiry stamp before `run`. Red at base: the unknown flag exits 7'
  - id: "4"
    class: ci
    tags: [neighbour]
    run: cd tools/desk && go vet ./cmd/upgrade-assay/ ./cmd/deskboot/ && L=$(mktemp) && trap 'rm -f "$L"' 0 && go test ./cmd/upgrade-assay/ ./cmd/deskboot/ ./internal/deskkit/ ./cmd/deskinstall/ -count=1 -timeout 1200s > "$L" 2>&1 && ! grep -E -e '^(--- )?FAIL' "$L" && grep -q -e 'to-installed' cmd/deskboot/binarypin.go && cd ../.. && grep -E -e '^[|] 12 [|]' plugins/assay/skills/upgrade-assay/SKILL.md && grep -q -e 'to-installed' plugins/assay/skills/cut-release/SKILL.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'The neighbouring packages pass in full, including every hotfix-readers test over the widened matrix. deskboot''s ahead remedy names the verb. The skill documents exit 12 and cut-release points at the catch-up. Red at base: no `to-installed` anywhere'
  - id: "5"
    class: host
    tags: [flow, dereference]
    run: test -n "${ASSAY_DELIVERY_SHA:-}" && test -n "${ASSAY_DELIVERY_BASE_SHA:-}" && ! grep -q -e '[:] follow-up ' docs/streams/desk-tools/brief-71-upgrade-assay-to-installed-catch-up-re-pin-to-the-installed-release.md && o=$(mktemp) && trap 'rm -f "$o"' 0 && statusgen --root . --consumers --brief desk-tools/71 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA" > "$o" 2>&1 && grep -F -e '0 disproved, 0 unchecked' "$o"
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Red at base: the consumers still read follow-up'
  - id: F2
    class: model
    target: 'Does check 2 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 2: Mutation: delete the `IsHotfix` refusal. The stamp then falls through to the not-`bareUmbrella` refusal, which still exits 12, so the `hotfix_message` subtest must fail on the message. A second mutation: skip the migration refusal, and the migration subtest must fail. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 71 — upgrade-assay --to-installed: catch-up re-pin to the installed release

## Dependencies

- **desk-tools/69** — the shared attestation verifier and the verified, tag-bound fetch path.
  This mode never reads a `checksums.txt` that is unverified or not bound to the target tag.
- **desk-tools/70** — `deskkit.CompareReleaseTags`, used here for the ahead/behind decision, and
  the deskboot line whose remedy this brief rewrites.

## Context

files:
- `tools/desk/cmd/upgrade-assay/main.go` — `run` (flags, target selection), `apply`, `repin`, `printReresolve`, `cmpSemver`, the exit-code block, `usage`
- **add** `tools/desk/cmd/upgrade-assay/catchup.go` (planned), `catchup_test.go` (planned)
- `tools/desk/cmd/upgrade-assay/hotfixreaders_test.go` — add `TestToInstalledHotfixReaders` (planned)
- `tools/desk/internal/deskkit/testdata/hotfix-readers.json` — add the `upgrade-assay-installed` reader
- `tools/desk/cmd/deskboot/binarypin.go` — the ahead line from desk-tools/70
- `plugins/assay/skills/upgrade-assay/SKILL.md`, `plugins/assay/skills/cut-release/SKILL.md`
- **add** `changelog/upgrade-assay-to-installed.md` (planned)

facts:
- **What upgrade-assay already does.** `--to vX.Y.Z` re-pins `.assay-versions` to a named bare
  umbrella. The digests come from that release's `checksums.txt`, by asset name (`digestFor`).
  Comment lines and trailing `# …` comments are kept (`splitTrailingComment`). A bare CI-facing
  line takes the `<component>-linux-amd64` digest, or the run refuses with exit 9. No person types
  a hash on this path today. The verb also runs the span's migrations. It never pushes or opens a
  PR.
- **What it does not do.**
  - It has no way to take the target from the installed binary.
  - It does not touch `.claude/settings.json`. It only prints `/plugin marketplace add
    medici-finance/assay@<tag>`.
  - It does not run the pin check after writing.
  - Its `--fetch` path was unverified until desk-tools/69.
- **The installed tag.** `deskkit.ReleaseTag` is set by release.yml through `-ldflags -X`. It is
  empty for an unstamped build (`ReleaseTagOrDev()` prints `dev`), is `vX.Y.Z+hotfix-<12hex>` for
  a hotfix build (`deskkit.IsHotfix`), and may carry a `<prefix>/` form. Because the stamp is set
  at release time, the binary running this verb reports the release it came from.
- **The plugin ref.** In an adopter that pins the plugin, `.claude/settings.json` carries
  `extraKnownMarketplaces.assay.source.ref` as `vX.Y.Z`. cellctl's `marketplacePin` reads that key,
  and `cellctl cycle` syncs installs to it. Some adopters, this repository among them, have no such
  file.
- **Migrations edit other files.** `apply` runs the span's migrations before it re-pins
  (`LoadMigrations`, `SelectMigrations`, `RunMigrations`). All five migrations on main edit files
  other than the pin file and the settings file, and two of them run `statusgen migrate`. Once the
  pin has moved, a later run no longer selects them. A catch-up commit that left those edits out
  would lose them. Selecting them needs only the two tags and the checkout's `migrations/`
  directory, with no fetch.
- **The current pin, without a fetch.** `deskkit.UmbrellaPin(root)` reads the umbrella line from
  `.assay-versions` alone. `ReadMarkerFrom` also loads the pinned release's composition, which
  under `--fetch` is a fetch (desk-tools/69).
- **The pin check.** `deskkit.CheckPins(root)` is what `deskpins --check` runs. It reports clean,
  failed, could-not-check or malformed.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- **The attestation verify and the tag binding are mandatory** (desk-tools/69). `--to-installed`
  reads the target's composition only from desk-tools/69's verified fetch. That fetch accepts a
  `checksums.txt` for the target tag only when its attestation passes and the file is bound to
  that tag. A local `releases/<target>.yaml` or `releases/<target>.checksums.txt` that disagrees
  with the attested file refuses (exit 5). It never wins. The release pinned now keeps
  desk-tools/69's rule: a materialised file for it is read as the adopter's own act.
- **Default release home only.** `--to-installed` reads from `deskkit.DefaultReleaseHome`. Any
  other `--release-home` is exit 11, decided after the stamp checks and before any fetch. A mirror
  stays available to the ordinary `--to` re-pin.
- **Dev and hotfix installs are refused.** So is any installed tag that is not a bare `vX.Y.Z`.
- **No hash is typed or accepted on the command line.** Every digest comes from the attested
  `checksums.txt`.
- **The verb never installs, pushes, opens a PR or merges.** The PR is opened by the desk's own PR
  verb (step 6), and a human merges it.
- **It writes two files only:** `.assay-versions` and `.claude/settings.json`. A span with a
  migration is refused before any write, because a migration edits other files. That upgrade goes
  through the ordinary `--to`.
- **It only moves forward.** An install behind the pin is refused and pointed at the install,
  never re-pinned down.

## Task
1. Add `--to-installed` to `run`. It refuses alongside `--to`, `--adopt-umbrella-from-pins` and
   `--harness` (a Cursor placement writes other files; `cellctl cycle` places that bundle), and it
   requires `--fetch` (without it, exit 8 naming the flag, as today). The target is
   `deskkit.ReleaseTag` with one `<prefix>/` stripped.
2. Add **exit 12** (`exitNoCatchupTarget`), with a distinct message for each case. The first three
   are decided before the pin file is read. The last two read the current pin with
   `deskkit.UmbrellaPin(root)`, never `ReadMarkerFrom`. All five come before any fetch.
   - an empty stamp (`dev`): an unstamped build has no release to catch up to;
   - a hotfix stamp: a hotfix is never a re-pin target. Its message names the hotfix, and it is
     checked before the `bareUmbrella` case, which would also refuse a hotfix stamp;
   - a stamp that is not `bareUmbrella`;
   - an install **behind** the current umbrella pin, by `CompareReleaseTags`: install the pinned
     release; this verb never re-pins down;
   - a span, from the current pin to the target, for which `SelectMigrations` returns any
     migration. The message names each migration and the ordinary upgrade, `upgrade-assay --root
     <root> --to <target> --fetch`. Nothing is written, no migration included.

   Then a `--release-home` other than the default is exit 11 (ground rules). An install equal to
   the pin exits 0 and writes nothing. If the settings ref holds another tag then, the run prints
   one line naming both, because a catch-up cannot fix a ref on its own. Add an `upgrade-assay-installed` reader
   to `hotfix-readers.json`: accept on a bare tag, refuse on every other case. Add
   `TestToInstalledHotfixReaders` (planned) to read it. Move `cmpSemver` callers onto
   `deskkit.CompareReleaseTags`.
3. Run the existing `apply` path for that target. It has no migration to run, because step 2 has
   refused such a span. Write the settings ref (step 4) first and the pin file last, so a run cut
   short leaves the old pin and the next run finishes the job.
4. **Plugin ref.** When `.claude/settings.json` has `extraKnownMarketplaces.assay.source.ref`:
   - if it is a bare `vX.Y.Z`, replace that one JSON string value in place, so every other byte of
     the file is unchanged and the key reads the target after;
   - if it holds any other value, refuse with exit 5 and name it.

   A ref that already reads the target is left alone. A missing file or key is recorded in the receipt as "not pinned here". `printReresolve` still
   prints the `/plugin` commands, because the running install is not changed.
5. **Check and receipt.** After both writes, run `deskkit.CheckPins(root)`. If it is not clean,
   restore both files byte for byte and exit 5. Those two are every file the run writes, so the
   restore is complete. `--receipt <file>` writes a markdown block for a PR
   body with these fields:
   - the installed tag and the previous umbrella pin;
   - the `checksums.txt` URL and its sha256;
   - the verified signer (repository, workflow, ref) and the Rekor log index;
   - the tag binding: the signer ref `refs/tags/<tag>`, or the `release-images.json` version and
     its sha256;
   - each changed pin line (artifact, old tag, new tag, first 12 hex of the new digest);
   - the plugin ref change, or "not pinned here";
   - "migrations: none in this span";
   - the CheckPins result;
   - the `upgrade-assay --version` line.

   The receipt carries no local paths.
6. **Skill.** Add a "Catch-up" section to `plugins/assay/skills/upgrade-assay/SKILL.md`. Run
   `upgrade-assay --root . --to-installed --fetch --dry-run`, then without `--dry-run` and with
   `--receipt <f>`. Commit the two files. Open one draft PR with the desk's PR verb (`deskpr
   create`), with the receipt as the body and an `Issue: #<N>` trailer. The merge stays human. Add
   exit 12 to the refusal table. Say that a span with a migration goes through the ordinary `--to`
   upgrade, whose PR carries the migration's edits and gets an ordinary review. Change "the tool never re-points the marketplace" to say that
   `--to-installed` edits the committed ref and still never touches the install. Point
   `cut-release` section 5 at the catch-up for a cell whose desks already run the release.
   Regenerate `.cursor/skills/` with `tools/harnessgen`.
7. Change deskboot's ahead remedy (desk-tools/70) to `upgrade-assay --root <root> --to-installed
   --fetch`. Add the changelog fragment.

## Verify (executable — no prose-only DoD items)

## Threat model and detection

| Failure mode | Caught by |
|---|---|
| A hotfix or dev install becomes a re-pin target | rows 2 and 3 (unit tests, the matrix, and real unstamped and non-release-stamped builds) |
| A digest is written from an unverified or local file | row 2 (exit 11 and the disagreeing-local-file case) |
| The digests come from an attested file of another release than the target tag | desk-tools/69 row 3 (the tag binding) and row 2 here (the not-bound and non-default-home cases) |
| An install behind the pin re-pins the repo down | row 2 (behind case) |
| The settings edit rewrites other keys or the formatting | row 1 (every other byte unchanged) |
| A failed check leaves half-written pins | row 2 (both files restored) |
| A migration's edits are left out of the two-file commit and never run again | row 2 (the migration subtest and its mutation) |
| The verb pushes, opens a PR or installs | review-only: the reviewer confirms the diff adds no git, forge or install call |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter; customer: yes, see `gate-why`). Reviewer records verdict + date in the stream README table.
