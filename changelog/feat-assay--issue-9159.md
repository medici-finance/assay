### Fixed
- `deskevidence` no longer refuses the container witness `verifyrun` writes when the brief path named in its `Verification-Attestation:` line contains the on-behalf-of marker text. Only that one path field of an exact attestation line is exempt; the marker anywhere else under the table, and a forged annotation in a Runner cell, are still refused.
