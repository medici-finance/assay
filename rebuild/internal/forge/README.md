# forge

One interface, `Forge`, over GitHub and GitLab. `Reads` asks, `Writes` changes; a
read-only caller holds a `Reads`. Tokens come from `internal/cred`; forge never
mints, and an empty token is refused rather than sent.

| file | holds |
| --- | --- |
| `forge.go`, `types.go` | the interface and what it answers with |
| `transport.go` | timeout, body cap, request count, error types, checks on refs, runs and labels |
| `walk.go` | GitHub cursor lists that shrink their page when the server cannot answer |
| `github.go`, `github_write.go` | GitHub reads; writes, files and runs |
| `gitlab.go`, `gitlab_write.go` | the same for GitLab, through its client library |
| `trust.go`, `marks.go` | who wrote what and when; verdict lines and logins |
| `rules.go`, `search.go` | what the base branch requires; searches for markers |

Things to know before a change:

- A list that stops at a page limit says so (`Incomplete`, `Complete`, or an error).
  Never return a part as the whole.
- `kit.Unverifiable` means could-not-check, `kit.Refused` means no. `NotFound`,
  `Forbidden`, `RateLimited` and `TokenMissing` read the cause.
- GraphQL answers decode into structs without tags: Go matches names without regard
  to case. Only REST's snake_case fields need a tag.
- GitHub bodies are maps, so their keys are sorted; GitLab bodies are the library's
  option types, so their order is the struct's. Both orders are part of the contract.
- On GitLab, issues and changes are numbered apart. Say which with `Target`.
