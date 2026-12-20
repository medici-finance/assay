"""Offline verification guest tests. No OpenShell runtime is required."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import guest


def passed_cases():
    names = [None, guest.TEST] + [guest.TEST + "/" + case for case in guest.CASES]
    return [dict(Action="pass", Package=guest.PACKAGE, **({"Test": name} if name else {})) for name in names]


class GuestTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.module = self.root / "source/forgeread"
        self.module.mkdir(parents=True)
        (self.module / "go.mod").write_text("sample")
        shutil.copyfile(HERE / "guest.py", self.root / "guest.py")
        self.enrollment = self.root / "enrollment.json"
        self.config = dict(schema="assay-openshell-v1", revision="a"*40, brief="forge-neutral/53", row=4,
                           command_sha256=guest.COMMAND_SHA256, source_paths=guest.SOURCE_PATHS)
        self.enrollment.write_text(json.dumps(self.config))

    def request(self):
        return dict(bundle_sha256=guest.bundle_digest(self.root), nonce="b"*64)

    def test_named_case_coverage(self):
        rows = passed_cases()
        self.assertEqual(len(rows), 13)
        guest.check_events(map(json.dumps, rows))
        for i in range(len(rows)):
            for change in ({"Action": "skip"}, {"Package": "unrelated"}):
                events = list(rows)
                events[i] = dict(rows[i], **change)
                with self.subTest(i=i, change=change), self.assertRaises(ValueError):
                    guest.check_events(map(json.dumps, events))
        with self.assertRaises(ValueError):
            guest.check_events(map(json.dumps, rows + [{"Action": "fail"}]))

    def test_fixed_command_isolated_environment(self):
        def fake_go(argv, **kwargs):
            self.assertEqual(argv, ["go", "test", "-count=1", "-json", "-run",
                                    "^TestRefreshSourceReceiptFlow$", "./refresh"])
            self.assertEqual(kwargs["cwd"], self.module)
            self.assertTrue(kwargs["check"])
            env = kwargs["env"]
            self.assertNotIn("GH_TOKEN", env)
            self.assertNotIn("GOFLAGS", env)
            self.assertEqual(env["GOTOOLCHAIN"], "local")
            for key in ("GOAUTH", "GOENV", "GOWORK", "GOSUMDB", "GOPROXY"):
                self.assertEqual(env[key], "off")
            self.home = Path(env["HOME"])
            self.assertTrue(self.home.is_dir())
            self.assertEqual(Path(env["GOCACHE"]).parent, self.home)
            for event in passed_cases():
                kwargs["stdout"].write(json.dumps(event).encode() + b"\n")

        request = self.request()
        with patch.dict(os.environ, GH_TOKEN="fixture", GOFLAGS="fixture"), \
                patch.object(guest.subprocess, "run", side_effect=fake_go):
            result = guest.verify(self.root, json.dumps(request).encode())
        self.assertEqual(result, dict(request, output=guest.SUMMARY,
                                      artifact_sha256=hashlib.sha256(guest.SUMMARY.encode()).hexdigest()))
        self.assertFalse(self.home.exists())

    def test_changed_enrollment_refused_before_execution(self):
        for field, value in (("brief", "other"), ("row", 5), ("revision", "HEAD"),
                             ("command_sha256", "0"*64), ("source_paths", [])):
            self.enrollment.write_text(json.dumps(dict(self.config, **{field: value})))
            with self.subTest(field=field), patch.object(guest.subprocess, "run") as run:
                with self.assertRaises(ValueError):
                    guest.verify(self.root, json.dumps(self.request()).encode())
                run.assert_not_called()

    def test_invalid_requests_and_stale_inputs(self):
        original = json.dumps(self.request()).encode()
        for raw in (b"", b"[]", original + b" " * 4096, original.replace(b"nonce", b"extra"),
                    original.replace(b'"nonce"', b'"nonce":"duplicate","nonce"')):
            with self.assertRaises(ValueError):
                guest.verify(self.root, raw)
        (self.module / "go.mod").write_text("changed")
        with self.assertRaisesRegex(ValueError, "bundle digest"):
            guest.verify(self.root, original)

    def test_modified_or_failed_build_has_no_result(self):
        def mutate(*args, **kwargs):
            for event in passed_cases():
                kwargs["stdout"].write(json.dumps(event).encode() + b"\n")
            (self.module / "go.mod").write_text("changed")

        with patch.object(guest.subprocess, "run", side_effect=mutate):
            with self.assertRaisesRegex(ValueError, "changed"):
                guest.verify(self.root, json.dumps(self.request()).encode())
        with patch.object(guest.subprocess, "run", side_effect=subprocess.CalledProcessError(1, "go")):
            with self.assertRaises(subprocess.CalledProcessError):
                guest.verify(self.root, json.dumps(self.request()).encode())

    def test_bundle_rejects_links_and_extra_files(self):
        extra = self.root / "extra"
        extra.touch()
        with self.assertRaises(ValueError):
            guest.bundle_digest(self.root)
        extra.unlink()
        alias = self.module / "alias"
        os.link(self.module / "go.mod", alias)
        with self.assertRaises(ValueError):
            guest.bundle_digest(self.root)
        if os.name == "posix":
            alias.unlink()
            alias.symlink_to(self.module / "go.mod")
            with self.assertRaises(ValueError):
                guest.bundle_digest(self.root)


if __name__ == "__main__":
    unittest.main()
