### Changed
- The verify-runner image now ships Node 22.11.0 and its bundled `npm` from the fleet's pinned upstream release (the same version and per-architecture sha256 as the desk base image, checked before unpacking), in place of bookworm's Debian Node 18 and its 8 packages. No `corepack`, `npx` or global package is installed, and the capability probe requires `node --version` to print the pin and runs `npm --version`.
- `deskdispatch --stage-npm` now refuses before npm runs when the attested lock is not lockfileVersion 2 or 3, has no `packages` map holding its root entry, or has an entry that is a link, resolves to anything but an https tarball, or lacks a sha512 integrity; when the npm cache holds anything but regular files; or when the node on PATH is older than Node 22. It digests the npm cache before and after the install and refuses if it changed. npm logs no longer go into the cache.

### Added
- The npm staging record now binds the npm cache's digest, and `statusgen verifyrun` writes it on the host-lane witness as an `Npm-Cache: sha256:<hex>` line directly above `Npm-Staging:`. A staging record without a cache digest is refused at admission.
