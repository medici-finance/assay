"""Forward the release workflow's argv to deskrelease manifest in this checkout."""
import hashlib
from pathlib import Path
import subprocess
import sys
import tempfile

MANIFEST_NAME = 'MANIFEST.sha256'
DESK = Path(__file__).resolve().parents[1] / 'desk'


def _invoke(argv, **kwargs):
    # The staged binaries may be for a different platform. Build for the host
    # and run in the caller's cwd. go run would collapse exits 1 and 2.
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / 'deskrelease.exe'
        subprocess.run(['go', 'build', '-o', binary, './cmd/deskrelease'],
                       cwd=DESK, check=True)
        return subprocess.run([binary, 'manifest', *argv], **kwargs)


def main(argv):
    try:
        return _invoke(argv).returncode
    except (OSError, subprocess.CalledProcessError) as err:
        print(f'desk_manifest: could not run deskrelease: {err}', file=sys.stderr)
        return 2


# Compatibility for the offline fixtures that import the original helpers.
class ManifestError(Exception):
    """The manifest command could not run."""


def sha256_file(path):
    with open(path, 'rb') as handle:
        return hashlib.file_digest(handle, 'sha256').hexdigest()


def write(root):
    run = _invoke(['write', root], capture_output=True, text=True)
    if run.returncode:
        raise ManifestError(run.stderr.strip())
    return Path(root) / MANIFEST_NAME


def check(root):
    run = _invoke(['check', root], capture_output=True, text=True)
    if run.returncode not in (0, 1):
        raise ManifestError(run.stderr.strip())
    return [line.removeprefix('desk_manifest: ') for line in run.stderr.splitlines()]


if __name__ == '__main__':
    sys.exit(main(sys.argv[1:]))
