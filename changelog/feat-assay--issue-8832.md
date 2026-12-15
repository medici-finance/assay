### Fixed

- The `statusgen --consumers` Verify rows of the contributor-trust briefs 03, 05, 07, 08 and 09 now forbid `COULD-NOT-CHECK:`, the form every `--consumers` refusal prints. They no longer forbid the bare word, which the standing `PRODUCER-DELIVERY: COULD-NOT-CHECK` notice on every evaluated delivery always contains. Before this change none of those rows could pass after its brief merged. Brief 09's row 16 is a delivered row, so its correction takes effect only once an acceptance-transition link is approved.
