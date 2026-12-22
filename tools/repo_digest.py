#!/usr/bin/env python3
"""Weekly repository digest for koulaxizis/waymark (run by .github/workflows/repo-digest.yml).

Collects, with the Python standard library and the GitHub REST API only (no model):
- main HEAD and the newest commits;
- the last run of every workflow, and failures on main in the last 7 days;
- open pull requests and branches;
- tags and releases;
- the result of `govulncheck ./...` on app/ built for Windows (passed in as a file).
Writes a Markdown digest to argv[1]. The first line holds a fingerprint of everything
except the timestamps, so the weekly repo-health routine can stop early when the
fingerprint equals the one it saw last time.

Environment: GITHUB_TOKEN, GITHUB_REPOSITORY, optional VULN_FILE (govulncheck output).
"""
import datetime
import hashlib
import json
import os
import sys
import urllib.request

API = "https://api.github.com"
REPO = os.environ.get("GITHUB_REPOSITORY", "koulaxizis/waymark")
TOKEN = os.environ.get("GITHUB_TOKEN", "")
NOW = datetime.datetime.now(datetime.timezone.utc)
WEEK_AGO = NOW - datetime.timedelta(days=7)
# Workflows that run on a timer and touch main every day (the download count commit
# and the Pages build it causes): only their result counts for the fingerprint,
# not their run id or commit, or the fingerprint would change every week.
TIMED = {"Download count", "pages-build-deployment", "Site check", "Repo digest"}


def get(path):
    req = urllib.request.Request(API + path, headers={
        "Accept": "application/vnd.github+json",
        "User-Agent": "waymark-repo-digest (GitHub Actions)",
        **({"Authorization": f"Bearer {TOKEN}"} if TOKEN else {}),
    })
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r)


def when(ts):
    return datetime.datetime.fromisoformat(ts.replace("Z", "+00:00"))


def main(out_path):
    # Stable part: everything here goes into the fingerprint.
    stable = []
    # Shown, but left out of the fingerprint (changes daily through the bot commit).
    volatile = {}

    main_branch = get(f"/repos/{REPO}/branches/main")
    volatile["main HEAD"] = main_branch["commit"]["sha"][:7]

    # Commits by the download-count bot change HEAD every day; list the others.
    commits = get(f"/repos/{REPO}/commits?sha=main&per_page=20")
    human = [c for c in commits if not c["commit"]["message"].startswith("Update the download count")]
    last_human = human[0]["sha"][:7] if human else "-"
    stable.append(f"- newest non-bot commit on main: {last_human}")

    stable.append("\n## Workflows (last run)")
    workflows = get(f"/repos/{REPO}/actions/workflows?per_page=100")["workflows"]
    for wf in sorted(workflows, key=lambda w: w["path"]):
        runs = get(f"/repos/{REPO}/actions/workflows/{wf['id']}/runs?per_page=20")["workflow_runs"]
        if not runs:
            stable.append(f"- {wf['name']}: no runs")
            continue
        last = runs[0]
        fails = [r for r in runs if r["head_branch"] == "main" and r["conclusion"] == "failure"
                 and when(r["created_at"]) >= WEEK_AGO]
        line = f"- {wf['name']}: {last['conclusion'] or last['status']}"
        if wf["name"] in TIMED:
            volatile[f"{wf['name']} last run"] = f"{last['id']} ({last['created_at'][:10]})"
        else:
            line += f" (run {last['id']}, {last['head_sha'][:7]})"
        if fails:
            line += f", failures on main in 7 days: {len(fails)}"
        stable.append(line)

    stable.append("\n## Open pull requests")
    prs = get(f"/repos/{REPO}/pulls?state=open&per_page=100")
    for pr in prs:
        stable.append(f"- #{pr['number']} {pr['title']} (head {pr['head']['sha'][:7]}, updated {pr['updated_at'][:10]})")
    if not prs:
        stable.append("- none")

    stable.append("\n## Branches")
    branches = get(f"/repos/{REPO}/branches?per_page=100")
    stable.append("- " + ", ".join(sorted(b["name"] for b in branches)))

    stable.append("\n## Tags and releases")
    tags = get(f"/repos/{REPO}/tags?per_page=10")
    releases = get(f"/repos/{REPO}/releases?per_page=10")
    stable.append("- tags: " + (", ".join(t["name"] for t in tags) or "none"))
    stable.append("- releases: " + (", ".join(
        f"{r['tag_name']}{' (pre)' if r['prerelease'] else ''}{' (draft)' if r['draft'] else ''}"
        for r in releases) or "none"))

    stable.append("\n## govulncheck (app/, GOOS=windows)")
    vuln_file = os.environ.get("VULN_FILE", "")
    if vuln_file and os.path.exists(vuln_file):
        text = open(vuln_file, encoding="utf-8", errors="replace").read().strip()
        stable.append("```\n" + (text[-6000:] or "(no output)") + "\n```")
    else:
        stable.append("- not run")

    body = "\n".join(stable)
    fingerprint = hashlib.sha256(body.encode()).hexdigest()[:16]
    with open(out_path, "w", encoding="utf-8") as f:
        f.write(f"fingerprint: {fingerprint}\n")
        f.write(f"updated: {NOW.strftime('%Y-%m-%dT%H:%M:%SZ')}\n\n")
        f.write("Weekly repo digest, written by .github/workflows/repo-digest.yml (no model). "
                "The repo-health routine reads this first and stops early when the fingerprint is unchanged.\n\n")
        f.write("## Not in the fingerprint\n")
        for key, value in volatile.items():
            f.write(f"- {key}: {value}\n")
        f.write("\n" + body + "\n")
    print(f"fingerprint {fingerprint}")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "repo-digest.md")
