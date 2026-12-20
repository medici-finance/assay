### Fixed

- `desktoken` and in-process role lookups no longer refuse with `unexpected file` when several callers mint for the same GitHub App installation at once. Mints are now serialised per cache file, and a caller that waited adopts the fresh cache its peer wrote, after the same owner, permission and expiry checks as any reuse.
