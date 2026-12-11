### Fixed

- The four documents that state the verify-row `Env` declared-name allow-list now match what
  `statusgen --lint` enforces. These are `docs/brief-rules.md` rule 45, `spec/brief-v1.md`,
  `docs/brief-template.md` and `containers/secrets.md` §4.5. Each now says that a declarable
  name matches `DEVENV_[A-Z0-9_]+`, for names the dev-env file supplies, or
  `ASSAY_TEST_[A-Z0-9_]+` (never `ASSAY_TEST_DOCKER_*`), for test-service names the verifier's
  inherited environment supplies. Before, they said `DEVENV_` only. A new test fails when the
  code's allow-list and these documents drift apart, and the existing allow-list test now
  covers the `ASSAY_TEST_` cases (#8650).
