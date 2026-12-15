### Fixed
- `deskd` terminal scrollback eviction now finds the cut point first and copies the retained window once per write, instead of copying it (and recounting its newlines) once per dropped line; what is retained is unchanged.
