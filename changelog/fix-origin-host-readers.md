### Fixed

- Stricter origin address reading in three more places. `statusgen` takes the GitLab or GitHub Enterprise API host, and the project path, only from a plain origin address. `deskmerge` pushes only to a plain address on the host the repository is fetched from. `deskevidence flip` obtains its read credential only when the origin is on `github.com`. The two desk tools refuse an SSH host alias in these places; set the remote to `https://<host>/<owner>/<repo>.git`.
