"""Offline tests: made-up answers of the forge, and the two workflow files."""
import contextlib
import copy
import io
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock

from tools.release import gate, images_test, workflow_keys

ROOT = Path(__file__).resolve().parents[2]


def status(state, login=gate.JUDGE, context=gate.CONTEXT):
    return {'state': state, 'context': context, 'creator': {'login': login}}


class WaitTest(unittest.TestCase):
    def wait(self, *answers, skip=False, comes=True):
        """answers are what the forge says, minute by minute; the last one stays."""
        self.said, self.now, self.reads = [], 0, []

        def get(path):
            self.reads.append(path)
            answer = answers[min(len(self.reads), len(answers)) - 1]
            if isinstance(answer, Exception):
                raise answer
            return answer

        def sleep(seconds):
            self.now += seconds

        return gate.wait('o/r', 'a' * 40, 'v1.0.2', skip, comes, get, sleep, lambda: self.now, 3 * 3600, self.said.append)

    def test_waits_for_the_pass(self):
        self.assertEqual(self.wait([], [status('pending')], OSError('down'), {'message': 'odd'}, [status('success'), status('pending')]), ('passed', True))
        self.assertEqual(self.now, 240)
        self.assertTrue(all(('/commits/' + 'a' * 40 + '/statuses') in p for p in self.reads))

    def test_stops_when_it_did_not_pass(self):
        for state, result, sentence in (('failure', 'FAILED', 'has failed'), ('error', 'FELL OVER', 'fell over')):
            self.assertEqual(self.wait([status(state), status('success')]), (result, False))
            self.assertEqual(self.said, [f'::error title=Release train::The smoke test for v1.0.2 {sentence}, so the release was stopped before its approval.'])

    def test_nobody_else_counts(self):
        others = [status('success', 'someone'), status('success', context='other'), {'state': 'success', 'context': gate.CONTEXT, 'creator': None}]
        self.assertEqual(self.wait(others), ('NOT RUN', False))
        self.assertIn('gave no result in 3 hours', self.said[-1])
        self.assertEqual(self.wait(others + [status('failure')])[0], 'FAILED')

    def test_silence_is_no_pass(self):
        self.assertEqual(self.wait(OSError('down')), ('NOT READ', False))
        self.assertEqual(self.wait([status('pending')]), ('STILL RUNNING', False))
        self.assertEqual(self.wait([status('expected')]), ('NOT RUN', False))

    def test_reads_every_page(self):
        self.assertEqual(self.wait([status('success', 'someone')] * 100, [status('success')]), ('passed', True))
        self.assertTrue(self.reads[1].endswith('&page=2'))
        # Past its last page nothing is known, and least of all that there is no result.
        self.assertEqual(self.wait([status('success', 'someone')] * 100), ('NOT READ', False))
        self.assertIn('too many statuses', self.said[0])

    def test_a_release_from_elsewhere_waits_only_for_one_that_has_begun(self):
        self.assertEqual(self.wait([], comes=False), ('NOT RUN', False))
        self.assertEqual(self.now, 0)
        self.assertIn('::error title=Release train::v1.0.2 was not started from main', self.said[0])
        self.assertEqual(self.wait([status('success')], comes=False), ('passed', True))
        self.assertEqual(self.wait([status('failure')], comes=False), ('FAILED', False))
        self.assertEqual(self.wait([status('pending')], [status('success')], comes=False), ('passed', True))
        self.assertEqual(self.wait(OSError('down'), [status('success')], comes=False), ('passed', True))
        self.assertEqual(self.wait([], comes=False, skip=True), ('NOT RUN', True))

    def test_a_person_may_skip_it_and_sees_so(self):
        for answer, result in (([], 'NOT RUN'), ([status('pending')], 'STILL RUNNING'), ([status('failure')], 'FAILED'), ([status('success')], 'passed')):
            self.assertEqual(self.wait(answer, skip=True), (result, True))
            self.assertEqual(self.now, 0)
        # One failed read hides no result.
        self.assertEqual(self.wait(OSError('down'), [status('failure')], skip=True), ('FAILED', True))
        self.assertEqual(self.wait(OSError('down'), skip=True), ('NOT READ', True))
        self.assertEqual(self.now, 20)


class ApproverTest(unittest.TestCase):
    GOOD = {'state': 'approved', 'user': {'login': 'some-one', 'type': 'User'}, 'environments': [{'name': 'release'}]}

    def test_names_the_person(self):
        seen = []
        self.assertEqual(gate.approver('o/r', '7', lambda p: seen.append(p) or [self.GOOD, self.GOOD]), 'some-one')
        self.assertEqual(seen, ['o/r/actions/runs/7/approvals'])

    def test_refuses_without_one(self):
        def but(**change):
            a = copy.deepcopy(self.GOOD)
            a.update(change)
            return a
        for name, answer in {
            'nobody': [], 'declined': [but(state='rejected')], 'a program': [but(user={'login': 'x[bot]', 'type': 'Bot'})], 'a program with a plain name': [but(user={'login': 'x', 'type': 'Bot'})],
            'elsewhere': [but(environments=[{'name': 'board-writer'}])], 'two': [self.GOOD, but(user={'login': 'other', 'type': 'User'})],
            'no login': [but(user={'login': 'a\nresult=b', 'type': 'User'})],
        }.items():
            with self.subTest(name), self.assertRaises(SystemExit) as stopped:
                gate.approver('o/r', '7', lambda _: answer)
            self.assertIn('::error::', str(stopped.exception))


class MainTest(unittest.TestCase):
    def test_writes_the_result(self):
        with tempfile.TemporaryDirectory() as d:
            env = {'GITHUB_REPOSITORY': 'o/r', 'SHA': 'a' * 40, 'RELEASE_TAG': 'v1.0.2', 'SKIP': 'false', 'TRAIN': 'true', 'REF': 'refs/heads/main', 'GITHUB_RUN_ID': '7', 'ACTOR': 'github-actions[bot]', 'GITHUB_OUTPUT': os.path.join(d, 'out')}
            for ref, comes in (('refs/heads/main', True), ('refs/tags/v1.0.2', False), ('refs/heads/side', False)):
                with mock.patch.object(gate, 'wait', return_value=('FAILED', False)) as waits:
                    self.assertEqual(gate.main(['wait'], {**env, 'REF': ref, 'GITHUB_OUTPUT': env['GITHUB_OUTPUT'] if comes else os.devnull}), 1)
                waits.assert_called_once_with('o/r', 'a' * 40, 'v1.0.2', False, comes)
            with mock.patch.object(gate, 'approver', return_value='some-one'):
                self.assertEqual(gate.main(['approver'], env), 0)
                self.assertEqual(gate.main(['approver'], {**env, 'ACTOR': 'some-one'}), 0)
                self.assertEqual(gate.main(['approver'], {**env, 'ACTOR': 'other[bot]'}), 0)
            self.assertEqual(Path(env['GITHUB_OUTPUT']).read_text(), 'result=FAILED\nname=some-one (approved this run; the release train started it)\nname=\nname=some-one (approved this run; other[bot] started it)\n')

    def test_with_the_train_off_only_a_person_decides(self):
        off = 'not run, because the release train is off'
        for train, found, words in (('false', None, off), ('', None, off), ('on', None, off), ('false', 'FAILED', 'FAILED'), ('false', 'passed', 'passed'), ('false', 'STILL RUNNING', 'STILL RUNNING')):
            for actor, code in (('some-one', 0), ('github-actions[bot]', 1)):
                with self.subTest(train=train, actor=actor, found=found), tempfile.TemporaryDirectory() as d, \
                        mock.patch.object(gate.time, 'sleep', side_effect=AssertionError('it waits')), mock.patch.object(gate, 'look', return_value=found), contextlib.redirect_stdout(io.StringIO()) as said:
                    env = {'GITHUB_REPOSITORY': 'o/r', 'SHA': 'a' * 40, 'RELEASE_TAG': 'v1.0.2', 'SKIP': 'false', 'TRAIN': train, 'ACTOR': actor, 'GITHUB_OUTPUT': os.path.join(d, 'out')}
                    self.assertEqual(gate.main(['wait'], env), code)
                    self.assertEqual(Path(env['GITHUB_OUTPUT']).read_text(), f'result={words}\n')
                    self.assertEqual('::error title=Release train::The release train started v1.0.2' in said.getvalue(), code == 1)


def workflows():
    """release.yml with the train's patch, whether a maintainer has applied it yet or not."""
    live, staged = '.github/workflows/release.yml', 'ci/staged-workflows/release.yml'
    text = (ROOT / live).read_text()
    if '\n  smoke-gate:\n' in text:
        return text
    with tempfile.TemporaryDirectory() as d:
        for p in live, staged:
            (Path(d) / p).parent.mkdir(parents=True)
            (Path(d) / p).write_bytes((ROOT / p).read_bytes())
        subprocess.run(['git', 'apply', str(ROOT / 'tools/release/release-train.yml.patch')], cwd=d, check=True,
                       env={**os.environ, 'GIT_CEILING_DIRECTORIES': str(Path(d).parent)})
        text = (Path(d) / live).read_text()
        if text != (Path(d) / staged).read_text():
            raise AssertionError('the patch leaves the two copies of release.yml different')
        return text


class WorkflowTest(unittest.TestCase):
    """With its patch, release.yml puts the gate before the approval."""

    def setUp(self):
        self.read(workflows())

    def read(self, text):
        self.text = text
        self.entries, unread = workflow_keys.read(text)
        self.assertEqual(workflow_keys.unread_problems(unread), [])

    def keys(self, *where):
        """The keys directly under where, with their values; no key may stand there twice."""
        found = [(e.key, images_test.unquoted(e.value)) for e in self.entries if e.path == where and not e.item]
        self.assertEqual(len(found), len(dict(found)), where)
        return dict(found)

    def setting(self, job, step, key, *under):
        return images_test.step_setting(self.entries, job, step, key, under)

    def script(self, job, step):
        return images_test.run_script(self.text, self.entries, job, step)

    def test_the_other_promises_still_hold(self):
        self.assertEqual(images_test.publication_problems(self.text), [])
        self.assertEqual(images_test.mutation_routing_problems(self.text), [])

    def test_nobody_is_asked_before_the_result(self):
        waits, release = self.keys('jobs', 'smoke-gate'), self.keys('jobs', 'release')
        needs = lambda job: set(job['needs'].strip('[]').split(', '))
        self.assertIn('smoke-gate', needs(release))
        self.assertNotIn('if', release)
        self.assertNotIn('if', waits)
        self.assertNotIn('environment', waits)
        self.assertEqual(release['environment'], 'release')
        self.assertIn('${{ needs.smoke-gate.outputs.result }}', release['name'])
        # The house starts the test when this job runs, so every cheap job must be done by then.
        self.assertEqual(needs(waits), {'resolve', 'guard', 'test', 'artifacts', 'runner-arm64'})
        self.assertGreater(int(waits['timeout-minutes']), 5 * 60)
        for e in self.entries:
            if e.under('jobs', 'smoke-gate'):
                self.assertNotIn(e.key, ('if', 'continue-on-error'))

    def test_only_a_person_can_skip_it(self):
        step = 'Wait for the smoke test of this commit'
        self.assertEqual(self.setting('smoke-gate', step, 'skip', 'env'),
                         ["${{ inputs.without_smoke_test && !endsWith(github.actor, '[bot]') }}"])
        self.assertIn('gate.main(["wait"])', self.script('smoke-gate', step))

    def test_it_waits_for_the_commit_of_this_run(self):
        step = 'Wait for the smoke test of this commit'
        for key, value in {'sha': '${{ github.sha }}', 'train': "${{ vars.ASSAY_RELEASE_TRAIN == 'on' }}", 'actor': '${{ github.actor }}', 'ref': '${{ github.ref }}', 'release_tag': '${{ needs.resolve.outputs.tag }}',
                           'dry_run': "${{ github.event_name == 'workflow_dispatch' && inputs.dry_run || false }}"}.items():
            self.assertEqual(self.setting('smoke-gate', step, key, 'env'), [value], key)
        lines = self.script('smoke-gate', step).strip().splitlines()
        self.assertEqual([l.strip() for l in lines], [
            'set -euo pipefail',
            'if [ "$DRY_RUN" = true ]; then echo "result=not needed in a dry run" >> "$GITHUB_OUTPUT"; exit 0; fi',
            """python3 -B -c 'from tools.release import gate; raise SystemExit(gate.main(["wait"]))'"""])

    def test_the_approver_is_the_one_who_authorized(self):
        self.assertEqual([images_test.unquoted(e.value) for e in self.entries if e.key == 'release_approver'], ['${{ steps.approver.outputs.name }}'])
        self.assertEqual(self.setting('release', 'Name the person who approved', 'id'), ['approver'])
        takes = 'RELEASE_AUTHORIZER="${RELEASE_APPROVER:-$RELEASE_AUTHORIZER}"'
        script = next(s for n, _ in images_test.step_entries(self.entries, 'release') if n for s in [self.script('release', n)] if s and takes in s)
        lines = [l.strip() for l in script.strip().splitlines()]
        self.assertEqual(lines[:2], ['set -euo pipefail', takes])
        self.assertEqual(sum(l.startswith('RELEASE_AUTHORIZER=') for l in lines), 1)

    def test_the_approver_is_known_before_anything_is_published(self):
        names = [name for name, _ in images_test.step_entries(self.entries, 'release')]
        step = 'Name the person who approved'
        self.assertLess(names.index(step), names.index('Build, verify and publish the release images'))
        self.assertEqual(self.setting('release', step, 'if'), [])
        self.assertIn('gate.main(["approver"])', self.script('release', step))

    def test_the_orders_are_asked_after_the_approval(self):
        """An order may have been merged while the run waited."""
        step = 'Ask the standing orders once more'
        names = [name for name, _ in images_test.step_entries(self.entries, 'release')]
        self.assertLess(names.index('Restore the prepared source and verify release artifacts'), names.index(step))
        self.assertLess(names.index(step), names.index('Build, verify and publish the release images'))
        self.assertEqual(self.setting('release', step, 'if'), [])
        self.assertEqual(self.setting('release', step, 'train', 'env'), ["${{ vars.ASSAY_RELEASE_TRAIN == 'on' }}"])
        self.assertEqual(self.setting('release', step, 'dry_run', 'env'), ["${{ github.event_name == 'workflow_dispatch' && inputs.dry_run || false }}"])
        self.assertEqual(self.setting('release', step, 'orders_token', 'env'), ['${{ github.token }}'])
        self.assertEqual(self.setting('release', step, 'assay_bless_login', 'env'), ['${{ vars.ASSAY_BLESS_LOGIN }}'])
        permissions = self.keys('jobs', 'release', 'permissions')
        self.assertEqual((permissions['issues'], permissions['pull-requests']), ('read', 'read'))
        free, held, unread = 'free: o/r:release', 'a standing order holds it', 'could not be read'
        for code, said, ends, words, train, dry in ((0, free, 0, '', 'true', 'false'), (5, 'the repair first', 1, held, 'true', 'false'),
                                                    (6, 'no list', 1, unread, 'true', 'false'), (2, '', 1, unread, 'true', 'false'),
                                                    (0, '', 1, unread, 'true', 'false'), (0, 'free: o/r#1', 1, unread, 'true', 'false'),
                                                    (6, free, 1, unread, 'true', 'false'), (5, '', 1, unread, 'true', 'false'),
                                                    (None, '', 1, '', 'true', 'false'), (5, 'x', 0, '', 'false', 'false'), (5, 'x', 0, '', '', 'false'), (5, 'x', 0, '', 'true', 'true')):
            with self.subTest(code=code, said=said, train=train, dry=dry), tempfile.TemporaryDirectory() as d:
                stage, temp = Path(d, 'stage'), Path(d, 'temp')
                stage.mkdir(), temp.mkdir()
                if code is not None:  # None: the desk tools of this release have no reader
                    (stage / 'orders-check').write_text(f'#!/bin/sh\necho "$@" >> "$RUNNER_TEMP/log"\nprintf "%s" "{said}"\nexit {code}\n')
                    (stage / 'orders-check').chmod(0o755)
                subprocess.run(['tar', '-C', stage, '-czf', Path(d, 'desk-tools-linux-amd64.tar.gz'), '.'], check=True)
                Path(d, 'bin').mkdir()
                Path(d, 'bin/git').write_text('#!/bin/sh\necho git "$@" >> "$RUNNER_TEMP/log"\n')
                Path(d, 'bin/git').chmod(0o755)
                ran = subprocess.run(['bash', '-c', self.script('release', step)], cwd=d, capture_output=True, text=True, env={
                    'PATH': f'{d}/bin:{os.environ["PATH"]}', 'RUNNER_TEMP': str(temp), 'GITHUB_REPOSITORY': 'o/r', 'RELEASE_TAG': 'v1.0.2', 'TRAIN': train, 'DRY_RUN': dry})
                self.assertEqual(min(ran.returncode, 1), ends, ran.stderr)
                self.assertEqual('::error title=Release train::v1.0.2 was approved' in ran.stdout, bool(words))
                self.assertIn(words, ran.stdout)
                self.assertIn(said if code is not None and ends else '', ran.stdout)
                asked = train == 'true' and dry == 'false'
                self.assertEqual((temp / 'log').exists(), asked and code is not None)
                if asked and code is not None:
                    self.assertEqual((temp / 'log').read_text(), 'git fetch -q origin +refs/heads/main:refs/remotes/origin/main\n--root . o/r:release\n')

    def keeps_no_token(self, job, checkouts):
        """No checkout of the job leaves the token in the clone."""
        uses = [e.value for e in self.entries if e.path == ('jobs', job, 'steps') and e.key == 'uses' and e.value.startswith('actions/checkout@')]
        keeps = [e.value for e in self.entries if e.path == ('jobs', job, 'steps', 'with') and e.key == 'persist-credentials']
        self.assertEqual((len(uses), keeps), (checkouts, ['false'] * checkouts))

    def test_no_clone_keeps_the_token(self):
        self.keeps_no_token('smoke-gate', 1)
        self.keeps_no_token('release', 1)

    def test_the_reader_of_the_orders_ships(self):
        """The house has no source of it, and merges no pins without it."""
        script = self.script('artifacts', 'Build and package desk-tools binaries')
        build = script.index('-o "$stage/orders-check" ./internal/orders/check')
        self.assertIn('if [ "$platform" = linux-amd64 ]; then', script[:build])
        self.assertLess(build, script.index('desk_manifest write'))
        self.assertIn('package main\n', (ROOT / 'tools/desk/internal/orders/check/main.go').read_text())

    def read_train(self):
        places = [ROOT / d / 'release-train.yml' for d in ('ci/staged-workflows', '.github/workflows')]
        self.read(next(p for p in places if p.exists()).read_text())

    def test_the_train(self):
        self.read_train()
        self.assertEqual(set(self.keys('on')), {'schedule', 'workflow_dispatch'})
        self.assertEqual(self.keys('concurrency'), {'group': 'release-train', 'cancel-in-progress': 'false'})
        self.assertEqual(list(self.keys('jobs')), ['start'])
        self.assertEqual(self.keys('jobs', 'start')['if'],
                         "vars.ASSAY_RELEASE_TRAIN == 'on' && github.ref == 'refs/heads/main'")
        permissions = self.keys('jobs', 'start', 'permissions')
        self.assertEqual({k for k, v in permissions.items() if v.startswith('write')}, {'actions'})
        # Only the step that starts a release holds the token, and it builds nothing.
        holds = [e.path for e in self.entries if e.key == 'desktrain_token']
        self.assertEqual(len(holds), 1)
        self.assertNotIn('go build', self.script('start', 'Start a release when one is due'))
        self.assertEqual(self.script('start', 'Build it').count('go build'), 2)
        self.keeps_no_token('start', 1)

    def test_a_dry_run_of_the_train_starts_nothing(self):
        self.read_train()
        step = 'Start a release when one is due'
        self.assertEqual(self.setting('start', step, 'dry_run', 'env'), ['${{ inputs.dry_run || false }}'])
        for dry in 'true', 'false':
            with self.subTest(dry=dry), tempfile.TemporaryDirectory() as d:
                Path(d, 'desktrain').write_text('#!/bin/sh\necho "$@"\n')
                Path(d, 'desktrain').chmod(0o755)
                ran = subprocess.run(['bash', '-c', self.script('start', step)], cwd=d, check=True, capture_output=True, text=True, env={
                    'PATH': os.environ['PATH'], 'RUNNER_TEMP': d, 'GITHUB_STEP_SUMMARY': os.path.join(d, 'summary'), 'DRY_RUN': dry})
                self.assertEqual(ran.stdout, f'start --orders-check {d}/orders-check --root . --dry-run={dry}\n')


if __name__ == '__main__':
    unittest.main()
