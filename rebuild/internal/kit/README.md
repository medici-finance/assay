# kit

What a desk command does around its own work. `forge` and `cred` import kit, never the reverse.

## A command

```go
func main() {
	kit.Main(kit.Command{Name: "deskfoo", Verbs: []string{"list", "add"}, Usage: usage, Run: run})
}
func run(args []string) error { ... return kit.Refusedf("refused: ...") }
```

`Main` does this, in this order, and exits with `ExitCodeOf(err)`:

1. `PerfRun` starts a measurement (recorded only with `ASSAY_TELEMETRY=1`; a record never fails the command).
2. `Startup`: tool class, roster echo on stderr, activation check. A refusal exits 6. `NoStartup` skips it, for tools
   that parse flags first and call `kit.Startup(os.Stderr)` themselves, or never.
3. With `Usage` set: `--version` alone on stdout, exit 0; no arguments, usage on stderr, exit 5; `-h`, `--help`,
   `help`, usage on stderr, exit 0.
4. `Guard`: kill switch, stop flags, run stop, heartbeat. Exit 3. `NoGuard` skips 4 to 6.
5. `NeedsLoop`: `RequireLoopIdentity`.
6. `WarnIfUnpinned`.
7. `Trace` takes `--trace` out of the arguments, then `Run`.
8. The error goes to stderr through `Report`, else `ReportError`. Return `kit.Exit(n)` when all has been said.

`Admit` may still refuse between 5 and 6. `RunMeasured` replaces `Run` when the command's own flags name the context of its
performance record. A command built on cobra uses `cli.Main(tool, tree)` or `cli.Single` for a tool without verbs, and calls
`kit.StartupGuarded()` or `kit.Startup` where the old one did.

A tool whose old `main` differs composes the same pieces itself. The old order is what counts, not this one.

## What to call for what

| Need | Call | File |
|---|---|---|
| Fail | `Refused(f)`, `RefusedWithCause`, `Unverifiable`, `RateLimitedAfter`, `Disabled`; test with `IsRefused`… | errors.go |
| Who is trusted | `TrustedAuthorID`, `TrustedHumanAuthor`, `IsBlessAuthorityIDStrict`, `Blessed`, `RequireRole`, `BoundRole` | trust.go |
| Which repos | `IsAllowedRepo`, `AllowedRepos`, `CIRequired`, `RepoVisibility`, `BoardScopeError`, `RepoShortLabel` | trust.go |
| The roster itself | `EffectiveConfig()`; a key is parsed in rosterparse.go, printed in echo.go | roster.go |
| Role and App identity | `RoleBotCommitIdentity`, `RoleGitLabCommitIdentity`, `AppID`, `InstallID`, `ResolveRunCredential` | trust.go, names.go |
| Before a forge write | `AllowWrite(tool, repo, pr)`, `AllowWriteRepoWide`, `AllowPRCreate`, `AllowPRBoundWrite` | meter.go |
| After it | `LogOutwardAct(Entry)`; for anything else `Log(Entry)` | audit.go |
| Read the audit log | `LoadEntries`, `TailLines`, `ReadMeters` | audit.go, meter.go |
| Hold a lock | `AcquireAuditLock`; for another file `AcquireHeld(root, name, f, LockSpec)` | lock.go |
| Session beacon | `ReadBeacon`, `MutateBeacon`, `AppendAck`, `LastAckWithin` | beacon.go |
| Run a child | `Run(ToolCall)` then `r.Fail(code, ...)`; a bare `exec.Cmd` through `RunProcess` or `OutputProcess` | run.go |
| Ask an operator's program | `Callout{Path, Timeout, Env}.Run(stdin)` | run.go |
| Files in the config home | `FindConfigFile(name)`, `ConfigHomeWritePathChecked(name)` | roster.go |
| Checkout root, no git run | `Toplevel(dir)`, `WorktreeConfig(dir, field)` | activate.go, guard.go |
| Pins and versions | `CheckPins`, `ComponentPinTag`, `PinRemedy`, `CompareReleaseTags`, `VersionLine` | pins.go, version.go |
| Show or hash text | `StripControl`, `Scrub`, `ShellQuote`, `Sha256Hex`, `ArgsDigest` | text.go |
| Lay a hotfix over a tool | `ValidateHotfix`, `ChooseHotfixShim`, `WriteHotfixManifest`, `HotfixToolPin`; `forge.HotfixForge` asks the forge | hotfixoverlay.go |
| Decode errors that named an old Go type | `OldNames(err, "type kit.", "type deskkit.")` | errors.go |
| Operator hooks | `RunHook(name, HookEnv)`, `HookDryRunLine` | hooks.go |
| Files a session could write | `RefuseSessionWritable(cell, file, places...)` | walk.go |
| Large inventories | `ReadDirBounded`, `BoundedWalkDir`, `PagedWalkDir`, `MaintenanceEntryLimit` | walk.go |
| Read an installed file | `ReadTrusted`, `TrustedExecutable`, `SystemPath`; `OpenRegular` for a state file | hotfix.go, forge_installed.go |
| Environment for a child | `ChildEnv`, `IsolatedGitEnv` | hotfix.go, run.go |
| Measure | `PerfRunMeasured`, `PerfStep`, `PerfCommand`, `CountForgeCall` | perf.go |

## Packages beside it

| Package | Holds |
|---|---|
| `scan` | every outbound check: `Check(Write)`, `CheckPush(Push)`, the untrusted-text scan |
| `git` | reads of a repository without running git; `AnyRemoteURL` also takes a remote that only pushes |
| `workref` | work references, pull request trailers, `BindRulingSubject` |
| `ownfile` | who owns a file and who may read or write it: `OwnedBy`, `CheckRoster`, `OwnerOnly`, `Classify` |
| `outcome` | verify-outcome records and the attempts they add up to |
| `dispatch`, `claim`, `width`, `readercaps` | dispatch records, claims, pool widths and reservations, who can read which brief schema |
| `topology`, `preflight` | the cell map; the checks before a loop may write, and the issue that a red one raises (`AlarmTitle`, `AlarmBody`) |
| `release`, `avatar`, `tick`, `untrustcorpus`, `writepolicy` | release state and migrations, App pictures, the tick line, attack samples, what writeguard allows (`Judge`; with an `Admission`, for a managed session) |

Flags bound to environment variables are in `internal/cli`, the performance record format in `internal/perfrec`.
Stamps are set with `-ldflags -X github.com/medici-finance/assay/rebuild/internal/kit.SourceSHA=…` (`BuiltAt`,
`ReleaseTag`, `HotfixExpires`).

## Things that surprise

- Importing kit runs the hotfix self check before `main`, as every old desk command did. statusgen has a check of its own,
  with other texts, in `cmd/statusgen/hotfix.go`; it must not import kit, or both would run.
- What differs between Linux, macOS and Windows is in `os_*.go` and `proc_*.go`, in `ownfile` (who owns a file, who can read
  it) and in `cred/private_*.go`. Judgements are plain functions over what was read, so that they are tested everywhere.
- `ASSAY_CONFIG_HOME` moves every config file except the roster, which stays at `~/.config/assay/roster.env`.
- A write-class tool never reads the roster from the environment.
- Audit results decide the budget: `refused`, `noop`, `local`, `dryrun` and the like cost nothing; `refused` and
  `unwritten` in a row open the breaker. Pick the result the old tool picked.
- `"github"` accounts end in `[bot]` or start with `app/`; GitLab ones are plain logins. Use `AcceptedLogins`.
