"""Offline release and Kubernetes pilot checks. No client or cluster needed."""
from contextlib import redirect_stderr, redirect_stdout
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parents[1] / "tools/release"))
import guest
import images_contract
import pilot


class KubernetesTests(unittest.TestCase):
    # regression: #8744
    def test_install_is_explicit_and_targeted(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        chart = root / "chart.tgz"
        chart.write_bytes(b"fixture")
        image = "example.invalid:5000/assay/pilot:v1@sha256:" + "b" * 64
        args = ["install-k8s", "--allow-install", "--context", "example",
                "--chart", str(chart), "--image", image]
        with patch.object(subprocess, "run") as helm, redirect_stderr(io.StringIO()) as err:
            for flag in ("--allow-install", "--context", "--chart", "--image"):
                pos = args.index(flag)
                with self.assertRaises(SystemExit):
                    pilot.main(args[:pos] + args[pos + (1 if pos == 1 else 2):])
            self.assertEqual(pilot.main(args), 2)
            self.assertIn("chart digest", err.getvalue())
            helm.assert_not_called()
            with patch.object(pilot, "CHART_SHA256", hashlib.sha256(chart.read_bytes()).hexdigest()):
                self.assertEqual(pilot.main(args[:-1] + ["example.invalid/assay:latest"]), 2)
                self.assertEqual(pilot.main(args[:3] + [" "] + args[4:]), 2)
                helm.assert_not_called()

                def inspect(cmd, **opts):
                    self.assertEqual(cmd[:3], ["helm", "install", "openshell"])
                    local = Path(cmd[3])
                    self.assertNotEqual(local, chart)
                    self.assertEqual(local.read_bytes(), b"fixture")
                    self.assertIsNone(opts.get("stderr"))
                    self.assertTrue(opts["check"])
                    self.assertIn("example", err.getvalue())

                helm.side_effect = inspect
                self.assertEqual(pilot.main(args), 0)
                cmd = helm.call_args.args[0]
                self.assertFalse(Path(cmd[3]).exists())
                for flag, expected in (("--namespace", "assay-openshell-pilot"), ("--kube-context", "example")):
                    self.assertEqual(cmd[cmd.index(flag) + 1], expected)
                self.assertIn("--wait", cmd)
                self.assertIn("sandbox.image.repository=example.invalid:5000/assay/pilot", cmd)
                self.assertIn("sandbox.image.digest=sha256:" + "b" * 64, cmd)
                values = json.loads(Path(cmd[cmd.index("--values") + 1]).read_bytes())
                for key in ("gateway", "sandboxRuntime", "supervisor"):
                    self.assertRegex(values[key]["image"]["digest"], r"^sha256:[0-9a-f]{64}$")
                self.assertEqual(values["service"]["type"], "ClusterIP")
                self.assertTrue(values["agentSandbox"]["preflight"]["enabled"])
                self.assertTrue(values["networkPolicy"]["enabled"])
                self.assertFalse(values["server"]["auth"]["allowUnauthenticatedUsers"])
                self.assertTrue(values["server"]["tls"]["enableMtls"])
                helm.side_effect = subprocess.CalledProcessError(1, cmd)
                self.assertEqual(pilot.main(args), 2)
                self.assertEqual(helm.call_count, 2)
                chart.write_bytes(b"changed")
                self.assertEqual(pilot.main(args), 2)
                self.assertEqual(helm.call_count, 2)

    def release(self, root, source):
        version = "v1.0.101"
        repo = "medici-finance/assay"
        images = []
        for name in sorted(images_contract.NAMES):
            path = repo + "/" + name if name != "verify-runner" else "medici-finance/verify-runner"
            ref = f"ghcr.io/{path}:{version}@sha256:" + "a"*64
            if name == "verify-runner":
                (root / "verify-runner-image.txt").write_text(ref+"\n")
            images.append(dict(name=name, ref=ref, platform="linux/amd64"))
        return dict(schema="release-images-v1", version=version, repository=repo,
                    source_revision=source, images=images)

    def write_assets(self, root, manifest):
        (root / "release-images.json").write_text(json.dumps(manifest))
        files = ["release-images.json", "verify-runner-image.txt"]
        (root / "checksums.txt").write_text("".join(
            hashlib.sha256((root/name).read_bytes()).hexdigest()+"  "+name+"\n" for name in files))

    # regression: #8744
    def test_release_checks_pilot_and_checkout_separately(self):
        source, revision = "a" * 40, "b" * 40
        with patch.object(subprocess, "check_output") as git:
            for head, diff, status in ((revision, "", ""), (source, "", ""),
                                       (revision, "pilot.py", ""), (revision, "", " M pilot.py")):
                git.side_effect = [source, revision, head, diff, status]
                if head == revision and not diff and not status:
                    self.assertEqual(pilot.release_revisions(HERE, "v1.0.101"), (source, revision))
                else:
                    with self.assertRaises(ValueError):
                        pilot.release_revisions(HERE, "v1.0.101")

    # regression: #8744
    def test_stage_uses_release_and_checkout(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        rev = subprocess.check_output(["git", "-C", HERE, "rev-parse", "HEAD"], text=True).strip()
        out = root / "out"
        args = ["stage-k8s", "--version", "v1.0.101", "--release-dir", str(root), "--output", str(out)]
        manifest = self.release(root, rev)
        self.write_assets(root, manifest)
        with patch.object(pilot, "release_revisions", return_value=(rev, rev)), redirect_stdout(io.StringIO()):
            self.assertEqual(pilot.main(args), 0)
            self.assertEqual((out / "revision").read_text().strip(), rev)
            self.assertEqual((out / "bundle-sha256").read_text().strip(), guest.bundle_digest(out/"bundle"))
            self.assertEqual((out / "runtime-tag").read_text().strip(), "v1.0.101")
            self.assertEqual((out / "runtime-sha256").read_text().strip(), "a"*64)
            self.assertEqual(pilot.main(args), 2)
            out = root / "fail"
            args[-1] = str(out)
            with patch.object(pilot, "prepare", side_effect=ValueError("missing input")):
                self.assertEqual(pilot.main(args), 2)
                self.assertFalse(out.exists())
            sums = root / "checksums.txt"
            sums.write_text(sums.read_text() * 2)
            self.assertEqual(pilot.main(args), 2)
            sums.write_text("")
            self.assertEqual(pilot.main(args), 2)
            self.write_assets(root, dict(manifest, source_revision="b"*40))
            self.assertEqual(pilot.main(args), 2)
            manifest["images"][0]["platform"] = "linux/arm64"
            self.write_assets(root, manifest)
            self.assertEqual(pilot.main(args), 2)
            self.assertFalse(out.exists())

    # regression: #8744
    def test_rehearsal_only_uses_dry_runs(self):
        pin = "a"*64
        args = ["rehearse", "--proof", "sample.json", "--bundle-sha256", pin]
        refused = subprocess.CompletedProcess([], 5, "", "invalid OpenShell observation, result or bundle digest")
        ok = subprocess.CompletedProcess([], 0, "deskdispatch: PLAN (dry run — nothing touched)", "")
        unrelated = subprocess.CompletedProcess([], 5, "", "other hold")
        with patch.object(subprocess, "run") as run, redirect_stderr(io.StringIO()):
            run.side_effect = [refused, ok]
            self.assertEqual(pilot.main(args), 0)
            self.assertEqual(run.call_count, 2)
            for call in run.call_args_list:
                cmd = call.args[0]
                self.assertEqual(cmd[0], "deskdispatch")
                self.assertIn("--dry-run", cmd)
                self.assertIn("assay--forge-neutral--54", cmd)
            self.assertNotIn(pin, run.call_args_list[0].args[0])
            self.assertIn(pin, run.call_args_list[1].args[0])
            for results in ([unrelated], [ok], [refused, refused]):
                run.side_effect = results
                self.assertEqual(pilot.main(args), 2)
