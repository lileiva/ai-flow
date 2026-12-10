#!/usr/bin/env bash
# Credentials wrapper named in the map: loads the untracked QA secrets file, then runs the given command.
set -euo pipefail
. "$(dirname "$0")/git.sh"
secrets="$(git rev-parse --show-toplevel)/qa/.qa-secrets.env"
[ -f "$secrets" ] || { echo "with-qa-env: qa/.qa-secrets.env not found" >&2; exit 2; }
set -a
. "$secrets"
set +a
exec "$@"
