"""Run the host and the enrolled Go test offline with a local guest."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import guest
import pilot


class PilotTests(unittest.TestCase):
    def setUp(self):
        self.work = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.repo = HERE.parents[1]
        self.rev = subprocess.check_output(["git", "-C", self.repo, "rev-parse", "HEAD"], text=True).strip()
        self.bundle = self.work / "bundle"
        self.pin = pilot.prepare(self.repo, self.rev, self.bundle)
        self.image = "example.invalid/verify@sha256:" + "a"*64
        self.result = self.work / "result.json"

    def observe(self, run):
        return pilot.observe(self.repo, self.rev, self.pin, self.image, self.result, run=run)

    def test_real_coordinator_row(self):
        def local(image, request):
            self.assertEqual(image, self.image)
            return subprocess.run([sys.executable, "-I", "-B", self.bundle / "guest.py"],
                                  input=request, stdout=subprocess.PIPE, check=True, timeout=290).stdout
        self.observe(local)
        proof = json.loads(self.result.read_bytes())
        self.assertEqual(proof["output"], guest.SUMMARY)
        self.assertEqual(proof["artifact_sha256"], hashlib.sha256(guest.SUMMARY.encode()).hexdigest())
        self.assertEqual(proof["consumer"], "forge-neutral/54")
        self.assertEqual(proof["revision"], self.rev)
        self.assertEqual(proof["bundle_sha256"], self.pin)
        self.assertEqual(proof["expires_at"] - proof["observed_at"], 900)
        self.assertEqual({p.name for p in (self.bundle / "source/forgeread").iterdir()},
                         {"go.mod", "mirror", "refresh"})

    def test_wrong_pin_and_existing_output_stop_before_launch(self):
        def unexpected(*args):
            self.fail("unexpected launch")
        with self.assertRaises(ValueError):
            pilot.observe(self.repo, self.rev, "0"*64, self.image, self.result, run=unexpected)
        self.assertFalse(self.result.exists())
        self.result.write_text("keep")
        with self.assertRaises(FileExistsError):
            self.observe(unexpected)
        self.assertEqual(self.result.read_text(), "keep")

    def test_mismatched_response_is_not_published(self):
        for change in ({"nonce": "0"*64}, {"bundle_sha256": "0"*64},
                       {"output": "only one case"}, {"artifact_sha256": "f"*64}, {"extra": 1}):
            def mismatch(_, raw):
                obj = dict(json.loads(raw), output=guest.SUMMARY,
                           artifact_sha256=hashlib.sha256(guest.SUMMARY.encode()).hexdigest())
                return json.dumps(dict(obj, **change)).encode()
            with self.subTest(change=change), self.assertRaises(ValueError):
                self.observe(mismatch)
            self.assertFalse(self.result.exists())

    def test_missing_proof_directory(self):
        # regression: #8694
        self.result = self.work / "missing" / "result.json"
        def unexpected(*args):
            self.fail("launched before checking the output directory")
        with self.assertRaises(FileNotFoundError):
            self.observe(unexpected)

    def test_invalid_revision_or_gateway_failure(self):
        with self.assertRaises(ValueError):
            pilot.prepare(self.repo, "HEAD", self.work / "another")
        with self.assertRaises(ValueError):
            self.observe(lambda *_: b"")
        self.assertFalse(self.result.exists())

    def test_gateway_requires_explicit_opt_in(self):
        with patch.object(pilot, "observe") as run, self.assertRaises(SystemExit):
            pilot.main(["verify", "--revision", self.rev, "--image", self.image,
                        "--bundle-sha256", self.pin, "--proof", str(self.result)])
        run.assert_not_called()
