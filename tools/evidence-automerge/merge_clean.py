"""Find the ready pull requests of the allowed categories, and merge one of them.

Called only by a reviewed workflow of main: find() with a token that reads, run() with
the token of an App that may push to main and is on no ruleset bypass list. Every merge carries the inspected head
SHA; GitHub enforces branch protection again at the write, including changes made
after these read-only checks. The categories differ in who opens the pull request
and in what it may contain; everything else is one path.
"""
import json
import os
import re
import subprocess
from datetime import datetime
from pathlib import Path


# Unicode White_Space used by Go strings.TrimSpace; Python also strips
# four ASCII separators which are content in the canonical declaration reader.
GO_SPACE = " \t\n\v\f\r\x85\xa0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

ROOT = Path(__file__).resolve().parents[2]

# author: the role whose App opens the pull requests that the category covers. branch: the one
# head branch, or None for any. rebuilt: the content is not judged by RECORD but
# compared with a rebuild from the signed release, and every check the branch
# requires must have succeeded; one that is missing, skipped or neutral holds it.
CATEGORIES = {
    "evidence": {"author": "verifier", "branch": None, "rebuilt": False},
    "versions": {"author": "release", "branch": "release-train/pins", "rebuilt": True},
}

# The operator's answer to "what may be merged without you?"
# (docs/what-merges-without-you.md). This lane merges no low-risk change; the word is known here
# so that it is no typing error.
SETTING = "AUTOMERGE_CATEGORIES"
ANSWERS = {*CATEGORIES, "low-risk"}

# All that the category "evidence" may contain: a new file that statusgen wrote for one run of a
# brief's checks. Everything else under docs/streams/ waits for a person: what the brief asks for,
# rulings, registers, tables, and the records of approvals and of changes of state.
RECORD = re.compile(r"docs/streams/\w[\w.-]*/records/\w[\w-]*/[0-9]{8}T[0-9]{6}Z-run-[0-9a-f]{40}\.json", re.ASCII)

# Whose Apps these are: the roster of the repository, an Actions variable with entries
# role=slug:id. Who reviews and who merges is asked for every category.
ROSTER = "ASSAY_TRUSTED_BOT_SLUGS"
REVIEWER, MERGER = "reviewer", "release"

# In no category: what people order is theirs to write and to lift.
ORDERS = "docs/orders/"

FIELDS = "id,headRefOid,state,isDraft,baseRefName,mergeable,mergeStateStatus,reviewDecision"


class BaseMoved(RuntimeError):
    """Another merge reached main first. Nothing was merged; the reads are stale."""


class NotThere(RuntimeError):
    """GitHub answered that there is no such thing."""


def allowed(value):
    """What the operator's answer lets merge. No answer is nothing; a word that is not known is an error."""
    words = {word.strip() for word in (value or "").split(",")} - {""}
    if words - ANSWERS - {"none"} or "none" in words and len(words) > 1:
        raise ValueError(SETTING + " holds a word that is not known, so nothing merges")
    return words - {"none"}


# [role=][forge:]name[:number]. The desks' reader takes more spellings, "@name" or the number 012 for example.
# Here they are errors, so that the same App under two spellings can't pass for two.
ENTRY = re.compile(r"(?:([a-z0-9][a-z0-9_-]*)=)?(?:(github|gitlab):)?([a-z0-9][a-z0-9._-]*)(?::([1-9][0-9]{0,17}))?", re.ASCII | re.IGNORECASE)


def lane_apps(kind):
    """The Apps of the roles that this category needs, as {role: {login, id}}. Each has to be an App of its own."""
    named, accounts = {}, []
    for entry in filter(None, re.split("[,; \t\r\n]+", os.environ.get(ROSTER, ""))):
        plain = ENTRY.fullmatch(entry)
        if not plain:
            raise ValueError(ROSTER + " holds an entry that is not [role=][forge:]name[:number]: " + ascii(entry) + "; nothing merges")
        role, forge, slug, number = ((part or "").lower() for part in plain.groups())
        if role:
            named.setdefault(role, []).append((forge, slug, number))
        accounts.append((role, slug, number))
    needed = {CATEGORIES[kind]["author"], REVIEWER, MERGER}
    for says, roles in (("names no App for", needed - set(named)),
                        ("names more than one App for", {role for role in needed & set(named) if len(named[role]) > 1})):
        if roles:
            raise ValueError(ROSTER + " " + says + " the role " + ", ".join(sorted(roles)) + "; nothing merges")
    for role in sorted(needed):
        forge, slug, number = named[role][0]
        if forge == "gitlab" or not re.fullmatch("[a-z0-9][a-z0-9-]*", slug) or not number:
            raise ValueError(ROSTER + " does not give the App of the role " + role + " as slug:id; nothing merges")
        if any(other != role and (slug == its_slug or number == its_number) for other, its_slug, its_number in accounts):
            raise ValueError(ROSTER + " gives the App of the role " + role + " another role too; nothing merges")
    return {role: {"login": slug + "[bot]", "id": int(number)} for role in needed for _, slug, number in named[role]}


def is_app(user, app):
    return (user.get("login"), user.get("id"), user.get("type")) == (app["login"], app["id"], "Bot")


def operator_allows(call, repo, kind):
    """The answer as it is now, so that a stricter one also stops what already waits."""
    try:
        value = call(["api", "repos/" + repo + "/actions/variables/" + SETTING])["value"]
    except NotThere:
        value = ""
    answer = allowed(value)
    print("the operator lets these merge without a person: " + (", ".join(sorted(answer)) or "nothing"))
    if kind not in answer:
        print("clean merge held: " + kind + " waits for a person (" + SETTING + ")")
    return kind in answer


def command_json(args, body=None):
    result = subprocess.run(["gh", *args], input=None if body is None else json.dumps(body),
                            text=True, capture_output=True, timeout=60)
    if result.returncode:
        said = result.stderr.strip()
        if body is not None and "Base branch was modified" in said:
            raise BaseMoved("GitHub read/write refused: " + said)
        if body is not None and re.search(r"HTTP 40[35]", said):
            said += (" (the merging App must be on main's list of who can push, and the"
                     " branch rules must be met; this lane has no bypass)")
        raise (NotThere if "HTTP 404" in said else RuntimeError)("GitHub read/write refused: " + said)
    return json.loads(result.stdout)


def pages(value):
    if not isinstance(value, list) or not all(isinstance(page, list) for page in value):
        raise ValueError("invalid paginated GitHub response")
    return [item for page in value for item in page]


def marker_values(body, pattern, skip_fenced=False):
    # Same delimiter/emphasis rules as deskkit/verdictmarker.go; the Go
    # regression exercises this adapter against the canonical readers.
    values, fenced = [], False
    for line in body.split("\n"):
        if re.match(r"^[ \t]*(```|~~~)", line):
            fenced = not fenced
            continue
        if fenced and skip_fenced:
            continue
        line = line.strip(" \t\r")
        def unwrap(match):
            i, j = match.span()
            if i == 0 and j == len(line):
                return match[0]
            if i == 0:
                remove = line[j] not in " \t"
            elif j == len(line):
                remove = line[i - 1] not in " \t"
            else:
                remove = not (line[i - 1].isascii() and line[i - 1].isalnum()
                              and line[j].isascii() and line[j].isalnum())
            return "" if remove else match[0]
        normalized = re.sub(r"[*_`]+", unwrap, line)
        # Go simple-folding of ASCII letters includes long-s and Kelvin K,
        # but not Python IGNORECASE's extra dotted/dotless-I matches.
        folded = normalized.translate({0x017f: ord("s"), 0x212a: ord("k")})
        match = re.fullmatch(pattern, folded, re.I | re.ASCII)
        if match:
            values.append(match[1] if match.lastindex else normalized)
    return values


# Same rule as deskkit's undeclaredNoneRe: a value recording that the reviewer
# looked and found nothing, alone or before a separator and free explanation.
UNDECLARED_NONE = r"none(?:[ \t]+(?:found|observed|identified))?(?:[ \t]*(?:[.,;:(\u2026\u2014\u2013]|-[ \t]).*)?"


def undeclared_values(body):
    # Mirrors deskkit.UndeclaredDeskDecisionLines: a none value is dropped and an
    # empty value still holds.
    values = []
    for value in marker_values(body, r"Undeclared-desk-decision:[ \t]*(.*)"):
        value = value.strip(GO_SPACE)
        if not value:
            values.append("(empty value)")
        elif not re.fullmatch(UNDECLARED_NONE, value, re.I | re.ASCII):
            values.append(value)
    return values


def declaration_clear(body, labels):
    # Fences affect section headings only. Keep the raw section contents:
    # the canonical declaration parser reads every numbered item in it.
    section, fenced = None, False
    for line in body.split("\n"):
        delimiter = bool(re.match(r"^[ \t]*(```|~~~)", line))
        if delimiter:
            fenced = not fenced
        if not delimiter and not fenced:
            if section is None and line.strip(GO_SPACE) == "## Desk-decided":
                section = []
                continue
            if section is not None and re.match(r"^#{1,6}[ \t]", line):
                break
        if section is not None:
            section.append(line)
    labelled = any(label.translate({0x017f: ord("s"), 0x212a: ord("k")}).lower() == "desk-decided"
                   for label in labels)
    if labelled != (section is not None):
        return False
    if section is None:
        return True
    text = "\n".join(section)
    marker = "<!-- desk-r3-decision v1 -->"
    if marker not in text:
        return False
    text = text.split(marker, 1)[1]
    items = list(re.finditer(r"(?m)^[ \t]*[0-9]+\.[ \t]*decision:[ \t]*(.*)$", text))
    if not items:
        return False
    for i, item in enumerate(items):
        chunk = text[item.start():items[i + 1].start() if i + 1 < len(items) else len(text)]
        if not item[1].strip(GO_SPACE):
            return False
        for field in ("alternative", "cost"):
            value = re.search(r"(?im)^[ \t]*" + field + r":[ \t]*(.*)$",
                              chunk.translate({0x017f: ord("s"), 0x212a: ord("k")}), re.ASCII)
            if not value or not value[1].strip(GO_SPACE):
                return False
    return True


def reviewed(reviews, head, reviewer, body="", labels=()):
    if not declaration_clear(body, labels):
        return False
    security, correctness, correctness_blocked = None, None, False
    holds = {"security": False, "correctness": False}
    timeline, identities = [], set()
    for review in reviews:
        if not isinstance(review, dict):
            raise ValueError("invalid review")
        user = review.get("user", "")
        if user is None:
            continue  # its account is deleted, which can neither approve nor object any more
        if not isinstance(user, dict) or [type(user.get(key)) for key in ("login", "id", "type")] != [str, int, str]:
            raise ValueError("a review does not say who wrote it")
        if not is_app(user, reviewer):
            continue
        if not isinstance(review.get("body"), str) or not isinstance(review.get("submitted_at"), str):
            raise ValueError("incomplete review")
        identity = review.get("id")
        if type(identity) is not int or identity < 1 or identity in identities:
            raise ValueError("review artifact identity cannot be established")
        identities.add(identity)
        try:
            datetime.fromisoformat(review["submitted_at"].replace("Z", "+00:00"))
        except ValueError as error:
            raise ValueError("review submission time cannot be established") from error
        timeline.append(review)
    # Stable sort retains the forge's submission order for equal timestamps.
    for review in sorted(timeline, key=lambda r: r["submitted_at"]):
        text, state, current = review["body"], review.get("state"), review.get("commit_id") == head
        sec_pass = bool(marker_values(text, r"Security-Review:[ \t]*pass", True))
        sec_fail = bool(marker_values(text, r"Security-Review:[ \t]*fail"))
        cor_grant = marker_values(text, r"Verdict:[ \t]*(approve|request-changes)", True)
        cor_block = bool(marker_values(text, r"Verdict:[ \t]*request-changes"))
        # Artifact kinds read both fence directions. A quoted grant is not
        # authority, and a fenced other-lane verdict cannot hide a block or
        # make a dual-kind artifact count as either required grant.
        sec_lane = bool(marker_values(text, r"Security-Review:[ \t]*(pass|fail)"))
        cor_kind = marker_values(text, r"Verdict:[ \t]*(approve|request-changes)")
        mixed = sec_lane and bool(cor_kind)
        # Declaration holds use the canonical grant/fail lane discriminator,
        # separately from the stricter dual-kind artifact check above.
        hold_security_lane = sec_pass or sec_fail
        lane = "security" if hold_security_lane else "correctness"
        if current:
            if undeclared_values(text):
                holds[lane] = True
            elif hold_security_lane or state in ("APPROVED", "CHANGES_REQUESTED"):
                holds[lane] = False
        if sec_fail:
            security = False  # retractions survive a head move and every state
        elif sec_pass and current and not mixed:
            security = state in ("COMMENTED", "APPROVED")
        if current and (not sec_lane or mixed):
            if state == "CHANGES_REQUESTED" or cor_block:
                correctness_blocked = True
                correctness = False
            elif not mixed and cor_grant:
                correctness = state == "APPROVED" and not correctness_blocked
    return security is True and correctness is True and not any(holds.values())


def latest_run_per_check(entries):
    if not isinstance(entries, list) or not entries:
        raise ValueError("missing check rollup")
    groups = {}
    for entry in entries:
        if not isinstance(entry, dict):
            raise ValueError("invalid check entry")
        status = entry.get("__typename") == "StatusContext"
        name = entry.get("context") if status else entry.get("name")
        workflow = "status" if status else entry.get("workflowId", entry.get("workflowName"))
        if not name or not workflow:
            raise ValueError("check identity cannot be established")
        groups.setdefault((entry.get("appId"), workflow, name), []).append(entry)
    selected = []
    for group in groups.values():
        if len(group) == 1:
            selected.extend(group)
            continue
        status = group[0].get("__typename") == "StatusContext"
        field = "createdAt" if status else "checkSuiteCreatedAt"
        # Completion/start time never orders attempts. The adapter reads
        # LATEST within each suite. Across rerun suites there is no comparable
        # attempt creation time, so inspect every report rather than guess.
        if not status and any(entry.get("runAttempt", 0) != 1 for entry in group):
            selected.extend(group)
            continue
        stamps = [entry.get(field) for entry in group]
        if any(not isinstance(stamp, str) or not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+Z", stamp) or stamp.startswith("0001-") for stamp in stamps):
            selected.extend(group)
            continue
        newest = max(stamps)
        selected.extend(entry for entry in group if entry[field] == newest)
    return selected


def read_checks(call, repo, head):
    owner, name = repo.split("/")
    query = """query($owner:String!,$name:String!,$head:String!,$after:String){
      repository(owner:$owner,name:$name){object(expression:$head){... on Commit{
        oid status{contexts{__typename context state createdAt}}
        checkSuites(first:100,after:$after){totalCount pageInfo{hasNextPage endCursor} nodes{
          id createdAt app{id} workflowRun{runAttempt workflow{id name}}
          checkRuns(first:100,filterBy:{checkType:LATEST}){
            totalCount pageInfo{hasNextPage} nodes{id name status conclusion}}}}}}}}
    """
    cursor, seen, entries, suites = None, set(), [], []
    while True:
        args = ["api", "graphql", "-f", "query=" + query, "-f", "owner=" + owner,
                "-f", "name=" + name, "-f", "head=" + head]
        if cursor:
            args += ["-f", "after=" + cursor]
        response = call(args)
        if response.get("errors"):
            raise ValueError("check provenance query failed")
        commit = response["data"]["repository"]["object"]
        if commit.get("oid") != head:
            raise ValueError("check provenance read at another head")
        if cursor is None:
            entries.extend((commit.get("status") or {}).get("contexts", []))
        connection = commit["checkSuites"]
        suites.extend(connection["nodes"])
        page = connection["pageInfo"]
        if not page["hasNextPage"]:
            if len(suites) != connection["totalCount"]:
                raise ValueError("incomplete check suites")
            break
        cursor = page["endCursor"]
        if not cursor or cursor in seen:
            raise ValueError("incomplete check pagination")
        seen.add(cursor)
    if len({suite["id"] for suite in suites}) != len(suites):
        raise ValueError("duplicate suite identities in the provenance read")
    identities = set()
    for suite in suites:
        connection = suite["checkRuns"]
        if connection["pageInfo"]["hasNextPage"] or len(connection["nodes"]) != connection["totalCount"]:
            raise ValueError("incomplete current suite checks")
        workflow = suite.get("workflowRun")
        for check in connection["nodes"]:
            if not check.get("id") or check["id"] in identities:
                raise ValueError("check artifact identity cannot be established")
            identities.add(check["id"])
            entries.append(dict(check, __typename="CheckRun", appId=suite["app"]["id"],
                checkSuiteId=suite["id"], checkSuiteCreatedAt=suite["createdAt"],
                workflowId=workflow["workflow"]["id"] if workflow else suite["id"],
                workflowName=workflow["workflow"]["name"] if workflow else suite["id"],
                runAttempt=workflow["runAttempt"] if workflow else 0))
    return entries


def required_contexts(call, repo, named=""):
    """The checks main requires, and those that are named. Without a rule that asks for an approval there is no answer."""
    names = {name.strip() for name in named.split(",")} - {""}
    rules = pages(call(["api", "--paginate", "--slurp", "repos/" + repo + "/rules/branches/main?per_page=100"]))
    if not any(rule["type"] == "pull_request" and rule["parameters"]["required_approving_review_count"] > 0 for rule in rules):
        raise ValueError("no ruleset of main requires an approval; nothing merges")
    for rule in rules:
        if rule["type"] == "required_status_checks":
            names.update(check["context"] for check in rule["parameters"]["required_status_checks"])
    if not names:
        raise ValueError("main requires no check, and no other is named; nothing merges")
    return names


def required_green(entries, names):
    done = {}
    for entry in latest_run_per_check(entries):
        status = entry.get("__typename") == "StatusContext"
        name = entry.get("context") if status else entry.get("name")
        good = (entry.get("state") if status else entry.get("conclusion")) == "SUCCESS"
        done[name] = done.get(name, True) and good
    return all(done.get(name, False) for name in names)


def checks_green(entries, leak_sweep=True):
    latest = latest_run_per_check(entries)
    if leak_sweep and not any(entry.get("__typename") == "StatusContext" and entry.get("context") == "leak-sweep" for entry in latest):
        return False
    for entry in latest:
        if entry.get("__typename") == "StatusContext":
            if entry.get("state") != "SUCCESS":
                return False
        elif entry.get("status") != "COMPLETED" or entry.get("conclusion") not in ("SUCCESS", "NEUTRAL", "SKIPPED"):
            return False
    return True


def only_records(files):
    """Whether the change does nothing but add records of checks. Prints what is none."""
    if not all(isinstance(file, dict) and isinstance(file.get("filename"), str) for file in files):
        raise ValueError("invalid changed-file entry")
    others = [file["filename"] for file in files if file.get("status") != "added" or not RECORD.fullmatch(file["filename"])]
    if others:
        print("clean merge held: not a new record of a check: " + ", ".join(map(repr, others[:5]))
              + (" and " + str(len(others) - 5) + " more" if len(others) > 5 else ""))
    return bool(files) and not others


def plain_files(call, repo, head, files):
    """The list of changed files does not tell a link or a submodule from a file; the tree does."""
    modes = {}
    for folder in sorted({file["filename"].rpartition("/")[0] for file in files}):
        listing = call(["api", "repos/" + repo + "/git/trees/" + head + ":" + folder])
        if listing.get("truncated") is not False:
            raise ValueError("incomplete listing of " + folder)
        modes.update((folder + "/" + entry["path"], entry["mode"]) for entry in listing["tree"])
    if all(modes[file["filename"]] == "100644" for file in files):
        return True
    print("clean merge held: a link, a submodule or a program stands where a record should be")
    return False


def touches_orders(files):
    return any(str(file.get(key) or "").startswith(ORDERS)
               for file in files for key in ("filename", "previous_filename"))


def tool(name, args, says=None):
    """Runs a built program of this repository without the merging token.

    Never through `go run`, which turns every refusal into exit 1. It runs in the
    clone, because the programs learn from the origin there which forge they ask.
    With says, exit 0 counts only when standard output is exactly that: a program
    that did nothing also ends without an error.
    """
    env = {k: v for k, v in os.environ.items() if k not in ("GH_TOKEN", "GITHUB_TOKEN")}
    result = subprocess.run([os.environ[name], *args], env=env, cwd=clone(), text=True, capture_output=True, timeout=900)
    if result.returncode == 5:
        print("clean merge held: " + result.stdout.strip())
        return False
    if result.returncode:
        raise RuntimeError(name + " could not decide: " + (result.stderr or result.stdout).strip()[-2000:])
    if says is not None and result.stdout.strip() != says:
        raise RuntimeError(name + " could not decide: it does not say \"" + says + "\"")
    return True


def clone():
    """The clone of the repository that is merged into; this file's own by default."""
    return str(Path(os.environ.get("CHECK_ROOT") or ROOT).resolve())


def free_of_orders(call, repo, pr):
    """No order on main, as it is now, holds this pull request."""
    if os.environ.get("ORDERS_CHECK"):
        fetched = subprocess.run(["git", "-C", clone(), "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main"],
                                 text=True, capture_output=True, timeout=300)
        if fetched.returncode:
            raise RuntimeError("main could not be fetched for its orders: " + fetched.stderr.strip())
        item = repo + "#" + pr
        return tool("ORDERS_CHECK", ["--root", clone(), item], says="free: " + item)
    if orders_unread(call, repo):
        print("clean merge held: main holds an order under " + ORDERS + " and this run has no reader for it")
        return False
    return True


def orders_unread(call, repo):
    """main carries an order now, whatever it says."""
    def names(path):
        listing = call(["api", "repos/" + repo + "/contents/" + path + "?ref=main"])
        return {entry["name"] for entry in listing}
    # By its parent folder: a 404 on the folder itself could also mean "not allowed to read".
    parent, folder = ORDERS.strip("/").split("/")
    return folder in names(parent) and bool(names(parent + "/" + folder) - {"README.md"})


def rebuilt(repo, pr, head):
    """Asks whether head is exactly the commit that the signed release gives."""
    return tool("DESKTRAIN", ["check", "--repo", repo, "--pr", pr, "--head", head, "--root", clone()])


def candidate_eligible(metadata, view, node, repo, category, author):
    head = metadata.get("head", {}).get("sha")
    return (metadata.get("node_id") == node == view.get("id")
                    and is_app(metadata.get("user") or {}, author)
                    and category["branch"] in (None, metadata.get("head", {}).get("ref"))
                    and metadata.get("head", {}).get("repo", {}).get("full_name") == repo
                    and metadata.get("state") == "open" and metadata.get("draft") is False
                    and metadata.get("base", {}).get("ref") == "main"
                    and view.get("state") == "OPEN" and view.get("isDraft") is False
                    and view.get("baseRefName") == "main" and view.get("headRefOid") == head
                    and view.get("mergeable") == "MERGEABLE" and view.get("mergeStateStatus") == "CLEAN"
                    and view.get("reviewDecision") == "APPROVED"
                    and isinstance(head, str) and re.fullmatch(r"[a-f0-9]{40}", head))


def merge_once(call, repo, pr, node, kind, apps):
    category = CATEGORIES[kind]
    author = apps[category["author"]]
    prefix = "repos/" + repo + "/pulls/" + pr
    metadata = call(["api", prefix])
    view = call(["pr", "view", pr, "--repo", repo, "--json", FIELDS])
    head = metadata.get("head", {}).get("sha")
    if not candidate_eligible(metadata, view, node, repo, category, author):
        print("clean merge held: candidate state changed or approvals are incomplete (GitHub says "
              + ", ".join(str(view.get(key)) for key in ("mergeStateStatus", "mergeable", "reviewDecision")) + ")")
        return
    for snapshot in range(2):
        if snapshot:
            metadata = call(["api", prefix])
            view = call(["pr", "view", pr, "--repo", repo, "--json", FIELDS])
            if metadata.get("head", {}).get("sha") != head or not candidate_eligible(metadata, view, node, repo, category, author):
                print("clean merge held: candidate changed during clearance reads")
                return
        if not isinstance(metadata.get("body"), (str, type(None))) or "body" not in metadata or not isinstance(metadata.get("labels"), list):
            raise ValueError("incomplete declaration metadata")
        labels = [label["name"] for label in metadata["labels"]]
        if not all(isinstance(label, str) for label in labels):
            raise ValueError("invalid declaration labels")
        files = pages(call(["api", "--paginate", "--slurp", prefix + "/files?per_page=100"]))
        if type(metadata.get("changed_files")) is not int or len(files) != metadata["changed_files"]:
            raise ValueError("incomplete changed-file read")
        if touches_orders(files):
            print("clean merge held: " + ORDERS + " is for people to write and to lift")
            return
        if not category["rebuilt"] and not (only_records(files) and plain_files(call, repo, head, files)):
            return
        # The slow comparison first, so that the reads of what people said and of
        # the checks are the last ones before the write.
        if category["rebuilt"] and not rebuilt(repo, pr, head):
            return
        required = required_contexts(call, repo, os.environ.get("REQUIRED_CHECKS", "") if category["rebuilt"] else "")
        reviews = pages(call(["api", "--paginate", "--slurp", prefix + "/reviews?per_page=100"]))
        checks = read_checks(call, repo, head)
        if (not reviewed(reviews, head, apps[REVIEWER], metadata["body"] or "", labels)
                or not checks_green(checks, leak_sweep=not category["rebuilt"] and "leak-sweep" in required)):
            print("clean merge held: current-head review lanes or checks are incomplete")
            return
        if category["rebuilt"] and not required_green(checks, required):
            print("clean merge held: a required check is missing, skipped or not successful")
            return
        if not free_of_orders(call, repo, pr) or not operator_allows(call, repo, kind):
            return
    # The token of this step belongs to an App with no bypass: the REST write
    # independently enforces protection and atomically rejects a different head SHA.
    result = call(["api", "--method", "PUT", prefix + "/merge", "--input", "-"],
                  {"sha": head, "merge_method": "merge"})
    if result.get("merged") is not True:
        raise RuntimeError("GitHub did not confirm the merge")
    parents = [p["sha"] for p in call(["api", "repos/" + repo + "/commits/" + result["sha"]])["parents"]]
    if len(parents) != 2 or parents[1] != head:
        raise RuntimeError("merged as " + result["sha"] + ", but its second parent is not the inspected head")
    print("merged reviewed PR " + pr + " at inspected head " + head + " as " + result["sha"])


def run(call=command_json):
    # The older workflow names neither a category nor any App. It has no lane, and nobody has to act on that.
    # A caller that names one of them, even with nothing in it, wants the lane, and is told what is missing.
    if not {"CATEGORY", ROSTER, "MERGING_APP"} & set(os.environ):
        print("clean merge held: no lane is set up in this workflow, so it merges nothing")
        return 0
    try:
        repo, pr, node = (os.environ[k] for k in ("REPO", "PR", "PR_NODE_ID"))
        if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo) or not re.fullmatch(r"[1-9][0-9]*", pr) or not node:
            raise ValueError("invalid candidate identity")
        kind = os.environ.get("CATEGORY", "evidence")
        if kind not in CATEGORIES:
            raise ValueError("unknown category")
        apps = lane_apps(kind)
        if os.environ.get("MERGING_APP", "") + "[bot]" != apps[MERGER]["login"]:
            raise ValueError("the token belongs to another App than " + ROSTER + " gives the role " + MERGER)
        try:
            merge_once(call, repo, pr, node, kind, apps)
        except BaseMoved:
            # Once, and from the first read on: main is another commit now.
            print("another merge reached main first; reading everything again")
            merge_once(call, repo, pr, node, kind, apps)
        return 0
    except (KeyError, TypeError, ValueError, AttributeError, RuntimeError, OSError, subprocess.TimeoutExpired) as error:
        print("::error::could-not-check or refused clean merge: " + str(error))
        return 1


def find(call=command_json):
    """Hands the ready pull requests of the allowed categories to the merging job. It only reads."""
    try:
        words = {word.strip() for word in os.environ["ENABLED"].split(",")} - {""}
        with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as out:
            out.write(SETTING + ", as this run got it: " + (", ".join(sorted(words)) or "no answer, so nothing")
                      + ". Right before each merge the repository's own value decides.\n")
        # A workflow that serves only some categories names them, whatever else the answer allows.
        served = set(CATEGORIES) & set(os.environ.get("SERVED", ",".join(CATEGORIES)).split(","))
        authors = {kind: lane_apps(kind)[CATEGORIES[kind]["author"]] for kind in sorted(allowed(os.environ["ENABLED"]) & served)}
        candidates = {}
        for pr in pages(call(["api", "--paginate", "--slurp", "repos/" + os.environ["REPO"] + "/pulls?state=open&base=main&per_page=100"])):
            kinds = [kind for kind, author in authors.items() if is_app(pr.get("user") or {}, author)]
            if not kinds or pr.get("draft") is not False or pr.get("state") != "open" or pr.get("base", {}).get("ref") != "main":
                continue
            number, node = pr.get("number"), pr.get("node_id")
            if type(number) is not int or number < 1 or not isinstance(node, str) or not node:
                raise ValueError("eligible PR has invalid identity")
            candidate = {"number": number, "node_id": node, "category": kinds[0], "author": authors[kinds[0]]["login"]}
            if candidates.setdefault(number, candidate) != candidate:
                raise ValueError("conflicting PR identities")
        if len(candidates) > 256:
            raise ValueError("more candidates than the Actions matrix limit")
        with open(os.environ["GITHUB_OUTPUT"], "a") as out:
            out.write("matrix=" + json.dumps({"include": list(candidates.values())}, separators=(",", ":")) + "\n")
            out.write("eligible=" + ("true" if candidates else "false") + "\n")
        print("ready PRs of the allowed kinds: " + str(len(candidates)))
        return 0
    except (KeyError, TypeError, ValueError, AttributeError, RuntimeError, OSError, subprocess.TimeoutExpired) as error:
        print("::error::could-not-check: " + str(error))
        return 1
