#!/usr/bin/env python3
"""Runs main-rerun.py against a stand-in for statusgen, reads the workflow that starts it, and then
breaks each in one place at a time: a break that no case notices fails too. That takes minutes; do
it after a change of the script, the workflow or this file. With --cases it is left out.

    python3 -I .github/scripts/main-rerun.test.py [--cases]

Exit 0: everything held. No network, no login, no repository but its own.
"""
import concurrent.futures
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

RUNS_ON = 'ubuntu-24.04'
HERE = pathlib.Path(__file__).resolve().parent
SCRIPT = (HERE / 'main-rerun.py').read_text(encoding='utf-8')
ROSTER = ['GITHUB_ACTIONS', *(f'ASSAY_{k}' for k in ('BLESS_LOGIN', 'TRUSTED_LOGINS', 'TRUSTED_BOT_SLUGS', 'ALLOWED_REPOS', 'HUMAN_LOGIN_MAP', 'STRONG_MODELS', 'VERIFIER_PUBKEY', 'HOME_REPO'))]
PLACES = [HERE.parents[1] / d / 'main-rerun.yml' for d in ('ci/staged-workflows', '.github/workflows-staged', '.github/workflows')]
WORKFLOW = next((p for p in PLACES if p.exists()), None)

FOLDER = '/opt/main-rerun'  # of root, for the programs that may make a user namespace

PROFILE = 'abi <abi/4.0>, include <tunables/global> profile main-rerun ' + FOLDER + '/{bin/statusgen,unshare} flags=(unconfined) { userns, }'

STATUSGEN = r'''#!/usr/bin/env python3
import json, os, pathlib, re, sys, time
R = pathlib.Path(%r)
with open(R / 'calls', 'a') as f:
    f.write(json.dumps([sys.argv[1:], sorted(os.environ), [os.getcwd(), os.popen('git remote get-url origin').read().strip()], pathlib.Path('README.md').read_text(), sorted(map(str, [*pathlib.Path('docs').rglob('*.md'), *pathlib.Path('docs').rglob('*.yaml')]))]) + '\n')
if sys.argv[1] == 'export':
    print((R / 'board.json').read_text())
    sys.exit(int((R / 'export.rc').read_text()) if (R / 'export.rc').exists() else 0)
brief, rows = (sys.argv[sys.argv.index(f) + 1] for f in ('--brief', '--rows'))
then = pathlib.Path.cwd() != R / 'repo'
answers = R / 'answers' / (('then-' if then else '') + brief.replace('/', '-'))
said = json.loads(answers.read_text()) if answers.exists() else []
now = said.pop(0) if said else None
if answers.exists():
    answers.write_text(json.dumps(said))
if now is None:
    now = {'out': ''.join(f'{i}: pass  (12ms)\n' for i in rows.split(',')) + 'VERIFY: PASS\n', 'rc': 0}
time.sleep(now.get('sleep', 0))
if now.get('writes'):
    pathlib.Path(now['writes']).write_text('x')
print('NOTICE: something', file=sys.stderr)
sys.stderr.write(now['out'])
sys.exit(now['rc'])
'''


def brief(name, status, checks, **more):
    return {'id': name, 'path': f'docs/streams/{name.split("/")[0]}/brief-{name.split("/")[1]}-now.md', 'status': status, 'checks': [{'id': i, 'class': 'ci', 'hash': 'h', 'result': r} for i, r in checks.items()], **more}


BOARD = [
    brief('a/01', 'done', {'1': 'pass', '2': 'pass', '3': 'fail', '4': 'unknown', '5': 'held'}),
    brief('a/02', 'implemented', {'1': 'pass'}),
    brief('a/03', 'verified', {'1': 'pass'}),
    brief('a/04', 'todo', {'1': 'pass'}),
    brief('a/05', 'withdrawn', {'1': 'pass'}),
    brief('a/06', 'done', {'1': 'pass'}, archived=True),
    brief('a/07', 'done', {'1': 'pass'}, issue=True),
    brief('a/08', 'done', {'1': 'unknown'}),
    brief('b/01', 'done', {}),
]


class Night:
    """One part of one night."""

    def __init__(self, at, script, board=BOARD, part='1/1', minutes='5', before=None, export=0, record=None, landed=0, **answers):
        self.r = pathlib.Path(tempfile.mkdtemp(dir=at))
        self.repo = self.r / 'repo'
        self.repo.mkdir()
        (self.r / 'answers').mkdir()
        (self.r / 'tmp').mkdir()
        when = lambda day: {'GIT_COMMITTER_DATE': f'2026-0{day}-10T12:00:00Z', 'GIT_AUTHOR_DATE': f'2026-0{day}-10T00:00:00Z'}
        git = lambda *a, day=1: subprocess.run(['git', '-c', 'user.name=x', '-c', 'user.email=x@example.invalid', *a], cwd=self.repo, env={**os.environ, 'GIT_CONFIG_GLOBAL': os.devnull, **when(day)}, check=True, capture_output=True, text=True).stdout.strip()
        git('init', '-q', '-b', 'main')
        git('remote', 'add', 'origin', 'https://forge.invalid/acme/app.git')
        # January: the files with which all passed. February: a change. March: the briefs as they read now.
        commits = []
        for day, (name, text) in enumerate([('README.md', 'january'), ('README.md', 'february'), ('docs/streams/a/brief-02-then.md', 'old')], 1):
            (self.repo / name).parent.mkdir(parents=True, exist_ok=True)
            (self.repo / name).write_text(text)
            git('add', '-A', day=day)
            git('commit', '-q', '-m', 'x', day=day)
            commits.append(git('rev-parse', 'HEAD'))
        (self.repo / 'docs/streams/a/brief-02-then.md').unlink()
        files = {'docs/streams/graph-repos.yaml': 'repos: {}'} | (before or {})
        for b in board if len(board) < 100 else []:
            files[b['path']] = 'now'
            passed = [{'id': c['id'], 'result': 'pass'} for c in b['checks'] if c['result'] == 'pass']
            run = {'kind': 'run', 'at': '2026-01-15T00:00:00Z', 'commit': commits[0], 'run': {'checks': passed}} | (record or {})
            files.setdefault(f'docs/streams/{b["id"].split("/")[0]}/records/{b["id"].split("/")[1]}/import.jsonl', json.dumps(run) + '\n')
        if landed:
            board = [b | {'delivery': {'merge': commits[landed - 1]}} for b in board]
        for name, text in files.items():
            f = self.repo / name
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_text(text)
        git('add', '-A')
        git('commit', '-q', '--allow-empty', '-m', 'x', day=4)
        (self.r / 'board.json').write_text(json.dumps({'briefs': board}))
        (self.r / 'export.rc').write_text(str(export))
        for name, said in answers.items():
            (self.r / 'answers' / name.replace('_', '-')).write_text(json.dumps(said))
        tool = self.r / 'statusgen'
        tool.write_text(STATUSGEN % str(self.r))
        tool.chmod(0o755)
        (self.r / 'main-rerun.py').write_text(script)
        env = {'PATH': os.environ['PATH'], 'HOME': str(self.r), 'TMPDIR': str(self.r / 'tmp'), 'GITHUB_STEP_SUMMARY': str(self.r / 'summary'),
               'GITHUB_TOKEN': 'secret', 'GH_TOKEN': 'secret', 'KUBECONFIG': 'x', 'ACTIONS_RUNTIME_TOKEN': 'secret', 'DESKREAD_CI_WORKFLOW_TOKEN': 'secret', 'ASSAY_PG_TARGET': 'x', **dict.fromkeys(ROSTER, 'r')}
        p = subprocess.run([sys.executable, '-I', str(self.r / 'main-rerun.py'), '--statusgen', str(tool), '--root', str(self.repo), '--part', part, '--minutes', minutes,
                            '--module-cache', str(self.r / 'mods'), '--build-cache', str(self.r / 'builds')], env=env, text=True, capture_output=True, timeout=60)
        self.code, self.out = p.returncode, p.stdout + p.stderr
        self.summary = (self.r / 'summary').read_text() if (self.r / 'summary').exists() else ''
        self.calls = [json.loads(line) for line in (self.r / 'calls').read_text().splitlines()]
        self.ran = {c[0][c[0].index('--brief') + 1]: c[0][c[0].index('--rows') + 1] for c in reversed(self.calls) if c[0][0] == 'verifyrun'}

    def errors(self):
        return [line for line in self.out.splitlines() if line.startswith('::error')]

    def under(self, title):
        """The lines of the summary under the heading that starts so."""
        return self.summary.split(f'#### {title}', 1)[-1].split('####', 1)[0] if f'#### {title}' in self.summary else ''


def said(out, rc, **more):
    return {'out': out, 'rc': rc, **more}


def script_cases(at, script):
    night = lambda *a, **k: Night(at, script, *a, **k)
    n = night()
    yield 'all still pass: green', n.code == 0 and not n.errors(), n
    yield 'what runs: checks with a pass, of implemented, verified and done briefs that are not archived', n.ran == {'a/01': '1,2', 'a/02': '1', 'a/03': '1'}, n
    args = next(c for c in n.calls if c[0][0] == 'verifyrun')
    yield 'it records nothing, asks for no lane but ci and uses the caches', all(f in args[0] for f in ('--dry-run', '--ci', '--module-cache', '--build-cache')) and not {'--grant', '--sandbox'} & set(args[0]), n
    yield 'no login and no other variable of the job reaches statusgen', all(set(c[1]) <= {'PATH', 'HOME', 'TMPDIR', 'LANG', 'LC_CTYPE', *ROSTER} for c in n.calls), n
    yield 'statusgen is told who is trusted', all(set(ROSTER) <= set(c[1]) for c in n.calls), n
    left = n.under('Left out, in all parts')
    yield 'what has no pass is listed with the reason', all(w in left for w in ('- a/01, check 3: `its last run failed', '- a/01, check 4: `no run on record', '- a/01, check 5: `its last run could not', '- a/08, check 1:', '- b/01: `it has no checks`')), n
    yield 'what is not delivered or is archived is not listed', not any(b in n.summary for b in ('a/04', 'a/05', 'a/06', 'a/07')), n
    yield 'the counts are right', '| still pass | 4 |' in n.summary and '| **passed before and fail now** | 0 |' in n.summary, n

    fail = said('1: pass  (1s)\n2: fail exit: want 0, got 1 (2s)\nboom\nVERIFY: FAIL\n', 1)
    n = night(a_01=[fail, said('2: fail exit: want 0, got 1 (2s)\nVERIFY: FAIL\n', 1)])
    yield 'one fails: red', n.code == 1, n
    yield 'it is named with its brief and the reason, as an error and in the summary', any('a/01 check 2 passed before and fails now: exit: want 0, got 1' in e for e in n.errors()) and '- a/01, check 2: `exit: want 0, got 1 (passes' in n.under('Passed before and fail now'), n
    yield 'the check beside it and the other briefs count', '| still pass | 3 |' in n.summary and 'a/03' in n.ran, n
    yield 'only what did not pass runs a second time, and then where it passed', [c[0][c[0].index('--rows') + 1] for c in n.calls if 'a/01' in c[0]] == ['1,2', '2', '2'], n
    then = next(c for c in n.calls if c[2] != n.calls[0][2])
    yield 'where it passed: the files of that commit with the brief as it is now', then[3] == 'january' and 'docs/streams/a/brief-01-now.md' in then[4] and 'docs/streams/graph-repos.yaml' in then[4] and 'docs/streams/a/brief-02-now.md' not in then[4], n
    yield 'where it passed: closed like the others, with modules of its own, and nothing is left of it', {'--ci', '--dry-run', '--build-cache'} <= set(then[0]) and '--module-cache' not in then[0] and not pathlib.Path(then[2][0]).exists(), n
    yield 'where it passed: beside the clone, with its origin', pathlib.Path(then[2][0]).parent == n.r and then[2][1] == 'https://forge.invalid/acme/app.git', n
    yield 'the reason says that it passes there', '(passes here at ' in n.under('Passed before and fail now') and '| do not pass here, nor where they passed before | 0 |' in n.summary, n
    no = said('1: fail exit: want 0, got 7 (2s)\nVERIFY: FAIL\n', 1)
    n = night(a_02=[no, no], then_a_02=[said('1: fail no docker here (2s)\nVERIFY: FAIL\n', 1)])
    yield 'one that does not pass where it passed before either: green, listed with both reasons', n.code == 0 and re.search('- a/02, check 1: `at [0-9a-f]{12}, where it passed: no docker here; now: exit: want 0, got 7`', n.under('Not known')) and '| still pass | 3 |' in n.summary, n
    n = night(board=BOARD[1:2], a_02=[no, no], then_a_02=[no])
    yield 'nothing passes on this machine, then or now: red', n.code == 1 and 'not fit for the job' in ''.join(n.errors()), n
    old = lambda n: [c[3] for c in n.calls if c[2] != n.calls[0][2]]
    n = night(a_02=[no, no], record={'commit': '0' * 40})
    yield 'a commit that main does not have: main as it was then', n.code == 1 and old(n) == ['january'], n
    n = night(a_02=[no, no], record={'commit': None, 'at': '2026-02-10T00:00:00Z'})
    yield 'a record that names only the day counts to its end', n.code == 1 and old(n) == ['february'], n
    n = night(a_02=[no, no], record={'commit': None}, landed=2)
    yield 'main as it was then, but not before the work landed', n.code == 1 and old(n) == ['february'], n
    ran = lambda at, i: json.dumps({'kind': 'run', 'at': at, 'run': {'checks': [{'id': i, 'result': 'pass'}]}}) + '\n'
    n = night(a_01=[fail, said('2: fail no (2s)\nVERIFY: FAIL\n', 1)], before={'docs/streams/a/records/01/import.jsonl': ran('2026-01-10T00:00:00Z', '2') + ran('2026-02-10T00:00:00Z', '1')})
    yield 'the last pass of this check counts, not of another', old(n) == ['january'], n
    own = json.dumps(json.loads(ran('2026-01-10T00:00:00Z', '2')), indent=2) + '\n'
    n = night(a_01=[fail, said('2: fail no (2s)\nVERIFY: FAIL\n', 1)], before={'docs/streams/a/records/01/import.jsonl': ran('2026-02-10T00:00:00Z', '1'), 'docs/streams/a/records/01/run.json': own})
    yield 'a run that has a file of its own, written over many lines, is read too', old(n) == ['january'], n
    n = night(a_02=[no, no], record={'kind': 'state'})
    yield 'no run to compare with: red', n.code == 1 and not old(n) and any('a/02 check 1 passed before and fails now' in e for e in n.errors()), n
    n = night(a_01=[fail])
    yield 'a pass at the second try: green, and listed', n.code == 0 and '- a/01, check 2:' in n.under('Passed only at the second try'), n
    unsure = said('1: unknown netns: sandbox refused (1ms)\nVERIFY: UNKNOWN\n', 2)
    n = night(a_02=[unsure, unsure])
    yield 'one could not be run: red, named, and not called a failure', n.code == 1 and any('a/02 check 1 passed before and could not be run now' in e for e in n.errors()) and '- a/02, check 1: `netns: sandbox refused (passes' in n.under('Passed before and could not be run now') and '| **passed before and fail now** | 0 |' in n.summary, n
    held = said('1: held needs a login to the forge, which this runner does not grant (0s)\nVERIFY: HELD\n', 2)
    n = night(a_02=[held])
    yield 'one needs what this machine lacks: green, listed with the reason, run once', n.code == 0 and '- a/02, check 1: `needs a login to the forge' in n.under('Left out: they need more') and sum('a/02' in c[0] for c in n.calls) == 1, n
    n = night(a_02=[said('1: unknown it has no command (0s)\nVERIFY: UNKNOWN\n', 2)])
    yield 'one without a command cannot be repeated: green, listed', n.code == 0 and '- a/02, check 1: `cannot be repeated: it has no command`' in n.under('Left out: they need more'), n
    n = night(a_02=[said('1: held its command did what it should; now a model answers (3s)\nVERIFY: HELD\n', 2)])
    yield 'the command of a question to a model counts as run', n.code == 0 and '| still pass | 4 |' in n.summary and 'a/02' not in n.summary, n

    lacks = 'unknown the shell could not run the command (exit 127): /bin/bash: line 1: {}: command not found (1ms)\nVERIFY: UNKNOWN\n'
    n = night(a_02=[said('1: ' + lacks.format('shellcheck'), 2)])
    yield 'a program that the machine lacks: green, listed with its name', n.code == 0 and '- a/02, check 1: `needs the program shellcheck' in n.under('Left out: they need more'), n
    n = night(a_02=[said('1: ' + lacks.format('go'), 2)] * 2)
    yield 'a program that the job provides: red', n.code == 1 and '- a/02, check 1:' in n.under('Passed before and could not be run now'), n
    n = night(a_02=[said('1: ' + lacks.format('./tools/x.sh').replace('command not found', 'No such file or directory'), 2)] * 2)
    yield 'a script of the repository that is gone: red', n.code == 1 and '- a/02, check 1:' in n.under('Passed before and could not be run now'), n

    refuses = 'every test that failed needs something that a sandbox does not give: bwrap: setting up uid map: Read-only file system (1ms)\n'
    refused = said('1: unknown ' + refuses + 'VERIFY: UNKNOWN\n', 2)
    n, top = night(a_02=[refused]), lambda n: n.summary.splitlines()[2]
    yield 'tests that need what no sandbox gives, and passed there before: green, left out', n.code == 0 and '- a/02, check 1: `every test that failed needs' in n.under('Left out: they need more') and '| still pass | 3 |' in n.summary, n
    yield 'named at the top as newly left out, with the reason and what this job does not know', top(n).startswith('**Newly left out: a/02 check 1, `every test that failed needs something') and '(passes here at ' in top(n) and 'keeps nothing from one night to the next' in top(n) and '::warning title=a/02 check 1 passed before and is left out now::' in n.out and not n.errors(), n
    n = night(a_02=[refused], then_a_02=[refused])
    yield 'the same, and not possible where it passed before either: left out, and not new', n.code == 0 and 'Newly' not in n.summary and '- a/02, check 1:' in n.under('Left out: they need more') and '| do not pass here, nor where they passed before | 0 |' in n.summary, n
    yield 'the same: no warning', '::warning' not in n.out, n
    chown = lambda folder: said('1: unknown ' + refuses.split('bwrap')[0] + f'chown /tmp/{folder}/x.sock: invalid argument (1ms)\nVERIFY: UNKNOWN\n', 2)
    n = night(a_02=[chown('T1')], then_a_02=[chown('T2')])
    yield 'the same in another temporary folder: not new', n.code == 0 and 'Newly' not in n.summary and '- a/02, check 1:' in n.under('Left out: they need more'), n
    for name, then in {'was refused something else there': chown('T1'), 'fails there for another reason': said('1: fail no docker here (1ms)\nVERIFY: FAIL\n', 1), 'could not be run there for another reason': said('1: unknown Go modules could not be downloaded: x (1ms)\nVERIFY: UNKNOWN\n', 2), 'gave no answer there': said('', 1)}.items():
        n = night(a_02=[refused], then_a_02=[then])
        yield f'the same, and it {name}: named at the top, as nobody knows', n.code == 0 and top(n).startswith('**Newly left out: a/02 check 1, ') and '(not compared with ' in top(n), n
    n = night(a_02=[refused], record={'kind': 'state'})
    yield 'the same, and nobody knows where it passed: named at the top', n.code == 0 and '(no commit is known where it passed)' in top(n) and top(n).startswith('**Newly left out: a/02 check 1, '), n
    n = night(a_02=[refused | {'sleep': 3}], minutes='0.03')
    yield 'the same, and no time to compare: named at the top', '(not compared with ' in top(n) and top(n).startswith('**Newly left out: a/02 check 1, '), n
    n = night(a_02=[no, no], then_a_02=[refused])
    yield 'it fails now, and at the old commit it only lacked a sandbox: red', n.code == 1 and '- a/02, check 1: `exit: want 0, got 7 (at ' in n.under('Passed before and fail now'), n
    n = night(a_02=[said('1: fail ' + refuses + 'VERIFY: FAIL\n', 1)] * 2)
    yield 'the same words in a failure: red, and not left out', n.code == 1 and 'Newly' not in n.summary and '- a/02, check 1:' in n.under('Passed before and fail now'), n

    lie = said('1: fail exit: want 0, got 1 (1s)\n2: pass  (1s)\n2: fail no (1s)\nVERIFY: FAIL\n', 1)
    n = night(a_01=[lie, lie])
    yield 'output that looks like an answer makes that answer unknown, never a pass', n.code == 1 and '- a/01, check 2: `its answer could not be told' in n.under('Passed before and could not be run now'), n
    n = night(a_01=[said('1: pass  (1s)\nVERIFY: PASS\n', 0)] * 2)
    yield 'a check without an answer: red', n.code == 1 and '- a/01, check 2: `statusgen said nothing of it (passes' in n.under('Passed before and could not be run now'), n
    n = night(a_02=[said('1: pass  (1s)\nVERIFY: FAIL\n', 1)] * 2)
    yield 'an exit that the answers do not explain: red', n.code == 1 and 'ended with 1, which its answers do not explain' in n.summary, n
    n = night(a_02=[said('1: pass  (1s)\n1 before the change: pass  (1s)\nVERIFY: FAIL\n', 1)] * 2)
    yield 'that a check passes without the work too was judged before: green', n.code == 0, n
    n = night(a_02=[said('1: fail 100% `y` (1s)\n::error::x\n::set-output name=x::y\nVERIFY: FAIL\n', 1)] * 2)
    stops = re.findall(r'^::stop-commands::(\w+)$', n.out, re.M)
    yield 'GitHub obeys nothing that a check prints', len(stops) >= 4 and all(n.out.count(f'\n::{w}::') == 1 for w in stops) and all(n.out.rfind(f'::stop-commands::{w}') < n.out.find('::set-output') < n.out.find(f'\n::{w}::') for w in stops[1:2]) and any('100%25' in e for e in n.errors()), n

    n = night(minutes='0')
    yield 'no time left: red, and what was not reached is listed', n.code == 1 and not n.ran and '- a/01, check 1, 2:' in n.under('Not reached tonight') and 'not every check was reached' in ''.join(n.errors()), n
    n = night(a_02=[said('1: pass  (1s)\nVERIFY: PASS\n', 0, writes='new.txt')])
    yield 'a run that changed the clone: red', n.code == 1 and 'the clone is not as it was' in ''.join(n.errors()), n
    n = night(export=2)
    yield 'no board: red, nothing runs', n.code == 1 and not n.ran and 'could not read the board' in ''.join(n.errors()), n
    n = night(board=[brief('a/01', 'done', {'1': 'unknown'})])
    yield 'nobody has a pass: red, because nothing is known', n.code == 1 and 'no check of a delivered brief has a pass' in ''.join(n.errors()) and '- a/01, check 1:' in n.summary, n

    many = [brief(f'c/{i:02}', 'done', {'1': 'pass'}) for i in range(1, 12)]
    slow = json.dumps({'kind': 'run', 'at': '2026-01-01T01:00:00Z', 'run': {'started': '2026-01-01T00:00:00Z', 'checks': [{}]}})
    records = {'docs/streams/c/records/05/run.json': slow + '\n', 'docs/streams/c/records/06/import.jsonl': '{"kind": "run", "run": {"checks": null}}\nno json\n'}
    parts = [night(board=many, part=f'{i}/3', before=records) for i in (1, 2, 3)]
    yield 'the parts run every brief once', sorted(b for p in parts for b in p.ran) == [b['id'] for b in many] and all(p.code == 0 for p in parts), parts[0]
    yield 'one that took an hour last time has a part to itself', any(list(p.ran) == ['c/05'] for p in parts), parts[0]
    long = [brief('c/05', 'done', {str(i): 'pass' for i in range(1, 6)}), *many[:3]]
    split = [night(board=long, part=f'{i}/6', before=records).calls for i in range(1, 7)]
    yield 'a long brief is divided over the parts, each check once', sorted(c[0][c[0].index('--rows') + 1] for p in split for c in p if 'c/05' in c[0]) == list('12345') and max(sum('c/05' in c[0] for c in p) for p in split) == 1, parts[0]
    yield 'the list of what has no pass stands in one part', [bool(night(part=f'{i}/2').under('Left out, in all parts')) for i in (1, 2)] == [True, False], parts[0]
    n = night(part='2/9')
    yield 'a part without work: green', n.code == 0, n
    n = night(board=[brief('d/01', 'done', {'1': 'pass'})] + [brief(f'd/{i}', 'done', {'1': 'unknown'}) for i in range(10, 16000)])
    yield 'a summary that is too long is cut and says so', len(n.summary.encode()) < 1 << 20 and 'The rest is in the log' in n.summary and 'd/15999' in n.out, n


def workflow_cases(text):
    code = '\n'.join(line for line in text.splitlines() if not line.lstrip().startswith('#')) + '\n'
    head, _, jobs = code.partition('\njobs:\n')
    steps = re.split(r'(?m)^      - ', jobs)[1:]
    last = steps[-1]
    yield 'it starts at night and by hand, and by nothing else', re.search(r'(?m)^on:\n(( +.*)?\n)*', head) and re.findall(r'(?m)^  (\w+):', head.split('\non:\n', 1)[-1].split('\npermissions:', 1)[0]) == ['schedule', 'workflow_dispatch']
    yield 'its token reads the repository and nothing else', '\npermissions:\n  contents: read\n\n' in head and code.count('permissions:') == 1 and 'write' not in code
    yield 'one job, for merged code only', re.findall(r'(?m)^  (\S.*)', jobs) == ['rerun:'] and "github.ref == 'refs/heads/main'" in jobs.split('steps:')[0]
    yield 'on a machine that is new each time and can be told to close a check', re.findall(r'runs-on: (.*)', code) == [RUNS_ON] and not re.search(r'\b(container|services)\b', code)
    yield 'no part ends another', 'fail-fast: false' in code and 'cancel-in-progress: false' in code
    parts = [int(n) for n in re.search(r'part: \[(.*)\]', code)[1].split(',')]
    yield 'the parts are 1 to n, and each knows n', parts == list(range(1, len(parts) + 1)) and 'PART: ${{ matrix.part }}/${{ strategy.job-total }}' in last
    minutes, limit = int(re.search(r'MINUTES: "(\d+)"', code)[1]), int(re.search(r'timeout-minutes: (\d+)', code)[1])
    yield 'the job outlives its last check and the preparation, and GitHub outlives the job', minutes + 45 + 30 <= limit <= 360
    yield 'the job has the roster to give', all(re.search(rf'(?m)^          {k}: \$\{{\{{ vars\.{k}\b', code) for k in ROSTER[1:])
    yield 'no secret, and no token where checks run', 'secrets.' not in code and all('token' not in s.lower() for s in steps[2:]) and 'github.token' not in head
    yield 'a login is not left in the clone', 'actions/checkout' not in code or 'persist-credentials: false' in code
    yield 'nothing goes on after a step that failed', 'continue-on-error' not in code and not re.search(r'if: .*(always|failure|cancelled)', code) and '|| true' not in code and all('\n          set -euo pipefail\n' in s for s in steps[:4])
    yield 'it tries first whether a check can be closed', any(f'if ! {FOLDER}/unshare --user --map-root-user --net --pid --mount --fork --mount-proc true; then\n' in s and 'exit 1' in s for s in steps[:-1])
    give = next((n for n, s in enumerate(steps) if 'apparmor_parser --replace' in s), len(steps))
    rules = re.findall(r"(?s)<<'PROFILE'\n(.*?)\n *PROFILE\n", text)  # not of code: in a profile `#include` is no comment
    yield 'only these two programs may make a user namespace, in a folder of root', [r.split() for r in rules] == [PROFILE.split()] and all(re.search(rf'(?m)^ *sudo install (-D )?-o root -g root -m 0755 \S+ {FOLDER}/{f}$', code) for f in ('bin/statusgen', 'unshare')) and 'sysctl' not in code
    yield 'root installs the two programs, writes and loads the profile, and does nothing else', re.findall(r'\bsudo\s+(\S+)', code) == ['install', 'install', 'tee', 'apparmor_parser'] and re.findall(r'(?m)^ *sudo ((?:tee|apparmor_parser)\b.*)', code) == ["tee /etc/apparmor.d/main-rerun >/dev/null <<'PROFILE'", 'apparmor_parser --replace /etc/apparmor.d/main-rerun']
    yield 'they may before it is tried', give < next((n for n, s in enumerate(steps) if '/unshare --user' in s), -1)
    yield 'the checks are run by that statusgen, and find it', f'--statusgen {FOLDER}/bin/statusgen' in last and f'echo {FOLDER}/bin\n' in code
    yield 'the checks get the files of the commit: sums that the download noted are taken back, and any other change ends it', re.search(r"(?m)^ *done\n *git checkout --quiet -- '\*go\.sum'\n *git diff --stat --exit-code$", code)
    yield 'the files are those of the commit that the run is about', re.search(r'(?m)^ *again git clone .*\\\n.*/src"\n *git -C "\$\{RUNNER_TEMP\}/src" checkout -q --detach "\$GITHUB_SHA"$', code) and re.findall(r'\bcheckout\b.*', code) == ['checkout -q --detach "$GITHUB_SHA"', "checkout --quiet -- '*go.sum'"]
    yield 'Go is unpacked only after its checksum was compared', re.search(r'(?m)^  GO_LINUX_AMD64_SHA256: "[0-9a-f]{64}"$', head) and re.search(r'(?s)\n *set -euo pipefail\n *curl [^\n]* -o "(\S+/go\.tar\.gz)"\n *echo "\$\{GO_LINUX_AMD64_SHA256\}  \1" \| sha256sum -c -\n.*-xzf "\1"', code) and code.count('curl ') == 1 and code.count('GO_LINUX_AMD64_SHA256') == 2
    yield 'go compares each module with its sum, and a new sum with the database', not re.search(r'GO(NO)?SUM|GOPRIVATE|GOINSECURE|GOPROXY|-mod(file)?[= ]', code) and '\n      GOENV: "off"\n      GOTOOLCHAIN: local\n' in code and re.findall(r'GOFLAGS.*', code) == ['GOFLAGS="']
    yield 'an action is named by its commit', all(re.fullmatch(r'[\w./-]+@[0-9a-f]{40}( #.*)?', u) for u in re.findall(r'\buses["\']? *: *(.*)', code))
    yield 'a download that breaks off is tried again', all('--retry 5 --retry-all-errors' in c for c in re.findall(r'\bcurl .*', code)) and all(c.startswith('again ') for c in re.findall(r'(?:again )?(?:git clone|go mod download)\b', code)) and all('again() {' in s for s in steps if 'again g' in s)
    yield 'the whole Go toolchain is on the path, or the sandbox hides it', re.search(r'echo "\$\{RUNNER_TEMP\}/go-toolchain/go"\n', code)
    yield 'it ends with the script', 'python3 -I .github/scripts/main-rerun.py' in last and all(f'--{f} ' in last for f in ('root', 'part', 'minutes', 'module-cache', 'build-cache'))


SCRIPT_BREAKS = [
    ("[text] if f.suffix == '.json' else ", ''),
    ("DELIVERED = ('implemented', 'verified', 'done')", "DELIVERED = ('verified', 'done')"),
    ("b.get('archived') or ", ''), (" or b.get('issue')", ''),
    ("if c['result'] == 'pass':", "if c['result'] in ('pass', 'fail'):"),
    ("'--ci', '--dry-run'", "'--ci'"), ("'--ci', '--dry-run'", "'--dry-run'"),
    ("{k: v for k, v in os.environ.items() if k in ('PATH', 'TMPDIR', 'LANG', 'HTTPS_PROXY', 'NO_PROXY', 'SSL_CERT_FILE', *ROSTER)}", 'dict(os.environ)'), (", *ROSTER)}", ')}'),
    ('if len(said[i]) == 1 else', 'if said[i] else'),
    ("if code != {'pass': 0, 'fail': 1}.get(worst, 2) and 'unknown' not in results and not (code in (1, 2) and BEFORE.search(out)):", 'if False:'),
    ('return 1 if trouble or broke or unsure or late else 0', 'return 1 if trouble or unsure or late else 0'),
    ('return 1 if trouble or broke or unsure or late else 0', 'return 1 if trouble or broke or late else 0'),
    ('return 1 if trouble or broke or unsure or late else 0', 'return 1 if trouble or broke or unsure else 0'),
    ('return 1 if trouble or broke or unsure or late else 0', 'return 1 if broke or unsure or late else 0'),
    ('if dirty.returncode or dirty.stdout:', 'if False:'),
    ('if board.returncode != 0:', 'if False:'), ('if not any(shares):', 'if False:'),
    ('            if time.monotonic() > self.stop:', '            if False:'),
    ('for brief, ids in shares[part - 1]:', 'for brief, ids in sum(shares, []):'),
    ('n = load.index(min(load))', 'n = 0'), ('return max(last[1], 1.0)', 'return 30.0'),
    ('left if part == 1 else []', 'left'), ('got.update(second)', ''), ('            if again and', '            if False and'),
    (' and not (code in (1, 2) and BEFORE.search(out))', ''), ('n = max(1, int(UNIT // each))', 'n = len(ids)'), ('prefix=\'main-rerun-then-\', dir=self.root.parent', 'prefix=\'main-rerun-then-\''),
    ("self.git('remote', 'set-url', 'origin', self.git('remote', 'get-url', 'origin'), at=at)", 'pass'),
    ('if why in NO_COMMAND', 'if False'), ("if folder and not (at and flag == '--module-cache')", 'if folder'),
    ("if before[i][0] == 'pass' or before[i][1] == ASKED:", 'if True:'), ("if before[i][0] == 'pass' or before[i][1] == ASKED:", 'if False:'),
    ("c.get('id') == check and ", ''), ("if (commit := last.get('commit')) and known(commit):", "if commit := last.get('commit'):"),
    (".replace('T00:00:00Z', 'T23:59:59Z')", ''), ('if landed and known(landed) and', 'if False and'), ('elif never and not still:', 'elif False:'),
    ("self.git('checkout', '-q', head, '--', *now, at=at)", 'pass'), ('(path, records(brief), REGISTER)', '(path, records(brief))'), ('shutil.rmtree(at, ignore_errors=True)', 'pass'), ('return self.ask(brief, ids, at)', 'return self.ask(brief, ids)'),
    (" or got[i][1].startswith(REFUSED):", ':'), ("elif got[i][0] == 'held' and PATH.sub('/', before[i][1]) == PATH.sub('/', got[i][1]):", "elif got[i][0] == 'held':"), ("elif got[i][0] == 'held' and PATH.sub('/', before[i][1]) == PATH.sub('/', got[i][1]):", "elif got[i][0] == 'held' and before[i][1].startswith(REFUSED):"), ("PATH.sub('/', before[i][1]) == PATH.sub('/', got[i][1])", 'before[i][1] == got[i][1]'), ('                        refused.add(i)', '                        pass'),
    ("elif got[i][0] == 'fail' and before[i][1].startswith(REFUSED):", 'elif False:'), (' and i not in refused]', ' and False]'), ("if result == 'held' and why.startswith(REFUSED) and", "if result == 'held' and"), ("if result == 'held' and why", 'if why'),
    (" for i in bad if got[i][0] == 'held'}", ' for i in ()}'), (", why, 'warning')", ', why)'),
    ('        if gone:', '        if False:'), ('text[1:1] =', 'text +='),
    ("if r == 'unknown' and why.startswith(REFUSED)", 'if False'), ("if r == 'unknown' and why.startswith(REFUSED)", 'if why.startswith(REFUSED)'),
    (' and m[1] not in PROVIDED', ''), ("(m := MISSING.search(why))", "(m := re.search('(exit 127)', why))"), ('return got | {', 'return got or {'),
    ("shaky += [", "_ = ["), ("if result == 'pass' or why == ASKED:", "if result == 'pass':"),
    ("print(f'::stop-commands::{word}\\n{out}\\n::{word}::', flush=True)", 'print(out, flush=True)'),
    ('if len(text.encode()) > SUMMARY:', 'if False:'), (".replace('%', '%25')", ''),
    ("{'fail': broke, 'unknown': unsure, 'held': held}", "{'fail': broke, 'unknown': held, 'held': held}"),
]
WORKFLOW_BREAKS = [
    ('          ASSAY_BLESS_LOGIN: ${{ vars.ASSAY_BLESS_LOGIN }}\n', ''),
    ('  workflow_dispatch:\n', '  workflow_dispatch:\n  pull_request:\n'), ('  workflow_dispatch:\n', '  workflow_dispatch:\n  push:\n'),
    ('  contents: read\n', '  contents: write\n'), ('  contents: read\n', '  contents: read\n  issues: read\n'),
    ("github.ref == 'refs/heads/main'", 'true'), (f'runs-on: {RUNS_ON}', 'runs-on: ubuntu-latest'),
    ('fail-fast: false', 'fail-fast: true'), ('part: [1, 2,', 'part: [1, 3,'), ('/${{ strategy.job-total }}', '/2'),
    ('timeout-minutes: ', 'timeout-minutes: 1 #'), ('        env:\n          TMPDIR', '        env:\n          GH_TOKEN: ${{ github.token }}\n          TMPDIR'),
    ('unshare --user', 'true --user'), ('timeout-minutes: 330', 'timeout-minutes: 400'),
    ('{bin/statusgen,unshare}', '**'), ('            userns,\n', ''), ('sudo install -D -o root -g root', 'install -D'), ('sudo install -o root -g root', 'sudo install'),
    ('sudo apparmor_parser --replace', 'echo'), ('sudo apparmor_parser --replace /etc/apparmor.d/main-rerun', 'sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0'),
    ('if ! /opt/main-rerun/unshare', 'if ! unshare'), ('--statusgen /opt/main-rerun/bin/statusgen', '--statusgen "${RUNNER_TEMP}/statusgen"'), ('            echo /opt/main-rerun/bin\n', ''),
    ('          git -C "${RUNNER_TEMP}/src" checkout -q --detach "$GITHUB_SHA"\n', ''), ('--detach "$GITHUB_SHA"', '--detach origin/main'),
    ('          echo "${GO_LINUX_AMD64_SHA256}  ${RUNNER_TEMP}/go.tar.gz" | sha256sum -c -\n', ''), (' | sha256sum -c -\n', ' | sha256sum -c - || true\n'),
    ('            echo "GOFLAGS="\n', '            echo "GOFLAGS="\n            echo "GOSUMDB=off"\n'), ('      GOWORK: "off"\n', '      GOWORK: "off"\n      GONOSUMDB: "*"\n'), ('echo "GOFLAGS="', 'echo "GOFLAGS=-mod=mod"'), ('          go build -o', '          go build -mod=mod -o'),
    ('          PROFILE\n', '          profile more /usr/bin/bash flags=(unconfined) {\n            userns,\n          }\n          PROFILE\n'), ('          sudo apparmor_parser', '          echo "profile more /usr/bin/bash flags=(unconfined) { userns, }" | sudo tee /etc/apparmor.d/more\n          sudo apparmor_parser'),
    ('/opt/main-rerun/unshare\n', '/opt/main-rerun/unshare\n          sudo chmod -R a+w /opt/main-rerun\n'), (' --net --pid', ' --pid'),
    ('    steps:\n', '    steps:\n      - uses: actions/cache@v4\n'), ('    steps:\n', '    steps:\n      - name: more\n        uses: actions/setup-go@main # v6\n'),
    ('--replace /etc/apparmor.d/main-rerun\n', '--replace /etc/apparmor.d/main-rerun && sudo chmod -R a+w /opt/main-rerun\n'), ('--replace /etc/apparmor.d/main-rerun\n', '--replace /etc/apparmor.d/main-rerun; sudo\tchmod -R a+w /opt/main-rerun\n'), ('--replace /etc/apparmor.d/main-rerun\n', '--replace /etc/apparmor.d/\n'),
    ('sudo tee /etc/apparmor.d/main-rerun ', 'sudo tee /etc/apparmor.d/main-rerun /etc/apparmor.d/more '), ('          include <tunables/global>\n', '          include <tunables/global>\n          #include "/tmp/more"\n'),
    ('--detach "$GITHUB_SHA"\n', '--detach "$GITHUB_SHA"\n          git -C "${RUNNER_TEMP}/src" checkout -q origin/main\n'), ('          set -euo pipefail\n          cfg=', '          cfg='),
    (' | sha256sum -c -\n', ' | sha256sum -c -\n          curl -fsSL --retry 5 --retry-all-errors https://go.dev/x -o "${RUNNER_TEMP}/go.tar.gz"\n'), ('      GOENV: "off"\n', '      GOENV: "off"\n      GO_LINUX_AMD64_SHA256: "0"\n'),
    ('          go build -o', '          go build -mod mod -o'), ('GOTOOLCHAIN: local', 'GOTOOLCHAIN: auto'), ('GOENV: "off"', 'GOENV: /tmp/env'), ('      GOWORK: "off"\n', '      GOWORK: "off"\n      GOPROXY: direct\n'),
    (f'    runs-on: {RUNS_ON}\n', f'    runs-on: {RUNS_ON}\n    container: ubuntu:24.04\n'), ('    steps:\n', '    steps:\n      - "uses": actions/cache@v4\n'), ('jobs:\n', 'jobs:\n  one-more:\n    uses: a/b/.github/workflows/x.yml@' + 'a' * 40 + '\n    secrets: inherit\n'),
    ("          git checkout --quiet -- '*go.sum'\n", ''), ('git diff --stat --exit-code', 'git diff --stat'),
    (' --retry 5 --retry-all-errors', ''), ('again git clone', 'git clone'), ('              again go mod download', '              go mod download'), ('          again go mod download\n', '          go mod download\n'),
    ('          again() { for n', '          once() { for n'), ('            echo "${RUNNER_TEMP}/go-toolchain/go"\n', ''), ('--minutes "$MINUTES"', ''),
    ('      - name: Run the checks again\n', '      - name: Run the checks again\n        if: always()\n'),
]


def main():
    if WORKFLOW is None:
        sys.exit('no main-rerun.yml found, so nothing was tested')
    workflow, failed, count = WORKFLOW.read_text(encoding='utf-8'), 0, 0
    at = pathlib.Path(tempfile.mkdtemp())
    try:
        for name, held, n in [*script_cases(at, SCRIPT), *((*c, None) for c in workflow_cases(workflow))]:
            count += 1
            if not held:
                failed += 1
                print(f'FAIL: {name}\n' + (f'{n.out[-3000:]}\n{n.summary[-2000:]}' if n else ''))
        for what, text, breaks, cases in () if sys.argv[1:] == ['--cases'] else (('script', SCRIPT, SCRIPT_BREAKS, lambda t: script_cases(at, t)), ('workflow', workflow, WORKFLOW_BREAKS, workflow_cases)):
            def caught(b):
                try:
                    return b[0] in text and any(not c[1] for c in cases(text.replace(*b, 1)))
                except Exception:  # a case that cannot even be asked has noticed
                    return True

            with concurrent.futures.ThreadPoolExecutor(8) as pool:
                seen = list(pool.map(caught, breaks))
            for (old, new), noticed in zip(breaks, seen):
                count += 1
                if not noticed:
                    failed += 1
                    print(f'FAIL: nobody notices in the {what}: {old.strip()!r} -> {new.strip()!r}')
    finally:
        shutil.rmtree(at, ignore_errors=True)
    print(f'main-rerun: {count - failed} of {count} held')
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(main())
