#!/usr/bin/env python3
"""Find the current PR for a delivery lane authorized by trusted configuration."""
import argparse
import json
import re
import time
from urllib.parse import urlencode

from github_merge import MergeBlocked, github


def candidate(repo, base, source, author_id):
    owner = repo.split("/")[0]
    query = urlencode({"state": "open", "base": base, "head": f"{owner}:{source}"})
    endpoint = f"repos/{repo}/pulls?{query}"
    pages = github(endpoint, "--paginate", "--slurp")
    matches = [pr for page in pages for pr in page]
    if not matches:
        return None
    if len(matches) != 1:
        raise MergeBlocked("The delivery lane has more than one open pull request")
    pr = matches[0]
    if (pr["base"]["repo"]["full_name"].casefold(), pr["base"]["ref"],
            pr["head"]["repo"]["full_name"].casefold(), pr["head"]["ref"], pr["user"]["id"]) != (
            repo.casefold(), base, repo.casefold(), source, author_id):
        raise MergeBlocked("PR identity does not match the configured delivery lane")
    if pr["state"] != "open":
        return None
    if pr["draft"] is True:
        return None
    if pr["draft"] is not False or type(pr["number"]) is not int or pr["number"] <= 0:
        raise MergeBlocked("Unexpected pull request state")
    head, base_sha = pr["head"]["sha"], pr["base"]["sha"]
    if not all(re.fullmatch(r"[0-9a-f]{40}", sha) for sha in (head, base_sha)):
        raise MergeBlocked("The pull request does not identify full commit SHAs")
    return {"status": "selected", "repo": repo, "base": base, "base_sha": base_sha,
            "pr": pr["number"], "head": head}


def wait_for_candidate(args):
    deadline = time.monotonic() + args.wait_seconds
    while True:
        result = candidate(args.repo, args.base, args.source, args.author_id)
        if result is not None:
            return result
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            return {"status": "idle"}
        time.sleep(min(10, remaining))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", required=True)
    parser.add_argument("--base", required=True)
    parser.add_argument("--source", required=True, help="Exact authorized branch in the same repository")
    parser.add_argument("--author-id", required=True, type=int, help="GitHub numeric ID of the authorized PR opener")
    parser.add_argument("--wait-seconds", type=int, default=0)
    args = parser.parse_args()
    if not re.fullmatch(r"[\w-]+/[\w.-]+", args.repo, re.ASCII) or args.repo.split("/")[1] in {".", ".."}:
        parser.error("--repo must be OWNER/REPO")
    if not args.base or not args.source or args.base == args.source or args.author_id <= 0:
        parser.error("Require distinct base and source branches and a positive author ID")
    if args.wait_seconds < 0:
        parser.error("--wait-seconds must be nonnegative")
    try:
        result = wait_for_candidate(args)
    except MergeBlocked as exc:
        print(json.dumps({"status": "blocked", "reason": str(exc)}))
        return 1
    except (KeyError, TypeError, ValueError, AttributeError):
        print(json.dumps({"status": "blocked", "reason": "Unexpected GitHub API response"}))
        return 1
    print(json.dumps(result))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
