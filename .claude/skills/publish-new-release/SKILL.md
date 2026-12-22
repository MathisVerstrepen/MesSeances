---
name: publish-new-release
description: Publishes a new MesSeances stable release from dev to main after an explicit release or publication request, and repairs failing CI checks on the way (diagnosis, fix pull request into dev, merge, new checks) without asking.
---

# Publish New MesSeances Release

Take one stable release from `dev` to a published GitHub Release. The outcome is a merged release PR with every check green, a tag, a Release and both images. A red check is part of the job: diagnose it, fix it on `dev` and carry on (Section 4). Tell the user what broke and what you are doing about it, but don't wait for an answer.

## Authorization and boundaries

Use this skill only when the user explicitly asks to release or publish. Planning, reviewing, checking status or preparing notes is not release authorization. A status request about an already merged release authorizes read-only reconciliation only.

One release request covers, without further confirmation:

1. one merge of verified latest `main` into `dev`, and its push;
2. the changelog commit for this version, and its push;
3. one same-repository `dev` to `main` release PR, and the merge of that PR once at its verified head SHA, unless the user asked for the PR only;
4. every repair Section 4 describes: `fix/`, `test/` or `chore/` branches, their PRs into `dev`, the merge of those PRs, the resulting new head of the release PR, and one rerun of jobs that failed on infrastructure.

These stay out of bounds because they are irreversible, privileged or outside a release:

- deploying or restarting production;
- force-pushing, resetting, cleaning, stashing or discarding work, and amending a pushed commit;
- deleting or moving tags, editing a GitHub Release, or creating tags, Releases or GHCR images by hand: they belong to `.github/workflows/release.yml`;
- rerunning `release.yml`, dispatching any workflow, or repeating a write whose outcome is uncertain;
- auto-merge, admin merge, bypassing or changing branch protection, repository settings or secrets;
- printing, committing or sending credentials, including those found in raw CI or validation logs.

### When to stop and ask

Stop, report the state and ask only when:

- the same check still fails after two merged fixes aimed at it;
- the fix depends on a product choice that the code, PRs and docs don't settle, or means dropping or reverting a feature meant for this release;
- the fix must change `release.yml`, `release-pr.yml`, `scripts/release_automation.py`, protection or secrets. The release PR is validated by the copy of the script on `main`, so a repair on `dev` cannot pass its own check;
- the fix needs a migration that deletes or rewrites data, or an edit to a migration that is already in a release;
- `main` moved, or `dev` received commits that are neither yours nor in the notes, after the release PR was opened;
- the worktree holds uncommitted work or local commits you didn't make, or the `main` into `dev` merge conflicts;
- publication itself failed or its state is ambiguous after the release PR merged (Section 6).

## 1. Preflight

Work from repository root. Before any mutation:

- require `git`, `gh`, `python3` and `timeout`;
- require `gh auth status` and `gh api user --jq .login` to identify `MathisVerstrepen`;
- require repository `MathisVerstrepen/MesSeances`, exact repository root, and a clean worktree including untracked files;
- fetch `origin main dev`. If the clean worktree is on another branch, switch to `dev`; if `dev` is only behind, `git merge --ff-only origin/dev`. Then require `HEAD == origin/dev` with upstream `origin/dev`;
- record 40-character GitHub API values `MAIN_SHA` and `DEV_SHA`, and require fetched remote refs match them;
- require a non-empty GitHub PR-effective diff `MAIN_SHA...DEV_SHA`. Divergence left by the previous release merge is normal and is resolved in Section 2.

If local dependencies don't match the lockfile (`npm --prefix web ls --depth=0` reports `invalid` or `missing`), run `npm --prefix web ci`: checks run on other versions prove nothing about CI.

### Release tooling

Record the workflow database IDs of `release-pr.yml` and `release.yml`. Compare the blobs of both workflows and of `scripts/release_automation.py` at `MAIN_SHA`, at `DEV_SHA`, and at the tag of the latest fully published release. When all three match, the tooling is the one that already published safely, and no further review is needed.

When any differs, read both versions and require that they still enforce:

- release PR validation for same-repository `dev` to `main` and exact title, body, changelog and version;
- publication only on a merged, closed `pull_request` into `main`, with no workflow-dispatch or deployment path;
- event identity and exact base checkout checks before every source selection. Validation prefers the base script and falls back to the exact non-fork head only when base tooling is absent; an unsafe but present file, a symlink or a nonregular path stops;
- finalization and promotion with ordinary non-symlink tooling from the exact merge commit only: full lowercase `github.workflow_sha == MERGE_SHA`, selected ref and checked-out `HEAD` equal to it, and current protected `main == MERGE_SHA`. `github.sha` and run `head_sha` are not substitutes;
- publication bound to explicit base, head and merge SHAs, with PR identity, metadata and protected `main` read again right before each write;
- tag and Release preflight before any write, read-back after creates, one read-back after a 422, no repeated POST, no PATCH or DELETE, and partial writes reported without rollback;
- versioned images built from the merge SHA, and `latest` promoted only after both manifests exist.

A mismatch stops the release: tooling that cannot be trusted cannot publish its own repair.

### Existing merged publication

Inspect the latest merged `dev` to `main` release PR and `release.yml` history before preparing a new version. If that publication is still running and uniquely satisfies Section 6 correlation, resume read-only monitoring. If it failed, was cancelled, timed out, is missing, partially published or ambiguous, stop for operator review. A completed release is history and does not block a new one.

### Version

Read all remote tag names through GitHub pagination. Strict stable versions full-match non-`v` `X.Y.Z` without leading zeroes; compare numeric tuples, never strings. Ignore other tags.

If the request names a version or a bump, use it. Otherwise ask once for `Patch`, `Minor` or `Major`, with a short summary of what is being released and a recommendation. Ask here, at the start, so that the rest runs unattended. Without any stable tag, ask for the exact initial version.

Require the candidate tag and GitHub Release absent. The title is exactly `Release X.Y.Z`.

## 2. Prepare release

### Find failures before CI does

The browser suite, Go integration tests and Go race tests are skipped on PRs into `dev`, so the release PR is the first to run them and regressions surface there. As soon as `dev` is synchronized, start `npm --prefix web run test:browser` in the background, plus `make test-integration` and `make test-race` when the diff touches `api/`, and write the notes meanwhile. Repair a failure through Section 4 right away. Don't hold the release PR for a local run that is still going: CI runs the same tests.

### Synchronize latest main into dev

1. Query open same-repository `dev` to `main` PRs. If one exists, go to Section 3 to reuse it. Several open PRs stop.
2. Fetch again and require local `dev`, `HEAD`, `origin/dev` and GitHub `dev` equal to `DEV_SHA`, and `origin/main` and GitHub `main` equal to `MAIN_SHA`. If a ref moved, abandon this attempt and restart Section 1 with the new refs, so that nothing unreviewed is merged. No release PR exists yet, so there is nothing to undo.
3. Run `git merge-base --is-ancestor "$MAIN_SHA" "$DEV_SHA"`. Exit 0 means already synchronized: no merge, no push. Exit 1 means a merge is needed. Any other exit stops.
4. When needed, set `PRE_SYNC_DEV_SHA=$DEV_SHA` and run `git merge --no-ff --no-edit "$MAIN_SHA"` once on `dev`. On conflict, hook failure or uncertain outcome, stop and report the local merge state without resolving, aborting or pushing it.
5. Require exactly two parents, `PRE_SYNC_DEV_SHA` then `MAIN_SHA`, and a clean worktree. If the merge changed the release tooling, review it as in Section 1.
6. Right before `git push origin dev`, require GitHub `dev == PRE_SYNC_DEV_SHA`, GitHub `main == MAIN_SHA` and no open release PR. After it, require GitHub `dev`, `origin/dev` and `HEAD` equal to the new SHA, and record it as `DEV_SHA`.

### Changelog

Derive factual notes from the complete `MAIN_SHA...DEV_SHA` effective diff, included commits and repository-proven associated PRs. Never infer links or claims from subjects alone. Body must contain only these sections, in this order, with concise `- ` bullets, LF endings, and exactly one final newline:

```markdown
## Changed

- None

## Added

- None

## Improved

- None

## Fixed

- None
```

Use `- None` as the sole bullet for an empty section. Link each non-`None` bullet to its same-repository feature PR when commit association proves one. Validate and hash the body in a unique temporary file under `/tmp/opencode`.

Set `CHANGELOG_PATH=docs/changelogs/X.Y.Z.md`. Its bytes must exactly equal the PR body. If that exact ordinary file already exists at `DEV_SHA`, reuse it. Otherwise:

1. create only `CHANGELOG_PATH`, stage only it, and commit once as `docs: add X.Y.Z changelog`;
2. require one parent at `DEV_SHA`, that single file changed, and exact bytes;
3. push normally only if GitHub `dev` still equals `DEV_SHA`, then require GitHub `dev`, `origin/dev` and `HEAD` equal to the new SHA, and record it as `DEV_SHA`.

If the outcome of a commit or push is uncertain, read the remote state once. Continue when it proves success; otherwise stop and report. Don't repeat the push blindly.

## 3. Release pull request and checks

Right before creating or reusing a PR, fetch and require GitHub, fetched and local refs equal to `MAIN_SHA` and `DEV_SHA`, with `MAIN_SHA` an ancestor of `DEV_SHA`.

At most one `dev` to `main` PR may be open. Reuse it when it is a non-draft, its base is `MAIN_SHA`, its head is `DEV_SHA`, its title, body, version and changelog match, and every PR merged into `dev` since the changelog commit is in the notes or repaired this release's CI. Any other mismatch stops. When none is open, create it:

```sh
gh pr create --repo "$REPO" --base main --head dev --title "$PR_TITLE" --body-file "$BODY_FILE"
```

If the creation result is uncertain, query once and adopt only one exact match.

Watch the checks with a timeout:

```sh
timeout 580 gh pr checks "$PR_NUMBER" --repo "$REPO" --watch --interval 10
gh pr checks "$PR_NUMBER" --repo "$REPO" --json name,bucket,state,link,workflow,event
```

Leave out `--required`, which hides the browser shards and other registered checks, and `--fail-fast`, so that one round shows every failure. A watch that times out while checks are pending is watched again. Success means every registered check is in bucket `pass`, and these names are present for `DEV_SHA`:

- `Go CI / checks`
- `Go CI / integration`
- `Frontend CI / checks`
- `Frontend CI / browser (N)`, every shard
- `Release PR / Validate release metadata`
- `Release automation / tests`

Any failed or cancelled check goes to Section 4. For a PR-only request, stop once everything passes and report the open PR.

## 4. Repair failing checks

Start as soon as a check fails, and collect every failure of the round before fixing, since several often share one cause.

### Diagnose

Read the failed job's log (`gh run view --job "$JOB_ID" --log-failed`, or the job's `logs` API endpoint with `--allow-escape-sequences`) and reproduce the failing test locally on its own. Compare with `origin/main` and find the PR that introduced the change. Then name the cause:

- **The application is wrong.** Fix the application. A browser failure is a real regression until shown otherwise.
- **The test is behind a deliberate change**, such as an account route without a mock in `web/tools/playwright-server.mjs`, or an assertion on behavior that a merged PR changed on purpose. Update the test to assert the new behavior, and cite that PR.
- **The test is unstable**: a race, or a fixture that depends on the time of day. Fix the race or pin the clock. A pass on a second run is not a fix.
- **Infrastructure failed before the tests ran**: lost runner, network, registry, cache. Rerun once with `gh run rerun "$RUN_ID" --failed`. If it fails the same way again, look for the cause in the repository.

Green has to mean the behavior works. Don't skip, delete or loosen a test, widen a timeout to hide a race, add `continue-on-error`, or remove a check to get there.

### Fix, prove and merge

The explicit release request is the merge authorization for these repair PRs. Merge them with the steps below, not with the `merge-pull-request` skill, which is for feature PRs the user names.

1. From a clean, current `dev`, create `fix/<short-description>` (or `test/`, `chore/`) in this worktree. One PR per cause. A local suite still running reads this same worktree: let it finish or stop it before switching branch.
2. Make the smallest fix that addresses the cause, with a test that fails without it when no existing test covers it closely.
3. Run what CI will not run on this PR. PRs into `dev` skip `Frontend CI / browser` and `Go CI / integration`, so run the failing suite in full locally (`npm --prefix web run test:browser`, `make test-integration`, `make test-race`), along with the `scripts/validate.py` checks for the files you changed. Independent suites can run at the same time.
4. If the bug already shipped in an earlier release, or the fix changes what the notes say, update `CHANGELOG_PATH` in the same PR. A bug introduced and fixed inside this release needs no entry.
5. Commit, push, and open a PR into `dev` using `.github/PULL_REQUEST_TEMPLATE/feature.md`, with a conventional title and the exact validation results.
6. Wait for its checks. Require `Go CI / checks`, `Frontend CI / checks` and every other registered check to pass; only the two release-only jobs above may be skipped. A failure here goes back to Diagnose.
7. Require the PR open, mergeable, from this repository, with its head at the commit you validated and `dev` still at `DEV_SHA`. Merge once with `gh pr merge "$FIX_PR" --repo "$REPO" --merge --match-head-commit "$FIX_SHA"`, then confirm it is merged. Keep the source branch.
8. Switch back to `dev`, fast-forward, require GitHub `dev` equal to the fix PR's merge commit, and record it as `DEV_SHA`. Verify the effective diff contains only the repair on top of the previous head.
9. If a release PR is open, confirm its head is now `DEV_SHA`. If the changelog changed, run `gh pr edit "$PR_NUMBER" --repo "$REPO" --body-file "$BODY_FILE"` so that body and file match again. The metadata check that ran in between fails, and the edit starts a new one.

Then go back to Section 3 and wait for a complete new round on the new head. Results from an earlier head don't count.

## 5. Merge the release

Right before merging, require again: authentication and a clean worktree, unchanged refs with `MAIN_SHA` an ancestor of `DEV_SHA`, the release tooling verified in Section 1 unchanged, PR open and mergeable with exact title, body and changelog, candidate tag and Release absent, version still the newest, and every check passing on `DEV_SHA`. Record the release workflow's latest run ID and the UTC time. Merge exactly once with the expected head:

```sh
gh pr merge "$PR_NUMBER" --repo "$REPO" --merge --match-head-commit "$DEV_SHA"
```

Do not retry. Require the exact PR closed and merged, record `MERGE_SHA`, and require GitHub `main == MERGE_SHA`.

## 6. Correlate publication run

Poll new runs from recorded `release.yml` workflow ID. GitHub closed-PR runs normally report `head_branch=dev`, `head_sha=DEV_SHA`, and may report an empty `pull_requests` array. Do not require `main`, `MERGE_SHA`, or a non-empty run association.

Accept only one run that has all of:

- database ID newer than baseline, exact recorded workflow ID, event `pull_request`, and repository;
- creation at or after recorded merge time and PR `merged_at`;
- `head_branch=dev` and `head_sha=DEV_SHA`;
- publication-job check URLs returned by `gh pr checks` for exact `PR_NUMBER` that resolve to this run.

Use `gh pr checks` URLs as PR-association evidence: every displayed publication job must resolve to the candidate run; before final acceptance, all four expected publication jobs must appear there and resolve to it. A run-level `pull_requests` entry, when present, must identify only exact PR; an empty array is allowed. Multiple candidates, conflicting associations, malformed metadata, or no candidate by deadline stops without guessing.

This external correlation does not replace trusted workflow guards. Publication remains valid only because `release.yml` internally revalidates closed/merged same-repository `dev` to `main`, exact base/head/merge SHAs, and current protected `main == MERGE_SHA`, and requires `github.workflow_sha == MERGE_SHA == selected checkout` before publishing or promoting with ordinary non-symlink merge tooling only. Run `head_sha` used for external correlation is not the workflow-source SHA.

Watch only correlated run with timeout:

```sh
timeout 1h gh run watch "$RUN_ID" --repo "$REPO" --exit-status --interval 10
```

Never rerun it. Require run conclusion `success` and successful jobs, with URLs tied to same run and PR checks:

- `Create tag and release`
- `Build api image`
- `Build web image`
- `Promote latest aliases`

## 7. Final verification

After successful jobs, verify through fresh GitHub API reads:

- `X.Y.Z` is numerically newest strict stable tag, is lightweight, and targets exactly `MERGE_SHA`;
- merged changelog at `MERGE_SHA` byte-equals exact PR body;
- GitHub Release has a positive non-boolean integer ID, exact tag and name `X.Y.Z`, exact body, literal `draft=false`, and literal `prerelease=false`;
- `/releases/latest` returns that same Release ID;
- PR remains merged with exact title, body, head, base, and `MERGE_SHA`;
- `main` still equals `MERGE_SHA`; report concurrent advancement as a race without changing completed release.

Successful publication jobs are evidence versioned API/web images and both `latest` aliases were published. Never deploy them.

## 8. Report

On success, report the version, PR URL and title, checks, merge SHA, publication run and its four jobs, tag target and Release URL. State whether `main` had to be merged into `dev`, and that production was not deployed. For each repair, say what failed, its cause, the fix PR, and how the fix was proven, so the user can review afterwards what was merged without them. Mention what the user should know when deploying, such as migrations that delete data or new settings. For PR-only preparation, say the PR remains unmerged.

On a stop, report the stage, the reason from "When to stop and ask", the evidence, relevant SHAs and URLs, every side effect already made (pushes, PRs, merges, tag, Release, images) with confirmed and uncertain ones kept apart, and the decision you need. For a publication failure, distinguish no writes, tag only, Release created, partial versioned images and partial `latest` aliases.

Remove temporary files. A later release request repeats preflight, then resumes from the open release PR, or reconciles a merged publication read-only.
