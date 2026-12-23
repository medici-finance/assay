### Fixed

- The candidate-coverage recollect check (`TestCandidateRecollect`) passes again: it compares its frozen inventory with every pull the forge lists, so a merge into a side branch is no longer reported as missing. Such a merge still does not count as a delivery candidate.
