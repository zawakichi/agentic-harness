#!/usr/bin/env python3
"""Verify and optionally merge one authorized GitHub.com pull request."""
import argparse
import json
import re
import subprocess
import time
from urllib.parse import quote, urlencode


class MergeBlocked(Exception):
    pass


class ChecksPending(MergeBlocked):
    pass


def github(*args):
    try:
        result = subprocess.run(
            ["gh", "api", "--hostname", "github.com", *args],
            check=True, capture_output=True, text=True, timeout=30,
        )
        return json.loads(result.stdout)
    except (subprocess.SubprocessError, OSError, ValueError) as exc:
        raise MergeBlocked(f"GitHub API request failed: {args[0] if args else 'unknown'}") from exc


def pull_request(path, repo, base, head):
    pr = github(path)
    if pr["base"]["repo"]["full_name"].lower() != repo.lower() or pr["base"]["ref"] != base:
        raise MergeBlocked("Pull request targets a different repository or base branch")
    if pr["head"]["sha"] != head:
        raise MergeBlocked("Pull request head changed; verify and authorize the new commit")
    if not pr["merged"]:
        if pr["state"] != "open" or pr["draft"] or pr["mergeable"] is False:
            raise MergeBlocked("Pull request is not open, ready, and mergeable")
        if pr["mergeable"] is None:
            raise ChecksPending("GitHub is still computing mergeability")
        if pr["mergeable"] is not True:
            raise MergeBlocked("Unexpected mergeability state")
    return pr


def required_checks(repo_path, base, expected_check, expected_app):
    pages = github(f"{repo_path}/rules/branches/{quote(base, safe='')}", "--paginate", "--slurp")
    rules = [rule for page in pages for rule in page]
    types = {rule["type"] for rule in rules}
    if "pull_request" not in types or "merge_queue" in types:
        raise MergeBlocked("Target must require pull requests and allow direct PR merges")
    check_rules = [rule["parameters"] for rule in rules if rule["type"] == "required_status_checks"]
    if not any(rule["strict_required_status_checks_policy"] is True
               and rule["required_status_checks"] for rule in check_rules):
        raise MergeBlocked("Target has no active rule requiring checks on an up-to-date branch")
    checks = {(check["context"], check.get("integration_id"))
              for rule in check_rules for check in rule["required_status_checks"]}
    if (expected_check, expected_app) not in checks:
        raise MergeBlocked("The designated acceptance check and GitHub App are not required")
    if any(type(app_id) is not int or app_id <= 0 for _, app_id in checks):
        raise MergeBlocked("Every required check must be bound to its trusted GitHub App")
    return checks


def verify_checks(repo_path, head, checks):
    evidence = []
    for name, app_id in sorted(checks):
        query = urlencode({"check_name": name, "app_id": app_id, "filter": "latest", "per_page": 100})
        runs = github(f"{repo_path}/commits/{head}/check-runs?{query}")
        if runs["total_count"] == 0 and not runs["check_runs"]:
            raise ChecksPending(f"Required check {name!r} has not published evidence")
        if runs["total_count"] != 1 or len(runs["check_runs"]) != 1:
            raise MergeBlocked(f"Required check {name!r} has missing or ambiguous evidence")
        run = runs["check_runs"][0]
        if (run["name"], run["app"]["id"], run["head_sha"]) != (name, app_id, head):
            raise MergeBlocked(f"Required check {name!r} has evidence for another target")
        if run["status"] in {"queued", "in_progress", "waiting", "pending", "requested"}:
            raise ChecksPending(f"Required check {name!r} is {run['status']}")
        if (run["status"], run["conclusion"]) != ("completed", "success"):
            raise MergeBlocked(f"Required check {name!r} did not succeed for the authorized head")
        evidence.append({"name": name, "app_id": app_id, "url": run.get("html_url")})
    return evidence


def merge(args):
    repo_path = f"repos/{args.repo}"
    path = f"{repo_path}/pulls/{args.pr}"
    pr = pull_request(path, args.repo, args.base, args.head)
    if pr["merged"]:
        return {"status": "already_merged", "merge_sha": pr["merge_commit_sha"]}
    base_sha = pr["base"]["sha"]
    if args.base_sha is not None and base_sha != args.base_sha:
        raise MergeBlocked("Base changed since handoff; verify the new base and head")

    checks = required_checks(repo_path, args.base, args.acceptance_check, args.app_id)
    evidence = verify_checks(repo_path, args.head, checks)
    if not args.apply:
        return {"status": "eligible", "checks": evidence}
    pr = pull_request(path, args.repo, args.base, args.head)
    if pr["merged"]:
        return {"status": "already_merged", "merge_sha": pr["merge_commit_sha"]}

    if pr["base"]["sha"] != base_sha:
        raise MergeBlocked("Base moved during verification; reassess the current target")

    result = github(f"{path}/merge", "--method", "PUT", "-f", f"sha={args.head}",
                    "-f", "merge_method=squash")
    if result["merged"] is not True:
        raise MergeBlocked("GitHub did not report a successful merge")
    return {"status": "merged", "merge_sha": result["sha"], "checks": evidence}


def wait_for_merge(args):
    deadline = time.monotonic() + args.wait_seconds
    while True:
        try:
            return merge(args)
        except ChecksPending:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise
            time.sleep(min(15, remaining))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", required=True, help="Authorized GitHub.com OWNER/REPO")
    parser.add_argument("--base", required=True, help="Authorized target branch")
    parser.add_argument("--base-sha", help="Full base SHA used for candidate verification")
    parser.add_argument("--pr", required=True, type=int)
    parser.add_argument("--head", required=True, help="Authorized full head SHA")
    parser.add_argument("--acceptance-check", required=True, help="Required independent CI check name")
    parser.add_argument("--app-id", required=True, type=int, help="Trusted GitHub App ID")
    parser.add_argument("--wait-seconds", type=int, default=0, help="Time to wait for pending checks")
    parser.add_argument("--apply", action="store_true", help="Send the merge request")
    args = parser.parse_args()
    if not re.fullmatch(r"[\w-]+/[\w.-]+", args.repo, re.ASCII) or args.repo.split("/")[1] in {".", ".."}:
        parser.error("--repo must be OWNER/REPO")
    if not re.fullmatch(r"[0-9a-f]{40}", args.head):
        parser.error("--head must be a full lowercase commit SHA")
    if args.base_sha is not None and not re.fullmatch(r"[0-9a-f]{40}", args.base_sha):
        parser.error("--base-sha must be a full lowercase commit SHA")
    if args.pr <= 0 or args.app_id <= 0 or not args.base or not args.acceptance_check:
        parser.error("PR and App IDs must be positive and base and check names must be nonempty")

    if args.wait_seconds < 0:
        parser.error("--wait-seconds must be nonnegative")

    target = {"repo": args.repo, "base": args.base, "pr": args.pr, "head": args.head}
    try:
        result = wait_for_merge(args)
    except MergeBlocked as exc:
        print(json.dumps({**target, "status": "blocked", "reason": str(exc)}))
        return 1
    except (KeyError, TypeError, ValueError, AttributeError):
        print(json.dumps({**target, "status": "blocked", "reason": "Unexpected GitHub API response"}))
        return 1
    print(json.dumps({**target, **result}))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
