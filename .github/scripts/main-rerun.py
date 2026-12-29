#!/usr/bin/env python3
"""Runs the checks of delivered briefs again and names each that passed before and does not now.

A pass that is on record does not go stale when a file that the check reads changes. Instead this
runs every night: for each brief that is implemented, verified or done and not archived, every
check whose last answer at its present text is a pass.

    main-rerun.py --statusgen PATH --root CLONE --part 3/8 --minutes 180 [--module-cache DIR] [--build-cache DIR]

The parts divide the briefs, so that several jobs share a night. Each runs what a machine without
any login can run; statusgen decides that, closes every check in a sandbox without network and
gives it no variable of this job. Nothing is written into the clone.

A check that does not pass runs once more, and then on this machine at the commit where it passed
last. If it passes there, main broke it. If not, it is something outside this repository, such as a
program that this machine lacks, so it says nothing of the work here and is only listed.

A check that asks for something that no lane of this job has is left out and listed at once. One
whose failed tests all need what a sandbox does not give is left out too, but it does not run a
second time, only at the commit where it passed last. Unless it is refused there too, it is named at
the top as newly left out, with a warning. This job keeps nothing from one night to the next, so it
is named every night until a newer run is on record.

Exit 0 says that no check was found broken, and 1 that one is or that this could not be found out.
"""
import argparse
import collections
import datetime
import json
import os
import pathlib
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import time

REGISTER = 'docs/streams/graph-repos.yaml'  # names the repositories that a check may read beside this one
DELIVERED = ('implemented', 'verified', 'done')
# Who is trusted, of which statusgen gives a check that lints a copy. It takes them from here only in CI.
ROSTER = ('GITHUB_ACTIONS', 'ASSAY_BLESS_LOGIN', 'ASSAY_TRUSTED_LOGINS', 'ASSAY_TRUSTED_BOT_SLUGS', 'ASSAY_ALLOWED_REPOS', 'ASSAY_HUMAN_LOGIN_MAP',
          'ASSAY_STRONG_MODELS', 'ASSAY_VERIFIER_PUBKEY', 'ASSAY_HOME_REPO')
NOT_PASSED = {
    'fail': 'its last run failed, which the board shows',
    'held': 'its last run could not carry it out',
    'unknown': 'no run on record answers it as it reads now',
}
ASKED = 'its command did what it should; now a model answers'
NO_COMMAND = ('it has no command', 'no matcher says what a pass is')
MISSING = re.compile(r'the shell could not run the command \(exit 127\): .*: ([\w.+-]+): command not found$')
# So says statusgen when the tests start a sandbox of their own, or give a file to another user. No machine changes that.
REFUSED = 'every test that failed needs something that a sandbox does not give: '
PATH = re.compile(r'/\S+')  # in that reason; a temporary folder has another name each time
PROVIDED = ('bash', 'git', 'go', 'python3', 'statusgen')  # the job sees to these, so one that is missing is a fault
LONGEST = 45  # minutes that statusgen lets one check ask for
LINE = re.compile(r'^(\S+): (pass|fail|held|unknown) (.*) \([^()\s]+\)$')
# The same check without the work, where it should fail. That was judged when the work was verified.
BEFORE = re.compile(r'^\S+ before the change: (pass|held|unknown) .* \([^()\s]+\)$', re.M)
UNIT = 1800  # seconds of one brief's checks that go to one part together
SUMMARY = 900_000  # bytes; GitHub drops a step's summary above 1 MiB


def records(brief):
    stream, number = brief.split('/', 1)
    return f'docs/streams/{stream}/records/{number}'


def runs(root, brief):
    """The runs on record of the brief."""
    for f in sorted((root / records(brief)).glob('*.json*')):
        text = f.read_text(encoding='utf-8')
        for line in [text] if f.suffix == '.json' else text.splitlines():  # statusgen indents a record that has its own file
            try:
                e = json.loads(line)
                if e['kind'] == 'run' and e['at'] and e['run'] is not None:
                    yield e
            except (ValueError, KeyError, TypeError):
                continue  # not for this script to judge: statusgen reads the records and the lint does


def seconds(root, brief):
    """How long one check of the brief took in its last run that says so; a guess without one."""
    last = ('', 30.0)
    for e in runs(root, brief):
        try:
            run = e['run']
            took = datetime.datetime.fromisoformat(e['at']) - datetime.datetime.fromisoformat(run['started'])
            last = max(last, (e['at'], took.total_seconds() / len(run['checks'])))
        except (ValueError, KeyError, TypeError, ZeroDivisionError):
            continue  # a run without times
    return max(last[1], 1.0)


def plan(root, board, parts):
    """What each part runs, and per brief why other checks are left out. The same in every part."""
    todo, left = {}, []
    for b in sorted(board['briefs'], key=lambda b: b['id']):
        if b['status'] not in DELIVERED or b.get('archived') or b.get('issue'):
            continue
        out = collections.defaultdict(list)
        for c in b.get('checks') or []:
            if c['result'] == 'pass':
                todo.setdefault(b['id'], []).append(c['id'])
            else:
                out[NOT_PASSED.get(c['result'], f"its last answer is {c['result']}")].append(c['id'])
        if not b.get('checks'):
            out['it has no checks'] = []
        left += [(b['id'], ids, why) for why, ids in out.items()]
    shares, load = [[] for _ in range(parts)], [0.0] * parts
    units = []
    for i, ids in todo.items():
        each = seconds(root, i)
        n = max(1, int(UNIT // each))
        units += [(each * len(ids[k:k + n]), i, ids[k:k + n]) for k in range(0, len(ids), n)]
    for cost, i, ids in sorted(units, key=lambda u: (-u[0], u[1:])):
        n = load.index(min(load))
        shares[n].append((i, ids))
        load[n] += cost
    return shares, left


def read(ids, out, code):
    """The answer to each id from what statusgen printed. Whatever does not add up is unknown."""
    said = collections.defaultdict(list)
    for line in out.splitlines():
        if (m := LINE.match(line)) and m[1] in ids:
            said[m[1]].append((m[2], m[3]))
    # The output of a check follows its line and could look like one.
    got = {i: said[i][0] if len(said[i]) == 1 else ('unknown', 'statusgen said nothing of it' if not said[i] else 'its answer could not be told from its output') for i in ids}
    results = {r for r, _ in got.values()}
    # A program that this machine lacks says nothing of the work.
    lacks = {i: m[1] for i, (r, why) in got.items() if r == 'unknown' and (m := MISSING.search(why)) and m[1] not in PROVIDED}
    worst = next((r for r in ('fail', 'unknown', 'held') if r in results), 'pass')
    if code != {'pass': 0, 'fail': 1}.get(worst, 2) and 'unknown' not in results and not (code in (1, 2) and BEFORE.search(out)):
        return {i: ('unknown', f'statusgen ended with {code}, which its answers do not explain') for i in ids}
    return got | {i: ('held', f'needs the program {name}, which this machine does not have') for i, name in lacks.items()} | {
        i: ('held', f'cannot be repeated: {why}') for i, (_, why) in got.items() if why in NO_COMMAND} | {
        i: ('held', why) for i, (r, why) in got.items() if r == 'unknown' and why.startswith(REFUSED)}


class Rerun:
    def __init__(self, a):
        self.a, self.root = a, a.root.resolve()
        self.stop = time.monotonic() + a.minutes * 60
        self.home = tempfile.mkdtemp(prefix='main-rerun-home-')
        # Of the variables of the job only these go further, so no token does.
        self.env = {k: v for k, v in os.environ.items() if k in ('PATH', 'TMPDIR', 'LANG', 'HTTPS_PROXY', 'NO_PROXY', 'SSL_CERT_FILE', *ROSTER)}
        self.env['HOME'] = self.home

    def statusgen(self, *args, limit=1800, cwd=None, **kw):
        return subprocess.run([str(self.a.statusgen.resolve()), *args], cwd=cwd or self.root, env=self.env, text=True, errors='replace', timeout=limit, stdin=subprocess.DEVNULL, **kw)

    def git(self, *args, at=None):
        env = self.env | {'GIT_CONFIG_GLOBAL': os.devnull, 'GIT_CONFIG_NOSYSTEM': '1'}
        p = subprocess.run(['git', '-c', 'user.name=main-rerun', '-c', 'user.email=main-rerun@example.invalid', *args], cwd=at or self.root, env=env, text=True, capture_output=True)
        if p.returncode:
            raise RuntimeError(f'git {args[0]}: {" ".join(p.stderr.split())[:200]}')
        return p.stdout.strip()

    def passed_at(self, brief, check, landed):
        """The commit of main where the check passed last, or None."""
        last = max((e for e in runs(self.root, brief) if any(c.get('id') == check and c.get('result') == 'pass' for c in e['run'].get('checks') or [])), key=lambda e: e['at'], default=None)
        if last is None:
            return None
        known = lambda c: subprocess.run(['git', 'merge-base', '--is-ancestor', c, 'HEAD'], cwd=self.root, env=self.env, capture_output=True).returncode == 0
        if (commit := last.get('commit')) and known(commit):
            return commit
        # A record without a commit that main has: main as it was then. A time of 00:00 says only the day.
        when = last['at'].replace('T00:00:00Z', 'T23:59:59Z')
        main = self.git('rev-list', '-1', '--first-parent', f'--before={when}', 'HEAD') or None
        if landed and known(landed) and (main is None or not self.git('rev-list', '-1', main, f'^{landed}')):
            return landed  # the work came later than that
        return main

    def then(self, brief, path, commit, ids):
        """What the checks as they read now say of the files of that commit, on this machine."""
        # Beside the clone and with its origin, by which statusgen finds the repositories next to it.
        head, at = self.git('rev-parse', 'HEAD'), tempfile.mkdtemp(prefix='main-rerun-then-', dir=self.root.parent)
        try:
            self.git('clone', '-q', '--no-checkout', '--no-tags', str(self.root), at)
            self.git('remote', 'set-url', 'origin', self.git('remote', 'get-url', 'origin'), at=at)
            self.git('checkout', '-q', '--detach', commit, at=at)
            stream, number = brief.split('/', 1)
            self.git('rm', '-rqf', '--ignore-unmatch', '--', f'docs/streams/{stream}/brief-{number}-*', records(brief), at=at)
            now = [p for p in (path, records(brief), REGISTER) if (self.root / p).exists()]
            self.git('checkout', '-q', head, '--', *now, at=at)
            self.git('commit', '-q', '--no-verify', '--allow-empty', '-m', 'the brief as it is now', at=at)
            self.git('update-ref', 'refs/remotes/origin/main', 'HEAD', at=at)
            return self.ask(brief, ids, at)
        finally:
            shutil.rmtree(at, ignore_errors=True)

    def ask(self, brief, ids, at=None):
        args = ['verifyrun', '--root', '.', '--brief', brief, '--rows', ','.join(ids), '--ci', '--dry-run']
        for flag, folder in (('--module-cache', self.a.module_cache), ('--build-cache', self.a.build_cache)):
            if folder and not (at and flag == '--module-cache'):  # an old commit names other modules, which statusgen fetches
                args += [flag, str(folder.resolve())]
        try:
            p = self.statusgen(*args, limit=max(self.stop - time.monotonic(), 0) + LONGEST * 60, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, cwd=at or self.root)
            out, code = p.stdout, p.returncode
        except subprocess.TimeoutExpired as e:
            out, code = (e.stdout or b'').decode(errors='replace') if isinstance(e.stdout, (bytes, type(None))) else e.stdout, -1
        # What a check prints is not for GitHub to obey.
        word = secrets.token_hex(16)
        print(f'::stop-commands::{word}\n{out}\n::{word}::', flush=True)
        return read(ids, out, code)

    def run(self):
        part, parts = self.a.part
        board = self.statusgen('export', '--root', '.', stdout=subprocess.PIPE)
        if board.returncode != 0:
            return self.end(f'statusgen could not read the board (exit {board.returncode}), so nothing was run', [])
        board = json.loads(board.stdout)
        shares, left = plan(self.root, board, parts)
        paths = {b['id']: b['path'] for b in board['briefs']}
        landed = {b['id']: (b.get('delivery') or {}).get('merge') for b in board['briefs']}
        if not any(shares):
            return self.end('no check of a delivered brief has a pass on record, so nothing was run and nothing is known', left)
        broke, unsure, shaky, held, late, never, gone, still = [], [], [], [], [], [], [], 0
        for brief, ids in shares[part - 1]:
            if time.monotonic() > self.stop:
                late.append((brief, ids, 'the time for this part was up'))
                continue
            print(f'== {brief}: {", ".join(ids)}', flush=True)
            got = self.ask(brief, ids)
            again = [i for i in ids if got[i][0] in ('fail', 'unknown')]
            if again and time.monotonic() < self.stop:
                print(f'== {brief}: {", ".join(again)} once more', flush=True)
                second = self.ask(brief, again)
                shaky += [(brief, [i], got[i][1]) for i in again if second[i][0] == 'pass' or second[i] == ('held', ASKED)]
                got.update(second)
            since, refused = collections.defaultdict(list), set()  # refused: at the old commit too
            for i in ids:
                if got[i][0] in ('fail', 'unknown') or got[i][1].startswith(REFUSED):
                    since[self.passed_at(brief, i, landed.get(brief))].append(i)
            for commit, bad in since.items():
                if commit is None:
                    got |= {i: (got[i][0], f'{got[i][1]} (no commit is known where it passed)') for i in bad if got[i][0] == 'held'}
                    continue
                print(f'== {brief}: {", ".join(bad)} at {commit[:12]}, where it passed', flush=True)
                try:
                    if time.monotonic() > self.stop:
                        raise RuntimeError('the time for this part was up')
                    before = self.then(brief, paths[brief], commit, bad)
                except RuntimeError as e:
                    got |= {i: (got[i][0], f'{got[i][1]} (not compared with {commit[:12]}: {e})') for i in bad}
                    continue
                for i in bad:
                    if before[i][0] == 'pass' or before[i][1] == ASKED:
                        got[i] = got[i][0], f'{got[i][1]} (passes here at {commit[:12]})'
                    elif got[i][0] == 'held' and PATH.sub('/', before[i][1]) == PATH.sub('/', got[i][1]):
                        refused.add(i)
                    elif got[i][0] == 'held':
                        got[i] = 'held', f'{got[i][1]} (not compared with {commit[:12]}: {before[i][1]})'
                    elif got[i][0] == 'fail' and before[i][1].startswith(REFUSED):
                        got[i] = 'fail', f'{got[i][1]} (at {commit[:12]} it only lacked what a sandbox does not give)'
                    else:
                        never.append((brief, [i], f'at {commit[:12]}, where it passed: {before[i][1]}; now: {got[i][1]}'))
                        del got[i]
            gone += [(brief, [i], why) for i, (result, why) in got.items() if result == 'held' and why.startswith(REFUSED) and i not in refused]
            for i, (result, why) in got.items():
                if result == 'pass' or why == ASKED:
                    still += 1
                else:
                    {'fail': broke, 'unknown': unsure, 'held': held}[result].append((brief, [i], why))
        dirty = subprocess.run(['git', 'status', '--porcelain'], cwd=self.root, env=self.env, text=True, capture_output=True)
        trouble = ''
        if dirty.returncode or dirty.stdout:
            trouble = 'the clone is not as it was: ' + ' '.join((dirty.stdout + dirty.stderr).split())[:300]
        elif shares[part - 1] and not still + len(broke) + len(unsure) + len(late) + len(held) + len(never):
            trouble = 'nothing was run'
        elif never and not still:
            trouble = 'no check passed here, not even where it passed before, so this machine is not fit for the job'
        return self.end(trouble, left if part == 1 else [], broke, unsure, late, shaky, held, never, still, gone)

    def end(self, trouble, left, broke=(), unsure=(), late=(), shaky=(), held=(), never=(), still=0, gone=()):
        part, parts = self.a.part
        count = lambda rows: sum(max(len(ids), 1) for _, ids, _ in rows)
        text = [f'### Checks of delivered briefs, run again: part {part} of {parts}', '', '| | checks |', '|---|---:|',
                f'| still pass | {still} |', f'| **passed before and fail now** | {count(broke)} |',
                f'| passed before and could not be run now | {count(unsure)} |', f'| not reached | {count(late)} |', f'| do not pass here, nor where they passed before | {count(never)} |', f'| need more than this machine has | {count(held)} |']
        if gone:
            text[1:1] = ['', '**Newly left out: ' + '; '.join(f'{brief} check {ids[0]}, `{plain(why)}`' for brief, ids, why in gone) + '.** Each has a pass on record, and is not known to have been refused where it passed. This job keeps nothing from one night to the next, so it names them every night until a newer run is on record.']
        if trouble:
            text += ['', f'**Red: {trouble}.**']
        for title, rows in (('Passed before and fail now', broke), ('Passed before and could not be run now', unsure), ('Not reached tonight', late),
                            ('Passed only at the second try', shaky), ('Not known: they do not pass on this machine at the commit where they passed before either', never),
                            ('Left out: they need more than this machine has', held),
                            ('Left out, in all parts: no pass on record, so none that could break', left)):
            if rows:
                text += ['', f'#### {title} ({count(rows)})', '']
                same = collections.defaultdict(list)
                for brief, ids, why in rows:
                    same[brief, why].extend(ids)
                text += [f'- {brief}' + (f', check {", ".join(ids)}' if ids else '') + f': `{plain(why)}`' for (brief, why), ids in same.items()]
        text = '\n'.join(text) + '\n'
        word = secrets.token_hex(16)
        print(f'::stop-commands::{word}\n{text}::{word}::')
        if len(text.encode()) > SUMMARY:
            text = text.encode()[:SUMMARY].decode(errors='ignore') + '\n\nThe rest is in the log of this job.\n'
        if to := os.environ.get('GITHUB_STEP_SUMMARY'):
            with open(to, 'a', encoding='utf-8') as f:
                f.write(text)
        for brief, ids, why in broke:
            say(f'{brief} check {ids[0]} passed before and fails now', why)
        for brief, ids, why in unsure:
            say(f'{brief} check {ids[0]} passed before and could not be run now', why)
        for brief, ids, why in gone:
            say(f'{brief} check {ids[0]} passed before and is left out now', why, 'warning')
        if late:
            say('not every check was reached', f'{count(late)} checks of this part, see the summary; more parts or more minutes are needed')
        if trouble:
            say('the checks were not run again as they should', trouble)
        return 1 if trouble or broke or unsure or late else 0


def plain(why):
    why = ' '.join(why.replace('`', "'").split())
    return why if len(why) <= 400 else why[:400] + ' ...'


def say(title, why, how='error'):
    clean = lambda s: plain(s).replace('%', '%25')
    print(f'::{how} title={clean(title).replace(":", "%3A").replace(",", "%2C")}::{clean(title)}: {clean(why)}')


def share(s):
    part, parts = (int(n) for n in s.split('/'))
    if not 1 <= part <= parts:
        raise ValueError(s)
    return part, parts


if __name__ == '__main__':
    p = argparse.ArgumentParser()
    p.add_argument('--statusgen', type=pathlib.Path, required=True)
    p.add_argument('--root', type=pathlib.Path, required=True)
    p.add_argument('--part', type=share, required=True)
    p.add_argument('--minutes', type=float, required=True)
    p.add_argument('--module-cache', type=pathlib.Path)
    p.add_argument('--build-cache', type=pathlib.Path)
    sys.exit(Rerun(p.parse_args()).run())
