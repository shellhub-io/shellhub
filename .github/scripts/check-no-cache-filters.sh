#!/usr/bin/env bash

set -euo pipefail
shopt -s nullglob

root=${1:-.}
status=0
workflows=0
stages_checked=0

for workflow in "$root"/.github/workflows/*.yml; do
  workflows=$((workflows + 1))
  rows=$(yq -r '.jobs[] | ([.steps[]? | select((.uses // "") | test("^actions/checkout@")) | select(.with.repository == null) | .with.path // ""] | .[0] // "") as $checkout | .steps[]? | select((.with // {}) | has("no-cache-filters")) | [.with.file // ((.with.context // ".") + "/Dockerfile"), ((.with."no-cache-filters" // "") | sub("\n$", "") | sub("\n", ",")), $checkout] | @tsv' "$workflow" | tr '\t' '\037')
  while IFS=$'\037' read -r file filters checkout; do
    [[ -n "$file" ]] || continue
    checkout=${checkout#./}
    checkout=${checkout%/}
    file=${file#./}
    [[ -z "$checkout" ]] || file=${file#"$checkout"/}
    dockerfile="$root/$file"
    if [[ ! -f "$dockerfile" ]]; then
      echo "check-no-cache-filters.sh: ${workflow#"$root"/} builds $file, which does not exist" >&2
      status=1
      continue
    fi
    IFS=',' read -ra stages <<<"$filters,"
    for stage in "${stages[@]}"; do
      stage=${stage//[[:space:]]/}
      if [[ -z "$stage" ]]; then
        echo "check-no-cache-filters.sh: ${workflow#"$root"/} skips the cache for a blank stage name in $file" >&2
        status=1
        continue
      fi
      stages_checked=$((stages_checked + 1))
      if ! grep -qiE "^FROM[[:space:]].*[[:space:]]AS[[:space:]]+${stage}[[:space:]]*$" "$dockerfile"; then
        echo "check-no-cache-filters.sh: ${workflow#"$root"/} skips the cache for stage $stage, which $file does not define" >&2
        status=1
      fi
    done
  done <<<"$rows"
done

echo "check-no-cache-filters.sh: $workflows workflows, $stages_checked stages checked"

if [[ $stages_checked -eq 0 ]]; then
  echo "check-no-cache-filters.sh: no no-cache-filters stage found under $root/.github/workflows" >&2
  status=1
fi

exit "$status"
