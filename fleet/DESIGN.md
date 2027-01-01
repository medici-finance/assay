# fleet: design and internal contracts

One Go binary (`fleet`), one PostgreSQL database. It takes briefs, gives each job an isolated worker pod, reviews and checks
the result on the exact commit that will land, lands it once, and records everything in the database.

## Processes

| Command | Runs as | Holds | Runs untrusted code |
|---|---|---|---|
| `fleet controller` | Deployment `fleet-controller`, 2 replicas (one leads, one stands by), namespace `fleet` | database DSN, forge key, model key, attempt-token secret; with a pool of Codex logins the way to OpenBao | no |
| `fleet worker` | bare Pod per attempt, namespace `fleet-work`, no service-account token | its own attempt token; with a subscription or a pool of Codex logins also a login, except for checks | yes |
| `fleet stop / resume / status / submit / approve / sendback / release / cancel / import` | operator command line, over the controller's HTTP API (`stop` can also write the database directly) | operator token | no |
| `fleet-fakes` | test only: fake GitHub or GitLab and fake model | nothing real | no |

Workers never hold a forge key or a model key (but see "With a subscription" and "With a pool of Codex logins"). They reach only the controller (NetworkPolicy), which serves read-only git, a
metered model proxy, and the attempt API. Each request carries the attempt token. The controller refuses it once the attempt
is not the job's current one or the stop is on.

Inside a worker pod, code under test is kept from the token and from later checks:

* `fleet worker` is PID 1, without capabilities and closed to ptrace and `/proc` reads; it refuses to start otherwise
  (`FLEET_WORKER_ALLOW_UNSAFE=1` is for tests). No init or shell may be put in front of it. The root file system is read-only.
* Every check gets a new checkout with all history and `origin/main`, made from the fetched pack (held only as an open file of the
  worker, and hashed again each time), and its own HOME, TMPDIR and GOCACHE. Everything the last one could write is deleted and every process killed first, and so is what
  the worker's user has in System V shared memory, semaphores and message queues and in POSIX message queues (those only where `/dev/mqueue` is mounted, as container runtimes do). A
  check therefore cannot use a file that an earlier one built.
* An outside agent (`FLEET_AGENT_CMD`) gets `model_token`, which is good for model calls only, never the attempt token.

### With a subscription

`MODEL_LOGIN=subscription` replaces the model key by the login of one person's Claude subscription. Anthropic lets that login work in Claude Code
only, and for that person's own work. So the fleet does not use it itself and puts nothing between: build and review workers run Claude Code as it is
shipped (`internal/worker/claude.go`), and its connection goes, encrypted from end to end, through a tunnel of the controller
(`internal/server/tunnel.go`). What this changes:

* **The login is in the worker.** The code that a build or a review runs there works as the same user and can read it. A check never gets it,
  because checks run code that nobody has read yet, and need no model. Work that contains the login as it is written is not sent on. A job that means
  harm could still send it, or your code, to an account of its own at Anthropic, as that is the one address that is open.
* **The verdict of a review comes from Claude Code, and what the review runs works as the same user.** Nothing in the pod keeps the two apart. So the text of a
  review is only as good as the code under review lets it be. The same holds for Codex and for an outside agent (`FLEET_AGENT_CMD`), and a fresh home for each run would not change it. With the fleet's own agent (a model key) the answers of the
  model come to the worker itself, which that code cannot reach; it can then only mislead the model by what it prints. The checks run elsewhere, without a login, and do not depend on a review.
* The tunnel leads to `api.anthropic.com:443` and nowhere else. It opens for a live build or review only, and is cut within about 2 seconds of a
  stop or the end of the attempt. The network policy stays as it is.
* **The daily budget holds less exactly.** Each run may use what is left of the day, and Claude Code stops itself there. It counts at list prices, which
  the subscription does not bill. Workers side by side each see the same rest, and a run that is killed reports nothing.
* When the plan's own limit is reached, the worker waits and looks again every five minutes, and the board says so. If that lasts longer than
  the job's time limit, the worker is replaced, which counts as a lost one.

### With a pool of Codex logins

`MODEL_LOGIN=codex` lets builds and reviews run the Codex CLI as OpenAI ships it (`internal/worker/codex.go`), each with a login out of a pool that the owner keeps in
OpenBao. A login is one `auth.json` of Codex. Codex renews a ChatGPT login by itself, and each renewal ends the one before. So a login may be in one place only, and
the newest one must never be lost. `internal/control/logins.go` keeps to that:

* **One login, one worker.** The table `logins` says which attempt holds which login; the hold is taken in the same transaction that makes the attempt. Then the secret in
  OpenBao is marked (`reserved_by`) by compare-and-swap, and only then the pod is made. A login that somebody else has marked is left alone. The database never holds a login, only its name, kind and state.
* **A login comes back only when the pod is gone.** Not when the attempt is over, for the worker could still renew it. The next worker always gets what OpenBao has then.
  A save that is on its way comes first, also one in the other controller. It goes on when the worker has hung up or its controller is told to end; that is why a controller may take 45 s to end.
* **One login has one name.** The table keeps one-way fingerprints of every refresh token or key that a login has had (a part of its SHA-256, by which it can be known again and not found out). A
  second name of the same login is refused, when it is found, when it is added and again when it is reserved. A copy that was renewed outside the fleet cannot be known: Codex gives no other sign.
* **Every login that is free or rests is read again every 30 s**, so a mark that somebody else has set shows before a job tries it.
* **Marks are respected.** No step takes away the mark of another fleet, or of a later attempt of this one; that may be a controller that no longer leads and does not know it yet. The owner's commands do not either:
  `fleet codex release` is the one way, and not even that while a worker of this fleet has the login.
* **A save is checked.** The code in a worker can send what it likes as a renewed login. The JSON must read the same everywhere (no name twice, none in other letters), all tokens must look like tokens, and the
  access token, the ID token and `account_id` must name the account and user that the login had. Nobody but OpenAI can check their signatures. **What stays undetectable:** a foreign or invented *refresh token*
  beside the right other two, as it says nothing about whose it is, unless it is one of the pool. The login is then dead or somebody else's at the next renewal. Only what has passed these checks is hidden from logs and the board.
* **One bad secret is its own trouble.** What is no login, was deleted in OpenBao or has a name that is not allowed is shown as such, and the others go on.
* **A renewal is saved at once.** The worker looks at `auth.json` every 50 ms and sends a new one to the controller, which answers when OpenBao has it. A result waits for that. If the worker is
  killed in between, the login is lost, and is shown as such once OpenAI refuses it. One save of an attempt runs and one waits; more are told to come again, and no step of the pool waits for a login that is being saved.
* **A renewal outlives its worker.** If OpenBao is away, the controller that got the renewed login has the only copy. It keeps the text in memory and goes on storing it, through a stop and after the attempt, for as long as it lives; one that
  is told to end uses its grace period. The table has only a flag (`unsaved`), under which nobody gets the login and the board says *Waiting for OpenBao*. That controller renews the flag every 5 s. After 2 minutes of silence it has died:
  then the leader looks whether OpenBao has the renewal after all, and if not, the login needs a new one.
* **What cannot be kept is told.** If Codex renews a login into something that the fleet does not know, the login before is dead all the same. The worker says why (never the text), ends the run, and the login needs a new one.
* Every step can be repeated, so a controller that dies in the middle leaves nothing that the next one cannot finish. After a database was restored, a login that is marked for an attempt it does not know stays reserved until the owner releases it.
* **OpenBao is away:** no build or review starts, workers that run go on, and a stop does not wait for it. If it never comes back, `fleet codex release --force NAME` takes a login off an attempt that is over and whose
  pod is gone. Nobody uses that login before OpenBao has answered.
* A login that OpenAI refuses is set aside until the owner brings a new one. One at its limit rests until the time that Codex names, else an hour. One that is turned away for something that need not be its fault (the region,
  the model, a block on the way) rests a quarter of an hour. The job goes on with another login, and none of this counts as a failure of the job. When two logins in a row are turned away for the same reason, or three are
  refused in the same words, with different jobs and none that worked in between, it is not the logins: none is given out, the board says why, and every quarter of an hour one is tried.
* **One job proves nothing.** What a worker says of its login cannot be checked. A job whose login had trouble goes behind the others, and after the third time it is held for the owner, unless a second job
  has met the same with another login: then it counts for neither. So a job that runs alone while OpenAI is down is held too, and the reason says so.
  Codex says all this only in words (`loginProblem`), so a new version of Codex has to pass the tests with `FLEET_TEST_CODEX` first.
* **The login is in the worker**, in memory only. Code that a build or a review runs there can read it, and could send it, or your code, through the tunnel. The tunnel leads to `chatgpt.com:443` and
  `auth.openai.com:443` for a ChatGPT login, to `api.openai.com:443` for an API key, and is cut as with a subscription. Work that contains the login as it is written is not sent on. A check never gets a login.
* **On its way to the worker the login is not encrypted.** Workers speak plain HTTP with the controller inside the cluster, with a subscription too. Whoever can listen on the cluster's network can read it.
* A ChatGPT login is used only while the forge says that the repository is private. GitHub's "internal" is not private. `CODEX_PUBLIC_REPO=on` is the owner's decision to use it anyway; the board says so.
* **Every run of Codex starts in a fresh home** with `auth.json` and nothing else. Codex reads instructions (`AGENTS.override.md`, `AGENTS.md`), variables (`.env`), settings (`*.toml`), rules, hooks, skills, prompts, memories and
  plugins from its home, and every command it runs can write there. A run in which such a file, `~/.agents` or another login turns up does not count and ends the attempt. A review has a pod of its own, so no build was ever there.
  **What stays possible:** a command works as the same user as Codex. It can write such a file and take it away within the 50 ms between two looks, read the login, or change Codex itself while it runs. So the text of a
  review is only as good as the code under review lets it be, as with any agent that runs that code; the checks run elsewhere and without a login.
* While attempts have logins of the pool, a controller without `MODEL_LOGIN=codex` does not start: it could neither save nor give back.
* No price of a model of OpenAI is built in. With one from the owner the daily budget holds, though a run that has begun is not cut off by it. Without one, the number of builds and reviews that start in a day is limited, and the board says so.

A secret can still turn up in the output of a command or in an answer of the forge. `internal/redact` takes it out: it knows the shapes of
all tokens and keys the fleet handles, and by their value those of its own process. It runs at every way out, and always before a text is
cut, because half a token looks like nothing:

* In a worker, what goes to the model, into an error or into evidence is cut only by the functions in `internal/worker/redact.go`, and a
  result is sent only through `sealed` there. If an output was too long to keep whole, the word at the start of what was kept is dropped.
* In the controller, `clean` does it for what a worker or the forge said, `store.Log` and `store.Move` for the history and the reasons.
  Refusals of the HTTP server and the log go through it too.

What a job commits is not changed: a secret in a file of the repository lands as it is written.

Every route is one line of the table in `internal/server/server.go`, which names whose token opens it: the attempt's, the model token,
the owner's, or no token. `Handler` is the only place that registers a route or looks at a token. A route that names nobody is closed, and a
test fails for a route that is not in its list. Adding one: a line there and a line in `routes_test.go`.

## Job states

    queued -> building -> publishing -> reviewing -> ready -> landing -> done
       ^__________|___________|____________|__________|   (feedback attached; counts a try)
    held (needs the owner; `reason`), failed (tries used up), cancelled

* `queued`: eligible when every dependency is done, a slot is free, and the stop is off.
* `building`: one `build` attempt. Result: a git bundle with one commit range on the attempt's base. A try that was sent back starts on today's main with the change of the last try already in its working tree; if it no longer fits there,
  the tree is left clean and the builder is told which commit to read. A build that comes to nothing keeps what was said before it in the feedback.
* `publishing`: branch push and pull request are outbox effects.
* `reviewing`: one `review` attempt, a different pod and role from the build, bound to the head commit. Verdict approve/reject.
  It rejects for what the brief asks and the change does not do right, for what the change breaks or makes less secure, and for a check that passes by something else than the work.
  Whatever else it sees goes into its notes: they are a row of the evidence (`notes`) and part of what the owner reads before approving. They never block, and the builder does not get them.
  A review is told what the last ones of this job sent back (at most 12000 characters, the oldest go first), so that it sees to that first and does not go deeper each time: what is new in code
  that did not change since then blocks only if it is serious. With it come the commit of the last one, if this controller has it, and the builder's answer, marked as the claim of the one who is judged.
* `ready`: first the checks that the forge itself requires must have passed (`internal/control/required.go`); until then the job is not in the line. Then in the merge train. The controller makes a candidate commit: merge of current main (or the previous candidate) and the
  head. One `check` attempt runs the frozen checks on that candidate, with no model access.
* `landing`: the `land` effect moves main from the candidate's parent to the candidate (compare and swap).
* A `gate: human` job, or any job when `merge_mode=approve`, waits in `ready` until the owner approves that exact head.
* The owner can also send the work back, with a comment: `fleet sendback JOB HEAD TEXT`, or "Send back" on the job's page of the board. It is possible for a `ready` or `held` job that is not on main yet, and only
  for exactly that head. For a repair, repairs must be on. The approval and the candidates end, writes that this commit still waits for are dropped, the job has all its tries again, and it goes to `queued`.
  The next build carries on from that commit. The owner's latest request stays in the feedback alongside later review findings. Each request stays in the history (event `sent-back`, at most 1900 characters).
  Reviews treat the owner's requests as part of the brief. The 12000-character review history keeps them ahead of review findings and drops the oldest requests first if the requests alone exceed the limit.

## Rules that must always hold (each has a test)

1. A job has at most one live attempt (partial unique index).
2. Results are accepted only from the live attempt, in the same transaction that ends it. The commit of a build must have the author, committer and message that the worker writes.
3. Every forge write is a row in `effects`, unique by key, written in the same transaction as the state change that wants it.
   Before running one, the executor looks at the forge to see whether it already happened. After an unknown outcome it looks again.
4. A candidate's parent never contains another candidate of the same job. With compare-and-swap on main, a job can therefore land
   at most once, even with two controllers alive.
5. The checks that gate a merge come from the brief as it was on main when the job was queued, never from the branch. A branch that
   touches its own brief, the check definitions, a protected path, or a file that its brief does not name in `files:` is held for the
   owner. Protected in any directory, also if the brief names them, are the files that can switch a check off: `.gitattributes`, `.gitignore`
   and the settings of test runners and linters (`switches` in `internal/brief/protected.go`). A check that ran no test at all is no pass, and neither is one without an answer. A check that no worker can run, or of which a
   part is only for a person, never lands by itself.
   When all checks pass, the same worker asks three things more. A bad answer holds the job for the owner with the reason, even if this
   commit was approved before.
   * *Without the change* at least one check must fail, or have no answer because what it runs or looks at is not there yet. A program that is
     missing, a run out of time, too much output and an exit that means "could not look" do not count.
   * *With wrong results* at least one check must notice ("What the checks notice" below). If none does for a changed program file, the owner
     is told the file and the checks. The same if it could not be found out: no proof is not taken for one.
   * *With the old scripts, tests, build files and lists* all must pass (`brief.Judges`). A list of what a check ignores, knows or expects
     goes by its name (`lists`). If a check noticed wrong results, it measures, and less is asked: new files stay, a changed file that the
     brief names and that is itself such work stays, and a named old test raises the question only when it finds a wrong value, not when it
     lacks the new case or no longer fits the new names. An edit of an old test or helper that the brief does not name always asks.
   The owner also looks at a new symbolic link; when all checks only compare files that the change wrote (`brief.OwnFiles`); when `./...` no longer
   means a package that it meant before, which go is asked wherever a `go.mod` or `go.work` that the change touches counts, or when go cannot say
   that (`edits.go`); when the program asks whether it is being tested, a new remark switches a check off, or new tests
   are run by no check (`hidden.go`), or when a changed program file is over 1 MB or cannot be read, so that nobody looked for these; when a failing test counts as passed because it is marked as still to do; and when a command that is
   meant to refuse crashed.
   What none of this sees is left to the review, whose instructions name it, and to the owner for as long as `merge_mode` is `approve`: an
   answer written into the program for the tested case, a wrong expectation in a new test, a check that is right only today or only sometimes, a program
   that prints its own verdict, a new validator that looks in the wrong place, a pattern that also takes the bad answer, and data or limits
   that the brief names and a check reads. If the owner approves the job, the worker also names every check that passes without the change
   and what it could not measure (`jobs.idle`): it is in the job's history, in what the owner reads when asked again, and in the review
   of a later commit. The first approval and the first review come before any check has run, so there it is not known yet. Each answer is asked about
   once for a commit, and one that differs only in its numbers is the same (`jobs.looked`).
6. Only the exact candidate commit that passed is landed. If main moved, a new candidate is made and checked.
7. Stop is one database row. It blocks new pods, model calls, uploads and forge writes at once, and all worker pods are deleted. No worker
   outlives it by 15 seconds, whatever is dead or frozen ("How long a stop takes"). After the stop no forge write gets permission.
   One that had it is cancelled as soon as its controller hears of the stop, within milliseconds as a rule and otherwise at its next look
   half a second later; what the forge has received by then it may still apply. A frozen controller hears of nothing until it wakes. Then it
   sends nothing on a permission older than five seconds (`internal/control/permit.go`): the age is looked at when the request or the
   `git push` is started, so only a freeze within that very moment gets through.
8. Worker loss (crash, eviction, node restart, stop) never uses up a try. Only a wrong result does. A worker that no controller answered
   has done nothing and is not even a loss: its attempt gets a new pod, each after twice the time of the one before, until `START_LIMIT_SECONDS`.
   A bundle that could not be taken in for a full disk, a timeout or a mirror without its base is no wrong result either: the worker sends it again.
9. No build starts without the claim that the old tools use too (`refs/dispatch/<repo>--<stream>--<NN>`, `internal/control/claims.go`).
   Only a claim that names this job is ever changed. It is renewed hourly during a build, because the old tool takes over a claim
   after two hours; a build whose claim could not be renewed is ended. Claims are effects, so rules 3, 7 and the cap hold for them.
10. The hourly write cap is counted in the database, across everything. How many forge writes run at once (`FORGE_PARALLEL`) is counted by each controller:
    while a new one takes over from one that still has writes under way, there can be twice as many for a moment.
11. Approvals are written only by the reviewer account, which may not be the account that lands code. If it is not set up, nothing is
    written in its name, and each job waits for a person, who can let it land without. The fleet asks the forge every hour whose keys it has: a wrong or dead one is shown on the board. Nothing is written into the briefs and their records.
12. Nothing lands before every check that the forge requires on `main` has passed on the head of the pull request. It is read before the job joins the line and again right before the push; what cannot be read has not passed. Of several runs of one check the newest counts, and beside it the newest of each other workflow that has a job of that name.

## What may land without a person

That is for the operator of each installation to say, and an installation works for one repository. `install.sh` asks, and so does the board until
somebody has answered; `control.merge_by` and `merge_at` say who did and when, and each answer is an event. Nobody else answers it: not the fleet, not a
brief and not a file in the repository. Until then nothing merges without a person. A later answer counts at once for every job that has not merged.

With `merge_mode=approve`, the default, nothing. With `merge_mode=auto` a low-risk change may. It is one if all of this holds; what is not known counts
as "no":

* The brief has `gate: model`, all four of its risk answers are "no", a worker can run every check that it has, and no file that it names is on
  a risk path, or a folder with one in it: `riskpath.Base`, `risk_path_triggers` in `topology.yaml` and the roster's own (`Board.job`). Any
  name may be that of a folder. If `topology.yaml` cannot be read, nothing is low risk.
* The change stays inside the files that the brief names, whatever kind of file it is, and off all of these risk paths, as they are
  where the work began and on `main` when it is done (`brief.NotLow`). It touches no
  protected path (`brief.CheckPaths`) and makes no links. It leaves alone what says how work is done or judged: `topology.yaml`, `CLAUDE.md`,
  `AGENTS.md`, `go.work` and their like.
* The brief has not changed on `main` since work started. With `intake=off` nobody looks at that, as nobody looks for new briefs.
* The checks noticed wrong results, and nothing else in the next section was found that the owner has to look at.
* The reviewer approved exactly this commit, that approval is posted, and all checks passed on the candidate that lands.

Anything else waits for a person, who sees why. A person who releases a job that was held for its files has looked at them: it goes on, and waits for
a person once more before it lands. If it is built again and has the same files with the same content, for the same reason, it is not held a second
time; the hold names what is new or different. That is only for fixtures and files that the brief does not name; anything that can act or loosen a
check before the merge is asked about each time (`brief.OnceIsEnough`). If the list leaves out a file, the reason exceeds 2000 characters,
or redaction changes the reason, the owner is asked again on the next build.

When the reviewer's account is taken away, a job whose approval was not posted yet waits for a person. It stays with that person, and keeps the
sentence about it, also when the account comes back.

## What the checks notice

Rules that recognise a bad check by its text always lose to the next way of writing one. So the worker measures (`internal/worker/plant.go`,
`plan.go` and `plant/`): it makes the program code of the change wrong, runs the checks that passed again, and sees whether one fails.

* **What is planted** is a wrong value of the same type, made from the right one while the program runs: a number, a text, the parts of a
  list or an object, no error instead of an error, what is printed or written. Not a crash, as a test that only calls the code would notice that. A
  function that gives nothing back does nothing. A program that refuses with its exit takes everything. A
  shell script prints other letters and, if it says nothing, does nothing at all; an SQL
  view is empty, and a new table or column has another name. Lists are also emptied, as a loop over what is there never notices that. The
  owner looks when that is not noticed, or when a yes-or-no function never gave but one of its answers.
* **Where:** in the functions and statements that were not there before, wherever they stood, so a move, a comment or a deletion plants nothing.
  Not in tests. If the change has only tests, in the code that they import: they must notice something there.
* **What counts as noticed:** the check fails, twice if it is quick (a comparison that nobody waits for fails only now and then), and it
  passes with the same text in the file and right values. So a check of the text, such as a formatter or `grep`, has noticed nothing, and
  neither has a file that cannot be built. A check that was killed, hangs or gives no answer has not noticed anything, and neither has one
  in which the changed code itself broke off. A test that breaks off, or aborts as an assertion in C does, has.
* **What runs at all:** the planted text leaves a mark beside the checkout when it is loaded and when a function of it runs. A file without
  a mark is one that no check runs, and the owner is told so in these words.
* **How far:** all files at once, then each alone, then each function alone, while there is time. A finding stands when the time ends.
  * Nobody notices all of a file, or it could not be found out: the owner looks.
  * Noticed with all files at once, and no time for each: the reviewer is told.
  * A function that nobody notices alone: the owner looks if the brief names it, else the reviewer is told.
  * A new script that fails when the rest of the work is taken away is itself a check, and nobody need check it. A source that is only
    built counts as one if its name says so and the check that builds it notices the others.
* **Languages:** Go, Python, JavaScript and TypeScript by their own parsers; shell, awk, SQL, Ruby, Perl, PHP, Lua, Rust, C, C++, Java and C# by the
  form of their lines. For another language, or a file in which nothing is found to plant, the whole file is replaced by junk: the
  owner looks in either case, except at a file that only holds types or imports and is read: that is told to the reviewer.
* **Time:** about as long as the checks and their run without the change took, so that the attempt takes three times its checks: after
  twice that time, or 90 seconds, nothing new is begun, and it ends after three times and at most 20 minutes. 12 functions of a file. All limits are constants
  at the top of `plant.go`.
* Every run has a fresh checkout like any other check, and the result holds nothing of it but these sentences, redacted.

## How long a stop takes

The most that can pass from the press to the end of the last worker process. The numbers are the constants in `internal/api/stop.go`, the
readiness probe and `board.js`; `internal/api/stop_test.go` adds them up and fails when a sum reaches 15 seconds.

| Case | At most | Made of |
|---|---|---|
| nothing dead | 1.6 s, and for a pod that was being started 6 s from the start of its process | another controller sees the row (0.5) and answers the heartbeats it holds back (0.1), kill (1) |
| both controllers killed | 13 s | lease (12), kill (1); less when a new controller is up before |
| leader frozen | 12.5 s | it gets no new connection (4, and 1 to spread), next press (1), a heartbeat that hangs on it (5), pause (0.5), kill (1) |
| both frozen | 13 s | lease (12), kill (1); the row can only be written with `fleet stop --db`, but the workers end without it |
| leader frozen in a transaction | 12.5 s | the database ends the transaction after 2 s, which is over before the frozen controller is taken out |
| database restarted | 14.6 s | it is back just before the lease ends (12), next press (1), then as with nothing dead (1.6). If it stays away: 13 s |

* A pod that was being started at the press is the last to go. The stop deletes it from the cluster at once, but Kubernetes still brings its
  process up, 0 to 2 s after the press, and as a rule no answer reaches it any more. It asks for 5 s and ends (`FirstContact`); nothing else has
  run in it. Measured on a cluster that made 14 to 20 pods at the press: of about 140 processes 7 were left after 1 s, all in such pods, and
  the last one was gone after 5.1 to 6.8 s.
* A worker counts its lease from the moment when it sent its last answered heartbeat, and begins to do so before it asks for its job. One
  that no controller has answered at all ends 5 s after its process started. So a pod that Kubernetes starts more than 9 s after the press,
  while both controllers are frozen, is there later than 15 s: for 6 s, with nothing in it but `fleet worker`, which asks and ends.
* `LEASE_SECONDS` may not be more than 12.
* The board and `fleet stop` press again every second on a new connection. The board gives each request up after 1.9 s, so that no more than
  two of them are under way and the browser's six connections never run out, and stops reading the state meanwhile. Any controller writes the stop
  itself and answers when it is written, not when the pods are gone.
* A frozen controller is found by `/livez`, which asks nothing of the database: three times no answer within a second takes it out of the
  Service, and the first answer brings it back. It is killed only after 20 s without any answer.
* Not counted: a machine so busy that it does not run a process for seconds, and a node that is cut off from the network, whose workers end
  by their lease like the others but cannot be seen to.

## Intake

With `intake=on` the controller reads the briefs whenever main moves, and every ten minutes, at most once a minute (`internal/control/intake.go`). It submits
briefs that can start and landed ones whose checks are owed; not one that an open pull request names in a `Brief:` line, or that
a branch is named after. A job that
no worker has had follows its brief: text, checks and gate are replaced, and it is cancelled when the brief is removed or parked, and
queued again when the brief comes back. After that the brief is frozen. A change is noted in the job's history, and ends an approval that was given before: the owner is asked again. What the
owner cancelled or released stays so, but a job that no worker has had and whose brief cannot be read is not released: the owner is told why. Files that look like briefs and are none, because they have no number or lie below the stream's own directory, are named in the note of the pass. Two files with one number hold that brief, also when one of them is in `done/` or in the archive, and so do briefs that wait for each other in a circle. The whole pass is one transaction; when main cannot be read, nothing changes and the board says why.

## What the fleet asks statusgen

The fleet has no rules of its own about briefs. It imports the packages of `statusgen` in this repository (`fleet/go.mod` names the
directories beside it) and asks them (`internal/brief/board.go`, `checks.go`, `internal/worker/check.go`):

| Question | Answer of |
|---|---|
| What are a brief's checks, files, gate and risk? | `tree.Load`, straight from a commit in the bare mirror |
| How far is it? | the state that `tree` computes from the records |
| May it start, and why not? | `gate.Reconcile` and `board.Build`, as in `statusgen queue` |
| Can a check be judged at all, and what does it need? | `runner.Validate`, `needs` |
| Does a result pass? | `runner.Judge`; `runner.ShellMissed` and `runner.RanNoTests` take a verdict away |

`tree.Load` also reads streams that are not converted, with a Verify table and a board in Markdown, so such a repository works too. There,
words of an Expect cell that no matcher covers are left to the owner.

The fleet adds only this:

* **Which checks a worker can run** (`brief.Cannot`). A worker is a pod with the repository and nothing else. It is given no check of class
  model, human, service or cluster, none with `waits`, `target`, `repos` or a special `env`, none that needs a login, a network, a home
  directory or a variable that nobody sets, and none that could not be judged. The job is built, but its gate is the owner's, who is told
  which checks to settle. A job with a check that `waits`, or with no check left to run, is held and not built.
* **Expectations that say nothing** (`internal/brief/vacuous.go`). A check is also the owner's if any result meets all that it states
  (`lines >= 0`, `stdout regex .*`), if no exit can meet it, or if it accepts exit 0 and a failing exit alike (`exit <= 1`, `exit >= 0`).
  Exit 0 that is only implied does not save it, a stated `exit == 0` does. `exit >= 1` stays: it says that the command must fail. `exit <= 1`
  stays for one plain call of grep, diff or cmp, where 1 is an answer, if something else says which answer is wanted.
* **No answer is no pass.** A check ends as pass, fail or no answer. No answer is what a missing program, a run out of time, a run without
  tests, an output too large to keep, or an exit that means "could not look" gives. A run in which every test was skipped, or
  is expected to fail, is one without tests, as far as its output says so (`internal/worker/answer.go`). Whether a run
  that says less than that has tested anything is measured ("What the checks notice"). `<= N` on output needs a line
  that is a number, not just one that ends in a digit. No answer is stored as such (`evidence.unknown`).
* **What it holds although statusgen would let it start:** a brief that is in progress under the old tools, one with an open pull request,
  one with a check that waits, and two more. `blocked-by:` with other words than `env`: statusgen acts on `env` alone, and what somebody
  wrote there in words is no permission. An open hold with `on-card: true`: statusgen lets the work start and has the question answered on the
  sign-off card, but the fleet makes no such card and takes its own landing for done, so the work and all that depends on it would land
  before anybody has ruled. `tools/agree/start.py` compares the two answers for every brief and prints each difference.
* **What cannot be read.** A brief is held alone if its file (bad YAML, no closed frontmatter, a key given twice, empty, no `schema:`, not UTF-8, a merge conflict, a link, a directory, a submodule),
  its name (`Brief-07-x.md`, `brief-7-x.md`) or one of its records cannot be read, or if two files have its number: neither is picked, and the board names the file and the reason. Nothing that depends on it starts, also when the fleet
  landed it before, because it may have been withdrawn since. Its job is cancelled while it waits and comes back when the file is repaired; it
  is never taken for withdrawn or finished, and keeps the text that was read last. If the board as a whole cannot be read, nothing changes:
  no such commit, no repository, no streams, a stream's README or a finding that cannot be read, a stream or its records that are a link or a submodule, a git that fails, a shallow clone.

The checks are frozen as statusgen reads them, typed expectations included, with the hash of their JSON (`jobs.checks_sha`). Reading the
whole of this repository takes about 15 seconds of one processor, so intake reads at most once a minute.

## Records of runs

The fleet writes no evidence, no record and no board state into the repository. On main a run counts only when `statusgen verifyrun` made
its record in a home that the desk tools admitted, under the verifier's account or a person's, and `deskevidence --run-record` landed it
under the same account. Nobody may write such a record by hand (`plugins/assay/references/records.md`), and the gate refuses one whose
account is not the one that brought it. A fleet worker is not such a run, and a record made to look like one would be a forgery. So:

* The fleet's own check runs stay in its database and decide only what the fleet does: whether a commit lands, and what may start next.
* After a landing, `statusgen` sees the brief as landed. The verify desk runs and records its checks, as for any other work.
* The fleet takes its own landing for done and lets dependent briefs start, also while main still says that the brief is not verified.
* The review is posted as an approval of the exact reviewed commit. A job lands only after it, on both forges: a merged request takes no
  approval on GitLab. If it is refused, or somebody else pushed to the branch, the owner is asked. While it waits, other jobs go on.
* If a check fails on work that was already on main, the job is held for the owner. With `fleet set repairs=on` it becomes its own repair,
  once: it is built again with the failure in hand and lands only if its original checks pass. If checks gave no answer, the job is held for the owner.

A way in for later: `statusgen verifyrun --order` fixes a run that a pod carries out with `--ordered`, and `--take-over` records its
answers. The fleet could offer the pod. The order and the record would still be made by the verifier.

## Attempt API (worker -> controller), `Authorization: Bearer <attempt token>`

* `GET  /attempt` -> `Spec` JSON (see `internal/api/types.go`)
* `POST /attempt/heartbeat` -> `{"stop":bool}`; the first call, before `GET /attempt`. With `?wait` answered after 2.5 s, or at once when a stop comes; any controller answers. 410 = no longer current: kill everything and exit.
* `POST /attempt/checkpoint` body = git bundle; saved so a replacement attempt resumes from it.
* `POST /attempt/result` multipart-free JSON `Result`; bundle is base64 (limit 64 MiB). 200 also for an identical repeat.
* `GET  /git/repo/...` read-only smart HTTP: `main` and `refs/fleet/attempt/<attempt>` (base, or candidate for checks), and for a build that was sent back `refs/fleet/earlier/<attempt>`
* `POST /attempt/usage` only with a subscription or a pool of Codex logins, and only from a live build or review: what one run used, at most 1000 USD and a billion tokens each way -> `{"usd":what is left of today}`. For Codex also whether its login was refused, is at its limit or was turned away.
* `POST /attempt/login?n=<number of the save>` only with a pool of Codex logins: a renewed `auth.json`. The number rises by one. 200 = OpenBao has it; 422 = it is not the login that was given out; 503 = try again, also when a later save is there already. With `?lost=1` the body is the reason why it cannot be kept.
* `POST /model/v1/messages` Anthropic Messages API, key added by the controller, usage recorded per job. Refused with a subscription or a pool of Codex logins.
* `CONNECT api.anthropic.com:443` only with a subscription, with the model token as proxy password. With a pool of Codex logins the hosts of the attempt's login instead. A TLS client that then names another server is cut off (`internal/server/hello.go`); one that names none passes.
* One attempt may have 4 heartbeats, 6 model calls, 6 other requests and 4 openings of a tunnel at a time (`internal/server/limits.go`), fewer than the database has connections. More wait up to 15 s and are then told to come again.

## What tests this

The rules above have tests in `internal/`, but no CI job runs them yet: `ci.yml` builds and vets the module, and the job with the tests and a
PostgreSQL waits in `ci/staged-workflows/fleet.yml` until a maintainer promotes it. Until then a change can break a rule with CI green.
