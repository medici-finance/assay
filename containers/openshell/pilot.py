"""Stage and exercise forge-neutral/53 row 4 as supplemental pickup evidence."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import sys
import tarfile
import tempfile
import time

HERE = Path(__file__).resolve().parent
if __name__ == "__main__":
    sys.path.insert(0, str(HERE))

import guest
import sandbox_exec


def read_enrollment():
    """The local pilot is fixed. Pickup independently reads the enrollment at main."""
    profile = json.loads((HERE / "enrollment.json").read_bytes(), object_pairs_hook=guest.unique_fields)
    if (not isinstance(profile, dict) or profile.get("schema") != "assay-openshell-enrollment-v1"
            or profile.get("producer") != "forge-neutral/53" or profile.get("consumer") != "forge-neutral/54"
            or profile.get("row") != 4 or profile.get("command_sha256") != guest.COMMAND_SHA256
            or profile.get("output") != guest.SUMMARY):
        raise ValueError("unexpected pilot enrollment")
    return profile


def prepare(repo, revision, bundle):
    """Export the enrolled files from a local Git object, ignoring worktree edits."""
    return export_bundle(repo, revision, bundle, read_enrollment())


def export_bundle(repo, revision, bundle, profile):
    if not re.fullmatch("[0-9a-f]{40}", revision):
        raise ValueError("expected full revision")
    bundle.mkdir(mode=0o700)
    try:
        env = {"PATH": os.environ["PATH"], "GIT_CONFIG_NOSYSTEM": "1",
               "GIT_CONFIG_GLOBAL": os.devnull, "GIT_NO_LAZY_FETCH": "1",
               "GIT_ALLOW_PROTOCOL": "", "GIT_NO_REPLACE_OBJECTS": "1"}
        with tempfile.TemporaryFile() as archive:
            subtree = subprocess.check_output(["git", "-C", repo, "cat-file", "-t", revision],
                                              env=env, timeout=15)
            if subtree.strip() != b"commit":
                raise ValueError("expected a commit")
            subprocess.run(["git", "-C", repo, "archive", "--format=tar", revision, "--", *guest.SOURCE_PATHS],
                           stdout=archive, env=env, check=True, timeout=60)
            archive.seek(0)
            with tarfile.open(fileobj=archive) as tar:
                if any(not (m.isfile() or m.isdir()) or m.name.startswith("/") or ".." in Path(m.name).parts
                       for m in tar.getmembers()):
                    raise ValueError("unexpected source archive entry")
                tar.extractall(bundle / "source", filter="data")
        if not all((bundle / "source" / name).exists() for name in guest.SOURCE_PATHS):
            raise ValueError("missing source input")
        shutil.copyfile(HERE / "guest.py", bundle / "guest.py")
        enrollment = dict(schema="assay-openshell-v1", revision=revision, brief=profile["producer"],
                          row=profile["row"], command_sha256=profile["command_sha256"], source_paths=guest.SOURCE_PATHS)
        (bundle / "enrollment.json").write_bytes(json.dumps(enrollment, sort_keys=True).encode())
        return guest.bundle_digest(bundle)
    except Exception:
        shutil.rmtree(bundle)
        raise


def observe(repo, revision, pin, image, proof, *, run=sandbox_exec.run):
    """Publish only a fresh complete result after the transport confirms teardown."""
    if os.path.lexists(proof):
        raise FileExistsError("choose a fresh proof filename")
    if not sandbox_exec.IMAGE.fullmatch(image):
        raise ValueError("expected a digest-pinned image")
    profile = read_enrollment()
    with tempfile.TemporaryDirectory() as tmp:
        if export_bundle(repo, revision, Path(tmp) / "bundle", profile) != pin:
            raise ValueError("bundle pin mismatch")
    # Reserve the writable destination before contacting the gateway.
    with tempfile.NamedTemporaryFile(dir=proof.parent) as temp:
        request = {"bundle_sha256": pin, "nonce": secrets.token_hex(32)}
        start = int(time.time())
        raw = run(image, json.dumps(request).encode())
        if not 0 < len(raw) <= sandbox_exec.MAX_RESULT:
            raise ValueError("missing or oversized observation")
        result = json.loads(raw, object_pairs_hook=guest.unique_fields)
        digest = hashlib.sha256(guest.SUMMARY.encode()).hexdigest()
        if result != dict(request, output=guest.SUMMARY, artifact_sha256=digest):
            raise ValueError("unexpected verification result")
        if not start <= int(time.time()) < start + 900:
            raise ValueError("observation outside the dispatch window")
        record = dict(schema="assay-openshell-observation-v1", revision=revision, producer=profile["producer"],
                      row=profile["row"], consumer=profile["consumer"], command_sha256=profile["command_sha256"],
                      bundle_sha256=pin, image=image, artifact_sha256=digest, output=guest.SUMMARY,
                      observed_at=start, expires_at=start + 900)
        temp.write(json.dumps(record, sort_keys=True).encode())
        temp.flush()
        os.link(temp.name, proof)
    return digest


def main(argv=None):
    cli = argparse.ArgumentParser(description=__doc__)
    sub = cli.add_subparsers(dest="action", required=True)
    stage = sub.add_parser("prepare", help="export the offline input bundle")
    verify = sub.add_parser("verify", help="launch one disposable OpenShell sandbox")
    for command in (stage, verify):
        command.add_argument("--revision", required=True, help="full Assay commit ID")
        command.add_argument("--repo", type=Path, default=HERE.parents[1])
    stage.add_argument("--bundle", type=Path, required=True)
    verify.add_argument("--allow-gateway", action="store_true", required=True)
    verify.add_argument("--image", required=True)
    verify.add_argument("--bundle-sha256", required=True)
    verify.add_argument("--proof", type=Path, required=True)
    args = cli.parse_args(argv)
    try:
        if args.action == "prepare":
            print(prepare(args.repo, args.revision, args.bundle))
        else:
            print(observe(args.repo, args.revision, args.bundle_sha256, args.image, args.proof))
        return 0
    except (ValueError, OSError, tarfile.TarError, subprocess.SubprocessError, RecursionError) as exc:
        reason = str(exc) if type(exc) is ValueError else type(exc).__name__
        print("could-not-check:", reason, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
