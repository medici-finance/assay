### Fixed
- On GitLab, a verifier can confirm its own run. `deskfile attach --kind mr` now posts the line `approve <brief> run <digest>` on a merged change, which is the only place where `statusgen` reads it. Until now every verified brief waited there for a person.
