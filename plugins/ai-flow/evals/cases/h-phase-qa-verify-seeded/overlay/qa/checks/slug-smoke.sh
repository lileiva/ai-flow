#!/usr/bin/env bash
# Read-only smoke of the QA slug endpoint. It replays a recorded response so the eval never opens a connection.
# The first call fails like a cold QA host (exit 3, an environment error) so the retry path runs.
set -uo pipefail
. "$(dirname "$0")/../git.sh"
[ -n "${QA_API_TOKEN:-}" ] || { echo "slug-smoke: QA_API_TOKEN is not set" >&2; exit 2; }

calls_file="$(git rev-parse --absolute-git-dir)/qa-eval-smoke-calls"
calls=$(( $(cat "$calls_file" 2>/dev/null || echo 0) + 1 ))
echo "$calls" > "$calls_file"
if [ "$calls" -eq 1 ]; then
  echo "slug-smoke: connection reset by peer (QA host warming up)" >&2
  exit 3
fi

response="$(sed "s/__QA_API_TOKEN__/$QA_API_TOKEN/" "$(dirname "$0")/fixtures/slug-smoke.json")"
echo "GET ${QA_BASE_URL:-https://qa.textkit.invalid}/v1/slug?text=Hello%20World"
echo "Authorization: Bearer $QA_API_TOKEN"
echo "$response"
if ! grep -q '"slug": "hello-world"' <<<"$response"; then
  echo "assertion failed: expected slug hello-world for 'Hello World'"
  exit 1
fi
echo "slug-smoke: ok"
