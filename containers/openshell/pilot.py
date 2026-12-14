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


def release_revisions(repo, version):
    """Resolve the local tag and the exact revision that deskdispatch will read."""
    if not re.fullmatch(r"v[0-9]+[.][0-9]+[.][0-9]+", version):
        raise ValueError("expected a release tag such as v1.0.101")

    def git(*args):
        return subprocess.check_output(
            ["git", "-C", repo, *args], text=True, stderr=subprocess.DEVNULL,
            env={"PATH": os.environ["PATH"], "GIT_NO_LAZY_FETCH": "1",
                 "GIT_ALLOW_PROTOCOL": "", "GIT_NO_REPLACE_OBJECTS": "1"}).strip()

    source = git("rev-parse", "--verify", f"refs/tags/{version}^{{commit}}")
    revision = git("rev-parse", "--verify", "refs/remotes/origin/main^{commit}")
    if git("rev-parse", "HEAD") != revision:
        raise ValueError("use a reviewed checkout at local origin/main")
    # A tag can point at a prepared release commit outside main's history.
    paths = ("containers/openshell", "tools/release/images_contract.py")
    if (git("diff", "--name-only", source, revision, "--", *paths)
            or git("status", "--porcelain", "--untracked-files=all", "--", *paths)):
        raise ValueError("pilot or release reader differs from the selected release")
    return source, revision


def stage_k8s(repo, version, assets, output):
    """Use the publisher's image contract. Only the bundle becomes build context."""
    sys.path.insert(0, str(HERE.parents[1] / "tools/release"))
    try:
        import images_contract
    finally:
        sys.path.pop(0)
    source, revision = release_revisions(repo, version)
    sums = (assets / "checksums.txt").read_text(encoding="utf-8").splitlines()

    def checked(name):
        raw = (assets / name).read_bytes()
        entries = [line for line in sums if line.endswith("  " + name)]
        if entries != [hashlib.sha256(raw).hexdigest() + "  " + name]:
            raise ValueError("missing, duplicate or mismatched release checksum for " + name)
        return raw

    manifest = json.loads(checked("release-images.json"), object_pairs_hook=guest.unique_fields)
    runner = checked("verify-runner-image.txt").decode("utf-8")
    try:
        refs = images_contract.validate(manifest, version, source, runner, "medici-finance/assay")
    except (KeyError, TypeError, AttributeError) as exc:
        raise ValueError("invalid release image record") from exc
    runtime = refs["codex-runtime"].split("@sha256:")[1]
    output.mkdir(mode=0o700)
    try:
        pin = prepare(repo, revision, output / "bundle")
        for name, value in (("revision", revision), ("runtime-tag", version),
                            ("runtime-sha256", runtime), ("bundle-sha256", pin)):
            (output / name).write_text(value + "\n", encoding="ascii")
    except BaseException:
        shutil.rmtree(output)
        raise
    return pin


# https://docs.nvidia.com/openshell/v0.1.11/kubernetes/setup
# OCI chart content layer, not the manifest. See README for the exact source.
CHART_SHA256 = "d1a1694e8e5b34a43588f69710a67f64ad3ab26ddacc3f5ef4aeb4a9c644d4a6"


def install_k8s(context, chart, image):
    """Operator-only, first install. Do not upgrade an existing gateway."""
    if not context.strip() or context.startswith("-") or not context.isprintable():
        raise ValueError("select a named test context")
    if not sandbox_exec.IMAGE.fullmatch(image):
        raise ValueError("expected the promoted pilot image by digest")
    repository, digest = image.split("@")
    if ":" in repository.rsplit("/", 1)[1]:
        repository = repository.rsplit(":", 1)[0]
    archive = chart.read_bytes()
    if hashlib.sha256(archive).hexdigest() != CHART_SHA256:
        raise ValueError("OpenShell 0.1.11 chart digest mismatch")
    namespace = "assay-openshell-pilot"
    # Helm must read the same bytes we verified, even if the input file changes.
    with tempfile.TemporaryDirectory() as tmp:
        local = Path(tmp) / "openshell-0.1.11.tgz"
        local.write_bytes(archive)
        print(f"Installing OpenShell 0.1.11 on context {context} in {namespace}", file=sys.stderr, flush=True)
        subprocess.run(["helm", "install", "openshell", str(local),
                        "--namespace", namespace, "--create-namespace",
                        "--kube-context", context, "--values", str(HERE / "gateway-values.json"),
                        "--set-string", "sandbox.image.repository=" + repository,
                        "--set-string", "sandbox.image.digest=" + digest,
                        "--wait", "--timeout", "10m"], check=True, stdin=subprocess.DEVNULL, timeout=900)


def rehearse(proof, pin):
    """Exercise the released worker admission path without claiming the brief."""
    if not re.fullmatch(r"[0-9a-f]{64}", pin):
        raise ValueError("expected the independently prepared bundle digest")
    profile = read_enrollment()
    repo = HERE.parents[1]
    item = "assay--" + profile["consumer"].replace("/", "--")
    args = ["deskdispatch", item, "--dry-run", "--root", str(repo),
            "--repo", "medici-finance/assay", "--kit", "worker", "--tier", "strong",
            "--brief", str(repo / profile["consumer_path"]), "--openshell-proof", str(proof),
            "--openshell-bundle-sha256"]

    def check(value):
        return subprocess.run([*args, value], stdin=subprocess.DEVNULL, capture_output=True,
                              text=True, timeout=60, check=False)

    mismatch = ("0" if pin[0] != "0" else "1") + pin[1:]
    held = check(mismatch)
    if held.returncode != 5 or "invalid OpenShell observation, result or bundle digest" not in held.stderr:
        raise ValueError("expected a pickup hold for the mismatched pin")
    accepted = check(pin)
    if accepted.returncode != 0 or "deskdispatch: PLAN (dry run" not in accepted.stdout:
        raise ValueError("matching pickup dry run did not produce a plan")
    print(f"{item}: mismatched pin held, matching pin planned (two dry runs, no claim)")


def main(argv=None):
    cli = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    sub = cli.add_subparsers(dest="action", required=True)
    stage = sub.add_parser("prepare", help="export the offline input bundle")
    verify = sub.add_parser("verify", allow_abbrev=False, help="launch one disposable OpenShell sandbox")
    for command in (stage, verify):
        command.add_argument("--revision", required=True, help="full Assay commit ID")
        command.add_argument("--repo", type=Path, default=HERE.parents[1])
    stage.add_argument("--bundle", type=Path, required=True)
    verify.add_argument("--allow-gateway", action="store_true", required=True)
    verify.add_argument("--image", required=True)
    verify.add_argument("--bundle-sha256", required=True)
    verify.add_argument("--proof", type=Path, required=True)
    build = sub.add_parser("stage-k8s", help="prepare Kubernetes pilot image inputs offline")
    build.add_argument("--version", required=True)
    build.add_argument("--release-dir", required=True, type=Path)
    build.add_argument("--output", required=True, type=Path)
    install = sub.add_parser("install-k8s", allow_abbrev=False, help="install a fresh OpenShell test gateway with Helm")
    install.add_argument("--context", required=True)
    install.add_argument("--chart", type=Path, required=True, help="local OpenShell 0.1.11 chart archive")
    install.add_argument("--image", required=True, help="promoted pilot image by digest")
    install.add_argument("--allow-install", required=True, action="store_true",
                         help="authorize the Helm install in the selected test context")
    check = sub.add_parser("rehearse", help="check both pickup outcomes without claiming work")
    check.add_argument("--proof", type=Path, required=True)
    check.add_argument("--bundle-sha256", required=True)
    args = cli.parse_args(argv)
    try:
        if args.action == "rehearse":
            rehearse(args.proof, args.bundle_sha256)
        elif args.action == "stage-k8s":
            print(stage_k8s(HERE.parents[1], args.version, args.release_dir, args.output))
        elif args.action == "install-k8s":
            install_k8s(args.context, args.chart, args.image)
        elif args.action == "prepare":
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
