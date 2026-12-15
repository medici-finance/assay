### Fixed
- The rehearsal fixture check (`TestResidueFixtures`) now reads a characterization tag's oracle from the case directory first and then from the repository root, so a rehearsal run that tags its tests with the oracle it writes under `docs/investigations/`, as the rehearsal page requires, no longer reads every test as untriaged (#8774).
