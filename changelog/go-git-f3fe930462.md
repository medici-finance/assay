### Changed
- go-git moves from v5.19.3 to v5.19.4 in the gitcore, statusgen and desk-tools modules, bringing golang.org/x/crypto v0.59.0, golang.org/x/net v0.62.0 and sha1cd v0.8.0 with it; those modules no longer carry the goproxy test dependency. qualgen pins go-git separately and stays on v5.19.3.
