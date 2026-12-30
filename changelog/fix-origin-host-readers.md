### Fixed

- Two desk tools check the host of the origin address. `deskmerge` pushes only to a plain address on the host the repository is fetched from. `deskevidence flip --acceptance-forge` obtains its GitHub credential only when the origin is on `github.com`; a repository that the roster maps to GitLab is not affected. Both refuse an SSH host alias in these places; set the remote to `https://<host>/<owner>/<repo>.git`.
