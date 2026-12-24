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
| `resolve.go`, `outbound.go` | which forge a repository is on, opened for a role; the check every write passes |
| `origin.go`, `gitread.go` | the repository a checkout's remotes name; a credential to fetch with |
| `landing.go`, `cihistory.go` | reads for landing Evidence; what CI said over time |
| `batch.go` | many issues or changes in one GitHub question; each reader is nil when the forge must be asked one by one |
| `pushgate.go` | what a session acting as an App must show before `git push` |
| `host.go`, `account.go`, `readonly.go` | forge hosts, who a token is, a writer's refusal |
| `observe.go` | one performance observation for each request, and what a query cost |

Start from one of these:

- `OpenAs(verb, role, slug)` for a command that acts as a role. `VerbCredential` is its
  first half, for a command that must refuse between reading the token and using it.
- `Open(repo, role)` for a plain read. `OriginSlug(dir)` names the repository of a checkout.
- `WithReadContext(f, ctx)` ends a reader's requests with `ctx`; `ObserverFor` counts them.
- `CheckoutRemote(dir, want, role)` gives `git.Remote`, which `(*git.Repo).Fetch` takes.

`internal/forgelabels` is the fleet's label set with its own bare client, for operator credentials.
`internal/change` holds what desks write on a change (stamps, dispositions, findings, who
may), `internal/ruling` what a human decision issue says. Neither talks to a forge itself.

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
