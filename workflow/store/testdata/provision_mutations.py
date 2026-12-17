#!/usr/bin/env python3
"""Bounded production faults in a checkout of the delivery; no live setup.

Usage: provision_mutations.py --delivery <full sha> --base <full sha>

Runs only in a linked worktree, on a branch or detached (a post-merge verifier
home is detached). A primary checkout, including one with a separate Git
directory, and any layout that cannot be verified are refused before a fault can
be written. The delivery and its first-parent base are pinned explicitly: the
delivery must be this checkout's HEAD or an ancestor of it, and the base must be
the delivery's first parent. Only the files the faults mutate must be unmodified;
other working-tree edits are ignored.

Each control must compile, then fail at its named runtime assertion. Fixture or
compiler failure is invalid evidence. Original source bytes are always restored.
Only the explicit disposable PostgreSQL test DSN is consumed by the Go harness.
"""

import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[2]
REPO = ROOT.parent


def run(arguments, cwd=REPO, timeout=120):
    env = os.environ.copy()
    env.update(GOWORK="off", KUBECONFIG="/dev/null")
    for key in list(env):
        if key.startswith("GH_") or key.startswith("GITHUB_"):
            del env[key]
    return subprocess.run(arguments, cwd=cwd, env=env, stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, timeout=timeout, check=False)


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def git(*arguments):
    result = run(["git", *arguments])
    return result.returncode, result.stdout.decode().strip()


def require_linked_worktree():
    """Refuse anything but a linked worktree, before any fault is written."""
    require((REPO / ".git").is_file(), "linked worktree required; primary checkouts are refused")
    code, top = git("rev-parse", "--show-toplevel")
    require(code == 0 and Path(top).resolve() == REPO.resolve(),
            "linked worktree required; repository root could not be established")
    code, directories = git("rev-parse", "--git-dir", "--git-common-dir")
    directories = directories.splitlines()
    require(code == 0 and len(directories) == 2,
            "linked worktree required; Git directory layout could not be established")
    git_dir, common_dir = [(REPO / directory).resolve() for directory in directories]
    require(git_dir != common_dir and (git_dir / "commondir").is_file(),
            "linked worktree required; primary or unrecognized Git layout refused")


def pinned(arguments):
    """Return (delivery, base) from exactly `--delivery <sha> --base <sha>`."""
    require(len(arguments) == 4 and arguments[0] == "--delivery" and arguments[2] == "--base",
            "usage: --delivery <full sha> --base <full sha>")
    delivery, base = arguments[1], arguments[3]
    for sha in (delivery, base):
        require(re.fullmatch(r"[0-9a-f]{40}", sha), "full 40-hex delivery and base required")
    code, parent = git("rev-parse", "--verify", "--quiet", delivery + "^{commit}^1")
    require(code == 0 and parent == base, "base is not the delivery's first parent")
    require(git("merge-base", "--is-ancestor", delivery, "HEAD")[0] == 0,
            "delivery is not HEAD or an ancestor of it")
    return delivery, base


def main():
    require_linked_worktree()
    delivery, base = pinned(sys.argv[1:])
    require(os.environ.get("ASSAY_TEST_POSTGRES_DSN"), "explicit disposable test DSN required")
    core = "workflow/store/refresh_provision.go"
    role = "workflow/store/refresh_role_profile.go"
    migration = "workflow/store/migrations/00004_refresh_initialization.sql"
    ci = ".github/workflows/assay-workflow.yml"
    fixture = "workflow/internal/pgtest/fixture.go"
    faults = [
        ("runtime-data-clock", "workflow/store/refresh.go", "bound.After(dataNow)", "bound.After(now)",
         "workflow", "./store", "^TestPGRefreshRuntimeDataClock$",
         "restricted runtime data clock dropped qualified observation"),
        ("runtime-held-version", "workflow/store/refresh.go", 'if state == "done" {', "if false {",
         "workflow", "./store", "^TestPGRefreshRuntimeHeldCompletion$",
         "restricted held completion could not fence populated scope"),
        ("runtime-held-no-decode", "workflow/store/refresh.go",
         "baseline, err := g.store.lockMirrorVersion(ctx, tx, f.scope, k.Scope)",
         "baseline, err := func() (int64, error) { header, err := g.store.lockMirrorHeader(ctx, tx, f.scope, k.Scope); if err != nil { return 0, err }; return strconv.ParseInt(header.snapshot.Version, 10, 64) }()",
         "workflow", "./store", "^TestPGRefreshRuntimeHeldCompletion$",
         "restricted held completion could not fence populated scope"),
        ("known-baseline", core, "return u.Known && initialInstant", "return initialInstant",
         "workflow", "./store", "^TestPGRefreshProvision$/unknown-source$",
         "unqualified initial accounting accepted"),
        ("known-baseline-native", core, "return u.Known && initialInstant", "return initialInstant",
         "tools/desk", "./internal/deskkit", "^TestMirrorProvisionedReadThrough$",
         "operator accepted unknown initial baseline"),
        ("immutable-replay", core, "!bytes.Equal(data, r.data)", "false",
         "workflow", "./store", "^TestPGRefreshProvisionReplay$",
         "conflicting immutable baseline accepted"),
        ("atomic-initialization", core,
         "if e = provisionRefreshRecord(ctx, tx, p, record, now); e != nil {\n\t\t\treturn RefreshProvisionReceipt{}, e\n\t\t}",
         "if e = provisionRefreshRecord(ctx, tx, p, record, now); e != nil {\n\t\t\treturn RefreshProvisionReceipt{}, e\n\t\t}\n\t\tif record.kind == \"source\" { if tx.Commit() != nil { return RefreshProvisionReceipt{}, refresh.ErrHeld } }",
         "workflow", "./store", "^TestPGRefreshProvision$/atomic$",
         "failed initialization retained a staged prefix"),
        ("cross-process-source-fence", core, "SELECT pg_advisory_xact_lock($1)", "SELECT 1 WHERE $1::bigint IS NOT NULL",
         "workflow", "./store", "^TestPGRefreshProvisionProcesses$",
         "operator child initialization failed"),
        ("unknown-retry-replay", core, "SELECT known AND NOT unknown_hold AND NOT EXISTS", "SELECT known AND NOT EXISTS",
         "workflow", "./store", "^TestPGRefreshProvisionReplay$",
         "existing unknown retry state was reconciled by initialization"),
        ("runtime-profile-insert", role,
         'operatorInsert: "source_id profile known window_at window_ns http_used http_limit inflight_limit reservation_limit retry_at", operatorUpdate: "known", runtimeUpdate:',
         'operatorInsert: "source_id profile known window_at window_ns http_used http_limit inflight_limit reservation_limit retry_at", operatorUpdate: "known", runtimeInsert: "source_id profile known window_at window_ns http_used http_limit inflight_limit reservation_limit", runtimeUpdate:',
         "workflow", "./store", "^TestPGRefreshRuntimePrivileges$",
         "runtime escaped declared role boundary insert-budget"),
        ("runtime-profile-known", role,
         'operatorUpdate: "known", runtimeUpdate: "window_at http_used retry_at unknown_hold"',
         'operatorUpdate: "known", runtimeUpdate: "known window_at http_used retry_at unknown_hold"',
         "workflow", "./store", "^TestPGRefreshRuntimePrivileges$",
         "runtime escaped declared role boundary known-upgrade"),
        ("effective-membership", role,
         "OR EXISTS(SELECT 1 FROM pg_auth_members WHERE member=actor)", "OR false",
         "workflow", "./store", "^TestPGRefreshRuntimePrivileges$/effective-membership$",
         "unsafe effective role was accepted membership"),
        ("effective-definer", role,
         "OR EXISTS(SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE p.prosecdef AND n.nspname !~ '^pg_' AND n.nspname<>'information_schema' AND has_schema_privilege(n.oid,'USAGE') AND has_function_privilege(p.oid,'EXECUTE'))", "OR false",
         "workflow", "./store", "^TestPGRefreshRuntimePrivileges$/effective-security-definer$",
         "unsafe effective role was accepted security-definer"),
        ("lower-eviction", migration,
         "CREATE TRIGGER refresh_eviction_guard BEFORE DELETE ON public.refresh_fills FOR EACH ROW EXECUTE FUNCTION public.guard_refresh_eviction();", "",
         "workflow", "./store", "^TestPGRefreshProvision$/(live-fill-delete|eviction)",
         "direct SQL deleted a live accounted fill"),
        ("owned-role-binding", fixture,
         "func (f *Fixture) CheckRoles(ctx context.Context, roles RoleConnections) error {",
         "func (f *Fixture) CheckRoles(ctx context.Context, roles RoleConnections) error {\n return nil",
         "workflow", "./internal/pgtest", "^TestOwnedRefreshRoles$/binding$",
         "foreign fixture role binding accepted"),
        ("owned-role-marker", fixture,
         "!= nil || marker != role.marker {\n\t\t\tproblems",
         "!= nil || false {\n\t\t\tproblems",
         "workflow", "./internal/pgtest", "^TestOwnedRefreshRoles$/cleanup-marker$",
         "uncertain role ownership was silently pruned"),
        ("owned-role-creation-ack", fixture,
         '!role.ack || !strings.HasPrefix(role.name, "assay_role_")',
         '!strings.HasPrefix(role.name, "assay_role_")',
         "workflow", "./internal/pgtest", "^TestOwnedRefreshRoles$/cleanup-ack$",
         "unacknowledged creation was silently pruned"),
        ("provenance-immutability", migration,
         "CREATE TRIGGER refresh_initialization_guard BEFORE UPDATE OR DELETE ON public.refresh_initializations FOR EACH ROW EXECUTE FUNCTION public.guard_refresh_initialization();", "",
         "workflow", "./store", "^TestPGRefreshProvisionSchema$",
         "raw SQL rewrote immutable initialization provenance"),
        ("dedicated-native-ci", ci,
         "grep -F -- '--- PASS: TestMirrorProvisionedReadThrough ' \"$provisioned\"", ":",
         "tools/desk", "./internal/deskkit", "^TestWorkflowRefreshProvisionCI$",
         "dedicated provisioned-role join lacks required execution proof"),
    ]
    paths = sorted({f[1] for f in faults})
    code, dirty = git("status", "--porcelain", "--", *paths)
    require(code == 0 and dirty == "", "faulted files must be unmodified")
    snapshots = {name: (REPO / name).read_bytes() for name in paths}
    # A qualifying baseline must run the same assertions successfully first.
    baselines = [
        ("workflow", "./store", "^TestPGRefresh(Provision|ProvisionReplay|ProvisionSchema|RuntimePrivileges|RuntimeHeldCompletion|RuntimeDataClock)$"),
        ("workflow", "./store", "^TestPGRefreshProvisionProcesses$"),
        ("workflow", "./internal/pgtest", "^TestOwnedRefreshRoles$"),
        ("tools/desk", "./internal/deskkit", "^TestMirrorProvisionedReadThrough$"),
        ("tools/desk", "./internal/deskkit", "^TestWorkflowRefreshProvisionCI$"),
    ]
    scratch = Path(tempfile.mkdtemp(prefix="provision-controls-"))
    os.chmod(scratch, 0o700)
    for index, (module, package, pattern) in enumerate(baselines):
        result = run(["go", "test", "-count=1", "-timeout=60s", "-v", "-run", pattern, package], REPO / module)
        (scratch / f"baseline-{index}.log").write_bytes(result.stdout)
        require(result.returncode == 0 and b"--- SKIP:" not in result.stdout,
                "baseline did not qualify; no production fault credit")
    try:
        for name, path, old, new, module, package, pattern, assertion in faults:
            original = snapshots[path]
            require(original.count(old.encode()) == 1, f"{name}: source anchor changed")
            (REPO / path).write_bytes(original.replace(old.encode(), new.encode(), 1))
            compiled = run(["go", "test", "-run", "^$", package], REPO / module)
            (scratch / f"{name}-compile.log").write_bytes(compiled.stdout)
            require(compiled.returncode == 0, f"{name}: INVALID compiler/setup fault")
            result = run(["go", "test", "-count=1", "-timeout=60s", "-v", "-run", pattern, package], REPO / module)
            (scratch / f"{name}-runtime.log").write_bytes(result.stdout)
            require(result.returncode != 0 and assertion.encode() in result.stdout
                    and b"--- SKIP:" not in result.stdout,
                    f"{name}: INVALID runtime fault or missing independent assertion")
            (REPO / path).write_bytes(original)
            print(f"KILLED: {name}; compiled; independent runtime assertion", flush=True)
    finally:
        for path, original in snapshots.items():
            (REPO / path).write_bytes(original)
        require(all((REPO / path).read_bytes() == original for path, original in snapshots.items()),
                "exact source restoration failed")
    print(f"PASS: provision production controls killed; exact bytes restored (delivery {delivery}, base {base})", flush=True)


if __name__ == "__main__":
    main()
