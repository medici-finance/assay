### Fixed
- `statusgen --lint --forge`, `--decision-gate` and `--corroborate` read the approvals of an archived brief that a change touches. They reported before that its comments were not read, although the approval was there. An archived brief that a change leaves alone is still not asked about, unless a brief on the board has the same id.
- A design record without a `ruling:` link is approved by the ruling of any brief that cites it. A `statusgen` command that names one of these briefs, or a change of the record, reads the rulings of the others too, and no longer reports that they were not read.
- A design record whose text changes needs a ruling given for the new text, also when its rulings stand in the briefs that cite it.
