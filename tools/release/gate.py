"""What stands between a release and the person who approves it.

wait      waits for the result of the smoke test on the release's own commit. The house runs the
          test and posts the commit status `smoke-gate`. Only a status from its App counts.
          While the release train is off nobody runs the test, so nothing is waited for,
          and the approval names what an earlier test of the commit gave. It runs by itself
          only for a release from main; for any other this only waits for one that has begun.
approver  names the person who approved this run in the `release` environment. It is needed when a
          program started the run, whichever it was: that account authorized nothing.
"""
import json
import os
import re
import time
import urllib.request

CONTEXT = 'smoke-gate'
JUDGE = 'assay-release-app[bot]'
TRAIN = 'github-actions[bot]'  # who starts a run with the workflow's own token
NOTICE = '::error title=Release train::'
RESULTS = {'success': 'passed', 'failure': 'FAILED', 'error': 'FELL OVER', 'pending': 'STILL RUNNING'}
SAID = {'FAILED': 'has failed', 'FELL OVER': 'fell over'}


def read(path):
    request = urllib.request.Request('https://api.github.com/repos/' + path, headers={
        'Authorization': 'Bearer ' + os.environ['GH_TOKEN'],
        'Accept': 'application/vnd.github+json', 'X-GitHub-Api-Version': '2022-11-28'})
    with urllib.request.urlopen(request, timeout=30) as answer:
        return json.load(answer)


def look(repo, sha, get):
    """What the newest status of the smoke test on sha says, or None when there is none."""
    for page in range(1, 11):
        found = get(f'{repo}/commits/{sha}/statuses?per_page=100&page={page}')  # newest first
        for s in found:
            if s['context'] == CONTEXT and (s.get('creator') or {}).get('login') == JUDGE:
                return RESULTS.get(s['state'])
        if len(found) < 100:
            return None
    raise OSError('too many statuses')


def wait(repo, sha, version, skip, comes=True, get=read, sleep=time.sleep, clock=time.monotonic, limit=5 * 3600, say=print):
    """Returns the result in words, and whether the release may go on."""
    end, tries = clock() + limit, 0
    while True:
        tries += 1
        try:
            result = look(repo, sha, get)
        except (OSError, ValueError, KeyError, TypeError) as error:
            say(f'The status could not be read: {error}')
            result = 'NOT READ'
            if skip and tries < 3:
                sleep(10)
                continue
        if skip:
            return result or 'NOT RUN', True
        if result == 'passed':
            return result, True
        if result in SAID:
            say(f'{NOTICE}The smoke test for {version} {SAID[result]}, so the release was stopped before its approval.')
            return result, False
        if result is None and not comes:
            say(f'{NOTICE}{version} was not started from main, and its commit has no smoke test, so the release was stopped before its approval. Start it from main, or have the commit tested first.')
            return 'NOT RUN', False
        if clock() >= end:
            say(f'{NOTICE}The smoke test for {version} gave no result in {limit // 3600} hours, so the release was stopped before its approval.')
            return result or 'NOT RUN', False
        sleep(60)


def approver(repo, run, get=read):
    """The one person who approved the environment `release` for this run."""
    people = {a['user']['login'] for a in get(f'{repo}/actions/runs/{run}/approvals')
              if a['state'] == 'approved' and a['user']['type'] == 'User'
              and any(e['name'] == 'release' for e in a['environments'])}
    if len(people) != 1:
        raise SystemExit(f'::error::{len(people)} people approved this run in the environment `release`, not one. Nothing is published without a name.')
    name = people.pop()
    if not re.fullmatch(r'[A-Za-z0-9-]{1,39}', name):
        raise SystemExit('::error::the name of the approver is no login')
    return name


def main(argv, env=os.environ):
    repo = env['GITHUB_REPOSITORY']
    if argv == ['wait']:
        if env['TRAIN'] != 'true':
            result, _ = wait(repo, env['SHA'], env['RELEASE_TAG'], True)  # an earlier result still counts
            if result == 'NOT RUN':
                result = 'not run, because the release train is off'
            go = env['ACTOR'] != TRAIN
            if not go:
                print(f'{NOTICE}The release train started {env["RELEASE_TAG"]} and was then switched off, so the release was stopped before its approval.')
        else:
            result, go = wait(repo, env['SHA'], env['RELEASE_TAG'], env['SKIP'] == 'true', env['REF'] == 'refs/heads/main')
        out = f'result={result}'
    elif argv == ['approver']:
        out, go = 'name=', True
        if env['ACTOR'].endswith('[bot]'):
            starter = 'the release train' if env['ACTOR'] == TRAIN else env['ACTOR']
            out += f'{approver(repo, env["GITHUB_RUN_ID"])} (approved this run; {starter} started it)'
    else:
        raise SystemExit('gate.main takes wait or approver')
    with open(env['GITHUB_OUTPUT'], 'a', encoding='utf-8') as f:
        f.write(out + '\n')
    print(out)
    return 0 if go else 1
