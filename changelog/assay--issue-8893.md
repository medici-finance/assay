### Fixed
- `deskapps init` now requests `actions_variables: read` for the family-tier verifier App and the team-tier `<prefix>-act` App, so the verifier can read the repository Actions variable that scopes its sweep without a 403. Read-only: no App requests write on variables. An already-created App needs **Variables: Read** added in its settings and the change accepted on each installation.
