---
name: merge-pull-request
description: Merges a MesSeances feature pull request into dev only when the user explicitly requests that merge, after fail-closed identity, branch, head, mergeability, and registered-check validation.
---

# Merge MesSeances Feature Pull Request

Merge one conventional same-repository feature pull request into `dev`. Run every stage in order and fail closed. Any unmet, stale, missing, failed, or ambiguous invariant stops all later mutations.

## Trigger and Hard Boundary

Run this skill only when the user explicitly asks to merge a feature pull request. Reviewing, checking, preparing, creating, or discussing a pull request is not merge authorization. Authorization covers one identified pull request at its verified head SHA only.

This skill may merge that pull request and, only when the user explicitly requested source-branch deletion, delete its remote source branch after confirmed merge. It must never merge `dev` into `main`; direct that request to `publish-new-release`. It must never create or edit a pull request, enable auto-merge, bypass protection, use administrator merge, rerun checks or workflows, push or force-push, create or mutate tags or releases, publish images, deploy, change repository settings or secrets, or alter local work.

Never run `git clean`, `git reset`, `git stash`, `git checkout`, `git switch`, branch deletion, or any command that discards or rewrites user work. Never use `gh pr merge --auto`, `--admin`, or `--delete-branch`. Never infer a pull request from multiple candidates or continue after a timeout or command failure.

## 1. Preflight Tools, Authentication, and Repository

Use repository root as tool workdir; never use shell `cd`. Before any mutation, run separately and require status zero:

```sh
command -v git
command -v gh
command -v python3
command -v timeout
gh auth status --hostname github.com
gh api user --jq .login
git rev-parse --show-toplevel
git status --porcelain=v1 --untracked-files=all
gh repo view --json nameWithOwner --jq .nameWithOwner
```

Require authenticated login exactly `MathisVerstrepen`, workdir exactly equal resolved worktree root, clean status output, and repository exactly `MathisVerstrepen/MesSeances`. Stop on missing tools, auth failure, wrong login, wrong root, dirt, or repository mismatch. Do not repair any condition.

## 2. Identify Exactly One Feature Pull Request

Use pull request number or URL stated by user. If none was stated, query open pull requests only when current branch names one unambiguous same-repository candidate; otherwise stop and ask user to identify exact pull request. Never select first result.

Fetch pull request through REST API and retain complete response plus `PR_NUMBER`, `PR_URL`, `TITLE`, `BASE_BRANCH`, `HEAD_BRANCH`, `BASE_SHA`, and `HEAD_SHA`:

```sh
gh api "repos/$REPO/pulls/$PR_NUMBER"
```

Require all:

- `state` is `open`, `merged` is false, and `draft` is false;
- base repository and head repository `full_name` are exactly `MathisVerstrepen/MesSeances` case-insensitively;
- base ref is exactly `dev`;
- head ref is neither `dev` nor `main` and matches `^(feat|fix|test|docs|refactor|chore|style|perf)/[a-z0-9]+(?:-[a-z0-9]+)*$`;
- head SHA and base SHA are distinct 40-character hexadecimal commit IDs;
- title matches `^(feat|fix|test|docs|refactor|chore|style|perf)(\([a-z0-9][a-z0-9-]*\))?: [^[:space:]].+$`;
- mergeable is true. If GitHub reports mergeability as null, poll read-only state for at most two minutes; null at deadline is failure.

URL-encode `HEAD_BRANCH` as one path component with Python `urllib.parse.quote(value, safe="")`, query `repos/$REPO/branches/$ENCODED_HEAD`, and require returned branch commit SHA equals `HEAD_SHA`. Query `repos/$REPO/git/ref/heads/dev` and require its SHA equals `BASE_SHA`. Any branch movement, deleted branch, fork, malformed response, or relationship mismatch stops.

Explicitly reject every `dev` to `main` pull request and report that stable publication requires an explicit request using `publish-new-release`.

## 3. Monitor Every Registered Check

Add `--json name,bucket,state,link,workflow,event` when structured rows help; it reports skipped jobs in bucket `skipping`. Never use `--required`, because unprotected `dev` has no required-check configuration and required-only output can omit registered checks.

For up to five minutes, capture all check output and exit status without allowing shell error handling to discard either:

```sh
CHECK_OUTPUT=$(gh pr checks "$PR_NUMBER" --repo "$REPO" 2>&1)
CHECK_STATUS=$?
```

Registered rows are non-empty rows visibly containing real check names, states, and check URLs. Headers, warnings, command errors, and no-check messages are not rows. GitHub CLI raw output and the Actions job API expose exact check-run job names; never construct a check name by concatenating workflow and job names. For each GitHub Actions URL, parse run and job IDs, then fetch `repos/$REPO/actions/runs/$RUN_ID` and `repos/$REPO/actions/jobs/$JOB_ID` as separate evidence. Require exact pull-request check-run job names `Go CI / checks` and `Frontend CI / checks` to pass. Separately require their run workflow names to be `Go CI` and `Frontend CI`, respectively, with event `pull_request`, exact `PR_NUMBER` association, and head SHA `HEAD_SHA`. `Go CI / integration` and `Frontend CI / browser` run only on `dev` to `main` release pull requests, so on a feature pull request accept them as skipped (job conclusion `skipped`). No other check may be skipped, and either of these two that does run must pass. Also inspect every additional registered row, including duplicate push-event and non-Actions checks.

- Status `0` with expected and real registered rows proceeds to fresh validation.
- Status `8` with registered rows means pending and proceeds to watch.
- Status `0`, `1`, or `8` without expected registered rows keeps polling until registration deadline unless output is a command/auth/API/network error.
- Status `1` with recognizable failed rows stops and reports every failed row.
- Any command error, ambiguous text, or other status stops.

At registration deadline, stop and report last status and complete raw output. Empty output, `no checks reported`, `no required checks reported`, or unclassifiable output is never success.

When checks are pending, capture watch output and status:

```sh
WATCH_OUTPUT=$(timeout 2h gh pr checks "$PR_NUMBER" --repo "$REPO" --watch --fail-fast --interval 10 2>&1)
WATCH_STATUS=$?
```

Status `124` is timeout. Status `8` remains pending. Status `1` means failed rows or command error according to raw text. Any nonzero status stops; never rerun anything.

After watch status zero, always make one fresh non-watch query and repeat separate run/job resolution. Success requires status zero, both required check-run job names passing with matching workflow/event/pull-request/head evidence, every other registered row passing except the two release-only jobs allowed to skip above, no pending or failing row, and no no-check or error text.

## 4. Fresh Race and Mergeability Revalidation

Immediately before merge, repeat preflight authentication/repository identity, fetch fresh pull request REST data, fresh remote head branch ref, fresh `dev` ref, and fresh all-check query. Require every Section 2 field unchanged, including exact `PR_NUMBER`, URL, title, body relationship, open/non-draft state, same-repository identity, base/head names, `HEAD_SHA`, and `BASE_SHA`. Require remote refs still equal recorded SHAs, mergeable exactly true, and GitHub merge state not dirty, blocked, behind, draft, unknown, or unstable.

Require fresh check output to satisfy Section 3 success criteria. Any head or base movement, new pending/failing check, mergeability change, or response ambiguity invalidates authorization and stops.

## 5. Merge With Expected Head

Run exactly one merge mutation with explicit merge-commit strategy and expected head protection:

```sh
gh pr merge "$PR_NUMBER" --repo "$REPO" --merge --match-head-commit "$HEAD_SHA"
```

Do not retry if command fails or outcome is uncertain. Re-fetch pull request through REST API. Confirm `state=closed`, `merged=true`, non-empty `merged_at`, exact unchanged head SHA, and 40-character `merge_commit_sha`. Query commit by merge SHA and require it exists in repository. Query current `dev` ref. If it no longer equals merge SHA, call compare API with merge SHA as base and `dev` as head and require status `ahead` or `identical`, proving current `dev` contains merge commit. If containment cannot be proven, fail closed and report known merge side effect.

## 6. Optional Remote Source Branch Deletion

Default behavior preserves source branch. Delete it only if user explicitly requested deletion as part of merge request. Never delete any local branch or worktree.

After confirmed merge, re-query encoded source branch ref. Require it still exists at original `HEAD_SHA`, still has conventional feature name, and is neither `dev` nor `main`. Then delete only that exact remote ref once with `gh api --method DELETE "repos/$REPO/git/refs/heads/$ENCODED_HEAD"`. If ref moved, deletion fails, or deletion outcome is uncertain, leave it and report; merge remains complete. Never force or retry deletion.

## 7. Report or Resume

On success, report exact PR number and URL, original head SHA, merge commit SHA, check results including which release-only jobs were skipped, and whether remote source branch was preserved or deleted. Explicitly state no release, image publication, or deployment occurred.

Every failure reports failed stage, command/status, relevant PR/SHA/URL, raw check summary where relevant, known side effects, and safe next action. A later explicit merge request starts again from Section 1. If pull request is already merged, report exact merged state and SHA without performing another mutation; never treat that observation as authorization to delete branch.
