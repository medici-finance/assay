### Fixed
- Check 9 of `forge-neutral/55` now depends on the delivered work. It ran the whole `workflow` suite and asked only for exit 0, so it also passed on the commit before the delivery. It now also asks for a passed test of each part that the check names, the delivered provisioning, gate and owned-role tests among them, and for no skipped test.
