#!/bin/sh
# Builds the ai-setup release binaries reproducibly.
#
#   release-build.sh build
#   release-build.sh verify
#
# build writes the five release assets, SHA256SUMS and checksums.json to
# $DIST_DIR (default dist/, relative to the plugin root). verify checks the
# assets there against the committed release/checksums.json.
set -eu

fail() {
	echo "release-build.sh: $*" >&2
	exit 1
}

usage() {
	echo "usage: release-build.sh build|verify" >&2
	exit 2
}

[ $# -eq 1 ] || usage
case $1 in
build | verify) ;;
*) usage ;;
esac

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
cd "$here/.."

version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/version/version.go)
[ -n "$version" ] || fail "no const Version in internal/version/version.go"
dist=${DIST_DIR:-dist}

if command -v sha256sum > /dev/null; then
	sha256_of() { sha256sum "$1" | sed 's/ .*//'; }
elif command -v shasum > /dev/null; then
	sha256_of() { shasum -a 256 "$1" | sed 's/ .*//'; }
else
	fail "neither sha256sum nor shasum is installed, so the assets cannot be hashed"
fi

targets="darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64"

asset_of() {
	ext=
	if [ "${1%/*}" = windows ]; then
		ext=.exe
	fi
	echo "ai-setup_${version}_${1%/*}_${1#*/}${ext}"
}

# Prints SHA256SUMS for the assets in $1: "<sha256>  <asset>" in release order.
sums_of() {
	for target in $targets; do
		asset=$(asset_of "$target")
		hex=$(sha256_of "$1/$asset")
		[ ${#hex} -eq 64 ] || fail "cannot hash $1/$asset"
		printf '%s  %s\n' "$hex" "$asset"
	done
}

# Turns SHA256SUMS on stdin into checksums.json (release-checksums.v1), one
# entry per line so that a release's diff shows each changed hash.
checksums_json() {
	printf '{\n  "schemaVersion": 1,\n  "version": "%s",\n  "tag": "ai-setup--v%s",\n  "assets": {\n' "$version" "$version"
	sed 's/^\([0-9a-f]*\)  \(.*\)$/    "\2": "\1",/' | sed '$ s/,$//'
	printf '  }\n}\n'
}

build() {
	export GOTOOLCHAIN=local CGO_ENABLED=0
	# Settings from the environment or `go env -w` would change the generated
	# code. They are set, not unset: go falls back to `go env -w` values for
	# empty variables.
	export GOFLAGS=-mod=readonly GOAMD64=v1 GOARM64=v8.0

	pinned=$(sed -n 's/^toolchain \(go[^ ]*\)$/\1/p' go.mod)
	running=$(go version | sed -n 's/^go version \(go[^ ]*\) .*/\1/p')
	[ "$running" = "$pinned" ] || fail "toolchain mismatch: go.mod pins $pinned, go is ${running:-missing}"

	mkdir -p "$dist"
	rm -f "$dist"/ai-setup_*
	# No -buildid=: go's build id is already a content hash, and macOS
	# malware protection blocks and deletes windows binaries built without one.
	for target in $targets; do
		GOOS=${target%/*} GOARCH=${target#*/} go build -trimpath -buildvcs=false -ldflags="-s -w" \
			-o "$dist/$(asset_of "$target")" ./cmd/ai-setup
	done
	sums_of "$dist" > "$dist/SHA256SUMS"
	checksums_json < "$dist/SHA256SUMS" > "$dist/checksums.json"
}

# Hashes the assets in dist again and compares them with the committed
# release/checksums.json, the only anchor the launcher trusts.
verify() {
	sums_of "$dist" | checksums_json | diff -u release/checksums.json - ||
		fail "the assets in $dist do not match release/checksums.json"
}

"$1"
