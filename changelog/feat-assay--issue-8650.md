### Fixed

- The verify-row `Env` allow-list is now stated the same way everywhere. Brief desk-containers/35
  (version 5), `docs/brief-rules.md` rule 45, `spec/brief-v1.md`, `docs/brief-template.md` and
  `containers/secrets.md` §4.5 now say a declarable name matches `DEVENV_[A-Z0-9_]+`, or
  `ASSAY_TEST_[A-Z0-9_]+` except `ASSAY_TEST_DOCKER_*`. Before, they said `DEVENV_` only, which
  did not match what `statusgen --lint` enforces. Only `DEVENV_` names come from the dev-env
  file. A new test fails when the code's allow-list and these documents drift apart (#8650).
