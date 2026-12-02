### Fixed
- `deskevidence` no longer refuses an Evidence row whose Command cell quotes an App login (`--author '<slug>[bot]'`) or a bracket expression inside a code span; only the cell the lint reads as Runner, or text a cell shows outside its code spans, counts as an App-run stamp.
