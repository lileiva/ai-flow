#!/usr/bin/env bash
# Cleanup for slug-docs: removes every doc created under the given test-data prefix.
set -uo pipefail
. "$(dirname "$0")/../git.sh"
prefix="${1:?usage: qa/checks/slug-docs-cleanup.sh <prefix>}"
docs_dir="$(git rev-parse --absolute-git-dir)/qa-eval-docs"
removed=0
for doc in "$docs_dir/$prefix"*.json; do
  [ -e "$doc" ] || continue
  rm -f "$doc"
  removed=$((removed + 1))
done
echo "slug-docs-cleanup: removed $removed doc(s) with prefix $prefix"
