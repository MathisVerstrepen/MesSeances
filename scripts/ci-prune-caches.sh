#!/usr/bin/env bash
# Delete this branch's GitHub Actions caches whose key starts with PREFIX,
# except KEEP, the entry the calling warm-up job restored or saved. Deletes
# nothing unless KEEP is listed, so a failed save never leaves the branch
# without a cache. Housekeeping only: API failures are reported as warnings.
set -uo pipefail
: "${GITHUB_REPOSITORY:?}" "${GITHUB_REF:?}" "${PREFIX:?}" "${KEEP:?}"

if ! listing="$(gh cache list --repo "$GITHUB_REPOSITORY" --ref "$GITHUB_REF" --key "$PREFIX" --limit 100 --json id,key)"; then
  echo "::warning::listing $PREFIX caches failed; nothing deleted"
  exit 0
fi
if ! jq -e --arg keep "$KEEP" 'any(.[]; .key == $keep)' >/dev/null <<<"$listing"; then
  echo "::warning::cache $KEEP is not listed; superseded $PREFIX caches kept"
  exit 0
fi
jq -r --arg keep "$KEEP" '.[] | select(.key != $keep) | .id' <<<"$listing" | while read -r id; do
  if gh cache delete "$id" --repo "$GITHUB_REPOSITORY" >/dev/null; then
    echo "deleted superseded cache $id"
  else
    echo "::warning::deleting cache $id failed"
  fi
done
