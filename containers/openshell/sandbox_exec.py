"""Launch a disposable OpenShell sandbox for one offline Verify row."""

import os
from pathlib import Path
import re
import secrets
from selectors import DefaultSelector, EVENT_READ
import subprocess
import sys
from tempfile import TemporaryFile
from time import monotonic

MAX_REQUEST = 4096
MAX_RESULT = 16384
CLIENT_TIMEOUT = 310
POLICY = Path(__file__).resolve().with_name("policy.yaml")
IMAGE = re.compile(
    r"[a-z0-9][a-z0-9.-]*(?::[0-9]+)?(?:/[a-z0-9][a-z0-9._-]*)+"
    r"(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?@sha256:[0-9a-f]{64}"
)


def client_env():
    keys = ("PATH", "HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "SSL_CERT_FILE",
            "SSL_CERT_DIR", "OPENSHELL_GATEWAY", "OPENSHELL_COLOR", "OPENSHELL_TELEMETRY_DISABLED")
    return {key: os.environ[key] for key in keys if key in os.environ}


def gateway(action, *args):
    try:
        subprocess.run(["openshell", "sandbox", action, *args], env=client_env(),
                       stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                       stderr=subprocess.DEVNULL, timeout=180, check=True)
    except (OSError, subprocess.SubprocessError):
        raise ValueError(f"OpenShell {action} failed") from None


def run(image: str, request: bytes) -> bytes:
    """Return the bounded observation only after successful sandbox deletion."""
    if not isinstance(image, str) or not IMAGE.fullmatch(image):
        raise ValueError("expected a digest-pinned verifier image")
    if not isinstance(request, bytes) or not 0 < len(request) <= MAX_REQUEST or not request.strip():
        raise ValueError("invalid OpenShell request")
    if not POLICY.is_file():
        raise ValueError("missing OpenShell verifier policy")

    target = os.environ.get("OPENSHELL_GATEWAY", "")
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]*", target):
        raise ValueError("select a named gateway with OPENSHELL_GATEWAY")
    name = "assay-verify-" + secrets.token_hex(8)
    print(f"OpenShell target {name} on gateway {target} using {image}", file=sys.stderr, flush=True)
    gateway("create", "--name", name, "--detach", "--from", image,
            "--policy", str(POLICY), "--timeout", "150", "--no-create-retry",
            "--cpu", "2", "--memory", "2Gi", "--", "/bin/sleep", "900")
    try:
        return execute(name, request)
    finally:
        gateway("delete", name)


def execute(sandbox: str, request: bytes) -> bytes:
    """Send a challenge to the fixed guest; the caller validates the response."""
    command = [
        "openshell", "sandbox", "exec", "-n", sandbox, "--no-tty", "--no-login-shell",
        "--workdir", "/tmp", "--env", "PATH=/usr/local/go/bin:/usr/bin:/bin",
        "--timeout", "300", "--", "/usr/bin/python3", "-I", "-B", "/opt/assay-verify/guest.py",
    ]
    deadline = monotonic() + CLIENT_TIMEOUT
    try:
        with TemporaryFile() as source:
            source.write(request)
            source.seek(0)
            with subprocess.Popen(command, stdin=source, stdout=subprocess.PIPE,
                                  stderr=subprocess.DEVNULL, env=client_env()) as client:
                try:
                    result = bytearray()
                    with DefaultSelector() as selector:
                        selector.register(client.stdout, EVENT_READ)
                        while True:
                            remaining = deadline - monotonic()
                            if remaining <= 0 or not selector.select(remaining):
                                raise ValueError("OpenShell verification timed out")
                            chunk = client.stdout.read1(MAX_RESULT + 1 - len(result))
                            if not chunk:
                                break
                            result.extend(chunk)
                            if len(result) > MAX_RESULT:
                                raise ValueError("oversized OpenShell verification result")
                    if client.wait(timeout=max(0, deadline - monotonic())) != 0:
                        raise ValueError("OpenShell verification failed")
                    if not result.strip():
                        raise ValueError("missing OpenShell verification result")
                    return bytes(result)
                finally:
                    if client.poll() is None:
                        client.kill()
    except subprocess.TimeoutExpired:
        raise ValueError("OpenShell verification timed out") from None
    except OSError:
        raise ValueError("OpenShell client unavailable") from None
