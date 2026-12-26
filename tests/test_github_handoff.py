"""Verify the read-only handoff and its authorization boundary."""
import subprocess
import sys
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

SCRIPTS = Path(__file__).resolve().parents[1] / "skills/autonomous-run/scripts"
sys.path.insert(0, str(SCRIPTS))
try:
    import github_handoff as intake
finally:
    sys.path.remove(str(SCRIPTS))

REPO = "owner/project"
BASE = "release/pilot"
SOURCE = "agent/pilot"
AUTHOR = 123
BASE_SHA = "a" * 40
HEAD_SHA = "b" * 40


def pr(author=AUTHOR, source=SOURCE, base=BASE, head_repo=REPO, draft=False):
    return {
        "number": 25, "state": "open", "draft": draft, "user": {"id": author},
        "base": {"ref": base, "repo": {"full_name": REPO}, "sha": BASE_SHA},
        "head": {"ref": source, "repo": {"full_name": head_repo}, "sha": HEAD_SHA},
    }


class GitHubHandoffTest(unittest.TestCase):
    def test_reads_only_the_configured_lane_and_returns_immutable_pair(self):
        with patch.object(intake, "github", return_value=[[pr()]]) as api:
            result = intake.candidate(REPO, BASE, SOURCE, AUTHOR)
        self.assertEqual(result, {"status": "selected", "repo": REPO, "base": BASE,
                                  "base_sha": BASE_SHA, "pr": 25, "head": HEAD_SHA})
        api.assert_called_once_with(
            "repos/owner/project/pulls?state=open&base=release%2Fpilot&head=owner%3Aagent%2Fpilot",
            "--paginate", "--slurp",
        )

    def test_different_author_source_target_or_fork_is_blocked(self):
        for request in (pr(author=456), pr(source="agent/other"), pr(base="main"),
                        pr(head_repo="fork/project")):
            with self.subTest(request=request), patch.object(intake, "github", return_value=[[request]]):
                with self.assertRaises(intake.MergeBlocked):
                    intake.candidate(REPO, BASE, SOURCE, AUTHOR)

    def test_ambiguous_match_is_blocked_across_multiple_pages(self):
        with patch.object(intake, "github", return_value=[[pr()], [pr()]]):
            with self.assertRaises(intake.MergeBlocked):
                intake.candidate(REPO, BASE, SOURCE, AUTHOR)

    def test_draft_and_missing_pr_are_idle(self):
        for pages in ([[pr(draft=True)]], [[]]):
            with self.subTest(pages=pages), patch.object(intake, "github", return_value=pages):
                self.assertIsNone(intake.candidate(REPO, BASE, SOURCE, AUTHOR))

    def test_polls_until_a_ready_candidate_is_observed(self):
        args = SimpleNamespace(repo=REPO, base=BASE, source=SOURCE, author_id=AUTHOR,
                               wait_seconds=12)
        with patch.object(intake, "github", side_effect=[[[]], [[pr()]]]), \
             patch.object(intake.time, "monotonic", side_effect=[0, 5]), \
             patch.object(intake.time, "sleep") as sleep:
            self.assertEqual(intake.wait_for_candidate(args)["head"], HEAD_SHA)
        sleep.assert_called_once_with(7)

    def test_cli_refuses_to_select_same_source_and_base(self):
        result = subprocess.run(
            [sys.executable, str(SCRIPTS / "github_handoff.py"), "--repo", REPO,
             "--base", BASE, "--source", BASE, "--author-id", str(AUTHOR)],
            capture_output=True, text=True, timeout=5,
        )
        self.assertEqual(result.returncode, 2)
        self.assertEqual(result.stdout, "")
