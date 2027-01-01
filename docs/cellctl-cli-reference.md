# `cellctl` command reference

<!-- GENERATED from the command tree by TestCLIReferenceDoc; do not edit by hand. -->

Lifecycle commands take the cell as their first argument. Local `compat-prepare` takes `--cell`. The shape is
`cellctl [--cells-root <abs>] <verb> <positionals...> [flags]`: the registry selector is the
separated `--cells-root <abs>`, and only as the first word. Single-dash spellings of long flags
(`-apply`) are accepted by `scratch` only. Help (`-h`, `--help`, `help <command>`) and version
(`--version`, `version`) read no cell and no credential file, and read the roster only when the
line carries a relative `--cells-root`, which every line refuses after the roster echo. The
one exception is a help flag after a `scratch` action (`scratch <cell> sweep -h`), which loads
the cell and its scratch policy first, as it did. How this differs from the pre-Cobra surface
is in [cellctl-cli-compat.md](cellctl-cli-compat.md).

## `cellctl attach <cell> <role>`

attach to an existing compatibility agent; never start or stop one

```
  (no flags)
```

## `cellctl cache <cell> status|clean|wipe|recover`

report or clean a cell's managed Go caches

```
  --confirm-stopped                   recover only: confirm every cache consumer has stopped
```

## `cellctl cadence <cell> status|stop|resume|recover [role]`

inspect or control a house cell's role cadence

```
  --confirm-stopped                   recover only: confirm the prior harness and all its children have stopped
```

## `cellctl check <cell> [CLAUDE_CONFIG_DIR]`

audit the preconditions of a cell

```
  (no flags)
```

## `cellctl comms <cell> init|check|run|recover`

initialize, check, run or recover a cell's interim comms service

```
  --confirm-stopped                   recover only: confirm the prior gateway, drain and every owned child have stopped
  --effort                   string   reader reasoning effort
  --model                    string   reader model or configured tier (default Codex fast tier)
  --reader-cmd               string   optional external contained ACP reader as JSON argv
  --reader-contained                  attest that an external ACP reader has enforced containment
  --reader-pin               string   external reader version pin
  --repin-reader                      init only: pin an existing native reader to the Codex now on PATH; keeps every other setting
  --repo                     string   quarantine issue destination owner/repo
```

## `cellctl compat-prepare`

plan or prepare a cold Claude desk volume locally

```
  --agent                    string   preinstalled executable path
  --agent-version            string   exact installed Claude package version
  --cell                     string   approved cell name
  --instructions             string   approved instructions path; default is the image-baked role skill
  --model                    string   explicit approved versioned Claude model ID
  --prepare                           explicitly create cold descriptor/history; default is read-only plan
  --readback                          read validated unused preparation bindings without changing them
  --role                     string   desk role
  --version-manifest         string   installed Claude package manifest path
  --work                     string   absolute retained work directory
  --workdir                  string   preinstalled work checkout path
```

## `cellctl cycle <cell> [role...]`

drain each role window, sync its plugin placement to the pin, check it, restart it, confirm a heartbeat

```
  --all-at-once                       drain every targeted role together instead of one at a time
  --drain-timeout            duration how long each drain may wait, handoff records included (a role still busy then keeps running)
  --force-after-timeout               on a drain timeout, plan the stop with every held claim abandoned (interactive confirm only)
  --handoff-wait             duration how long an idle desk has to write its own handoff record, inside --drain-timeout
  --heartbeat-wait           duration how long to wait for a heartbeat newer than the restart
  --json                              print the cell-op-v1 document and nothing else on stdout
```

## `cellctl defaults init|print`

print or create the machine-wide cell defaults file

```
  (no flags)
```

## `cellctl desk <cell> <role> [CLAUDE_CONFIG_DIR]`

boot one role window

```
  --cadence                  string   role cadence: a duration, or off
  --cockpit                  string   cockpit surface (auto|tmux|herdr|orca)
  --end-stale-lock-holder             end a proven-stale holder of this role's lease (SIGTERM, bounded wait, re-check)
  --harness                  string   harness for this run (claude|codex|cursor)
  --kind                     string   cell kind for this run (k8s|house|container|scrubbed|peer)
  --model                    string   model for THIS run only, passed through verbatim to the harness
  --provider                 string   provider for this run (kimi|glm, or a name with CELL_PROVIDER_<NAME>_BASE_URL/_TOKEN_ENV in cell.env)
  --set                               persist every override given into cell.env
  --tick-budget              string   per-pass tick budget (a duration)
```

## `cellctl deskd <cell>`

stand the cell's persistent deskd

```
  (no flags)
```

## `cellctl down <cell> [role...]`

tear a cell's session down, or stop only the named roles

```
  --cockpit                  string   cockpit surface (auto|tmux|herdr|orca)
  --keep-deskd                        leave the cell's deskd running
  --only-desks                        leave the other tabs and terminals that are open beside the desks (herdr, orca)
```

## `cellctl drain <cell> [role...]`

pause, wait for in-flight work to finish, hand off, then stop each targeted role

```
  --apply                    string   apply a stored plan of this verb on this terminal
  --handoff-wait             duration how long an idle desk has to write its own handoff record, inside --timeout
  --json                              print the cell-op-v1 document and nothing else on stdout
  --now                               do not wait for idle: plan the stop, listing every abandoned claim (interactive confirm only)
  --plan                              write a cell-op plan for this transition and change nothing else (works anywhere)
  --timeout                  duration how long the whole wait may take, handoff records included (a role still busy then stays up)
```

## `cellctl gc <cell> [--role <role>] [--plan [--json] | --run | --apply <plan-id>]`

reclaim a cell's disk: scratch, Go cache, worktrees (dry run by default; --run applies)

```
  --apply                    string   apply the stored plan with this id, on this terminal, after the typed confirm
  --json                              print the plan or the result as cell-op-v1 JSON
  --plan                              write a plan and change nothing else; works off a terminal
  --role                     string   the desk role this report is for (deskwt runs as that loop)
  --run                               plan and apply on this terminal after the typed confirm
```

## `cellctl hotfix install|status|clear`

install, inspect or clear a local desk-tools hotfix (install and clear need sudo)

```
  (no flags)
```

## `cellctl ls`

list the cells under the registry

```
  (no flags)
```

## `cellctl models reset <cell> [--model-ttl <Nd|duration>]`

lower a cell's aged default model pins to the mid tier

```
  --model-ttl                string   TTL override for this run (Nd, e.g. 7d)
```

## `cellctl new <cell>`

scaffold a cell

```
  --cells-yaml               string   this cell's slice of cells.yaml
  --container-config         string   absolute JSON file for the native container runtime
  --deskd-app-id-var         string   github: apps.env variable holding the App id
  --deskd-app-pem            string   github: the deskd App PEM
  --forge                    string   github|gitlab
  --gitlab-api-base          string   gitlab: API base URL
  --gitlab-token-store       string   gitlab: role token store directory
  --group                    string   gitlab: group
  --kind                     string   k8s|house|container|scrubbed
  --labels-token-file        string   house: FILE holding an operator credential that can write labels; ensures the label set on every --roots repo
  --launcher                 string   absolute operator-owned container launcher
  --orgs                     string   github: comma-separated orgs
  --port                     string   house: deskd port
  --repo                     string   checkout path (or repo id for a container cell)
  --repo-slug                string   scrubbed: <owner>/<repo>
  --roles                    string   space-separated roles
  --roots                    string   the DESK_ROOTS map: '<owner>/<repo>=<abs path>,...'
```

## `cellctl pause <cell> [role...]`

stop new work in the cell (or the named roles) from each loop's next iteration boundary

```
  --apply                    string   apply a stored plan of this verb on this terminal
  --json                              print the cell-op-v1 document and nothing else on stdout
  --plan                              write a cell-op plan for this transition and change nothing else (works anywhere)
```

## `cellctl providers init`

create the shared providers.json

```
  (no flags)
```

## `cellctl reset <cell> [--hard]`

stop and reset a cell; hard also refreshes configured repositories

```
  --hard                              discard messages, all linked worktrees and local branches; refresh every CELL_ROOTS repository
```

## `cellctl resume <cell>`

lift the stops pause set, and no other

```
  --apply                    string   apply a stored plan of this verb on this terminal
  --foreign                  string   lift this one stop flag that pause did not set (plan + interactive confirm)
  --json                              print the cell-op-v1 document and nothing else on stdout
  --plan                              write a cell-op plan for this transition and change nothing else (works anywhere)
```

## `cellctl scratch <cell> run|ack|sweep|inventory [flags] [-- command [args]]`

managed task scratch and evidence handoff

```
  --apply                             apply cleanup; default is dry-run
  --ask-servers                       sweep: ask each kept clone's own server, read-only, which commits it has; nothing else uses the network
  --id                       string   owned task id
  --input                    stringArray explicit extra source-relative file needed by this task; repeatable
  --max-age                  duration diagnostic retention age (default from the cell's scratch policy)
  --max-bytes                int      retained diagnostic byte budget (default from the cell's scratch policy)
  --path                     string   legacy root for read-only inventory
  --receipt                  string   canonical evidence destination, after verified handoff
  --resumable                         retain for resumption (inactive task only)
  --revision                 string   source revision
  --session                  string   session identity
  --snapshot                          materialize all tracked files, never working-directory copies
  --snapshot-bytes           int      snapshot plus declared input byte limit
  --source                   string   source Git checkout (required for run)
  --task                     string   task identity
```

## `cellctl set <cell> KEY=VALUE... | <cell> <role> --model <m> | <cell> [flags]`

persist a change into a cell's cell.env

```
  --cockpit                  string   CELL_COCKPIT (auto|tmux|herdr|orca)
  --default                           record the model pin(s) as a resettable default (the cheap-default reset may lower it once it ages past the TTL)
  --force                             write a KEY that is not a known cell.env key
  --harness                  string   harness (claude|codex|cursor)
  --kind                     string   CELL_KIND (k8s|house|container|scrubbed|peer)
  --model                    string   model pin (needs a role)
  --provider                 string   CELL_PROVIDER
```

## `cellctl show <cell>`

print the effective per-run choices of a cell

```
  --cockpit                  string   cockpit surface (auto|tmux|herdr|orca)
  --harness                  string   harness (claude|codex|cursor)
  --kind                     string   cell kind (k8s|house|container|scrubbed|peer)
  --model                    string   model
  --provider                 string   provider
```

## `cellctl smoke <cell>`

one-shot readiness probe of a scrubbed cell

```
  --harness                  string   harness to probe (claude|codex)
  --model                    string   model to probe with
```

## `cellctl status <cell>`

report a cell's session state

```
  (no flags)
```

## `cellctl up <cell> [CLAUDE_CONFIG_DIR]`

converge the cell: open a window for every role that is not already up

```
  --apply                    string   apply a stored reconcile plan on this terminal, then launch the targeted roles
  --automate                 string   orca only: schedule one automation per role (a 5-field cron string or a preset)
  --cadence                  string   role cadence: a duration, or off
  --cockpit                  string   cockpit surface (auto|tmux|herdr|orca)
  --dry-run                           print each role's disposition, the cockpit and the per-role commands; change and launch nothing (as DRY_RUN=1)
  --harness                  string   harness for this run (claude|codex|cursor)
  --json                              print the result as cell-op-v1 JSON, one entry per role, and nothing else on stdout
  --kind                     string   cell kind for this run (k8s|house|container|scrubbed|peer)
  --lease-wait               duration how long to wait for each launched role to take its lease and pass the scratch sweep, or on a k8s cell for its desk process to start
  --model                    string   model for THIS run only, passed through verbatim to the harness
  --no-attach                         do not attach to the session after opening it
  --no-the-desk                       do not open the the-desk window
  --plan                              write one plan that reconciles every stale targeted role (and stale comms state) and change nothing else
  --provider                 string   provider for this run (kimi|glm, or a name with CELL_PROVIDER_<NAME>_BASE_URL/_TOKEN_ENV in cell.env)
  --role                     stringArray converge only this role; repeatable
  --set                               persist every override given into cell.env
  --tick-budget              string   per-pass tick budget (a duration)
  --with-the-desk                     open the the-desk window (the default; accepted for compatibility)
```

## `cellctl upgrade [cell]`

upgrade a cell to the newest release, with one command

```
  --back                              go back to the version before the last upgrade
  --json                              with --plan: print the report as cell-op-v1 JSON
  --plan                              only say what would be done; changes nothing and works off a terminal
```

## `cellctl version`

print the release tag this copy ships at

```
  (no flags)
```

## Global flag

```
  --cells-root               string   absolute path of the cell registry to use for this run (overrides CELLS_ROOT)
  --perf-agent-id            string   optional local performance context (never operational authority)
  --perf-loop-role           string   optional local performance context (never operational authority)
  --perf-parent-agent-id     string   optional local performance context (never operational authority)
  --perf-parent-invocation-id string   optional local performance context (never operational authority)
  --perf-profile             string   optional local performance context (never operational authority)
  --perf-role                string   optional local performance context (never operational authority)
  --perf-session-id          string   optional local performance context (never operational authority)
  --perf-work                stringArray local performance work reference (bounded JSON object; repeats replace inherited work)
```

## Internal entrypoints

These verbs are invoked by cellctl's own generated command lines and hooks. They take their
argv verbatim (no flag parsing by the command layer) and are not part of the operator surface.

- `cache-run`
- `comms-reader`
- `container-run`
- `model-policy`
- `scrubbed-run`
