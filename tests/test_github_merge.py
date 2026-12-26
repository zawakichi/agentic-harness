"""Exercise the merge boundary with provider responses and command assertions."""
import importlib.util
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

SCRIPT = Path(__file__).resolve().parents[1] / "skills/autonomous-run/scripts/github_merge.py"
SPEC = importlib.util.spec_from_file_location("github_merge", SCRIPT)
gate = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(gate)

REPO = "owner/project"
HEAD = "a" * 40
BASE = "b" * 40
APP = 123
CHECK = "independent acceptance"
PR = f"repos/{REPO}/pulls/42"


def pull(head=HEAD, base=BASE, branch="main", merged=False):
    return {"head": {"sha": head}, "base": {"repo": {"full_name": REPO}, "ref": branch,
                                            "sha": base}, "merged": merged, "state": "open",
            "draft": False, "mergeable": True, "merge_commit_sha": "c" * 40}


def rules(strict=True, app_id=APP):
    return [[{"type": "pull_request"}, {
        "type": "required_status_checks",
        "parameters": {"strict_required_status_checks_policy": strict,
                       "required_status_checks": [{"context": CHECK, "integration_id": app_id}]}
    }]]


def checks(head=HEAD, app_id=APP, status="completed", conclusion="success"):
    return {"total_count": 1, "check_runs": [{"name": CHECK, "app": {"id": app_id},
            "head_sha": head, "status": status, "conclusion": conclusion}]}


class GitHubMergeTest(unittest.TestCase):
    def setUp(self):
        self.args = SimpleNamespace(repo=REPO, pr=42, base="main", head=HEAD, base_sha=None,
                                    acceptance_check=CHECK, app_id=APP, apply=True, wait_seconds=30)

    def test_success_submits_only_the_authorized_head(self):
        responses = [pull(), rules(), checks(), pull(), {"merged": True, "sha": "c" * 40}]
        with patch.object(gate, "github", side_effect=responses) as api:
            result = gate.merge(self.args)
        self.assertEqual(result["status"], "merged")
        self.assertIn(f"/commits/{HEAD}/check-runs?", api.call_args_list[2].args[0])
        api.assert_called_with(f"{PR}/merge", "--method", "PUT", "-f", f"sha={HEAD}",
                               "-f", "merge_method=squash")

    def test_dry_run_makes_no_write(self):
        self.args.apply = False
        with patch.object(gate, "github", side_effect=[pull(), rules(), checks()]) as api:
            self.assertEqual(gate.merge(self.args)["status"], "eligible")
        self.assert_no_merge(api)

    def test_missing_policy_and_wrong_publisher_block(self):
        for rule_pages in ([[]], rules(strict=False), rules(app_id=0), rules(app_id=456)):
            with self.subTest(rule_pages=rule_pages):
                self.assert_blocked([pull(), rule_pages])

    def test_only_positive_evidence_for_same_head_and_app_is_accepted(self):
        cases = [checks(head="d" * 40), checks(app_id=456), checks(status="queued", conclusion=None),
                 checks(conclusion="skipped"), checks(conclusion="failure"),
                 {"total_count": 0, "check_runs": []}, {"total_count": 2, "check_runs": []}]
        for candidate_checks in cases:
            with self.subTest(candidate_checks=candidate_checks):
                self.assert_blocked([pull(), rules(), candidate_checks])

    def test_changes_after_verification_block(self):
        for changed in (pull(head="d" * 40), pull(base="d" * 40), pull(branch="release")):
            with self.subTest(changed=changed):
                self.assert_blocked([pull(), rules(), checks(), changed])

    def test_base_from_handoff_must_match_before_checks(self):
        self.args.base_sha = BASE
        self.assert_blocked([pull(base="d" * 40)])

    def test_waits_for_pending_check_then_merges(self):
        responses = [pull(), rules(), checks(status="queued", conclusion=None),
                     pull(), rules(), checks(), pull(), {"merged": True, "sha": "c" * 40}]
        with patch.object(gate, "github", side_effect=responses) as api, \
             patch.object(gate.time, "sleep") as sleep:
            self.assertEqual(gate.wait_for_merge(self.args)["status"], "merged")
        sleep.assert_called_once()
        self.assertEqual(sum(call.args[0].endswith("/merge") for call in api.call_args_list), 1)

    def test_exhausted_wait_budget_stops_without_merge(self):
        self.args.wait_seconds = 0
        with patch.object(gate, "github", side_effect=[pull(), rules(), checks(status="queued")]) as api:
            with self.assertRaises(gate.ChecksPending):
                gate.wait_for_merge(self.args)
        self.assert_no_merge(api)

    def test_already_merged_is_idempotent_for_the_same_head(self):
        with patch.object(gate, "github", return_value=pull(merged=True)) as api:
            self.assertEqual(gate.merge(self.args)["status"], "already_merged")
        api.assert_called_once_with(PR)

    def assert_blocked(self, responses):
        with patch.object(gate, "github", side_effect=responses) as api:
            with self.assertRaises(gate.MergeBlocked):
                gate.merge(self.args)
        self.assert_no_merge(api)

    def assert_no_merge(self, api):
        self.assertFalse(any(call.args[0].endswith("/merge") for call in api.call_args_list))
