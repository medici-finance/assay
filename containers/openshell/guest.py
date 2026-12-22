"""Offline OpenShell guest for forge-neutral/53, Verify row 4."""
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile

# The enrollment binds the original brief command. Go's JSON equivalent lets
# us check every case, including the package and parent test, without a shell.
COMMAND_SHA256 = "cdd2670370df43100d6da4f208cbd16a61c65b3f8c9e2180e005d158eb92172f"
SOURCE_PATHS = ["forgeread/go.mod", "forgeread/mirror", "forgeread/refresh"]
PACKAGE = "github.com/medici-finance/assay/forgeread/refresh"
TEST = "TestRefreshSourceReceiptFlow"
CASES = ("complete", "partial", "failure", "cancelled", "admission", "caller-budget",
         "unknown-budget", "unknown-count", "aged-empty", "missing-native-bound", "future-native-bound")
SUMMARY = f"{len(CASES)} coordinator receipt cases passed: " + ", ".join(CASES)


def unique_fields(pairs):
    fields = dict(pairs)
    if len(fields) != len(pairs):
        raise ValueError("duplicate JSON field")
    return fields


def bundle_digest(root: Path) -> str:
    """Bind each relative path, entry type and file content, independent of mount modes."""
    if not stat.S_ISDIR(root.lstat().st_mode):
        raise ValueError("expected bundle directory")
    if {p.name for p in root.iterdir()} != {"guest.py", "enrollment.json", "source"}:
        raise ValueError("unexpected bundle layout")
    digest = hashlib.sha256(b"assay-verify-bundle-v1\0")

    def visit(directory):
        for entry in sorted(directory.iterdir()):
            info = entry.lstat()
            is_dir = stat.S_ISDIR(info.st_mode)
            if directory == root and is_dir != (entry.name == "source"):
                raise ValueError("unexpected bundle entry type")
            name = entry.relative_to(root).as_posix().encode()
            digest.update((b"D" if is_dir else b"F") + name + b"\0")
            if is_dir:
                visit(entry)
            elif stat.S_ISREG(info.st_mode) and info.st_nlink == 1:
                with entry.open("rb") as src:
                    content = hashlib.sha256()
                    for chunk in iter(lambda: src.read(65536), b""):
                        content.update(chunk)
                    digest.update(content.digest())
            else:
                raise ValueError("non-regular or linked bundle entry")

    visit(root)
    return digest.hexdigest()


def check_events(events):
    missing = {None, TEST, *(TEST + "/" + name for name in CASES)}
    for line in events:
        event = json.loads(line, object_pairs_hook=unique_fields)
        if not isinstance(event, dict) or event.get("Action") in {"fail", "build-fail"}:
            raise ValueError("failed Go test")
        if event.get("Action") == "pass" and event.get("Package") == PACKAGE:
            missing.discard(event.get("Test"))
    if missing:
        raise ValueError("incomplete Go test result")


def verify(root, raw):
    if not 0 < len(raw) <= 4096:
        raise ValueError("invalid request length")
    request = json.loads(raw, object_pairs_hook=unique_fields)
    if (not isinstance(request, dict) or set(request) != {"bundle_sha256", "nonce"}
            or not all(isinstance(v, str) and re.fullmatch("[a-f0-9]{64}", v) for v in request.values())):
        raise ValueError("invalid request")
    if bundle_digest(root) != request["bundle_sha256"]:
        raise ValueError("bundle digest mismatch")
    config = json.loads((root / "enrollment.json").read_bytes(), object_pairs_hook=unique_fields)
    revision = config.get("revision") if isinstance(config, dict) else None
    if (not isinstance(revision, str) or not re.fullmatch("[a-f0-9]{40}", revision)
            or config != {"schema": "assay-openshell-v1", "revision": revision, "brief": "forge-neutral/53",
                          "row": 4, "command_sha256": COMMAND_SHA256, "source_paths": SOURCE_PATHS}):
        raise ValueError("unexpected enrollment")

    with tempfile.TemporaryDirectory() as tmp:
        env = dict(PATH=os.environ.get("PATH", os.defpath), HOME=tmp, TMPDIR=tmp,
                   GOPATH=os.path.join(tmp, "go"), GOCACHE=os.path.join(tmp, "cache"),
                   GOWORK="off", GOENV="off", GOAUTH="off", GOPROXY="off", GOSUMDB="off",
                   GOTOOLCHAIN="local", CGO_ENABLED="0", GODEBUG="multipathtcp=0",
                   KUBECONFIG=os.devnull)
        with tempfile.TemporaryFile(dir=tmp) as log:
            subprocess.run(["go", "test", "-count=1", "-json", "-run", "^"+TEST+"$", "./refresh"],
                           cwd=root / "source/forgeread", env=env, stdin=subprocess.DEVNULL,
                           stdout=log, stderr=subprocess.DEVNULL, check=True, timeout=270)
            log.seek(0)
            check_events(log)
    if bundle_digest(root) != request["bundle_sha256"]:
        raise ValueError("bundle changed during verification")
    return {**request, "output": SUMMARY, "artifact_sha256": hashlib.sha256(SUMMARY.encode()).hexdigest()}


if __name__ == "__main__":
    try:
        print(json.dumps(verify(Path(__file__).absolute().parent, sys.stdin.buffer.read(4097))))
    except (KeyError, TypeError, ValueError, OSError, subprocess.SubprocessError, RecursionError):
        sys.exit("Verification did not produce a complete observation")
