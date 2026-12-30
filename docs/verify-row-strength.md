# A check that can fail

A check is evidence only if it can fail. This page says which checks prove nothing, which of them
`statusgen --lint` refuses, how a run shows that a check depends on the work, and what a check can
reach while it runs. `statusgen rules` lists every rule of the lint with one line each.

## What the lint refuses

These rules read the check itself. In a check that a change adds they are problems. In a check that
was there before they are at most notices, so a finished record is never rewritten to make a gate
green.

| Rule | It refuses |
|---|---|
| `check-decidable`, `check-decidable-new` | a check without a command, or whose result only a reader can judge: give it a command and an expectation, or make it a check of class `model` or `human` |
| `check-hides-new` | a last command that always succeeds, such as `; echo $?` or `\|\| true`, when the expectation is only `exit 0` |
| `check-blind-new` | a command whose own words show that its answer says nothing of the work |
| `check-go-run-new` | an expected failure of `go run`, which ends with 1 for every failure, also when the code does not compile |
| `check-linux-new` | a command that works only on Linux, in a check of any class but `ci` |
| `check-neighbour-new` | a command that reads a repository beside this one which its `repos:` does not name |
| `check-schema` | a class, tag or environment that the runner does not know |
| `check-script` | a script under `verify.d/` that is missing or not executable |

`check-blind-new`, `check-go-run-new`, `check-linux-new` and `check-neighbour-new` also look at every
check of a brief that the change closes. `check-blind-new` knows these forms:

- **An alternation that is none.** In `grep -E` and `go test -run`, `\|` is the character
  itself. In a plain `grep`, `|` is the character itself and `\|` means "or" to some versions only.
  Give each alternative its own `-e`, or write `[|]` for the character.
- **A placeholder that nobody filled in**, such as `<number>`.
- **A base that moves**, such as `origin/main`. Use `$(git merge-base origin/main HEAD)` or a commit id.

`check-go-run-new`: build the program first, and run what was built. An expected `exit 0` may stay, and
so may a failure when the check also wants the program's own message, which code that does not compile
never prints.

`check-linux-new` knows `<(...)`, `grep -P`, `sed -i` without a suffix, `date -d`, `stat -c`,
`readlink -f`, `xargs -r`, `sort -V`, `tac`, `mapfile` and `readarray`, and names what to write instead.
A check of class `ci` always runs on Linux. Any other may run on the Mac of whoever starts it.

`check-neighbour-new` knows the repositories that `docs/streams/graph-repos.yaml` or the roster lists. It
sees `../name`, also as a default, `${X:-../name}`, through a variable that the script itself sets or
loops over, and in a script handed to a shell. The runner reads the command in the same way and holds
such a check, whenever it was written. Neither sees a path that comes from a file or from a program in
another language: name that repository too.

## What the lint cannot tell

The author and the reviewer look for these:

- A count compared with zero (`grep -c X file`, expect `0`) also passes when the file is empty or
  the pattern is wrong. Prove in a second check that the pattern matches where it should.
- `exit 0` alone shows that a command ended, not what it did. Expect a line of its output.
- What a script that the check calls does is not read: a tool of one system only fails there for the wrong reason.
- A set of checks that touches no file of the brief proves something else than the brief's work.

## Fail-first

A check of a brief with a `risk:` answer `yes`, or one with the tag `risk-bearing`, `live`,
`mutating` or `end-to-end`, must be shown to fail without the work. `statusgen verifyrun` therefore
runs it twice: at the commit it verifies, and at the first parent of the commit that delivered the
work. The record keeps both answers.

- It passes at the parent too: the check proves nothing, and the brief cannot become `verified`.
  Its author changes the check.
- It cannot run at the parent: that is unknown, never a failure and never a pass.
- Such a check runs twice, so a `live` or `mutating` one must be safe to repeat.

The delivery is read from the records. Where no record names it, give
`--delivering-commit <commit>`, the merge or squash commit on the main branch. With `--fail-first`
the run stops when nothing names it. Without the flag it goes on, says so, and the brief stays short
of `verified`.

### What fail-first does not prove

The red answer shows that the check depends on something the delivery changed. It does not show that
the check failed for the intended reason, because the record keeps the exit code and a digest of the
output, not the output. State the intended message in the expectation, or run the check once by hand
at the parent and read what it prints. Such a reading is a remark, not a second result.

## What an admitted row can reach

Each check gets its own export of the commit, its own `HOME` and `TMPDIR`, and an environment that
is built from a fixed list. Nothing of the caller's environment is in it except the search path and,
where a check has a network, the proxy and certificate settings. A proxy address that holds a login
is left out.

The `HOME` holds a read-only copy of the roster, so that `statusgen --lint` works in a check: the
accounts, their roles and the settings the lint reads, and of the repositories only this one and those
stated public. On a machine without a roster, a check in which statusgen looks for one is unknown,
never a pass or a failure. What a check prints of the copy is output like any other.

A verifier who was admitted gets no answer from a `service:disposable-postgres` check on their own
machine: it is held, and runs in a pod with `--order`.

A check that needs more says so, and gets it only where the person who starts the run grants it with
`--grant`. Without the grant it does not run, and the run says what it waits for. That is never a pass.

- A service variable must be declared and granted. Each check records the name and whether the
  value was inherited or generated by the service hook in its `inputs` list. It records no value.
  The runner judges the original output and removes the literal value and URL password before
  it computes the output digest or shows diagnostics. This protects against an accidental echo.
  It does not contain a command that encodes the value or sends it elsewhere. The check does not
  run when a value could not be hidden: one of several lines, one shorter than four bytes (a short
  number or the name of a place, which are no secrets, may pass) or one that is part of the
  replacement text. Nor does it run when a variable is declared twice or set to two values.
- The forge, a cluster or a container engine: the check names the need, for example
  `needs: [forge]`. It then gets the login that is set in the caller's environment. The login of a
  cluster goes only to one plain call of a script, in a command with nothing else in it, and
  `docs/streams/.pod-probes` lists that script by its path from the top of the repository. The list,
  the script and the files it can call are those of the default branch, whatever commit is checked.
- The commit that delivered the work and its parent: a check that reads `ASSAY_DELIVERY_SHA` or
  `ASSAY_DELIVERY_BASE_SHA` gets them when the delivery is known. See
  [consumer delivery checks](consumer-delivery-checks.md).

**A disposable PostgreSQL.** A check on a database has class `service` and names it with
`service:<name>:ASSAY_TEST_POSTGRES_DSN`. It runs only with `--grant ASSAY_TEST_POSTGRES_DSN` and
`ASSAY_SERVICE_TARGET=<name>` set. With `--service-hook <program>`, statusgen runs `<program> up`
before each such check, at each commit, takes the address from the one line it prints, and runs
`<program> down` afterwards, so no check meets a database that another one made. Without a hook the
address is the one in the caller's environment, and the run at the parent commit is unknown: it
could fail only because the first run left something behind. In a pod, the runner's `witness.sh`
brings the hook; [release images](release-images.md) says what it guarantees.

A check of class `ci` runs in a sandbox without a network. A check of class `host`, `service` or
`cluster` that asks for something runs as the account that started the run, and there the list above
is no containment. Such a check can still open any file which that account can read, a stored login
included, reach local sockets of the same account, and read the environment of its other processes.
A login is not found by default, but a check that looks for one can find it. Where that matters, let
a pod that holds no login do the run.
