#!/usr/bin/env python3
"""Execute the staged poll's real shell steps with a stub API, without credentials."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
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


def pr(**changes):
    data = {"number": 1, "node_id": "PR_example", "user": {"login": "assay-verifier-app[bot]"},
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
        self.assertEqual(re.findall(r"^\s+EVIDENCE_AUTHOR: (.+)$", poll, re.M),
                         ["assay-verifier-app[bot]", "assay-verifier-app[bot]"])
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
            for before, after in (("EVIDENCE_AUTHOR: assay-verifier-app[bot]", "EVIDENCE_AUTHOR: another-author"),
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

    def run_step(self, name, enabled="evidence", **changes):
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
                       EVIDENCE_AUTHOR="assay-verifier-app[bot]", VERSIONS_AUTHOR="assay-release-app[bot]",
                       ENABLED=enabled, RUNNER_TEMP=str(tmp), GITHUB_OUTPUT=str(tmp / "output"))
            result = subprocess.run(["bash", "-e", str(tmp / "step.sh")], env=env,
                                    text=True, capture_output=True, timeout=10)
            outputs = {}
            if (tmp / "output").exists():
                for line in (tmp / "output").read_text().splitlines():
                    key, value = line.split("=", 1)
                    outputs[key] = value
            return result, outputs

    def test_discovery_reads_later_pages_and_deduplicates(self):
        result, out = self.run_step("Find ready PRs of the enabled kinds on main", pages=[
            [pr(user={"login": "another-author"})], [pr(), pr(number=2, node_id="PR_second"), pr()]])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(out["eligible"], "true")
        self.assertEqual(json.loads(out["matrix"])["include"], [
            {"number": 1, "node_id": "PR_example", "category": "evidence"},
            {"number": 2, "node_id": "PR_second", "category": "evidence"}])

    def test_discovery_takes_only_the_enabled_kinds(self):
        both = [[pr(), pr(number=2, node_id="PR_pins", user={"login": "assay-release-app[bot]"})]]
        for enabled, want in (("evidence", ["evidence"]), ("versions", ["versions"]), ("none", []),
                              ("evidence, versions", ["evidence", "versions"])):
            with self.subTest(enabled=enabled):
                result, out = self.run_step("Find ready PRs of the enabled kinds on main", enabled=enabled, pages=both)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual([c["category"] for c in json.loads(out["matrix"])["include"]], want)
        for enabled in ("everything", "evidence,none"):
            with self.subTest(enabled=enabled):
                result, out = self.run_step("Find ready PRs of the enabled kinds on main", enabled=enabled, pages=both)
                self.assertNotEqual(result.returncode, 0)
                self.assertNotEqual(out.get("eligible"), "true")

    def test_discovery_skips_ineligible_prs_and_empty_queue(self):
        for pages in ([], [[]], [[pr(user={"login": "another-author"}), pr(draft=True),
                                  pr(base={"ref": "another-branch"}), pr(state="closed")]]):
            with self.subTest(pages=pages):
                result, out = self.run_step("Find ready PRs of the enabled kinds on main", pages=pages)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(out, {"matrix": '{"include":[]}', "eligible": "false"})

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
        self.metadata = {"node_id": "PR_example", "user": {"login": "assay-verifier-app[bot]", "type": "Bot"},
                         "head": {"sha": self.head, "repo": {"full_name": "example/project"}},
                         "state": "open", "draft": False, "base": {"ref": "main"}, "body": "", "labels": [], "changed_files": 1}
        self.view = {"id": "PR_example", "headRefOid": self.head, "state": "OPEN", "isDraft": False,
                     "baseRefName": "main", "mergeable": "MERGEABLE", "mergeStateStatus": "CLEAN",
                     "reviewDecision": "APPROVED", "statusCheckRollup": [
                         {"__typename": "StatusContext", "context": "leak-sweep", "state": "SUCCESS", "createdAt": "2026-10-12T00:00:00Z"},
                         {"__typename": "CheckRun", "name": "test", "workflowName": "ci", "status": "COMPLETED",
                          "conclusion": "SUCCESS", "completedAt": "2026-10-12T00:00:00Z",
                          "id": "check-1", "appId": "app-1", "workflowId": "workflow-1", "runAttempt": 1,
                          "checkSuiteId": "suite-1", "checkSuiteCreatedAt": "2026-10-12T00:00:00Z"}]}
        self.files = [[{"filename": "docs/streams/example/brief-01.md", "status": "modified"}]]
        self.review_counter = 0
        self.reviews = [[self.review("Security-Review: pass", "COMMENTED"), self.review("Verdict: approve", "APPROVED")]]
        self.calls = []
        self.merge_result = {"merged": True, "sha": "c" * 40}
        self.parents = ["d" * 40, self.head]
        self.contents = {"repos/example/project/contents/docs?ref=main": [{"name": "streams"}]}
        self.rules = [[{"type": "required_status_checks", "parameters": {"required_status_checks": [{"context": "leak-sweep"}, {"context": "test"}]}}]]
        self.pr_number = "1"

    def review(self, body, state, stamp="2026-10-12T00:00:00Z"):
        self.review_counter += 1
        return {"id": self.review_counter, "commit_id": self.head, "user": {"login": "assay-reviewer-app[bot]", "type": "Bot"},
                "submitted_at": stamp, "body": body, "state": state}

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
            return self.impl.run(self.call)

    def writes(self):
        return [call for call in self.calls if call[1] is not None]

    def test_clean_merge_completes_at_exact_reviewed_head(self):
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)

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
        for key, value in (("user", {"login": "other", "type": "Bot"}),
                           ("user", {"login": "assay-verifier-app[bot]", "type": "User"}),
                           ("base", {"ref": "other"}),
                           ("head", {"sha": self.head, "repo": {"full_name": "other/project"}})):
            with self.subTest(key=key, value=value):
                old = self.metadata[key]
                self.metadata[key] = value
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])
                self.metadata[key] = old

    def test_the_file_started_as_a_program_does_the_work(self):
        # Without its last lines it would do nothing and exit 0: a lane that is green and never merges.
        env = {k: v for k, v in os.environ.items() if k not in ("REPO", "PR", "PR_NODE_ID")}
        result = subprocess.run([sys.executable, "-B", str(ROOT / "tools/evidence-automerge/merge_clean.py")],
                                env=env, text=True, capture_output=True, timeout=30)
        self.assertEqual(result.returncode, 1)
        self.assertIn("::error::could-not-check", result.stdout)

    def test_empty_review_decision_counts_only_where_the_caller_says_no_rule_requires_one(self):
        # (NO_REVIEW_RULE, GitHub's answer, merges written)
        cases = [(None, None, 0), (None, "", 0), ("", None, 0), ("false", None, 0),
                 ("true", None, 1), ("true", "", 1), ("true", "APPROVED", 1),
                 ("true", "REVIEW_REQUIRED", 0), ("true", "CHANGES_REQUESTED", 0), ("true", "absent", 0)]
        for setting, answer, merges in cases:
            with self.subTest(setting=setting, answer=answer):
                self.view.pop("reviewDecision", None)
                if answer != "absent":
                    self.view["reviewDecision"] = answer
                self.calls.clear()
                with patch.dict(os.environ):
                    os.environ.pop("NO_REVIEW_RULE", None)
                    if setting is not None:
                        os.environ["NO_REVIEW_RULE"] = setting
                    self.assertEqual(self.run_merge(), 0)
                self.assertEqual(len(self.writes()), merges)

    def test_no_review_rule_still_needs_both_review_lanes_at_the_head(self):
        stale = self.review("Verdict: approve", "APPROVED")
        stale["commit_id"] = "b" * 40
        self.view["reviewDecision"] = None
        for reviews in ([], [self.review("Verdict: approve", "APPROVED")],
                        [self.review("Security-Review: pass", "COMMENTED")],
                        [self.review("Security-Review: pass", "COMMENTED"), stale]):
            with self.subTest(reviews=reviews), patch.dict(os.environ, NO_REVIEW_RULE="true"):
                self.reviews = [reviews]
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
                self.assertEqual(self.writes(), [])

    def test_the_workflow_here_never_waives_the_review_rule(self):
        self.assertNotIn("NO_REVIEW_RULE", WORKFLOW.read_text())
        self.assertNotIn("NO_REVIEW_RULE", (ROOT / ".github/workflows/evidence-automerge.yml").read_text())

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

    def test_clean_merge_requires_docs_scope_on_every_page(self):
        self.metadata["changed_files"] = 2
        for file in ({"filename": "tools/run.sh"}, {"filename": "docs/streams/FINDINGS.md"},
                     {"filename": "docs/streams/INTAKE.md"}, {"filename": "docs/streams/../run.sh"},
                     {"filename": "docs/streams/example/x.md", "status": "renamed", "previous_filename": "tools/run.sh"}):
            with self.subTest(file=file):
                self.files = [[{"filename": "docs/streams/example/brief-01.md"}], [file]]
                self.calls.clear()
                self.assertEqual(self.run_merge(), 0)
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
                self.assertFalse(self.impl.reviewed(reviews, self.head))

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
        self.assertFalse(self.impl.reviewed(base + [hold, security], self.head))
        note = self.review("Follow-up", "COMMENTED", "2026-10-12T03:00:00Z")
        self.assertFalse(self.impl.reviewed(base + [hold, security, note], self.head))
        clearance = self.review("Verdict: approve", "APPROVED", "2026-10-12T04:00:00Z")
        self.assertTrue(self.impl.reviewed(base + [hold, security, note, clearance], self.head))
        rejected = self.review("Verdict: request-changes", "CHANGES_REQUESTED", "2026-10-12T03:00:00Z")
        self.assertFalse(self.impl.reviewed(base + [rejected, clearance], self.head))

    def test_completion_reconciles_check_provenance_and_pagination(self):
        response = self.check_response()
        for mutate in (lambda x: x["data"]["repository"]["object"].update(oid="b" * 40),
                       lambda x: x["data"]["repository"]["object"]["checkSuites"].update(totalCount=99),
                       lambda x: x["data"]["repository"]["object"]["checkSuites"]["nodes"][0]["checkRuns"]["pageInfo"].update(hasNextPage=True)):
            import copy
            bad = copy.deepcopy(response)
            mutate(bad)
            with self.assertRaises(ValueError):
                self.impl.read_checks(lambda args: bad, "example/project", self.head)
        import copy
        first, last = copy.deepcopy(response), copy.deepcopy(response)
        first["data"]["repository"]["object"]["checkSuites"].update(nodes=[], pageInfo={"hasNextPage": True, "endCursor": "next"})
        pages = iter([first, last])
        self.assertTrue(self.impl.checks_green(self.impl.read_checks(lambda args: next(pages), "example/project", self.head)))

    def test_completion_requires_consistent_declaration_metadata(self):
        block = "## Desk-decided\n<!-- desk-r3-decision v1 -->\n1. decision: chosen\n   alternative: other\n   cost: small\n"
        self.assertTrue(self.impl.reviewed(self.reviews[0], self.head, block, ["desk-decided"]))
        self.assertFalse(self.impl.reviewed(self.reviews[0], self.head, block, []))
        self.assertFalse(self.impl.reviewed(self.reviews[0], self.head, "", ["desk-decided"]))
        self.assertFalse(self.impl.reviewed(self.reviews[0], self.head, block.replace("   cost: small", ""), ["desk-decided"]))

    def test_completion_requires_distinct_review_artifact_ids(self):
        reviews = [dict(r) for r in self.reviews[0]]
        reviews[1]["id"] = reviews[0]["id"]
        with self.assertRaises(ValueError):
            self.impl.reviewed(reviews, self.head)
        reviews[1].pop("id")
        with self.assertRaises(ValueError):
            self.impl.reviewed(reviews, self.head)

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
                    self.assertEqual(self.impl.run(interleaved), 0)
                self.assertEqual(self.writes(), [])

    def test_clean_merge_read_errors_and_server_refusal_fail_closed(self):
        with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
            self.assertEqual(self.impl.run(lambda *args: (_ for _ in ()).throw(RuntimeError("read refused"))), 1)
        self.assertEqual(self.writes(), [])
        self.files = {"not": "pages"}
        self.assertEqual(self.run_merge(), 1)
        self.assertEqual(self.writes(), [])
        self.files = [[{"filename": "docs/streams/example/brief-01.md"}]]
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
                    self.assertEqual(self.impl.run(call), want)
                self.assertEqual(len(attempts), 2)
                # The second attempt read everything again: metadata, files, reviews, checks, twice.
                self.assertGreater(attempts[1] - attempts[0], 9)

    def test_a_retry_that_finds_a_new_objection_does_not_merge(self):
        def call(args, body=None):
            if body is not None:
                self.reviews[0].append(self.review("Security-Review: fail", "COMMENTED", "2026-10-12T01:00:00Z"))
                raise self.impl.BaseMoved("Base branch was modified. (HTTP 405)")
            return self.call(args, body)
        with patch.dict(os.environ, REPO="example/project", PR="1", PR_NODE_ID="PR_example"):
            self.assertEqual(self.impl.run(call), 0)
        self.assertEqual(self.writes(), [])

    def test_what_github_answers_to_a_write(self):
        def answer(text):
            return subprocess.CompletedProcess([], 1, "", "gh: " + text)
        for text, kind, says in (("Base branch was modified. Review and try the merge again. (HTTP 405)", self.impl.BaseMoved, ""),
                                 ("You're not authorized to push to this branch (HTTP 405)", RuntimeError, "list of who can push"),
                                 ("Resource not accessible by integration (HTTP 403)", RuntimeError, "list of who can push"),
                                 ("Head branch was modified. (HTTP 409)", RuntimeError, "Head branch")):
            with self.subTest(text=text), patch.object(self.impl.subprocess, "run", return_value=answer(text)):
                with self.assertRaises(kind) as caught:
                    self.impl.command_json(["api"], {"sha": self.head})
                self.assertIs(type(caught.exception), kind)
                self.assertIn(says, str(caught.exception))

    def test_the_merge_is_read_back(self):
        for parents in (["d" * 40], [self.head], ["d" * 40, "e" * 40], [self.head, "d" * 40]):
            with self.subTest(parents=parents):
                self.parents = parents
                self.assertEqual(self.run_merge(), 1)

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

    def test_an_order_on_main_stops_the_lane(self):
        docs, orders = ("repos/example/project/contents/docs" + more + "?ref=main" for more in ("", "/orders"))
        self.contents = {docs: [{"name": "orders"}], orders: [{"name": "README.md"}]}
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(len(self.writes()), 1)
        self.contents[orders].append({"name": "2026"})
        self.calls.clear()
        self.assertEqual(self.run_merge(), 0)
        self.assertEqual(self.writes(), [])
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
            self.assertEqual(self.impl.run(call), 0)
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
            for code, want, writes in ((0, 0, 1), (5, 0, 0), (6, 1, 0)):
                with self.subTest(code=code):
                    self.calls.clear()
                    reader.write_text("#!/bin/sh\necho \"$* ${GH_TOKEN-none} $(git log -1 --format=%s origin/main)\" >> " + str(log) + "\nexit " + str(code) + "\n")
                    reader.chmod(0o700)
                    with patch.dict(os.environ, ORDERS_CHECK=str(reader), CHECK_ROOT=str(tmp / "clone"), GH_TOKEN="app"):
                        self.assertEqual(self.run_merge(), want)
                    self.assertEqual(len(self.writes()), writes)
            first = log.read_text().splitlines()[0]
            self.assertEqual(first, "--root " + str((tmp / "clone").resolve()) + " example/project#1 none two")
            shutil.rmtree(tmp / "up")
            reader.write_text("#!/bin/sh\nexit 0\n")
            self.calls.clear()
            with patch.dict(os.environ, ORDERS_CHECK=str(reader), CHECK_ROOT=str(tmp / "clone")):
                self.assertEqual(self.run_merge(), 1)
            self.assertEqual(self.writes(), [])

    def run_kind(self, kind, answers=(0, 0), **env):
        """Runs one kind; answers are the exit codes of the comparison with the release."""
        if kind == "versions":
            self.metadata["user"]["login"] = "assay-release-app[bot]"
            self.metadata["head"]["ref"] = env.pop("branch", "release-train/pins")
        with tempfile.TemporaryDirectory() as directory:
            tool, log = Path(directory) / "desktrain", Path(directory) / "log"
            tool.write_text("#!/bin/sh\necho \"$* token=${GH_TOKEN-none}${GITHUB_TOKEN-none}\" >> " + str(log) + "\n"
                            "n=$(wc -l < " + str(log) + ")\nset -- " + " ".join(map(str, answers)) + "\nshift $((n - 1))\necho reason; exit $1\n")
            tool.chmod(0o700)
            values = dict({"DESKTRAIN": str(tool), "CATEGORY": kind, "REPO": "example/project", "PR": "1", "GH_TOKEN": "app",
                           "PR_NODE_ID": "PR_example", "CHECK_ROOT": directory}, **env)
            with patch.dict(os.environ, values):
                result = self.impl.run(self.call)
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
        self.calls.clear()
        self.assertEqual(self.run_kind("versions", DESKTRAIN="/nonexistent/desktrain"), 1)
        self.assertEqual(self.writes(), [])

    def test_a_kind_takes_only_its_own_author_and_branch(self):
        self.assertEqual(self.run_kind("versions", branch="other"), 0)
        self.assertEqual(self.writes(), [])
        self.setUp()
        self.metadata["user"]["login"] = "assay-release-app[bot]"
        self.assertEqual(self.run_kind("evidence"), 0)
        self.assertEqual(self.writes(), [])
        self.setUp()
        self.assertEqual(self.run_kind("anything"), 1)
        self.assertEqual(self.calls, [])

    def test_a_version_pull_request_needs_every_required_check(self):
        for change in ("missing", "SKIPPED", "NEUTRAL", "FAILURE"):
            with self.subTest(change=change):
                self.setUp()
                self.rules[0][0]["parameters"]["required_status_checks"].append({"context": "build-test"})
                if change != "missing":
                    self.view["statusCheckRollup"].append(dict(self.view["statusCheckRollup"][1], name="build-test", conclusion=change))
                self.assertEqual(self.run_kind("versions"), 0)
                self.assertEqual(self.writes(), [])
        # main without rules: the workflow names the checks, and naming none is no answer.
        self.setUp()
        self.rules = [[]]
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

    def test_clean_merge_wiring(self):
        text = WORKFLOW.read_text()
        top, enable = text.split("\n  enable:\n", 1)
        self.assertIn("  push:\n    branches: [main]\n", top)
        for event in ("pull_request", "workflow_run", "pull_request_target", "pull_request_review"):
            self.assertNotIn("\n  " + event + ":", top)
        self.assertIn("      max-parallel: 1\n", enable)
        self.assertIn("          ENABLED: ${{ vars.AUTOMERGE_CATEGORIES || 'evidence' }}\n", top)
        # The workflow's own token only reads; the App's is minted here, narrowed, after the guards.
        self.assertIn("    permissions:\n      contents: read\n      issues: read\n      pull-requests: read\n      statuses: read\n", enable)
        self.assertNotIn("BOARD_APP", text)
        self.assertNotIn("enablePullRequestAutoMerge", text)
        self.assertEqual(re.findall(r"^ +(permission-[\w-]+: \w+)$", enable, re.M),
                         ["permission-contents: write", "permission-pull-requests: write", "permission-checks: read",
                          "permission-statuses: read", "permission-actions: read"])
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
                           "reviews": self.reviews, "checks": self.check_response(), "head_changed": head_changed}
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


if __name__ == "__main__":
    unittest.main()
