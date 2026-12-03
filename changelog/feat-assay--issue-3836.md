### Changed
- Re-reviewed the Claude Code and Codex CLI binding references against current vendor documentation and source, corrected the claims that no longer held (subagent tool selection and concurrency-cap behaviour, monitor deadlines, scheduled-prompt limits, Codex sandbox writes), and listed in each file what was not checked live.
- The Codex dispatch config step in the adoption guide and the `adopt` skill now say that a spawn past the concurrency cap is refused rather than queued.
- Removed rows for two skills that the bundle does not ship from the per-harness degradation tables.
