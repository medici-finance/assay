<!-- GENERATED from plugins/assay/references/records.md by deskinstall --harness cursor. Do not edit. -->
# Streams that keep records

<!-- assay:harnesslint non-matrix-reference — harness-neutral description of the record files statusgen writes and what each role does with them, not a per-harness capability binding -->

A stream keeps records when the directory `docs/streams/<stream>/records/` exists. There,
statusgen writes one small file for each delivery, run, approval and change of state, and derives
the board from those files. In such a stream this page replaces every instruction in a role skill
to fill an Evidence table, write an outcome record, or edit a row or a cell. Every other rule of
the role stays: who may act, what must be independent, and where a change may be pushed.

A stream without that directory works as the role skills describe.

## What nobody writes by hand

- A file under `records/`. Only statusgen makes one. It is never edited or removed; a mistake is
  corrected by a new record.
- The brief table in the stream README, and `STATUS.md`. The board job on main renders both.
- A result, a date or a runner, anywhere in the brief.

## Author

- The checks are the `checks:` list in the brief's frontmatter: `id`, `class`, `run` and
  `expect`, or `target` with the question when a person or a model answers. Write no Verify or Evidence table.
- `files:` in the frontmatter lists what the brief may change.
- A pass counts only for a check as it is worded now. Changing a check of a delivered brief needs
  an approval, and the check runs again. A person gives it when the brief has a risk or `gate: human`, or
  when the change brings work too; else a second agent may, who made neither the change nor the work. Record it in the same pull request with
  `statusgen check-change <stream>/<NN> --reason <id>="<why>"`, which prints the comment that
  approves it. Never write that comment yourself.
- A check with `waits` cannot say anything yet: nothing runs it and no pass of it counts, and the board
  names it. A builder does what the line says and takes `waits` off, which is a change of the check as above.
- Run `statusgen --root . --lint` before the pull request.

## Worker

- The pull request carries `Brief: <stream>/<NN>`, as before. statusgen records the delivery and
  the move to `implemented` after the merge. Add no record and no status to the branch.
  Documentation alone (`docs/`, `changelog/` and `.md` files) delivers a brief only when the brief's
  `files` name nothing else, or a directory that it lies in.
- A check that you add or change together with the work is `author-added`: its pass does not count
  until a person who did not do the work has read and approved the checks.

## Reviewer

- A pull request that edits or removes a file under `records/` is sent back. One that adds a file
  there is admitted only from a tool that lands records: the scheduled reconcile, the verifier's
  landing (one run, or a batch of them), a sign-off job, or `statusgen check-change` beside the check it is about.
- Any change between the markers of the stream README's brief table is sent back, unless it comes
  from the reconcile branch. The exceptions for single rows are for streams without records.

## Verifier

1. In the admitted home, with nothing changed, run
   `deskdispatch --run-checks --root <home> --brief <path>`. It starts `statusgen verifyrun` with
   the model, the tier and the person that the admission states. Do not set these yourself: a
   record that names another tier is refused. `--rows <ids>` runs some of the checks. The token in
   use must be the verifier role's, because the record names its account.
   On a host without a working sandbox, add
   `--sandbox container --image <repository>@sha256:<digest>`, or let a pod do the run (below).
   A check of class `model` is the verifier's to answer, by reading the code. The command
   above with `--rows <its id> --dry-run` prints the question with its digest, runs the command
   that may come with it, shows what it says, and records nothing. The real run
   carries that command out again: if it fails or cannot run, no answer makes the check pass. Write a file outside the home and add `--answers <absolute path>` to the run:
   `{"v": 1, "answers": [{"id": "<id>", "digest": "<digest>", "result": "pass", "at": {"path": "<file>",
   "lines": "12-20"}, "reason": "<one line>"}]}`. The result is `pass`, `fail` or `unknown`; without a
   place in the code it counts as unknown. A check of another class is never
   answered so, and a file with one wrong entry is refused whole.
   A check that must first fail also runs without the work. Where the work landed in a repository
   beside this one, the clone of that one is read as it was before the merge, so the clone must hold
   the merge, and the check must declare the repository in `repos`.
   For such a brief the home is the checkout of the work, and `--brief` is the absolute path that the
   assignment gives, in a checkout of the brief's repository. The checks run on that checkout, with
   the home beside it at the admitted commit, and the record names both commits. deskevidence
   refuses a record whose run did not have the admitted work, and answers "could not check" when the
   home lacks a commit that the record names or when no check read the work.
   `statusgen verifyrun` asks for the admission itself, also when it is started without deskdispatch, with
   `--order` or with `--take-over`, and refuses a `--root` that is not the admitted home, in a container
   too. Only the pod's own side, `--ordered`, does not ask: its answer counts only through `--take-over`.
   For work in another repository no pod can be ordered.
   When a brief has more than one recorded delivery here and none is named, the run lists them first
   and uses the latest. If a check is about another one, name that with `--delivering-commit <sha>`.
   The run without the work stands at its first parent, which the record names as `base_commit`.
   `deskdispatch --run-checks` hands on `--delivering-commit`, `--input-root` and `--timeout` too.
   A check of class `host` may ask for folders of the machine: `host:<name>:ASSAY_INPUT_<NAME>=dir`, or
   `=map` for a JSON object of up to eight short names, each with a folder. Whoever starts the run
   sets the variables in the environment of the call and names with `--input-root` the one folder
   that all of them lie in. That root must not be a home directory or hold one. A folder that is not
   named, that lies outside once links are followed, or that has a link leading out of the folder
   itself, holds the check. The check may only read there: a run that changes something in it does
   not count. The record names the inputs, their kind and their place below that folder, as
   `<input-root>/path`; a part of the path that holds your login or a private repository reads `<hidden>`.
   The login of a cluster goes to a check, of whatever class, only when its command is one plain call
   of a script with its arguments, and `docs/streams/.pod-probes` lists that script by its path from
   the top of the repository. Everything else that needs the cluster is held, also with
   `--grant cluster`. The list, the script and all files it can call are those of the default
   branch, not of the commit under test; the record names that commit as `main` of the check. The
   check is held until the default branch, as this clone last fetched it from its origin, holds the
   commit under test, and the same goes for work delivered in a repository beside it. So run it after
   the merge and after a fetch. Name a listed script, or let the owner add
   the new one to the list; never add it yourself. Or make it a check of class human, which a person
   accepts with the work. A check of the cluster never runs without the work, so when it must first
   fail, only the person in `ASSAY_BLESS_LOGIN` can accept the run as it is, and nobody else the roster
   maps: the gate prints the line to comment. Where the roster names no such person, nobody can. That line is
   about this one run, so a newer run needs a new one. A command that did not start because this
   machine has no login or no service for it can be accepted in the same way, by the digest of the run
   that says so. The board and the card then say who accepted it and that it did not run, and never
   call it a pass. After a failure that no counted pass has followed, nobody can accept it: the check
   has to run again. Never write that line for the person. The list does not stop a check that finds a login
   on the disk of the machine, because a check of a host or service runs as you. The real limits are
   who gives `--grant cluster` and how little that login may do.
2. It prints `record: <path>` and `VERIFY: PASS`, `FAIL`, `UNKNOWN` or `HELD`. The last two are a
   blocked run, never a pass; HELD waits for somebody, such as a person or a missing answer.
3. The path starts in the checkout that holds the brief. Move the record file out of it, unchanged, and land it with
   `deskevidence <owner/repo> <branch> --run-record <absolute path> --root <home> --acceptance-forge`.
   The flag permits statusgen to ask the forge who
   approved and who ran, and without it the answer can be "could not check". The record is
   the evidence and the outcome in one, so no outcome record follows. Where a direct push to main
   is not allowed, the draft pull request lane of the role skill applies, and the runs of a round
   land together with `deskevidence batch`.
4. A record that is refused is not edited. Repair the cause and run the checks again.
5. Fetch and merge the branch on which the record has landed, because statusgen asks the forge who
   made that commit. GitLab does not know that, so there `deskevidence flip --dry-run` answers with a line
   `approve <brief> run <digest>`. If this desk's own account ran the checks, it posts that line alone on the merge
   request that delivered the work, merged as it is: `deskfile attach --kind mr --to <N> --body-file <file>`.
   Then `deskevidence flip`, which asks the forge with or without `--acceptance-forge`, moves a brief to `verified` when statusgen agrees that
   it may. When the forge cannot be read, the answer is "could not check". A guarded
   brief, which a person signs off or which carries a risk, needs a run admitted with
   `--tier strong`. That is the second run the role skill describes; the first, cheaper one is
   recorded with its own tier and does not count here, and deskdispatch says so when it starts one.
   Its human comes after the strong run.
   Which models are strong is the owner's list, `ASSAY_STRONG_MODELS` in the roster file and in
   the repository's Actions variables. A model that is not in it is refused by its name. Tell the
   owner; never change the list, and never state another model than the one you start.
6. Closing the sign-off card is the person's yes. A question that the card marks for a typed answer
   needs that person's own comment first; a close without it approves nothing. Never write, edit or
   suggest as done an answer for them.

### A run in a pod

A pod without network, token or roster can run the checks when the host orders the run and takes
the answer over. All three steps need the same statusgen version.

1. In the admitted home: `statusgen verifyrun <stream>/<NN> --root <home> --order <new file>
   --image <repository>@sha256:<digest>`, with the file outside the home. Add `--rows <ids>`,
   `--delivering-commit <sha>` or `--grant <NAME>` as for any run. The account, the model, the tier
   and the dispatcher are read now, from the token and from `ASSAY_MODEL`, `ASSAY_TIER` and
   `ASSAY_DISPATCHER`, with the values that the admission states.
2. In the pod, on a checkout that holds the ordered commit, the default branch's commit and the
   delivery with its first parent: `statusgen verifyrun --root <checkout> --ordered <file> --out
   <new file> --swept <dir> [--module-cache <dir>] [--service-hook <program>]`, where the file is an
   exact, read-only copy of the order. Name with `--swept`, once for each, every folder that a check
   can write to. The verify-runner image does all this as `witness.sh <stream>/<NN>` and prints the
   answer as its last log line.
3. In the home, with a token of the same account: `statusgen verifyrun --root <home> --take-over
   <the pod's file> --order <the host's own order>`. Do this after a failed or unknown run too. It
   writes the record, which goes on with step 2 above. Answers to checks of class `model` are given
   here, with `--answers <file>`, and not to the order or the pod. Keep the order and the `.taken` file beside
   it until the record is committed.

An order serves one run. Never edit an order or the pod's file, and never write one by hand. A check that
reads another repository beside this one cannot run in a pod and is held.

`statusgen decisions` shows where each brief stands, what holds it, and whose turn it is. A brief
with an open hold cannot pass `implemented`: report the reason of the hold and do not try again.
The answer can tell of a repository that readers of this one may not know of. In a public issue or pull
request, name only what the brief itself names.
