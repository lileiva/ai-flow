#!/bin/sh
# Single test entrypoint for the ai-setup plugin. It runs every check the
# plugin's CI runs, in order, and stops at the first failing step, which it
# names on stderr as "FAILED: <step>".
#
#   --with-ai-flow  also runs the ai-flow plugin's suite last, for changes
#                   that touch files both plugins share.
set -eu

usage() {
	echo "usage: tests/run.sh [--with-ai-flow]" >&2
	exit 2
}

with_ai_flow=false
case $# in
0) ;;
1) [ "$1" = --with-ai-flow ] || usage; with_ai_flow=true ;;
*) usage ;;
esac

plugin=$(cd "$(dirname "$0")/.." && pwd)
root=$(cd "$plugin/../.." && pwd)
cd "$plugin"

# step <name> <command...> runs the command, or exits naming the step.
step() {
	name=$1
	shift
	echo "==> $name"
	if ! "$@"; then
		echo "FAILED: $name" >&2
		exit 1
	fi
}

from_root() {
	(cd "$root" && "$@")
}

installed() {
	command -v "$1" > /dev/null
}

# The committed checksums are the launcher's trust anchor, so a branch that
# changes them must rebuild them byte for byte. Without origin/main (or
# outside git) there is nothing to compare with, so they are verified.
checksums_changed() {
	[ -f release/checksums.json ] || return 1
	! git show origin/main:./release/checksums.json 2> /dev/null | cmp -s - release/checksums.json
}

step "go vet" go vet ./...
step "tests/coverage.sh" sh tests/coverage.sh
if installed shellcheck; then
	step "tests/shellcheck.sh" sh tests/shellcheck.sh
else
	echo "run.sh: warning: shellcheck is not installed, so the shell scripts were not linted" >&2
fi
step "release-build.sh build" sh scripts/release-build.sh build
if checksums_changed; then
	step "release-build.sh verify" sh scripts/release-build.sh verify
fi
if installed govulncheck; then
	step "govulncheck" govulncheck ./...
else
	echo "run.sh: govulncheck is not installed; skipped (the plugin's CI runs it)" >&2
fi
step "claude plugin validate plugins/ai-setup" from_root claude plugin validate plugins/ai-setup
step "claude plugin validate ." from_root claude plugin validate .
if [ "$with_ai_flow" = true ]; then
	step "plugins/ai-flow/tests/run.sh" from_root bash plugins/ai-flow/tests/run.sh
fi
echo "tests/run.sh: every step passed"
