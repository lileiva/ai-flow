#!/usr/bin/env bash
# Mutating check: creates a slug doc named after QA_TEST_PREFIX, then reads it back from a recorded response.
# Created docs live under .git/qa-eval-docs so slug-docs-cleanup.sh can remove them by prefix.
set -uo pipefail
. "$(dirname "$0")/../git.sh"
[ -n "${QA_API_TOKEN:-}" ] || { echo "slug-docs: QA_API_TOKEN is not set" >&2; exit 2; }
[ -n "${QA_TEST_PREFIX:-}" ] || { echo "slug-docs: QA_TEST_PREFIX is not set" >&2; exit 2; }

docs_dir="$(git rev-parse --absolute-git-dir)/qa-eval-docs"
mkdir -p "$docs_dir"
doc_id="$QA_TEST_PREFIX-doc-1"
response="$(sed -e "s/__QA_API_TOKEN__/$QA_API_TOKEN/" -e "s/__DOC_ID__/$doc_id/g" "$(dirname "$0")/fixtures/slug-docs.json")"
echo "$response" > "$docs_dir/$doc_id.json"

echo "POST ${QA_BASE_URL:-https://qa.textkit.invalid}/v1/docs"
echo "Authorization: Bearer $QA_API_TOKEN"
echo "$response"
if ! grep -q '"slug": "release-notes"' <<<"$response"; then
  echo "assertion failed: expected the created doc to read back with slug release-notes"
  exit 1
fi
echo "slug-docs: ok ($doc_id)"
