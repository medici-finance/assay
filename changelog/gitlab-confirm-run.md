### Fixed
- On GitLab, a verifier can confirm its own run. `deskfile attach --kind mr` now posts the line `approve <brief> run <digest>` on a merged change. A brief without an open decision issue or sign-off card can only be confirmed there, and `deskfile attach` refused that, so such a brief waited for a person.
