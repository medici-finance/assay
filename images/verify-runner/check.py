"""Release-owned capability probe; no repository inputs or network needed."""
import importlib.metadata
import json
import os
import platform
import re
import shutil
import stat
import subprocess

# PostgreSQL server binaries (#8392). Debian keeps them in a versioned directory
# outside PATH. Each must run on this platform and print the pinned major; the
# release fence denies the user namespace a server start needs, so the witness
# probe (witness.sh probe) is what starts one. This runs before the third-party
# imports so tools/release/images_test.py can execute it without them.
POSTGRES_MAJOR = 15
tools = {}
for name in ('initdb', 'postgres'):
    path = f'/usr/lib/postgresql/{POSTGRES_MAJOR}/bin/{name}'
    output = subprocess.check_output([path, '--version'], stdin=subprocess.DEVNULL,
                                     text=True, timeout=60).strip()
    match = re.fullmatch(rf'{name} \(PostgreSQL\) ([0-9]+)\.[0-9]+(?: \([^\r\n]*\))?', output)
    if not match or int(match[1]) != POSTGRES_MAJOR:
        raise RuntimeError(f'{path} --version did not report PostgreSQL {POSTGRES_MAJOR}: {output!r}')
    tools[name] = output

import jsonschema
import yaml

schema = {
    '$schema': 'https://json-schema.org/draft/2020-12/schema',
    'type': 'object',
    'required': ['nodes'],
    'properties': {'nodes': {'type': 'array', 'items': {'type': 'string'}}},
    'additionalProperties': False,
}
jsonschema.Draft202012Validator.check_schema(schema)
validator = jsonschema.Draft202012Validator(schema)
validator.validate(yaml.safe_load('nodes: [example]'))
try:
    validator.validate(yaml.safe_load('nodes: [42]'))
except jsonschema.ValidationError:
    pass
else:
    raise RuntimeError('invalid schema instance was accepted')

# The cluster backend's fixed entrypoints: a regular file (never a symlink:
# lstat) at a fixed path, owned by root user and root group, executable,
# writable by nobody but root, with no set-id bit, in a directory that only root
# can change, and runnable as a program by the non-root user this probe runs as.
# Run with no argument and no input, each prints its usage and exits 2 before
# it reads or writes anything. A script that cannot be exec'd directly (no #!
# line, no exec bit) raises OSError here.
#
# Not os.access(W_OK): on this probe's read-only root it is false for every
# file whatever its owner or mode, so it would pass vacuously. Owner and mode
# bits are what decide who could write the file on a writable root.
ENTRYPOINT_DIR = '/usr/local/bin'
dst = os.lstat(ENTRYPOINT_DIR)
if not stat.S_ISDIR(dst.st_mode):
    raise RuntimeError(f'{ENTRYPOINT_DIR} is not a directory')
if dst.st_uid != 0 or dst.st_gid != 0:
    raise RuntimeError(f'{ENTRYPOINT_DIR} is not owned by root:root')
if dst.st_mode & 0o022:
    raise RuntimeError(f'{ENTRYPOINT_DIR} is writable by its group or by others')


def installed(path):
    st = os.lstat(path)
    if not stat.S_ISREG(st.st_mode):
        raise RuntimeError(f'{path} is not a regular file')
    if st.st_mode & 0o111 != 0o111:
        raise RuntimeError(f'{path} is not executable by everyone')
    if st.st_uid != 0 or st.st_gid != 0:
        raise RuntimeError(f'{path} is not owned by root:root')
    if st.st_mode & 0o022:
        raise RuntimeError(f'{path} is writable by its group or by others')
    if st.st_mode & (stat.S_ISUID | stat.S_ISGID):
        raise RuntimeError(f'{path} carries a set-user-id or set-group-id bit')


ENTRYPOINTS = ('stage-source.sh', 'stage-cache.sh', 'witness.sh')
for name in ENTRYPOINTS:
    path = ENTRYPOINT_DIR + '/' + name
    installed(path)
    run = subprocess.run([path], stdin=subprocess.DEVNULL, capture_output=True, timeout=60)
    if run.returncode != 2:
        raise RuntimeError(f'{path} with no argument exited {run.returncode}, not 2')
    if run.stdout or not run.stderr.startswith(b'usage: '):
        raise RuntimeError(f'{path} with no argument did not print only its usage on stderr')

# statusgen starts deskread and deskgit from its own folder and nowhere else, so the three
# lie side by side and are of one release.
own = os.path.dirname(os.path.realpath(shutil.which('statusgen') or ''))
if own != ENTRYPOINT_DIR:
    raise RuntimeError(f'statusgen is not in {ENTRYPOINT_DIR}')
release = subprocess.check_output([own + '/statusgen', '--version'], stdin=subprocess.DEVNULL,
                                  text=True, timeout=60).strip()
installed(own + '/statusgen')
tools['statusgen'] = release
# A run here has no roster, and without one deskgit answers nothing, its version neither (exit 6).
for name, code in (('deskread', 0), ('deskgit', 6)):
    path = own + '/' + name
    installed(path)
    run = subprocess.run([path, '--version'], stdin=subprocess.DEVNULL, capture_output=True, timeout=60)
    if run.returncode != code:
        raise RuntimeError(f'{path} --version exited {run.returncode}, not {code}')
    with open(path, 'rb') as binary:
        if release.encode() not in binary.read():
            raise RuntimeError(f'{path} is not of release {release}')
    tools[name] = release

# Row tools (#4684, #4318): rows run with no network, so a tool they shell out
# to has to be in the image. Each is resolved on PATH and run, so a missing or
# broken one fails this probe before anything is pushed. jq evaluates an
# expression and shellcheck lints a clean script from stdin; tmux only reports
# its version, since starting a server needs more than this fence allows. yq
# (#5531) converts YAML from stdin to compact JSON, and its version line must
# name mikefarah: rows reject any other program called yq. rg (#4811) runs the
# `rg -q -- '^--- PASS: '` guard Verify rows end with, on a go test PASS line.
# unshare is not installed here: it comes with the base image's util-linux, and
# is probed so a base that drops it stops the release. Creating a namespace
# needs privileges this fence drops, so only its version line is checked, and
# that line must name util-linux. node and npm (#9193) are the fleet's pinned
# upstream Node release, not a Debian package: node must print exactly
# v{NODE_VERSION}, the Node 22 floor the npm staging step needs, and npm only
# reports its version. pdftotext (Debian poppler-utils) only reports its
# version: some rows run a page's script with node or read a rendered PDF's
# text with pdftotext. pdftotext prints its version on stderr, so the recorded
# line falls back to stderr when stdout is empty.
# name: (probe args, probe stdin, expected stdout or None, version args).
NODE_VERSION = '22.11.0'
ROW_TOOLS = {
    'jq': (['-n', '-c', '{"sum": (1 + 1)}'], b'', b'{"sum":2}\n', ['--version']),
    'shellcheck': (['--shell=sh', '-'], b'#!/bin/sh\nprintf \'%s\\n\' "$1"\n', b'',
                   ['--version']),
    'tmux': (['-V'], b'', None, ['-V']),
    'yq': (['-o=json', '-I=0', '.'], b'nodes: [example]\n', b'{"nodes":["example"]}\n',
           ['--version']),
    'rg': (['-q', '--', '^--- PASS: TestProbe '], b'--- PASS: TestProbe (0.00s)\n', b'',
           ['--version']),
    'unshare': (['--version'], b'', None, ['--version']),
    'node': (['--version'], b'', f'v{NODE_VERSION}\n'.encode(), ['--version']),
    'npm': (['--version'], b'', None, ['--version']),
    'pdftotext': (['-v'], b'', None, ['-v']),
}
# A version line each tool must carry, where another program can take its name.
ROW_TOOL_VERSION_MARK = {'yq': b'mikefarah', 'unshare': b'util-linux'}
for name, (args, stdin, want, version_args) in ROW_TOOLS.items():
    path = shutil.which(name)
    if path is None:
        raise RuntimeError(f'{name} is not on PATH')
    run = subprocess.run([path, *args], input=stdin, capture_output=True, timeout=60)
    if run.returncode != 0:
        raise RuntimeError(f'{name} exited {run.returncode}: {run.stderr!r}')
    if want is not None and run.stdout != want:
        raise RuntimeError(f'{name} printed {run.stdout!r}, not {want!r}')
    version = subprocess.run([path, *version_args], stdin=subprocess.DEVNULL,
                             capture_output=True, timeout=60)
    if version.returncode != 0:
        raise RuntimeError(f'{name} {" ".join(version_args)} exited {version.returncode}')
    mark = ROW_TOOL_VERSION_MARK.get(name)
    if mark is not None and mark not in version.stdout:
        raise RuntimeError(f'{name} {" ".join(version_args)} printed {version.stdout!r}, '
                           f'which does not name {mark.decode()}')
    lines = (version.stdout or version.stderr).decode(errors='replace').splitlines()
    tools[name] = next((line.strip() for line in lines if any(c.isdigit() for c in line)), '')

print(json.dumps({'python': platform.python_version(),
                  'PyYAML': importlib.metadata.version('PyYAML'),
                  'jsonschema': importlib.metadata.version('jsonschema'),
                  'entrypoints': list(ENTRYPOINTS),
                  'tools': tools}, sort_keys=True))

# Exercise the installed exact-source owner and witness call site with local fixtures.
import importlib.util
from pathlib import Path
proof_dir = Path('/usr/local/lib/verify-runner')
for path in (proof_dir, proof_dir / 'source_proof.py', proof_dir / 'source_proof_check.py'):
    st = path.lstat()
    if st.st_uid or st.st_gid or st.st_mode & 0o022 or path.is_symlink():
        raise RuntimeError('source proof installation is not root-owned and immutable to rows')
spec = importlib.util.spec_from_file_location('proof_check', proof_dir / 'source_proof_check.py')
probe = importlib.util.module_from_spec(spec)
spec.loader.exec_module(probe)
print(probe.probe(proof_dir / 'source_proof.py', Path('/usr/local/bin/witness.sh')))
