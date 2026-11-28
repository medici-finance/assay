### Added
- `forgechange` publishes inline comments on a change's diff with `PublishReviewComments`, on GitHub and GitLab. Each write is bound to the reviewed head and every body is scanned first. Each comment comes back as posted, already present or unplaceable, and a repeat run posts no duplicate.
- `forgechange` hands an audit record for each publication outcome to a caller-supplied `Config.Audit` sink. Inline comments require the sink; comments and reactions record when one is set.
