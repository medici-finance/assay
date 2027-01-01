# statusgen

`statusgen` reads a repository's plan and its records, says what is wrong with them, decides what each
piece of work still needs, and writes the board `STATUS.md`.

It reads `docs/streams/`: one directory a stream, with a `README.md`, its briefs and their records, and
the registers of findings, ideas, decisions and requirements beside them. A brief is a file; what has
happened to it (delivered, checked, approved, finished) is a list of records. Everything the tool says
is worked out from these files, the git history and, where it was asked for, the forge.

Projects do not copy this directory. They install a released binary and compare its sha256 with the pin
in their `.assay-versions`. This copy has no upstream history.

## Use

```bash
cd statusgen && go build -o /tmp/statusgen .

/tmp/statusgen --root .. lint     # every rule; what a pull request must pass
/tmp/statusgen --root .. board    # write STATUS.md; only one job on the default branch should
/tmp/statusgen --root .. queue    # what to hand out next, as JSON
/tmp/statusgen brief a-stream/01  # one brief: where it is, what it waits for, who acts next
/tmp/statusgen help               # every command and flag
/tmp/statusgen rules              # every rule of lint
```

Most commands can also be written as a flag (`--lint`, `--next-up`), as older scripts do. A command that
was dropped says what replaces it and exits 2.

| Exit | Meaning |
|---|---|
| 0 | yes, or done |
| 1 | no: a rule is broken, a gate is not open |
| 2 | could not check, or a wrong call; never read this as a yes |
| 5 | refused: the roster cannot be used, or the write is not allowed |

`go run` turns every failure into 1, so build the binary when the exit code matters. The last line of
`lint` is `LINT: PASS`, `LINT: FAIL <n> problem(s)` or `LINT: REFUSED ...`. A command that writes changes
nothing while lint has a problem that the write would build on.

With `--base <ref>`, `lint` fails only for what the change brings: a problem that the base has too is a
notice. One that got worse or moved is not the same, and one about a brief that moves forward still counts.
What only judges the change is never excused, and neither is a commit judged with `--landing`.

The rule `landed` also looks next door: for every repository in `docs/streams/graph-repos.yaml` whose clone
lies beside this one (or where `DESK_ROOTS` puts it), it reads main as last fetched and names each brief
still todo or in progress that a change there says it is work on. Without a full clone it says that it
does not know. It changes no state, but the board does not offer such a brief while it is todo, and says why.

Without `--forge` or `--forge-snapshot` nothing is read from the network, and whatever depends on the
forge is called unknown. The forge is read by `deskread`, which must lie in the same directory as this
binary; a program of that name elsewhere on the search path is not used.
With `--forge`, commits of squashed pull requests that name no account are also fetched from the origin, once,
to see which of them are merges that wrote nothing. No branch or tag moves. If one of them cannot be fetched,
a notice says so and who wrote it stays unknown.
To see whether a merge wrote something, statusgen makes it again. That needs git 2.38 or newer and the whole
history; with less, every merge counts as work of its author.

## Packages

| Package | What it does |
|---|---|
| `fact` | the types: check, event, state, and the one function that turns records into a state |
| `tree` | reads the working tree or one commit into memory |
| `legacy`, `convert` | the older brief format, and the way out of it |
| `rules` | lint; each rule is one row of a table |
| `gate` | what may happen to a brief: run, sign off, finish |
| `needs` | what the command of a check depends on |
| `board`, `cards`, `report` | the board, the issues that ask a person, the measurements |
| `record` | the only writer of records and of the tables that show them |
| `runner` | runs checks in a sandbox |
| `forge` | asks `deskread` for issues and pull requests |
| `author`, `intake`, `scaffold` | new briefs, issues as work, a repository's first board |
| `cli` | commands and flags |
| `wiring` | tests of the workflows, scripts and docs that call the tool |

Only `tree`, `runner`, `forge` and `cli` touch files, git, the clock or the environment; the rest are
functions of what was read. `briefdoc`, `domain`, `evaluation`, `streamview`, `workref`, `readercaps` and
`verifyqueue` are also imported by the desk tools.

## Several repositories

Give `--root` more than once. Each root gets its own board, from its own streams and registers. A stream
may exist in only one of them. A root without any stream is an error, since a wrong path looks the same;
`--allow-empty-root` says that it is meant. Commands about one repository refuse a second root.

A stream's `README.md` may name its repository with `repo: owner/name`. All streams of one root must name
the same one.

## Examples kept word for word

Captured runs that are kept as data may hold dead links and names of people who approved nothing. Put an
empty file `.statusgen-fixtures` in their directory, below `docs/streams/<stream>/`. The checks of links
and of approvals then leave it out, and lint says so on every run. All other checks still read it.

## Changing it

```bash
cd statusgen
go test ./...
go vet ./...
gofmt -l .
```

This is a Go module of its own, so run these here and not in the root of the repository. The tests of the
sandbox are skipped, by name, on a machine that does not allow user namespaces. `testdata/` holds vectors
that the desk tools read as well; a change to one must pass there too.

Releases are cut by `.github/workflows/release.yml`; `docs/` and `deskrelease --help` say how.
