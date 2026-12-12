"""OpenShell transport tests. No gateway or CLI required."""

from contextlib import redirect_stderr
import io
from pathlib import Path
import subprocess
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import sandbox_exec as client


class PolicyTests(unittest.TestCase):
    def test_verification_policy(self):
        # Pin the entire policy without requiring a YAML package or a gateway.
        policy = Path(__file__).resolve().with_name("policy.yaml").read_text(encoding="utf-8")
        self.assertEqual(
            "\n".join(line for line in policy.splitlines() if not line.startswith("#")),
            """version: 1
filesystem_policy:
  include_workdir: false
  read_only: [/opt/assay-verify, /usr, /lib, /etc, /proc, /dev/urandom]
  read_write: [/tmp, /dev/null]
landlock:
  compatibility: hard_requirement
process:
  run_as_user: "999"
  run_as_group: "999"
network_policies: {}""",
        )


class SandboxTests(unittest.TestCase):
    image = "example.invalid/verify:v1@sha256:" + "a" * 64

    def setUp(self):
        self.enterContext(patch.dict(client.os.environ, {"OPENSHELL_GATEWAY": "fixture"}))
        self.stderr = self.enterContext(redirect_stderr(io.StringIO()))
        self.lifecycle = self.enterContext(patch.object(client.subprocess, "run"))
        self.launch = self.enterContext(patch.object(client.subprocess, "Popen"))
        self.proc = self.launch.return_value.__enter__.return_value
        self.proc.wait.return_value = 0
        self.proc.poll.return_value = 0
        self.proc.stdout = io.BytesIO(b'{"passed":true}\n')
        selector = self.enterContext(patch.object(client, "DefaultSelector"))
        self.selector = selector.return_value.__enter__.return_value
        self.selector.select.return_value = [object()]

    def test_disposable_sandbox(self):
        request = b'{"row":4}'
        events = []

        def lifecycle(argv, **kwargs):
            self.assertIn("on gateway fixture ", self.stderr.getvalue())
            self.assertIn(self.image, self.stderr.getvalue())
            events.append(argv[2])

        def receive(argv, *, stdin, **kwargs):
            self.assertEqual(stdin.read(), request)
            events.append(argv[2])
            return self.launch.return_value

        self.lifecycle.side_effect = lifecycle
        self.launch.side_effect = receive
        with patch.dict(client.os.environ, {"PATH": "/bin", "HOME": "/client", "GH_TOKEN": "fixture",
                                           "PGPASSWORD": "fixture", "OPENSHELL_GATEWAY": "fixture", "OPENSHELL_TELEMETRY_DISABLED": "1"}, clear=True):
            self.assertEqual(client.run(self.image, request), b'{"passed":true}\n')
        self.assertEqual(events, ["create", "exec", "delete"])
        create, delete = self.lifecycle.call_args_list
        argv = create.args[0]
        name = argv[argv.index("--name") + 1]
        self.assertRegex(name, "^assay-verify-[0-9a-f]{16}$")
        self.assertIn(name, self.stderr.getvalue())
        self.assertEqual(argv[argv.index("--policy") + 1], str(Path(__file__).resolve().with_name("policy.yaml")))
        self.assertEqual(argv[argv.index("--from") + 1], self.image)
        self.assertIn("--no-create-retry", argv)
        self.assertEqual(argv[argv.index("--timeout") + 1], "150")
        self.assertEqual(delete.args[0], ["openshell", "sandbox", "delete", name])
        self.launch.assert_called_once()
        args, options = self.launch.call_args
        self.assertEqual(args[0], [
            "openshell", "sandbox", "exec", "-n", name, "--no-tty", "--no-login-shell",
            "--workdir", "/tmp", "--env", "PATH=/usr/local/go/bin:/usr/bin:/bin",
            "--timeout", "300", "--", "/usr/bin/python3", "-I", "-B", "/opt/assay-verify/guest.py",
        ])
        for invocation in (create, self.launch.call_args, delete):
            self.assertEqual(invocation.kwargs["env"],
                             {"PATH": "/bin", "HOME": "/client", "OPENSHELL_GATEWAY": "fixture", "OPENSHELL_TELEMETRY_DISABLED": "1"})
            self.assertEqual(invocation.kwargs["stderr"], subprocess.DEVNULL)
            self.assertFalse(invocation.kwargs.get("shell"))
        self.assertEqual(options["stdout"], subprocess.PIPE)
        self.assertTrue(options["stdin"].closed)
        self.proc.kill.assert_not_called()

    def test_unpinned_or_invalid_input_never_contacts_gateway(self):
        for image in (None, "", "-n", "image:tag", "example.invalid/app:latest", self.image[:-1],
                      self.image + "x", self.image + "\n"):
            with self.subTest(image=image), self.assertRaises(ValueError):
                client.run(image, b"{}")
        for request in (None, "", b"", b" ", b"x" * 4097):
            with self.subTest(request_type=type(request)), self.assertRaises(ValueError):
                client.run(self.image, request)
        self.lifecycle.assert_not_called()
        self.launch.assert_not_called()

    def test_missing_gateway(self):
        with patch.dict(client.os.environ, {}, clear=True), self.assertRaises(ValueError):
            client.run(self.image, b"{}")
        self.lifecycle.assert_not_called()

    def test_failed_creation_never_runs_guest(self):
        self.lifecycle.side_effect = subprocess.CalledProcessError(1, "fixture")
        with self.assertRaisesRegex(ValueError, "create failed"):
            client.run(self.image, b"{}")
        self.lifecycle.assert_called_once()
        self.launch.assert_not_called()

    def test_failed_deletion_withholds_result(self):
        self.lifecycle.side_effect = [None, subprocess.TimeoutExpired("fixture", 180)]
        with self.assertRaisesRegex(ValueError, "delete failed"):
            client.run(self.image, b"{}")
        self.launch.assert_called_once()

    def test_exact_bounds(self):
        result = b"x" * 16384
        self.proc.stdout = io.BytesIO(result)
        self.assertEqual(client.run(self.image, b"y" * 4096), result)

    def test_oversized_output_stops_client(self):
        self.proc.poll.return_value = None
        self.proc.stdout = io.BytesIO(b"x" * 32000)
        with self.assertRaisesRegex(ValueError, "oversized"):
            client.run(self.image, b"{}")
        self.assertEqual(self.proc.stdout.tell(), 16385)
        self.proc.kill.assert_called_once()
        self.proc.wait.assert_not_called()
        self.assertEqual(self.lifecycle.call_args.args[0][2], "delete")

    def test_empty_output_and_bad_exit(self):
        for status, output in ((0, b""), (0, b" \n"), (3, b"private output")):
            self.proc.wait.return_value = status
            self.proc.stdout = io.BytesIO(output)
            with self.subTest(status=status), self.assertRaises(ValueError) as raised:
                client.run(self.image, b"{}")
            self.assertNotIn("private", str(raised.exception))
            self.assertEqual(self.lifecycle.call_args.args[0][2], "delete")

    def test_read_and_wait_timeouts(self):
        self.proc.poll.return_value = None
        self.selector.select.return_value = []
        with self.assertRaisesRegex(ValueError, "timed out"):
            client.run(self.image, b"{}")
        self.proc.kill.assert_called_once()
        self.proc.kill.reset_mock()
        self.selector.select.return_value = [object()]
        self.proc.wait.side_effect = subprocess.TimeoutExpired("private", 310)
        with self.assertRaisesRegex(ValueError, "timed out") as raised:
            client.run(self.image, b"{}")
        self.assertNotIn("private", str(raised.exception))
        self.proc.kill.assert_called_once()
        self.assertEqual(self.lifecycle.call_args.args[0][2], "delete")

    def test_no_fallback_when_exec_unavailable(self):
        self.launch.side_effect = FileNotFoundError("private detail")
        with self.assertRaises(ValueError) as raised:
            client.run(self.image, b"{}")
        self.assertNotIn("private", str(raised.exception))
        self.launch.assert_called_once()
        self.assertEqual(self.lifecycle.call_args.args[0][2], "delete")
