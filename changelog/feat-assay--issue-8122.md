### Fixed

- `deskdispatch` no longer re-stamps the authoring pair (`authored-model:` / `authored-tier:`) when a worker fix round is dispatched onto an open change that names a `Worker-Attestation:` record. The attested original author stays on the change, so the ready flip no longer refuses with a mismatched authoring stamp after every fix round. The step reports `SKIPPED` with the fix-round model and tier, and `--stamp-only` bound to the record remains the only writer of that pair (#8122).
