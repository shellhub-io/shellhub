#!/usr/bin/env bash

set -euo pipefail

checker_pr_limit=100

case "${EVENT_NAME:-}" in
  pull_request)
    lengths=$(gh api --paginate "repos/$REPO/pulls/$PR_NUMBER/commits" \
      --jq '.[].commit.message | length')
    ;;
  push)
    lengths=$(gh api --paginate "repos/$REPO/compare/$BEFORE...$AFTER" \
      --jq '.commits[].commit.message | length')
    ;;
  *)
    echo "::error::Event ${EVENT_NAME:-<unset>} carries no commits to check"
    exit 1
    ;;
esac

count=$(grep -c . <<<"$lengths" || true)
empty=$(grep -cx 0 <<<"$lengths" || true)
echo "$count commits to check"

if ((count == 0)); then
  echo "::error::Zero commits to check; refusing to pass on an empty set"
  exit 1
fi

if ((empty > 0)); then
  echo "::error::$empty of $count commits have an empty message, which the checker skips"
  exit 1
fi

if [[ "$EVENT_NAME" == pull_request ]] && ((count > checker_pr_limit)); then
  echo "::error::$count commits, but the checker reads only the last $checker_pr_limit; split the pull request"
  exit 1
fi

if [[ "$EVENT_NAME" == push ]]; then
  listed=$(jq '.commits // [] | length' "$GITHUB_EVENT_PATH")
  if ((listed != count)); then
    echo "::error::The push payload lists $listed of $count commits, and the checker reads only the payload"
    exit 1
  fi
fi
