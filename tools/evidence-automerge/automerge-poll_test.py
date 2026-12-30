#!/usr/bin/env python3
"""Execute the staged poll's real shell steps with a stub API, without credentials."""
import contextlib
import copy
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest
import importlib.util
from unittest.mock import patch

sys.dont_write_bytecode = True

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / "ci/staged-workflows/evidence-automerge.yml"


def step(name):
    lines = WORKFLOW.read_text().splitlines()
    start = next(i for i, line in enumerate(lines) if line.strip() == "- name: " + name)
    run = next(i for i in range(start + 1, len(lines)) if lines[i].strip() == "run: |")
    indent = len(lines[run]) - len(lines[run].lstrip()) + 2
    body = []
    for line in lines[run + 1:]:
        if line.strip() and len(line) - len(line.lstrip()) < indent:
            break
        body.append(line[indent:])
    return "\n".join(body) + "\n"


STUB = r'''#!/usr/bin/env python3
import json, os, sys
from pathlib import Path
args = sys.argv[1:]
fixture = json.loads(Path(os.environ["API_FIXTURE"]).read_text())
with open(os.environ["API_LOG"], "a") as out:
    out.write(json.dumps(args) + "\n")
if args == ["api", "--paginate", "--slurp", "repos/example/project/pulls?state=open&base=main&per_page=100"]:
    if fixture.get("list_failure"):
        raise SystemExit(1)
    print(json.dumps(fixture["pages"]))
elif args[:2] == ["api", "repos/example/project/pulls/1"]:
    if fixture.get("metadata_failure"):
        raise SystemExit(1)
    assert args[2:] == ["--jq", "[.user.login, (.draft | tostring), .state, .base.ref, .node_id] | @tsv"]
    pr = fixture["current"]
    draft = json.dumps(pr.get("draft"), separators=(",", ":"))
    print("\t".join([pr.get("user", {}).get("login", ""), draft, pr.get("state", ""), pr.get("base", {}).get("ref", ""), pr.get("node_id", "")]))
elif args == ["api", "--paginate", "repos/example/project/pulls/1/files", "--jq", ".[ ].filename".replace(" ", "")]:
    if fixture.get("files_failure"):
        raise SystemExit(1)
    for filename in fixture["files"]:
        print(filename)
else:
    raise SystemExit("unexpected API call: " + repr(args))
'''


# Both readers of the operator's answer, the one that looks for pull requests and the one
# that merges, take exactly these. An answer that is not known is an error and merges nothing.
ANSWERS = {"": [], "none": [], " , ": [], "evidence": ["evidence"], "versions": ["versions"], "low-risk": ["low-risk"],
           "evidence, versions": ["evidence", "versions"], "evidence,versions,low-risk": ["evidence", "versions", "low-risk"]}
NO_ANSWERS = ("everything", "evidence,none", "Evidence", "evidence versions", "evidence,versoins", "low risk", "yes")


def record(brief="01", stream="example", digit="0", kind="run", ext="json"):
    return "docs/streams/" + stream + "/records/" + brief + "/20261012T000000Z-" + kind + "-" + digit * 40 + "." + ext


# The Apps of three roles, as this project names them and as another operator could.
def roster(prefix="assay-", **changes):
    entries = dict({"verifier": prefix + "verifier-app:11", "reviewer": prefix + "reviewer-app:12", "release": prefix + "release-app:13",
                    "board-writer": prefix + "board-writer:14"}, **changes)
    return ",".join(role + "=" + app for role, app in entries.items() if app)


def app(role="verifier", prefix="assay-", **changes):
    return dict({"login": prefix + role + "-app[bot]", "id": {"verifier": 11, "reviewer": 12, "release": 13}[role], "type": "Bot"}, **changes)


def pr(**changes):
    data = {"number": 1, "node_id": "PR_example", "user": app(),
            "draft": False, "state": "open", "base": {"ref": "main"}}
    data.update(changes)
    return data


class PollTests(unittest.TestCase):
    def test_patch_fences_every_live_key_consumer(self):
        names = {"assay-statusgen.yml", "assay-qualgen.yml", "verify-gate-close.yml",
                 "release.yml", "evidence-automerge.yml"}
        patch = ROOT / "ci/board-writer-migration/workflows.patch"
        targets = set(re.findall(r"^\+\+\+ b/\.github/workflows/(.+)$", patch.read_text(), re.M))
        self.assertEqual(targets, names)
        with tempfile.TemporaryDirectory() as directory:
            tmp = Path(directory)
            workflows = tmp / ".github/workflows"
            workflows.mkdir(parents=True)
            for name in names | {"verify-gate-open.yml"}:
                shutil.copyfile(ROOT / ".github/workflows" / name, workflows / name)
            result = subprocess.run(["git", "apply", str(patch)], cwd=tmp,
                                    text=True, capture_output=True, timeout=10)
            if result.returncode != 0:
                # A later reviewed job can change historical patch context.
                # Prove every live security pin below instead of requiring a
                # one-time migration patch to reverse forever.
                self.assert_projected_workflows(workflows)
            self.assert_projected_workflows(workflows)

    def assert_projected_workflows(self, workflows, expected_poll=None):
        count = 0
        for path in workflows.glob("*.yml"):
            jobs = re.split(r"^  [\w-]+:\n", path.read_text().split("\njobs:\n", 1)[1], flags=re.M)[1:]
            for job in jobs:
                if "secrets.BOARD_APP_PRIVATE_KEY" in job:
                    self.assertIn("    environment: board-writer\n", job, path.name)
                    count += 1
        # The live lane still holds the board-writer key until the staged one replaces it.
        poll = (workflows / "evidence-automerge.yml").read_text()
        own = "secrets.RELEASE_APP_PRIVATE_KEY" in poll
        self.assertEqual(count, 6 if own else 7)
        if own:
            enable = poll.split("\n  enable:\n", 1)[1]
            self.assertIn("    environment: release-app\n", enable)
            self.assertNotIn("secrets.", poll.split("\n  enable:\n", 1)[0])
        # One key holder is statusgen's scheduled reconcile job (derived-board/04).
        # Pin what makes it acceptable: schedule-only, this repository only, the
        # board-writer environment, and an App token narrowed to contents write. The
        # version before the switch also opened a pull request.
        statusgen = (workflows / "assay-statusgen.yml").read_text()
        reconcile = re.split(r"^  [\w-]+:\n", statusgen.split("\n  reconcile:\n", 1)[1], maxsplit=1, flags=re.M)[0]
        switched = "statusgen\" reconcile --apply --signed " in reconcile
        self.assertIn("    environment: board-writer\n", reconcile)
        due = " && needs.due.outputs.run == 'true'" if switched else ""
        self.assertIn("    if: ${{ github.event_name == 'schedule' && github.repository == 'medici-finance/assay'" + due + " }}\n", reconcile)
        self.assertEqual(sorted(re.findall(r"^\s+permission-[\w-]+: \w+$", reconcile, re.M)),
                         ["          permission-contents: write"] + ([] if switched else ["          permission-pull-requests: write"]))
        poll = (workflows / "evidence-automerge.yml").read_text()
        # These fixtures project the existing board-writer migration, not an
        # unrelated pending workflow proposal. Staged proposals are tested below.
        self.assertEqual(poll, expected_poll or (ROOT / ".github/workflows/evidence-automerge.yml").read_text())
        # The staged lane takes the App of the role from the roster; the live one still names it itself.
        self.assertEqual(re.findall(r"^\s+EVIDENCE_AUTHOR: (.+)$", poll, re.M),
                         ["${{ matrix.author }}"] if own else ["assay-verifier-app[bot]", "assay-verifier-app[bot]"])
        self.assertIn("permissions:\n  contents: read\n  pull-requests: read\n", poll.split("\njobs:\n", 1)[0])
        enable = poll.split("\n  enable:\n", 1)[1]
        self.assertIn("    needs: discover\n", enable)
        self.assertIn("    if: github.ref == 'refs/heads/main' && needs.discover.outputs.eligible == 'true'\n", enable)
        self.assertNotIn("  pull_request:", poll)
        self.assertNotIn("  pull_request_review:", poll)
        self.assertIn("          ref: ${{ github.sha }}\n", poll)
        self.assertIn("    if: github.ref == 'refs/heads/main'\n", poll)
        self.assertIn("github.ref == 'refs/heads/main'", (workflows / "release.yml").read_text().split("  changelog-roll:\n", 1)[1])

    def test_proposed_activation_preserves_all_security_pins(self):
        with tempfile.TemporaryDirectory() as directory:
            workflows = Path(directory)
            for name in ("assay-statusgen.yml", "assay-qualgen.yml", "verify-gate-open.yml", "verify-gate-close.yml", "release.yml", "evidence-automerge.yml"):
                shutil.copyfile(ROOT / ".github/workflows" / name, workflows / name)
            shutil.copyfile(WORKFLOW, workflows / "evidence-automerge.yml")
            self.assert_projected_workflows(workflows, WORKFLOW.read_text())
            # A matching staged/live edit must still fail the independently
            # pinned author and main-only gates, not merely the parity check.
            path = workflows / "evidence-automerge.yml"
            original = path.read_text()
            for before, after in (("EVIDENCE_AUTHOR: ${{ matrix.author }}", "EVIDENCE_AUTHOR: another-author"),
                                  ("github.ref == 'refs/heads/main' &&", "github.ref != 'refs/heads/main' &&")):
                changed = original.replace(before, after)
                path.write_text(changed)
                with self.assertRaises(AssertionError):
                    self.assert_projected_workflows(workflows, changed)
            path.write_text(original)

    def test_environment_and_parity_pins_reject_mutations(self):
        names = ("assay-statusgen.yml", "assay-qualgen.yml", "verify-gate-open.yml", "verify-gate-close.yml",
                 "release.yml", "evidence-automerge.yml")
        # Each mutation names the region of the file holding the pinned control
        # ("" = whole file). The pinned text must occur exactly once in that
        # region, so a later edit that repeats it elsewhere cannot silently
        # retarget the mutation away from the control it exists to prove.
        mutations = (
            ("assay-qualgen.yml", "", "    environment: board-writer\n", ""),
            ("assay-qualgen.yml", "", "secrets.BOARD_APP_PRIVATE_KEY", "secrets.ANOTHER_KEY"),
            ("release.yml", "  changelog-roll:\n", " && github.ref == 'refs/heads/main'", ""),
            ("evidence-automerge.yml", "", "name: evidence-automerge", "name: altered-poll"),
        )
        for name, anchor, before, after in mutations:
            with self.subTest(workflow=name, mutation=before):
                with tempfile.TemporaryDirectory() as directory:
                    workflows = Path(directory)
                    for filename in names:
                        shutil.copyfile(ROOT / ".github/workflows" / filename, workflows / filename)
                    # This control operates on the final promoted shape even
                    # when the suite is run before maintainer promotion.
                    patch = ROOT / "ci/board-writer-migration/workflows.patch"
                    if "    environment: board-writer\n" not in (workflows / "assay-qualgen.yml").read_text():
                        tree = workflows / ".github/workflows"
                        tree.mkdir(parents=True)
                        for filename in names:
                            shutil.copyfile(workflows / filename, tree / filename)
                        result = subprocess.run(["git", "apply", str(patch)], cwd=workflows,
                                                text=True, capture_output=True, timeout=10)
                        self.assertEqual(result.returncode, 0, result.stderr)
                        for filename in names:
                            shutil.copyfile(tree / filename, workflows / filename)
                    self.assert_projected_workflows(workflows)
                    path = workflows / name
                    original = path.read_text()
                    head, found, region = original.partition(anchor) if anchor else ("", "", original)
                    self.assertEqual(found, anchor)
                    # An anchored region ends at the next top-level job key.
                    scope = re.split(r"^  [\w-]+:\n", region, maxsplit=1, flags=re.M)[0] if anchor else region
                    self.assertEqual(scope.count(before), 1, (name, anchor, before))
                    path.write_text(head + found + region.replace(before, after, 1))
                    with self.assertRaises(AssertionError):
                        self.assert_projected_workflows(workflows)

    def run_step(self, name, enabled="evidence", apps=roster(), **changes):
        fixture = {"pages": [[pr()]], "current": pr(), "files": ["docs/streams/example/brief-01.md"]}
        fixture.update(changes)
        with tempfile.TemporaryDirectory() as directory:
            tmp = Path(directory)
            (tmp / "gh").write_text(STUB)
            (tmp / "gh").chmod(0o700)
            (tmp / "fixture.json").write_text(json.dumps(fixture))
            (tmp / "step.sh").write_text(step(name))
            env = dict(os.environ, PATH=str(tmp) + os.pathsep + os.environ["PATH"],
                       API_FIXTURE=str(tmp / "fixture.json"), API_LOG=str(tmp / "calls.jsonl"),
                       GH_TOKEN="offline-stub", REPO="example/project", PR="1", PR_NODE_ID="PR_example",
                       EVIDENCE_AUTHOR="assay-verifier-app[bot]", ASSAY_TRUSTED_BOT_SLUGS=apps,
                       ENABLED=enabled, RUNNER_TEMP=str(tmp), GITHUB_OUTPUT=str(tmp / "output"),
                       GITHUB_STEP_SUMMARY=str(tmp / "summary"))
            result = subprocess.run(["bash", "-e", str(tmp / "step.sh")], env=env, cwd=ROOT,
                                    text=True, capture_output=True, timeout=10)
            outputs = {}
            if (tmp / "output").exists():
                for line in (tmp / "output").read_text().splitlines():
                    key, value = line.split("=", 1)
                    outputs[key] = value
            self.summary = (tmp / "summary").read_text() if (tmp / "summary").exists() else ""
            return result, outputs

    def test_discovery_reads_later_pages_and_deduplicates(self):
        result, out = self.run_step("Find ready PRs of the enabled kinds on main", pages=[
            [pr(user={"login": "another-author"})], [pr(), pr(number=2, node_id="PR_second"), pr()]])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(out["eligible"], "true")
        self.assertEqual(json.loads(out["matrix"])["include"], [
            {"number": 1, "node_id": "PR_example", "category": "evidence", "author": "assay-verifier-app[bot]"},
            {"number": 2, "node_id": "PR_second", "category": "evidence", "author": "assay-verifier-app[bot]"}])

    def test_discovery_takes_only_the_enabled_kinds(self):
        both = [[pr(), pr(number=2, node_id="PR_pins", user=app("release"))]]
        for enabled, want in ANSWERS.items():
            with self.subTest(enabled=enabled):
                result, out = self.run_step("Find ready PRs of the enabled kinds on main", enabled=enabled, pages=both)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual([c["category"] for c in json.loads(out["matrix"])["include"]], [k for k in want if k != "low-risk"])
                self.assertEqual(self.summary, "AUTOMERGE_CATEGORIES, as this run got it: "
                                 + (", ".join(sorted(want)) or ("none" if enabled == "none" else "no answer, so nothing"))
                                 + ". Right before each merge the repository's own value decides.\n")
        for enabled in NO_ANSWERS:
            with self.subTest(enabled=enabled):
                result, out = self.run_step("Find ready PRs of the enabled kinds on main", enabled=enabled, pages=both)
                self.assertNotEqual(result.returncode, 0)
                self.assertNotEqual(out.get("eligible"), "true")
                for word in enabled.split(","):
                    self.assertIn(word, self.summary)

    def test_discovery_skips_ineligible_prs_and_empty_queue(self):
        for pages in ([], [[]], [[pr(user={"login": "another-author"}), pr(draft=True),
                                  pr(base={"ref": "another-branch"}), pr(state="closed")]]):
            with self.subTest(pages=pages):
                result, out = self.run_step("Find ready PRs of the enabled kinds on main", pages=pages)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(out, {"matrix": '{"include":[]}', "eligible": "false"})

    def test_discovery_takes_the_apps_of_the_roster(self):
        name = "Find ready PRs of the enabled kinds on main"
        for user in (app(id=15), app(type="User"), app(login="x-app[bot]"), app("reviewer"), None):
            with self.subTest(user=user):
                result, out = self.run_step(name, pages=[[pr(user=user)]])
                self.assertEqual((result.returncode, out["eligible"]), (0, "false"))
        result, out = self.run_step(name, apps=roster("acme-"), pages=[[pr(), pr(number=2, node_id="PR_theirs", user=app(prefix="acme-"))]])
        self.assertEqual([(c["number"], c["author"]) for c in json.loads(out["matrix"])["include"]], [(2, "acme-verifier-app[bot]")])
        for role in ("verifier", "reviewer", "release"):
            result, out = self.run_step(name, apps=roster(**{role: ""}))
            self.assertEqual((result.returncode, out), (1, {}))
            self.assertIn("ASSAY_TRUSTED_BOT_SLUGS names no App for the role " + role + "; nothing merges", result.stdout)
        # Without an answer there is nothing to look for, so nothing to complain about either.
        result, out = self.run_step(name, enabled="", apps="")
        self.assertEqual((result.returncode, out["eligible"]), (0, "false"))

    def test_discovery_failures_never_emit_eligible_output(self):
        cases = [{"list_failure": True}, {"pages": {}}, {"pages": [[None]]},
                 {"pages": [[pr(number=True)]]}, {"pages": [[pr(node_id="")]]},
                 {"pages": [[pr(), pr(node_id="different")]]},
                 {"pages": [[pr(number=i, node_id="PR_" + str(i)) for i in range(1, 258)]]}]
        for fixture in cases:
            with self.subTest(fixture=fixture):
                result, out = self.run_step("Find ready PRs of the enabled kinds on main", **fixture)
                self.assertNotEqual(result.returncode, 0)
                self.assertNotEqual(out.get("eligible"), "true")

    def test_guard_accepts_ready_verifier_docs_pr(self):
        result, out = self.run_step("Evaluate the Evidence-PR guards")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(out["eligible"], "true")

    def test_guard_rechecks_current_metadata_and_files(self):
        cases = [{"current": pr(user={"login": "another-author"})}, {"current": pr(draft=True)},
                 {"current": pr(state="closed")}, {"current": pr(base={"ref": "another-branch"})},
                 {"current": pr(node_id="different")}, {"files": []},
                 {"files": ["docs/streams/example/brief-01.md", "tools/run.sh"]},
                 {"files": ["docs/streams/FINDINGS.md"]}, {"files": ["STATUS.md"]}]
        for fixture in cases:
            with self.subTest(fixture=fixture):
                result, out = self.run_step("Evaluate the Evidence-PR guards", **fixture)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(out["eligible"], "false")

    def test_guard_unreadable_or_invalid_data_fails_closed(self):
        for fixture in ({"metadata_failure": True}, {"files_failure": True},
                        {"current": pr(draft=None)}, {"current": pr(user={})}):
            with self.subTest(fixture=fixture):
                result, out = self.run_step("Evaluate the Evidence-PR guards", **fixture)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(out["eligible"], "false")

    def test_shared_evidence_guard_matches_changelog_gate(self):
        def block(path):
            text = path.read_text()
            start = text.index('          # ─── SHARED BLOCK:')
            end = text.index('          # ─── END SHARED BLOCK', start)
            return text[start:end]
        self.assertEqual(block(WORKFLOW), block(ROOT / ".github/workflows/changelog-check.yml"))


class CleanMergeTests(unittest.TestCase):
    def setUp(self):
        spec = importlib.util.spec_from_file_location("merge_clean", ROOT / "tools/evidence-automerge/merge_clean.py")
        self.impl = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.impl)
        self.head = "a" * 40
        self.metadata = {"node_id": "PR_example", "user": app(),
                         "head": {"sha": self.head, "ref": "evidence/example", "repo": {"full_name": "example/project"}},
                         "state": "open", "draft": False, "base": {"ref": "main"}, "body": "", "labels": [], "changed_files": 1}
        self.view = {"id": "PR_example", "headRefOid": self.head, "state": "OPEN", "isDraft": False,
                     "baseRefName": "main", "mergeable": "MERGEABLE", "mergeStateStatus": "CLEAN",
                     "reviewDecision": "APPROVED", "statusCheckRollup": [
                         {"__typename": "StatusContext", "context": "leak-sweep", "state": "SUCCESS", "createdAt": "2026-10-12T00:00:00Z"},
                         {"__typename": "CheckRun", "name": "test", "workflowName": "ci", "status": "COMPLETED",
                          "conclusion": "SUCCESS", "completedAt": "2026-10-12T00:00:00Z",
                          "id": "check-1", "appId": "app-1", "workflowId": "workflow-1", "runAttempt": 1,
                          "checkSuiteId": "suite-1", "checkSuiteCreatedAt": "2026-10-12T00:00:00Z"}]}
        self.files = [[{"filename": record(), "status": "added"}]]
        self.modes = {}
        self.review_counter = 0
        self.reviews = [[self.review("Security-Review: pass", "COMMENTED"), self.review("Verdict: approve", "APPROVED")]]
        self.calls = []
        self.merge_result = {"merged": True, "sha": "c" * 40}
        self.parents = ["d" * 40, self.head]
        self.contents = {"repos/example/project/contents/docs?ref=main": [{"name": "streams"}]}
        self.answer = "evidence,versions"
        self.rules = [[{"type": "pull_request", "parameters": {"required_approving_review_count": 1}}],
                      [{"type": "required_status_checks", "parameters": {"required_status_checks": [{"context": "leak-sweep"}, {"context": "test"}]}}]]
        self.pr_number = "1"
        lane = patch.dict(os.environ, ASSAY_TRUSTED_BOT_SLUGS=roster(), MERGING_APP="assay-release-app")
        lane.start()
        self.addCleanup(lane.stop)

    def review(self, body, state, stamp="2026-10-12T00:00:00Z"):
        self.review_counter += 1
        return {"id": self.review_counter, "commit_id": self.head, "user": app("reviewer"),
                "submitted_at": stamp, "body": body, "state": state}

    def reviewed(self, reviews, head, *rest):
        return self.impl.reviewed(reviews, head, app("reviewer"), *rest)

    def call(self, args, body=None):
        self.calls.append((args, body))
        if args[:2] == ["api", "--method"]:
            self.assertEqual(args, ["api", "--method", "PUT", "repos/example/project/pulls/" + self.pr_number + "/merge", "--input", "-"])
            self.assertEqual(body, {"sha": self.head, "merge_method": "merge"})
            return self.merge_result
        if args[:2] == ["api", "graphql"]:
            return self.check_response()
        if args[:2] == ["pr", "view"]:
            return self.view
        if args[-1].endswith("/files?per_page=100"):
            return self.files
        if args[-1].endswith("/reviews?per_page=100"):
            return self.reviews
        if args[-1].endswith("/rules/branches/main?per_page=100"):
            return self.rules
        if args == ["api", "repos/example/project/actions/variables/AUTOMERGE_CATEGORIES"]:
            if isinstance(self.answer, Exception):
                raise self.answer
            return {"name": "AUTOMERGE_CATEGORIES", "value": self.answer}
        if "/git/trees/" in args[-1]:
            head, folder = args[-1].removeprefix("repos/example/project/git/trees/").split(":")
            self.assertEqual((args[:-1], head), (["api"], self.head))
            files = [file["filename"] for page in self.files for file in page]
            return {"truncated": False, "tree": [{"path": "import.jsonl", "mode": "120000", "type": "blob"}] + [
                {"path": path.rpartition("/")[2], "mode": self.modes.get(path, "100644")} for path in files if path.rpartition("/")[0] == folder]}
        if "/contents/" in args[-1]:
            return self.contents[args[-1]]
        if "/commits/" in args[-1]:
            return {"parents": [{"sha": sha} for sha in self.parents]}
        return self.metadata

    def check_response(self):
        suites, statuses = {}, []
        for c in self.view["statusCheckRollup"]:
            if c["__typename"] == "StatusContext":
                statuses.append(c)
                continue
            sid = c.get("checkSuiteId", "suite-1")
            suite = suites.setdefault(sid, {"id": sid, "createdAt": c.get("checkSuiteCreatedAt", "2026-10-12T00:00:00Z"),
                "app": {"id": c.get("appId", "app-1")}, "workflowRun": {"runAttempt": c.get("runAttempt", 1),
                "workflow": {"id": c.get("workflowId", c["workflowName"]), "name": c["workflowName"]}},
                "checkRuns": {"totalCount": 0, "pageInfo": {"hasNextPage": False}, "nodes": []}})
            suite["checkRuns"]["nodes"].append(dict(c, id=sid+"-"+c["name"]))
            suite["checkRuns"]["totalCount"] += 1
        return {"data": {"repository": {"object": {"oid": self.head, "status": {"contexts": statuses},
            "checkSuites": {"totalCount": len(suites), "pageInfo": {"hasNextPage": False, "endCursor": None},
                            "nodes": list(suites.values())}}}}}

    def run_merge(self):
        with patch.dict(os.environ, REPO="example/project", PR=self.pr_number, PR_NODE_ID=self.metadata["node_id"]):
            return self.logged(self.call)

    def logged(self, call):
        """Runs the helper and keeps what it printed."""
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            result = self.impl.run(call)
        self.log = out.getvalue()
        return result

    def writes(self):
        return [call for call in self.calls if call[1] is not None]

    def test_clean_merge_completes_at_exact_reviewed_head(self):
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)
        self.assertIn("merged reviewed PR 1 at inspected head " + self.head, self.log)

    def test_clean_merge_second_candidate_uses_its_own_identity(self):
        self.pr_number = "2685"
        self.metadata["node_id"] = self.view["id"] = "PR_second"
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)

    def test_clean_refusal_signals_completion(self):
        impl = Path(os.environ.get("REFUSAL_IMPL", str(ROOT / "tools/evidence-automerge/automerge-refusal.sh")))
        with tempfile.TemporaryDirectory() as directory:
            tmp = Path(directory)
            (tmp / "answer").write_text("gh: Pull request Pull request is in clean status")
            env = dict(os.environ, MUTATION_RC="1", MUTATION_OUT=str(tmp / "answer"),
                       SELF_CHECK="enable", PR="2627", GITHUB_OUTPUT=str(tmp / "output"))
            result = subprocess.run(["bash", str(impl)], env=env, text=True, capture_output=True, timeout=10)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertTrue((tmp / "output").exists(), "clean refusal discarded: no completion signal")
            self.assertEqual((tmp / "output").read_text(), "clean=true\n")

    def test_clean_merge_rechecks_candidate_state(self):
        for target, key, value in (("metadata", "draft", True), ("metadata", "state", "closed"),
                                   ("metadata", "node_id", "PR_other"), ("view", "isDraft", True),
                                   ("view", "headRefOid", "b" * 40), ("view", "baseRefName", "other"),
                                   ("view", "state", "CLOSED"), ("view", "id", "PR_other"),
                                   ("view", "reviewDecision", "CHANGES_REQUESTED"),
                                   ("view", "mergeStateStatus", "BLOCKED"), ("view", "mergeable", "UNKNOWN")):
            with self.subTest(target=target, key=key):
                obj = getattr(self, target)
                old = obj[key]
                obj[key] = value
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])
                obj[key] = old
        for key, value in (("user", app(login="other[bot]")), ("user", app(type="User")), ("user", app(id=15)), ("user", None),
                           ("base", {"ref": "other"}),
                           ("head", {"sha": self.head, "repo": {"full_name": "other/project"}})):
            with self.subTest(key=key, value=value):
                old = self.metadata[key]
                self.metadata[key] = value
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])
                self.metadata[key] = old

    def test_only_githubs_own_approved_counts(self):
        for answer in (None, "", "REVIEW_REQUIRED", "CHANGES_REQUESTED", "absent"):
            with self.subTest(answer=answer):
                self.view.pop("reviewDecision", None)
                if answer != "absent":
                    self.view["reviewDecision"] = answer
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])

    def test_clean_merge_requires_both_current_head_review_lanes(self):
        cases = [[], [self.review("Verdict: approve", "APPROVED")],
                 [self.review("Security-Review: pass", "COMMENTED")],
                 [self.review("Security-Review: fail", "COMMENTED"), self.review("Verdict: approve", "APPROVED")],
                 [self.review("Security-Review: pass", "COMMENTED"), self.review("Verdict: request-changes", "CHANGES_REQUESTED")]]
        stale = self.review("Verdict: approve", "APPROVED")
        stale["commit_id"] = "b" * 40
        cases.append([self.review("Security-Review: pass", "COMMENTED"), stale])
        cases.append(self.reviews[0] + [self.review("Security-Review: fail", "COMMENTED", "2026-10-12T01:00:00Z")])
        dismissed = self.review("Verdict: approve", "DISMISSED", "2026-10-12T01:00:00Z")
        cases.append(self.reviews[0] + [dismissed])
        impostor = self.review("Verdict: approve", "APPROVED")
        impostor["user"]["login"] = "other[bot]"
        cases.append([self.review("Security-Review: pass", "COMMENTED"), impostor])
        for reviews in cases:
            with self.subTest(reviews=reviews):
                self.reviews = [reviews]
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])

    def test_the_lane_merges_only_new_records_of_checks(self):
        good = {"filename": record(), "status": "added"}
        other = {"filename": record("02a", "desk.tools-v2", "f"), "status": "added"}
        self.files, self.metadata["changed_files"] = [[good], [other]], 2
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)
        for path in ("tools/run.sh", "STATUS.md", "docs/orders.md", "docs/streams/FINDINGS.md", "docs/streams/INTAKE.md", "docs/streams/.pod-probes",
                     "docs/streams/example/README.md", "docs/streams/example/brief-01-a.md", "docs/streams/example/rulings.md",
                     "docs/streams/example/scoping.md", "docs/streams/findings/F-1.md", "docs/streams/verify-outcomes/example/01-20261012T000000Z-0123456789ab.json",
                     record(kind="state"), record(kind="approval"), record(kind="check-change"), record(kind="delivery"), record(ext="jsonl"),
                     record(digit="g"), record().replace("0.json", ".json"), record().replace(".json", "0.json"), record().replace(".json", "xjson"),
                     record(stream="\u00e9tude"), record(stream="ex\u0430mple"), record("\u0661"), record(stream="ex\u00e9"), record() + "x", "x/" + record(), record() + "\n", record("01/02"), record(".."), record(stream=".."), record(stream="a/b"),
                     "docs/streams/example/records/01/import.jsonl", "docs/streams/example/records/01/x-" + record().rpartition("/")[2]):
            for files in ([[{"filename": path, "status": "added"}], [good]], [[good], [{"filename": path, "status": "added"}]]):
                with self.subTest(files=files):
                    self.files = files
                    self.held(says="not a new record of a check: " + repr(path))
        for status in ("modified", "removed", "renamed", "copied", "changed", "unchanged", None):
            with self.subTest(status=status):
                self.files = [[good], [dict(other, status=status, previous_filename=record("03"))]]
                self.held(says="not a new record of a check")
        self.files, self.metadata["changed_files"] = [[{"filename": "f%d" % i, "status": "added"} for i in range(7)]], 7
        self.held(says="'f4' and 2 more")

    def test_a_record_is_a_plain_file(self):
        good, other = ({"filename": record(brief), "status": "added"} for brief in ("01", "02"))
        self.files, self.metadata["changed_files"] = [[good, other]], 2
        for mode in ("120000", "160000", "100755", "040000", None):
            for path in (record("01"), record("02")):
                with self.subTest(mode=mode, path=path):
                    self.modes = {path: mode}
                    self.held(says="a link, a submodule")
        self.modes = {}
        for broken in ({"truncated": True}, {"truncated": None}, {"tree": []}):
            with self.subTest(broken=broken), patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
                answer = lambda args, body=None: {**self.call(args, body), **broken} if "/git/trees/" in args[-1] else self.call(args, body)
                self.assertEqual(self.logged(answer), 1)
                self.assertEqual(self.writes(), [])

    def test_clean_merge_holds_on_bad_or_pending_checks(self):
        original = json.loads(json.dumps(self.view["statusCheckRollup"]))
        for status, conclusion in (("COMPLETED", "FAILURE"), ("IN_PROGRESS", None), ("QUEUED", None), ("COMPLETED", "CANCELLED")):
            with self.subTest(status=status, conclusion=conclusion):
                self.view["statusCheckRollup"] = json.loads(json.dumps(original))
                self.view["statusCheckRollup"][1].update(status=status, conclusion=conclusion)
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])
        self.view["statusCheckRollup"] = original[1:]
        self.calls.clear()
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(self.writes(), [])

    def test_clean_merge_superseded_checks_do_not_hide_other_workflows(self):
        old = dict(self.view["statusCheckRollup"][1], conclusion="CANCELLED", completedAt="2026-10-11T00:00:00Z",
                   checkSuiteCreatedAt="2026-10-11T00:00:00Z", checkSuiteId="suite-old")
        self.view["statusCheckRollup"].append(old)
        reduced = self.impl.latest_run_per_check(self.view["statusCheckRollup"])
        self.assertEqual(len(reduced), 2)
        self.assertTrue(all(entry.get("conclusion") != "CANCELLED" for entry in reduced))
        self.assertEqual(self.run_merge(), 0)
        other = dict(old, workflowName="other", workflowId="other", checkSuiteId="suite-other",
                     checkSuiteCreatedAt="2026-10-12T01:00:00Z", completedAt="2026-10-12T01:00:00Z")
        self.view["statusCheckRollup"].append(other)
        self.calls.clear()
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(self.writes(), [])

    def test_completion_preserves_current_attempt(self):
        old = dict(self.view["statusCheckRollup"][1], startedAt="2026-10-12T00:00:00Z",
                   completedAt="2026-10-12T00:10:00Z", checkSuiteCreatedAt="2026-10-12T00:00:00Z",
                   checkSuiteId="suite-1", workflowId="workflow-1", appId="app-1", runAttempt=1)
        for state, conclusion in (("IN_PROGRESS", ""), ("COMPLETED", "FAILURE")):
            newer = dict(old, status=state, conclusion=conclusion, startedAt="2026-10-12T00:09:00Z",
                         completedAt="2026-10-12T00:09:30Z" if conclusion else "",
                         checkSuiteCreatedAt="2026-10-12T00:08:00Z", checkSuiteId="suite-2")
            self.assertFalse(self.impl.checks_green([self.view["statusCheckRollup"][0], old, newer]))

    def test_completion_requires_unambiguous_current_clearance(self):
        security = self.review("Security-Review: pass", "COMMENTED")
        correctness = self.review("Verdict: approve", "APPROVED")
        cases = [
            [self.review("```text\nSecurity-Review: pass\n```", "COMMENTED"), correctness],
            [self.review("> Security-Review: pass", "COMMENTED"), correctness],
            [self.review("Security-Review: pass\nVerdict: approve", "APPROVED")],
            [self.review("Security-Review: pass\nUndeclared-desk-decision: pending", "COMMENTED"), correctness],
            [security, correctness, self.review("**Security-Review: fail**", "CHANGES_REQUESTED", "2026-10-12T01:00:00Z"),
             self.review("Verdict: approve", "APPROVED", "2026-10-12T02:00:00Z")],
        ]
        for reviews in cases:
            with self.subTest(reviews=reviews):
                self.assertFalse(self.reviewed(reviews, self.head))

    def test_completion_preserves_canonical_line_boundaries(self):
        for separator in ("\v", "\f", "\r", "\x85", "\u2028", "\u2029"):
            with self.subTest(separator=repr(separator)):
                self.calls = []
                self.reviews = [[self.review("ordinary prefix" + separator + "Security-Review: pass", "COMMENTED"),
                                 self.review("Verdict: approve", "APPROVED")]]
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])

    def test_completion_withholds_mixed_fenced_verdict_artifacts(self):
        for body in ("Security-Review: pass\n```text\nVerdict: request-changes\n```",
                     "Security-Review: pass\n```text\nVerdict: approve\n```",
                     "Verdict: approve\n```text\nSecurity-Review: pass\n```"):
            with self.subTest(body=body):
                self.calls = []
                self.reviews = [[self.review("Security-Review: pass", "COMMENTED"), self.review("Verdict: approve", "APPROVED"), self.review(body, "APPROVED", "2026-10-12T01:00:00Z")]]
                # A mixed artifact cannot contribute grants; an embedded block
                # still withholds completion even after another lane approves.
                if "request-changes" not in body:
                    self.reviews = [[self.review(body, "APPROVED"),
                                     self.review("Security-Review: pass" if body.startswith("Verdict:") else "Verdict: approve", "APPROVED")]]
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])

    def test_completion_preserves_canonical_unicode_rules(self):
        for letter in ("\u0130", "\u0131"):
            with self.subTest(letter=letter):
                self.calls = []
                self.reviews = [[self.review("Security-Review: pass".replace("i", letter), "COMMENTED"),
                                 self.review("Verdict: approve", "APPROVED")]]
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])
        self.calls = []
        self.reviews = [[self.review("Security-Review: pass", "COMMENTED"), self.review("Verdict: approve", "APPROVED")]]
        self.metadata["labels"] = [{"name": "desk-decided"}]
        self.metadata["body"] = "\u001c## Desk-decided\n<!-- desk-r3-decision v1 -->\n1. decision: chosen\n alternative: other\n cost: small\n"
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(self.writes(), [])

    def test_completion_fenced_markers_do_not_move_declaration_holds(self):
        for hold, note in (("```text\nSecurity-Review: pass\n```\nUndeclared-desk-decision: pending", "Security-Review: pass"),
                           ("Security-Review: pass\nUndeclared-desk-decision: pending", "```text\nSecurity-Review: pass\n```")):
            with self.subTest(hold=hold):
                self.calls = []
                self.reviews = [[self.review("Security-Review: pass", "COMMENTED"), self.review("Verdict: approve", "APPROVED"),
                                 self.review(hold, "COMMENTED", "2026-10-12T01:00:00Z"),
                                 self.review(note, "COMMENTED", "2026-10-12T02:00:00Z")]]
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])

    def test_completion_honors_canonical_folded_declaration_labels(self):
        for label in ("desk-decided", "DESK-DECIDED", "de\u017fk-decided", "des\u212a-decided"):
            with self.subTest(label=label):
                self.calls = []
                self.metadata["labels"] = [{"name": label}]
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])

    def test_completion_holds_uncertain_attempts(self):
        base = self.view["statusCheckRollup"][1]
        for changes in ({"checkSuiteCreatedAt": ""}, {"checkSuiteCreatedAt": base["checkSuiteCreatedAt"]},
                        {"runAttempt": 2}, {"checkSuiteCreatedAt": "not-a-date"}):
            bad = dict(base, conclusion="FAILURE", checkSuiteId="other-suite", **changes)
            self.assertFalse(self.impl.checks_green([self.view["statusCheckRollup"][0], base, bad]))

    def test_completion_declaration_holds_clear_only_in_their_lane(self):
        base = self.reviews[0]
        hold = self.review("Undeclared-desk-decision: pending", "COMMENTED", "2026-10-12T01:00:00Z")
        security = self.review("Security-Review: pass", "COMMENTED", "2026-10-12T02:00:00Z")
        self.assertFalse(self.reviewed(base + [hold, security], self.head))
        note = self.review("Follow-up", "COMMENTED", "2026-10-12T03:00:00Z")
        self.assertFalse(self.reviewed(base + [hold, security, note], self.head))
        clearance = self.review("Verdict: approve", "APPROVED", "2026-10-12T04:00:00Z")
        self.assertTrue(self.reviewed(base + [hold, security, note, clearance], self.head))
        rejected = self.review("Verdict: request-changes", "CHANGES_REQUESTED", "2026-10-12T03:00:00Z")
        self.assertFalse(self.reviewed(base + [rejected, clearance], self.head))

    def test_completion_reconciles_check_provenance_and_pagination(self):
        response = self.check_response()
        for mutate in (lambda x: x["data"]["repository"]["object"].update(oid="b" * 40),
                       lambda x: x["data"]["repository"]["object"]["checkSuites"].update(totalCount=99),
                       lambda x: x["data"]["repository"]["object"]["checkSuites"]["nodes"][0]["checkRuns"]["pageInfo"].update(hasNextPage=True)):
            bad = copy.deepcopy(response)
            mutate(bad)
            with self.assertRaises(ValueError):
                self.impl.read_checks(lambda args: bad, "example/project", self.head)
        first, last = copy.deepcopy(response), copy.deepcopy(response)
        first["data"]["repository"]["object"]["checkSuites"].update(nodes=[], pageInfo={"hasNextPage": True, "endCursor": "next"})
        pages = iter([first, last])
        self.assertTrue(self.impl.checks_green(self.impl.read_checks(lambda args: next(pages), "example/project", self.head)))

    def test_completion_requires_consistent_declaration_metadata(self):
        block = "## Desk-decided\n<!-- desk-r3-decision v1 -->\n1. decision: chosen\n   alternative: other\n   cost: small\n"
        self.assertTrue(self.reviewed(self.reviews[0], self.head, block, ["desk-decided"]))
        self.assertFalse(self.reviewed(self.reviews[0], self.head, block, []))
        self.assertFalse(self.reviewed(self.reviews[0], self.head, "", ["desk-decided"]))
        self.assertFalse(self.reviewed(self.reviews[0], self.head, block.replace("   cost: small", ""), ["desk-decided"]))

    def test_completion_requires_distinct_review_artifact_ids(self):
        reviews = [dict(r) for r in self.reviews[0]]
        reviews[1]["id"] = reviews[0]["id"]
        with self.assertRaises(ValueError):
            self.reviewed(reviews, self.head)
        reviews[1].pop("id")
        with self.assertRaises(ValueError):
            self.reviewed(reviews, self.head)

    def test_completion_rechecks_readiness_before_the_write(self):
        for event in ("review", "check", "head", "declaration"):
            with self.subTest(event=event):
                self.setUp()
                reads = {"review": 0, "check": 0, "metadata": 0}
                def interleaved(args, body=None):
                    if args[-1].endswith("/reviews?per_page=100"):
                        reads["review"] += 1
                        if event == "review" and reads["review"] == 2:
                            self.reviews[0].append(self.review("Security-Review: fail", "CHANGES_REQUESTED", "2026-10-12T01:00:00Z"))
                    if args[:2] == ["api", "graphql"]:
                        reads["check"] += 1
                        if event == "check" and reads["check"] == 2:
                            self.view["statusCheckRollup"][1].update(status="IN_PROGRESS", conclusion="")
                    if args == ["api", "repos/example/project/pulls/1"]:
                        reads["metadata"] += 1
                        if reads["metadata"] == 2:
                            if event == "head": self.metadata["head"]["sha"] = "b" * 40
                            if event == "declaration": self.metadata["labels"] = [{"name": "desk-decided"}]
                    return self.call(args, body)
                with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
                    self.assertEqual(self.logged(interleaved), 0)
                self.assertEqual(self.writes(), [])

    def test_clean_merge_read_errors_and_server_refusal_fail_closed(self):
        with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
            self.assertEqual(self.logged(lambda *args: (_ for _ in ()).throw(RuntimeError("read refused"))), 1)
        self.assertEqual(self.writes(), [])
        self.files = {"not": "pages"}
        self.assertEqual(self.run_merge(), 1)
        self.assertEqual(self.writes(), [])
        self.files = [[{"filename": record(), "status": "added"}]]
        self.merge_result = {"merged": False, "sha": "c" * 40, "message": "head or protection changed"}
        self.assertEqual(self.run_merge(), 1)

    def test_a_merge_that_came_first_is_retried_once_from_the_first_read(self):
        for lost, want in ((1, 0), (2, 1)):
            with self.subTest(lost=lost):
                self.setUp()
                attempts = []
                def call(args, body=None):
                    if body is not None:
                        attempts.append(len(self.calls))
                        if len(attempts) <= lost:
                            self.calls.append((args, None))
                            raise self.impl.BaseMoved("Base branch was modified. (HTTP 405)")
                    return self.call(args, body)
                with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
                    self.assertEqual(self.logged(call), want)
                self.assertEqual(len(attempts), 2)
                self.assertIn("reading everything again", self.log)
                # The second attempt read everything again: metadata, files, reviews, checks, twice.
                self.assertGreater(attempts[1] - attempts[0], 9)

    def test_a_retry_that_finds_a_new_objection_does_not_merge(self):
        def call(args, body=None):
            if body is not None:
                self.reviews[0].append(self.review("Security-Review: fail", "COMMENTED", "2026-10-12T01:00:00Z"))
                raise self.impl.BaseMoved("Base branch was modified. (HTTP 405)")
            return self.call(args, body)
        with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
            self.assertEqual(self.logged(call), 0)
        self.assertEqual(self.writes(), [])

    def test_what_github_answers_to_a_write(self):
        def answer(text):
            return subprocess.CompletedProcess([], 1, "", "gh: " + text)
        for text, kind, says in (("Base branch was modified. Review and try the merge again. (HTTP 405)", self.impl.BaseMoved, ""),
                                 ("You're not authorized to push to this branch (HTTP 405)", RuntimeError, "list of who can push"),
                                 ("Resource not accessible by integration (HTTP 403)", RuntimeError, "list of who can push"),
                                 ("Head branch was modified. (HTTP 409)", RuntimeError, "Head branch"),
                                 ("Not Found (HTTP 404)", self.impl.NotThere, "Not Found")):
            with self.subTest(text=text), patch.object(self.impl.subprocess, "run", return_value=answer(text)):
                with self.assertRaises(kind) as caught:
                    self.impl.command_json(["api"], {"sha": self.head})
                self.assertIs(type(caught.exception), kind)
                self.assertIn(says, str(caught.exception))
        # The advice belongs to a refused write alone, and only a write can lose to another merge.
        for text, body in (("Head branch was modified. (HTTP 409)", {"sha": self.head}), ("Forbidden (HTTP 403)", None),
                           ("Base branch was modified. (HTTP 405)", None)):
            with self.subTest(text=text, body=body), patch.object(self.impl.subprocess, "run", return_value=answer(text)):
                with self.assertRaises(RuntimeError) as caught:
                    self.impl.command_json(["api"], body)
                self.assertIs(type(caught.exception), RuntimeError)
                self.assertNotIn("list of who can push", str(caught.exception))

    def test_the_merge_is_read_back(self):
        for parents in (["d" * 40], [self.head], ["d" * 40, "e" * 40], [self.head, "d" * 40]):
            with self.subTest(parents=parents):
                self.parents = parents
                self.assertEqual(self.run_merge(), 1)

    def test_the_operators_answer_decides_at_the_moment_of_the_merge(self):
        for answer, want in ANSWERS.items():
            for kind in ("evidence", "versions"):
                with self.subTest(answer=answer, kind=kind):
                    self.setUp()
                    self.answer = answer
                    self.assertEqual(self.run_kind(kind), 0)
                    self.assertEqual(len(self.writes()), int(kind in want))
                    self.assertIn("without a person: " + (", ".join(sorted(want)) or "nothing") + "\n", self.log)
                    self.assertEqual(kind + " waits for a person" in self.log, kind not in want)
        self.setUp()
        self.assertEqual(self.run_merge(), 0)
        write = self.calls.index(self.writes()[0])
        self.assertEqual(self.calls[write - 1][0][-1], "repos/example/project/actions/variables/AUTOMERGE_CATEGORIES",
                         "the answer is the last thing read before the merge")
        self.setUp()
        for answer in (*NO_ANSWERS, RuntimeError("Resource not accessible by integration (HTTP 403)")):
            with self.subTest(answer=answer):
                self.answer = answer
                self.held(1)
        self.answer = self.impl.NotThere("Not Found (HTTP 404)")
        self.held(says="without a person: nothing")
        # A stricter answer in the middle of a round stops what was about to merge.
        asked = []
        def call(args, body=None):
            if args[-1].endswith("/AUTOMERGE_CATEGORIES"):
                asked.append(args)
                self.answer = "evidence" if len(asked) == 1 else "none"
            return self.call(args, body)
        with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
            self.assertEqual(self.logged(call), 0)
        self.assertEqual((len(asked), self.writes()), (2, []))

    def test_orders_are_in_no_category(self):
        for kind in ("evidence", "versions"):
            for file in ({"filename": "docs/orders/hold.md", "status": "added"}, {"filename": "docs/orders/hold.md", "status": "modified"},
                         {"filename": "docs/orders/hold.md", "status": "removed"},
                         {"filename": "docs/streams/example/x.md", "status": "renamed", "previous_filename": "docs/orders/hold.md"}):
                with self.subTest(kind=kind, file=file):
                    self.setUp()
                    self.files = [[file]]
                    self.assertEqual(self.run_kind(kind), 0)
                    self.assertEqual(self.writes(), [])
                    self.assertIn("for people to write", self.log)

    def test_an_order_on_main_stops_the_lane(self):
        docs, orders = ("repos/example/project/contents/docs" + more + "?ref=main" for more in ("", "/orders"))
        self.contents = {docs: [{"name": "orders"}], orders: [{"name": "README.md"}]}
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)
        self.contents[orders].append({"name": "2026"})
        self.held(says="has no reader for it")
        # An order that arrives after the first look counts as well.
        self.contents[orders].pop()
        looks = []
        def call(args, body=None):
            if args[-1] == orders:
                looks.append(args)
                if len(looks) == 2:
                    self.contents[orders].append({"name": "hold.md"})
            return self.call(args, body)
        with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
            self.assertEqual(self.logged(call), 0)
        self.assertEqual((len(looks), self.writes()), (2, []))
        # Not being able to look is not the same as no order.
        for contents in ({}, {docs: [{"name": "orders"}]}, {docs: {"message": "Not Found"}}):
            self.contents = contents
            self.assertEqual(self.run_merge(), 1)
            self.assertEqual(self.writes(), [])

    def test_the_reader_of_the_orders_decides_when_there_is_one(self):
        with tempfile.TemporaryDirectory() as directory:
            tmp = Path(directory)
            def git(*args):
                subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.com", *args], check=True, capture_output=True)
            git("init", "-q", "-b", "main", str(tmp / "up"))
            git("-C", str(tmp / "up"), "commit", "-q", "--allow-empty", "-m", "one")
            git("clone", "-q", str(tmp / "up"), str(tmp / "clone"))
            git("-C", str(tmp / "up"), "commit", "-q", "--allow-empty", "-m", "two")
            # Orders lie on main, and the reader says what they mean.
            docs, orders = ("repos/example/project/contents/docs" + more + "?ref=main" for more in ("", "/orders"))
            self.contents = {docs: [{"name": "orders"}], orders: [{"name": "ended.md"}]}
            reader, log = tmp / "orders-check", tmp / "log"
            free = "free: example/project#1"
            for code, said, want, writes in ((0, free, 0, 1), (5, "held", 0, 0), (6, "no list", 1, 0),
                                             (0, "", 1, 0), (0, "free: example/project#2", 1, 0), (6, free, 1, 0)):
                with self.subTest(code=code, said=said):
                    self.calls.clear()
                    reader.write_text("#!/bin/sh\necho \"$* ${GH_TOKEN-none} $(git log -1 --format=%s origin/main)\" >> " + str(log) + "\necho '" + said + "'\nexit " + str(code) + "\n")
                    reader.chmod(0o700)
                    with patch.dict(os.environ, ORDERS_CHECK=str(reader), CHECK_ROOT=str(tmp / "clone"), GH_TOKEN="app"):
                        self.assertEqual(self.run_merge(), want)
                    self.assertEqual(len(self.writes()), writes)
            first = log.read_text().splitlines()[0]
            self.assertEqual(first, "--root " + str((tmp / "clone").resolve()) + " example/project#1 none two")
            shutil.rmtree(tmp / "up")
            reader.write_text("#!/bin/sh\necho '" + free + "'\n")
            self.calls.clear()
            with patch.dict(os.environ, ORDERS_CHECK=str(reader), CHECK_ROOT=str(tmp / "clone")):
                self.assertEqual(self.run_merge(), 1)
            self.assertIn("main could not be fetched for its orders: fatal", self.log)
            self.assertEqual(self.writes(), [])

    def run_kind(self, kind, answers=(0, 0), **env):
        """Runs one kind; answers are the exit codes of the comparison with the release."""
        if kind == "versions":
            self.metadata["user"] = app("release")
            self.metadata["head"]["ref"] = env.pop("branch", "release-train/pins")
        with tempfile.TemporaryDirectory() as directory:
            tool, log = Path(directory) / "desktrain", Path(directory) / "log"
            tool.write_text("#!/bin/sh\necho \"$* token=${GH_TOKEN-none}${GITHUB_TOKEN-none}\" >> " + str(log) + "\n"
                            "n=$(wc -l < " + str(log) + ")\nset -- " + " ".join(map(str, answers)) + "\nshift $((n - 1))\necho reason; exit $1\n")
            tool.chmod(0o700)
            values = dict({"DESKTRAIN": str(tool), "CATEGORY": kind, "REPO": "example/project", "PR": "1", "GH_TOKEN": "app",
                           "PR_NODE_ID": "PR_example", "CHECK_ROOT": directory}, **env)
            with patch.dict(os.environ, values):
                result = self.logged(self.call)
            self.asked = log.read_text().splitlines() if log.exists() else []
            return result

    def test_a_version_pull_request_merges_when_it_is_the_rebuild(self):
        self.files = [[{"filename": ".assay-versions", "status": "modified"}]]
        self.assertEqual(self.run_kind("versions"), 0)
        self.assertEqual(len(self.writes()), 1)
        self.assertEqual(len(self.asked), 2, "asked before and again right before the write")
        for line in self.asked:
            self.assertIn("check --repo example/project --pr 1 --head " + self.head + " --root ", line)
            self.assertIn("token=nonenone", line, "the merging token reached the comparison")

    def test_a_version_pull_request_that_is_not_the_rebuild_is_never_merged(self):
        self.files = [[{"filename": ".assay-versions", "status": "modified"}]]
        for answers, want in (((5,), 0), ((0, 5), 0), ((6,), 1), ((0, 6), 1), ((1,), 1), ((127,), 1)):
            with self.subTest(answers=answers):
                self.calls.clear()
                self.assertEqual(self.run_kind("versions", answers), want)
                self.assertEqual(self.writes(), [])
                if want == 0:
                    self.assertIn("held: reason", self.log)
        self.calls.clear()
        self.assertEqual(self.run_kind("versions", DESKTRAIN="/nonexistent/desktrain"), 1)
        self.assertEqual(self.writes(), [])

    def test_a_kind_takes_only_its_own_author_and_branch(self):
        self.assertEqual(self.run_kind("versions", branch="other"), 0)
        self.assertEqual(self.writes(), [])
        self.setUp()
        self.metadata["user"] = app("release")
        self.assertEqual(self.run_kind("evidence"), 0)
        self.assertEqual(self.writes(), [])
        self.setUp()
        self.assertEqual(self.run_kind("anything"), 1)
        self.assertEqual(self.calls, [])

    def test_a_version_pull_request_needs_every_required_check(self):
        for change in ("missing", "SKIPPED", "NEUTRAL", "FAILURE"):
            with self.subTest(change=change):
                self.setUp()
                self.rules[1][0]["parameters"]["required_status_checks"].append({"context": "build-test"})
                if change != "missing":
                    self.view["statusCheckRollup"].append(dict(self.view["statusCheckRollup"][1], name="build-test", conclusion=change))
                self.assertEqual(self.run_kind("versions"), 0)
                self.assertEqual(self.writes(), [])
                self.assertIn("checks are incomplete" if change == "FAILURE" else "a required check is missing", self.log)
        # main requires no check: the workflow names them, and naming none is no answer.
        self.setUp()
        self.rules.pop()
        self.assertEqual(self.run_kind("versions"), 1)
        self.assertEqual(self.writes(), [])
        self.assertEqual(self.run_kind("versions", REQUIRED_CHECKS="test, lint"), 0)
        self.assertEqual(self.writes(), [])
        self.assertEqual(self.run_kind("versions", REQUIRED_CHECKS="test"), 0)
        self.assertEqual(len(self.writes()), 1)
        # A red check that nobody requires holds it all the same.
        self.setUp()
        self.view["statusCheckRollup"].append(dict(self.view["statusCheckRollup"][1], name="extra", conclusion="FAILURE"))
        self.assertEqual(self.run_kind("versions"), 0)
        self.assertEqual(self.writes(), [])

    def held(self, code=0, says=""):
        """Runs the helper and expects no merge, with this exit code and this in its log."""
        self.calls.clear()
        self.assertEqual(self.run_merge(), code)
        self.assertEqual(self.writes(), [])
        self.assertIn(says, self.log)

    def test_the_security_review_must_stand_at_this_head(self):
        security, approve = self.reviews[0]
        later = "2026-10-12T01:00:00Z"
        for name, reviews in (("at an older commit", [dict(security, commit_id="b" * 40), approve]),
                              ("dismissed", [dict(security, state="DISMISSED"), approve]),
                              ("with changes requested", [dict(security, state="CHANGES_REQUESTED"), approve]),
                              ("dismissed after another pass", [security, approve, self.review("Security-Review: pass", "DISMISSED", later)]),
                              ("from a person with the App's name", [dict(security, user=dict(security["user"], type="User")), approve])):
            with self.subTest(name):
                self.reviews = [reviews]
                self.held(says="review lanes")
        for reviews in ([dict(security, state="APPROVED"), approve],
                        [self.review("Security-Review: fail", "CHANGES_REQUESTED"), approve, self.review("Security-Review: pass", "COMMENTED", later)],
                        [security, approve, self.review("Security-Review: fail\nUndeclared-desk-decision: one", "COMMENTED", later),
                         self.review("Security-Review: pass", "COMMENTED", "2026-10-12T02:00:00Z")]):
            self.assertTrue(self.reviewed(reviews, self.head))

    def test_the_correctness_review_and_its_declarations(self):
        security, approve = self.reviews[0]
        hold = self.review("Undeclared-desk-decision: one", "COMMENTED", "2026-10-12T01:00:00Z")
        old = dict(self.review("Verdict: approve", "APPROVED", "2026-10-12T02:00:00Z"), commit_id="b" * 40)
        for reviews in ([security, self.review("Looks fine", "APPROVED")],
                        [security, self.review("```\nVerdict: approve\n```", "APPROVED")],
                        # What stands on the line of a fence is no grant either, in both lanes.
                        [security, self.review("```\nquoted\n```Verdict: approve", "APPROVED")],
                        [self.review("```\nquoted\n```Security-Review: pass", "COMMENTED"), approve],
                        [security, self.review("Please mend this", "CHANGES_REQUESTED"), self.review("Verdict: approve", "APPROVED")],
                        [security, approve, hold, old],
                        [security, self.review("Verdict: approve\nUndeclared-desk-decision:", "APPROVED")]):
            with self.subTest(reviews=reviews):
                self.assertFalse(self.reviewed(reviews, self.head))
        for word in ("none", "None found.", "none - looked at all of it", "none\u00a0"):
            self.assertTrue(self.reviewed([security, self.review("Verdict: approve\nUndeclared-desk-decision: " + word, "APPROVED")], self.head))
        for change in ({"body": None}, {"submitted_at": None}, {"id": 0}, {"id": True}, {"submitted_at": "yesterday"}):
            with self.subTest(change=change), self.assertRaises(ValueError):
                self.reviewed([security, dict(approve, **change)], self.head)
        with self.assertRaises(ValueError):
            self.reviewed([security, approve, "a review"], self.head)

    def test_the_declaration_section_is_read_to_its_end_and_no_further(self):
        block = "## Desk-decided\n<!-- desk-r3-decision v1 -->\n1. decision: chosen\n   alternative: other\n   cost: small\n"
        labelled = lambda body: self.impl.declaration_clear(body, ["desk-decided"])
        for body in ("# Title\n" + block, block + "## Next\n2. decision:\n", block + "## Desk-decided\n",
                     block + block.split("-->\n")[1].replace("1.", "2."),
                     block.replace("<!--", "1. decision: before the marker\n<!--"), "```\n## Desk-decided\n```\n" + block):
            with self.subTest(body=body):
                self.assertTrue(labelled(body))
        early = block.replace("<!-- desk-r3-decision v1 -->\n", "") + "<!-- desk-r3-decision v1 -->\n"
        for body in (early, block.replace("<!-- desk-r3-decision v1 -->\n", ""), block.split("1.")[0], block.replace("chosen", ""),
                     block.replace("other", ""), block.replace("small", ""),
                     # Each decision needs its own fields; those of the next one don't count.
                     block.replace("1. decision: chosen\n", "1. decision: bare\n2. decision: chosen\n")):
            with self.subTest(body=body):
                self.assertFalse(labelled(body))
        self.assertTrue(self.impl.declaration_clear("```\n## Desk-decided\n```\n", []))
        # The body of the pull request is what is read, not only its labels.
        self.metadata["body"] = block
        self.held(says="review lanes")
        self.metadata["labels"] = [{"name": "desk-decided"}]
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)

    def test_emphasis_around_a_marker(self):
        for line, want in (("*x*", "x"), ("**x", "x"), ("** x", "** x"), ("x**", "x"), ("x **", "x **"), ("x **y", "x y"),
                           ("x** y", "x y"), ("a_b", "a_b"), ("\u00e9_a", "\u00e9a"), ("a_\u00e9", "a\u00e9"), (":_a", ":a"), ("a_:", "a:"), ("***", "***"), ("  x\t\r", "x")):
            with self.subTest(line=line):
                self.assertEqual(self.impl.marker_values(line, r"(.*)"), [want])

    def test_an_incomplete_answer_is_no_answer(self):
        for changes, says in (({"changed_files": 2}, "changed-file"), ({"changed_files": 0}, "changed-file"), ({"changed_files": True}, "changed-file"),
                              ({"changed_files": None}, "changed-file"), ({"body": []}, "declaration metadata"), ({"body": 5}, "declaration metadata"),
                              ({"labels": {}}, "declaration metadata"), ({"labels": None}, "declaration metadata"), ({"labels": [{"name": 5}]}, "declaration labels")):
            with self.subTest(changes=changes):
                before = dict(self.metadata)
                self.metadata.update(changes)
                self.held(1, says)
                self.metadata = before
        body = self.metadata.pop("body")
        self.held(1, "declaration metadata")
        self.metadata["body"] = body
        for value in ({}, {"message": "Not Found"}, [{"a": 1}], None):
            with self.subTest(value=value), self.assertRaisesRegex(ValueError, "paginated"):
                self.impl.pages(value)
        self.files, self.metadata["changed_files"] = [["a file"]], 1
        self.held(1)
        self.assertFalse(self.impl.only_records([]))
        for file in ("a file", {"filename": None}, {}):
            with self.subTest(file=file), self.assertRaisesRegex(ValueError, "changed-file entry"):
                self.impl.only_records([file])
        for sha in ("main", None, "A" * 40):
            with self.subTest(sha=sha):
                self.setUp()
                self.metadata["head"]["sha"] = self.view["headRefOid"] = sha
                self.held(says="candidate state changed")

    def test_a_malformed_request_reads_nothing(self):
        for change in ({"REPO": "example"}, {"REPO": "example/project/x"}, {"REPO": "example/pro ject"}, {"PR": "0"}, {"PR": "1/merge"}, {"PR_NODE_ID": ""}):
            with self.subTest(change=change), patch.dict(os.environ, dict({"REPO": "example/project", "PR": "1", "PR_NODE_ID": "PR_example"}, **change)):
                self.assertEqual(self.logged(self.call), 1)
                self.assertEqual(self.calls, [])

    def test_a_held_candidate_is_named_by_githubs_own_words_and_read_no_further(self):
        self.view.update(mergeStateStatus="BLOCKED", reviewDecision="REVIEW_REQUIRED")
        self.held(says="GitHub says BLOCKED, MERGEABLE, REVIEW_REQUIRED")
        self.assertEqual(len(self.calls), 2)

    def test_every_answer_of_the_second_read_counts_alone(self):
        moved = "b" * 40
        for name, metadata, view in (("review", {}, {"reviewDecision": "REVIEW_REQUIRED"}), ("rules", {}, {"mergeStateStatus": "BLOCKED"}),
                                     ("conflict", {}, {"mergeable": "CONFLICTING"}), ("draft", {"draft": True}, {}), ("closed", {"state": "closed"}, {}),
                                     # Another head that is ready in every respect is still not the one that was read.
                                     ("head", {"head": {"sha": moved, "ref": "evidence/example", "repo": {"full_name": "example/project"}}}, {"headRefOid": moved})):
            with self.subTest(name):
                self.setUp()
                self.reviews[0] += [dict(self.review(r["body"], r["state"]), commit_id=moved) for r in self.reviews[0][:2]]
                seen = []
                def call(args, body=None):
                    if args == ["api", "repos/example/project/pulls/1"]:
                        seen.append(args)
                        if len(seen) == 2:
                            self.metadata = dict(self.metadata, **metadata)
                            self.view = dict(self.view, **view)
                    return self.call(args, body)
                with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
                    self.assertEqual(self.logged(call), 0)
                self.assertEqual((len(seen), self.writes()), (2, []))
                self.assertIn("candidate changed", self.log)

    def test_what_counts_as_a_finished_green_check(self):
        sweep, check = self.view["statusCheckRollup"]
        green, required = self.impl.checks_green, self.impl.required_green
        for conclusion in ("SUCCESS", "NEUTRAL", "SKIPPED"):
            self.assertTrue(green([sweep, dict(check, conclusion=conclusion)]))
        for entries in ([sweep, dict(check, status="IN_PROGRESS")], [dict(sweep, state="PENDING"), check], [dict(sweep, state="FAILURE"), check],
                        [dict(sweep, context="other"), check], [dict(check, name="leak-sweep", context="leak-sweep"), check]):
            with self.subTest(entries=entries):
                self.assertFalse(green(entries))
        self.assertTrue(green([check], leak_sweep=False))
        # One name in two workflows: both have to succeed.
        twice = [dict(check, conclusion="SKIPPED"), dict(check, workflowId="workflow-2")]
        self.assertFalse(required(twice, {"test"}))
        self.assertFalse(required(twice[::-1], {"test"}))
        self.assertTrue(required(twice[1:], {"test"}))
        for entries, says in ((None, "missing"), ("x", "missing"), ({"a": 1}, "missing"), ([], "missing"), ([1], "invalid check"),
                              ([dict(check, name="")], "identity"), ([dict(check, workflowId="")], "identity")):
            with self.subTest(entries=entries), self.assertRaisesRegex(ValueError, says):
                self.impl.latest_run_per_check(entries)

    def test_which_of_two_reports_is_the_newer_one(self):
        sweep, check = self.view["statusCheckRollup"]
        red = dict(sweep, state="FAILURE", createdAt="2026-10-11T00:00:00Z")
        self.assertTrue(self.impl.checks_green([red, sweep, check]))
        self.assertFalse(self.impl.checks_green([dict(red, createdAt="2026-10-13T00:00:00Z"), sweep, check]))
        # Where the order cannot be told, the red one counts.
        for bad, good in (({"checkSuiteCreatedAt": "2026-10-11T00:00:00Z"}, {"runAttempt": 2}), ({"checkSuiteCreatedAt": None}, {}),
                          ({"checkSuiteCreatedAt": "0001-01-01T00:00:00Z"}, {})):
            with self.subTest(bad=bad, good=good):
                self.assertFalse(self.impl.checks_green([sweep, dict(check, conclusion="FAILURE", checkSuiteId="suite-2", **bad), dict(check, **good)]))

    def test_the_checks_are_read_whole_or_not_at_all(self):
        def commit(answer):
            return answer["data"]["repository"]["object"]
        def suites(answer):
            return commit(answer)["checkSuites"]
        def read(*answers):
            asked = []
            def call(args):
                asked.append(args)
                self.assertLessEqual(len(asked), len(answers), "it asks on and on")
                return answers[len(asked) - 1]
            return self.impl.read_checks(call, "example/project", self.head), asked
        def twice(answer, what):
            what.append(copy.deepcopy(what[0]))
            return answer
        whole = self.check_response()
        more = copy.deepcopy(whole)
        suites(more).update(nodes=[], pageInfo={"hasNextPage": True, "endCursor": "next"})
        entries, asked = read(more, whole)
        self.assertNotIn("after=next", asked[0])
        self.assertIn("after=next", asked[1])
        self.assertEqual(len(entries), 2)
        bare = copy.deepcopy(whole)
        commit(bare)["status"] = None
        self.assertEqual(len(read(bare)[0]), 1)
        def check_runs(answer):
            return suites(answer)["nodes"][0]["checkRuns"]
        endless = copy.deepcopy(more)
        suites(endless)["pageInfo"]["endCursor"] = None
        failed = dict(copy.deepcopy(whole), errors=[{"message": "partial"}])
        same_suite = copy.deepcopy(whole)
        twice(same_suite, suites(same_suite)["nodes"])
        suites(same_suite)["totalCount"] = 2
        short = copy.deepcopy(whole)
        check_runs(short)["totalCount"] = 2
        same_check = copy.deepcopy(whole)
        twice(same_check, check_runs(same_check)["nodes"])
        check_runs(same_check)["totalCount"] = 2
        nameless = copy.deepcopy(whole)
        check_runs(nameless)["nodes"][0]["id"] = ""
        for name, answers, says in (("no cursor", [endless], "pagination"), ("the same cursor again", [more, more], "pagination"),
                                    ("errors beside data", [failed], "query failed"), ("one suite twice", [same_suite], "duplicate suite"),
                                    ("fewer checks than counted", [short], "incomplete current suite"), ("one check twice", [same_check], "artifact identity"),
                                    ("a check without identity", [nameless], "artifact identity")):
            with self.subTest(name), self.assertRaisesRegex(ValueError, says):
                read(*answers)

    def test_a_program_that_cannot_decide_says_why_and_the_default_clone_is_this_one(self):
        with patch.dict(os.environ):
            os.environ.pop("CHECK_ROOT", None)
            self.assertEqual(self.impl.clone(), str(ROOT))
        for script in ("echo because >&2; exit 6", "echo because; exit 6"):
            with patch.dict(os.environ, TOOL="/bin/sh"), self.assertRaisesRegex(RuntimeError, "because"):
                self.impl.tool("TOOL", ["-c", script])

    def test_the_rounds_of_the_workflow(self):
        text = WORKFLOW.read_text()
        self.assertEqual(text.count("concurrency:"), 1)
        self.assertIn("\nconcurrency:\n  group: evidence-automerge-main\n  cancel-in-progress: false\n", text)
        self.assertIn("\non:\n  push:\n    branches: [main]\n  schedule:\n    - cron: '7,22,37,52 * * * *'\n  workflow_dispatch:\n\n", text)
        merge = text.split("      - name: Merge the reviewed pull request\n", 1)[1]
        env = merge.split("        env:\n", 1)[1].split("        run: |\n", 1)[0]
        self.assertEqual(sorted(line.strip() for line in env.splitlines()), [
            "ASSAY_BLESS_LOGIN: ${{ vars.ASSAY_BLESS_LOGIN }}", "ASSAY_TRUSTED_BOT_SLUGS: ${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}", "CATEGORY: ${{ matrix.category }}", "DESKTRAIN_TOKEN: ${{ github.token }}",
            "GH_TOKEN: ${{ steps.app-token.outputs.token }}", "MERGING_APP: ${{ steps.app-token.outputs.app-slug }}", "ORDERS_TOKEN: ${{ github.token }}", "PR: ${{ matrix.number }}",
            "PR_NODE_ID: ${{ matrix.node_id }}", "REPO: ${{ github.repository }}"])
        for part in text.split("      - name: ")[1:]:
            if part.startswith("Merge the reviewed pull request\n"):
                self.assertIn("\n        if: steps.app-token.outputs.token != ''\n", part)
        # Every action is pinned to a commit, and the checkout leaves no credential behind.
        used = re.findall(r"^ +(?:- )?uses: (\S+)", text, re.M)
        self.assertEqual(len(used), 3)
        for action in used:
            self.assertRegex(action, r"@[0-9a-f]{40}$")
        self.assertEqual(re.findall(r"persist-credentials: (\w+)", text), ["false"] * 2)
        self.assertEqual(re.findall(r"^          ref: (.+)$", text, re.M), ["${{ github.sha }}"] * 2)

    def test_the_programs_are_built_and_handed_on(self):
        text = WORKFLOW.read_text()
        self.assertIn("          fetch-depth: 0\n", text)
        for name, folder, want in (("Build the comparison with the signed release", "cmd/desktrain", "DESKTRAIN={}/desktrain\n"),
                                   ("Build the reader of the orders, once main has it", "internal/orders/check", "ORDERS_CHECK={}/orders-check\n"),
                                   ("Build the reader of the orders, once main has it", None, "")):
            with self.subTest(name=name, folder=folder), tempfile.TemporaryDirectory() as directory:
                tmp = Path(directory)
                (tmp / "tools/desk" / (folder or "")).mkdir(parents=True)
                (tmp / "go").write_text("#!/bin/sh\necho \"$*\" >> " + str(tmp / "log") + "\n")
                (tmp / "go").chmod(0o700)
                env = dict(os.environ, PATH=str(tmp) + os.pathsep + os.environ["PATH"], RUNNER_TEMP=str(tmp), GITHUB_ENV=str(tmp / "env"))
                result = subprocess.run(["bash", "-e", "-c", step(name)], env=env, cwd=tmp, text=True, capture_output=True, timeout=10)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual((tmp / "env").read_text() if (tmp / "env").exists() else "", want.format(tmp))
                self.assertEqual((tmp / "log").exists(), folder is not None)

    def test_only_the_release_app_merges(self):
        for slug in ("assay-board-writer", "assay-verifier-app", ""):
            with self.subTest(slug=slug), patch.dict(os.environ, MERGING_APP=slug):
                self.held(1, "another App than ASSAY_TRUSTED_BOT_SLUGS gives the role release")
                self.assertEqual(self.calls, [])
        with patch.dict(os.environ):
            del os.environ["MERGING_APP"]
            self.held(1, "another App")

    def test_whose_apps_are_missing_or_shared_is_said_and_nothing_merges(self):
        for role in ("verifier", "reviewer", "release"):
            other = {"verifier": "board-writer", "reviewer": "verifier", "release": "reviewer"}[role]
            theirs = dict(entry.split("=") for entry in roster().split(","))[other]
            slug, number = theirs.split(":")
            missing, shared = "names no App for the role " + role + ";", "another role too"
            for apps, says in ((roster(**{role: ""}), missing), ("", role), ("nonsense", role), 
                               (roster(**{role: ""}) + ",x-app:9", missing),
                               (roster() + "," + role + "=x-app:9", "names more than one App for the role " + role + ";"),
                               (roster() + "," + role.upper() + "=x-app:9", "names more than one App for the role " + role + ";"),
                               # The same App a second time, without a role and with it.
                               (roster() + ",assay-" + role + "-app:" + str(app(role)["id"]), shared),
                               (roster() + "," + role + "=assay-" + role + "-app:" + str(app(role)["id"]), "names more than one App for the role " + role + ";"),
                               (roster(**{role: theirs}), shared), (roster(**{role: slug + ":9"}), shared),
                               (roster(**{role: "x-app:" + number}), shared), (roster(worker="assay-" + role + "-app:9"), shared),
                               *((roster(**{role: value}), "does not give the App of the role " + role) for value in ("x-app", "gitlab:x:9", "x_app:9")),
                               *((roster() + "," + second, "holds an entry that is not") for second in ("@assay-" + role + "-app", "worker=x-app:0" + str(app(role)["id"])))):
                with self.subTest(role=role, apps=apps), patch.dict(os.environ, ASSAY_TRUSTED_BOT_SLUGS=apps):
                    self.held(1, says)
                    self.assertEqual(self.calls, [], "it asked GitHub before it knew whose the Apps are")
        with patch.dict(os.environ):
            del os.environ["ASSAY_TRUSTED_BOT_SLUGS"]
            self.held(1, "release, reviewer, verifier")

    def test_the_spellings_of_a_roster(self):
        """The same table goes through the desks' reader too: tools/desk/internal/deskkit/mergelaneroles_test.go."""
        for case in json.loads((ROOT / "tools/evidence-automerge/testdata/rosters.json").read_text()):
            with self.subTest(**case), patch.dict(os.environ, ASSAY_TRUSTED_BOT_SLUGS=case["roster"]):
                if case["says"]:
                    self.assertRaisesRegex(ValueError, re.escape(case["says"]), self.impl.lane_apps, "evidence")
                else:
                    self.assertEqual(self.impl.lane_apps("evidence"), {
                        "verifier": {"login": "v-app[bot]", "id": 11}, "reviewer": {"login": "r-app[bot]", "id": 12}, "release": {"login": "m-app[bot]", "id": 13}})

    def test_a_workflow_without_the_lane_stays_green_and_one_that_wants_it_does_not(self):
        settings = ("CATEGORY", "ASSAY_TRUSTED_BOT_SLUGS", "MERGING_APP")
        with patch.dict(os.environ):
            for name in settings:
                os.environ.pop(name, None)
            self.held(0)
            self.assertEqual(self.log, "clean merge held: no lane is set up in this workflow, so it merges nothing\n")
            self.assertEqual(self.calls, [])
            # An unset variable reaches a job as an empty value.
            for name, value in ((settings[0], "evidence"), (settings[0], ""), (settings[1], ""), (settings[2], ""), (settings[2], "assay-release-app")):
                with self.subTest(name=name, value=value), patch.dict(os.environ, {name: value}):
                    self.held(1, "unknown category" if (name, value) == ("CATEGORY", "") else "names no App for the role release, reviewer, verifier")

    def test_the_live_workflow_ends_green_and_merges_nothing(self):
        """The step of the live workflow with its own settings; the stub of gh fails on any call."""
        text = (ROOT / ".github/workflows/evidence-automerge.yml").read_text()
        if "secrets.RELEASE_APP_PRIVATE_KEY" in text:
            self.skipTest("the staged lane is live")
        with tempfile.TemporaryDirectory() as directory, patch.dict(globals(), WORKFLOW=ROOT / ".github/workflows/evidence-automerge.yml"):
            name = "Complete clean Evidence merge"
            keys = re.findall(r"^          (\w+): ", text.split("- name: " + name + "\n")[1].split("        run: |\n")[0], re.M)
            self.assertEqual(sorted(keys), ["GH_TOKEN", "PR", "PR_NODE_ID", "REPO"])
            Path(directory, "gh").write_text("#!/bin/sh\nexit 1\n")
            Path(directory, "gh").chmod(0o700)
            env = {k: v for k, v in os.environ.items() if k not in ("CATEGORY", "ASSAY_TRUSTED_BOT_SLUGS", "MERGING_APP")}
            env.update(dict.fromkeys(keys, "1"), REPO="example/project", PATH=directory + os.pathsep + os.environ["PATH"])
            result = subprocess.run(["bash", "-e", "-c", step(name)], env=env, cwd=ROOT, text=True, capture_output=True, timeout=10)
            self.assertEqual((result.returncode, result.stdout.count("\n")), (0, 1), result.stdout + result.stderr)
            self.assertIn("no lane is set up", result.stdout)

    def test_a_complete_roster_changes_nothing_here(self):
        self.assertEqual({role: a["login"] for role, a in self.impl.lane_apps("evidence").items()},
                         {role: "assay-" + role + "-app[bot]" for role in ("verifier", "reviewer", "release")})
        # Version pull requests are the release App's own; the verifier has no part in them.
        with patch.dict(os.environ, ASSAY_TRUSTED_BOT_SLUGS=roster(verifier="")):
            self.assertEqual(self.run_kind("versions"), 0)
        self.assertEqual(len(self.writes()), 1)

    def test_other_operators_apps(self):
        theirs = {role: app(role, "acme-") for role in ("verifier", "reviewer", "release")}
        with patch.dict(os.environ, ASSAY_TRUSTED_BOT_SLUGS=roster("acme-"), MERGING_APP="acme-release-app"):
            self.held(0, "candidate state changed")
            self.metadata["user"] = theirs["verifier"]
            self.held(0, "review lanes")
            for review in self.reviews[0]:
                review["user"] = theirs["reviewer"]
            self.rules[1][0]["parameters"]["required_status_checks"] = [{"context": "test"}]
            self.view["statusCheckRollup"].pop(0)
            self.assertEqual(self.run_merge(), 0)
            self.assertEqual(len(self.writes()), 1)

    def test_the_verdicts_are_the_reviewers_own(self):
        for lane in (0, 1):
            for user in (app("verifier"), app("release"), app("reviewer", id=15), app("reviewer", login="x-app[bot]"), app("reviewer", type="User")):
                with self.subTest(lane=lane, user=user):
                    self.setUp()
                    self.reviews[0][lane]["user"] = user
                    self.held(says="review lanes")

    def test_a_review_with_an_unreadable_author_holds_the_merge(self):
        later = "2026-10-12T01:00:00Z"
        for user in ("no key", "assay-reviewer-app[bot]", {}, *(app("reviewer", **{key: None}) for key in ("login", "id", "type")), app("reviewer", id="12")):
            for text, state in (("Verdict: request-changes", "CHANGES_REQUESTED"), ("Security-Review: fail", "CHANGES_REQUESTED"), ("Security-Review: fail", "COMMENTED"),
                                ("Undeclared-desk-decision: one", "COMMENTED"), ("Looks fine", "COMMENTED")):
                with self.subTest(user=user, text=text, state=state):
                    self.setUp()
                    self.reviews[0].append(dict(self.review(text, state, later), user=user))
                    if user == "no key":
                        del self.reviews[0][-1]["user"]
                    self.held(1, "a review does not say who wrote it")

    def test_the_review_of_a_deleted_account_does_not_count(self):
        for text, state in (("Verdict: request-changes", "CHANGES_REQUESTED"), ("Security-Review: fail", "COMMENTED"), ("Undeclared-desk-decision: one", "COMMENTED")):
            with self.subTest(text=text):
                self.setUp()
                self.reviews[0].append(dict(self.review(text, state, "2026-10-12T01:00:00Z"), user=None))
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(len(self.writes()), 1)
        for lane in (0, 1):
            with self.subTest(lane=lane):
                self.setUp()
                self.reviews[0][lane]["user"] = None
                self.held(says="review lanes")

    def test_main_has_to_ask_for_an_approval_and_for_a_check(self):
        approval, checks = self.rules
        for name, rules, says in (("nothing", [[]], "requires an approval"), ("no approval", [checks], "requires an approval"),
                                  ("an approval of nobody", [[{"type": "pull_request", "parameters": {"required_approving_review_count": 0}}], checks], "requires an approval"),
                                  ("no check", [approval], "requires no check"),
                                  ("an empty list of checks", [approval, [{"type": "required_status_checks", "parameters": {"required_status_checks": []}}]], "requires no check")):
            # What a workflow names in place of main's own checks counts for version pull requests alone.
            for named in ("", "test"):
                with self.subTest(name=name, named=named), patch.dict(os.environ, REQUIRED_CHECKS=named):
                    self.rules = rules
                    self.held(1, says)

    def test_leak_sweep_is_asked_for_where_main_requires_it(self):
        self.view["statusCheckRollup"].pop(0)
        self.held(says="checks are incomplete")
        self.rules[1][0]["parameters"]["required_status_checks"].pop(0)
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)

    def test_clean_merge_wiring(self):
        text = WORKFLOW.read_text()
        top, enable = text.split("\n  enable:\n", 1)
        self.assertIn("  push:\n    branches: [main]\n", top)
        for event in ("pull_request", "workflow_run", "pull_request_target", "pull_request_review"):
            self.assertNotIn("\n  " + event + ":", top)
        self.assertIn("      max-parallel: 1\n", enable)
        self.assertIn("          ENABLED: ${{ vars.AUTOMERGE_CATEGORIES }}\n", top)
        # The workflow's own token only reads; the App's is minted here, narrowed, after the guards.
        self.assertIn("    permissions:\n      contents: read\n      issues: read\n      pull-requests: read\n      statuses: read\n", enable)
        self.assertNotIn("BOARD_APP", text)
        self.assertNotIn("enablePullRequestAutoMerge", text)
        self.assertEqual(re.findall(r"^ +(permission-[\w-]+: \w+)$", enable, re.M),
                         ["permission-contents: write", "permission-pull-requests: read", "permission-checks: read",
                          "permission-statuses: read", "permission-actions: read", "permission-actions-variables: read"])
        mint = enable.split("      - name: Mint the merging App's token\n", 1)[1]
        self.assertIn("if: matrix.category == 'versions' || steps.guard.outputs.eligible == 'true'", mint)
        merge = mint.split("      - name: Merge the reviewed pull request\n", 1)[1]
        self.assertIn("          GH_TOKEN: ${{ steps.app-token.outputs.token }}\n", merge)
        self.assertIn("merge_clean.run()", merge)

    def test_real_merge_step_uses_the_app_token_and_the_head(self):
        for head_changed in (False, True):
            with self.subTest(head_changed=head_changed), tempfile.TemporaryDirectory() as directory:
                tmp = Path(directory)
                fixture = {"metadata": self.metadata, "view": self.view, "files": self.files,
                           "reviews": self.reviews, "checks": self.check_response(), "rules": self.rules, "head_changed": head_changed}
                (tmp / "fixture").write_text(json.dumps(fixture))
                (tmp / "step").write_text(step("Merge the reviewed pull request"))
                (tmp / "gh").write_text(r'''#!/usr/bin/env python3
import json, os, sys
from pathlib import Path
assert os.environ["GH_TOKEN"] == "app-token", "another token reached the merge"
data = json.loads(Path(os.environ["MERGE_FIXTURE"]).read_text())
args = sys.argv[1:]
if args[:2] == ["api", "--method"]:
    body = json.load(sys.stdin)
    assert args == ["api", "--method", "PUT", "repos/example/project/pulls/1/merge", "--input", "-"]
    assert body == {"sha": data["metadata"]["head"]["sha"], "merge_method": "merge"}
    Path(os.environ["MERGE_ATTEMPT"]).write_text(json.dumps(body))
    if data["head_changed"]:
        print("head changed: merge rejected", file=sys.stderr)
        raise SystemExit(1)
    print(json.dumps({"merged": True, "sha": "c" * 40}))
elif args == ["api", "repos/example/project/actions/variables/AUTOMERGE_CATEGORIES"]:
    print(json.dumps({"value": "evidence"}))
elif args[-1].endswith("/rules/branches/main?per_page=100"):
    print(json.dumps(data["rules"]))
elif args == ["api", "repos/example/project/git/trees/" + "a" * 40 + ":docs/streams/example/records/01"]:
    print(json.dumps({"truncated": False, "tree": [{"path": data["files"][0][0]["filename"].rpartition("/")[2], "mode": "100644"}]}))
elif args[-1].endswith("/contents/docs?ref=main"):
    print(json.dumps([{"name": "streams"}]))
elif args[-1].endswith("/commits/" + "c" * 40):
    print(json.dumps({"parents": [{"sha": "d" * 40}, {"sha": data["metadata"]["head"]["sha"]}]}))
elif args[:2] == ["pr", "view"]:
    print(json.dumps(data["view"]))
elif args[-1].endswith("/files?per_page=100"):
    print(json.dumps(data["files"]))
elif args[:2] == ["api", "graphql"]:
    print(json.dumps(data["checks"]))
elif args[-1].endswith("/reviews?per_page=100"):
    print(json.dumps(data["reviews"]))
elif args == ["api", "repos/example/project/pulls/1"]:
    print(json.dumps(data["metadata"]))
else:
    raise SystemExit("unexpected API call")
''')
                (tmp / "gh").chmod(0o700)
                env = dict(os.environ, PATH=str(tmp) + os.pathsep + os.environ["PATH"],
                           GH_TOKEN="app-token", CATEGORY="evidence", REPO="example/project", PR="1", PR_NODE_ID="PR_example",
                           MERGE_FIXTURE=str(tmp / "fixture"), MERGE_ATTEMPT=str(tmp / "attempt"))
                result = subprocess.run(["bash", "-e", str(tmp / "step")], env=env, cwd=ROOT,
                                        text=True, capture_output=True, timeout=10)
                self.assertEqual(result.returncode, 1 if head_changed else 0, result.stdout + result.stderr)
                self.assertEqual(json.loads((tmp / "attempt").read_text())["sha"], self.head)


class OtherRepositoriesTests(unittest.TestCase):
    """The workflow that other operators copy."""
    FILE = ROOT / "tools/evidence-automerge/workflow-for-your-repository.yml"
    PAGE = ROOT / "docs/what-merges-without-you.md"

    def test_it_is_the_staged_lane_without_what_only_this_project_has(self):
        text, staged = self.FILE.read_text(), WORKFLOW.read_text()
        for same in (r"(?s)\non:\n.*?\n\n", r"(?s)\nconcurrency:\n.*?\n\n", r"(?s)\npermissions:\n.*?\n\n", r"(?m)^ +permission-[\w-]+: \w+$",
                     r"\n    environment: .*", r"\n    runs-on: .*", r"\n      max-parallel: .*", r"\w+-?\w+: \$\{\{ secrets\.\w+ \}\}"):
            self.assertEqual(re.findall(same, text), re.findall(same, staged), same)
            self.assertTrue(re.findall(same, text), same)
        # The jobs' own token only reads: the top of the file for the first job, and this for the merging one.
        self.assertEqual(re.findall(r"\n    permissions:\n((?:      .*\n)+)", text), ["      contents: read\n"])
        self.assertEqual(set(re.findall(r"uses: (\S+)", text)), set(re.findall(r"uses: (\S+)", staged)))
        for job in ("discover", "merge"):
            self.assertIn("\n  " + job + ":\n", text)
        self.assertEqual(text.count("    if: github.ref == 'refs/heads/main'"), 2)
        find, merge = text.split("\n  merge:\n")
        self.assertNotIn("secrets.", find)
        self.assertIn("          SERVED: evidence\n", find)
        env = merge.split("      - name: Merge the reviewed pull request\n")[1].split("        env:\n")[1].split("        run: |\n")[0]
        whole = staged.split("      - name: Merge the reviewed pull request\n")[1].split("        env:\n")[1].split("        run: |\n")[0]
        def lines(block):
            return {line.strip() for line in block.splitlines()}
        self.assertEqual({line.split(":")[0] for line in lines(whole) - lines(env)}, {"ASSAY_BLESS_LOGIN", "ORDERS_TOKEN", "DESKTRAIN_TOKEN"})
        self.assertEqual(lines(env) - lines(whole), set())

    def test_only_the_merging_job_runs_in_the_environment(self):
        # The set-up asks for the roles in the repository and in the Environment: each job reads its own.
        roles = "          ASSAY_TRUSTED_BOT_SLUGS: ${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}\n"
        for path, merging in ((self.FILE, "merge"), (WORKFLOW, "enable")):
            with self.subTest(path=path.name, job=merging):
                top, jobs = path.read_text().split("\njobs:\n")
                find, merge = jobs.split("\n  " + merging + ":\n")
                self.assertTrue(find.startswith("  discover:\n"))
                self.assertNotRegex(find, r"(?m)^    environment:")
                self.assertEqual(re.findall(r"(?m)^    environment:.*$", merge), ["    environment: release-app"])
                self.assertNotRegex(merge, r"(?m)^  [\w-]+:")
                self.assertEqual((find.count(roles), merge.count(roles)), (1, 1))
                self.assertNotIn("vars.", top)
                self.assertNotIn("ASSAY_BLESS_LOGIN", find)

    def test_the_helper_comes_from_one_fixed_commit(self):
        text = self.FILE.read_text()
        self.assertEqual(re.findall(r"^  HELPER: (.+)$", text, re.M), ["PUT-THE-COMMIT-HERE"])
        self.assertEqual(re.findall(r"^          (repository|ref|path|persist-credentials): (.+)$", text, re.M),
                         [("repository", "medici-finance/assay"), ("ref", "${{ env.HELPER }}"), ("path", "assay"), ("persist-credentials", "false")] * 2)
        name = "      - name: Check that it is that commit, and of a published release\n        env:\n          GH_TOKEN: ${{ github.token }}\n"
        self.assertEqual(text.count(name), 2)
        parts = text.split("      - name: Fetch the helper\n")[1:]
        for part in parts:
            self.assertRegex(part, r"^.*\n(?:          .*\n|        with:\n)+\n" + re.escape(name))
        checks = [textwrap.dedent(part.split(name + "        run: |\n")[1].split("\n\n")[0]) for part in parts]
        with tempfile.TemporaryDirectory() as directory:
            def git(*args):
                return subprocess.run(["git", "-C", directory + "/assay", "-c", "user.name=t", "-c", "user.email=t@example.com", *args],
                                      check=True, text=True, capture_output=True).stdout.strip()
            os.mkdir(directory + "/assay")
            git("init", "-q", "-b", "main")
            heads = {}
            for tag in (["v1.0.0"], ["-a", "-m", "two", "v2.0.0"], ["other"], ["v3.0.0"], ["v4.0.0"], ["v5.0.0-rc.1"], ["v6.0.0"], ["v1.0.0#6"], ["v7.0.0"], None):
                git("commit", "-q", "--allow-empty", "-m", "one")
                if tag:
                    git("tag", *tag)
                heads[tag and tag[-1]] = git("rev-parse", "HEAD")
            tag_object = git("rev-parse", "v2.0.0")
            git("tag", "v0.9.0", "v7.0.0")
            git("commit", "-q", "--allow-empty", "-m", "a branch")
            heads["branch"] = git("rev-parse", "HEAD")
            for branch in ("x/refs/tags/v2.0.0", "v1.0.0", "refs/tags/v1.0.0"):
                git("branch", branch)
            # GitHub's releases: v3.0.0 and v0.9.0 have none, and v6.0.0 can't be read.
            release = {"draft": False, "prerelease": False}
            releases = {"v1.0.0": release, "v2.0.0": release, "v4.0.0": dict(release, draft=True), "v5.0.0-rc.1": dict(release, prerelease=True),
                        "v6.0.0": None, "v7.0.0": release, "other": release}
            answers = {"releases/tags/" + tag: value for tag, value in releases.items()}
            answers.update({"commits/refs/tags/" + tag: {"sha": sha} for tag, sha in heads.items() if tag})
            Path(directory, "releases").write_text(json.dumps({"repos/medici-finance/assay/" + path: value for path, value in answers.items()}))
            Path(directory, "gh").write_text("""#!/bin/bash
[ "$1" = api ] && [ "$3" = --jq ] || exit 9
found="$(jq -ec --arg path "${2%%#*}" '.[$path] // empty' "$(dirname "$0")/releases")" || { echo '{"message": "Not Found"}'; echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
jq -r "$4" <<<"$found"
""")
            os.chmod(directory + "/gh", 0o700)
            # The copy itself stands in for the public repository.
            there = dict(os.environ, PATH=directory + os.pathsep + os.environ["PATH"], GIT_CONFIG_COUNT="1", GIT_CONFIG_KEY_0="url." + directory + "/assay.insteadOf",
                         GIT_CONFIG_VALUE_0="https://github.com/medici-finance/assay")
            light, annotated, head = heads["v1.0.0"], heads["v2.0.0"], heads[None]
            for check in checks:
                for at, helper, says in ((light, light, ""), (annotated, annotated, ""), (head, head, "published release"),
                                         (heads["other"], heads["other"], "published release"),
                                         # A tag without a release, a draft, a prerelease, a read that fails, a tag whose name ends the path early, a branch.
                                         *((heads[which], heads[which], "published release") for which in
                                           ("v3.0.0", "v4.0.0", "v5.0.0-rc.1", "v6.0.0", "v1.0.0#6", "branch")),
                                         # Two tags, and only one of them has a release.
                                         (heads["v7.0.0"], heads["v7.0.0"], ""), (light, light[:12], "full commit"),
                                         (light, "v1.0.0", "full commit"), (light, "main", "full commit"), (annotated, tag_object, "full commit"),
                                         (light, annotated, "full commit"), (light, "PUT-THE-COMMIT-HERE", "full commit"), (light, "", "full commit")):
                    with self.subTest(helper=helper, says=says):
                        git("checkout", "-q", at)
                        result = subprocess.run(["bash", "-e", "-c", check], env=dict(there, HELPER=helper), cwd=directory, text=True, capture_output=True, timeout=10)
                        self.assertEqual(result.returncode, 1 if says else 0, result.stdout + result.stderr)
                        self.assertIn(says, result.stdout)
                # When the tags can't be read, no commit is one of a release.
                git("checkout", "-q", light)
                gone = dict(there, HELPER=light, GIT_CONFIG_KEY_0="url." + directory + "/gone.insteadOf")
                self.assertEqual(subprocess.run(["bash", "-e", "-c", check], env=gone, cwd=directory, capture_output=True, timeout=10).returncode, 1)
            # The command of the page shows the state of the release, and no commit without a release.
            shown = re.search(r"`(gh api \S+/releases/tags/vX\.Y\.Z .+)`\.\n", self.PAGE.read_text()).group(1)
            for tag, says in (("v1.0.0", "draft false, prerelease false\n" + light), ("v4.0.0", "draft true"), ("v5.0.0-rc.1", "prerelease true"), ("v3.0.0", None)):
                result = subprocess.run(["bash", "-c", shown.replace("vX.Y.Z", tag)], env=there, text=True, capture_output=True, timeout=10)
                self.assertEqual(result.returncode, 0 if says else 1, tag)
                self.assertIn(says or "Not Found", result.stdout)
                self.assertEqual(heads[tag] in result.stdout, says is not None, tag)

    def test_it_looks_for_evidence_alone(self):
        with patch.dict(globals(), WORKFLOW=self.FILE), tempfile.TemporaryDirectory() as directory:
            script = step("Find ready pull requests")
            os.symlink(ROOT, directory + "/assay")
            stub = Path(directory, "gh")
            stub.write_text(STUB)
            stub.chmod(0o700)
            Path(directory, "fixture").write_text(json.dumps({"pages": [[pr(user=app(prefix="acme-")), pr(number=2, user=app("release", "acme-"))]]}))
            env = dict(os.environ, PATH=directory + os.pathsep + os.environ["PATH"], API_FIXTURE=directory + "/fixture", API_LOG=directory + "/log",
                       REPO="example/project", ENABLED="evidence,versions", SERVED="evidence", ASSAY_TRUSTED_BOT_SLUGS=roster("acme-"),
                       GITHUB_OUTPUT=directory + "/output", GITHUB_STEP_SUMMARY=directory + "/summary")
            result = subprocess.run(["bash", "-e", "-c", script], env=env, cwd=directory, text=True, capture_output=True, timeout=10)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertEqual(re.findall(r'"number":(\d+)', Path(directory, "output").read_text()), ["1"])

    def test_the_page_shows_which_roles_are_missing(self):
        """The command of the page, run with jq over what GitHub would answer."""
        asked = re.search(r"--jq '(\.value as [^']+)'", self.PAGE.read_text()).group(1)
        def shown(value):
            result = subprocess.run(["jq", "-r", asked], input=json.dumps({"value": value}), text=True, capture_output=True, timeout=10)
            self.assertEqual(result.returncode, 0, result.stderr)
            return result.stdout.splitlines()
        self.assertEqual(shown(roster()), ["verifier: there", "reviewer: there", "release: there"])
        self.assertEqual(shown("board-writer=x:1; Reviewer=y:2\nx-release=z:3"), ["verifier: MISSING", "reviewer: there", "release: MISSING"])
        self.assertEqual(shown(""), ["verifier: MISSING", "reviewer: MISSING", "release: MISSING"])


if __name__ == "__main__":
    unittest.main()
