"""Run on the default branch only. Never load code or artifacts from the PR."""
import json
import subprocess

REPO = "varrge/dujiao-next"
OWNER = REPO.split("/")[0]
CHECKS = {"Verify installer", "Verify API", "Verify release config",
          "Verify fullstack build", "Verify channel policy"}


def api(path, method="GET", **data):
    cmd = ["gh", "api", "--method", method, f"repos/{REPO}/{path}"]
    if data:
        cmd.extend(["--input", "-"])
    body = subprocess.check_output(cmd, input=json.dumps(data).encode() if data else None)
    return json.loads(body or b"{}")


def pages(path):
    sep = "&" if "?" in path else "?"
    page = 1
    while True:
        rows = api(f"{path}{sep}per_page=100&page={page}")
        yield from rows
        if len(rows) < 100:
            return
        page += 1


def permitted(head, writer, reviews):
    decisions = {}
    for review in reviews:
        if review["state"] in {"APPROVED", "CHANGES_REQUESTED", "DISMISSED"}:
            decisions[review["user"]["login"]] = (review["state"], review.get("commit_id"))
    if any(state == "CHANGES_REQUESTED" for state, _ in decisions.values()):
        return False
    return writer or decisions.get(OWNER) == ("APPROVED", head)


def ready(pr):
    return (pr["state"] == "open" and not pr["draft"] and pr["base"]["ref"] == "main"
            and pr["base"]["repo"]["full_name"] == REPO and pr["head"]["repo"]
            and pr["mergeable"] is True and pr["mergeable_state"] == "clean"
            and not any(label["name"].lower() in {"hold", "do-not-merge"} for label in pr["labels"]))


def checked(pr):
    head = pr["head"]
    runs = api("actions/workflows/ci.yml/runs?event=pull_request&head_sha=" + head["sha"])
    for run in runs["workflow_runs"]:
        if (not run["head_repository"] or run["head_repository"]["id"] != head["repo"]["id"]
                or run["head_branch"] != head["ref"] or run["head_sha"] != head["sha"]
                or run["event"] != "pull_request"):
            continue
        if run["pull_requests"] and not any(p["number"] == pr["number"] for p in run["pull_requests"]):
            continue
        if run["conclusion"] != "success":
            return False
        jobs = api(f"actions/runs/{run['id']}/jobs?per_page=100")["jobs"]
        return CHECKS <= {j["name"] for j in jobs if j["conclusion"] == "success"}
    return False


def authorized(pr):
    author = pr["user"]["login"]
    # A writable branch in someone else's fork must not inherit the PR opener's access.
    reviews = list(pages(f"pulls/{pr['number']}/reviews"))
    head = pr["head"]["sha"]
    if permitted(head, False, reviews):
        return True
    if pr["head"]["repo"]["owner"]["login"] not in {author, OWNER}:
        return False
    if author != OWNER:
        try:
            permission = api(f"collaborators/{author}/permission")
        except subprocess.CalledProcessError:
            return False
        if permission["permission"] not in {"write", "maintain", "admin"}:
            return False
    return permitted(head, True, reviews)


def main():
    for item in pages("pulls?state=open&base=main"):
        number = item["number"]
        pr = api(f"pulls/{number}")
        if not ready(pr) or not authorized(pr) or not checked(pr):
            print(f"#{number}: waiting for eligibility, approval or checks")
            continue
        # Branch protection enforces current base and required checks at merge time.
        head = pr["head"]["sha"]
        latest = api(f"pulls/{number}")
        if (not ready(latest) or latest["head"]["sha"] != head
                or latest["base"]["sha"] != pr["base"]["sha"] or not authorized(latest)):
            continue
        result = api(f"pulls/{number}/merge", "PUT", sha=head, merge_method="squash")
        if result["merged"]:
            print(f"#{number}: merged {result['sha']}")
            # A push with GITHUB_TOKEN does not trigger the push workflow.
            api("actions/workflows/ci.yml/dispatches", "POST", ref="main")
            break


if __name__ == "__main__":
    main()
