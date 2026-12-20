### Fixed
- `deskevidence` no longer refuses an outcome record because another brief's verify-outcome record landed in a declared `docs/streams/verify-outcomes/` directory between the admitted Source and the Evidence commit. A change to the brief's own declared deliverables (a kind change, a removed record, this brief's own new record, any non-record member) is still refused.
