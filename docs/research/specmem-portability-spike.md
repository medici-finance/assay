# SpecMem portable-memory spike — one stream's registers across two harnesses

**Spike (b) of the two-spike SpecMem/jcode evaluation.**
**Date**: 2026-08-24 (documentary study, §0–§5); 2026-12-25 (live trial, §9) | **Environment**: the live trial ran the released tool with Claude Code 2.1.358 and Codex CLI 0.180.0, without network, without a model and without a key.
**Result (2026-12-25)**: **NO-GO, now measured.** Both harnesses get the same bytes for the same query, but SpecMem 1.0.0 no longer reads specifications at all, and it finds none of a brief's frontmatter. Read §9 first; §1–§5 describe the 0.x line, which the 1.0.0 release replaced.
**Authored for**: harness-portability/10
**Provenance**: authored 2026-08-24 in the stream's pre-re-home source tree and ported here 2026-09-27, when the stream's re-home to this repository was found to have carried the brief but not this file. The §0–§5 findings were unchanged by the port; only references that do not resolve in this repository were removed or reworded.
**Subject**: SpecMem — `SuperagenticAI/specmem`, Apache-2.0 (github.com/SuperagenticAI/specmem)

---

## 0. What this spike can and cannot conclude

*Written 2026-08-24. The two missing things named here were available on 2026-12-25; §9 has the result.*

The brief asks whether SpecMem can hold **one stream's briefs/registers portably across Claude Code AND a second harness** — the faithfulness test being: *does querying the SAME SpecMem store from two harnesses return the same specs/impact/context, or does one harness silently get a degraded view?*

Executing that test end-to-end requires two things this environment does not have: (a) a running SpecMem MCP server built over a copy of a stream's registers, and (b) a live second harness (Codex or jcode) with an MCP client to issue the same query Claude Code issues. Neither is available offline, and **an external harness's returned output must not be fabricated**. So this document delivers what *can* be established statically and to a high standard:

- the **architecture of SpecMem's portability claim** and where the portable boundary actually sits (§2–§3);
- the **register-mapping** between Assay's `brief-v1` + in-git register shapes and SpecMem's expected spec model, with the fit/gap verdicts (§4);
- the **go/no-go read** on whether SpecMem meaningfully de-couples memory from the harness, and at what adoption cost (§5);
- an **executable, reproducible protocol** for the live cross-harness faithfulness run, so the BLOCKED row can be discharged the moment an environment exists (§6);
- the **BLOCKED escalation** with the exact missing capability (§7).

This mirrors the pattern already used for `docs/research/codex-harness-capabilities.md` (brief 01): documentary + architectural verdicts now, live rows explicitly BLOCKED with a positive-control protocol, never a fabricated run.

Retrieval date for all SpecMem documentary evidence below: **2026-08-24**, from the upstream repository README (`github.com/SuperagenticAI/specmem`, Apache-2.0).

---

## 1. What SpecMem is (measured from upstream, not inherited)

*This section and §2–§4 describe the 0.x line. Release 1.0.0 (2026-12-21) is a different program under the same name: see §9.1.*

SpecMem describes itself as an "Agent Experience (AgentEx) platform" — a **unified, embeddable, MCP-exposed memory layer for AI coding agents**. The pipeline it documents:

```
diverse spec formats  →  per-framework adapters  →  SpecIR (canonical internal representation)
                       →  vector DB / impact graph / diff timeline  →  output bundle in .specmem/
```

The scanned specs are normalised into a canonical **SpecIR**, persisted into a `.specmem/` output store:

| File | Content |
|------|---------|
| `agent_memory.json` | specs with metadata |
| `knowledge_index.json` | keyword → spec mapping |
| `impact_graph.json` | relationships between specs/tests |
| `vectordb/` | vector storage for semantic query |

The portability claim, quoted from upstream: *"Switch from Kiro → SpecKit → Tessl → Claude Code → Cursor without rewriting spec files or losing project knowledge."* This locates portability at the **store/SpecIR layer**, not at a per-harness runtime translation layer — a distinction that turns out to be the crux of the go/no-go (§3, §5).

---

## 2. The MCP surface — identical for every harness

SpecMem ships an MCP server, `specmem-mcp`. The documented connection config (verbatim from upstream README, retrieved 2026-08-24):

```json
{
  "mcpServers": {
    "specmem": {
      "command": "specmem-mcp",
      "args": [],
      "env": { "SPECMEM_WORKSPACE": "${workspaceFolder}" },
      "autoApprove": ["specmem_query", "specmem_tldr", "specmem_coverage"]
    }
  }
}
```

Exposed MCP tools (verbatim tool names + upstream descriptions):

| Tool | Purpose |
|------|---------|
| `specmem_query` | Search specifications by natural language |
| `specmem_impact` | Analyze change impact on specs and tests |
| `specmem_context` | Get optimized context bundle for files |
| `specmem_tldr` | Get TL;DR summary of key specs |
| `specmem_coverage` | Analyze spec coverage and test gaps |
| `specmem_validate` | Validate specifications for quality issues |

CLI lifecycle: `specmem init` (`--hooks`) → `specmem scan` (index specs) → `specmem build` (emit the Agent Experience Pack) → `specmem validate`.

**Architectural consequence for the portability question.** The three surfaces the brief names — specs lookup, impact analysis, optimized-context retrieval — map exactly onto `specmem_query`, `specmem_impact`, `specmem_context`. Critically, the MCP surface is **defined once by the server and consumed identically by any MCP client**. Claude Code and Codex are both MCP clients: each would register the *same* `specmem-mcp` server pointed at the *same* `SPECMEM_WORKSPACE`, and each would call the *same* tool names over the *same* JSON-RPC contract against the *same* `.specmem/` store. There is no per-harness code path inside the query engine — the harness is a thin transport in front of one shared index.

This is strong static evidence that **the faithfulness test's most-feared failure mode — one harness silently getting a degraded view — is unlikely by construction for the query/impact/context tools**: divergence would require the two MCP clients to receive different responses to identical requests against one server, which is not how MCP request/response works. The residual risk is not per-harness divergence; it is **whether the store faithfully represents Assay's registers in the first place** (§4). That reframing is itself a spike result.

---

## 3. Where the portable boundary actually sits

The portable object is **SpecMem's own SpecIR store**, not Assay's registers. SpecMem achieves cross-agent portability by *ingesting* many source formats through adapters and *normalising* them into SpecIR; downstream agents then read SpecIR, not the original files. So "portable across harnesses" is true **of content that has been successfully adapted into SpecIR** — and the adoption cost is entirely front-loaded into that adaptation step.

Documented adapter source patterns (retrieved 2026-08-24):

| Framework | Auto-detected pattern |
|-----------|-----------------------|
| Kiro | `.kiro/specs/**/*.md` |
| SpecKit | `.speckit/**/*.yaml` |
| Tessl | `.tessl/**/*.md` |
| Claude Code | `Claude.md`, `CLAUDE.md` |
| Cursor | `cursor.json`, `.cursorrules` |
| Codex | `.codex/**/*.md` |
| Factory | `.factory/**/*.yaml` |
| Warp | `.warp/**/*.md` |
| Gemini CLI | `GEMINI.md`, `.gemini/**/*.md` |

Kiro is the first-class citizen: its adapter reads the SDD triad (`requirements.md` / `design.md` / `tasks.md`) under `.kiro/specs/`, and SpecMem's `specmem_validate` "Structure" rule literally checks that "Required sections (requirements, design, tasks) exist," with acceptance criteria in EARS form. The other harnesses are served by adapters, but the **Claude Code adapter pattern is `CLAUDE.md` only** and the **Codex adapter is `.codex/**/*.md`** — neither auto-detects `docs/streams/<stream>/brief-*.md`, `Verify` tables, `freshness.yaml`, or `STATUS.md`. *(Measured 2026-12-25 on tag `v0.3.0`: the Codex adapter does not exist, an `AGENTS.md` adapter and an OpenSpec adapter do; see §9.5.)* Whether the scanned source directory is **configurable to an arbitrary path** is **not documented** upstream (the CLI operates from project root against the framework patterns above) — a material unknown flagged in §4 and §7.

---

## 4. Register-mapping: Assay `brief-v1` + registers ↔ SpecMem SpecIR

This is the load-bearing analysis. It maps each Assay register shape onto SpecMem's expected model and classes the fit as `portable` (survives faithfully), `native-only` (needs each harness's own format / does not fit SpecIR), or `adapter-gap` (would fit only after non-trivial restructuring or an adapter SpecMem does not ship).

| Assay register | Shape / role | Nearest SpecMem concept | Fit verdict | Note |
|---|---|---|---|---|
| `brief-vN` frontmatter (`brief:`, `wave`, `depends`, `unblocks`, `gate`, `risk{}`, `issues`, `schema`) | machine-read dependency + governance metadata | SpecIR spec + metadata (`agent_memory.json`) | **adapter-gap** | The dependency graph (`depends`/`unblocks`) is closest to `impact_graph.json`, but SpecMem's impact graph is derived from spec/test relationships, not from an authored wave/DAG. No adapter reads brief frontmatter; the fields would be lost or flattened unless first re-expressed as SpecIR metadata. |
| Brief body `## Task` / `## Context` | narrative implementation contract | `requirements.md` (user stories / acceptance criteria) | **adapter-gap** | Semantically close to a requirements doc, but SpecMem expects the EARS-structured `requirements.md` section; an Assay brief is one markdown file, not the requirements/design/tasks triad. `specmem_validate`'s Structure rule would flag it as missing required sections. |
| Brief `## Verify` table (executable cmd → expect) | the evidence contract — the register's spine | `tasks.md` checklist + `specmem_coverage` (spec→test gaps) | **portable-with-mapping** | This is the best-fit surface: Verify rows are exactly the "spec coverage / test gaps" SpecMem models. If mapped into SpecIR, `specmem_coverage`/`specmem_impact` could genuinely serve it cross-harness. But the mapping is manual — no adapter emits SpecIR from a Verify table today. |
| `## Evidence` (filled by non-implementer) | audit trail, dated runner attributions | none | **native-only** | SpecMem models specs and their coverage, not a dated human/runner attestation ledger. Evidence would remain in-git. |
| `freshness.yaml` (staleness manifest + per-claim anchors) | temporal validity of artifacts vs upstream commits | `diff timeline` (loosely) | **native-only** | SpecMem's diff engine tracks spec change over time, but not "this claim is invalidated by an upstream repo's commit glob." The upstream-glob invalidation model is Assay-specific. |
| `STATUS.md` / board README status table | generated rollup (statusgen) | `specmem_tldr` (summary) | **native-only** | `specmem_tldr` summarises specs; it does not reproduce statusgen's board semantics (wave/critical-path/verified/reviewed columns). Derived, stays generated in-git. |
| `CLAUDE.md` / resident rules | session-resident method text | Claude Code adapter (`CLAUDE.md` pattern) | **portable** | This is the ONE Assay artifact SpecMem's Claude Code adapter natively ingests. Ironically it is method text, not a stream register — so it validates the adapter path without addressing the brief's actual object (a stream's briefs/registers). |

**Reading of the table.** The register whose portability would most help — the **Verify/coverage spine** — is a genuine fit for SpecMem's model and would plausibly serve identically across two MCP clients. But *getting Assay's registers into SpecIR at all* is the cost: SpecMem's spec model is the **SDD requirements/design/tasks triad**, and Assay's `brief-v1` is a single governed markdown file with frontmatter, a Verify table, and a separate Evidence ledger. There is **no shipped adapter for the Assay brief shape**, and the source-path configurability that a custom scan would need is **undocumented**. So the honest boundary is: SpecMem can very likely serve *a stream restructured into its triad* portably across harnesses; it cannot today ingest *Assay's registers as they exist* without either (a) an Assay→SpecIR adapter someone writes, or (b) restructuring the stream into `.kiro/specs/`-style triads — which reintroduces exactly the format lock-in (now to Kiro's shape) the stream exists to remove.

---

## 5. Go / no-go read

**Verdict: NO-GO for adopting SpecMem as the desks' portable register store on current evidence — but the harness-independence *mechanism* is architecturally sound and worth a bounded re-look if the register model ever converges on SDD triads.**

Reasoning, separating the two halves of the portability claim the brief conflates:

1. **Harness-independence of the query surface — CREDIBLE (static).** Both Claude Code and Codex are MCP clients hitting one `specmem-mcp` server over one `.specmem/` store with identical tool names and contract (§2). By construction the same query returns the same bytes to both; a silently-degraded per-harness view is not a natural failure mode of MCP request/response. This half of the claim is well-supported without a live run — though it remains formally BLOCKED pending the §6 confirmation, because "credible by architecture" is not "measured."

2. **Faithful capture of Assay's registers — NOT MET today.** The portable object is SpecIR, and SpecMem ships no adapter for `brief-v1`/Verify/freshness/STATUS shapes; only `CLAUDE.md` is natively ingested (§3–§4). Portability of Assay's *registers* therefore costs either a bespoke adapter or a migration of every stream into the requirements/design/tasks triad. That migration:
   - re-locks the registers to a *different* vendor's format (Kiro's SDD shape), trading one lock-in for another — the opposite of the stream's goal;
   - abandons Assay-specific machinery with no SpecMem equivalent (the Evidence attestation ledger, `freshness.yaml`'s upstream-glob invalidation, statusgen's board semantics — all classed `native-only` in §4);
   - front-loads real authoring cost for a benefit (cross-harness query) that Assay's registers already get for free, because they are **plain in-git markdown any MCP-capable harness can already read directly** — the very property that makes them portable without a memory layer.

3. **The decisive framing.** Assay's lock-in is not that its registers are *unreadable by other harnesses* — they are ordinary markdown. The lock-in this stream removes lives in the **delivery mechanism** (SessionStart hook, plugin manifest, skill discovery contract — see the stream README), which SpecMem does not touch. SpecMem solves a problem Assay's registers do not have (cross-format spec normalisation) while not solving the one it does (harness-native delivery of method text). Adoption cost is high; marginal portability benefit over "commit markdown to git" is low.

**Adoption cost, if pursued anyway (bounded estimate):** write and maintain an Assay-`brief-v1`→SpecIR adapter (SpecMem ships none; source-path configurability undocumented); stand up and version the `specmem-mcp` server per repo; keep the `.specmem/` store in sync with in-git registers (a second source of truth to reconcile — the exact drift-surface the stream's README calls out as this repo's live failure mode). Net: SpecMem is a **watch-list** dependency, re-evaluated only if (a) it ships an arbitrary-source-dir scan + a non-triad adapter path, or (b) Assay's own register model moves toward SDD triads for independent reasons.

This spike **informs, does not gate**, the HP/03 harness-target ruling, exactly as the brief frames it.

---

## 6. Reproducible protocol for the live cross-harness faithfulness run (discharges the BLOCKED row)

When a SpecMem build and a second MCP-capable harness are both available, run this verbatim; it is designed so the SAME query is issued from BOTH harnesses and the two returned outputs are quoted side-by-side (Verify item 3):

1. **Copy a low-stakes stream** (never a load-bearing register): `cp -r docs/streams/harness-portability /tmp/specmem-trial/` — brief bodies + README only; the authoritative registers stay in-git and untouched.
2. **Build the store**: from `/tmp/specmem-trial/`, `specmem init && specmem scan && specmem build`. Record whether `specmem scan` picked up `brief-*.md` at all, or only a `CLAUDE.md`-shaped file — this measures §3's undocumented source-path question. If it ignores the briefs, restructure one brief into `requirements.md`/`design.md`/`tasks.md` under `.kiro/specs/trial/` and re-scan; note that restructuring cost.
3. **Register the same `specmem-mcp` server** (config from §2, `SPECMEM_WORKSPACE=/tmp/specmem-trial`) in **both** Claude Code and the second harness (Codex/jcode).
4. **Issue one identical query from each harness** for all three surfaces, e.g. `specmem_query "what unblocks brief 07"`, `specmem_impact` on a brief file, `specmem_context` for a brief path.
5. **Quote both harnesses' raw returned outputs verbatim** into the Evidence table below and mark each triplet `identical` / `degraded` / `native-only`. Do **not** paraphrase — the faithfulness verdict is the byte-comparison.

Positive control: a query with a known answer present in the store must return that answer in BOTH harnesses; if either returns empty, the store/transport is misconfigured, not a portability finding.

---

## 7. BLOCKED escalation — closed 2026-12-25

The live run was BLOCKED on 2026-08-24, because no SpecMem server and no second harness were available. Both were available on 2026-12-25. The run is recorded in §9.2. No model key was needed: a scripted local endpoint took the place of the model, and the two harness programs did the rest.

---

## 8. Evidence

| Verify # | Item | State | Evidence |
|---|---|---|---|
| 1 | findings doc exists | met | this file, `docs/research/specmem-portability-spike.md` |
| 2 | faithfulness verdicts present (`identical`/`degraded`/`portable`/`native-only`) | met | §4 mapping table, §5 verdicts, §9.2 and §9.3 |
| 3 | same query from BOTH harnesses, outputs quoted + compared | **delivered 2026-12-25, for the verifier to judge** | §9.2: both outputs quoted, `cmp` finds no difference. A scripted endpoint chose the tool calls, not a model; §9.2 says what that does and does not prove |
| 4 | file registered in `freshness.yaml` | met | entry under `artifacts:` |

---

## 9. Live trial, 2026-12-25

**What was tried.** SpecMem 1.0.0 from PyPI, over a copy of this stream (17 briefs and the README, committed to an empty Git repository). Everything ran under `unshare -n` (loopback only) and `env -i`, with a throwaway home and no credential. Below, `$W` is the copy. The scripts are in §9.7.

### 9.1 The tool changed under the study

| Fact | Command | Result |
|---|---|---|
| Release tried | `sha256sum specmem-1.0.0-py3-none-any.whl` | `d52da69497cb001e70cfe751359fa32b934a1fbccfbce79f36f2f62b6b53fab2`, as PyPI lists it; its files equal upstream `main` (`diff -r`) |
| Same project | `curl -s https://pypi.org/pypi/specmem/json` | publisher Superagentic AI, repository `SuperagenticAI/specmem`, Apache-2.0, one PyPI owner |
| Age | same | 1.0.0 was uploaded on 2026-12-21, four days before this trial |
| Weight | `du -sh` on the environment; `pip list` | 14 MB, no third-party dependencies, no network code in the package |
| Tools of §2 that remain | `tools/list` | none of the six. 1.0.0 offers `recall` and `propose`, and with `--code` also `search_code` and `search_guidance` |

The upstream migration guide says it plainly: "SpecMem 1.0 replaces the specification indexing client and its command surface." There is no SpecIR, no adapter, no impact graph over specs, no coverage and no validation. 1.0.0 is a store of short notes for coding agents, each tied to files, which holds back a note when one of its files has changed.

### 9.2 One query, two harnesses

The same `specmem-mcp --repo $W --agent card --code` was registered in Claude Code and in Codex CLI. The store held one short card per brief (§9.3). A scripted endpoint on 127.0.0.1 stood in for the model service of each harness: it answers with a fixed tool call and writes down the tool result that the harness sends back.

Query: `recall {"query": "what unblocks brief 07"}`. Returned through **Claude Code**:

```json
{"untrusted_data": true, "generation": 36, "estimated_tokens": 178, "stale_count": 0, "items": [{"id": "mem_3b0d620e6ed54c8e", "revision": 1, "text": "Brief 07 \u2014 Adoption docs, freshness leashes, live smoke. wave: 4; gate: human; depends: [\"harness-portability/05\", \"harness-portability/06\"]", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-07-adoption-live-smoke.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_d7b9306434fe4b6b", "revision": 1, "text": "Brief 01 \u2014 Codex capability ground-truth. wave: 0; gate: model; depends: []", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-01-codex-capability-ground-truth.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_e347ea8d8eb148a6", "revision": 1, "text": "Brief 03 \u2014 Ruling: targets, channel, degradation. wave: 1; gate: human; depends: [\"harness-portability/01\"]", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-03-target-channel-ruling.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_cbdb2ab9faa24a0c", "revision": 1, "text": "Brief 09 \u2014 jcode desk-harness spike. wave: 0; gate: model; depends: []", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-09-jcode-desk-harness-spike.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_c79b12f0ee8b4876", "revision": 1, "text": "Brief 02 \u2014 Kill the drift debt, flip the canonical home. wave: 0; gate: model; depends: []", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-02-drift-debt-authority-flip.md"], "matches": ["lexical_token", "fts5_bm25"]}]}
```

Returned through **Codex CLI**:

```json
{"untrusted_data": true, "generation": 36, "estimated_tokens": 178, "stale_count": 0, "items": [{"id": "mem_3b0d620e6ed54c8e", "revision": 1, "text": "Brief 07 \u2014 Adoption docs, freshness leashes, live smoke. wave: 4; gate: human; depends: [\"harness-portability/05\", \"harness-portability/06\"]", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-07-adoption-live-smoke.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_d7b9306434fe4b6b", "revision": 1, "text": "Brief 01 \u2014 Codex capability ground-truth. wave: 0; gate: model; depends: []", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-01-codex-capability-ground-truth.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_e347ea8d8eb148a6", "revision": 1, "text": "Brief 03 \u2014 Ruling: targets, channel, degradation. wave: 1; gate: human; depends: [\"harness-portability/01\"]", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-03-target-channel-ruling.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_cbdb2ab9faa24a0c", "revision": 1, "text": "Brief 09 \u2014 jcode desk-harness spike. wave: 0; gate: model; depends: []", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-09-jcode-desk-harness-spike.md"], "matches": ["lexical_token", "fts5_bm25"]}, {"id": "mem_c79b12f0ee8b4876", "revision": 1, "text": "Brief 02 \u2014 Kill the drift debt, flip the canonical home. wave: 0; gate: model; depends: []", "kind": "requirement", "verification": "user_confirmed", "sources": ["user"], "files": ["docs/streams/harness-portability/brief-02-drift-debt-authority-flip.md"], "matches": ["lexical_token", "fts5_bm25"]}]}
```

Compared: `cmp claude.txt codex.txt` finds no difference over three queries, 5,476 bytes from each harness.

| Query | Claude Code (sha256) | Codex CLI (sha256) | Verdict |
|---|---|---|---|
| `recall` "what unblocks brief 07" | `270c95ebbd35` | `270c95ebbd35` | identical |
| `search_guidance` "what unblocks brief 07" | `7c8d2ec53d72` | `7c8d2ec53d72` | identical |
| `search_code` "statusgen verifyrun" | `46e0c54d1ad2` | `46e0c54d1ad2` | identical (both empty) |

A note that Codex stored with `propose` came back in Claude Code after the owner ran `specmem --agent card accept <id>`, and not before.

**What this proves.** The real client of each harness started the server, listed its tools, made the call, and handed the same bytes on to its model service. (Codex puts a separate line with the wall time before them; the comparison leaves that line out.) The harness does not degrade the answer.

**What it does not prove.** No model took part. Whether a model would choose the tool, or read the answer well, was not tried. That would need one short run with a key per harness; it would not change the comparison above, nor the verdict.

Two ways to get a silently degraded view did appear, both outside the MCP exchange:

- `specmem install-hooks --harness claude-code --harness codex --apply` sets up Codex but not Claude Code. (It reaches Codex only once the folder is trusted.) It writes `mcpServers` into `.claude/settings.local.json`, and Claude Code does not read servers from there: `claude mcp list` says "No MCP servers configured", in a trusted folder too. `claude mcp add` works.
- A store belongs to one clone and one agent name. The same query with another `--agent`, or from a second `git clone`, returns zero items and no warning. A linked worktree of the same clone does share the store.

### 9.3 What it holds of a stream

From `python store.py` in `$W`:

| Question | Result |
|---|---|
| Briefs as files (`search_guidance`): does a brief's own heading find it? | first for 5 of 17, among the five results for 15 of 17 |
| Can it find a brief by a frontmatter value (`id`)? | 0 of 15; `git grep` 15 of 15 |
| Does it answer "what does brief NN depend on"? | 0 of 12 |
| Does the reported line number point at the reported heading? | 0 of 85 (it counts from the end of the frontmatter) |
| Whole briefs stored as notes: accepted, then returned by `recall`? | 17 stored without a warning, 0 returned |
| One hand-made card per brief (heading, wave, gate, depends) | returned first for 17 of 17 |

The reasons are in the code. `search_guidance` drops the frontmatter before it searches, and gives the best 480 characters of each file. `recall` over MCP is fixed at 600 tokens, and a note above that is skipped, not cut: a note of 2,360 characters came back, one of 2,500 did not (`specmem --agent len remember "$TEXT"`, then `recall` for its first word).

So the store works for short cards, but someone must write the cards: SpecMem has no reader for a brief. The `depends` value in §9.2 is there because the test script copied it out of the frontmatter.

### 9.4 When a brief changes

- One evidence line added to brief 07: its card is no longer returned, only `stale_count: 1`. The answer does not say which note was held back. Outside Python, any changed byte in the file counts.
- That is the usual kind of change here. Since 2026-09-25, `main` changed a brief file of this stream 88 times; **none** of the 88 touched the heading, `wave`, `gate` or `depends`. Every one would have hidden a card that was still right.
- The reverse error is worse. A note "Brief 07 status: implemented", tied to the brief file, was still returned as current after the board in the README said `done`. Tied to the README instead, one changed row hides the notes of all 17 briefs (17 notes with `remember --file` on the README, brief 07's row edited, `recall`: 0 current, 17 stale).

### 9.5 The older line

Tag `v0.3.0` (2026-12-03; the last 0.x release, not on PyPI) still has the tools of §2, and one more.

- `specmem scan` on the stream as it is: "No specification frameworks detected". This confirms §3 and §4.
- With the same files copied under `openspec/specs/`, its OpenSpec adapter loads 210 blocks and keeps `depends`, `wave` and `gate` as tags. So §4's "no adapter reads brief frontmatter" is not true of `v0.3.0`.
- Its MCP server answers every tool call with "Failed to initialize SpecMem" unless the local embedding packages are installed (upstream puts them at about 2 GB) and their model downloaded. That was not possible in this environment, so its query results are **not measured**.
- The server takes its folder from `--workspace`. `SPECMEM_WORKSPACE`, the setting that §2 quotes from the README, is not read anywhere in the code.

Upstream has replaced this line, so it is not something to adopt.

### 9.6 Verdict: NO-GO

1. The harness-independence half of the claim holds, now by measurement (§9.2). It comes from MCP, not from SpecMem.
2. The half that matters here fails. The current release does not read specifications, cannot find a brief's frontmatter, and hides or misstates a brief's facts when the stream changes (§9.3, §9.4).
3. **Against typed records.** Facts are moving into typed JSON records beside the briefs (`docs/streams/<stream>/records/`). SpecMem adds nothing to that: a tracked JSON record is invisible to it (`specmem guidance` and `specmem code` return nothing for a word that `git grep` finds), and both harnesses can already read the file. A card would be a second copy of the record, outside Git, per clone, kept right by hand.

Cost of adoption, if it were wanted all the same: an extractor from brief to card, to be run after every change to a brief (88 in three months for this stream); a store for each clone, with one agreed agent name; a person to accept each note that an agent proposes; Claude Code registered by hand; and a dependency that dropped its whole tool surface between 0.3.0 and 1.0.0, eighteen days apart.

What could be worth another look, for another purpose: notes about code, tied to source files, shared between harnesses. That is what 1.0.0 is made for, and it was not tried here.

### 9.7 Scripts

`python store.py`, run in `$W` with the environment that holds SpecMem 1.0.0:

```python
import glob, json, re, subprocess
from specmem import RepositoryMemory
D = "docs/streams/harness-portability/"
F = sorted(glob.glob(D + "brief-*.md")); T = {f: open(f).read() for f in F}
FM = {f: t.split("\n---\n", 1)[0] for f, t in T.items()}
field = lambda f, k: (re.search(rf"^{k}: *(.*)$", FM[f], re.M) or [None, ""])[1]
head = lambda f: re.search(r"^# (.*)$", T[f], re.M)[1]
found = lambda r: [i["files"][0] for i in r["items"]]

m = RepositoryMemory(".", "files")                       # 1. the briefs as files, nothing stored
g = {f: m.search_guidance(head(f))["items"] for f in F}
print("heading finds its brief: first", sum(g[f][0]["path"] == f for f in F), "in five", sum(f in [i["path"] for i in g[f]] for f in F), "of", len(F))
ids = [f for f in F if field(f, "id")]
print("frontmatter id found:", sum(bool(m.search_guidance(field(f, "id"))["items"]) and f in [i["path"] for i in m.search_guidance(field(f, "id"))["items"]][:1] for f in ids),
      "of", len(ids), "- git grep:", sum(subprocess.run(["git", "grep", "-lF", field(f, "id"), D], capture_output=True, text=True).stdout.split() == [f] for f in ids))
deps = [f for f in F if len(field(f, "depends")) > 2]
print("depends answered:", sum(all(d in json.dumps(m.search_guidance(f"harness-portability brief {f[len(D)+6:len(D)+8]} depends")) for d in re.findall(r'"([^"]+)"', field(f, "depends"))) for f in deps), "of", len(deps))
hits = [i for f in F for i in g[f]]
print("reported line is the heading:", sum(i["heading"] in open(i["path"]).read().splitlines()[i["line"] - 1] for i in hits), "of", len(hits))

w = RepositoryMemory(".", "whole")                       # 2. each brief stored whole
for f in F: w.remember(T[f], files=[f], source=f)
print("whole briefs stored", len(F), "returned", sum(f in found(w.context(head(f))) for f in F))

c = RepositoryMemory(".", "card")                        # 3. one card per brief, made by this script
for f in F: c.remember(f"{head(f)}. wave: {field(f,'wave')}; gate: {field(f,'gate')}; depends: {field(f,'depends')}", files=[f], source=f, kind="requirement")
print("cards returned first:", sum(found(c.context(head(f)))[:1] == [f] for f in F), "of", len(F))

f = next(x for x in F if "brief-07" in x)                # 4. change
open(f, "a").write("\none evidence line\n"); r = c.context(head(f))
print("evidence line added: card returned", f in found(r), "stale_count", r["stale_count"]); open(f, "w").write(T[f])
s = RepositoryMemory(".", "state"); s.remember("Brief 07 status: implemented", files=[f])
R = D + "README.md"; o = open(R).read(); open(R, "w").write(o.replace("| 4 | M | implemented |", "| 4 | M | done |", 1))
print("board says done, memory says:", [i["text"] for i in s.context("Brief 07 status")["items"]]); open(R, "w").write(o)
```

`python endpoint.py '<calls>' <output file>`, the scripted endpoint of §9.2:

```python
import http.server, json, sys
CALLS, OUT, n = json.loads(sys.argv[1]), open(sys.argv[2], "a"), 0
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_POST(self):
        global n
        b = json.loads(self.rfile.read(int(self.headers["content-length"])))
        claude = "/messages" in self.path
        items = b["messages"][-1]["content"] if claude else b["input"][-1:]
        for i in items if isinstance(items, list) else []:       # what the harness hands to the model
            if i.get("type") in ("tool_result", "function_call_output"):
                parts = [p["text"] for p in i.get("content") or i.get("output")]
                OUT.write(parts[-1] + "\n"); OUT.flush()
        call = CALLS[n] if n < len(CALLS) else None; n += 1
        if claude:
            block = {"type": "tool_use", "id": f"toolu_{n}", "name": "mcp__specmem__" + call[0], "input": {}} if call else {"type": "text", "text": ""}
            delta = {"type": "input_json_delta", "partial_json": json.dumps(call[1])} if call else {"type": "text_delta", "text": "end"}
            ev = [{"type": "message_start", "message": {"id": f"m{n}", "type": "message", "role": "assistant", "model": b["model"], "content": [], "stop_reason": None, "usage": {"input_tokens": 1, "output_tokens": 1}}},
                  {"type": "content_block_start", "index": 0, "content_block": block}, {"type": "content_block_delta", "index": 0, "delta": delta}, {"type": "content_block_stop", "index": 0},
                  {"type": "message_delta", "delta": {"stop_reason": "tool_use" if call else "end_turn"}, "usage": {"output_tokens": 1}}, {"type": "message_stop"}]
        else:
            it = {"type": "function_call", "id": f"f{n}", "call_id": f"c{n}", "namespace": "mcp__specmem", "name": call[0], "arguments": json.dumps(call[1])} if call else {"type": "message", "id": "m", "role": "assistant", "content": [{"type": "output_text", "text": "end"}]}
            ev = [{"type": "response.created", "response": {"id": f"r{n}"}}, {"type": "response.output_item.done", "output_index": 0, "item": it},
                  {"type": "response.completed", "response": {"id": f"r{n}", "usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}}]
        self.send_response(200); self.send_header("content-type", "text/event-stream"); self.end_headers()
        for e in ev: self.wfile.write(f"event: {e['type']}\ndata: {json.dumps(e)}\n\n".encode())
http.server.HTTPServer(("127.0.0.1", 8099), H).serve_forever()
```

With `<calls>` = `[["recall",{"query":"what unblocks brief 07"}],["search_guidance",{"query":"what unblocks brief 07"}],["search_code",{"query":"statusgen verifyrun"}]]`, restarted for each harness:

```sh
ANTHROPIC_BASE_URL=http://127.0.0.1:8099 ANTHROPIC_API_KEY=dummy claude -p x \
  --strict-mcp-config --allowedTools 'mcp__specmem__*' \
  --mcp-config '{"mcpServers":{"specmem":{"command":"specmem-mcp","args":["--repo","'$W'","--agent","card","--code"]}}}' </dev/null

codex exec -c model_provider=stub \
  -c 'model_providers.stub={name="stub",base_url="http://127.0.0.1:8099/v1",wire_api="responses"}' \
  -c 'mcp_servers.specmem={command="specmem-mcp",args=["--repo","'$W'","--agent","card","--code"],default_tools_approval_mode="approve"}' x </dev/null
```

The 88 changes: for each commit `c` in `git log --first-parent --since=2026-09-25 origin/main -- <brief>` (at `2b0642c0f`), compare the first `# ` line and the `wave:`, `gate:` and `depends:` lines of `git show c^1:<brief>` and `git show c:<brief>`; commits that create the file are left out.
