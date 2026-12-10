#!/bin/sh
# Statement coverage gate for ai-setup: fails unless the total is 100.0%.
#
# Process tests run the ai-setup binary as a subprocess, which `go test -cover`
# alone does not measure. The binary is therefore built with -cover and handed
# to the tests through AI_SETUP_TEST_BIN; test binaries and subprocesses write
# raw counters to one directory, which is merged afterwards.
#
# The binary is reached through a wrapper that pins GOCOVERDIR, because
# `go test` replaces GOCOVERDIR in the test process environment with its own
# temporary directory, and the runner later starts checks with a minimal env.
set -eu

cd "$(dirname "$0")/.."

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
covdir="$work/covdata"
mkdir "$covdir"

go build -cover -covermode=atomic -coverpkg=./... -o "$work/ai-setup.cover" ./cmd/ai-setup
cat > "$work/ai-setup" <<EOF
#!/bin/sh
GOCOVERDIR='$covdir' exec '$work/ai-setup.cover' "\$@"
EOF
chmod +x "$work/ai-setup"

AI_SETUP_TEST_BIN="$work/ai-setup" \
	go test -count=1 -cover -covermode=atomic -coverpkg=./... ./... -args -test.gocoverdir="$covdir"

go tool covdata textfmt -i="$covdir" -o "$work/cover.out"
go tool cover -func="$work/cover.out" > "$work/func.txt"

total=$(awk '$1 == "total:" { print $NF }' "$work/func.txt")
if [ "$total" != "100.0%" ]; then
	grep -v '100.0%$' "$work/func.txt" >&2 || true
	echo "total: $total (want 100.0%)" >&2
	exit 1
fi
echo "total: $total"
