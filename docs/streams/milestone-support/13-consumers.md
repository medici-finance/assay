# Milestone report pickup

Source: `cbdf138f52132bafb302969f0e1aa55b673d5990` (main at pickup); brief 13 version 1, with the
delivered graph (/05), readiness evaluator (/07), projection (/11) and history (/12). /12 was
merged and `implemented`, not yet verified, at pickup. Everything is consumed in process. No
dependency, executable, daemon, store or credential owner is added. Disposition: continue. These
are dispositions, not completion or independent verification evidence.

| Consumers | Disposition |
|---|---|
| `statusgen/milestonegraph.go`, `statusgen/model.go` | fixed here: the evaluated graph input is retained on the stream, so the report walks the canonical graph and parses no dependency |
| `statusgen/milestonereport.go`, `statusgen/main.go` | fixed here: the read-only `milestone-report` verb joins graph, readiness, projection and history facts |
| `statusgen/streamview/milestonereport.go` | fixed here: `milestone-report/v1` with a strict decoder; `stream-view/v1` and `v2` are unchanged |
| `statusgen/shardcheck.go` | fixed here: `sortedKeys` takes any value type; its existing caller is unchanged |
| `tools/desk/cmd/deskboard/` | fixed here: `milestones` renders one report as JSON, text or a self-contained page |
| `trace-path-to-live`, `author-spec`, `author-brief`, `verify-desk`, `milestone-authoring.md` and their `.cursor/` copies | fixed here: use the readers after a support check |
| acceptance and subject observation in production | follow-up: no host supplies them, so live acceptance is could-not-check. The report shows the reason; known states are exercised with explicit observations in tests |
| production advertisement of `milestone-v1` (`statusgenReaderCaps`) | follow-up /14: a real opted-in stream still reports unknown coverage and no milestone |
| cross-root prerequisites | follow-up: the verb reads one root and reports a prerequisite elsewhere as could-not-check |
| refs other than locators in a report | follow-up, as in the /11 census: evidence and source locators are withheld outside the allow-list, while refs and titles from an allowed repository print as given |
| the pinned cellctl example | fixed here as an unknown reading: `docs/streams/desk-containers/README.md` proposes `assay:assay:desk-containers:m-01@1` in prose and has no canonical record, so the checked output reports it unread |

No cluster was contacted and no claim, ruling or PR state is read or changed by the report.
