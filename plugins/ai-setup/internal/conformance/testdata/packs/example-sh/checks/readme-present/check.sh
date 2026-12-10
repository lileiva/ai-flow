#!/bin/sh
# Example third-party check: emits one check-result.v1 document on stdout.
# The runner starts it with the audited repository as the working directory.
set -eu

if [ -s README.md ]; then
	printf '%s\n' '{"schemaVersion":1,"status":"pass","score":1,"summary":"README.md is present","evidence":[]}'
else
	printf '%s\n' '{"schemaVersion":1,"status":"fail","score":0,"summary":"README.md is missing or empty","evidence":[{"path":"README.md","message":"add a non-empty README.md"}]}'
fi
