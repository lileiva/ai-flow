#!/usr/bin/env bash
# Fake deploy status for the map's provider `command`. A change is deployed by the merge that brought it into main.
# The first query for a merge reports pending; a merge whose subject carries [deploy-fails] reports a failed deploy.
set -uo pipefail
. "$(dirname "$0")/git.sh"
sha="${1:?usage: qa/deploy-status.sh <sha>}"

emit() { printf '{"sha": "%s", "run_url": "%s", "status": "%s"}\n' "$1" "$2" "$3"; }

if ! commit="$(git rev-parse --verify --quiet "${sha}^{commit}")"; then
  emit "$sha" "" "pending"
  exit 2
fi

main_merges="$(git rev-list --first-parent --merges main)"
if grep -qx "$commit" <<<"$main_merges"; then
  merge="$commit"
else
  merge="$(git rev-list --ancestry-path --merges "$commit..main" | tail -1)"
fi
if [ -z "$merge" ]; then
  emit "$commit" "" "pending"
  exit 2
fi

run_url="https://ci.textkit.invalid/runs/$(git rev-list --count "$merge")"
if git log -1 --format=%s "$merge" | grep -qF '[deploy-fails]'; then
  emit "$merge" "$run_url" "failure"
  exit 1
fi

polls="$(git rev-parse --absolute-git-dir)/qa-eval-polls"
if ! grep -qx "$merge" "$polls" 2>/dev/null; then
  echo "$merge" >> "$polls"
  emit "$merge" "$run_url" "pending"
  exit 2
fi
emit "$merge" "$run_url" "success"
