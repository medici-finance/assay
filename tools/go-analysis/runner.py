#!/usr/bin/env python3
"""Thin adapter for pinned upstream JSON; no analyzer or new policy language."""
import argparse
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import sys
import tarfile
import urllib.request
import zipfile

OWNER = Path(__file__).resolve().parents[2]
BASELINE = 'tools/go-analysis/baseline.json'
POLICY = ['.golangci.yml', 'tools/go-analysis/pins.env']
SCHEMA = 'go-analysis/v1'
FINGERPRINT = 'source-window/v3'


def digest(data):
    return hashlib.sha256(data).hexdigest()


def encoded(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':')).encode()


def git(root, *args):
    return subprocess.check_output(['git', '-C', str(root), *args])


def pins(owner):
    return dict(line.split('=', 1) for line in (owner / POLICY[1]).read_text().splitlines()
                if line and not line.startswith('#'))


def modules(root):
    found = git(root, 'ls-files', '-z', '*go.mod').decode().split('\0')
    found = sorted({str(Path(x).parent) for x in found if x})
    if not found:
        raise ValueError('no tracked Go modules')
    for module in found:
        if not (root / module / 'go.mod').resolve().is_relative_to(root.resolve()):
            raise ValueError('module manifest escapes analyzed tree')
        if not (root / module / 'go.mod').is_file():
            raise ValueError('tracked manifest missing: ' + module)
    return found


def coverage(mods):
    result = [(m, 'linux', 'amd64', '') for m in mods]
    # gitcore retains every platform/tag tuple it had inside tools/desk.
    # Keep the desk scans too: lifting one owner does not narrow either scope.
    for module in ['tools/desk', 'gitcore']:
        if module in mods:
            result += [(module, 'windows', 'amd64', ''),
                       (module, 'darwin', 'arm64', ''),
                       (module, 'linux', 'amd64', 'parity')]
    return result


def download(url, target, expected):
    print('download ' + url, flush=True)
    if not re.fullmatch('[0-9a-f]{64}', expected):
        raise ValueError('invalid checksum pin')
    if not target.exists():
        target.parent.mkdir(parents=True, exist_ok=True)
        with urllib.request.urlopen(url, timeout=120) as r:
            data = r.read()
        if digest(data) != expected:
            raise ValueError('download checksum mismatch')
        target.write_bytes(data)
    if digest(target.read_bytes()) != expected:
        raise ValueError('cached archive checksum mismatch')


def environment(cache, toolchain, network=False):
    # Do not inherit workspace, proxy bypasses, auto-toolchain or injected compiler flags.
    temporary = cache / 'tmp'
    temporary.mkdir(parents=True, exist_ok=True)
    # GOPROXY=off still permits direct sumdb access; retain signature checks at a local-only URL.
    sumdb = 'sum.golang.org' if network else 'sum.golang.org ' + (cache / 'offline-sumdb').resolve().as_uri()
    env = dict(os.environ)
    for name in ['GOROOT', 'GOFLAGS', 'GOOS', 'GOARCH', 'GOPRIVATE', 'GONOPROXY',
                 'GONOSUMDB', 'GOINSECURE', 'GOTOOLDIR', 'GCCGO', 'CC', 'CXX']:
        env.pop(name, None)
    env.update(GOTOOLCHAIN='local', GOENV='off', GOWORK='off', CGO_ENABLED='0',
               GOPROXY='https://proxy.golang.org' if network else 'off',
               GOSUMDB=sumdb, GOVCS='*:off', GONOSUMDB='', GOPRIVATE='',
               TMPDIR=str(temporary), GOPATH=str(cache / 'gopath'), GOMODCACHE=str(cache / 'modules'),
               GOCACHE=str(cache / 'build'), GOLANGCI_LINT_CACHE=str(cache / 'lint-cache'),
               PATH=str(toolchain / 'bin') + os.pathsep + os.environ['PATH'])
    return env


def cache_path(root, requested=None):
    """The analysis cache: a per-checkout directory under the user cache, never inside the checkout.

    The cache holds toolchains, upstream source and a module cache. Anything that walks the
    checkout's files would read it there, so an in-tree cache is refused, explicit or not.
    """
    if requested is None:
        base = os.environ.get('XDG_CACHE_HOME', '')
        if not base or not Path(base).is_absolute():
            base = Path.home() / ('Library/Caches' if platform.system() == 'Darwin' else '.cache')
        requested = Path(base) / 'assay' / 'go-analysis' / digest(str(root).encode())[:16]
    cache = Path(requested).resolve()
    if cache.is_relative_to(root.resolve()):
        raise ValueError('analysis cache is inside the analyzed checkout; use --cache with a path outside it')
    return cache


def tree_state(root, mods):
    """What acquisition must leave unchanged: the work-tree status and every module manifest."""
    status = git(root, 'status', '--porcelain=v1', '-z', '--untracked-files=all', '--ignored=matching')
    manifests = [(m, f, digest((root / m / f).read_bytes()) if (root / m / f).is_file() else None)
                 for m in mods for f in ['go.mod', 'go.sum']]
    return status, manifests


def prepare_modules(root, cache, go, env, mods):
    """Fill the module cache for every module without writing to the checkout.

    `go mod download` records missing checksums in go.sum, so it runs against a copy of each
    module's go.mod/go.sum held in the cache. A tree change afterwards refuses acquisition.
    """
    before = tree_state(root, mods)
    for index, module in enumerate(mods):
        print('prepare module ' + module, flush=True)
        copy = cache / 'modfiles' / str(index)
        copy.mkdir(parents=True, exist_ok=True)
        for filename in ['go.mod', 'go.sum']:
            (copy / filename).unlink(missing_ok=True)
            if (root / module / filename).is_file():
                (copy / filename).write_bytes((root / module / filename).read_bytes())
        subprocess.run([str(go / 'bin/go'), 'mod', 'download', '-modfile=' + str(copy / 'go.mod')],
                       cwd=root / module, env=env, check=True)
    if tree_state(root, mods) != before:
        raise ValueError('acquisition changed the analyzed checkout')


def acquire(root, cache, owner, base=None):
    p = pins(owner)
    system = {'Darwin': 'darwin', 'Linux': 'linux'}.get(platform.system())
    arch = {'arm64': 'arm64', 'aarch64': 'arm64', 'x86_64': 'amd64'}.get(platform.machine())
    for kind in ['BUILD_GO', 'ANALYSIS_GO']:
        key = kind + '_' + str(system) + '_' + str(arch)
        if key not in p:
            raise ValueError('unsupported acquisition host')
        archive = cache / ('go' + p[kind] + '.tar.gz')
        download('https://go.dev/dl/go' + p[kind] + '.' + system + '-' + arch + '.tar.gz',
                 archive, p[key])
        dest = cache / kind.lower()
        if not (dest / 'go/bin/go').exists():
            dest.mkdir(parents=True, exist_ok=True)
            with tarfile.open(archive) as f:
                # Official archives are hash-admitted; still reject path escapes.
                for member in f.getmembers():
                    if not (dest / member.name).resolve().is_relative_to(dest.resolve()):
                        raise ValueError('archive path escape')
                f.extractall(dest, filter='data')
    build_go = cache / 'build_go/go'
    analysis_go = cache / 'analysis_go/go'
    archive = cache / 'linter.zip'
    url = 'https://proxy.golang.org/github.com/golangci/golangci-lint/v2/@v/v' + p['LINT_VERSION'] + '.zip'
    download(url, archive, p['LINT_SOURCE_SHA256'])
    source = cache / 'source' / ('github.com/golangci/golangci-lint/v2@v' + p['LINT_VERSION'])
    if not source.exists():
        with zipfile.ZipFile(archive) as z:
            for name in z.namelist():
                if not (cache / 'source' / name).resolve().is_relative_to((cache / 'source').resolve()):
                    raise ValueError('archive path escape')
            z.extractall(cache / 'source')
    for filename, key in [('go.mod', 'LINT_MOD_SHA256'), ('go.sum', 'LINT_SUM_SHA256')]:
        if digest((source / filename).read_bytes()) != p[key]:
            raise ValueError('upstream source lock mismatch: ' + filename)
    env = environment(cache, build_go, network=True)
    print('download https://proxy.golang.org; checksum verification https://sum.golang.org', flush=True)
    subprocess.run([str(build_go / 'bin/go'), 'mod', 'download'], cwd=source, env=env, check=True)
    subprocess.run([str(build_go / 'bin/go'), 'mod', 'verify'], cwd=source, env=env, check=True)
    binary = cache / 'golangci-lint'
    subprocess.run([str(build_go / 'bin/go'), 'build', '-mod=readonly', '-trimpath', '-buildvcs=false',
                    '-ldflags=-X main.version=' + p['LINT_VERSION'] + ' -X main.date=2026-09-24T11:27:54Z', '-o', str(binary),
                    './cmd/golangci-lint'], cwd=source, env=env, check=True)
    for filename, key in [('go.mod', 'LINT_MOD_SHA256'), ('go.sum', 'LINT_SUM_SHA256')]:
        if digest((source / filename).read_bytes()) != p[key]:
            raise ValueError('source build changed dependency graph')
    env = environment(cache, analysis_go, network=True)
    prepare_modules(root, cache, analysis_go, env, modules(root))
    if base:
        # The gate also scans the merge base offline; its module graph can differ from the head's.
        sha = merge_base(root, base)
        with merge_base_tree(root, cache, sha) as tree:
            for module in modules(tree):
                print('prepare merge-base module ' + module, flush=True)
                subprocess.run([str(analysis_go / 'bin/go'), 'mod', 'download'], cwd=tree / module, env=env, check=True)
    receipt = {'pins_sha256': digest((owner / POLICY[1]).read_bytes()),
               'binary_sha256': digest(binary.read_bytes()), 'build_go': p['BUILD_GO'],
               'analysis_go': p['ANALYSIS_GO'], 'version': p['LINT_VERSION']}
    (cache / 'receipt.json').write_bytes(encoded(receipt))
    print('qualified inputs; binary sha256 ' + receipt['binary_sha256'])


def verify_tool(cache, owner):
    p = pins(owner)
    receipt = json.loads((cache / 'receipt.json').read_text())
    binary = cache / 'golangci-lint'
    if receipt['pins_sha256'] != digest((owner / POLICY[1]).read_bytes()):
        raise ValueError('tool pin changed; acquisition required')
    if receipt['binary_sha256'] != digest(binary.read_bytes()):
        raise ValueError('analyzer binary checksum mismatch')
    go = cache / 'analysis_go/go'
    env = environment(cache, go)
    actual = subprocess.check_output([str(go / 'bin/go'), 'version'], env=env).decode()
    if actual.split()[2] != 'go' + p['ANALYSIS_GO']:
        raise ValueError('analysis toolchain mismatch')
    actual = subprocess.check_output([str(binary), 'version'], env=env).decode()
    if not re.search(r'\bversion ' + re.escape(p['LINT_VERSION']) + r'\b', actual):
        raise ValueError('analyzer version mismatch')
    return binary, env, receipt


def contract(owner):
    return digest(b'\0'.join([(owner / f).read_bytes() for f in POLICY] + [FINGERPRINT.encode()]))


DECLARATION = re.compile(r'(?:func|var|const|type|import)\b')
RECEIVER = re.compile(r'func\s*\(\s*(?:\w+\s+)?\*?\s*([\w.]+)')
NAME = re.compile(r'func\s*(?:\([^)]*\)\s*)?(\w+)')


def declaration_scopes(lines):
    """Per source line: (index of its top-level declaration, stable declaration symbol)."""
    result = []
    start, symbol = -1, 'package'
    for number, text in enumerate(lines):
        if DECLARATION.match(text):
            start = number
            if text.startswith('func'):
                receiver, name = RECEIVER.match(text), NAME.match(text)
                symbol = 'func ' + (receiver.group(1) + '.' if receiver else '') + (name.group(1) if name else '')
            else:
                symbol = ' '.join(text.split('=', 1)[0].split('{', 1)[0].split())
        result.append((start, symbol))
    return result


def normalize(root, module, conf, issue):
    analyzer = issue['FromLinter']
    if analyzer not in ['errcheck', 'staticcheck', 'unused', 'govet', 'nolintlint']:
        raise ValueError('unknown analyzer result')
    pos = issue['Pos']
    path = Path(pos['Filename'])
    path = path if path.is_absolute() else root / module / path
    path = path.resolve()
    if not path.is_relative_to(root):
        raise ValueError('diagnostic path outside analyzed tree')
    rel = path.relative_to(root).as_posix()
    lines = path.read_text().splitlines()
    line = pos['Line']
    if not 1 <= line <= len(lines):
        raise ValueError('diagnostic source location invalid')
    # Stable source context is independent of line numbers and blank/comment shifts.
    # Identity is scoped to the enclosing top-level declaration, so a repair or addition
    # elsewhere in the file never re-identifies an untouched finding. Identical lines inside
    # one declaration need the smallest distinguishing neighborhood; a source edit that makes
    # an identity ambiguous fails for review, never count-matches.
    scopes = declaration_scopes(lines)
    significant = [(i, text.strip()) for i, text in enumerate(lines)
                   if text.strip() and (i == line - 1 or not text.lstrip().startswith('//'))]
    indexes = [n for n, (number, _) in enumerate(significant) if number == line - 1]
    if not indexes:
        raise ValueError('diagnostic has no source anchor')
    index = indexes[0]
    segments = {}
    for number, text in significant:
        segments.setdefault(scopes[number][0], []).append(text)
    own = scopes[line - 1][0]
    seg = segments[own]
    at = sum(1 for number, _ in significant[:index] if scopes[number][0] == own)
    # The preamble (package clause and the comments/directives above the first declaration) has
    # start -1, which is not a list index; it is its own 'package' scope.
    def symbol_of(start):
        return scopes[start][1] if start >= 0 else 'package'

    peers = [segments[start] for start in segments if symbol_of(start) == scopes[line - 1][1]]
    window = None
    for radius in range(0, 65):
        def around(rows, position):
            return (min(position, radius), rows[max(0, position - radius):position + radius + 1])
        candidate = around(seg, at)
        equals = sum(1 for rows in peers for i, text in enumerate(rows)
                     if text == seg[at] and around(rows, i) == candidate)
        if equals == 1:
            window = candidate
            break
    if window is None:
        raise ValueError('ambiguous source anchor')
    prefix = lines[line - 1][:max(0, pos.get('Column', 1) - 1)].strip()
    text = issue['Text']
    if not isinstance(text, str) or not text:
        raise ValueError('diagnostic missing message')
    rule = re.match(r'(SA\d+|S\d+|ST\d+|QF\d+):', text)
    rule = rule.group(1) if rule else analyzer
    identity = {'analyzer': analyzer, 'rule': rule, 'module': module,
                'configuration': conf, 'path': rel, 'anchor': digest(encoded([scopes[line - 1][1], window, prefix]))}
    # Message hash distinguishes changed diagnostic severity/content at the same location.
    return dict(identity, id=digest(encoded(identity)), diagnostic=digest(text.encode()),
                line=line, column=pos.get('Column', 0))


RELATED = re.compile(r'((?:SA|S|ST|QF)\d+)\(related information\): ')


def primary(issues):
    """Drop upstream related-information notes; each one annotates a primary finding.

    Staticcheck reports a note per comparison at the call it relates to, so two
    comparisons of one call give byte-identical notes at one position. The primary
    findings stay individually identified; a note with no primary of its rule refuses.
    """
    notes = [i for i in issues if i.get('FromLinter') == 'staticcheck' and RELATED.match(str(i.get('Text')))]
    kept = [i for i in issues if not any(i is n for n in notes)]
    rules = {str(i.get('Text')).split(':', 1)[0] for i in kept if i.get('FromLinter') == 'staticcheck'}
    if any(RELATED.match(n['Text']).group(1) not in rules for n in notes):
        raise ValueError('related information without its primary finding')
    return kept, len(notes)


def records(value):
    """Parse the retained debt register. Reporting only: the gate never reads it."""
    if value.get('schema') != 'go-analysis-baseline/v1' or not isinstance(value.get('findings'), list):
        raise ValueError('malformed baseline')
    result = {}
    for record in value['findings']:
        required = ['id', 'diagnostic', 'analyzer', 'rule', 'module', 'configuration',
                    'path', 'anchor', 'first_seen', 'owner', 'work', 'reason']
        if any(not isinstance(record.get(k), str) or not record[k] for k in required):
            raise ValueError('malformed baseline record')
        if record['id'] in result:
            raise ValueError('duplicate baseline identity')
        identity = {k: record[k] for k in ['analyzer', 'rule', 'module', 'configuration', 'path', 'anchor']}
        if record['id'] != digest(encoded(identity)):
            raise ValueError('invalid baseline identity')
        result[record['id']] = record
    return result


def index(findings, where):
    result = {}
    for item in findings:
        if item['id'] in result:
            raise ValueError('ambiguous duplicate finding identity ' + where + ': ' + item['path'])
        result[item['id']] = item
    return result


def compare(findings, prior_findings, complete):
    """Dispose head findings against the merge base's own findings under one policy."""
    prior = index(prior_findings, 'at merge base')
    live = index(findings, 'at head')
    for item in findings:
        old = prior.get(item['id'])
        item['disposition'] = 'new' if old is None else ('existing' if old['diagnostic'] == item['diagnostic'] else 'worsened')
        item['exception'] = None
    resolved = []
    if complete:
        resolved = [dict(v, disposition='resolved', exception=None) for k, v in prior.items() if k not in live]
    return findings + resolved


def merge_base(root, base):
    if not base or not re.fullmatch('[0-9a-f]{40}', base):
        raise ValueError('explicit trusted base SHA required')
    try:
        found = git(root, 'merge-base', '--all', base, 'HEAD').decode().split()
    except subprocess.CalledProcessError:
        raise ValueError('merge base unresolvable; the analyzed checkout needs full history and the base commit')
    if len(found) != 1:
        # Criss-cross history has several best common ancestors; git would pick one silently.
        raise ValueError('merge base ambiguous: ' + str(len(found)) + ' candidates')
    sha = found[0]
    if not re.fullmatch('[0-9a-f]{40}', sha):
        raise ValueError('merge base unresolvable')
    # By construction the merge base is an ancestor of the trusted base, never a commit only
    # the PR carries. It need not be a commit the gate itself ever analyzed: any ancestor of
    # the base qualifies, including intermediate commits of earlier merged branches.
    return sha


class merge_base_tree:
    """A detached worktree of the merge base inside the cache, removed on exit."""

    def __init__(self, root, cache, sha):
        self.root, self.sha = root, sha
        self.path = (cache / 'merge-base').resolve()

    def __enter__(self):
        self.remove()
        git(self.root, 'worktree', 'add', '--quiet', '--detach', str(self.path), self.sha)
        if git(self.path, 'rev-parse', 'HEAD').decode().strip() != self.sha:
            # __exit__ does not run when __enter__ raises; remove the checkout here.
            self.remove()
            raise ValueError('merge-base checkout revision mismatch')
        return self.path

    def __exit__(self, *_exc):
        self.remove()
        return False

    def remove(self):
        if self.path.exists():
            subprocess.run(['git', '-C', str(self.root), 'worktree', 'remove', '--force', str(self.path)],
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        subprocess.run(['git', '-C', str(self.root), 'worktree', 'prune'],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if self.path.exists():
            raise ValueError('stale merge-base checkout could not be removed')


def require_policy(tree, owner):
    for name in POLICY:
        if (tree / name).read_bytes() != (owner / name).read_bytes():
            raise ValueError('analysis policy migration requires reviewed trusted runner')


def scan_tree(tree, cache, owner, binary, env, label):
    """Run every planned module/configuration scan over one tree; returns (coverage, findings)."""
    raw = cache / 'raw' / label
    raw.mkdir(parents=True, exist_ok=True)
    rows, findings = [], []
    for number, (module, goos, goarch, tags) in enumerate(coverage(modules(tree))):
        conf = goos + '/' + goarch + ';tags=' + tags + ';tests=true;cgo=0'
        outfile = raw / (str(number) + '.json')
        stderr = raw / (str(number) + '.stderr')
        stdout = raw / (str(number) + '.stdout')
        scan = dict(module=module, configuration=conf, state='could-not-check', findings=None)
        rows.append(scan)
        print('scan ' + label + ' ' + module + ' ' + conf, flush=True)
        try:
            outfile.unlink(missing_ok=True)
            with stdout.open('wb') as out, stderr.open('wb') as err:
                proc = subprocess.run([str(binary), 'run', '--config', str(owner / '.golangci.yml'),
                                       '--output.json.path', str(outfile), '--build-tags', tags, './...'],
                                      cwd=tree / module, env=dict(env, GOOS=goos, GOARCH=goarch),
                                      stdout=out, stderr=err, timeout=660)
            scan['exit_code'] = proc.returncode
            scan['raw'] = {'path': 'raw/' + label + '/' + outfile.name, 'sha256': digest(outfile.read_bytes())}
            payload = json.loads(outfile.read_text())
            issues = payload['Issues']
            if issues is None:
                issues = []
            if not isinstance(issues, list) or not isinstance(payload.get('Report'), dict):
                raise ValueError('malformed analyzer output')
            if proc.returncode not in [0, 1] or (proc.returncode == 0 and issues) or (proc.returncode == 1 and not issues):
                raise ValueError('analyzer execution failed or exit/result mismatch')
            if payload['Report'].get('Error') or payload['Report'].get('Warnings'):
                raise ValueError('analyzer reports incomplete/warning state')
            issues, scan['related'] = primary(issues)
            normalized = [normalize(tree, module, conf, issue) for issue in issues]
            findings.extend(normalized)
            scan.update(state='complete', findings=len(normalized))
        except (ValueError, KeyError, OSError, subprocess.SubprocessError) as exc:
            scan['error'] = type(exc).__name__ + ': analyzer output or execution could not be validated'
            print('scan could-not-check: ' + label + ' ' + module + ': ' + str(exc), file=sys.stderr)
    return rows, findings


def envelope(root, owner, base, mode):
    now = dt.datetime.now(dt.timezone.utc).isoformat()
    return {'schema': SCHEMA, 'mode': mode, 'repository': os.getenv('GITHUB_REPOSITORY', 'medici-finance/assay'),
            'source_sha': git(root, 'rev-parse', 'HEAD').decode().strip(), 'base_sha': base,
            'event_sha': os.getenv('GITHUB_SHA', ''), 'pr_head_sha': os.getenv('GO_ANALYSIS_PR_HEAD', ''), 'pr_base_sha': os.getenv('GO_ANALYSIS_PR_BASE', ''),
            'run_id': os.getenv('GITHUB_RUN_ID', 'local'), 'attempt': os.getenv('GITHUB_RUN_ATTEMPT', '1'),
            'scanned_at': now, 'family': 'lint', 'fingerprint': FINGERPRINT, 'contract': contract(owner),
            'coverage': [], 'findings': [], 'errors': [], 'state': 'could-not-check', 'gate': 'fail'}


def finish(report, root, cache, exit_code):
    report['exit_code'] = exit_code
    report['totals'] = {d: sum(f.get('disposition') == d for f in report['findings']) for d in ['existing', 'new', 'worsened', 'resolved']}
    target = cache / 'report.json'
    target.write_text(json.dumps(report, indent=2, sort_keys=True) + '\n')
    print('report ' + str(target))
    print(json.dumps({'mode': report['mode'], 'state': report['state'], 'gate': report['gate'], 'totals': report['totals']}))
    return exit_code


def lint(root, cache, owner, base):
    """Gate: analyze the merge base and the head under one policy; fail only on what the head adds."""
    report = envelope(root, owner, base, 'gate')
    exit_code = 2
    try:
        mods = modules(root)
        report['module_count'] = len(mods)
        report['expected_scans'] = len(coverage(mods))
        require_policy(root, owner)
        sha = merge_base(root, base)
        report['merge_base_sha'] = sha
        binary, env, receipt = verify_tool(cache, owner)
        report['tool'] = receipt
        report['coverage'], findings = scan_tree(root, cache, owner, binary, env, 'head')
        if sha == report['source_sha']:
            # The head is the merge base (a push to the base branch): one scan is both sides.
            report['base_coverage'] = [dict(row) for row in report['coverage']]
            prior = [dict(item) for item in findings]
        else:
            with merge_base_tree(root, cache, sha) as tree:
                require_policy(tree, owner)
                report['base_coverage'], prior = scan_tree(tree, cache, owner, binary, env, 'merge-base')
        complete = all(s['state'] == 'complete' for s in report['coverage'] + report['base_coverage'])
        report['findings'] = compare(findings, prior, complete)
        report['state'] = 'complete' if complete else 'could-not-check'
        regressions = any(f['disposition'] in ['new', 'worsened'] for f in report['findings'])
        exit_code = 2 if not complete else (1 if regressions else 0)
        report['gate'] = 'pass' if exit_code == 0 else 'fail'
    except (ValueError, KeyError, OSError, subprocess.SubprocessError) as exc:
        report['errors'].append(type(exc).__name__ + ': acquisition, coverage or comparison contract could not be validated')
        print('could-not-check: ' + str(exc), file=sys.stderr)
    return finish(report, root, cache, exit_code)


def debt(root, cache, owner):
    """Report only: every finding at the analyzed revision, never a regression verdict."""
    report = envelope(root, owner, '', 'debt-report')
    exit_code = 2
    try:
        mods = modules(root)
        report['module_count'] = len(mods)
        report['expected_scans'] = len(coverage(mods))
        require_policy(root, owner)
        binary, env, receipt = verify_tool(cache, owner)
        report['tool'] = receipt
        report['coverage'], findings = scan_tree(root, cache, owner, binary, env, 'head')
        index(findings, 'at analyzed revision')
        register = {}
        if (root / BASELINE).is_file():
            register = records(json.loads((root / BASELINE).read_bytes()))
            report['baseline'] = {'digest': digest((root / BASELINE).read_bytes()), 'role': 'reporting-only'}
        for item in findings:
            old = register.get(item['id'])
            item['disposition'] = 'existing'
            item['exception'] = {k: old[k] for k in ['first_seen', 'owner', 'work', 'reason']} if old else None
        report['findings'] = findings
        report['debt'] = {'recorded': sum(1 for f in findings if f['exception']),
                          'unrecorded': sum(1 for f in findings if not f['exception'])}
        complete = all(s['state'] == 'complete' for s in report['coverage'])
        report['state'] = 'complete' if complete else 'could-not-check'
        # A debt report never gates on findings; only an incomplete scan fails it.
        exit_code = 0 if complete else 2
        report['gate'] = 'pass' if complete else 'fail'
    except (ValueError, KeyError, OSError, subprocess.SubprocessError) as exc:
        report['errors'].append(type(exc).__name__ + ': acquisition, coverage or register could not be validated')
        print('could-not-check: ' + str(exc), file=sys.stderr)
    return finish(report, root, cache, exit_code)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('mode', choices=['acquire', 'lint', 'report'])
    parser.add_argument('--root', type=Path, default=Path.cwd())
    parser.add_argument('--allow-downloads', action='store_true')
    parser.add_argument('--base', default=os.getenv('GO_ANALYSIS_BASE', ''))
    parser.add_argument('--cache', type=Path)
    args = parser.parse_args()
    root = Path(git(args.root, 'rev-parse', '--show-toplevel').decode().strip()).resolve()
    try:
        cache = cache_path(root, args.cache)
    except ValueError as exc:
        parser.error(str(exc))
    cache.mkdir(parents=True, exist_ok=True)
    if args.mode == 'acquire':
        if not args.allow_downloads:
            parser.error('acquire requires explicit --allow-downloads')
        acquire(root, cache, OWNER, args.base or None)
        return 0
    if args.allow_downloads:
        parser.error(args.mode + ' is offline; use acquire separately')
    if args.mode == 'report':
        return debt(root, cache, OWNER)
    return lint(root, cache, OWNER, args.base)


if __name__ == '__main__':
    sys.exit(main())
