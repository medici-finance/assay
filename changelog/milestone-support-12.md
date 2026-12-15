### Added
- Brief-flow history now records which briefs belong to a delivery milestone. Each change to a milestone record on the default branch becomes a `membership` record, timed at its first-parent commit. Historical counts give seven daily points and three period ends in a named timezone, and each point counts the membership in force at that time. A point with no observation is reported as unknown, never as zero.
- Milestone acceptance enters history as a pointer to the existing receipt and decision. Work added to a milestone after acceptance is reported separately, and the accepted scope does not change.
- Exports that carry milestone data use a `brief-flow-export/v2` manifest that declares the reader semantics it requires. An importer that does not support them refuses the whole import before it writes anything. Exports without milestone data are byte-for-byte unchanged.

### Changed
- Historian rows resolve to one permanent brief identity across spellings (`stream/NN`, `stream:NN`, root-qualified forms) and recorded renames. A reference with no reviewed identity binding is refused, not given a new identity. The flow and brief-flow metric reports read history through the same join, so a renamed brief keeps one trajectory. Existing historian rows, their fact ids and the reports' output for unrenamed briefs are unchanged.
