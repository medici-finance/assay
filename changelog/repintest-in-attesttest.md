### Fixed
- Check 5 of brief desk-tools/69 passes again: no package outside tests imports the one that can build a trusted root for the release check. A helper of our own tests did since the release work; only tests used it, so no program that ships was affected.
