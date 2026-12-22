### Added
- `statusgen milestone-report --root <dir> --milestone <ref>@<version> --tz <zone>` writes one `milestone-report/v1` document for a selected milestone: brief counts, prerequisite milestones included, over three seven-day period ends and seven days, scope changes, the unfinished prerequisite graph, completed evidence, critical path and coverage. It is read-only and marks missing readings as unknown.
- `deskboard milestones --html <milestone-report.json>` renders that document as a self-contained page, and `--table` as text. Zero remaining briefs never reads as acceptance.

### Changed
- The `trace-path-to-live` skill accepts a milestone version as its objective and uses these readers. The authoring and verify-desk skills use the report only after a support check.
