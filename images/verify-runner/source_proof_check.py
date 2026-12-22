"""Offline installed-source and witness-call-site capability probe.

Only local synthetic Git objects and fake row processes are used. No container,
network, model, forge admission or acceptance is exercised by this probe.
"""
import json
import os
import re
from pathlib import Path
import subprocess
import tempfile


class ProbeFailure(AssertionError):
    """A named behaviour mismatch; setup, syntax and execution errors are not kills."""
    def __init__(self, code):
        self.code = code
        super().__init__(code)


def require(condition, code):
    if not condition:
        raise ProbeFailure(code)


# The argument fixture never executes the operational probe body. Install the
# sentinel after function definitions, immediately before the fixed dispatch.
_PROBE_SENTINEL = 'probe() { printf "probe body substituted\\n" > "$VR_TEST_ROWS"; } || exit 2\n'
# Pin every arm before the normal-key path, including the probe terminator.
# A shadowing pattern or fall-through is a setup refusal, never executed.
_DISPATCH_PREFIX = '''
case $1 in
  seed)
    [ -d "$CACHE/clone/.git" ] || die "no clone on the PVC"
    mkdir -p "$WORK" || die "could not create the checkout directory"
    cp -a "$CACHE/clone/." "$WORK/" || die "could not copy the clone"
    ;;
  seed-probe)
    ;;
  probe)
    probe
    ;;
  *)
'''


def probe(helper, witness):
    with tempfile.TemporaryDirectory(prefix='proof-probe-') as tmp:
        base = Path(tmp)
        root = base / 'cache' / 'clone'
        root.mkdir(parents=True)
        env = {'PATH': '/usr/bin:/bin', 'HOME': str(base / 'empty-home'),
               'GIT_CONFIG_GLOBAL': os.devnull, 'GIT_CONFIG_NOSYSTEM': '1',
               'GIT_CONFIG_COUNT': '0', 'GIT_CONFIG_PARAMETERS': ''}
        def git(*args):
            return subprocess.check_output(['/usr/bin/git', '-C', str(root), *args], env=env).decode().strip()
        git('init', '-q', '--template=')
        brief = root / 'docs/streams/proof/brief-01-probe.md'
        brief.parent.mkdir(parents=True)
        brief.write_text('## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n'
                         '| 1 | check | `true` | exit 0 |\n| 2 | check:ci | `true` | exit 0 |\n')
        journal = root / 'docs/streams/graph-execution/brief-41-persist-loop-admin-journal-and-recovery-in-postgresql.md'
        journal.parent.mkdir()
        journal.write_bytes(brief.read_bytes())
        (root / 'payload.txt').write_text('fixture payload')
        git('add', '.')
        git('-c', 'user.name=fixture', '-c', 'user.email=fixture@example.invalid',
            '-c', 'commit.gpgsign=false', 'commit', '-qm', 'fixture')
        older = git('rev-parse', 'HEAD')
        (root / 'payload.txt').write_text('current fixture payload')
        git('add', '.')
        git('-c', 'user.name=fixture', '-c', 'user.email=fixture@example.invalid',
            '-c', 'commit.gpgsign=false', 'commit', '-qm', 'second real commit')
        sha = git('rev-parse', 'HEAD')
        helper = Path(helper).resolve()
        # Install-style fixed path in production; replace that literal only in the local
        # scratch copy when probing a source checkout rather than the installed image.
        script = base / 'witness.sh'
        candidate = Path(witness).read_text().replace(
            '/usr/local/lib/verify-runner/source_proof.py', str(helper))
        # Relocate only the fixed mount prefix. The script still chooses its
        # production checkout with VR_WORK_DIR unset, including in the seed.
        mount = re.compile(r'^WORK=\$\{VR_WORK_DIR:-/work(?=/|\}$)', re.MULTILINE)
        if len(mount.findall(candidate)) != 1:
            raise RuntimeError('cannot relocate the fixed work volume')
        candidate = mount.sub('WORK=${VR_WORK_DIR:-${VR_TEST_WORK_VOLUME}', candidate)
        dispatch = '\ncase $1 in\n  seed)'
        if candidate.count(dispatch) != 1:
            raise RuntimeError('cannot isolate the operational probe dispatch')
        operation = candidate[candidate.index(dispatch):]
        if not operation.startswith(_DISPATCH_PREFIX):
            raise RuntimeError('cannot isolate the operational probe arm')
        script.write_text(candidate.replace(dispatch, '\n' + _PROBE_SENTINEL + dispatch, 1))
        marker = base / 'rows'
        network = base / 'network-seams'
        # Bash reads this file; nothing under the scratch mount is exec'd. This
        # preserves the release's read-only root and noexec /tmp fence.
        seams = base / 'seams.sh'
        seams.write_text('''unshare() {
  [ "${VR_TEST_KEY-}" != probe ] || return 1
  shift 3; "$@"
}
# Never execute a network command, even when a candidate bypasses argv guards.
timeout() { printf 'timeout\n' >> "$VR_TEST_NETWORK"; return 1; }
getent() { printf 'getent\n' >> "$VR_TEST_NETWORK"; return 1; }
statusgen() {
  if [ "$1" = __verifyrun-netns ]; then shift 2; "$@"; return $?; fi
  printf '%s\n' "$@" > "$VR_TEST_ARGS"
  printf 'check\ncheck:ci\n' > "$VR_TEST_ROWS"
  printf '%s\n%s\n' "${ASSAY_DELIVERY_SHA-unset}" "${ASSAY_DELIVERY_BASE_SHA-unset}" > "$VR_TEST_DELIVERY"
}
readlink() { [ "$1" = /proc/self/ns/net ] || return 1; printf 'net:[123]\n'; }
# The witness starts its children through env -i; keep them on the seams above.
env() {
  [ "$1" = -i ] || return 1; shift
  ( while [ "$#" -gt 0 ] && [ "${1#*=}" != "$1" ]; do export "$1"; shift; done; "$@" )
}
''')
        # Parse all candidates first. Syntax/import failures cannot accidentally
        # satisfy a delivery or source refusal assertion.
        compile(helper.read_bytes(), str(helper), 'exec')
        for path in (script, seams):
            parsed = subprocess.run(['/bin/bash', '-n', str(path)], capture_output=True)
            if parsed.returncode:
                raise RuntimeError('invalid probe candidate: ' + parsed.stderr.decode())
        admit = base / 'admit'
        admit.mkdir()
        (admit / 'receipt.json').write_text('{}')
        (admit / 'image-digest').write_text('sha256:' + 'a' * 64)
        runenv = dict(env, PATH='/usr/bin:/bin', BASH_ENV=str(seams), VR_CACHE_DIR=str(base / 'cache'),
                      VR_ADMISSION_DIR=str(admit), VR_SCRATCH_DIR=str(base), VR_TEST_WORK_VOLUME=str(base / 'work'),
                      VR_TEST_ROWS=str(marker), VR_TEST_ARGS=str(base / 'args'), VR_TEST_DELIVERY=str(base / 'delivery'),
                      VR_TEST_NETWORK=str(network),
                      ASSAY_DELIVERY_SHA='ambient-poison', ASSAY_DELIVERY_BASE_SHA='ambient-poison')
        # Seed into a fresh checkout beneath a work volume before exercising the
        # same source and admission checks the witness container uses.
        root = base / 'work' / 'checkout'
        root.parent.mkdir()
        subprocess.run(['/bin/bash', str(script), 'seed'], env=runenv, check=True, capture_output=True)
        require((root / '.git').is_dir() and not (root.parent / '.git').exists(), 'seed:checkout')
        require(git('rev-parse', 'HEAD') == sha, 'seed:source')
        brief = root / 'docs/streams/proof/brief-01-probe.md'
        def run(flags=(), good=True, case='source', source=None, proof=True, usage=False, key='proof/01'):
            marker.unlink(missing_ok=True)
            network.unlink(missing_ok=True)
            args = [key]
            if proof:
                args += ['--source-proof']
            if source is not False:
                args += ['--sha=' + (sha if source is None else source)]
            row_env = dict(runenv, VR_TEST_KEY=key)
            if key == 'seed':
                # Invalid seed arguments must be refused before touching the volume.
                row_env['VR_WORK_DIR'] = str(base / 'forbidden-seed-checkout')
            result = subprocess.run(['/bin/bash', str(script), *args, *flags], env=row_env, capture_output=True)
            require(not (base / 'forbidden-seed-checkout').exists(), 'seed:unexpected-copy')
            # No fixture path, including a guard regression, may attempt a
            # network seam. The operational probe is a local sentinel instead.
            require(not network.exists(), 'seams:probe-network')
            if good:
                if result.returncode:
                    raise RuntimeError('unexpected witness failure: ' + result.stderr.decode())
                require(marker.is_file() and marker.read_text() == 'check\ncheck:ci\n', 'rows:' + case)
            else:
                require(result.returncode == 2 and not marker.exists(), 'refusal:' + case)
                if usage:
                    require(result.stderr.startswith(b'usage: '), 'usage:' + case)
            return result
        run()
        require((base / 'delivery').read_text() == 'unset\nunset\n', 'delivery:ambient')
        head, parent = 'b' * 40, 'c' * 40
        for flags, expected in [(['--delivery-sha=' + head], head + '\nunset\n'),
                                (['--delivery-base-sha=' + parent], 'unset\n' + parent + '\n'),
                                (['--delivery-sha=' + head, '--delivery-base-sha=' + parent], head + '\n' + parent + '\n')]:
            run(flags)
            require((base / 'delivery').read_text() == expected, 'delivery:' + ('head' if flags[0].startswith('--delivery-sha') else 'base'))
        for flags in (['--sha=' + sha], ['--source-proof'], ['--unknown'], ['--delivery-sha=x']):
            run(flags, good=False, case='argv', usage=True)
        run(source=older, good=False, case='requested-sha')
        run(source=sha[:39], good=False, case='malformed-sha', usage=True)
        for key in ('seed', 'seed-probe', 'probe'):
            run(key=key, good=False, case='seed-flags', usage=True)
        run(source=False, good=False, case='no-sha', usage=True)
        run(['--delivery-sha=' + head], source=False, proof=False,
            good=False, case='delivery-without-proof', usage=True)
        pristine = brief.read_bytes()
        brief.write_bytes(pristine + b'changed\n')
        run(good=False, case='bytes')
        brief.write_bytes(pristine)
        extra = root / 'extra'
        extra.write_text('untracked')
        run(good=False, case='extra')
        extra.unlink()
        (root / 'payload.txt').unlink()
        run(good=False, case='missing')
        (root / 'payload.txt').write_text('current fixture payload')
        run() # restored source really reaches the row seam again
        # Exercise the actual image's profile selection. The row seam records
        # arguments only. Native admission independently checks the whole plan.
        key = 'graph-execution/41'
        delivery = 'c390a492abceafc7b6d8ac993296216cbf3ca8c5'
        first = '802417f24038d39f96854886bfaf1fa852e76304'
        def receipt(cache=first, **changes):
            plan = dict(source=sha, source_record='fixture', delivery=delivery, delivery_parent=first)
            plan.update(changes)
            (admit / 'receipt.json').write_text(json.dumps(
                {'acceptance': plan, 'module_cache': {'base': cache}}))
        receipt()
        run(key=key)
        args = (base / 'args').read_text().splitlines()
        require(args[-9:] == ['--service-lane', 'witness-job', '--fail-first', '--base', first,
                              '--delivering-commit', delivery, '--base-log', '/tmp/verify-parent-output'],
                'journal:comparison')
        run(key=key, source=False, proof=False, good=False, case='journal-proof')
        for flag in ('--delivery-sha=' + delivery, '--delivery-base-sha=' + first):
            run([flag], key=key, good=False, case='journal-override')
        for name, value in [('cache', None), ('cache', parent), ('source', older),
                            ('source_record', ''), ('delivery', head), ('delivery_parent', parent)]:
            receipt(**{name: value})
            run(key=key, good=False, case='journal-' + name)
        # Source proof supplies no admission; the existing receipt gate remains required.
        (admit / 'receipt.json').unlink()
        run(good=False, case='receipt')
    return 'SOURCE-PROOF PASS'


if __name__ == '__main__':
    import sys
    if len(sys.argv) != 3:
        raise SystemExit('usage: source_proof_check.py HELPER WITNESS')
    print(probe(*sys.argv[1:]))
