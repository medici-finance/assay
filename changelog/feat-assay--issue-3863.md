### Fixed

- Repository maintenance (`deskwt maintain`, `deskwt maintain objects`, `deskwt prune`) no longer refuses with "cleanup is unconfirmed" when the marker or pending receipt it sees belongs to a coordinator that is still running. That caller now reports the work as held. With no lock holder, the same custody refuses as before (#3863).
